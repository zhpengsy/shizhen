package picker

import (
	"bytes"
	"image"
	"image/draw"
	"runtime"
	"testing"
	"weak"

	"github.com/egoist/mygo/ui"

	"jietuluping/internal/desktop"
	"jietuluping/internal/testkit"
	"jietuluping/internal/widget"
)

func button(t *testing.T, v *ui.Tester, e *Editor, key string) {
	t.Helper()
	for _, h := range e.targets {
		if h.key == key {
			v.ClickAt(widget.Point(h.rect.X+h.rect.W/2, h.rect.Y+h.rect.H/2))
			return
		}
	}
	t.Fatal("missing toolbar control", key, e.area, e.tool)
}

func TestPickerTheme(t *testing.T) {
	src := testkit.Pattern(960, 640)
	capture := func(dark bool) *image.RGBA {
		var result Choice
		e := New(State{Kind: "shot", Copy: true}, src, func(c Choice) error { result = c; return nil }, nil)
		v := ui.NewTester(e.View, 960, 640)
		defer v.Close()
		v.SetDark(dark)
		v.Drag(widget.Point(60, 60), widget.Point(900, 450))
		button(t, v, e, "number")
		button(t, v, e, "color6")
		v.ClickAt(widget.Point(270, 220))
		button(t, v, e, "pen")
		v.Drag(widget.Point(120, 250), widget.Point(432, 339))
		v.MoveTo(widget.Point(933, 551))
		img := v.Image()
		bg := img.RGBAAt(int(e.bar.X+10), int(e.bar.Y+3))
		if (bg.R < 120) != dark {
			t.Fatal("wrong toolbar theme", dark, bg)
		}
		if dark {
			testkit.Snapshot(t, "picker-dark", img)
		}
		button(t, v, e, "finish")
		if result.Edited == nil {
			t.Fatal("no edited image")
		}
		return result.Edited
	}
	light, dark := capture(false), capture(true)
	if light.Rect != dark.Rect || !bytes.Equal(light.Pix, dark.Pix) {
		t.Fatal("interface colors changed the screenshot")
	}
}

