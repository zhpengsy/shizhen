package main

import (
	"image"
	"runtime"
	"slices"
	"testing"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
)

// Vary the space left for native callbacks on a fresh goroutine's stack.
func scanAtDepth(layout captureLayout, depth int) []PickerRect {
	if depth == 0 {
		return windowTargets(layout)
	}
	var padding [384]byte
	found := scanAtDepth(layout, depth-1)
	runtime.KeepAlive(&padding)
	return found
}

func TestNativeWindowScan(t *testing.T) {
	if testStudio == nil {
		t.Skip("set SHIZHEN_NATIVE_TEST=1 to exercise live window enumeration")
	}
	layout, err := desktopLayout(true)
	if err != nil {
		t.Fatal(err)
	}
	// The foreground can be a system surface that EnumWindows never returns.
	// Collect raw handles separately from windowTargets, then probe the
	// reference rectangle outside the native callback.
	var handles []windows.HWND
	probe := windows.NewCallback(func(h, _ uintptr) uintptr {
		handles = append(handles, windows.HWND(h))
		return 1
	})
	if err := windows.EnumWindows(probe, nil); err != nil {
		t.Fatal(err)
	}
	rectFor := func(hwnd windows.HWND) PickerRect {
		scan := windowScan{layout: layout, self: windows.GetCurrentProcessId()}
		collectWindow(uintptr(hwnd), &scan)
		if len(scan.rects) == 0 {
			return PickerRect{}
		}
		return scan.rects[0]
	}
	hwnd := windows.GetForegroundWindow()
	var want PickerRect
	if slices.Contains(handles, hwnd) {
		want = rectFor(hwnd)
	}
	if want.W == 0 {
		t.Log("foreground unavailable, checking the first capturable desktop window")
		for _, h := range handles {
			if r := rectFor(h); r.W != 0 {
				hwnd, want = h, r
				break
			}
		}
	}
	if want.W == 0 {
		t.Skip("no capturable desktop window")
	}
	result := make(chan []PickerRect)
	for depth := range 40 {
		go func() { result <- scanAtDepth(layout, depth) }()
		if !slices.Contains(<-result, want) {
			if rectFor(hwnd) != want {
				t.Skip("reference window moved during test")
			}
			t.Fatalf("lost reference window during enumeration at stack depth %d", depth)
		}
	}
}

func TestDesktopLayout(t *testing.T) {
	// The logical and physical origins of each display agree here because
	// the smallest scale is 100%. Individual screen sizes still differ.
	screens := []monitor{
		{mygo.Display{ID: 1, ScaleFactor: 1.5, Bounds: mygo.Rectangle{X: -2160, Y: -540, Width: 1440, Height: 1080}}, image.Rect(-2160, -540, 0, 1080), image.Rect(-2100, -540, 0, 1080)},
		{mygo.Display{ID: 2, ScaleFactor: 1, Primary: true, Bounds: mygo.Rectangle{Width: 1920, Height: 1080}}, image.Rect(0, 0, 1920, 1080), image.Rect(0, 0, 1920, 1032)},
		{mygo.Display{ID: 3, ScaleFactor: 1.25, Bounds: mygo.Rectangle{X: 1920, Y: 180, Width: 1280, Height: 720}}, image.Rect(1920, 180, 3520, 1080), image.Rect(1920, 240, 3520, 1080)},
	}
	layout, err := layoutFor(screens, mygo.Point{X: 40, Y: 50}, true)
	if err != nil || layout.bounds != image.Rect(-2160, -540, 3520, 1080) {
		t.Fatalf("desktop bounds %v, err %v", layout.bounds, err)
	}
	want := []PickerScreen{
		{PickerRect{2160, 540, 1920, 1080}, PickerRect{2160, 540, 1920, 1032}},
		{PickerRect{0, 0, 2160, 1620}, PickerRect{60, 0, 2100, 1620}},
		{PickerRect{4080, 720, 1600, 900}, PickerRect{4080, 780, 1600, 840}},
	}
	if got := layout.pickerScreens(); !slices.Equal(got, want) {
		t.Fatalf("picker screens %v, want %v", got, want)
	}
	for _, tc := range []struct {
		crop, want image.Rectangle
		screen     int64
	}{
		{image.Rect(40, 30, 440, 330), image.Rect(-2120, -510, -1720, -210), 1},
		{image.Rect(2180, 560, 2640, 940), image.Rect(20, 20, 480, 400), 2},
		{image.Rect(4100, 755, 5620, 1525), image.Rect(1940, 215, 3460, 985), 3},
		{image.Rect(1700, 550, 2280, 690), image.Rect(-460, 10, 120, 150), 1},
	} {
		j := &job{layout: layout, screen: layout.screens[0]}
		if got := j.liveRect(tc.crop); got != tc.want || j.screen.display.ID != tc.screen {
			t.Errorf("crop %v became %v on screen %d", tc.crop, got, j.screen.display.ID)
		}
	}
	for _, tc := range []struct {
		cursor mygo.Point
		want   monitor
	}{
		{mygo.Point{X: -1600, Y: -300}, screens[0]},
		{mygo.Point{X: 0, Y: 0}, screens[1]},
		{mygo.Point{X: 1920, Y: 180}, screens[2]},
		{mygo.Point{X: 200, Y: -800}, screens[1]}, // outside the current desktop
	} {
		full, err := layoutFor(screens, tc.cursor, false)
		if err != nil || full.bounds != tc.want.bounds || len(full.screens) != 1 {
			t.Errorf("full screen at %v: %+v, %v", tc.cursor, full, err)
		}
		wantScreen := PickerScreen{pickerRect(tc.want.bounds.Sub(tc.want.bounds.Min)), pickerRect(tc.want.work.Sub(tc.want.bounds.Min))}
		if got := full.pickerScreens(); len(got) != 1 || got[0] != wantScreen {
			t.Errorf("single screen at %v: %+v, want %+v", tc.cursor, got, wantScreen)
		}
	}
	if _, err := layoutFor(nil, mygo.Point{}, true); err == nil {
		t.Error("accepted desktop without screens")
	}
}

