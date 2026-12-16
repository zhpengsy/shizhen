package movie

import (
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/widget"
)

// Window chrome and timeline tracks follow the app. Movie frames and
// exported title colors always keep their actual pixel values.
const editorBackground = "light-dark(#eff1f7, #10131b)"

var (
	cutBase     = widget.Pair("#eff1f7", "#10131b")
	cutPanel    = widget.Pair("#ffffff", "#1a1f2b")
	cutTile     = widget.Pair("#f3f5fa", "#252c3b")
	cutLine     = widget.Pair("#e2e6f0", "#333c4f")
	cutHover    = widget.Pair("#eaedf6", "#313a4e")
	cutDim      = widget.Pair("#63708a", "#afbbd1")
	cutInk      = widget.Ink
	cutAccent   = widget.Pair("#7049db", "#7852e3")
	cutPressed  = widget.Pair("#6036c6", "#6944d6")
	cutStrong   = widget.Pair("#6036c6", "#c1a9ff")
	cutSelected = widget.Pair("#ede8ff", "#3d3164")
	cutStage    = widget.Pair("#131522", "#0b0d14")
	cutTeal     = widget.Success
	cutWarning  = widget.Warning
	cutDanger   = widget.Danger
	cutHead     = widget.Pair("#ef395b", "#ff506f")
	cutHeadEdge = st.LightDark(st.RGBA(255, 255, 255, .8), st.RGBA(14, 18, 25, .85))

	cutRuler      = widget.Pair("#bbc4d8", "#4f5d79")
	cutScroll     = widget.Pair("#d3daea", "#43516a")
	cutVideo      = widget.Pair("#e6eeff", "#1f2d47")
	cutVideoEdge  = widget.Pair("#c3d6fc", "#3b5178")
	cutVideoTitle = widget.Pair("#dae7ff", "#253859")
	cutVideoInk   = widget.Pair("#2c4d8f", "#a7c6ff")
	cutAudio      = widget.Pair("#dce7ff", "#1c2a45")
	cutWave       = widget.Pair("#4475cc", "#77a6fd")
	cutQuiet      = widget.Pair("#96a4bc", "#627592")
	cutTextTrack  = widget.Pair("#eee7ff", "#372d56")
	cutImageTrack = widget.Pair("#ffead4", "#493326")
	cutImageInk   = widget.Pair("#a6510a", "#ffc387")
	cutMusicTrack = widget.Pair("#cdf5e9", "#173b3c")
	cutMusicWave  = widget.Pair("#31af93", "#41cfb0")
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
		st.FocusVisible(st.Background(cutPressed)), st.Hover(st.Background(cutPressed)))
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
