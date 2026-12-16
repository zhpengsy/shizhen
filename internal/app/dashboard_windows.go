package app

import (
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
	s             *Studio
	page, toast   *ui.Signal[string]
	options       *ui.Signal[Options]
	recording     *ui.Signal[recordingPhase]
	revision      *ui.Signal[int]
	items         *ui.Signal[[]media.Item]
	filter        *ui.Signal[string]
	historyScroll *ui.ScrollState
	homeFilter    string
	homeLimit     int
	posters       map[string]*ui.Signal[*ui.Bitmap]
	posterFolder  string
	listing       bool
	epoch         int
	stopLoading   func()
	toastTimer    *time.Timer
	keyAction     string
	keyChoice     *ui.Signal[string]
	player        *ui.VideoPlayer
	previewMuted  *ui.Signal[bool]
	photo         *photoView
	copying       bool
	previewFailed bool
	file          *ui.Signal[media.Item]
	backPage      string
	login         bool
	models        modelManager
}

func newDashboard(s *Studio) *dashboard {
	o := s.config().Options
	if o.VideoFormat == "" {
		o.VideoFormat = "mp4"
	}
	if o.GIFFPS == 0 {
		o.GIFFPS = 10
	}
	return &dashboard{s: s, page: ui.NewSignal("sleep"), toast: ui.NewSignal(""),
		options: ui.NewSignal(o), recording: ui.NewSignal(recIdle), revision: ui.NewSignal(0), items: ui.NewSignalFunc([]media.Item{}, nil),
		homeLimit: 8, homeFilter: "all", filter: ui.NewSignal("all"), file: ui.NewSignal(media.Item{}), historyScroll: ui.NewScrollState(),
		previewMuted: ui.NewSignal(false),
		posters:      map[string]*ui.Signal[*ui.Bitmap]{}, keyChoice: ui.NewSignal("")}
}

func (d *dashboard) isRecording() bool { return d.recording.Get() != recIdle }

func (d *dashboard) open(settings bool) {
	d.goPage(widget.Pick(settings, "settings", "home"))
	if !settings {
		d.loadGallery()
	}
}

func (d *dashboard) suspend() {
	d.homeFilter = "all"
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
			d.filter.Set(d.homeFilter)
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
	case "shortcut", "license", "speech":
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
		if d.s.main != nil && themeSource(o.Theme) != themeSource(d.options.Peek().Theme) {
			mygo.Theme.SetSource(themeSource(o.Theme))
		}
		d.options.Set(o)
	} else {
		d.revision.Set(d.revision.Peek() + 1)
	}
}

func (d *dashboard) view() {
	ui.Shortcut(0, ui.KeyEscape, d.back)
	ui.Column().Style(st.Size(st.Fill), st.Background(func() st.Color {
		return widget.Pick(settingsTitles[d.page.Get()] != "", settingsBackground, widget.Surface)
	}), st.TextColor(widget.Ink), st.FontSize(14)).Children(func() {
		ui.DynamicOn(d.page.Get, func(page string) {
			if page == "sleep" {
				return
			}
			d.header(page)
			switch page {
			case "home":
				d.home()
			case "settings":
				d.settingsView()
			case "speech":
				d.modelSettings()
			case "shortcut":
				d.keyView()
			case "license":
				settingsScroll(func() {
					settingsCard(ui.Column()).Style(st.NoShrink(true), st.Padding(20)).Children(func() {
						ui.Text(d.s.Notices()).Style(st.FontSize(13), st.TextColor(widget.Ink))
					})
				})
			case "history":
				ui.Column().Style(st.Grow(1), st.Padding(10, 28, 20, 28), st.Gap(12)).Children(func() { d.gallery(true) })
			case "preview":
				ui.DynamicOn(d.file.Get, d.previewView)
			}
		})
		ui.Show(func() bool { return d.toast.Get() != "" }, func() {
			ui.Row().Style(st.Position(st.Absolute), st.Bottom(22), st.Left(28), st.Right(28), st.Justify(st.Center)).Children(func() {
				ui.Text(d.toast).Style(st.MaxWidth(555), st.TextColor(widget.White), st.Background(widget.Pair("#17243d", "#36425b")), st.Radius(9), st.Padding(9, 15, 9, 15))
			})
		})
	})
}

func (d *dashboard) header(page string) {
	w := d.s.main
	settingsTitle := settingsTitles[page]
	height := widget.Pick(page == "home", homeHeader, 67)
	if settingsTitle != "" {
		height = settingsHeader
	}
	ui.Row().Style(st.Height(height), st.NoShrink(true), st.Align(st.Center), st.Padding(0, 12, 0, 10), st.Gap(5)).Children(func() {
		leading := ui.Row().Style(st.Grow(1), st.Width(0), st.Align(st.Center), st.Height(st.Fill), st.Gap(10))
		if page == "home" {
			leading.DragWindow().Style(st.Padding(0, 0, 0, 14))
		}
		leading.Children(func() {
			if page == "home" {
				ui.Image(widget.Logo()).Style(st.Size(30))
				ui.Text(appName).Style(st.FontWeight(st.Bold), st.FontSize(21))
			} else if settingsTitle != "" {
				widget.ClickRow("返回", d.back).Tooltip("返回  Esc").Style(st.Size(34), st.Margin(0, 0, 0, 5),
					st.Hover(st.Background(widget.Pale))).Children(func() { widget.Glyph("back", 20, widget.Ink) })
				ui.Text(settingsTitle).DragWindow().Style(st.FontWeight(st.Bold), st.FontSize(21))
				ui.Box().DragWindow().Style(st.Grow(1), st.Height(st.Fill))
			} else {
				widget.ClickRow("返回", d.back).Tooltip("返回  Esc").Style(st.Height(34), st.Padding(0, 10, 0, 10)).Children(func() {
					widget.Glyph("left", 17, widget.Link)
					ui.Text("返回").Style(st.FontSize(14), st.TextColor(widget.Link))
				})
				ui.Box().DragWindow().Style(st.Grow(1), st.Height(st.Fill))
			}
		})
		if page == "preview" {
			d.previewNavigation()
			ui.Dynamic(func() {
				d.file.Get()
				d.revision.Get()
				if d.photo != nil {
					d.photo.controls()
				}
			})
		} else if page == "history" {
			ui.Text("最近文件").Style(st.FontWeight(st.Bold), st.FontSize(18))
		}
		ui.Row().Style(st.Width(0), st.Grow(1), st.Align(st.Center), st.Height(st.Fill), st.Gap(4)).Children(func() {
			ui.Box().DragWindow().Style(st.Grow(1), st.Height(st.Fill))
			if page == "home" {
				widget.ClickRow("打开目录", func() { d.check(d.s.OpenFolder()) }).Style(st.Height(32), st.Padding(0, 9, 0, 9)).Children(func() {
					widget.Glyph("folder", 17, widget.Muted)
					ui.Text("打开目录").Style(st.FontSize(13), st.TextColor(widget.Muted))
				})
				widget.IconButton("settings", "设置", func() { d.goPage("settings") }).Disabled(d.isRecording).Style(st.Disabled(st.Opacity(.42)))
				ui.Box().Style(st.Size(1, 18), st.Background(widget.Stroke))
			}
			widget.IconButton("minimize", "最小化", func() { w.Minimize() })
			widget.IconButton("maximize", "最大化或还原", func() { w.ToggleMaximize() }).MaximizeButton()
			widget.IconButton("close", "关闭", func() { w.Close() }).Style(st.Hover(st.Background(widget.CloseHover)))
		})
	})
}
