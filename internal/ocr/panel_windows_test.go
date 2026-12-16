package ocr

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/desktop"
	"jietuluping/internal/picker"
	"jietuluping/internal/testkit"
	"jietuluping/internal/widget"
)

func TestOCRPanelSelection(t *testing.T) {
	const sample = "第一行文字\nWindows 11 OCR 2026\n项目编号 12345678\n最后一行"
	var written []string
	var closed []bool
	panel := &Panel{text: sample,
		send:  func(value string) error { written = append(written, value); return nil },
		close: func(ok bool) { closed = append(closed, ok) }}
	w, h := TextSize(sample, 396)
	v := ui.NewTester(panel.View, float32(w), float32(h))
	defer v.Close()
	for _, label := range []string{"识别文字", "4 行", "复制全部", "复制选中", "拖选文字后复制"} {
		if v.HasText(label) {
			t.Fatal("unexpected result panel control", label)
		}
	}
	if !v.DragRegionAt(widget.Point(3, 20)) || v.DragRegionAt(widget.Point(30, 20)) {
		t.Fatal("window drag interferes with text selection")
	}
	v.Key(ui.Ctrl, ui.KeyC)
	if len(written) != 0 || len(closed) != 0 || panel.notice.Peek() != "" {
		t.Fatal("copied without selecting", written, closed)
	}
	v.Drag(widget.Point(33, 23), widget.Point(63, 70))
	a, b := panel.field.TextSelection()
	if a <= 0 || b <= a {
		t.Fatal("mouse drag failed", a, b)
	}
	want := string([]rune(sample)[a:b])
	if strings.Count(want, "\n") != 2 {
		t.Fatal("expected a partial multiline selection", want)
	}
	v.Key(ui.Ctrl, ui.KeyC)
	if len(written) != 1 || written[0] != want || len(closed) != 1 || !closed[0] {
		t.Fatal("incorrect multiline copy", written, closed)
	}
	v.Key(ui.Ctrl, ui.KeyA)
	v.Key(ui.Ctrl, ui.KeyC)
	if len(written) != 2 || written[1] != sample {
		t.Fatal("copy all", written)
	}
	v.Key(0, ui.KeyEscape)
	if len(written) != 2 || len(closed) != 3 || closed[2] {
		t.Fatal("dismiss should not copy", closed, written)
	}
}

// Render both native views in one test surface to exercise selection by
// mouse with an offset from the origin, without touching the live desktop.
func TestOCRPanelBesideSelection(t *testing.T) {
	src := testkit.OCRSampleAtWidth(1080)
	e := picker.New(picker.State{Kind: "shot"}, src, func(picker.Choice) error { return nil }, nil)
	text := "截图后直接复制图片里的文字\nWindows 11 OCR 2026\n项目编号 12345678"
	frame := ocrPanelFrame(image.Rect(61, 51, 659, 214), src.Rect, 1, text)
	copied := ""
	p := &Panel{text: text, send: func(s string) error { copied = s; return nil }, close: func(bool) {}}
	v := ui.NewTester(func() {
		e.View()
		ui.Box().Style(st.Position(st.Absolute), st.Left(frame.Min.X), st.Top(frame.Min.Y),
			st.Width(frame.Dx()), st.Height(frame.Dy()), st.Radius(8),
			st.Shadow(st.BoxShadow{Y: 5, Blur: 18, Color: st.RGBA(18, 37, 68, .18)})).Children(p.View)
	}, 1080, 336)
	defer v.Close()
	v.Drag(widget.Point(61, 51), widget.Point(659, 214))
	e.Command("ocr")
	v.Frame()
	x, y := float32(frame.Min.X), float32(frame.Min.Y)
	v.Drag(widget.Point(x+14, y+47), widget.Point(x+205, y+47))
	testkit.Snapshot(t, "ocr-layout", v.Image())
	v.SetDark(true)
	testkit.Snapshot(t, "ocr-dark", v.Image())
	if copied != "" {
		t.Fatal("dragging should not copy")
	}
	v.Key(ui.Ctrl, ui.KeyC)
	if copied != "Windows 11 OCR 2026" {
		t.Fatal("wrong row", copied)
	}
}

