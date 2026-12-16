package app

import (
	"fmt"
	"strconv"
	"strings"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/widget"
)

func (d *dashboard) shortcutRow(spec shortcutSpec) {
	choice := d.s.config().Shortcuts[spec.action]
	key := d.s.keys[spec.action]
	row := widget.ClickRow(spec.label, func() {
		d.keyAction = spec.action
		d.keyChoice.Set(choice)
		d.goPage("shortcut")
	}).Style(st.Grow(1), st.Height(0), st.Padding(0, 10, 0, 10), st.Gap(9), st.Hover(st.Background(settingsHover)))
	if key != "" {
		row.Description(key).Tooltip("修改快捷键   " + key)
	} else if choice != shortcutOff {
		row.Tooltip("快捷键未注册，点击重新设置")
	}
	row.Children(func() {
		ui.Text(spec.label).Style(st.SingleLine(true), st.NoShrink(true))
		widget.Spacer()
		switch {
		case key != "":
			shortcutKeys(key)
		case choice == shortcutOff:
			ui.Text("已停用").Style(st.FontSize(13), st.TextColor(widget.Muted))
		default:
			ui.Text("未注册").Style(st.FontSize(13), st.TextColor(widget.Warning))
		}
		widget.Glyph("pen", 15, widget.Muted)
	})
}

func shortcutKeys(key string) {
	size := ui.Current().Size()
	keys := strings.Split(key, "+")
	ui.DynamicOn(func() bool {
		// Reserve the label and pencil first. Even a four-part custom shortcut
		// remains available in the tooltip when the window is narrow.
		panel := (min(size.Get().Width, settingsMaxWidth) - 2*settingsInset - settingsGap) / 2
		return panel-176 < float32(6*len(key)+15*len(keys))
	}, func(compact bool) {
		if compact {
			brief := strings.NewReplacer("PrintScreen", "PrtSc", "PageDown", "PgDn", "PageUp", "PgUp", "Insert", "Ins", "Delete", "Del")
			ui.Text(brief.Replace(key)).Style(st.SingleLine(true), st.FontSize(12), st.TextColor(widget.Muted))
			return
		}
		keycaps(keys, false)
	})
}

func keycaps(keys []string, large bool) {
	horizontal := widget.Pick[float32](large, 12, 7)
	vertical := widget.Pick[float32](large, 7, 3)
	ui.Row().Style(st.Gap(widget.Pick(large, 10, 4)), st.Align(st.Center)).Children(func() {
		for i, k := range keys {
			if large && i > 0 {
				ui.Text("+").Style(st.FontSize(17), st.TextColor(widget.Muted))
			}
			ui.Text(widget.Pick(k == "", "选择主键", k)).Style(st.FontSize(widget.Pick(large, 18, 12)), st.FontWeight(st.Semibold), st.SingleLine(true),
				st.TextColor(widget.Ink), st.Background(widget.Pick(large, settingsSurface, widget.Pair("#f7f9fc", "#293242"))),
				st.Radius(widget.Pick(large, 8, 5)), st.Padding(vertical, horizontal, vertical, horizontal),
				st.BorderWidth(1), st.BorderColor(widget.Pair("#dce2ed", "#3c485d")))
		}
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
	ui.Column().Style(st.Grow(1), st.Align(st.Center), st.Justify(st.Center), st.Padding(0, 0, 30, 0)).Children(func() {
		settingsCard(ui.Column()).Style(st.Width(540), st.Padding(24), st.Gap(18)).Children(func() {
			ui.Row().Style(st.Gap(9), st.Align(st.Center)).Children(func() {
				widget.Glyph("keys", 21, widget.Link)
				sectionTitle(spec.label)
			})
			d.keyInput(spec)
			d.manualKey(spec)
			ui.Text("普通按键需要配合 Ctrl 或 Alt。F12 为系统保留键。").Style(st.FontSize(13), st.TextColor(widget.Muted))
			widget.Rule()
			ui.Row().Style(st.Gap(10)).Children(func() {
				widget.ActionButton("恢复默认", "undo", false, func() { d.setKey("") })
				widget.ActionButton("停用", "", false, func() { d.setKey(shortcutOff) })
				widget.Spacer()
				widget.ActionButton("取消", "", false, d.back)
				widget.ActionButton("保存", "check", true, func() {
					if d.check(d.s.SetShortcut(d.keyAction, d.keyChoice.Peek())) {
						d.back()
					}
				})
			})
		})
	})
}

func (d *dashboard) keyInput(spec shortcutSpec) {
	field := ui.Column().Focusable().AutoFocus().Label("录入快捷键").Style(st.Height(104), st.Gap(10), st.Radius(12),
		st.Align(st.Center), st.Justify(st.Center), st.BorderWidth(1), st.BorderColor(settingsBorder),
		st.Background(settingsBackground), st.Focused(st.Background(widget.Pair("#edf4ff", "#1c3051")), st.BorderColor(widget.Link)))
	field.OnClick(func() { field.Focus() }).OnKey(func(k ui.KeyEvent) bool {
		if k.Key == ui.KeyEscape {
			return false
		}
		if key := shortcutFrom(k); key != "" {
			d.setKey(key)
			return true
		}
		return false
	}).Children(func() {
		ui.DynamicOn(d.keyChoice.Get, func(key string) {
			if key == shortcutOff {
				ui.Text("已停用").Style(st.FontSize(18), st.TextColor(widget.Muted), st.FontWeight(st.Semibold))
			} else {
				ui.Row().Style(st.Align(st.Center), st.Gap(12)).Children(func() {
					if key == "" {
						ui.Text("自动").Style(st.FontWeight(st.Semibold), st.TextColor(widget.Link))
						key = spec.primary
					}
					keycaps(strings.Split(key, "+"), true)
				})
			}
		})
		ui.Text("按下新的组合键，或在下方手动选择").Style(st.FontSize(13), st.TextColor(widget.Muted))
	})
}

func (d *dashboard) manualKey(spec shortcutSpec) {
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

	ui.DynamicOn(d.keyChoice.Get, func(key string) {
		switch key {
		case "":
			key = spec.primary
		case shortcutOff:
			key = ""
		}
		cut := strings.LastIndex(key, "+") + 1
		prefix, base := key[:cut], key[cut:]
		ui.Row().Style(st.Gap(10), st.Align(st.Center)).Children(func() {
			ui.Text("手动设置").Style(st.FontWeight(st.Semibold))
			widget.Spacer()
			for _, mod := range []string{"Ctrl", "Alt", "Shift"} {
				active := strings.Contains(prefix, mod+"+")
				widget.ActionButton(mod, "", active, func() {
					var next string
					for _, m := range []string{"Ctrl", "Alt", "Shift"} {
						if strings.Contains(prefix, m+"+") != (m == mod) {
							next += m + "+"
						}
					}
					d.setKey(widget.Pick(next+base == "", shortcutOff, next+base))
				})
			}
			val := ui.NewSignal(base)
			ui.SelectNamed(val, all, func(k string) string { return widget.Pick(k == "", "选择主键", k) }).
				Label("主键").Style(st.Width(148), st.Height(34), st.Background(settingsSurface),
				st.BorderColor(widget.SwitchOff), st.TextColor(widget.Ink), st.Radius(7))
			// Watch also runs when the select mounts. Its initial display
			// value must not replace an automatic or disabled preference.
			ui.Watch(val.Get, func(v, _ string) {
				if v != base {
					d.setKey(prefix + v)
				}
			})
		})
	})
}