func TestNativePicker(t *testing.T) {
	src := testkit.Pattern(960, 640)
	state := State{Kind: "shot", Picker: 12, Copy: true, Windows: []desktop.PickerRect{{X: 80, Y: 55, W: 680, H: 370}, {X: 310, Y: 200, W: 620, H: 412}}, Cursor: &desktop.PickerPoint{X: 92, Y: 90}}
	var choice Choice
	e := New(state, src, func(c Choice) error { choice = c; return nil }, func() { t.Fatal("unexpected cancel") })
	v := ui.NewTester(e.View, 960, 640)
	defer v.Close()
	if e.hover != state.Windows[0].Pixels() {
		t.Fatal(e.hover)
	}
	v.MoveTo(widget.Point(770, 410))
	if e.hover != state.Windows[1].Pixels() {
		t.Fatal("did not track second window", e.hover)
	}
	v.MoveTo(widget.Point(510, 319))
	if e.hover != state.Windows[0].Pixels() {
		t.Fatal("stack order", e.hover)
	}
	v.ClickAt(widget.Point(510, 319))
	if e.area != state.Windows[0].Pixels() {
		t.Fatal("did not lock", e.area)
	}
	button(t, v, e, "reset")
	v.Drag(widget.Point(62, 40), widget.Point(904, 460))
	if e.area != image.Rect(62, 40, 904, 460) {
		t.Fatal("drag selection", e.area)
	}
	button(t, v, e, "pen")
	v.Drag(widget.Point(115, 110), widget.Point(250, 140))
	v.Key(0, ui.KeyH)
	v.Drag(widget.Point(205, 168), widget.Point(307, 168))
	button(t, v, e, "mosaic")
	v.Drag(widget.Point(350, 164), widget.Point(350, 210))
	if len(e.marks) != 2 {
		t.Fatal("empty mosaic entered the undo stack")
	}
	v.Drag(widget.Point(350, 164), widget.Point(472, 229))
	button(t, v, e, "brush")
	v.Drag(widget.Point(490, 230), widget.Point(605, 312))
	v.MoveTo(widget.Point(665, 210))
	if !e.hasTip || len(e.marks) != 4 {
		t.Fatalf("brush preview %v marks %d", e.hasTip, len(e.marks))
	}
	testkit.Snapshot(t, "editor", v.Image())
	v.Key(0, ui.KeyV)
	if e.hasTip {
		t.Fatal("brush remained after switching to selection")
	}
	v.Key(0, ui.KeyP)
	if !e.hasTip {
		t.Fatal("keyboard shortcut did not show brush size")
	}
	v.Key(ui.Ctrl, ui.KeyZ)
	if len(e.marks) != 3 {
		t.Fatal("undo")
	}
	v.Key(ui.Ctrl, ui.KeyY)
	v.Key(0, ui.KeyT)
	v.ClickAt(widget.Point(300, 332))
	v.Type("原生标注")
	v.Key(0, ui.KeyEnter)
	if len(e.marks) != 5 || e.marks[4].text != "原生标注" {
		t.Fatal("text", len(e.marks), e.input.Peek())
	}
	for _, k := range []ui.Key{ui.KeyR, ui.KeyO, ui.KeyA} {
		v.Key(0, k)
		v.Drag(widget.Point(539, 68), widget.Point(716, 157))
	}
	v.Key(0, ui.KeyN)
	v.ClickAt(widget.Point(721, 275))
	v.Key(0, ui.KeyV)
	v.Drag(widget.Point(721, 275), widget.Point(701, 256))
	if e.focus != 8 || e.marks[e.focus].shift != image.Pt(-20, -19) {
		t.Fatal("move number", e.focus, len(e.marks))
	}
	v.Key(0, ui.KeyDelete)
	if len(e.marks) != 8 {
		t.Fatal("delete")
	}
	button(t, v, e, "finish")
	if choice.Picker != 12 || choice.Action != "finish" || choice.Edited == nil {
		t.Fatal("no export", choice)
	}
	sel, err := choice.Validate("shot", src.Rect.Size())
	if err != nil {
		t.Fatal(err)
	}
	edited := sel.Crop(src)
	testkit.Snapshot(t, "export", edited)
	if edited.At(0, 0) != src.At(62, 40) {
		t.Fatal("transparent pixels lost", edited.At(0, 0), src.At(62, 40))
	}
	if edited.At(115-62, 110-40) == src.At(115, 110) {
		t.Fatal("pen missing")
	}
	if edited.At(364-62, 180-40) == src.At(364, 180) {
		t.Fatal("mosaic missing")
	}
	if edited.At(665-62, 210-40) != src.At(665, 210) {
		t.Fatal("cursor exported")
	}
}

func TestDPIAndTaskbar(t *testing.T) {
	src := testkit.Pattern(1920, 1080)
	e := New(State{Kind: "shot", Full: true, Screens: []desktop.PickerScreen{
		{Bounds: desktop.PickerRect{X: 0, Y: 0, W: 1920, H: 1080}, WorkArea: desktop.PickerRect{X: 0, Y: 0, W: 1920, H: 1032}},
	}}, src, nil, nil)
	v := ui.NewTester(e.View, 1280, 720)
	defer v.Close()
	v.SetScale(1.5)
	v.Key(0, ui.KeyR)
	for _, h := range e.targets {
		r := h.rect
		if r.Y+r.H > 688 || r.Y < 0 || r.X < 0 || r.X+r.W > 1280 {
			t.Fatal("toolbar offscreen", h)
		}
	}
	img := v.Image()
	for _, x := range []int{150, 430, 1001, 1411, 1627} {
		if img.At(x, 540) != src.At(x, 540) {
			t.Fatal("resampled pixel", x, img.At(x, 540), src.At(x, 540))
		}
	}
	e.state.Screens = []desktop.PickerScreen{{Bounds: desktop.PickerRect{X: 0, Y: 0, W: 960, H: 1080}, WorkArea: desktop.PickerRect{X: 0, Y: 0, W: 960, H: 1040}}, {Bounds: desktop.PickerRect{X: 960, Y: 0, W: 960, H: 1080}, WorkArea: desktop.PickerRect{X: 960, Y: 0, W: 960, H: 1020}}}
	e.area = image.Rect(920, 23, 1888, 1012)
	e.surface.Repaint()
	v.Frame()
	if e.bar.X < 640 || e.bar.Y+e.bar.H > 680 {
		t.Fatal("wrong screen", e.bar)
	}
}

