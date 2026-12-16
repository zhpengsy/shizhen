package movie

import (
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/widget"
)

// The editor shares the launcher's paper and ink colors. Only video pixels
// and the letterbox use a dark surround, including in theater mode.
const editorBackground = "#eff1f7"

var (
	cutBase     = st.Hex(editorBackground)
	cutPanel    = widget.White
	cutTile     = st.Hex("#f3f5fa")
	cutLine     = st.Hex("#e2e6f0")
	cutHover    = st.Hex("#eaedf6")
	cutDim      = st.Hex("#63708a")
	cutInk      = widget.Ink
	cutAccent   = st.Hex("#7049db")
	cutStrong   = st.Hex("#6036c6")
	cutSelected = st.Hex("#ede8ff")
	cutStage    = st.Hex("#131522")
	cutTeal     = st.Hex("#087d70")
	cutWarning  = st.Hex("#99510b")
	cutDanger   = st.Hex("#c7344e")
	cutHead     = st.Hex("#ef395b")
)

func editorButton(icon, title, tip string, ink st.Color, fn func()) ui.Element {
	name := widget.Pick(title != "", title, tip)
	q := widget.ClickRow(name, fn).Tooltip(tip).Style(st.Height(32), st.Radius(7), st.Gap(6),
		st.Hover(st.Background(cutHover)), st.FocusVisible(st.Background(cutSelected)),
		st.Pressed(st.Opacity(.8)), st.Disabled(st.Opacity(.44), st.Cursor(st.CursorDefault)))
	if title != "" {
		q.Style(st.Padding(0, 8, 0, 8))
	} else {
		q.Style(st.Width(32))
	}
	return q.Children(func() {
		if icon != "" {
			widget.Glyph(icon, 17, ink)
		}
		if title != "" {
			ui.Text(title).Style(st.SingleLine(true), st.FontSize(13), st.TextColor(ink))
		}
	})
}

func cutButton(icon, title, tip string, fn func()) ui.Element {
	return editorButton(icon, title, tip, cutInk, fn)
}

func cutPrimary(icon, title, tip string, fn func()) ui.Element {
	return editorButton(icon, title, tip, widget.White, fn).Style(st.Background(cutAccent),
		st.FocusVisible(st.Background(cutStrong)), st.Hover(st.Background(cutStrong)))
}

func cutDivider() {
	ui.Box().Style(st.Size(1, 18), st.Background(cutLine), st.Margin(0, 6, 0, 6))
}

func cutRule() {
	ui.Box().Style(st.Height(1), st.NoShrink(true), st.Width(st.Fill), st.Background(cutLine))
}

// Keep toggles mounted as a selection changes. Losing the pressed element
// while caption edits are being committed would also lose the click.
func cutToggle(icon, title, tip string, on func() bool, click func()) ui.Element {
	color := func() st.Color { return widget.Pick(on(), cutStrong, cutInk) }
	q := widget.ClickRow(widget.Pick(title != "", title, tip), click).Tooltip(tip).Checked(on).
		Style(st.Height(32), st.Padding(0, 9, 0, 9), st.Gap(6), st.Radius(7),
			st.Background(cutPanel), st.Checked(st.Background(cutSelected)),
			st.Hover(st.Background(cutHover)), st.Disabled(st.Opacity(.44), st.Cursor(st.CursorDefault)))
	return q.Children(func() {
		ui.Icon(widget.Vectors()[icon]).Style(st.Size(17), st.TextColor(color))
		if title != "" {
			ui.Text(title).Style(st.FontSize(13), st.TextColor(color), st.SingleLine(true))
		}
	})
}
