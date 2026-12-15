package main

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Only the main thread touches the view model. Background decoders hand off
// their results on that thread and check the gallery generation first.
type dashboard struct {
	s                 *Studio
	page, mode, toast *ui.Signal[string]
	options           *ui.Signal[Options]
	revision          *ui.Signal[int]
	items             *ui.Signal[[]Item]
	posters           map[string]*ui.Signal[*ui.Bitmap]
	epoch             int
	stopLoading       func()
	toastTimer        *time.Timer
	keyAction         string
	keyChoice         *ui.Signal[string]
	player            *ui.VideoPlayer
	preview           *ui.Bitmap
	strips            []*ui.Bitmap
	file              Item
	backPage          string
	login             bool
}

func newDashboard(s *Studio) *dashboard {
	o := s.config().Options
	if o.VideoFormat == "" {
		o.VideoFormat = "mp4"
	}
	if o.GIFFPS == 0 {
		o.GIFFPS = 10
	}
	return &dashboard{s: s, page: ui.NewSignal("sleep"), mode: ui.NewSignal("shot"), toast: ui.NewSignal(""),
		options: ui.NewSignal(o), revision: ui.NewSignal(0), items: ui.NewSignalFunc([]Item{}, nil),
		posters: map[string]*ui.Signal[*ui.Bitmap]{}, keyChoice: ui.NewSignal("")}
}
func (d *dashboard) open(settings bool) {
	d.goPage(pick(settings, "settings", "home"))
	if !settings {
		d.loadGallery()
	}
}
func (d *dashboard) suspend() {
	d.goPage("sleep")
	d.cancelLoading()
	d.items.Set(nil)
	clear(d.posters)
	d.message("")
}
func (d *dashboard) goPage(page string) {
	d.s.ShortcutEditor(page == "shortcut")
	if page != "preview" {
		d.closePlayer()
	}
	if page == "settings" {
		d.cancelLoading()
		if d.s.main != nil {
			d.login = mygo.App.OpenAtLogin()
		}
	}
	d.page.Set(page)
}
func (d *dashboard) back() {
	switch d.page.Peek() {
	case "preview":
		d.goPage(d.backPage)
		if d.s.active() == nil {
			d.loadGallery()
		}
	case "shortcut", "license":
		d.goPage("settings")
	case "history":
		d.goPage("home")
	case "settings":
		d.open(false)
	}
}
func (d *dashboard) message(msg string) {
	if d.toastTimer != nil {
		d.toastTimer.Stop()
		d.toastTimer = nil
	}
	d.toast.Set(msg)
	if w := d.s.main; w != nil && msg != "" {
		var timer *time.Timer
		timer = time.AfterFunc(3100*time.Millisecond, func() {
			w.Update(func() {
				if d.toastTimer == timer {
					d.toast.Set("")
				}
			})
		})
		d.toastTimer = timer
	}
}
func (d *dashboard) check(err error) bool {
	if err != nil {
		d.message(err.Error())
		return false
	}
	return true
}
func (d *dashboard) result(out Result) {
	if page := d.page.Peek(); page == "home" || page == "history" {
		d.loadGallery()
	}
	d.message(pick(out.Error+out.Warning != "", out.Error+out.Warning, out.Message))
}
func (d *dashboard) save(o Options) {
	if d.check(d.s.Configure(o)) {
		d.options.Set(o)
	} else {
		d.revision.Set(d.revision.Peek() + 1)
	}
}
func (d *dashboard) view() {
	ui.Shortcut(0, ui.KeyEscape, d.back)
	ui.Column().Style(st.Size(st.Fill), st.Background(white), st.TextColor(ink), st.FontSize(14)).Children(func() {
		ui.DynamicOn(d.page.Get, func(page string) {
			if page == "sleep" {
				return
			}
			d.header(page)
			switch page {
			case "home":
				ui.Column().Style(st.Grow(1), st.Padding(11, 28, 19, 28), st.Gap(15)).Children(func() {
					ui.Dynamic(func() {
						d.revision.Get()
						d.panel(d.mode.Get(), d.options.Get())
					})
					rule()
					d.gallery(false)
				})
			case "settings":
				d.settingsView()
			case "shortcut":
				d.keyView()
			case "license":
				ui.ScrollView().Style(st.Grow(1), st.Padding(12, 30, 24, 30)).Children(func() {
					ui.Text(d.s.Notices()).Style(st.FontSize(13), st.TextColor(muted))
				})
			case "history":
				ui.Column().Style(st.Grow(1), st.Padding(10, 28, 20, 28), st.Gap(12)).Children(func() { d.gallery(true) })
			case "preview":
				d.previewView()
			}
		})
		ui.Show(func() bool { return d.toast.Get() != "" }, func() {
			ui.Row().Style(st.Position(st.Absolute), st.Bottom(22), st.Left(28), st.Right(28), st.Justify(st.Center)).Children(func() {
				ui.Text(d.toast).Style(st.MaxWidth(555), st.TextColor(white), st.Background(ink), st.Radius(9), st.Padding(9, 15, 9, 15))
			})
		})
	})
}
func (d *dashboard) header(page string) {
	w := d.s.main
	ui.Row().Style(st.Height(67), st.Align(st.Center), st.Padding(0, 13, 0, 27), st.Gap(5)).Children(func() {
		if page != "home" {
			clickRow("返回", d.back).Style(st.Height(32), st.Padding(0, 10, 0, 10)).Children(func() {
				ui.Text("‹  返回").Style(st.FontSize(15), st.TextColor(blue))
			})
		}
		ui.Row().DragWindow().Style(st.Grow(1), st.Width(0), st.Align(st.Center), st.Height(st.Fill), st.Gap(10)).Children(func() {
			if page == "home" {
				ui.Image(logo()).Style(st.Size(30))
				ui.Text(appName).Style(st.FontWeight(st.Bold), st.FontSize(21))
			}
		})
		if page == "home" {
			ui.Dynamic(func() {
				mode := d.mode.Get()
				segments(mode, []string{"shot", "video"}, []string{"截图", "录屏"}, []string{"camera", "video"}, func(v string) { d.mode.Set(v) })
			})
		} else {
			title := map[string]string{"settings": "设置", "license": "开源许可", "shortcut": "自定义快捷键", "history": "最近文件", "preview": "文件预览"}[page]
			ui.Text(title).Style(st.FontWeight(st.Bold), st.FontSize(18))
		}
		ui.Row().Style(st.Width(0), st.Grow(1), st.Align(st.Center), st.Height(st.Fill), st.Gap(4)).Children(func() {
			ui.Box().DragWindow().Style(st.Grow(1), st.Height(st.Fill))
			if page == "home" {
				iconButton("settings", "设置", func() { d.goPage("settings") })
				ui.Box().Style(st.Size(1, 18), st.Background(stroke))
			}
			iconButton("minimize", "最小化", func() { w.Minimize() })
			iconButton("maximize", "最大化或还原", func() { w.ToggleMaximize() }).MaximizeButton()
			iconButton("close", "关闭", func() { w.Close() }).Style(st.Hover(st.Background(st.Hex("#ffe5ec"))))
		})
	})
}
func segments(active string, ids, titles, icons []string, set func(string)) {
	tabs := len(icons) > 0
	ui.Row().Style(st.Background(soft), st.Padding(pick(tabs, 4, 3)), st.Gap(2), st.Radius(pick(tabs, 12, 8))).Children(func() {
		for i, id := range ids {
			selected := id == active
			c := pick(selected, blue, muted)
			el := clickRow(titles[i], func() { set(id) }).Style(st.Height(pick(tabs, 34, 27)), st.Padding(0, 9, 0, 9))
			if tabs {
				el.Style(st.Width(96))
			} else if len(ids) == 2 {
				el.Style(st.Width(74))
			}
			if selected {
				el.Style(st.Background(white), st.Hover(st.Background(white)),
					st.Shadow(st.BoxShadow{Y: 1, Blur: 4, Color: st.RGBA(35, 56, 103, .14)}))
			}
			el.Children(func() {
				if tabs {
					glyph(icons[i], 18, c)
				}
				ui.Text(titles[i]).Style(st.SingleLine(true), st.TextColor(c), st.FontSize(pick(tabs, 14, 13)), st.FontWeight(pick(selected, st.Semibold, st.Regular)))
			})
		}
	})
}
func dropdown(title, cur string, ids, names []string, fn func(string)) {
	selected := ui.NewSignal(cur)
	ui.SelectNamed(selected, ids, func(val string) string {
		for i, id := range ids {
			if id == val {
				return names[i]
			}
		}
		return val
	}).Label(title).Style(st.Width(108), st.Height(30), st.FontSize(13), st.BorderWidth(0), st.Background(white))
	ui.Watch(selected.Get, func(v, _ string) { fn(v) })
}
func (d *dashboard) panel(mode string, o Options) {
	rec := mode == "video"
	gif := rec && o.VideoFormat == "gif"
	area := pick(rec, o.VideoArea, o.ShotArea)
	changeArea := func(v string) {
		if rec {
			o.VideoArea = v
		} else {
			o.ShotArea = v
		}
		d.save(o)
	}
	size := ui.Current().Size()
	ui.Row().Style(st.Height(func() st.Length { return st.Length(clamp(size.Get().Height-311, 220, 335)) }), st.Gap(26)).Children(func() {
		clickRow("切换全屏和框选区域", func() { changeArea(pick(area == "region", "full", "region")) }).
			Style(st.Width(0), st.Grow(1.18), st.Height(st.Fill), st.Overflow(st.Clip), st.Radius(15)).
			Draw(func(p *ui.Painter, r ui.Rect) { drawScene(p, r, area, rec, gif) })
		ui.Column().Style(st.Width(0), st.Grow(1), st.MinWidth(319), st.Height(st.Fill)).Children(func() {
			row := func(icon, title string, body func()) {
				ui.Row().Style(st.Align(st.Center), st.Gap(8), st.Grow(1), st.Height(0), st.Padding(0, 4, 0, 3)).Children(func() {
					glyph(icon, 17, muted)
					ui.Text(title).Style(st.SingleLine(true), st.NoShrink(true))
					spacer()
					body()
				})
			}
			row("region", pick(rec, "录屏范围", "截图范围"), func() {
				if rec {
					segments(area, []string{"region", "full"}, []string{"框选区域", "全屏"}, nil, changeArea)
				} else {
					segments(area, []string{"region", "scroll", "full"}, []string{"框选区域", "长截图", "全屏"}, nil, changeArea)
				}
			})
			rule()
			if rec {
				row("video", "录制格式", func() {
					segments(o.VideoFormat, []string{"mp4", "gif"}, []string{"MP4", "GIF"}, nil, func(v string) { o.VideoFormat = v; d.save(o) })
				})
				rule()
				row("film", "录制帧率", func() {
					values := pick(gif, []string{"5", "10", "15"}, []string{"15", "24", "30"})
					names := []string{}
					for _, v := range values {
						names = append(names, v+" FPS")
					}
					dropdown("帧率", strconv.Itoa(pick(gif, o.GIFFPS, o.FPS)), values, names, func(v string) {
						n, _ := strconv.Atoi(v)
						if gif {
							o.GIFFPS = n
						} else {
							o.FPS = n
						}
						d.save(o)
					})
				})
				if !gif {
					rule()
					row("sound", "声音来源", func() {
						dropdown("声音", o.Audio, []string{"off", "system", "mic"}, []string{"静音", "系统声音", "麦克风"}, func(v string) { o.Audio = v; d.save(o) })
					})
				}
			} else {
				row("image", "图片格式", func() {
					dropdown("图片格式", o.Format, []string{"png", "jpg"}, []string{"PNG", "JPG"}, func(v string) { o.Format = v; d.save(o) })
				})
			}
			rule()
			row("timer", pick(rec, "录制倒计时", "延时截图"), func() {
				dropdown("延时", strconv.Itoa(pick(rec, o.VideoDelay, o.ShotDelay)), []string{"0", "3", "5", "10"}, []string{"无延时", "3 秒", "5 秒", "10 秒"}, func(v string) {
					n, _ := strconv.Atoi(v)
					if rec {
						o.VideoDelay = n
					} else {
						o.ShotDelay = n
					}
					d.save(o)
				})
			})
			if !rec {
				rule()
				row("copy", "复制到剪贴板", func() { flip(o.Copy, func() { o.Copy = !o.Copy; d.save(o) }) })
			}
			ui.Box().Style(st.Height(10))
			title, icon := "开始截图", "camera"
			if rec {
				title, icon = pick(area == "region", "选择录制区域", pick(gif, "录制全屏 GIF", "开始全屏录制")), "video"
			} else if area == "scroll" {
				title, icon = "选择长截图区域", "longShot"
			}
			clickRow(title, func() { d.check(d.s.Start(mode)) }).Style(st.Height(46), st.Width(st.Fill), st.Gap(8), st.Background(blue), st.Hover(st.Background(st.Hex("#1d52e4"))), st.Radius(11),
				st.Shadow(st.BoxShadow{Y: 3, Blur: 9, Color: st.RGBA(43, 99, 242, .18)})).Children(func() {
				glyph(icon, 20, white)
				ui.Text(title).Style(st.FontSize(pick(len(d.s.keys[mode]) > 16, 14, 16)), st.FontWeight(st.Bold), st.TextColor(white), st.SingleLine(true))
				if k := d.s.keys[mode]; k != "" {
					ui.Text(strings.ReplaceAll(k, "+", " + ")).Style(st.TextColor(white), st.FontSize(11), st.FontWeight(st.Semibold), st.Padding(4, 6, 4, 6), st.Background(st.RGBA(255, 255, 255, .16)), st.Radius(5))
				}
			})
		})
	})
}
func drawScene(p *ui.Painter, r ui.Rect, area string, rec, gif bool) {
	p.Clip(r, 15, func() {
		p.Fill(r, blue, 15)
		p.Image(landscape(), r, ui.Cover)
		w, h := r.W*.67, r.H*.63
		if area == "full" {
			w, h = r.W-34, r.H-34
		}
		a := box(r.X+(r.W-w)/2, r.Y+(r.H-h)/2, w, h)
		shadeOutside(p, r, a, st.RGBA(4, 26, 65, .24))
		p.StrokeDashed(a, white, 3, 1)
		for _, x := range []float32{a.X, a.X + w - 3} {
			for _, y := range []float32{a.Y, a.Y + h - 3} {
				p.Fill(box(x-pick(x > a.X, float32(11), 0), y, 14, 3), white, 1)
				p.Fill(box(x, y-pick(y > a.Y, float32(11), 0), 3, 14), white, 1)
			}
		}
		if rec || area == "scroll" {
			b := box(a.X+w/2-42, a.Y+h-37, 84, 26)
			p.Fill(b, st.RGBA(17, 32, 60, .8), 7)
			if rec {
				p.Fill(box(b.X+9, b.Y+9, 8, 8), coral, 4)
			}
			label(p, box(b.X+10, b.Y, 70, 26), pick(rec, pick(gif, "GIF · 无声", "REC"), "长截图"), 12, white, true)
		}
		cursor := box(a.X+w-24, a.Y+h-24, 36, 36)
		p.Icon(vectors()["cursor"], cursor, white)
		p.Icon(vectors()["cursor"], box(cursor.X+3, cursor.Y+3, 30, 30), ink)
	})
}
func shadeOutside(p *ui.Painter, r, a ui.Rect, c st.Color) {
	for _, b := range []ui.Rect{box(r.X, r.Y, r.W, a.Y-r.Y), box(r.X, a.Y+a.H, r.W, r.Y+r.H-a.Y-a.H),
		box(r.X, a.Y, a.X-r.X, a.H), box(a.X+a.W, a.Y, r.X+r.W-a.X-a.W, a.H)} {
		if b.W > 0 && b.H > 0 {
			p.Fill(b, c, 0)
		}
	}
}
