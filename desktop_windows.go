package main

import (
	"errors"
	"fmt"
	"image"
	"unsafe"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"

	"jietuluping/internal/capture"
)

// MyGo positions the small floating controls in logical units. BitBlt and
// the selection bitmap use physical pixels, including negative coordinates.
type monitor struct {
	display mygo.Display
	bounds  image.Rectangle
	work    image.Rectangle
}

type captureLayout struct {
	screens []monitor // The screen under the cursor at launch comes first.
	bounds  image.Rectangle
}

type PickerRect struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

type PickerScreen struct {
	Bounds   PickerRect `json:"bounds"`
	WorkArea PickerRect `json:"workArea"`
}

func pickerRect(r image.Rectangle) PickerRect {
	return PickerRect{r.Min.X, r.Min.Y, r.Dx(), r.Dy()}
}

func desktopLayout(span bool) (captureLayout, error) {
	return layoutAt(mygo.Screen.CursorScreenPoint(), span)
}

func layoutAt(cursor mygo.Point, span bool) (captureLayout, error) {
	displays := mygo.Screen.Displays()
	screens := make([]monitor, 0, len(displays))
	for _, d := range displays {
		r, work, err := capture.MonitorBounds(d.ID)
		if err != nil {
			return captureLayout{}, err
		}
		screens = append(screens, monitor{display: d, bounds: r, work: work})
	}
	return layoutFor(screens, cursor, span)
}

func layoutFor(screens []monitor, cursor mygo.Point, span bool) (captureLayout, error) {
	if len(screens) == 0 {
		return captureLayout{}, errors.New("找不到可用显示器")
	}
	active := 0
	for i, m := range screens {
		b := m.display.Bounds
		if cursor.X >= b.X && cursor.X < b.X+b.Width && cursor.Y >= b.Y && cursor.Y < b.Y+b.Height {
			active = i
			break
		}
		if m.display.Primary {
			active = i
		}
	}
	first := screens[active]
	if !span {
		return captureLayout{screens: []monitor{first}, bounds: first.bounds}, nil
	}
	l := captureLayout{screens: []monitor{first}, bounds: first.bounds}
	for i, m := range screens {
		if i != active {
			l.screens = append(l.screens, m)
			l.bounds = l.bounds.Union(m.bounds)
		}
	}
	return l, nil
}

// The crop may include the taskbar. Controls must stay in the work area
// even for a single display. Both rectangles start at the bitmap origin.
func (l captureLayout) pickerScreens() []PickerScreen {
	out := make([]PickerScreen, 0, len(l.screens))
	for _, m := range l.screens {
		out = append(out, PickerScreen{
			Bounds:   pickerRect(m.bounds.Sub(l.bounds.Min)),
			WorkArea: pickerRect(m.work.Sub(l.bounds.Min)),
		})
	}
	return out
}

// Only live capture needs desktop coordinates. For a selection spanning
// screens, keep the floating controls on the one containing the most pixels.
func (j *job) liveRect(crop image.Rectangle) image.Rectangle {
	r := crop.Add(j.layout.bounds.Min)
	best := 0
	for _, m := range j.layout.screens {
		part := r.Intersect(m.bounds)
		if pixels := part.Dx() * part.Dy(); pixels > best {
			j.screen, best = m, pixels
		}
	}
	return r
}

var getWindowRect = borderUser.NewProc("GetWindowRect")

func placePicker(w *mygo.Window, r image.Rectangle) error {
	return placePixelWindow(w, r, "框选")
}

func windowPixels(w *mygo.Window) (image.Rectangle, error) {
	var actual windows.Rect
	if ok, _, e := getWindowRect.Call(w.NativeHandle(), uintptr(unsafe.Pointer(&actual))); ok == 0 {
		return image.Rectangle{}, e
	}
	return image.Rect(int(actual.Left), int(actual.Top), int(actual.Right), int(actual.Bottom)), nil
}

// A rectangle in MyGo's logical units cannot always represent the physical
// bounds of several displays with different scales. Place the frameless
// window in pixels and reapply once if WM_DPICHANGED adjusted its size.
func placePixelWindow(w *mygo.Window, r image.Rectangle, name string) error {
	var err error
	mygo.RunOnMain(func() {
		const noZOrderOrActivate = 0x0004 | 0x0010
		h := w.NativeHandle()
		for range 2 {
			if ok, _, e := setWindowPos.Call(h, 0, uintptr(r.Min.X), uintptr(r.Min.Y), uintptr(r.Dx()), uintptr(r.Dy()), noZOrderOrActivate); ok == 0 {
				err = fmt.Errorf("无法定位%s窗口 (%w)", name, e)
				return
			}
			actual, e := windowPixels(w)
			if e != nil {
				err = fmt.Errorf("无法读取%s窗口位置 (%w)", name, e)
				return
			}
			if actual == r {
				return
			}
		}
		err = fmt.Errorf("%s窗口与目标尺寸不一致，请重试", name)
	})
	return err
}