func TestOCRPanelLong(t *testing.T) {
	lines := strings.Repeat("长图里的识别结果，支持选中多个段落。\n", 1200) + "最后一行"
	var copied string
	var closed bool
	panel := &Panel{text: lines, send: func(s string) error { copied = s; return nil }, close: func(ok bool) { closed = ok }}
	v := ui.NewTester(panel.View, 352, 412)
	defer v.Close()
	v.Scroll(widget.Point(133, 87), 0, 240)
	v.Key(ui.Ctrl, ui.KeyEnd)
	v.Key(ui.Shift, ui.KeyHome)
	v.Key(ui.Ctrl, ui.KeyC)
	if !closed || copied != "最后一行" {
		t.Fatal("cannot select final line", closed, copied)
	}
	closed = false
	v.Key(ui.Ctrl, ui.KeyA)
	v.Key(ui.Ctrl, ui.KeyC)
	if !closed || copied != lines {
		t.Fatal("cannot copy all via keyboard")
	}
	closed = false
	panel.send = func(string) error { return errors.New("clipboard busy") }
	v.Key(ui.Ctrl, ui.KeyC)
	if closed || panel.notice.Peek() != "复制失败，请重试" {
		t.Fatal("lost selection on failed copy")
	}
}

func TestOCRPanelPlacement(t *testing.T) {
	if w, h := TextSize("一行结果", 396); h > 56 || w > 250 {
		t.Fatal("too much empty space", w, h)
	}
	if w, h := TextSize(strings.Repeat("文", 20), 224); w != 224 || h < 72 {
		t.Fatal("narrow panel should allow for wrapped lines", w, h)
	}
	work := image.Rect(-1920, -120, 0, 920)
	for _, scale := range []float64{1, 1.25, 1.5, 2} {
		text := strings.Repeat("文", 1000)
		left := image.Rect(-1890, -60, -1330, 900)
		right := image.Rect(-630, 40, -22, 890)
		if f := ocrPanelFrame(left, work, scale, text); !f.In(work) || f.Min.X <= left.Max.X {
			t.Fatal("expected panel on right", scale, f)
		}
		if f := ocrPanelFrame(right, work, scale, text); !f.In(work) || f.Max.X >= right.Min.X {
			t.Fatal("expected panel on left", scale, f)
		}
		wide := image.Rect(-1910, -112, -15, 350)
		if f := ocrPanelFrame(wide, work, scale, text); !f.In(work) || f.Min.Y <= wide.Max.Y {
			t.Fatal("expected panel below", scale, f)
		}
		if f := ocrPanelFrame(work, work, scale, text); !f.In(work) || f.Empty() {
			t.Fatal("full screen", scale, f)
		}
	}
}

func TestNativeOCRPanel(t *testing.T) {
	if !testkit.Native() {
		t.Skip("requires MyGo event loop")
	}
	mygo.RunOnMain(func() {
		host := mygo.NewWindow(mygo.WindowOptions{Hidden: true, Frameless: true, SkipTaskbar: true, AlwaysOnTop: true,
			Width: 720, Height: 360, DisableFocus: true, Content: ui.View(func() { ui.Box() })})
		defer host.Destroy()
		var closed bool
		w, err := newOCRWindow(host, image.Rect(55, 85, 415, 285), "第一行文字\nWindows 11 OCR 2026\n项目编号 12345678", func(copied bool) {
			if copied {
				t.Error("unexpected copy")
			}
			closed = true
		})
		if err != nil {
			t.Error(err)
			return
		}
		defer w.Destroy()
		if w.IsVisible() || w.IsFocused() || w.Parent() != host || !w.IsAlwaysOnTop() {
			t.Error("incorrect panel state")
		}
		raw, err := w.CapturePage()
		if err != nil {
			t.Error(err)
			return
		}
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Error(err)
			return
		}
		r, err := desktop.WindowPixels(w)
		if err != nil || img.Bounds().Size() != r.Size() {
			t.Error("native panel size", r, img.Bounds(), err)
		}
		t.Log("result panel", r)
		w.Close()
		if !closed || !w.IsDestroyed() || host.IsDestroyed() {
			t.Error("unexpected parent/child lifecycle")
		}
	})
}

func TestMain(m *testing.M) { testkit.Run(m) }