func TestPickerPixelEdges(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 1.75, 2, 2.25} {
		e := &Editor{zoom: 1 / scale}
		for x := -1; x <= 4480; x++ {
			pt := e.pixel(float32(x)/scale, float32(4480-x)/scale)
			if pt != image.Pt(x, 4480-x) {
				t.Errorf("scale %v, physical x=%d mapped to %v", scale, x, pt)
				break
			}
		}
	}
	// A scaled still isn't tied to one physical pixel. Fractional points
	// inside its last column must still hit the image.
	e := &Editor{state: State{Existing: true}, zoom: 2}
	if pt := e.pixel(199.75, -0.25); pt != image.Pt(99, -1) {
		t.Fatal("resized still", pt)
	}
}

func TestPickerRelease(t *testing.T) {
	src := testkit.Pattern(960, 640)
	pixels := weak.Make(&src.Pix[0])
	var crop image.Image
	e := New(State{Kind: "shot", Full: true}, src, func(c Choice) error {
		sel, err := c.Validate("shot", src.Bounds().Size())
		if err == nil {
			crop = sel.Crop(src)
		}
		return err
	}, nil)
	v := ui.NewTester(e.View, 960, 640)
	tile := e.sourceTiles[image.Point{}]
	v.Key(0, ui.KeyEnter)
	v.Close()
	e.Release()
	if tile == nil || crop == nil || crop.At(40, 50) != src.At(40, 50) {
		t.Fatal("releasing the editor damaged the submitted pixels")
	}
	// Simulate a renderer still retaining the last draw command.
	src, crop = nil, nil
	runtime.GC()
	if pixels.Value() != nil {
		t.Fatal("closed picker retained the source pixels")
	}
	runtime.KeepAlive(tile)
	runtime.KeepAlive(e)
}

func TestOffsetScreenSelection(t *testing.T) {
	left := desktop.PickerRect{Y: 128, W: 480, H: 320}
	right := desktop.PickerRect{X: 480, W: 600, H: 450}
	var result Choice
	e := New(State{Kind: "shot", Screens: []desktop.PickerScreen{
		{Bounds: left, WorkArea: left}, {Bounds: right, WorkArea: right},
	}}, testkit.Pattern(1080, 450), func(c Choice) error { result = c; return nil }, nil)
	e.area = image.Rect(155, 35, 367, 110)
	if err := e.finish("copy"); err == nil || result.Action != "" {
		t.Fatal("copied an empty gap between monitors")
	}
	e.area = image.Rect(410, 35, 524, 150)
	if err := e.finish("copy"); err != nil || result.W != 114 || result.H != 115 {
		t.Fatal("cross-monitor selection was cropped", result, err)
	}
}

func TestSizeBadgeAvoidsToolbar(t *testing.T) {
	e := New(State{Kind: "shot"}, testkit.Pattern(960, 640), nil, nil)
	v := ui.NewTester(e.View, 960, 640)
	defer v.Close()
	v.Drag(widget.Point(140, 490), widget.Point(500, 599))
	for _, key := range []string{"width", "height"} {
		r := e.ButtonBounds(key)
		if r.W == 0 || r.Intersect(e.bar).W > 0 {
			t.Fatal("size field covered by toolbar", key, r, e.bar)
		}
	}
	button(t, v, e, "width")
	v.Type("240")
	v.Key(0, ui.KeyEnter)
	if e.area.Dx() != 240 {
		t.Fatal("size field not reachable", e.area)
	}
	testkit.Snapshot(t, "bottom", v.Image())
}

