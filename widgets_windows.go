package main

import (
	"fmt"
	"sync"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	blue    = st.Hex("#2b63f2")
	pale    = st.Hex("#e5efff")
	ink     = st.Hex("#17243d")
	muted   = st.Hex("#607190")
	stroke  = st.Hex("#e6ebf4")
	soft    = st.Hex("#f1f4f9")
	white   = st.RGB(255, 255, 255)
	coral   = st.Hex("#ff4c61")
	amber   = st.Hex("#ffb34c")
	vectors = sync.OnceValue(func() map[string]*ui.SVG {
		icons := make(map[string]*ui.SVG)
		for k, v := range glyphs {
			doc := `<svg xmlns="http://www.w3.org/2000/svg" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" viewBox="0 0 24 24">` + v + "</svg>"
			icons[k], _ = ui.ParseSVG([]byte(doc))
		}
		return icons
	})
	logo = sync.OnceValue(func() *ui.Bitmap {
		data, _ := files.ReadFile("assets/icon.png")
		bmp, _ := ui.DecodeBitmap(data)
		return bmp
	})
	landscape = sync.OnceValue(func() *ui.SVG {
		data, _ := files.ReadFile("assets/landscape.svg")
		svg, _ := ui.ParseSVG(data)
		return svg
	})
)

func pick[T any](cond bool, yes, no T) T {
	if cond {
		return yes
	}
	return no
}
func box(x, y, w, h float32) ui.Rect { return ui.Rect{X: x, Y: y, W: w, H: h} }
func label(p *ui.Painter, r ui.Rect, text string, size float32, c st.Color, bold bool) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	l := p.ShapeText(text, st.Of(st.FontSize(size), st.SingleLine(true), st.FontWeight(pick(bold, st.Semibold, st.Regular))), r.W)
	p.Text(l, r.X+(r.W-l.Width)/2, r.Y+(r.H-l.Height)/2, c)
}
func glyph(name string, size int, c st.Color) {
	ui.Icon(vectors()[name]).Style(st.Size(size), st.TextColor(c))
}
func clickRow(title string, fn func()) ui.Element {
	return ui.Row().Role(ui.RoleButton).Label(title).Focusable().OnClick(fn).Style(
		st.Align(st.Center), st.Justify(st.Center), st.Cursor(st.CursorPointer), st.Gap(6), st.Radius(7), st.Hover(st.Background(soft)))
}
func iconButton(name, title string, fn func()) ui.Element {
	row := clickRow(title, fn).Tooltip(title).Style(st.Size(32))
	row.Children(func() { glyph(name, 17, muted) })
	return row
}
func actionButton(title, name string, primary bool, fn func()) {
	c := pick(primary, white, ink)
	clickRow(title, fn).Style(st.Height(34), st.Padding(0, 12, 0, 12), st.Background(pick(primary, blue, soft)),
		st.Hover(st.Background(pick(primary, st.Hex("#174dd8"), pale)))).Children(func() {
		if name != "" {
			glyph(name, 16, c)
		}
		ui.Text(title).Style(st.TextColor(c), st.FontSize(13), st.FontWeight(st.Semibold))
	})
}
func spacer() { ui.Box().Style(st.Grow(1)) }
func rule()   { ui.Box().Style(st.Height(1), st.Width(st.Fill), st.Background(stroke)) }
func flip(on bool, fn func()) {
	clickRow(pick(on, "关闭", "开启"), fn).Style(st.Size(36, 21), st.Padding(3), st.Radius(11),
		st.Justify(pick(on, st.End, st.Start)), st.Background(pick(on, blue, st.Hex("#bbc5d5"))),
		st.Hover(st.Background(pick(on, st.Hex("#2052e1"), muted)))).Children(func() {
		ui.Box().Style(st.Size(15), st.Radius(8), st.Background(white))
	})
}

