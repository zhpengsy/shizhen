package app

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/media"
	"jietuluping/internal/widget"
)

// Only the main thread touches the view model. Background decoders hand off
// their results on that thread and check the gallery generation first.
type dashboard struct {
	s                 *Studio
	page, mode, toast *ui.Signal[string]
	options           *ui.Signal[Options]
	revision          *ui.Signal[int]
	items             *ui.Signal[[]media.Item]
	filter            *ui.Signal[string]
	historyScroll     *ui.ScrollState
	posters           map[string]*ui.Signal[*ui.Bitmap]
	posterFolder      string
	listing           bool
	epoch             int
	stopLoading       func()
	toastTimer        *time.Timer
	keyAction         string
	keyChoice         *ui.Signal[string]
	player            *ui.VideoPlayer
	previewMuted      *ui.Signal[bool]
	photo             *photoView
	copying           bool
	previewFailed     bool
	file              *ui.Signal[media.Item]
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
		options: ui.NewSignal(o), revision: ui.NewSignal(0), items: ui.NewSignalFunc([]media.Item{}, nil),
		filter: ui.NewSignal("all"), file: ui.NewSignal(media.Item{}), historyScroll: ui.NewScrollState(),
		previewMuted: ui.NewSignal(false),
		posters:      map[string]*ui.Signal[*ui.Bitmap]{}, keyChoice: ui.NewSignal("")}
}

func (d *dashboard) open(settings bool) {
	d.goPage(widget.Pick(settings, "settings", "home"))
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
		if page != "history" {
			d.filter.Set("all")
			d.historyScroll.ScrollTo(0, 0)
		}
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
	case "history", "settings":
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
	d.message(widget.Pick(out.Error+out.Warning != "", out.Error+out.Warning, out.Message))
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
	ui.Column().Style(st.Size(st.Fill), st.Background(widget.White), st.TextColor(widget.Ink), st.FontSize(14)).Children(func() {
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
					widget.Rule()
					d.gallery(false)
				})
			case "settings":
				d.settingsView()
			case "shortcut":
				d.keyView()
			case "license":
				ui.ScrollView().Style(st.Grow(1), st.Padding(12, 30, 24, 30)).Children(func() {
					ui.Text(d.s.Notices()).Style(st.FontSize(13), st.TextColor(widget.Muted))
				})
			case "history":
				ui.Column().Style(st.Grow(1), st.Padding(10, 28, 20, 28), st.Gap(12)).Children(func() { d.gallery(true) })
			case "preview":
				ui.DynamicOn(d.file.Get, d.previewView)
			}
		})
		ui.Show(func() bool { return d.toast.Get() != "" }, func() {
			ui.Row().Style(st.Position(st.Absolute), st.Bottom(22), st.Left(28), st.Right(28), st.Justify(st.Center)).Children(func() {
				ui.Text(d.toast).Style(st.MaxWidth(555), st.TextColor(widget.White), st.Background(widget.Ink), st.Radius(9), st.Padding(9, 15, 9, 15))
			})
		})
	})
}

