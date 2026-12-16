package ocr

import (
	"errors"
	"image"
	"strings"

	"github.com/egoist/mygo"
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/desktop"
	"jietuluping/internal/release"
	"jietuluping/internal/widget"
)

// TextSelection uses rune offsets, not byte offsets. The original result
// stays immutable even when the user selects across several paragraphs.
type Panel struct {
	text   string
	field  *ui.TextAreaElement
	notice *ui.Signal[string]
	send   func(string) error
	close  func(bool)
}

func (p *Panel) copySelection() {
	start, end := p.field.TextSelection()
	if start == end {
		return
	}
	if err := p.send(string([]rune(p.text)[start:end])); err != nil {
		p.notice.Set("复制失败，请重试")
		return
	}
	p.close(true)
}

func (p *Panel) View() {
	dismiss := func() { p.close(false) }
	ui.Shortcut(0, ui.KeyEscape, dismiss)
	ui.Shortcut(ui.Ctrl, ui.KeyC, p.copySelection)
	p.notice = ui.NewSignal("")
	// Only the narrow outside margin drags the window. Leave the entire
	// text area available for selection, including the first and last lines.
	ui.Box().DragWindow().Style(st.Size(st.Fill), st.Padding(6), st.Background(widget.Surface),
		st.BorderWidth(1), st.BorderColor(func() st.Color { return widget.Pick(p.notice.Get() == "", widget.Stroke, widget.Coral) }),
		st.Radius(8), st.Overflow(st.Clip), st.Cursor(st.CursorMove)).Children(func() {
		p.field = ui.TextAreaBase(ui.NewSignal(p.text)).ReadOnly(true)
		p.field.OnTextKey(func(k ui.TextKey) bool {
			switch {
			case k.Key == ui.KeyEscape:
				dismiss()
			case k.Key == ui.KeyC && k.Mods == ui.Ctrl:
				p.copySelection()
			default:
				return false
			}
			return true
		})
		p.field.Style(st.Size(st.Fill), st.MinHeight(0), st.FontSize(15), st.LineHeight(1.6),
			st.Padding(4, 7, 4, 7), st.TextColor(widget.Ink), st.Cursor(st.CursorText)).
			Label("识别结果").Tooltip(p.notice).AutoFocus()
	})
}

// Approximate the width of each line in DIPs before creating the native
// window. A short selection needs only a few lines; a long one scrolls.
func TextSize(text string, available int) (int, int) {
	limit := min(360, max(1, available-36))
	width, rows := 0, 0
	for line := range strings.SplitSeq(text, "\n") {
		lineWidth := 0
		for _, ch := range line {
			if ch < 128 {
				lineWidth += 8
			} else {
				lineWidth += 15
			}
		}
		width = max(width, lineWidth)
		rows += max(1, (lineWidth+limit-1)/limit)
		if rows >= 16 && width >= limit {
			break
		}
	}
	return min(limit, max(184, width)) + 36, 24 + 24*min(16, rows)
}

// Work and anchor are in physical desktop pixels. Use the monitor with
// the largest visible portion of the selection, even across DPI changes.
func ocrPanelFrame(anchor, work image.Rectangle, scale float64, text string) image.Rectangle {
	px := func(n int) int { return widget.Round(float32(n) * float32(max(1., scale))) }
	gap := px(12)
	room := work.Inset(gap)
	right, left := anchor.Max.X+gap, anchor.Min.X-gap
	available := room.Dx()
	if space := room.Max.X - right; space >= px(220) {
		available = space
	} else if space := left - room.Min.X; space >= px(220) {
		available = space
	}
	width, height := TextSize(text, widget.Round(float32(available)/float32(max(1., scale))))
	w, h := min(room.Dx(), px(width)), min(room.Dy(), px(height))
	place := func(x, y int) image.Rectangle {
		return widget.Bounded(image.Rect(x, y, x+w, y+h), room)
	}
	if space := room.Max.X - right; space >= min(w, px(220)) {
		w = min(w, space)
		return place(right, anchor.Min.Y)
	}
	if space := left - room.Min.X; space >= min(w, px(220)) {
		w = min(w, space)
		return place(left-w, anchor.Min.Y)
	}
	below, above := anchor.Max.Y+gap, anchor.Min.Y-gap
	if space := room.Max.Y - below; space >= min(h, px(120)) {
		h = min(h, space)
		return place(anchor.Max.X-w, below)
	}
	if space := above - room.Min.Y; space >= min(h, px(120)) {
		h = min(h, space)
		return place(anchor.Max.X-w, above-h)
	}
	return place(room.Max.X-w, anchor.Min.Y+gap)
}

func OpenPanel(parent *mygo.Window, anchor image.Rectangle, text string, done func(bool)) (*mygo.Window, error) {
	w, err := newOCRWindow(parent, anchor, text, done)
	if err != nil {
		return nil, err
	}
	w.Show()
	w.Focus()
	return w, nil
}

func newOCRWindow(parent *mygo.Window, anchor image.Rectangle, text string, done func(bool)) (*mygo.Window, error) {
	if parent == nil || parent.IsDestroyed() {
		return nil, errors.New("原窗口已关闭")
	}
	if anchor.Empty() {
		r, err := desktop.WindowPixels(parent)
		if err != nil {
			return nil, err
		}
		anchor = r
	}
	layout, err := desktop.Current(true)
	if err != nil {
		return nil, err
	}
	target := layout.MonitorFor(anchor, layout.Screens[0])
	r := ocrPanelFrame(anchor, target.Work, target.Display.ScaleFactor, text)
	p := NewPanel(text, writeOCRText, nil)
	var w *mygo.Window
	copied := false
	p.close = func(ok bool) { copied = ok; w.Close() }
	w = mygo.NewWindow(mygo.WindowOptions{
		Title: release.Name + " · 识别文字", Parent: parent, Modal: true, Frameless: true, Hidden: true, SkipTaskbar: true,
		Width: 240, Height: 96, DisableResize: true, DisableMinimize: true, DisableMaximize: true,
		AlwaysOnTop: parent.IsAlwaysOnTop(), BackgroundColor: widget.SurfaceBackground, CornerRadius: 8, Content: ui.View(p.View),
	})
	if err := desktop.PlacePixelWindow(w, r, "识别文字"); err != nil {
		w.Destroy()
		return nil, err
	}
	w.OnClosed(func() {
		p.field, p.text = nil, ""
		done(copied)
	})
	return w, nil
}

// NewPanel keeps text selection independent of the clipboard and window host.
func NewPanel(text string, send func(string) error, close func(bool)) *Panel {
	return &Panel{text: text, send: send, close: close}
}

func writeOCRText(text string) error {
	if err := mygo.Clipboard.Write(transfer.TextData(text)); err != nil {
		return errors.New("无法写入剪贴板，请重试")
	}
	return nil
}
