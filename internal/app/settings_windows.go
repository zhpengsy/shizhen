package app

import (
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/release"
	"jietuluping/internal/widget"
)

func sectionTitle(title string) {
	ui.Text(title).Style(st.FontSize(16), st.FontWeight(st.Bold), st.TextColor(widget.Ink))
}

const (
	settingsHeader   = 60
	settingsMaxWidth = 1040
	settingsInset    = 22
	settingsGap      = 14
)

var (
	settingsBackground = widget.Pair("#f5f7fb", "#11151e")
	settingsSurface    = widget.Pair("#ffffff", "#1c2330")
	settingsBorder     = widget.Pair("#e5eaf3", "#2c3547")
	settingsHover      = widget.Pair("#f3f6fd", "#273245")
	settingsViolet     = widget.Pair("#7049db", "#b7a3ff")
	settingsTitles     = map[string]string{"settings": "设置", "license": "开源许可", "shortcut": "自定义快捷键", "speech": "语音模型"}
)

func (d *dashboard) settingsView() {
	size := ui.Current().Size()
	settingsScroll(func() {
		d.themeSelector()
		ui.Row().Style(st.Height(0), st.Grow(4), st.Gap(settingsGap)).Children(func() {
			settingsPanel(func() {
				settingsTitle("keys", "全局快捷键", widget.Link)
				for _, spec := range shortcuts {
					d.shortcutRow(spec)
				}
			})
			settingsPanel(d.systemSettings)
		})
		ui.Row().Style(st.Height(0), st.Grow(3), st.Gap(settingsGap)).Children(func() {
			settingsPanel(d.fileSettings)
			settingsPanel(func() {
				settingsTitle("cursor", "鼠标指针", widget.Success)
				settingsSwitch("截图包含鼠标", "", func() bool { return d.options.Get().ShotCursor }, func() {
					o := d.options.Peek()
					o.ShotCursor = !o.ShotCursor
					d.save(o)
				})
				settingsSwitch("录屏包含鼠标", "", func() bool { return d.options.Get().VideoCursor }, func() {
					o := d.options.Peek()
					o.VideoCursor = !o.VideoCursor
					d.save(o)
				})
			})
		})
		d.settingsFooter()
	}, st.Height(func() st.Length {
		// Fit the actual client height after Windows has taken its borders.
		return st.Length(widget.Clamp(size.Get().Height-settingsHeader, 418, 614))
	}))
}

// Limit line length and switch travel on maximized windows.
func settingsScroll(body func(), extra ...st.Attr) {
	ui.ScrollView().Style(st.Grow(1), st.Height(0), st.Align(st.Center)).Children(func() {
		ui.Column().Style(st.Width(st.Fill), st.MaxWidth(settingsMaxWidth), st.NoShrink(true),
			st.Padding(0, settingsInset, 12, settingsInset), st.Gap(12)).Style(extra...).Children(body)
	})
}

func settingsPanel(body func()) {
	settingsCard(ui.Column()).Style(st.Width(0), st.Grow(1), st.Height(st.Fill), st.Padding(10, 10, 8, 10)).Children(body)
}

func settingsCard(el ui.Element) ui.Element {
	return el.Style(st.Radius(15), st.Background(settingsSurface), st.BorderWidth(1), st.BorderColor(settingsBorder),
		st.Shadow(st.BoxShadow{Y: 2, Blur: 6, Color: st.RGBA(26, 46, 82, .035)}))
}

func settingsTitle(icon, title string, tint st.Color) {
	ui.Row().Style(st.Align(st.Center), st.Height(34), st.Gap(9), st.Padding(0, 0, 0, 9)).Children(func() {
		widget.Glyph(icon, 20, tint)
		sectionTitle(title)
	})
}

// Keep the entire row focusable, with one switch and one keyboard stop.
func settingsSwitch(title, hint string, on func() bool, change func()) ui.Element {
	return widget.ClickRow(title, change).Role(ui.RoleSwitch).Checked(on).Style(st.Height(0), st.Grow(1),
		st.Padding(0, 10, 0, 10), st.Gap(9), st.Hover(st.Background(settingsHover)),
		st.Disabled(st.Opacity(.6), st.Cursor(st.CursorDefault))).Children(func() {
		ui.Text(title).Style(st.SingleLine(true))
		if hint != "" {
			ui.Text(hint).Style(st.FontSize(12), st.TextColor(widget.Muted), st.SingleLine(true)).TooltipTruncated()
		}
		widget.Spacer()
		ui.DynamicOn(on, widget.SwitchTrack)
	})
}

