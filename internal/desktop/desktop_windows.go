// Package desktop maps Windows displays, physical pixels and native window bounds.
package desktop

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
type Monitor struct {
	Display mygo.Display
	Bounds  image.Rectangle
	Work    image.Rectangle
}

type Layout struct {
	Screens []Monitor // The screen under the cursor at launch comes first.
	Bounds  image.Rectangle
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

func Current(span bool) (Layout, error) {
	return LayoutAt(mygo.Screen.CursorScreenPoint(), span)
}

func LayoutAt(cursor mygo.Point, span bool) (Layout, error) {
	displays := mygo.Screen.Displays()
	screens := make([]Monitor, 0, len(displays))
	for _, d := range displays {
		r, work, err := capture.MonitorBounds(d.ID)
		if err != nil {
			return Layout{}, err
		}
		screens = append(screens, Monitor{Display: d, Bounds: r, Work: work})
	}
	return layoutFor(screens, cursor, span)
}

func layoutFor(screens []Monitor, cursor mygo.Point, span bool) (Layout, error) {
	if len(screens) == 0 {
		return Layout{}, errors.New("找不到可用显示器")
	}
	active := 0
	for i, m := range screens {
		b := m.Display.Bounds
		if cursor.X >= b.X && cursor.X < b.X+b.Width && cursor.Y >= b.Y && cursor.Y < b.Y+b.Height {
			active = i
			break
		}
		if m.Display.Primary {
			active = i
		}
	}
	first := screens[active]
	if !span {
		return Layout{Screens: []Monitor{first}, Bounds: first.Bounds}, nil
	}
	l := Layout{Screens: []Monitor{first}, Bounds: first.Bounds}
	for i, m := range screens {
		if i != active {
			l.Screens = append(l.Screens, m)
			l.Bounds = l.Bounds.Union(m.Bounds)
		}
	}
	return l, nil
}

// The crop may include the taskbar. Controls must stay in the work area
// even for a single display. Both rectangles start at the bitmap origin.
func (l Layout) PickerScreens() []PickerScreen {
	out := make([]PickerScreen, 0, len(l.Screens))
	for _, m := range l.Screens {
		out = append(out, PickerScreen{
			Bounds:   pickerRect(m.Bounds.Sub(l.Bounds.Min)),
			WorkArea: pickerRect(m.Work.Sub(l.Bounds.Min)),
		})
	}
	return out
}

// Only live capture needs desktop coordinates. For a selection spanning
// screens, keep the floating controls on the one containing the most pixels.
func (l Layout) LiveRect(crop image.Rectangle, current Monitor) (image.Rectangle, Monitor) {
	r := crop.Add(l.Bounds.Min)
	return r, l.MonitorFor(r, current)
}

// MonitorFor chooses the largest overlap in physical desktop pixels.
// Preserve the current monitor when a frame is temporarily off-screen.
func (l Layout) MonitorFor(r image.Rectangle, current Monitor) Monitor {
	best := 0
	for _, m := range l.Screens {
		part := r.Intersect(m.Bounds)
		if pixels := part.Dx() * part.Dy(); pixels > best {
			current, best = m, pixels
		}
	}
	return current
}

var getWindowRect = borderUser.NewProc("GetWindowRect")

func PlacePicker(w *mygo.Window, r image.Rectangle) error {
	return PlacePixelWindow(w, r, "框选")
}

func WindowPixels(w *mygo.Window) (image.Rectangle, error) {
	var actual windows.Rect
	if ok, _, e := getWindowRect.Call(w.NativeHandle(), uintptr(unsafe.Pointer(&actual))); ok == 0 {
		return image.Rectangle{}, e
	}
	return image.Rect(int(actual.Left), int(actual.Top), int(actual.Right), int(actual.Bottom)), nil
}

// A rectangle in MyGo's logical units cannot always represent the physical
// bounds of several displays with different scales. Place the frameless
// window in pixels and reapply once if WM_DPICHANGED adjusted its size.
func PlacePixelWindow(w *mygo.Window, r image.Rectangle, name string) error {
	var err error
	mygo.RunOnMain(func() {
		const noZOrderOrActivate = 0x0004 | 0x0010
		h := w.NativeHandle()
		for range 2 {
			if ok, _, e := setWindowPos.Call(h, 0, uintptr(r.Min.X), uintptr(r.Min.Y), uintptr(r.Dx()), uintptr(r.Dy()), noZOrderOrActivate); ok == 0 {
				err = fmt.Errorf("无法定位%s窗口 (%w)", name, e)
				return
			}
			actual, e := WindowPixels(w)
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

func (r PickerRect) Pixels() image.Rectangle { return image.Rect(r.X, r.Y, r.X+r.W, r.Y+r.H) }

// AllowForeground hands the initiating hotkey’s focus rights to the new window.
func AllowForeground(pid int) { borderUser.NewProc("AllowSetForegroundWindow").Call(uintptr(pid)) }
