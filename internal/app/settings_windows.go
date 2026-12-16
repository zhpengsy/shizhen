package app

import (
	"fmt"
	"strconv"
	"strings"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/release"
	"jietuluping/internal/widget"
)

func sectionTitle(title string) {
	ui.Text(title).Style(st.FontSize(16), st.FontWeight(st.Bold), st.TextColor(widget.Ink))
}

func (d *dashboard) settingsView() {
	ui.ScrollView().Style(st.Grow(1), st.Padding(4, 36, 12, 36), st.Gap(8)).Children(func() {
		d.themeSelector()
		widget.Rule()
		sectionTitle("保存位置")
		ui.Row().Style(st.Height(40), st.Align(st.Center), st.Gap(12)).Children(func() {
			widget.Glyph("folder", 18, widget.Muted)
			ui.Text(func() string { d.revision.Get(); return d.s.config().Folder }).Style(st.TextColor(widget.Muted), st.Grow(1), st.Width(0), st.SingleLine(true)).TooltipTruncated()
			widget.ActionButton("更改", "", false, func() {
				_, err := d.s.ChooseFolder()
				if d.check(err) {
					d.revision.Set(d.revision.Peek() + 1)
					d.items.Set(nil)
					clear(d.posters)
				}
			})
		})
		widget.Rule()
		sectionTitle("全局快捷键")
		ui.Row().Style(st.Gap(12)).Children(func() {
			for _, spec := range shortcuts {
				widget.ClickRow(spec.label, func() {
					d.keyAction = spec.action
					d.keyChoice.Set(d.s.config().Shortcuts[spec.action])
					d.goPage("shortcut")
				}).Style(st.Grow(1), st.Width(0), st.Height(68), st.Background(widget.Soft), st.Padding(0, 12, 0, 12), st.Hover(st.Background(widget.Pale))).Children(func() {
					key := d.s.keys[spec.action]
					if key == "" {
						key = widget.Pick(d.s.config().Shortcuts[spec.action] == shortcutOff, "已停用", "未注册 · 点击重试")
					}
					ui.Column().Style(st.Gap(6), st.Width(0), st.Grow(1)).Children(func() {
						ui.Text(spec.label).Style(st.FontSize(13))
						ui.Text(key).Style(st.SingleLine(true), st.TextColor(widget.Link), st.FontWeight(st.Semibold)).TooltipTruncated()
					})
					widget.Glyph("pen", 15, widget.Muted)
				})
			}
		})
		widget.Rule()
		ui.Dynamic(func() {
			d.revision.Get()
			o := d.options.Get()
			toggle := func(title string, on bool, fn func()) {
				ui.Row().Style(st.Height(32), st.Grow(1), st.Width(0), st.Align(st.Center)).Children(func() {
					ui.Text(title).Style(st.FontSize(14))
					widget.Spacer()
					widget.Flip(on, fn)
				})
			}
			sectionTitle("鼠标指针")
			ui.Row().Style(st.Gap(44)).Children(func() {
				toggle("截图包含鼠标", o.ShotCursor, func() { o.ShotCursor = !o.ShotCursor; d.save(o) })
				toggle("录屏包含鼠标", o.VideoCursor, func() { o.VideoCursor = !o.VideoCursor; d.save(o) })
			})
			widget.Rule()
			sectionTitle("后台运行")
			if d.s.tray == nil {
				ui.Text("系统托盘不可用，关闭窗口将退出拾帧").Style(st.TextColor(widget.Muted))
			}
			ui.Row().Style(st.Gap(44)).Children(func() {
				toggle("关闭时隐藏到托盘", o.CloseToTray && d.s.tray != nil, func() {
					if d.s.tray != nil {
						o.CloseToTray = !o.CloseToTray
						d.save(o)
					}
				})
				toggle("登录 Windows 时在后台启动", d.login, func() {
					if d.check(d.s.SetOpenAtLogin(!d.login)) {
						d.login = !d.login
						d.revision.Set(d.revision.Peek() + 1)
					}
				})
			})
			widget.Rule()
			ui.Row().Style(st.Height(32), st.Align(st.Center), st.Gap(14)).Children(func() {
				ui.Text("GPU 加速")
				ui.Text("开启后绘制更流畅，关闭可节省内存。重启拾帧后生效。").Style(st.FontSize(12), st.TextColor(widget.Muted))
				widget.Spacer()
				widget.Flip(o.GPU, func() { o.GPU = !o.GPU; d.save(o) })
			})
		})
		widget.Rule()
		ui.Row().Style(st.Align(st.Center), st.Gap(12)).Children(func() {
			ui.Text("拾帧 "+release.Version+"  ·  Windows 原生版").Style(st.TextColor(widget.Muted), st.FontSize(13))
			widget.Spacer()
			widget.ActionButton("开源许可", "info", false, func() { d.goPage("license") })
			widget.ActionButton("退出拾帧", "", false, d.s.Quit)
		})
	})
}

var namedKeys = map[ui.Key]string{
	ui.KeySpace: "Space", ui.KeyEnter: "Enter", ui.KeyInsert: "Insert", ui.KeyDelete: "Delete",
	ui.KeyHome: "Home", ui.KeyEnd: "End", ui.KeyPageUp: "PageUp", ui.KeyPageDown: "PageDown",
	ui.KeyUp: "Up", ui.KeyDown: "Down", ui.KeyLeft: "Left", ui.KeyRight: "Right",
}