func (d *dashboard) systemSettings() {
	tray := d.s.tray != nil
	settingsTitle("sliders", "后台运行与性能", settingsViolet)
	settingsSwitch("关闭时隐藏到托盘", widget.Pick(tray, "", "托盘不可用"), func() bool {
		return tray && d.options.Get().CloseToTray
	}, func() {
		o := d.options.Peek()
		o.CloseToTray = !o.CloseToTray
		d.save(o)
	}).Disabled(!tray).Tooltip(widget.Pick(tray, "关闭窗口后保留托盘图标和全局快捷键", "托盘不可用，关闭窗口将退出拾帧"))
	settingsSwitch("登录 Windows 时在后台启动", "", func() bool { d.revision.Get(); return d.login }, func() {
		if d.check(d.s.SetOpenAtLogin(!d.login)) {
			d.login = !d.login
			d.revision.Set(d.revision.Peek() + 1)
		}
	}).Disabled(func() bool { d.revision.Get(); return !tray && !d.login })
	settingsSwitch("GPU 加速", "重启后生效", func() bool { return d.options.Get().GPU }, func() {
		o := d.options.Peek()
		o.GPU = !o.GPU
		d.save(o)
	}).Tooltip("开启后绘制更流畅，关闭可节省内存。退出拾帧并重新打开后生效。")
}

func (d *dashboard) fileSettings() {
	ui.Row().Style(st.Align(st.Center), st.Padding(0, 8, 0, 0)).Children(func() {
		settingsTitle("folder", "保存位置", widget.Pair("#d47a0b", "#ffc568"))
		widget.Spacer()
		widget.ClickRow("更改", func() {
			before := d.s.config().Folder
			if folder, err := d.s.ChooseFolder(); d.check(err) && folder != before {
				d.revision.Set(d.revision.Peek() + 1)
				d.items.Set(nil)
				clear(d.posters)
			}
		}).Tooltip("更改截图和录屏的保存位置").Style(st.Height(29), st.Padding(0, 12, 0, 12),
			st.Background(widget.Soft), st.Hover(st.Background(widget.Pale))).Children(func() {
			ui.Text("更改").Style(st.FontSize(13), st.TextColor(widget.Link), st.FontWeight(st.Semibold))
		})
	})
	path := func() string { d.revision.Get(); return d.s.config().Folder }
	widget.ClickRow("打开保存目录", func() { d.check(d.s.OpenFolder()) }).Tooltip(path).Style(st.Grow(1), st.Height(0),
		st.Padding(0, 10, 0, 10), st.Hover(st.Background(settingsHover))).Children(func() {
		ui.Text(path).Style(st.Width(0), st.Grow(1), st.FontSize(13), st.TextColor(widget.Muted), st.SingleLine(true))
		widget.Glyph("external", 15, widget.Muted)
	})
	ui.Box().Style(st.Height(1), st.Margin(2, 10, 2, 10), st.Background(settingsBorder))
	widget.ClickRow("语音模型", func() { d.goPage("speech") }).Style(st.Grow(1), st.Height(14), st.Gap(9),
		st.Padding(0, 8, 0, 9), st.Hover(st.Background(settingsHover))).Children(func() {
		widget.Glyph("captions", 20, settingsViolet)
		sectionTitle("语音模型")
		widget.Spacer()
		ui.Text("管理").Style(st.FontSize(13), st.TextColor(widget.Muted))
		widget.Glyph("right", 16, widget.Muted)
	})
}

func (d *dashboard) settingsFooter() {
	ui.Row().Style(st.Height(36), st.Align(st.Center), st.Gap(8)).Children(func() {
		ui.Image(widget.Logo()).Style(st.Size(20))
		ui.Text("拾帧 "+release.Version+"  ·  Windows 原生版").Style(st.TextColor(widget.Muted), st.FontSize(12))
		widget.Spacer()
		action := func(name, icon string, fn func()) {
			widget.ClickRow(name, fn).Style(st.Height(32), st.Padding(0, 8, 0, 8),
				st.Hover(st.Background(widget.Pick(icon == "power", widget.CloseHover, widget.Pale)))).Children(func() {
				widget.Glyph(icon, 16, widget.Muted)
				ui.Text(name).Style(st.FontSize(13), st.TextColor(widget.Muted))
			})
		}
		action("开源许可", "info", func() { d.goPage("license") })
		ui.Box().Style(st.Size(1, 14), st.Background(widget.SwitchOff))
		action("退出拾帧", "power", d.s.Quit)
	})
}