func TestNativeVideoArea(t *testing.T) {
	var choice Choice
	e := New(State{Kind: "video", GIF: true}, testkit.Pattern(960, 640), func(c Choice) error { choice = c; return nil }, nil)
	v := ui.NewTester(e.View, 960, 640)
	defer v.Close()
	v.Drag(widget.Point(88, 91), widget.Point(837, 478))
	if e.area.Size() != image.Pt(748, 386) {
		t.Fatal(e.area)
	}
	button(t, v, e, "width")
	v.Key(ui.Ctrl, ui.KeyA)
	v.Type("99999")
	button(t, v, e, "record")
	if choice.Action != "" || e.input.Peek() == nil || e.notice == "" || e.area.Dx() != 748 {
		t.Fatal("invalid width silently recorded the previous selection", choice, e.notice, e.area)
	}
	v.Key(ui.Ctrl, ui.KeyA)
	v.Type("610")
	v.Key(0, ui.KeyEnter)
	if e.area.Dx() != 610 || e.notice != "" || e.input.Peek() != nil {
		t.Fatal(e.area, e.input.Peek())
	}
	testkit.Snapshot(t, "area", v.Image())
	button(t, v, e, "record")
	if choice.W != 610 || choice.Action != "record" {
		t.Fatal(choice)
	}
}

func TestNativeLong(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 340, 12000))
	draw.Draw(src, src.Rect, image.White, image.Point{}, draw.Src)
	e := New(State{Kind: "shot", Long: true, Full: true}, src, func(c Choice) error { return nil }, nil)
	v := ui.NewTester(e.View, 900, 660)
	defer v.Close()
	v.Scroll(widget.Point(425, 346), 0, 520)
	if e.offset == 0 {
		t.Fatal("long image cannot scroll")
	}
	var track ui.Rect
	for _, h := range e.targets {
		if h.key == "range" {
			track = h.rect
		}
	}
	if track.H == 0 {
		t.Fatal("no scrollbar")
	}
	thumb := e.scrollThumb(track)
	grip := widget.Point(thumb.X+5, thumb.Y+thumb.H-3)
	before := e.offset
	v.ClickAt(grip)
	if widget.Abs(widget.Round(e.offset-before)) > 1 {
		t.Fatal("scrollbar jumped on press", before, e.offset)
	}
	v.Drag(grip, widget.Point(grip.X, track.Y+track.H-1))
	if e.offset != e.limit {
		t.Fatal("cannot reach last row", e.offset, e.limit)
	}
	button(t, v, e, "fit")
	if !e.fit || e.viewport.H > e.clip.H+1 {
		t.Fatal("long image fit", e.viewport)
	}
	button(t, v, e, "fit")
	if e.offset != e.limit || e.offset <= 0 {
		t.Fatal("lost reading position")
	}
	v.Key(0, ui.KeyHome)
	v.Key(0, ui.KeyPageDown)
	if e.offset <= 0 || e.offset >= e.clip.H {
		t.Fatal("expected page overlap", e.offset)
	}
	v.Key(0, ui.KeyEnd)
	if e.offset != e.limit {
		t.Fatal("cannot jump to bottom")
	}
	if e.finish("scroll") == nil {
		t.Fatal("repeat stitch")
	}
}

func TestBrushAndTileEdges(t *testing.T) {
	src := testkit.Pattern(2331, 1208)
	ed := New(State{Kind: "shot", Full: true}, src, nil, nil)
	ed.tool = "pen"
	m := ed.startMark(image.Pt(1987, 993))
	m.extend(image.Pt(2160, 1105), false, src)
	r := src.Rect
	layer := image.NewRGBA(r)
	paintInk(layer, []*mark{m}, r)
	for x := 1992; x < 2150; x++ {
		y := 993 + (x-1987)*112/173
		if layer.RGBAAt(x, y).A < 100 {
			t.Fatalf("gap at %d,%d", x, y)
		}
	}
	m.shift = image.Pt(-173, -116)
	if !m.hit(m.shift.Add(image.Pt(2048, 1033)), 3) || m.hit(image.Pt(2048, 1033), 3) {
		t.Fatal("wrong hit test after moving across patch boundaries")
	}
	ed.tool = "mosaic"
	ed.maskBrush = true
	m = ed.startMark(image.Pt(40, 65))
	m.extend(image.Pt(1450, 930), false, src)
	count := len(m.pixels.seen)
	for range 25 {
		m.extend(m.to, false, src)
	}
	if len(m.pixels.seen) != count {
		t.Fatal("stationary input dirtied more blocks")
	}
	if len(m.pixels.tiles) >= 45 {
		t.Fatal("allocated patches outside stroke", len(m.pixels.tiles))
	}
}

