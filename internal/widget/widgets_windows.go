// Package widget supplies native MyGo controls and drawing primitives shared by the windows.
package widget

import (
	"sync"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"jietuluping/assets"
)

// The native window fills with the same surface before the first UI frame.
const SurfaceBackground = "light-dark(#ffffff, #151922)"

// Pair is resolved by MyGo at paint time, including in custom canvases.
func Pair(light, dark string) st.Color { return st.LightDark(st.Hex(light), st.Hex(dark)) }

var (
	Surface    = Pair("#ffffff", "#151922")
	Soft       = Pair("#f1f4f9", "#222936")
	Raised     = Pair("#ffffff", "#354056")
	Stroke     = Pair("#e6ebf4", "#333c4c")
	Ink        = Pair("#17243d", "#edf2fd")
	Muted      = Pair("#607190", "#a7b5cc")
	Link       = Pair("#2b63f2", "#90b6ff")
	Pale       = Pair("#e5efff", "#283e63")
	Danger     = Pair("#c7344e", "#ff899a")
	Warning    = Pair("#99510b", "#ffbf73")
	SwitchOff  = Pair("#bbc5d5", "#53637c")
	Success    = Pair("#087d70", "#66dcc4")
	CloseHover = Pair("#ffe5ec", "#572b3a")
	// Fixed colors for artwork, annotation pixels and high contrast controls.
	Navy    = st.Hex("#17243d")
	Blue    = st.Hex("#2b63f2")
	White   = st.RGB(255, 255, 255)
	Coral   = st.Hex("#ff4c61")
	Amber   = st.Hex("#ffb34c")
	Vectors = sync.OnceValue(func() map[string]*ui.SVG {
		icons := make(map[string]*ui.SVG)
		for k, v := range glyphs {
			doc := `<svg xmlns="http://www.w3.org/2000/svg" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" viewBox="0 0 24 24">` + v + "</svg>"
			icons[k], _ = ui.ParseSVG([]byte(doc))
		}
		return icons
	})
	Logo = sync.OnceValue(func() *ui.Bitmap {
		data := assets.Icon()
		bmp, _ := ui.DecodeBitmap(data)
		return bmp
	})
)

func Pick[T any](cond bool, yes, no T) T {
	if cond {
		return yes
	}
	return no
}

func Box(x, y, w, h float32) ui.Rect { return ui.Rect{X: x, Y: y, W: w, H: h} }

func Label(p *ui.Painter, r ui.Rect, text string, size float32, c st.Color, bold bool) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	l := p.ShapeText(text, st.Of(st.FontSize(size), st.SingleLine(true), st.FontWeight(Pick(bold, st.Semibold, st.Regular))), r.W)
	p.Text(l, r.X+(r.W-l.Width)/2, r.Y+(r.H-l.Height)/2, c)
}

func Glyph(name string, size int, c st.Color) {
	ui.Icon(Vectors()[name]).Style(st.Size(size), st.TextColor(c))
}

func ClickRow(title string, fn func()) ui.Element {
	return ui.Row().Role(ui.RoleButton).Label(title).Focusable().OnClick(fn).Style(
		st.Align(st.Center), st.Justify(st.Center), st.Cursor(st.CursorPointer), st.Gap(6), st.Radius(7), st.Hover(st.Background(Soft)))
}

func IconButton(name, title string, fn func()) ui.Element {
	row := ClickRow(title, fn).Tooltip(title).Style(st.Size(32))
	row.Children(func() { Glyph(name, 17, Muted) })
	return row
}

func ActionButton(title, name string, primary bool, fn func()) {
	c := Pick(primary, White, Ink)
	ClickRow(title, fn).Style(st.Height(34), st.Padding(0, 12, 0, 12), st.Background(Pick(primary, Blue, Soft)),
		st.Hover(st.Background(Pick(primary, st.Hex("#174dd8"), Pale)))).Children(func() {
		if name != "" {
			Glyph(name, 16, c)
		}
		ui.Text(title).Style(st.TextColor(c), st.FontSize(13), st.FontWeight(st.Semibold))
	})
}

func Spacer() { ui.Box().Style(st.Grow(1)) }

func Rule() { ui.Box().Style(st.Height(1), st.Width(st.Fill), st.Background(Stroke)) }

func Flip(on bool, fn func()) ui.Element {
	return drawSwitchTrack(ClickRow(Pick(on, "关闭", "开启"), fn), on)
}

// SwitchTrack draws only the indicator when the enclosing row owns input and focus.
func SwitchTrack(on bool) {
	drawSwitchTrack(ui.Row().Style(st.Align(st.Center)), on)
}

func drawSwitchTrack(row ui.Element, on bool) ui.Element {
	return row.Style(st.Size(36, 21), st.NoShrink(true), st.Padding(3), st.Radius(11),
		st.Justify(Pick(on, st.End, st.Start)), st.Background(Pick(on, Blue, SwitchOff)),
		st.Hover(st.Background(Pick(on, st.Hex("#2052e1"), Muted)))).Children(func() {
		ui.Box().Style(st.Size(15), st.Radius(8), st.Background(White))
	})
}
