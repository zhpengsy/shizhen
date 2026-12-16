package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/egoist/mygo"

	"jietuluping/internal/desktop"
	"jietuluping/internal/picker"
	"jietuluping/internal/testkit"
)

// Render generated pixels in an invisible, non-activating native picker.
// Use the actual monitor geometry but never capture the user's desktop.
func TestNativeDisplayPixels(t *testing.T) {
	if !testkit.Native() {
		t.Skip("requires the MyGo event loop")
	}
	layout, err := desktop.Current(true)
	if err != nil {
		t.Fatal(err)
	}
	check := func(bounds image.Rectangle, screens []desktop.PickerScreen) {
		t.Helper()
		src := testkit.Pattern(bounds.Dx(), bounds.Dy())
		var w *mygo.Window
		var e *picker.Editor
		mygo.RunOnMain(func() {
			e = picker.New(picker.State{Kind: "shot", Full: true, Screens: screens}, src, nil, nil)
			opts := pickerOptions(e.View)
			opts.DisableFocus, opts.IgnoreMouseEvents = true, true
			w = mygo.NewWindow(opts)
		})
		defer mygo.RunOnMain(func() { w.Destroy(); e.Release() })
		if err := desktop.PlacePicker(w, bounds); err != nil {
			t.Fatal(err)
		}
		data, err := w.CapturePage()
		if err != nil || w.IsVisible() {
			t.Fatal("hidden render", err)
		}
		frame, err := png.Decode(bytes.NewReader(data))
		if err != nil || frame.Bounds() != src.Rect {
			t.Fatal("wrong physical size", bounds, err)
		}
		for _, screen := range screens {
			r := screen.WorkArea.Pixels()
			for x := r.Min.X + 20; x < r.Max.X-20; x += 113 {
				y := r.Min.Y + r.Dy()/2
				if color.RGBAModel.Convert(frame.At(x, y)) != src.At(x, y) {
					t.Fatalf("resampled pixel at %v in %v", image.Pt(x, y), bounds)
				}
			}
		}
	}
	for _, m := range layout.Screens {
		t.Logf("monitor %v work %v scale %.2f", m.Bounds, m.Work, m.Display.ScaleFactor)
		single := desktop.Layout{Bounds: m.Bounds, Screens: []desktop.Monitor{m}}
		check(m.Bounds, single.PickerScreens())
	}
	if len(layout.Screens) > 1 {
		check(layout.Bounds, layout.PickerScreens())
	}
}