func (d *dashboard) header(page string) {
	w := d.s.main
	ui.Row().Style(st.Height(67), st.Align(st.Center), st.Padding(0, 13, 0, 13), st.Gap(5)).Children(func() {
		leading := ui.Row().Style(st.Grow(1), st.Width(0), st.Align(st.Center), st.Height(st.Fill), st.Gap(10))
		if page == "home" {
			leading.DragWindow().Style(st.Padding(0, 0, 0, 14))
		}
		leading.Children(func() {
			if page == "home" {
				ui.Image(widget.Logo()).Style(st.Size(30))
				ui.Text(appName).Style(st.FontWeight(st.Bold), st.FontSize(21))
			} else {
				widget.ClickRow("返回", d.back).Tooltip("返回  Esc").Style(st.Height(34), st.Padding(0, 10, 0, 10)).Children(func() {
					widget.Glyph("left", 17, widget.Blue)
					ui.Text("返回").Style(st.FontSize(14), st.TextColor(widget.Blue))
				})
				ui.Box().DragWindow().Style(st.Grow(1), st.Height(st.Fill))
			}
		})
		if page == "home" {
			ui.Dynamic(func() {
				mode := d.mode.Get()
				widget.Segments(mode, []string{"shot", "video"}, []string{"截图", "录屏"}, []string{"camera", "video"}, func(v string) { d.mode.Set(v) })
			})
		} else if page == "preview" {
			d.previewNavigation()
			ui.Dynamic(func() {
				d.file.Get()
				d.revision.Get()
				if d.photo != nil {
					d.photo.controls()
				}
			})
		} else {
			title := map[string]string{"settings": "设置", "license": "开源许可", "shortcut": "自定义快捷键", "history": "最近文件"}[page]
			ui.Text(title).Style(st.FontWeight(st.Bold), st.FontSize(18))
		}
		ui.Row().Style(st.Width(0), st.Grow(1), st.Align(st.Center), st.Height(st.Fill), st.Gap(4)).Children(func() {
			ui.Box().DragWindow().Style(st.Grow(1), st.Height(st.Fill))
			if page == "home" {
				widget.IconButton("settings", "设置", func() { d.goPage("settings") })
				ui.Box().Style(st.Size(1, 18), st.Background(widget.Stroke))
			}
			widget.IconButton("minimize", "最小化", func() { w.Minimize() })
			widget.IconButton("maximize", "最大化或还原", func() { w.ToggleMaximize() }).MaximizeButton()
			widget.IconButton("close", "关闭", func() { w.Close() }).Style(st.Hover(st.Background(st.Hex("#ffe5ec"))))
		})
	})
}