// The control bar is never used to hold screen pixels. Its window can stay
// small between jobs and be shown without taking focus from a scrolling app.
func (s *Studio) control(state ToolState) {
	s.tools.Update(func() { s.bar.Set(&state) })
}
func (s *Studio) controlView() {
	ui.Shortcut(0, ui.KeyEscape, func() {
		if s.bar.Peek().Stage != "recording" {
			s.Stop()
		}
	})
	ui.Row().Style(st.Size(st.Fill), st.Align(st.Center), st.Padding(0, 10, 0, 10), st.Gap(8), st.Background(ink)).Children(func() {
		// Updating the clock or stitched height must not replace a button
		// between its press and release.
		type layout struct {
			stage, stopKey, pauseKey string
			paused, full             bool
		}
		ui.DynamicOn(func() layout {
			b := s.bar.Get()
			return layout{b.Stage, b.StopKey, b.PauseKey, b.Paused, b.ScrollFull}
		}, func(_ layout) {
			b := s.bar.Peek()
			keyButton := func(name, tip string, c st.Color, fn func()) {
				clickRow(tip, fn).Tooltip(tip).Style(st.Size(34), st.Radius(9), st.Background(c),
					st.Hover(st.Background(st.Hex("#4b6085")))).Children(func() { glyph(name, 19, white) })
			}
			bg := st.Hex("#344563")
			ui.Row().DragWindow().Style(st.Grow(1), st.Height(st.Fill), st.Align(st.Center), st.Gap(7)).Children(func() {
				glyph("drag", 15, st.Hex("#9aabc8"))
				ui.Box().Style(st.Size(9), st.Radius(6), st.Background(func() st.Color { q := s.bar.Get(); return pick(q.Paused || q.Warning, amber, coral) }))
				ui.Column().Style(st.Grow(1), st.Gap(1)).Children(func() {
					ui.Text(func() string {
						b := s.bar.Get()
						t := pick(b.GIF, "GIF", "录屏")
						if b.Kind == "shot" {
							t = "截图"
						}
						switch b.Stage {
						case "countdown":
							t = fmt.Sprintf("%s倒计时   %d", t, b.Seconds)
						case "scroll":
							t = fmt.Sprintf("长截图    %d × %d", b.Width, b.Height)
						case "starting":
							t = "正在准备" + t + "…"
						case "recording":
							t = fmt.Sprintf("%s  %02d:%02d:%02d", pick(b.Paused, "暂停", t), b.Seconds/3600, b.Seconds/60%60, b.Seconds%60)
						}
						return t
					}).Style(st.TextColor(white), st.FontSize(14), st.FontWeight(st.Semibold))
					if b.Stage == "scroll" {
						ui.Text(func() string { return s.bar.Get().Hint }).Style(st.SingleLine(true), st.FontSize(12), st.TextColor(func() st.Color { return pick(s.bar.Get().Warning, amber, st.Hex("#cdd9f1")) })).Tooltip(func() string { return s.bar.Get().Hint })
					}
				})
			})
			switch b.Stage {
			case "scroll":
				if !b.ScrollFull {
					clickRow("自动滚动", s.ToggleScroll).Style(st.Height(33), st.Width(74), st.Background(bg), st.Hover(st.Background(muted))).Children(func() {
						ui.Text(func() string { return pick(s.bar.Get().AutoScroll, "暂停滚动", "自动滚动") }).Style(st.TextColor(white), st.FontSize(13))
					})
				}
				keyButton("close", "取消长截图", bg, s.Stop)
				keyButton("check", "完成长截图  "+b.StopKey, blue, s.FinishScroll)
			case "recording":
				keyButton(pick(b.Paused, "play", "pause"), "暂停或继续  "+b.PauseKey, bg, s.Pause)
				keyButton("stop", "停止并保存  "+b.StopKey, coral, s.Stop)
			default:
				keyButton("close", "取消", bg, s.Stop)
			}
		})
	})
}