func TestVerticallyStackedScreens(t *testing.T) {
	top := monitor{display: mygo.Display{Bounds: mygo.Rectangle{X: 160, Y: -900, Width: 1600, Height: 900}}, bounds: image.Rect(160, -900, 1760, 0)}
	bottom := monitor{display: mygo.Display{Primary: true, Bounds: mygo.Rectangle{Width: 1920, Height: 1080}}, bounds: image.Rect(0, 0, 1920, 1080)}
	layout, err := layoutFor([]monitor{bottom, top}, mygo.Point{X: 900, Y: -450}, true)
	if err != nil || layout.bounds != image.Rect(0, -900, 1920, 1080) || layout.screens[0] != top {
		t.Fatalf("top screen layout %+v, %v", layout, err)
	}
	j := job{layout: layout, screen: top}
	if got := j.liveRect(image.Rect(40, 1000, 540, 1300)); got != image.Rect(40, 100, 540, 400) || j.screen != bottom {
		t.Errorf("wrong bottom screen selection %v", got)
	}
}

func TestSnapWindowRect(t *testing.T) {
	left := monitor{bounds: image.Rect(-1920, -300, 0, 780)}
	right := monitor{bounds: image.Rect(0, 0, 2560, 1440)}
	layout := captureLayout{screens: []monitor{left, right}, bounds: left.bounds.Union(right.bounds)}
	for _, tc := range []struct {
		window    image.Rectangle
		maximized bool
		want      PickerRect
	}{
		{image.Rect(-2030, -420, -1800, -40), false, PickerRect{0, 0, 120, 260}},
		{image.Rect(-130, 120, 470, 300), false, PickerRect{1790, 420, 600, 180}},
		{image.Rect(80, -280, 800, 600), false, PickerRect{2000, 300, 720, 600}},
		{image.Rect(-6, -8, 2568, 1448), true, PickerRect{1920, 300, 2560, 1440}},
		{image.Rect(80, -280, 800, -160), false, PickerRect{}},
		{image.Rect(-1990, -100, -1916, 600), false, PickerRect{}},
	} {
		got, ok := layout.windowRect(tc.window, tc.maximized)
		if got != tc.want || ok != (tc.want.W > 0) {
			t.Errorf("window %v became %+v (%v), want %+v", tc.window, got, ok, tc.want)
		}
	}
}