func (d *dashboard) panel(mode string, o Options) {
	rec := mode == "video"
	gif := rec && o.VideoFormat == "gif"
	area := widget.Pick(rec, o.VideoArea, o.ShotArea)
	changeArea := func(v string) {
		if rec {
			o.VideoArea = v
		} else {
			o.ShotArea = v
		}
		d.save(o)
	}
	size := ui.Current().Size()
	ui.Row().Style(st.Height(func() st.Length { return st.Length(widget.Clamp(size.Get().Height-311, 220, 335)) }), st.Gap(26)).Children(func() {
		widget.ClickRow("切换全屏和框选区域", func() { changeArea(widget.Pick(area == "region", "full", "region")) }).
			Style(st.Width(0), st.Grow(1.18), st.Height(st.Fill), st.Overflow(st.Clip), st.Radius(15)).
			Draw(func(p *ui.Painter, r ui.Rect) { drawScene(p, r, area, rec, gif) })
		ui.Column().Style(st.Width(0), st.Grow(1), st.MinWidth(319), st.Height(st.Fill)).Children(func() {
			row := func(icon, title string, body func()) {
				ui.Row().Style(st.Align(st.Center), st.Gap(8), st.Grow(1), st.Height(0), st.Padding(0, 4, 0, 3)).Children(func() {
					widget.Glyph(icon, 17, widget.Muted)
					ui.Text(title).Style(st.SingleLine(true), st.NoShrink(true))
					widget.Spacer()
					body()
				})
			}
			row("region", widget.Pick(rec, "录屏范围", "截图范围"), func() {
				widget.Segments(area, []string{"region", "full"}, []string{"框选区域", "全屏"}, nil, changeArea)
			})
			widget.Rule()
			if rec {
				row("video", "录制格式", func() {
					widget.Segments(o.VideoFormat, []string{"mp4", "gif"}, []string{"MP4", "GIF"}, nil, func(v string) { o.VideoFormat = v; d.save(o) })
				})
				widget.Rule()
				row("film", "录制帧率", func() {
					values := widget.Pick(gif, []string{"5", "10", "15"}, []string{"15", "24", "30"})
					names := []string{}
					for _, v := range values {
						names = append(names, v+" FPS")
					}
					widget.Dropdown("帧率", strconv.Itoa(widget.Pick(gif, o.GIFFPS, o.FPS)), values, names, func(v string) {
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
					widget.Rule()
					row("sound", "声音来源", func() {
						widget.Dropdown("声音", o.Audio, []string{"off", "system", "mic"}, []string{"静音", "系统声音", "麦克风"}, func(v string) { o.Audio = v; d.save(o) })
					})
				}
			} else {
				row("image", "图片格式", func() {
					widget.Dropdown("图片格式", o.Format, []string{"png", "jpg"}, []string{"PNG", "JPG"}, func(v string) { o.Format = v; d.save(o) })
				})
			}
			widget.Rule()
			row("timer", widget.Pick(rec, "录制倒计时", "延时截图"), func() {
				widget.Dropdown("延时", strconv.Itoa(widget.Pick(rec, o.VideoDelay, o.ShotDelay)), []string{"0", "3", "5", "10"}, []string{"无延时", "3 秒", "5 秒", "10 秒"}, func(v string) {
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
				widget.Rule()
				row("copy", "复制到剪贴板", func() { widget.Flip(o.Copy, func() { o.Copy = !o.Copy; d.save(o) }) })
			}
			ui.Box().Style(st.Height(10))
			title, icon := "开始截图", "camera"
			if rec {
				title, icon = widget.Pick(area == "region", "选择录制区域", widget.Pick(gif, "录制全屏 GIF", "开始全屏录制")), "video"
			}
			widget.ClickRow(title, func() { d.check(d.s.Start(mode)) }).Style(st.Height(46), st.Width(st.Fill), st.Gap(8), st.Background(widget.Blue), st.Hover(st.Background(st.Hex("#1d52e4"))), st.Radius(11),
				st.Shadow(st.BoxShadow{Y: 3, Blur: 9, Color: st.RGBA(43, 99, 242, .18)})).Children(func() {
				widget.Glyph(icon, 20, widget.White)
				ui.Text(title).Style(st.FontSize(widget.Pick(len(d.s.keys[mode]) > 16, 14, 16)), st.FontWeight(st.Bold), st.TextColor(widget.White), st.SingleLine(true))
				if k := d.s.keys[mode]; k != "" {
					ui.Text(strings.ReplaceAll(k, "+", " + ")).Style(st.TextColor(widget.White), st.FontSize(11), st.FontWeight(st.Semibold), st.Padding(4, 6, 4, 6), st.Background(st.RGBA(255, 255, 255, .16)), st.Radius(5))
				}
			})
		})
	})
}

func drawScene(p *ui.Painter, r ui.Rect, area string, rec, gif bool) {
	p.Clip(r, 15, func() {
		p.Fill(r, widget.Blue, 15)
		p.Image(widget.Landscape(), r, ui.Cover)
		w, h := r.W*.67, r.H*.63
		if area == "full" {
			w, h = r.W-34, r.H-34
		}
		a := widget.Box(r.X+(r.W-w)/2, r.Y+(r.H-h)/2, w, h)
		widget.ShadeOutside(p, r, a, st.RGBA(4, 26, 65, .24))
		p.StrokeDashed(a, widget.White, 3, 1)
		for _, x := range []float32{a.X, a.X + w - 3} {
			for _, y := range []float32{a.Y, a.Y + h - 3} {
				p.Fill(widget.Box(x-widget.Pick(x > a.X, float32(11), 0), y, 14, 3), widget.White, 1)
				p.Fill(widget.Box(x, y-widget.Pick(y > a.Y, float32(11), 0), 3, 14), widget.White, 1)
			}
		}
		if rec {
			b := widget.Box(a.X+w/2-42, a.Y+h-37, 84, 26)
			p.Fill(b, st.RGBA(17, 32, 60, .8), 7)
			p.Fill(widget.Box(b.X+9, b.Y+9, 8, 8), widget.Coral, 4)
			widget.Label(p, widget.Box(b.X+10, b.Y, 70, 26), widget.Pick(gif, "GIF · 无声", "REC"), 12, widget.White, true)
		}
		cursor := widget.Box(a.X+w-24, a.Y+h-24, 36, 36)
		p.Icon(widget.Vectors()["cursor"], cursor, widget.White)
		p.Icon(widget.Vectors()["cursor"], widget.Box(cursor.X+3, cursor.Y+3, 30, 30), widget.Ink)
	})
}
