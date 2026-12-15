package main

import (
	"fmt"
	"image"
	"math"
	"time"

	"github.com/egoist/mygo"
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (p *desktopPin) view() {
	ui.Shortcut(0, ui.KeyEscape, p.close)
	ui.Shortcut(ui.Ctrl, ui.KeyC, p.copy)
	ui.Shortcut(ui.Ctrl|ui.Shift, ui.KeyC, p.recognizeText)
	ui.Shortcut(ui.Ctrl, ui.KeyS, p.save)
	ui.Shortcut(ui.Ctrl, ui.Key0, p.resetSize)
	ui.Shortcut(0, ui.KeyLeft, func() { p.pan(image.Pt(-48, 0)) })
	ui.Shortcut(0, ui.KeyRight, func() { p.pan(image.Pt(48, 0)) })
	ui.Shortcut(0, ui.KeyUp, func() { p.pan(image.Pt(0, -48)) })
	ui.Shortcut(0, ui.KeyDown, func() { p.pan(image.Pt(0, 48)) })
	size := ui.Current().Size()
	p.surface = ui.Box().Style(st.Size(st.Fill), st.Overflow(st.Clip), st.Cursor(st.CursorMove)).
		DragWindow().OnWindowDoubleClick(p.close).ContextMenu(p.menu).
		OnHover(func(in bool) { p.hover.Set(in) }).OnScroll(p.wheel).Draw(p.draw)
	p.surface.Children(func() {
		ui.Show(func() bool {
			s := size.Get()
			return p.hover.Get() && s.Width >= 64 && s.Height >= 45
		}, func() {
			clickRow("关闭贴图", p.close).Style(st.Position(st.Absolute), st.Top(6), st.Right(6),
				st.Size(22), st.Radius(11), st.Background(st.RGBA(19, 31, 54, .78)),
				st.Hover(st.Background(coral))).Children(func() { glyph("close", 14, white) })
		})
	})
}

func (p *desktopPin) menu(m *ui.Menu) {
	m.Item("复制图片").Shortcut(ui.Ctrl, ui.KeyC).Disabled(p.busy).OnClick(p.copy)
	m.Item("识别文字").Shortcut(ui.Ctrl|ui.Shift, ui.KeyC).Disabled(p.busy).OnClick(p.recognizeText)
	m.Item("保存到截图目录").Shortcut(ui.Ctrl, ui.KeyS).Disabled(p.busy).OnClick(p.save)
	m.Separator()
	m.Item("恢复大小").Shortcut(ui.Ctrl, ui.Key0).OnClick(p.resetSize)
	m.Item("关闭贴图").Shortcut(0, ui.KeyEscape).OnClick(p.close)
}

func (p *desktopPin) close() { p.window.Close() }
func (p *desktopPin) copy()  { p.output(copyImage) }
func (p *desktopPin) save()  { p.output(nil) }

// Copy and save always use the immutable original pixels, even when only
// part of an enlarged image is visible or a hover button is showing.
func (p *desktopPin) output(send func(image.Image) error) {
	if p.busy || p.img == nil {
		return
	}
	p.busy = true
	s, cfg, img := p.studio, p.studio.config(), p.img
	toClipboard := send != nil
	go func() {
		var err error
		if toClipboard {
			err = send(img)
		} else {
			cfg.Options.Copy = false
			_, err = saveScreenshot(cfg.Folder, img, cfg.Options, false)
		}
		mygo.RunOnMain(func() {
			p.busy = false
			if err != nil {
				s.reportError(err)
			} else {
				if !p.window.IsDestroyed() {
					p.flash(pick(toClipboard, "已复制", "已保存"))
				}
				if !toClipboard && s.main != nil && s.main.IsVisible() {
					if page := s.desk.page.Peek(); page == "home" || page == "history" {
						s.desk.loadGallery()
					}
				}
			}
			s.releaseWhenIdle()
		})
	}()
}

func (p *desktopPin) flash(text string) {
	if p.timer != nil {
		p.timer.Stop()
	}
	p.status = text
	p.surface.Repaint()
	var timer *time.Timer
	timer = time.AfterFunc(850*time.Millisecond, func() {
		p.window.Update(func() {
			if !p.window.IsDestroyed() && p.timer == timer {
				p.status, p.timer = "", nil
				p.surface.Repaint()
			}
		})
	})
	p.timer = timer
}

func (p *desktopPin) pan(delta image.Point) {
	before := p.viewbox.offset
	p.viewbox.pan(delta)
	if p.viewbox.offset != before {
		p.surface.Repaint()
	}
}

func (p *desktopPin) wheel(ev ui.ScrollEvent) bool {
	dx, dy := ev.Distance()
	if ev.Mods&ui.Shift != 0 || dy == 0 {
		delta := image.Pt(round(dx), round(dy))
		if p.viewbox.content.Y <= p.viewbox.frame.Dy() {
			delta = image.Pt(round(dx+dy), 0)
		} else if p.viewbox.content.X <= p.viewbox.frame.Dx() {
			delta = image.Pt(0, round(dx+dy))
		}
		p.pan(delta)
		return true
	}
	view, work, err := p.placement()
	if err != nil {
		return false
	}
	size := ui.Current().Size().Peek()
	outer := view.windowRect()
	anchor := outer.Min.Add(image.Pt(
		round(ev.X*float32(outer.Dx())/max(1, size.Width)),
		round(ev.Y*float32(outer.Dy())/max(1, size.Height))))
	factor := 1.15
	if dy > 0 {
		factor = 1 / factor
	}
	if ev.Precise {
		factor = math.Exp(float64(clamp(-dy/300, -.25, .25)))
	}
	p.resize(view.zoom(p.img.Rect.Size(), anchor, work, factor))
	p.flash(fmt.Sprintf("%.0f%%", 100*float64(p.viewbox.content.X)/float64(p.img.Rect.Dx())))
	return true
}

func (p *desktopPin) draw(canvas *ui.Painter, outer ui.Rect) {
	if p.img == nil {
		return
	}
	border := pinBorder / canvas.Scale()
	r := box(outer.X+border, outer.Y+border, outer.W-2*border, outer.H-2*border)
	v := p.viewbox
	src := p.img.Rect
	sx := float32(v.content.X) / float32(src.Dx())
	sy := float32(v.content.Y) / float32(src.Dy())
	px, py := r.W/float32(v.frame.Dx()), r.H/float32(v.frame.Dy())
	start := v.offset
	end := start.Add(v.frame.Size())
	visible := image.Rect(int(float32(start.X)/sx), int(float32(start.Y)/sy),
		int(float32(end.X)/sx)+1, int(float32(end.Y)/sy)+1).Intersect(src)
	drawImageTiles(canvas, p.img, p.tiles, visible, func(tile image.Rectangle) ui.Rect {
		return box(r.X+(float32(tile.Min.X)*sx-float32(start.X))*px,
			r.Y+(float32(tile.Min.Y)*sy-float32(start.Y))*py,
			float32(tile.Dx())*sx*px, float32(tile.Dy())*sy*py)
	})
	// Paint last so panning a magnified tile cannot cover the outline.
	canvas.Border(outer, blue, border, 0)
	if p.status != "" && r.W >= 56 && r.H >= 32 {
		b := box(r.X+(r.W-54)/2, r.Y+r.H-29, 54, 23)
		canvas.Fill(b, st.RGBA(19, 31, 54, .82), 6)
		label(canvas, b, p.status, 12, white, true)
	}
}