func shortcutFrom(k ui.KeyEvent) string {
	base := namedKeys[k.Key]
	switch {
	case k.Code == ui.CodePrintScreen:
		base = "PrintScreen"
	case k.Code == ui.CodeNumpad0:
		base = "Num0"
	case k.Code >= ui.CodeNumpad1 && k.Code <= ui.CodeNumpad9:
		base = fmt.Sprintf("Num%d", k.Code-ui.CodeNumpad1+1)
	case k.Code >= ui.CodeF13 && k.Code <= ui.CodeF24:
		base = fmt.Sprintf("F%d", k.Code-ui.CodeF13+13)
	case k.Key >= ui.KeyA && k.Key <= ui.KeyZ:
		base = string('A' + rune(k.Key-ui.KeyA))
	case k.Key >= ui.Key0 && k.Key <= ui.Key9:
		base = string('0' + rune(k.Key-ui.Key0))
	case k.Key >= ui.KeyF1 && k.Key <= ui.KeyF12:
		base = fmt.Sprintf("F%d", k.Key-ui.KeyF1+1)
	}
	if base == "" || k.Mods&ui.Super != 0 {
		return ""
	}
	return widget.Pick(k.Mods&ui.Ctrl != 0, "Ctrl+", "") + widget.Pick(k.Mods&ui.Alt != 0, "Alt+", "") + widget.Pick(k.Mods&ui.Shift != 0, "Shift+", "") + base
}

func (d *dashboard) setKey(key string) {
	if d.page.Peek() == "shortcut" {
		d.keyChoice.Set(key)
	}
}

func (d *dashboard) keyView() {
	var spec shortcutSpec
	for _, candidate := range shortcuts {
		if candidate.action == d.keyAction {
			spec = candidate
		}
	}
	ui.Column().Style(st.Grow(1), st.Padding(14, 42, 24, 42), st.Gap(20), st.Align(st.Center)).Children(func() {
		sectionTitle(spec.label)
		ui.Text("按下新的组合键，或在下方手动选择按键").Style(st.TextColor(widget.Muted))
		ui.Column().Style(st.Size(435, 85), st.Background(widget.Soft), st.Radius(12), st.Align(st.Center), st.Justify(st.Center),
			st.BorderWidth(1), st.BorderColor(widget.Link)).Focusable().AutoFocus().OnKey(func(k ui.KeyEvent) bool {
			if k.Key == ui.KeyEscape {
				return false
			}
			if key := shortcutFrom(k); key != "" {
				d.setKey(key)
				return true
			}
			return false
		}).Children(func() {
			ui.Text(func() string {
				v := d.keyChoice.Get()
				if v == "" {
					return "自动  ·  " + spec.primary
				}
				if v == shortcutOff {
					return "已停用"
				}
				return strings.ReplaceAll(v, "+", "  +  ")
			}).Style(st.FontSize(22), st.TextColor(widget.Link), st.FontWeight(st.Semibold))
		})
		ui.Dynamic(func() {
			key := d.keyChoice.Get()
			if key == "" || key == shortcutOff {
				key = spec.primary
			}
			prefix, base := key[:strings.LastIndex(key, "+")+1], key[strings.LastIndex(key, "+")+1:]
			ui.Row().Style(st.Gap(10), st.Align(st.Center)).Children(func() {
				for _, mod := range []string{"Ctrl", "Alt", "Shift"} {
					active := strings.Contains(prefix, mod+"+")
					widget.ActionButton(mod, "", active, func() {
						var next string
						for _, m := range []string{"Ctrl", "Alt", "Shift"} {
							if strings.Contains(prefix, m+"+") != (m == mod) {
								next += m + "+"
							}
						}
						d.setKey(next + base)
					})
				}
				all := []string{"PrintScreen"}
				for i := 1; i <= 24; i++ {
					if i != 12 {
						all = append(all, "F"+strconv.Itoa(i))
					}
				}
				for _, c := range "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789" {
					all = append(all, string(c))
				}
				for i := range 10 {
					all = append(all, "Num"+strconv.Itoa(i))
				}
				all = append(all, "Space", "Enter", "Insert", "Delete", "Home", "End", "PageUp", "PageDown", "Up", "Down", "Left", "Right")
				val := ui.NewSignal(base)
				ui.Select(val, all).Label("主键").Style(st.Width(148))
				ui.Watch(val.Get, func(v, _ string) { d.setKey(prefix + v) })
			})
		})
		ui.Text("普通按键需要配合 Ctrl 或 Alt。F12 为系统保留键。").Style(st.FontSize(13), st.TextColor(widget.Muted))
		ui.Row().Style(st.Gap(10)).Children(func() {
			widget.ActionButton("恢复默认", "", false, func() { d.setKey("") })
			widget.ActionButton("停用", "", false, func() { d.setKey(shortcutOff) })
			widget.ActionButton("取消", "", false, d.back)
			widget.ActionButton("保存", "check", true, func() {
				if d.check(d.s.SetShortcut(d.keyAction, d.keyChoice.Peek())) {
					d.back()
				}
			})
		})
	})
}
