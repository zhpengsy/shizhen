package movie

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	edit "jietuluping/internal/editor"
	"jietuluping/internal/widget"
)

// A drop either adds all selected videos, or a single timed asset. Check
// every path before starting so a mixed drop can't append a partial batch.
func (m *movieEditor) dropFiles(paths []string) {
	if len(paths) == 0 || m.busy.Peek() != "" || m.closed || m.strip.drag != "" || m.canvas.drag != "" || m.exportOpen.Peek() || m.help.Peek() {
		return
	}
	video := true
	for _, path := range paths {
		if !filepath.IsAbs(path) {
			m.notice.Set("请从资源管理器拖入本机文件")
			return
		}
		if !strings.EqualFold(filepath.Ext(path), ".mp4") {
			video = false
		}
	}
	if video {
		m.load(paths)
		return
	}
	if len(m.project.Clips) == 0 {
		m.notice.Set("请先添加 MP4 视频")
		return
	}
	if len(paths) != 1 {
		m.notice.Set("可同时添加多个 MP4，图片和音乐请逐个拖入")
		return
	}
	path := paths[0]
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".mp3", ".wav", ".m4a":
		m.pause()
		m.commitCaption(true)
		m.theater.Set(false)
		m.canvas.surface.Focus()
	default:
		m.notice.Set("支持 MP4 视频、PNG 或 JPG 图片、MP3、WAV 或 M4A 音乐")
		return
	}
	switch ext {
	case ".png", ".jpg", ".jpeg":
		m.insertImage(path)
	default:
		m.insertMusic(path)
	}
}

func (m *movieEditor) openHelp() {
	if m.strip.drag != "" || m.canvas.drag != "" {
		return
	}
	m.pause()
	m.help.Set(true)
}

func (m *movieEditor) openExport() {
	if m.unavailable() || m.strip.drag != "" || m.canvas.drag != "" {
		return
	}
	m.pause()
	m.commitCaption(true)
	m.exportOpen.Set(true)
}

func movieDialog(open *ui.Signal[bool], title string, width int, content func()) {
	ui.DialogBase(open, func(back, panel ui.Element) {
		back.Style(st.Background(st.RGBA(2, 5, 11, .68)))
		panel.Label(title).Style(st.Width(width), st.Radius(14), st.Padding(20, 24, 22, 24), st.Background(cutPanel), st.TextColor(cutLight), st.FontSize(13), st.Gap(15), st.BorderColor(cutLine), st.BorderWidth(1))
		ui.Row().Style(st.Align(st.Center)).Children(func() {
			ui.Text(title).Style(st.FontWeight(st.Bold), st.FontSize(18))
			widget.Spacer()
			cutButton("close", "", "关闭"+title, func() { open.Set(false) })
		})
		content()
	})
}

func (m *movieEditor) shortcutDialog() {
	movieDialog(m.help, "剪辑快捷键", 510, func() {
		for _, group := range [][][2]string{
			{{"播放 / 暂停（已选区间时只播放该段）", "空格"}, {"逐帧移动", "←  /  →"}, {"上一段 / 下一段", "Ctrl + ←  /  Ctrl + →"}, {"开头 / 结尾", "Home  /  End"}, {"大图预览", "F"}},
			{{"选择区间", "R 后拖动  /  Shift + 拖动"}, {"分割选中内容", "Ctrl + B"}, {"设为开头 / 结尾", "I  /  O"}, {"添加字幕", "T"}, {"复制 / 粘贴", "Ctrl + C  /  Ctrl + V"}, {"删除选中内容", "Delete"}, {"撤销 / 重做", "Ctrl + Z  /  Ctrl + Y"}, {"缩放时间轴", "Ctrl + 滚轮"}, {"临时关闭吸附", "按住 Alt"}, {"取消拖动 / 返回", "Esc"}},
			{{"添加视频", "Ctrl + O"}, {"保存草稿", "Ctrl + S"}, {"草稿另存为", "Ctrl + Shift + S"}, {"打开导出", "Ctrl + E"}, {"快速导出 GIF", "Ctrl + Shift + G"}},
		} {
			cutRule()
			ui.Column().Style(st.Gap(4)).Children(func() {
				for _, row := range group {
					ui.Row().Style(st.Height(16), st.Align(st.Center)).Children(func() {
						ui.Text(row[0])
						widget.Spacer()
						ui.Text(row[1]).Style(st.TextColor(cutBright), st.FontWeight(st.Semibold))
					})
				}
			})
		}
	})
}

