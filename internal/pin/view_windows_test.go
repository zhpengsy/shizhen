package pin

import (
	"bytes"
	"image"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"jietuluping/internal/media"
	"jietuluping/internal/testkit"
	"jietuluping/internal/widget"
)

func TestPinViewport(t *testing.T) {
	work := image.Rect(-1920, -230, 0, 810)
	r := image.Rect(-1100, 40, -700, 240)
	v := viewport{frame: r, content: r.Size()}
	at := image.Pt(-1000, 80)
	in := v.zoom(r.Size(), at, work, 2)
	if in.frame != image.Rect(-1200, 0, -400, 400) || in.offset != (image.Point{}) {
		t.Fatal("zoom did not stay under cursor", in)
	}
	if out := in.zoom(r.Size(), at, work, .5); out != v {
		t.Fatal("zoom round trip", out)
	}
	size := image.Pt(680, 12000)
	f := InitialFrame(size, image.Rectangle{}, work)
	if !f.In(work) || f.Empty() || f.Dy() >= work.Dy() {
		t.Fatal("long pin is not visible", f)
	}
	long := viewport{frame: f, content: f.Size()}
	zoom := long.zoom(size, f.Min.Add(f.Size().Div(2)), work, 3)
	if zoom.offset.Y <= 0 || zoom.content.Y <= work.Dy() || !zoom.windowRect().In(work) {
		t.Fatal("large zoom not clipped to work area", zoom)
	}
	zoom.pan(image.Pt(0, 1<<20))
	if zoom.offset.Y != zoom.content.Y-zoom.frame.Dy() {
		t.Fatal("cannot pan to last row", zoom)
	}
	zoom.pan(image.Pt(0, -1<<20))
	if zoom.offset.Y != 0 {
		t.Fatal("cannot return to top", zoom)
	}
	edge := r.Add(work.Max.Sub(r.Max))
	if f := InitialFrame(edge.Size(), edge, work); f.Size() != edge.Size() || !f.Inset(-Border).In(work) {
		t.Fatal("pin clipped near taskbar", f)
	}
}

func TestPinView(t *testing.T) {
	src := testkit.Pattern(370, 214)
	p := &Window{img: src, tiles: make(map[image.Point]*ui.Bitmap), hover: ui.NewSignal(false),
		viewbox: viewport{frame: src.Rect, content: src.Rect.Size()}}
	size := p.viewbox.windowRect().Size()
	v := ui.NewTester(p.View, float32(size.X), float32(size.Y))
	defer v.Close()
	v.SetSystemMenus(true)
	img := v.Image()
	if !bytes.Equal(media.CopyCrop(img, img.Rect.Inset(Border)).Pix, src.Pix) {
		t.Fatal("pinned pixels modified at native size")
	}
	at := widget.Point(128, 105)
	v.MoveTo(at)
	if !v.DragRegionAt(at) {
		t.Fatal("desktop image is not draggable")
	}
	v.Drag(at, widget.Point(140, 120))
	if v.WindowDrags() != 1 {
		t.Fatal("native drag not initiated")
	}
	testkit.Snapshot(t, "pin-hover", v.Image())
	v.PressButton(at, 1, 1)
	v.ReleaseButton(at, 1)
	for _, title := range []string{"复制图片", "识别文字", "保存到截图目录", "恢复大小", "关闭贴图"} {
		if !slices.Contains(v.Menu(), title) {
			t.Fatal("missing context action", title, v.Menu())
		}
	}
	v.CloseMenu()
	p.viewbox.content = src.Rect.Size().Mul(2)
	v.Key(0, ui.KeyRight)
	v.Key(0, ui.KeyDown)
	if p.viewbox.offset != image.Pt(48, 48) {
		t.Fatal("cannot pan a zoomed pin in both directions", p.viewbox)
	}
}
