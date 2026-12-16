package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/testkit"
	"jietuluping/internal/widget"
)

func TestSettingsLayout(t *testing.T) {
	d := testStudioView(t)
	// Represent a tray without registering anything with the desktop. Only the
	// preferences in t.TempDir are writable; never click the login control here.
	d.s.tray = &mygo.Tray{}
	d.s.cfg.Folder = `D:\我的图片\拾帧`
	d.s.keys = map[string]string{"shot": "Ctrl+Alt+A"}
	d.s.cfg.Shortcuts = map[string]string{"shot": d.s.keys["shot"], "video": shortcutOff, "pause": shortcutOff}
	d.s.cfg.Options.GPU = true
	d.options.Set(d.s.cfg.Options)
	d.login = true
	d.goPage("settings")
	v := ui.NewTester(d.view, 868, 599)
	defer v.Close()
	if !v.Checked("跟随系统") || !v.HasText("已停用") || v.HasText("未注册") {
		t.Fatal(v.Texts())
	}
	for _, size := range []struct {
		name        string
		w, h, scale float32
	}{
		{"default", 868, 599, 1},
		{"compact", 664, 480, 1.5},
		{"wide", 1440, 900, 1.25},
	} {
		v.Resize(size.w, size.h)
		v.SetScale(size.scale)
		var regions []ui.Rect
		for _, name := range []string{"跟随系统", "浅色", "深色", "截图", "开始或停止录屏", "暂停或继续录屏",
			"关闭时隐藏到托盘", "登录 Windows 时在后台启动", "GPU 加速", "更改", "打开保存目录", "语音模型",
			"截图包含鼠标", "录屏包含鼠标", "开源许可", "退出拾帧"} {
			r, ok := v.Find(name)
			if !ok || r.Y < settingsHeader || r.X < 0 || r.W < 38 || r.H < 27 || r.X+r.W > size.w || r.Y+r.H > size.h {
				t.Fatalf("%s: %s outside settings or too small: %v", size.name, name, r)
			}
			for _, other := range regions {
				if r.X < other.X+other.W-.5 && other.X < r.X+r.W-.5 && r.Y < other.Y+other.H-.5 && other.Y < r.Y+r.H-.5 {
					t.Fatalf("%s: %s overlaps another control: %v %v", size.name, name, r, other)
				}
			}
			regions = append(regions, r)
		}
		testkit.Snapshot(t, "settings-"+size.name, v.Image())
	}
	v.Resize(868, 599)
	v.SetScale(1)
	homeClick(t, v, "深色")
	v.SetDark(true)
	v.MoveTo(widget.Point(430, 30))
	testkit.Snapshot(t, "settings-dark", v.Image())
	homeClick(t, v, "开始或停止录屏")
	testkit.Snapshot(t, "settings-keys", v.Image())
	if d.keyAction != "video" || d.keyChoice.Peek() != shortcutOff {
		t.Fatal("opening the editor changed the disabled binding", d.keyChoice.Peek())
	}
	homeClick(t, v, "Ctrl")
	homeClick(t, v, "主键")
	v.Key(0, ui.KeyHome)
	v.Key(0, ui.KeyEnter)
	if d.keyChoice.Peek() != "Ctrl+PrintScreen" {
		t.Fatal("manual choice", d.keyChoice.Peek())
	}
	homeClick(t, v, "恢复默认")
	if d.keyChoice.Peek() != "" || !v.HasText("自动") {
		t.Fatal("default binding changed", d.keyChoice.Peek())
	}
	homeClick(t, v, "停用")
	if d.keyChoice.Peek() != shortcutOff || !v.HasText("已停用") {
		t.Fatal("disabled binding changed", d.keyChoice.Peek())
	}
	homeClick(t, v, "录入快捷键")
	v.Key(ui.Ctrl|ui.Shift, ui.KeyF8)
	if d.keyChoice.Peek() != "Ctrl+Shift+F8" {
		t.Fatal("keyboard focus not restored", d.keyChoice.Peek())
	}
	testkit.Snapshot(t, "settings-combination", v.Image())
	v.Key(0, ui.KeyEscape)
	if d.page.Peek() != "settings" || !v.Checked("深色") || d.s.config().Shortcuts["video"] != shortcutOff {
		t.Fatal("cancel lost theme or changed the binding")
	}
	homeClick(t, v, "开源许可")
	homeClick(t, v, "返回")
	if d.page.Peek() != "settings" {
		t.Fatal("license did not return to settings")
	}
}

func TestSettingsControls(t *testing.T) {
	d := testStudioView(t)
	d.s.cfg.Folder = `D:\` + strings.Repeat("我的项目文件夹\\", 10) + "拾帧"
	d.s.keys = map[string]string{"video": "Ctrl+Alt+Shift+PrintScreen"}
	d.goPage("settings")
	v := ui.NewTester(d.view, 664, 480)
	defer v.Close()
	if !v.HasText("未注册") || !v.HasText("托盘不可用") || v.Checked("关闭时隐藏到托盘") {
		t.Fatal(v.Texts())
	}
	testkit.Snapshot(t, "settings-long", v.Image())
	homeClick(t, v, "暂停或继续录屏")
	if d.page.Peek() != "shortcut" || d.keyAction != "pause" {
		t.Fatal("cannot retry unregistered key")
	}
	v.Key(0, ui.KeyEscape)
	shot, _ := v.Find("截图包含鼠标")
	v.ClickAt(widget.Point(shot.X+16, shot.Y+shot.H/2))
	video, _ := v.Find("录屏包含鼠标")
	v.ClickAt(widget.Point(video.X+video.W-21, video.Y+video.H/2))
	if err := v.Focus("GPU 加速"); err != nil {
		t.Fatal(err)
	}
	v.Key(0, ui.KeySpace)
	o := d.s.config().Options
	if !o.ShotCursor || o.VideoCursor || !o.GPU || !v.Checked("截图包含鼠标") || v.Checked("录屏包含鼠标") || !v.Checked("GPU 加速") {
		t.Fatalf("row, indicator or keyboard change not saved: %+v", o)
	}
	d.s.settings = filepath.Join(d.s.settings, "missing", "settings.json")
	homeClick(t, v, "GPU 加速")
	if !v.Checked("GPU 加速") || !d.s.config().Options.GPU || d.toast.Peek() == "" {
		t.Fatal("failed save must leave the switch in its original state")
	}
}
