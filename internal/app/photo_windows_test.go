package app

import (
	"image"
	"math"
	"testing"

	"github.com/egoist/mygo/ui"

	"jietuluping/internal/media"
	"jietuluping/internal/testkit"
	"jietuluping/internal/widget"
)

func TestPhotoDetail(t *testing.T) {
	d := testStudioView(t)
	d.page.Set("preview")
	d.file.Set(media.Item{Name: "拾帧_20261216_130000_000.png"})
	p := newPhoto(testkit.Pattern(1280, 720), nil)
	d.photo = p
	v := ui.NewTester(d.view, 824, 578)
	defer v.Close()
	v.Frame()
	v.Frame()
	if p.percent.Peek() != 61 || !v.HasText("61%") {
		t.Fatalf("initial scale %v / %v %v", p.k, p.percent.Peek(), v.Texts())
	}
	if err := v.Click("实际大小"); err != nil || !v.HasText("100%") || p.k != 1 {
		t.Fatal("actual size", err, p.k, v.Texts())
	}
	x, y := p.x, p.y
	v.Drag(widget.Point(480, 300), widget.Point(420, 270))
	if p.x != x-60 || p.y != y-30 || p.dragging {
		t.Fatal("pan", x, y, p.x, p.y)
	}
	// Use a point away from the center. The exact source pixel stays put.
	pt := widget.Point(200, 130)
	focus := func() ui.Point { return widget.Point((pt.X-p.x)/p.k, (pt.Y-p.y)/p.k) }
	before := focus()
	v.Scroll(widget.Point(24+pt.X, 67+pt.Y), 0, -120)
	if p.percent.Peek() <= 100 || focus() != before {
		t.Fatal("anchor", before, focus(), p.percent.Peek())
	}
	v.Key(ui.Ctrl, ui.Key0)
	if !v.HasText("61%") {
		t.Fatal("fit", v.Texts())
	}
	v.Resize(680, 510)
	v.Frame()
	if !v.HasText("49%") {
		t.Fatal("resize", v.Texts())
	}
	testkit.Snapshot(t, "photo", v.Image())
	v.Key(ui.Ctrl, ui.Key1)
	if p.k != 1 {
		t.Fatal("actual size shortcut")
	}
	p.layout(632, 376, 1.5)
	if math.Abs(float64(p.k*1.5-1)) > .001 {
		t.Fatal("100% must map each pixel 1:1 on scaled displays", p.k)
	}
}

func TestPhotoLong(t *testing.T) {
	d := testStudioView(t)
	d.page.Set("preview")
	d.file.Set(media.Item{Name: "长图.png"})
	src := testkit.Pattern(300, 16384)
	p := newPhoto(src, media.Overview(src))
	d.photo = p
	v := ui.NewTester(d.view, 680, 510)
	defer v.Close()
	v.Frame()
	v.Frame()
	if !v.HasText("100%") || p.y != 0 || len(p.tiles) != 1 {
		t.Fatal("first page", p.y, len(p.tiles), v.Texts())
	}
	v.Scroll(widget.Point(280, 150), 0, 1900)
	if len(p.tiles) != 2 || p.y != -1900 {
		t.Fatal("strip boundary", p.y, len(p.tiles))
	}
	img := v.Image()
	for row := 2046; row <= 2050; row++ {
		if img.RGBAAt(340, 67+row-1900) != p.src.RGBAAt(150, row) {
			t.Fatal("gap or duplicated pixels at strip boundary", row)
		}
	}
	v.Key(0, ui.KeyEnd)
	if len(p.tiles) != 1 || p.tiles[image.Pt(0, 14336)] == nil || p.y != p.h-16384 {
		t.Fatal("last page", p.y, len(p.tiles))
	}
	v.Key(0, ui.KeyPageUp)
	top := p.y
	if top <= p.h-16384 {
		t.Fatal("page up")
	}
	v.Key(ui.Ctrl, ui.Key0)
	if p.overview == nil || len(p.tiles) != 0 {
		t.Fatal("fit should not upload the full document", len(p.tiles))
	}
	v.Key(ui.Ctrl, ui.Key1)
	if widget.Round(p.y) != widget.Round(top) || len(p.tiles) != 1 {
		t.Fatal("lost position after overview", p.y, top, len(p.tiles))
	}
	v.Key(0, ui.KeyHome)
	if p.y != 0 || len(p.tiles) != 1 {
		t.Fatal("home", p.y)
	}
	if err := v.Click("适应宽度"); err != nil || widget.Round(p.k*300) != 632 {
		t.Fatal("fit width", err, p.k)
	}
	p.wheel(ui.ScrollEvent{Mods: ui.Ctrl, DY: -120, X: 150, Y: 180})
	if p.k <= 632.0/300 {
		t.Fatal("ctrl+wheel to zoom long image")
	}
}
