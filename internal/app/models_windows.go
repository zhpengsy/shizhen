package app

import (
	"context"
	"errors"
	"os"

	"github.com/egoist/mygo"
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/speech"
	"jietuluping/internal/widget"
)

// Keep progress independent of the window. Closing to the tray can destroy
// the native dashboard while a user-requested download is still running.
type modelManager struct {
	store  speech.Store
	active *ui.Signal[int]
	status *ui.Signal[string]
	cancel context.CancelFunc
}

func (manager *modelManager) init() {
	if manager.active == nil {
		manager.store = speech.Local()
		manager.active = ui.NewSignal(-1)
		manager.status = ui.NewSignal("")
	}
}

func (d *dashboard) installModel(c speech.Component, fromFile bool) {
	m := &d.models
	if m.cancel != nil {
		return
	}
	local := ""
	if fromFile {
		ext := widget.Pick(c == speech.Engine, "zip", "bin")
		files, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: d.s.main, Title: "导入 " + c.Filename(),
			Filters: []mygo.FileFilter{{Name: c.Filename(), Extensions: []string{ext}}}})
		if !d.check(err) || len(files) != 1 {
			return
		}
		local = files[0]
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.status.Set("正在准备…")
	m.active.Set(int(c))
	go func() {
		defer cancel()
		err := m.store.Install(ctx, c, local, func(msg string) {
			mygo.RunOnMain(func() {
				if !d.s.quitting && ctx.Err() == nil {
					m.status.Set(msg)
				}
			})
		})
		mygo.RunOnMain(func() {
			if d.s.quitting {
				return
			}
			m.cancel = nil
			switch {
			case err == nil:
				m.status.Set(c.Name() + "已安装")
			case errors.Is(err, context.Canceled):
				m.status.Set("已取消安装")
			default:
				m.status.Set(err.Error())
			}
			m.active.Set(-1)
		})
	}()
}

func (d *dashboard) modelSettings() {
	m := &d.models
	m.init()
	removing := ui.NewSignal(-1)
	refresh := ui.NewSignal(0)
	ui.ScrollView().Style(st.Grow(1), st.Padding(6, 32, 20, 32), st.Gap(10)).Children(func() {
		ui.Row().Style(st.Align(st.Center), st.Gap(8)).Children(func() {
			widget.Glyph("captions", 20, widget.Blue)
			sectionTitle("离线字幕识别")
			widget.Spacer()
			widget.ActionButton("刷新", "", false, func() { refresh.Set(refresh.Peek() + 1); removing.Set(-1) })
			widget.ActionButton("模型目录", "folder", false, func() {
				if d.check(os.MkdirAll(m.store.Root, 0700)) {
					d.check(mygo.Shell.OpenPath(m.store.Root))
				}
			})
		})
		ui.Text("安装识别引擎和任一模型即可使用。音频只在本机处理，关闭识别进程后释放内存。").Style(st.TextColor(widget.Muted), st.FontSize(13))
		for _, component := range []speech.Component{speech.Engine, speech.Base, speech.Small} {
			c := component
			ui.Dynamic(func() {
				refresh.Get()
				active := m.active.Get()
				installed := m.store.Installed(c)
				pending := removing.Get() == int(c)
				state := widget.Pick(installed, "已安装", "未安装")
				if active == int(c) {
					state = "安装中"
				}
				ui.Row().Style(st.Height(78), st.NoShrink(true), st.Background(widget.Soft), st.Radius(12), st.Padding(0, 14, 0, 16), st.Align(st.Center), st.Gap(8)).Children(func() {
					ui.Column().Style(st.Width(0), st.Grow(1), st.Gap(7)).Children(func() {
						ui.Row().Style(st.Gap(10), st.Align(st.Center)).Children(func() {
							ui.Text(c.Name()).Style(st.FontWeight(st.Semibold), st.FontSize(15))
							ui.Text(state).Style(st.FontSize(12), st.TextColor(widget.Pick(installed, st.Hex("#087d70"), widget.Muted)))
						})
						hint := map[speech.Component]string{speech.Engine: "whisper.cpp 1.8.4 · Windows x64", speech.Base: "更小更快，适合清晰的讲解", speech.Small: "更注重准确度，适合长视频"}[c]
						ui.Text(hint+"  ·  "+c.Size()).Style(st.SingleLine(true), st.FontSize(12), st.TextColor(widget.Muted)).Tooltip(c.Filename())
					})
					if active == int(c) {
						widget.ActionButton("取消安装", "close", false, func() {
							if m.cancel != nil {
								m.cancel()
							}
						})
						return
					}
					ui.Row().Disabled(active != -1).Style(st.Align(st.Center), st.Gap(4), st.Disabled(st.Opacity(.4))).Children(func() {
						if pending {
							widget.ActionButton("取消", "", false, func() { removing.Set(-1) })
							widget.ActionButton("确认删除", "trash", false, func() {
								err := m.store.Remove(c)
								if err != nil {
									m.status.Set(err.Error())
								} else {
									m.status.Set(c.Name() + "已删除")
								}
								removing.Set(-1)
							})
							return
						}
						widget.IconButton("external", "浏览器下载 "+c.Filename(), func() { d.check(mygo.Shell.OpenExternal(c.URL())) })
						widget.ClickRow("导入"+c.Name(), func() { d.installModel(c, true) }).Tooltip("导入 "+c.Filename()).Style(st.Height(34), st.Padding(0, 9, 0, 9)).Children(func() { ui.Text("导入").Style(st.FontSize(13)) })
						if installed {
							widget.ClickRow("删除"+c.Name(), func() { removing.Set(int(c)) }).Style(st.Height(34), st.Padding(0, 10, 0, 10)).Children(func() { ui.Text("删除").Style(st.TextColor(st.Hex("#c7344e")), st.FontSize(13)) })
						} else {
							widget.ClickRow("下载"+c.Name(), func() { removing.Set(-1); d.installModel(c, false) }).Style(st.Height(34), st.Width(72), st.Background(widget.Blue), st.Hover(st.Background(st.Hex("#174dd8")))).Children(func() { ui.Text("下载").Style(st.TextColor(widget.White)) })
						}
					})
				})
			})
		}
		ui.Row().Style(st.Gap(8), st.Align(st.Center)).Children(func() {
			ui.Show(func() bool { return m.active.Get() >= 0 }, func() { ui.Spinner().Style(st.Size(16), st.TextColor(widget.Blue)) })
			ui.Text(func() string {
				if msg := m.status.Get(); msg != "" {
					return msg
				}
				return "下载不便时，点外链图标用浏览器下载，再导入对应的 ZIP 或 BIN 文件。"
			}).Style(st.FontSize(13), st.Width(0), st.Grow(1), st.TextColor(widget.Muted))
		})
	})
}