func TestBrushShortcuts(t *testing.T) {
	src := testkit.Pattern(800, 1900)
	e := New(State{Kind: "shot", Full: true, Long: true}, src, nil, nil)
	v := ui.NewTester(e.View, 940, 720)
	defer v.Close()
	pt := widget.Point(340, 224)
	for _, key := range []ui.Key{ui.KeyP, ui.KeyH, ui.KeyM} {
		v.Key(0, key)
		v.MoveTo(pt)
		v.HoldModifiers(ui.Ctrl)
		v.Scroll(pt, 0, -120)
		v.Scroll(pt, 0, -120)
		if e.weight != 2 || e.offset != 0 || !e.hasTip {
			t.Fatal("zoom stroke without scrolling", key, e.weight, e.offset)
		}
		v.Scroll(pt, 0, 120)
		v.HoldModifiers(0)
		if e.weight != 1 || e.offset != 0 {
			t.Fatal("decrease stroke", key, e.weight, e.offset)
		}
	}
	button(t, v, e, "brush")
	v.Drag(pt, widget.Point(450, 224))
	v.Key(0, ui.KeyV)
	v.ClickAt(pt)
	original := e.marks[0]
	v.Key(0, ui.KeyLeft)
	v.Key(ui.Shift, ui.KeyDown)
	if e.focus != 0 || e.area != src.Rect || e.marks[0].shift != image.Pt(-1, 10) || original.shift != (image.Point{}) {
		t.Fatal("arrow keys should move only the chosen annotation", e.area, e.focus, e.marks[0].shift)
	}
	v.Key(ui.Ctrl, ui.KeyZ)
	if e.marks[0].shift != image.Pt(-1, 0) {
		t.Fatal("nudge not undoable")
	}
	v.Scroll(pt, 0, 120)
	if e.offset <= 0 {
		t.Fatal("normal long image scroll stopped working")
	}
}

func TestSelectionGestures(t *testing.T) {
	src := testkit.Pattern(840, 610)
	var c Choice
	e := New(State{Kind: "shot", Windows: []desktop.PickerRect{{X: 90, Y: 60, W: 640, H: 410}}}, src, func(choice Choice) error { c = choice; return nil }, nil)
	v := ui.NewTester(e.View, 840, 610)
	defer v.Close()
	v.MoveTo(widget.Point(170, 150))
	if e.hover.Empty() {
		t.Fatal("absent snap target")
	}
	v.HoldModifiers(ui.Alt)
	v.MoveTo(widget.Point(175, 140))
	if !e.hover.Empty() {
		t.Fatal("Alt did not suppress snap")
	}
	v.HoldModifiers(0)
	v.Drag(widget.Point(125, 130), widget.Point(665, 399))
	if e.area != image.Rect(125, 130, 665, 399) {
		t.Fatal("free selection lost to snap", e.area)
	}
	v.Drag(widget.Point(665, 220), widget.Point(681, 220))
	if e.area.Max.X != 681 {
		t.Fatal("edge resize", e.area)
	}
	v.Drag(widget.Point(152, 218), widget.Point(212, 228))
	if e.area != image.Rect(185, 140, 741, 409) {
		t.Fatal("move", e.area)
	}
	v.Key(ui.Shift, ui.KeyUp)
	if e.area.Min.Y != 130 {
		t.Fatal("nudge")
	}
	v.Key(0, ui.KeyL)
	if c.Action != "scroll" || c.W != 556 || c.H != 269 {
		t.Fatal("scroll pick", c)
	}
}
