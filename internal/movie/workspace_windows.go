package movie

import (
	"path/filepath"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/widget"
)

const (
	editorGutter  = 12
	editorGap     = 10
	twoPanelWidth = 1090
)

func (m *movieEditor) view() {
	m.shortcuts()
	ui.Column().Style(st.Size(st.Fill), st.Background(cutBase), st.TextColor(cutInk), st.FontSize(13)).
		OnFileDrop(m.dropFiles).OnFileDragOver(m.dropping.Set).Children(func() {
		m.header()
		m.creationTools()
		ui.Column().Style(st.Grow(1), st.Height(0), st.Padding(10, editorGutter, 0, editorGutter)).Children(func() {
			ui.Row().Style(st.Height(0), st.Grow(1), st.Gap(editorGap)).Children(func() {
				m.mediaPanel()
				m.stage()
				m.properties()
			})
			m.strip.splitter()
			ui.Column().Hidden(m.theater.Get).Style(st.Radius(12), st.Background(cutPanel), st.Overflow(st.Clip)).Children(func() {
				m.timelineTools()
				cutRule()
				m.strip.view()
			})
		})
		m.status()
		m.exportDialog()
		m.shortcutDialog()
		m.speechDialog()
	})
}

func (m *movieEditor) header() {
	ui.Row().Style(st.Height(52), st.Background(cutPanel), st.Padding(0, 9, 0, 18), st.Gap(6), st.Align(st.Center)).Children(func() {
		ui.Row().DragWindow().Style(st.Grow(1), st.Width(0), st.Height(st.Fill), st.Gap(9), st.Align(st.Center)).Children(func() {
			ui.Image(widget.Logo()).Style(st.Size(26))
			ui.Text("拾帧").Style(st.FontWeight(st.Bold), st.FontSize(17), st.TextColor(cutInk))
			ui.Text("视频剪辑").Style(st.TextColor(cutStrong), st.FontSize(14), st.FontWeight(st.Semibold))
			cutDivider()
			ui.Text(func() string {
				m.revision.Get()
				m.textRevision.Get()
				if m.draft != "" {
					return filepath.Base(m.draft)
				}
				if m.projectTitle != "" {
					return m.projectTitle
				}
				if len(m.project.Clips) == 0 {
					return "新建项目"
				}
				return filepath.Base(m.project.Clips[0].Path)
			}).Style(st.Width(0), st.Grow(1), st.SingleLine(true), st.FontWeight(st.Semibold)).TooltipTruncated()
		})
		ui.Text(func() string {
			m.revision.Get()
			m.textRevision.Get()
			m.library.paths.Get()
			m.link.Get()
			if m.noRecovery.Get() {
				return "请手动存草稿"
			}
			if m.dirty() {
				return widget.Pick(m.backedUp.Get(), "已自动备份", "有未保存的修改")
			}
			return widget.Pick(m.draft != "", "草稿已保存", "")
		}).Style(st.FontSize(12), st.TextColor(cutDim), st.SingleLine(true), st.Margin(0, 8, 0, 0))
		cutButton("keys", "", "查看快捷键  F1", m.openHelp).Label("快捷键")
		cutButton("draft", "存草稿", "保存草稿  Ctrl + S\n另存为  Ctrl + Shift + S", m.saveDraft).Style(st.Background(cutTile)).Disabled(m.unavailable)
		ui.DynamicOn(func() bool { m.busy.Get(); return m.cancel != nil }, func(exporting bool) {
			if exporting {
				editorButton("close", "取消导出", "取消本次导出", widget.White, func() {
					if m.cancel != nil {
						m.busy.Set("正在取消…")
						m.cancel()
					}
				}).Style(st.Width(104), st.Background(st.Hex("#c7344e")), st.Hover(st.Background(st.Hex("#a7293c"))))
			} else {
				cutPrimary("export", "导出", "导出 MP4 视频或 GIF 动图  Ctrl + E", m.openExport).Style(st.Width(92)).Disabled(m.unavailable)
			}
		})
		cutDivider()
		cutButton("minimize", "", "最小化", func() { m.win.Minimize() })
		cutButton("maximize", "", "最大化或还原", func() { m.win.ToggleMaximize() }).MaximizeButton()
		cutButton("close", "", "关闭剪辑", func() { m.win.Close() }).Style(st.Hover(st.Background(widget.CloseHover)))
	})
}

