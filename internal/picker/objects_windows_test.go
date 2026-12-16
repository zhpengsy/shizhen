package picker

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"

	"jietuluping/internal/testkit"
	"jietuluping/internal/widget"
)

func TestObjectHandles(t *testing.T) {
	src := testkit.Pattern(960, 640)
	e := New(State{Kind: "shot"}, src, nil, nil)
	v := ui.NewTester(e.View, 960, 640)
	defer v.Close()
	pt := widget.Point
	v.Drag(pt(70, 55), pt(902, 510))
	area := e.area
	v.Key(0, ui.KeyR)
	v.Drag(pt(340, 262), pt(152, 151))
	v.Key(0, ui.KeyV)
	v.ClickAt(pt(340, 209))
	original := e.marks[0]
	if e.focus != 0 {
		t.Fatal("box not selected")
	}
	v.ClickAt(pt(343, 263))
	if len(e.undo) != 1 {
		t.Fatal("handle click changed drawing")
	}
	v.Drag(pt(343, 263), pt(413, 313))
	if e.marks[0].bounds() != image.Rect(152, 151, 410, 312) || e.area != area || original.bounds() != image.Rect(152, 151, 340, 262) {
		t.Fatal("resize must change only the selected box", e.marks[0], original, e.area)
	}
	button(t, v, e, "color4")
	button(t, v, e, "weight2")
	if e.marks[0].color != colors[4] || e.marks[0].width != 7 || e.color != 0 || e.weight != 1 {
		t.Fatal("style or tool defaults", e.marks[0])
	}
	v.PressButton(pt(410, 312), 0, 1)
	v.MoveTo(pt(550, 360))
	v.Key(0, ui.KeyEscape)
	v.ReleaseButton(pt(550, 360), 0)
	if e.marks[0].bounds().Max != image.Pt(410, 312) || len(e.undo) != 4 {
		t.Fatal("cancelled resize")
	}
	v.Key(ui.Ctrl, ui.KeyD)
	if len(e.marks) != 2 || e.focus != 1 || e.marks[1].shift != image.Pt(16, 16) {
		t.Fatal("duplicate")
	}
	v.Drag(pt(426, 239), pt(756, 239))
	testkit.Snapshot(t, "shape", v.Image())
	v.Key(ui.Ctrl, ui.KeyZ)
	v.Key(ui.Ctrl, ui.KeyZ)
	if len(e.marks) != 1 || e.marks[0].width != 7 {
		t.Fatal("drag or duplicate changed history")
	}
	v.Key(0, ui.KeyA)
	v.Drag(pt(520, 230), pt(660, 120))
	v.Key(0, ui.KeyV)
	v.ClickAt(pt(590, 175))
	v.Drag(pt(660, 120), pt(710, 163))
	v.Drag(pt(520, 230), pt(501, 281))
	if e.marks[1].to != image.Pt(710, 163) || e.marks[1].from != image.Pt(501, 281) {
		t.Fatal("arrow orientation", e.marks[1])
	}
	v.Key(0, ui.KeyM)
	v.Drag(pt(270, 355), pt(422, 423))
	v.Key(0, ui.KeyV)
	v.ClickAt(pt(310, 390))
	v.Drag(pt(422, 390), pt(519, 390))
	if e.marks[2].bounds().Dx() != 249 || e.area != area {
		t.Fatal("mask resize", e.marks[2])
	}
}

func TestTextObjectStyle(t *testing.T) {
	e := New(State{Kind: "shot"}, testkit.Pattern(960, 640), nil, nil)
	v := ui.NewTester(e.View, 960, 640)
	defer v.Close()
	pt := widget.Point
	v.Drag(pt(70, 55), pt(902, 510))
	v.Key(0, ui.KeyT)
	v.ClickAt(pt(180, 180))
	v.Type("hello")
	v.Key(0, ui.KeyEnter)
	v.Key(0, ui.KeyV)
	v.ClickAt(pt(185, 190))
	button(t, v, e, "color4")
	button(t, v, e, "weight2")
	original, steps := e.marks[0], len(e.undo)
	for _, key := range []ui.Key{ui.KeyEscape, ui.KeyEnter} {
		e.beginText(image.Point{}, 0)
		v.Frame()
		v.Key(0, key)
		if e.input.Peek() != nil || len(e.undo) != steps || e.color != 0 || e.weight != 1 {
			t.Fatal("unchanged text affected history or pen settings", e.color, e.weight)
		}
	}
	e.beginText(image.Point{}, 0)
	v.Frame()
	v.Key(ui.Ctrl, ui.KeyA)
	v.Type("edited")
	v.Key(0, ui.KeyEnter)
	if m := e.marks[0]; m.text != "edited" || m.weight != 2 || m.color != colors[4] || m.font != original.font || original.text != "hello" {
		t.Fatal("edit must retain the selected text's own style", m)
	}
	v.Key(ui.Ctrl, ui.KeyZ)
	if e.marks[0] != original {
		t.Fatal("could not undo text edit")
	}
	v.Key(0, ui.KeyN)
	v.ClickAt(pt(330, 158))
	v.Key(0, ui.KeyV)
	v.ClickAt(pt(330, 158))
	v.Key(ui.Ctrl, ui.KeyD)
	if len(e.marks) != 3 || e.marks[1].number != 1 || e.marks[2].number != 2 {
		t.Fatal("duplicate number must advance")
	}
}

func TestSelectionSize(t *testing.T) {
	e := New(State{Kind: "shot"}, testkit.Pattern(950, 630), nil, nil)
	v := ui.NewTester(e.View, 950, 630)
	defer v.Close()
	v.Drag(widget.Point(110, 85), widget.Point(870, 490))
	v.ClickAt(widget.Point(867, 489))
	if e.area != image.Rect(110, 85, 870, 490) {
		t.Fatal("press shifted edge", e.area)
	}
	button(t, v, e, "width")
	v.Type("537")
	v.Key(0, ui.KeyEnter)
	if e.area.Dx() != 537 {
		t.Fatal("odd width", e.area, e.notice)
	}
	button(t, v, e, "height")
	v.Type("1")
	v.Key(0, ui.KeyEnter)
	if e.input.Peek() == nil || e.notice == "" {
		t.Fatal("invalid size accepted")
	}
	v.Key(0, ui.KeyEscape)
	v.Key(ui.Ctrl, ui.KeyRight)
	v.Key(ui.Ctrl|ui.Shift, ui.KeyUp)
	if e.area != image.Rect(110, 85, 648, 480) {
		t.Fatal("keyboard size", e.area)
	}
}
