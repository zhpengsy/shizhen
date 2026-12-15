package desktop

import (
	"fmt"
	"image"
	"math"
	"unsafe"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
)

var (
	borderUser      = windows.NewLazySystemDLL("user32.dll")
	borderGDI       = windows.NewLazySystemDLL("gdi32.dll")
	registerClass   = borderUser.NewProc("RegisterClassW")
	unregisterClass = borderUser.NewProc("UnregisterClassW")
	defaultProc     = borderUser.NewProc("DefWindowProcW")
	createWindow    = borderUser.NewProc("CreateWindowExW")
	destroyWindow   = borderUser.NewProc("DestroyWindow")
	setAlpha        = borderUser.NewProc("SetLayeredWindowAttributes")
	setAffinity     = borderUser.NewProc("SetWindowDisplayAffinity")
	setWindowPos    = borderUser.NewProc("SetWindowPos")
	setClassLong    = borderUser.NewProc("SetClassLongPtrW")
	redrawWindow    = borderUser.NewProc("RedrawWindow")
	newBrush        = borderGDI.NewProc("CreateSolidBrush")
	deleteBrush     = borderGDI.NewProc("DeleteObject")
)

const (
	RecordingColor = 0x5244fa // COLORREF, #fa4452
	ScrollColor    = 0xff8731 // #3187ff
	pausedColor    = 0x57bdff // #ffbd57
)

// Use the same physical coordinates as BitBlt, including negative origins.
// Keep the whole line outside the movie wherever there is room. At the
// edge of the monitor, fold just the missing pixels back onto the screen.
func borderRects(r, screen image.Rectangle, scale float64) [4]image.Rectangle {
	t := max(2, int(math.Round(2*scale)))
	box := r.Inset(-t).Intersect(screen)
	x, y, right, bottom := box.Min.X, box.Min.Y, box.Max.X, box.Max.Y
	return [4]image.Rectangle{
		image.Rect(x, y, right, y+t),
		image.Rect(x, bottom-t, right, bottom),
		image.Rect(x, y+t, x+t, bottom-t),
		image.Rect(right-t, y+t, right, bottom-t),
	}
}

// Four narrow native windows need no full-screen overlay or per-frame
// painting. MyGo owns their message loop. Only one job can run at a time.
type Border struct {
	module windows.Handle
	atom   uintptr
	edges  [4]uintptr
	paused bool
}

func ShowBorder(monitor Monitor, bounds, r image.Rectangle, color uintptr) (*Border, error) {
	b := &Border{}
	var err error
	screen := monitor.Bounds
	if !r.In(screen) {
		screen = bounds
	}
	mygo.RunOnMain(func() {
		err = b.open(r, screen, monitor.Display.ScaleFactor, color)
		if err != nil {
			b.Close()
		}
	})
	if err != nil {
		return nil, fmt.Errorf("无法显示选区边框 (%w)", err)
	}
	return b, nil
}

// open, setPaused and close all run on the UI thread.
func (b *Border) open(r, screen image.Rectangle, scale float64, color uintptr) error {
	const (
		moduleUnchangedRefcount = 2
		popup                   = 0x80000000
		topmost                 = 0x8
		transparent             = 0x20
		toolWindow              = 0x80
		layered                 = 0x80000
		noActivate              = 0x08000000
		excludeFromCapture      = 0x11
	)
	if err := windows.GetModuleHandleEx(moduleUnchangedRefcount, nil, &b.module); err != nil {
		return err
	}
	name, _ := windows.UTF16PtrFromString("Shizhen.RecordingBorder")
	brush, _, err := newBrush.Call(color)
	if brush == 0 {
		return err
	}
	// WNDCLASSW. DefWindowProc fills each strip with the class brush.
	class := struct {
		style                    uint32
		proc                     uintptr
		classExtra, windowExtra  int32
		instance                 windows.Handle
		icon, cursor, background uintptr
		menu, name               *uint16
	}{proc: defaultProc.Addr(), instance: b.module, background: brush, name: name}
	b.atom, _, err = registerClass.Call(uintptr(unsafe.Pointer(&class)))
	if b.atom == 0 {
		deleteBrush.Call(brush)
		return err
	}
	for i, edge := range borderRects(r, screen, scale) {
		// WS_EX_LAYERED + WS_EX_TRANSPARENT passes mouse input to other
		// processes, even over the colored pixels.
		h, _, err := createWindow.Call(topmost|transparent|toolWindow|layered|noActivate,
			b.atom, 0, popup, uintptr(edge.Min.X), uintptr(edge.Min.Y), uintptr(edge.Dx()), uintptr(edge.Dy()),
			0, 0, uintptr(b.module), 0)
		if h == 0 {
			return err
		}
		b.edges[i] = h
		if ok, _, err := setAlpha.Call(h, 0, 255, 2); ok == 0 { // LWA_ALPHA
			return err
		}
		if ok, _, err := setAffinity.Call(h, excludeFromCapture); ok == 0 && edge.Overlaps(r) {
			return err
		}
	}
	const showNoActivate = 0x40 | 0x10 | 0x02 | 0x01 // SWP_SHOWWINDOW | NOACTIVATE | NOMOVE | NOSIZE
	for _, h := range b.edges {
		if ok, _, err := setWindowPos.Call(h, ^uintptr(0), 0, 0, 0, 0, showNoActivate); ok == 0 {
			return err
		}
	}
	return nil
}

func (b *Border) Paused() bool { return b.paused }

func (b *Border) SetPaused(paused bool) {
	if paused == b.paused {
		return
	}
	color := uintptr(RecordingColor)
	if paused {
		color = pausedColor
	}
	brush, _, _ := newBrush.Call(color)
	if brush == 0 {
		return
	}
	const background = ^uintptr(9) // GCLP_HBRBACKGROUND (-10)
	old, _, _ := setClassLong.Call(b.edges[0], background, brush)
	if old == 0 {
		deleteBrush.Call(brush)
		return
	}
	b.paused = paused
	for _, h := range b.edges {
		const repaint = 0x01 | 0x04 | 0x100 // RDW_INVALIDATE | ERASE | UPDATENOW
		redrawWindow.Call(h, 0, 0, repaint)
	}
	deleteBrush.Call(old)
}

func (b *Border) Close() {
	for _, h := range b.edges {
		if h != 0 {
			destroyWindow.Call(h)
		}
	}
	if b.atom != 0 {
		// Windows releases the current background brush with the class.
		unregisterClass.Call(b.atom, uintptr(b.module))
	}
}
