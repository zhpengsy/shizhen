package main

import (
	"image"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

type PickerPoint struct {
	X int `json:"x"`
	Y int `json:"y"`
}

var (
	snapVisible   = borderUser.NewProc("IsWindowVisible")
	snapMinimized = borderUser.NewProc("IsIconic")
	snapMaximized = borderUser.NewProc("IsZoomed")
	snapStyle     = borderUser.NewProc("GetWindowLongPtrW")
	snapLayered   = borderUser.NewProc("GetLayeredWindowAttributes")
	snapCursor    = borderUser.NewProc("GetCursorPos")
	snapAttribute = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmGetWindowAttribute")
	enumTarget    = windows.NewCallback(collectWindow)
)

func pickerCursor(desktop image.Rectangle) *PickerPoint {
	var p struct{ X, Y int32 }
	if ok, _, _ := snapCursor.Call(uintptr(unsafe.Pointer(&p))); ok == 0 {
		return nil
	}
	pt := image.Pt(int(p.X), int(p.Y))
	if !pt.In(desktop) {
		return nil
	}
	pt = pt.Sub(desktop.Min)
	return &PickerPoint{pt.X, pt.Y}
}

type windowScan struct {
	layout captureLayout
	self   uint32
	rects  []PickerRect
}

// Enumerate once while the frozen desktop is still unobstructed. Preserve
// front-to-back order and send only bitmap coordinates to the picker.
func windowTargets(layout captureLayout) []PickerRect {
	scan := &windowScan{layout: layout, self: windows.GetCurrentProcessId()}
	// EnumWindows holds the address across Go callbacks. A callback can grow
	// the goroutine stack and otherwise leave Windows updating a stale slice.
	var pin runtime.Pinner
	pin.Pin(scan)
	defer pin.Unpin()
	if err := windows.EnumWindows(enumTarget, unsafe.Pointer(scan)); err != nil {
		return nil
	}
	return scan.rects
}

func collectWindow(h uintptr, scan *windowScan) uintptr {
	const (
		exStyle     = ^uintptr(19) // GWL_EXSTYLE
		transparent = 0x20
		layered     = 0x80000
		noActivate  = 0x08000000
		cloaked     = 14 // DWMWA_CLOAKED
		frameBounds = 9  // DWMWA_EXTENDED_FRAME_BOUNDS
	)
	if visible, _, _ := snapVisible.Call(h); visible == 0 {
		return 1
	}
	if minimized, _, _ := snapMinimized.Call(h); minimized != 0 {
		return 1
	}
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(windows.HWND(h), &pid); err != nil || pid == scan.self {
		return 1
	}
	style, _, _ := snapStyle.Call(h, exStyle)
	if style&(transparent|noActivate) != 0 {
		return 1
	}
	if style&layered != 0 {
		var alpha byte
		var flags uint32
		if ok, _, _ := snapLayered.Call(h, 0, uintptr(unsafe.Pointer(&alpha)), uintptr(unsafe.Pointer(&flags))); ok != 0 && flags&2 != 0 && alpha == 0 {
			return 1
		}
	}
	var class [128]uint16
	_, _ = windows.GetClassName(windows.HWND(h), &class[0], int32(len(class)))
	switch windows.UTF16ToString(class[:]) {
	case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd", "tooltips_class32", "SysShadow", "#32768":
		return 1
	}
	var hidden uint32
	snapAttribute.Call(h, cloaked, uintptr(unsafe.Pointer(&hidden)), unsafe.Sizeof(hidden))
	if hidden != 0 {
		return 1
	}

	// DWM excludes invisible resize margins and the drop shadow.
	var bounds windows.Rect
	hr, _, _ := snapAttribute.Call(h, frameBounds, uintptr(unsafe.Pointer(&bounds)), unsafe.Sizeof(bounds))
	if hr != 0 || bounds.Right <= bounds.Left || bounds.Bottom <= bounds.Top {
		if ok, _, _ := getWindowRect.Call(h, uintptr(unsafe.Pointer(&bounds))); ok == 0 {
			return 1
		}
	}
	r := image.Rect(int(bounds.Left), int(bounds.Top), int(bounds.Right), int(bounds.Bottom))
	maximized, _, _ := snapMaximized.Call(h)
	if target, ok := scan.layout.windowRect(r, maximized != 0); ok {
		scan.rects = append(scan.rects, target)
	}
	return 1
}

// A partially offscreen window can extend into a gap in a staggered desk.
// A maximized frame may also overhang the neighboring screen by a few pixels.
func (l captureLayout) windowRect(r image.Rectangle, maximized bool) (PickerRect, bool) {
	var visible image.Rectangle
	for _, m := range l.screens {
		part := r.Intersect(m.bounds)
		if !maximized {
			visible = visible.Union(part)
		} else if part.Dx()*part.Dy() > visible.Dx()*visible.Dy() {
			visible = part
		}
	}
	if visible.Dx() < 16 || visible.Dy() < 16 {
		return PickerRect{}, false
	}
	return pickerRect(visible.Sub(l.bounds.Min)), true
}