// Settings are a local copy until the user starts the export. Closing the
// dialog (including Escape) must not dirty the draft or consume an undo.
func (m *movieEditor) exportDialog() {
	movieDialog(m.exportOpen, "导出设置", 472, func() {
		gif := ui.NewSignal(m.exportGIF)
		span := m.strip.activeRange()
		part := ui.NewSignal(span.hi > span.lo && span.hi-span.lo < m.strip.total)
		settings := ui.NewSignal(m.project.Output)
		folder := ui.NewSignal(m.exportFolder)
		problem := ui.NewSignal("")
		ui.Row().Style(st.Gap(8)).Children(func() {
			for _, asGIF := range []bool{false, true} {
				name := widget.Pick(asGIF, "GIF 动图", "MP4 视频")
				on := func() bool { return gif.Get() == asGIF }
				widget.ClickRow(name, func() { gif.Set(asGIF) }).Selected(on).Style(st.Height(42), st.Width(0), st.Grow(1), st.Background(func() st.Color { return widget.Pick(on(), cutSelected, cutTile) }), st.BorderWidth(1), st.BorderColor(func() st.Color { return widget.Pick(on(), cutAccent, cutLine) }), st.Hover(st.Background(cutLine))).Children(func() {
					widget.Glyph(widget.Pick(asGIF, "film", "video"), 18, cutLight)
					ui.Text(name).Style(st.FontWeight(st.Semibold))
				})
			}
		})
		if part.Peek() {
			ui.Dynamic(func() {
				cutOptions("范围", []string{"整个视频", "仅选中区间"}, widget.Pick(part.Get(), 1, 0), func(i int) { part.Set(i == 1) })
			})
		}
		ui.Dynamic(func() {
			p := m.project.Snapshot()
			p.Output = settings.Get()
			asGIF := gif.Get()
			size, fps := p.Format(asGIF)
			duration := widget.Pick(part.Get(), span.hi-span.lo, m.strip.total)
			ui.Text(fmt.Sprintf("%d × %d     ·     %d fps     ·     %s%s", size.X, size.Y, fps, movieTime(duration), widget.Pick(asGIF, "     ·     无声循环", ""))).Style(st.TextColor(cutBright))
		})
		cutRule()
		ui.Dynamic(func() {
			o := settings.Get()
			choice := func(title string, labels []string, values []int, field *int) {
				cutOptions(title, labels, slices.Index(values, *field), func(i int) { *field = values[i]; settings.Set(o) })
			}
			if gif.Get() {
				choice("长边", []string{"640", "960", "1280"}, []int{640, 0, 1280}, &o.GIFLongSide)
				choice("帧率", []string{"5", "10", "15"}, []int{5, 0, 15}, &o.GIFFPS)
				ui.Text("长边为尺寸上限，小画面不会被放大。").Style(st.TextColor(cutDim), st.FontSize(12), st.Height(27))
			} else {
				choice("长边", []string{"原画", "854", "1280", "1920"}, []int{0, 854, 1280, 1920}, &o.LongSide)
				choice("帧率", []string{"自动", "24", "25", "30", "60"}, []int{0, 24, 25, 30, 60}, &o.FPS)
				choice("画质", []string{"省空间", "标准", "高清"}, []int{-1, 0, 1}, &o.Quality)
			}
		})
		cutRule()
		ui.Text("保存位置").Style(st.TextColor(cutDim))
		ui.Row().Style(st.Gap(9), st.Align(st.Center), st.Background(cutBase), st.Radius(7), st.Padding(4, 4, 4, 10)).Children(func() {
			widget.Glyph("folder", 16, cutDim)
			ui.Text(folder.Get).Style(st.Width(0), st.Grow(1), st.SingleLine(true)).TooltipTruncated()
			cutButton("", "更改", "仅更改本次剪辑的成片目录", func() {
				paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: m.win, Title: "选择成片保存位置", Directory: true, DefaultPath: folder.Peek()})
				if err != nil {
					problem.Set("无法打开目录选择窗口")
					return
				}
				if len(paths) > 0 {
					folder.Set(paths[0])
					problem.Set("")
				}
			}).Style(st.Background(cutTile))
		})
		ui.Show(func() bool { return problem.Get() != "" }, func() { ui.Text(problem.Get).Style(st.TextColor(widget.Amber)) })
		ui.Row().Style(st.Align(st.Center), st.Gap(8)).Children(func() {
			cutButton("undo", "恢复默认", "恢复当前格式的默认参数", func() {
				o := settings.Peek()
				if gif.Peek() {
					o.GIFLongSide, o.GIFFPS = 0, 0
				} else {
					o.LongSide, o.FPS, o.Quality = 0, 0, 0
				}
				settings.Set(o)
			})
			widget.Spacer()
			cutButton("", "取消", "返回剪辑  Esc", func() { m.exportOpen.Set(false) }).Style(st.Background(cutTile), st.Width(70), st.Height(35))
			ui.DynamicOn(gif.Get, func(asGIF bool) {
				cutButton("export", widget.Pick(asGIF, "导出 GIF", "导出 MP4"), "生成新文件，保留原视频", func() {
					m.confirmExport(asGIF, folder.Peek(), settings.Peek(), widget.Pick(part.Peek(), span, cutRange{}))
				}).Style(st.Background(widget.Blue), st.Hover(st.Background(cutAccent)), st.Width(116), st.Height(35))
			})
		})
	})
}

func (m *movieEditor) confirmExport(gif bool, folder string, options edit.Output, span cutRange) {
	if !m.exportOpen.Peek() || m.unavailable() {
		return
	}
	m.exportFolder, m.exportGIF = folder, gif
	// A one-off excerpt must not overwrite the project's full export
	// preset, clear the selection or add an entry to the undo history.
	if span.hi == 0 && m.project.SetOutput(options) {
		m.edited()
	}
	m.exportOpen.Set(false)
	m.exportVideo(gif, options, span)
}