// Both the toolbar and the inspector reflect the same selection, including
// per-clip layers in projects saved by the previous editor.
func (m *movieEditor) currentTool() (icon, title string) {
	m.revision.Get()
	switch m.tab.Get() {
	case "字幕列表":
		return "captions", "字幕列表"
	case "配乐":
		return "music", "配乐"
	case "转场":
		return "transition", "转场"
	case "画面":
		if k := m.canvas.item.Get(); k >= 0 && k < len(m.project.Items) {
			kind := m.project.Items[k].Kind
			return kind, widget.Pick(kind == "text", "字幕", "图片")
		}
		if j, k := m.active.Get(), m.canvas.selected.Get(); j >= 0 && j < len(m.project.Clips) && k >= 0 && k < len(m.project.Clips[j].Layers()) {
			kind := m.project.Clips[j].Layers()[k].Kind
			return kind, widget.Pick(kind == "text", "字幕", widget.Pick(kind == "image", "图片", "马赛克"))
		}
		switch m.canvas.mode.Get() {
		case "text":
			return "text", "添加字幕"
		case "crop":
			return "crop", "裁剪画面"
		case "mosaic":
			return "mosaic", "添加马赛克"
		}
		return "layers", "图层"
	default:
		return "film", "片段"
	}
}

func (m *movieEditor) inspectorVisible() bool {
	return m.propertiesOpen.Get() && !m.theater.Get() && !(m.library.open.Get() && m.library.narrow != nil && m.library.narrow())
}

func (m *movieEditor) toggleInspector() {
	if !m.inspectorVisible() {
		m.showInspector()
		return
	}
	m.commitCaption(true)
	m.canvas.surface.Focus()
	m.propertiesOpen.Set(false)
}

func (m *movieEditor) creationTools() {
	size := ui.Current().Size()
	toggle := func(icon, title, tip string, on func() bool, click func()) ui.Element {
		return cutToggle(icon, title, tip, on, click).Style(st.Padding(0, 6, 0, 6))
	}
	m.library.narrow = func() bool { return size.Get().Width < twoPanelWidth }
	ui.Watch(m.library.narrow, func(narrow, _ bool) {
		if narrow && m.typing {
			m.library.open.Set(false)
		}
	})
	ui.Column().Hidden(m.theater.Get).Children(func() {
		cutRule()
		ui.Row().Style(st.Height(45), st.Background(cutPanel), st.Gap(func() float32 {
			return widget.Clamp((size.Get().Width-824)/45, 0, 9)
		}), st.Padding(0, editorGutter, 0, editorGutter), st.Align(st.Center)).Children(func() {
			toggle("library", "素材库", "展开或收起项目素材", m.library.open.Get, func() {
				if m.library.narrow() && !m.library.open.Peek() {
					m.commitCaption(true)
					m.canvas.surface.Focus()
				}
				m.library.open.Set(!m.library.open.Peek())
			})
			cutButton("import", "添加视频", "追加 MP4 到时间轴  Ctrl + O", m.add).Disabled(func() bool { return m.busy.Get() != "" })
			cutDivider()
			for _, tool := range []struct{ icon, name, tip string }{
				{"text", "字幕", "在播放头处添加字幕  T"},
				{"image", "图片", "在播放头处插入 PNG 或 JPG 图片"},
				{"music", "配乐", "添加或调整背景音乐"},
				{"transition", "转场", "设置片段淡入淡出和相邻转场"},
				{"crop", "裁剪", "在预览画面中框选保留的区域"},
				{"mosaic", "马赛克", "框选需要遮挡的区域"},
				{"layers", "图层", "查看字幕、图片和当前片段的马赛克"},
			} {
				if tool.icon == "image" {
					ui.DynamicOn(func() bool { return size.Get().Width < 860 }, func(compact bool) {
						toggle("captions", widget.Pick(compact, "识别", "识别字幕"), "识别字幕、校对和导入导出 SRT", func() bool {
							return m.tab.Get() == "字幕列表"
						}, m.openSpeech).Label("识别字幕").Disabled(m.unavailable)
					})
				}
				if tool.icon == "crop" {
					cutDivider()
				}
				toggle(tool.icon, tool.name, tool.tip, func() bool {
					icon, _ := m.currentTool()
					return icon == tool.icon
				}, func() { m.tool(tool.icon) }).Disabled(m.unavailable)
			}
			widget.Spacer()
			toggle("properties", "属性", "展开或收起右侧属性", m.inspectorVisible, m.toggleInspector)
		})
	})
}
