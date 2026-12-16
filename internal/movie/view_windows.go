package movie

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/widget"
)

var (
	cutBase     = st.Hex("#111318")
	cutPanel    = st.Hex("#1c2028")
	cutTile     = st.Hex("#2a303c")
	cutLine     = st.Hex("#414956")
	cutDim      = st.Hex("#b3bed0")
	cutLight    = st.Hex("#e8edf6")
	cutAccent   = st.Hex("#4986ff")
	cutBright   = st.Hex("#98bfff")
	cutSelected = st.Hex("#244579")
)

func movieTime(d time.Duration) string {
	ms := max(0, d.Milliseconds())
	clock := fmt.Sprintf("%02d:%02d.%03d", ms/60000%60, ms/1000%60, ms%1000)
	if ms >= 3600000 {
		return fmt.Sprintf("%02d:%s", ms/3600000, clock)
	}
	return clock
}

func cutButton(icon, title, tip string, fn func()) ui.Element {
	name := widget.Pick(title != "", title, tip)
	q := widget.ClickRow(name, fn).Tooltip(tip).Style(st.Height(31), st.Radius(6), st.Gap(6),
		st.Hover(st.Background(cutLine)), st.Disabled(st.Opacity(.49), st.Cursor(st.CursorDefault)))
	if title != "" {
		q.Style(st.Padding(0, 7, 0, 7))
	} else {
		q.Style(st.Width(32))
	}
	q.Children(func() {
		if icon != "" {
			widget.Glyph(icon, 17, cutLight)
		}
		if title != "" {
			ui.Text(title).Style(st.SingleLine(true), st.FontSize(13), st.TextColor(cutLight))
		}
	})
	return q
}

func cutDivider() {
	ui.Box().Style(st.Size(1, 17), st.Background(cutLine), st.Margin(0, 5, 0, 5))
}

func cutRule() { ui.Box().Style(st.Height(1), st.Width(st.Fill), st.Background(cutTile)) }

func (m *movieEditor) shortcuts() {
	key := func(mod ui.Modifiers, key ui.Key, fn func()) {
		ui.Shortcut(mod, key, func() {
			if !m.typing && m.canvas.drag == "" && m.strip.drag == "" {
				fn()
			}
		})
	}
	key(0, ui.KeySpace, m.toggle)
	key(0, ui.KeyLeft, func() { m.step(-1) })
	key(0, ui.KeyRight, func() { m.step(1) })
	key(0, ui.KeyHome, func() { m.seek(0) })
	key(0, ui.KeyEnd, func() { m.seek(m.project.Clips.Duration()) })
	key(ui.Ctrl, ui.KeyLeft, func() { m.selectClip(m.project.Selected() - 1) })
	key(ui.Ctrl, ui.KeyRight, func() { m.selectClip(m.project.Selected() + 1) })
	ui.Shortcut(ui.Ctrl, ui.KeyO, m.add)
	ui.Shortcut(ui.Ctrl, ui.KeyS, m.saveDraft)
	ui.Shortcut(ui.Ctrl|ui.Shift, ui.KeyS, func() { m.storeDraft(true) })
	ui.Shortcut(ui.Ctrl, ui.KeyE, m.openExport)
	ui.Shortcut(0, ui.KeyF1, m.openHelp)
	key(0, ui.KeyT, func() { m.tool("text") })
	key(0, ui.KeyF, m.toggleTheater)
	key(0, ui.KeyR, m.rangeTool)
	key(ui.Ctrl, ui.KeyC, m.copySelection)
	key(ui.Ctrl, ui.KeyV, m.pasteSelection)
	ui.Shortcut(ui.Ctrl|ui.Shift, ui.KeyG, func() { m.exportAs(true) })
	for _, op := range []struct {
		mod  ui.Modifiers
		key  ui.Key
		name string
	}{
		{ui.Ctrl, ui.KeyB, "split"}, {0, ui.KeyDelete, "delete"}, {ui.Ctrl, ui.KeyZ, "undo"}, {ui.Ctrl, ui.KeyY, "redo"}, {0, ui.KeyI, "in"}, {0, ui.KeyO, "out"},
	} {
		key(op.mod, op.key, func() {
			if !m.theater.Peek() {
				m.action(op.name)
			}
		})
	}
	ui.Shortcut(0, ui.KeyEscape, func() {
		if m.strip.drag != "" {
			m.strip.cancelDrag()
			return
		}
		if m.canvas.drag != "" {
			m.canvas.pointer(ui.PointerEvent{Kind: ui.PointerCancel})
			return
		}
		if m.strip.marked.Peek() || m.strip.rangeMode.Peek() {
			m.strip.clearRange()
			m.notice.Set("")
			return
		}
		if m.theater.Peek() {
			m.toggleTheater()
			return
		}
		m.switchTab("片段")
		m.notice.Set("")
	})
}

func (m *movieEditor) view() {
	m.shortcuts()
	ui.Column().Style(st.Size(st.Fill), st.Background(cutBase), st.TextColor(cutLight), st.FontSize(13)).
		OnFileDrop(m.dropFiles).OnFileDragOver(m.dropping.Set).Children(func() {
		m.header()
		ui.Row().Style(st.Height(0), st.Grow(1), st.Gap(8), st.Margin(0, 10, 0, 10)).Children(func() {
			m.toolRail()
			ui.Column().Style(st.Grow(1), st.Width(0), st.Height(st.Fill)).Children(func() {
				ui.Row().Style(st.Height(0), st.Grow(1), st.Gap(8)).Children(func() {
					m.mediaPanel()
					m.stage()
					m.properties()
				})
				m.strip.splitter()
				ui.Column().Hidden(m.theater.Get).Style(st.Radius(9), st.Background(cutPanel), st.Overflow(st.Clip)).Children(func() {
					m.toolbar()
					cutRule()
					m.strip.view()
				})
			})
		})
		m.status()
		m.exportDialog()
		m.shortcutDialog()
	})
}

func (m *movieEditor) header() {
	ui.Row().Style(st.Height(52), st.Padding(0, 8, 0, 17), st.Gap(6), st.Align(st.Center)).Children(func() {
		ui.Row().DragWindow().Style(st.Grow(1), st.Width(0), st.Height(st.Fill), st.Gap(9), st.Align(st.Center)).Children(func() {
			ui.Image(widget.Logo()).Style(st.Size(24))
			ui.Text("拾帧").Style(st.FontWeight(st.Bold), st.FontSize(17), st.TextColor(widget.White))
			ui.Text("视频剪辑").Style(st.TextColor(cutDim), st.FontSize(13))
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
					return ""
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
		}).Style(st.FontSize(12), st.TextColor(cutDim), st.Margin(0, 6, 0, 0))
		cutButton("draft", "存草稿", "保存草稿  Ctrl + S\n另存为  Ctrl + Shift + S", m.saveDraft).Style(st.Background(cutTile)).Disabled(m.unavailable)
		ui.DynamicOn(func() bool { m.busy.Get(); return m.cancel != nil }, func(exporting bool) {
			if exporting {
				cutButton("close", "取消导出", "取消本次导出", func() {
					if m.cancel != nil {
						m.busy.Set("正在取消…")
						m.cancel()
					}
				}).Style(st.Width(104), st.Background(st.Hex("#9f3549")))
			} else {
				cutButton("export", "导出", "导出 MP4 视频或 GIF 动图  Ctrl + E", m.openExport).Style(st.Width(98), st.Background(widget.Blue), st.Hover(st.Background(cutAccent))).Disabled(m.unavailable)
			}
		})
		cutDivider()
		cutButton("minimize", "", "最小化", func() { m.win.Minimize() })
		cutButton("maximize", "", "最大化或还原", func() { m.win.ToggleMaximize() }).MaximizeButton()
		cutButton("close", "", "关闭剪辑", func() { m.win.Close() }).Style(st.Hover(st.Background(st.Hex("#c94153"))))
	})
}

func (m *movieEditor) unavailable() bool { return m.active.Get() < 0 || m.busy.Get() != "" }

// Both the tool rail and the inspector reflect the same selection, including
// per-clip layers in projects saved by the previous editor.
func (m *movieEditor) currentTool() (icon, title string) {
	m.revision.Get()
	switch m.tab.Get() {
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

func (m *movieEditor) toolRail() {
	size := ui.Current().Size()
	ui.Column().Hidden(m.theater.Get).Style(st.Width(70), st.Height(st.Fill), st.Background(cutPanel), st.Radius(9), st.Align(st.Center), st.Padding(7, 0, 7, 0), st.Gap(2)).Children(func() {
		button := func(icon, name, tip string, click func()) ui.Element {
			on := func() bool {
				if icon == "library" {
					return m.library.open.Get()
				}
				active, _ := m.currentTool()
				return active == icon
			}
			ctl := ui.Column().Role(ui.RoleButton).Label(name).Tooltip(tip).Focusable().OnClick(click).Selected(on).
				Style(st.Width(58), st.Height(func() float32 { return widget.Clamp((size.Get().Height-146)/10, 42, 62) }), st.Align(st.Center), st.Justify(st.Center), st.Gap(3), st.Radius(7), st.Cursor(st.CursorPointer),
					st.Background(func() st.Color { return widget.Pick(on(), cutSelected, cutPanel) }), st.Hover(st.Background(cutLine)), st.Disabled(st.Opacity(.45)))
			ctl.Children(func() {
				ui.Icon(widget.Vectors()[icon]).Style(st.Size(20), st.TextColor(func() st.Color { return widget.Pick(on() || icon == "import", cutBright, cutLight) }))
				ui.Text(name).Style(st.FontSize(12), st.TextColor(func() st.Color { return widget.Pick(on(), widget.White, cutLight) }))
			})
			return ctl
		}
		divider := func() { ui.Box().Style(st.Height(1), st.Width(40), st.Margin(5, 0, 5, 0), st.Background(cutLine)) }
		button("library", "素材库", "展开或收起项目素材", func() { m.library.open.Set(!m.library.open.Peek()) })
		button("import", "添加视频", "追加 MP4 到时间轴  Ctrl + O", m.add).Disabled(func() bool { return m.busy.Get() != "" })
		divider()
		for _, tool := range []struct{ icon, name, tip string }{
			{"text", "字幕", "在播放头处添加字幕  T"},
			{"image", "图片", "在播放头处插入 PNG 或 JPG 图片"},
			{"music", "配乐", "添加或调整背景音乐"},
			{"transition", "转场", "设置片段淡入淡出和相邻转场"},
			{"crop", "裁剪", "在预览画面中框选保留的区域"},
			{"mosaic", "马赛克", "框选需要遮挡的区域"},
			{"layers", "图层", "查看字幕、图片和当前片段的马赛克"},
		} {
			if tool.icon == "crop" {
				divider()
			}
			button(tool.icon, tool.name, tool.tip, func() { m.tool(tool.icon) }).Disabled(m.unavailable)
		}
		widget.Spacer()
		button("keys", "快捷键", "查看键盘快捷键  F1", m.openHelp)
	})
}

func (m *movieEditor) properties() {
	size := ui.Current().Size()
	ui.Column().Hidden(func() bool { return m.theater.Get() || m.library.open.Get() && m.library.narrow() }).Disabled(m.unavailable).Style(st.Width(func() float32 { return widget.Clamp(size.Get().Width*.25, 252, 310) }), st.Height(st.Fill), st.Background(cutPanel), st.Radius(9), st.Overflow(st.Clip)).Children(func() {
		ui.Dynamic(func() {
			m.revision.Get()
			i := m.active.Get()
			if i < 0 || i >= len(m.project.Clips) {
				return
			}
			tab := m.tab.Get()
			icon, title := m.currentTool()
			ui.Row().Style(st.Height(44), st.Align(st.Center), st.Gap(8), st.Padding(0, 10, 0, 16)).Children(func() {
				widget.Glyph(icon, 17, cutBright)
				ui.Text(title).Style(st.FontSize(15), st.FontWeight(st.Semibold), st.TextColor(widget.White))
				if tab == "片段" || tab == "转场" {
					ui.Text(fmt.Sprintf("%02d / %02d", i+1, len(m.project.Clips))).Style(st.TextColor(cutDim))
					widget.Spacer()
					cutButton("left", "", "上一段", func() { m.selectClip(i - 1) }).Disabled(i == 0)
					cutButton("right", "", "下一段", func() { m.selectClip(i + 1) }).Disabled(i+1 == len(m.project.Clips))
				} else {
					widget.Spacer()
				}
				if tab != "片段" {
					cutButton("close", "", "返回视频片段  Esc", func() { m.switchTab("片段") })
				}
			})
		})
		cutRule()
		// Keep the header reachable and reset scroll when the tool changes.
		type panelKey struct {
			tab, mode   string
			item, layer int
		}
		ui.DynamicOn(func() panelKey {
			return panelKey{m.tab.Get(), m.canvas.mode.Get(), m.canvas.item.Get(), m.canvas.selected.Get()}
		}, func(_ panelKey) {
			ui.Column().Label("属性设置").Style(st.Height(0), st.Grow(1), st.Overflow(st.Scroll), st.Padding(12, 16, 14, 16), st.Gap(func() float32 {
				m.revision.Get()
				return widget.Clamp((size.Get().Height-500-(m.strip.barY()-stripScroll))/16, 6, 14)
			})).Children(func() {
				ui.Dynamic(func() {
					m.revision.Get()
					i := m.active.Get()
					if i < 0 || i >= len(m.project.Clips) {
						ui.Text("从左侧添加视频，或将 MP4 拖入窗口。").Style(st.TextColor(cutDim))
						return
					}
					switch m.tab.Get() {
					case "画面":
						m.visualPanel(i)
					case "配乐":
						m.musicPanel()
					case "转场":
						m.clipFades(i)
					default:
						m.inspector(i, size.Get().Height-(m.strip.barY()-stripScroll))
					}
				})
			})
		})
	})
}

func (m *movieEditor) stage() {
	ui.Column().Style(st.Grow(1), st.Width(0), st.Height(st.Fill), st.Background(cutPanel), st.Radius(10), st.Overflow(st.Clip)).Children(func() {
		m.canvas.surface = ui.Box().Label("视频预览").Focusable().Style(st.Grow(1), st.Height(0), st.Background(st.Hex("#090b0f")), st.Justify(st.Center), st.Align(st.Center), st.Cursor(func() st.CursorShape {
			mode := m.canvas.mode.Get()
			if m.theater.Get() {
				return st.CursorPointer
			}
			return widget.Pick(mode == "mosaic" || mode == "crop", st.CursorCrosshair, m.canvas.cursor.Get())
		})).OnPointer(m.canvas.pointer).OnPointerMove(m.canvas.hover).DrawOver(m.canvas.draw)
		m.canvas.surface.Children(func() {
			ui.Dynamic(func() {
				if p := m.player.Get(); p != nil {
					ui.Video(p).Fit(ui.Contain).Style(st.Size(st.Fill))
					ui.Show(func() bool { return p.Err() != nil }, func() {
						ui.Text("视频无法播放，请检查原文件").Style(st.Position(st.Absolute), st.TextColor(widget.White))
					})
				} else {
					ui.Text(func() string {
						return widget.Pick(m.busy.Get() != "", m.busy.Peek(), "拖入 MP4，或点击左侧「添加视频」")
					}).Style(st.TextColor(cutDim))
				}
			})
		})
		m.progress = ui.Box().Label("播放进度").Style(st.Height(13), st.Width(st.Fill), st.Cursor(st.CursorPointer)).
			Draw(func(p *ui.Painter, r ui.Rect) {
				m.seekWidth = max(1, r.W-20)
				if m.strip.total <= 0 {
					return
				}
				fill := m.seekWidth * widget.Clamp(float32(m.project.At)/float32(m.strip.total), 0, 1)
				y := r.Y + 5
				p.Fill(widget.Box(r.X+10, y, m.seekWidth, 3), cutLine, 2)
				p.Fill(widget.Box(r.X+10, y, fill, 3), cutAccent, 2)
				p.Fill(widget.Box(r.X+5+fill, y-3.5, 10, 10), cutBright, 5)
			}).OnPointer(m.scrubProgress)
		ui.Row().Style(st.Height(42), st.Align(st.Center), st.Padding(0, 13, 3, 13)).Children(func() {
			ui.Row().Style(st.Grow(1), st.Width(0), st.Gap(5), st.Align(st.Center)).Children(func() {
				ui.Text(func() string { return movieTime(m.head.Get()) }).Style(st.TextColor(cutBright), st.FontSize(12), st.FontWeight(st.Semibold), st.SingleLine(true))
				ui.Text(func() string { m.revision.Get(); return "/  " + movieTime(m.strip.total) }).Style(st.TextColor(cutDim), st.FontSize(12), st.SingleLine(true))
			})
			ui.Row().Style(st.Align(st.Center), st.Gap(6)).Children(func() {
				cutButton("prevFrame", "", "上一帧  ←", func() { m.step(-1) })
				ui.Dynamic(func() {
					cutButton(widget.Pick(m.playing.Get(), "pause", "play"), "", "播放或暂停  空格", m.toggle).Style(st.Size(34), st.Radius(17), st.Background(cutLine))
				})
				cutButton("nextFrame", "", "下一帧  →", func() { m.step(1) })
			})
			ui.Row().Style(st.Grow(1), st.Width(0), st.Justify(st.End), st.Align(st.Center), st.Gap(8)).Children(func() {
				ui.Text(func() string {
					m.revision.Get()
					if len(m.project.Clips) == 0 {
						return ""
					}
					size := m.project.Snapshot().Size()
					return fmt.Sprintf("%d × %d", size.X, size.Y)
				}).Style(st.TextColor(cutDim), st.FontSize(12), st.SingleLine(true))
				ui.DynamicOn(m.theater.Get, func(on bool) {
					cutButton(widget.Pick(on, "shrink", "expand"), "", widget.Pick(on, "退出大图预览  Esc", "大图预览  F"), m.toggleTheater)
				})
			})
		})
	})
}

func (m *movieEditor) scrubProgress(ev ui.PointerEvent) {
	s := &m.strip
	if ev.Kind == ui.PointerCancel {
		if s.drag == "progress" {
			s.cancelDrag()
		}
		return
	}
	if ev.Button != 0 || m.busy.Peek() != "" || s.total <= 0 || m.seekWidth <= 0 {
		return
	}
	if ev.Kind == ui.PointerPress && s.drag == "" {
		m.canvas.surface.Focus()
		m.pause()
		s.drag = "progress"
		s.oldOffset, s.originalHead = s.offset, m.project.At
	}
	if s.drag != "progress" {
		return
	}
	fraction := widget.Clamp((ev.X-10)/m.seekWidth, 0, 1)
	s.scrub(time.Duration(float64(fraction)*float64(s.total)), ev.Kind == ui.PointerRelease)
}

func (m *movieEditor) toggleTheater() {
	if m.strip.drag != "" || m.canvas.drag != "" || m.busy.Peek() != "" || len(m.project.Clips) == 0 {
		return
	}
	m.commitCaption(true)
	m.theater.Set(!m.theater.Peek())
	m.canvas.surface.Focus()
	m.canvas.repaint()
	m.strip.repaint()
}

func (m *movieEditor) inspector(i int, height float32) {
	clips := m.project.Clips
	c := clips[i]
	ui.Column().Style(st.Gap(6)).Children(func() {
		ui.Text(filepath.Base(c.Path)).Style(st.SingleLine(true), st.FontWeight(st.Semibold), st.FontSize(14)).Tooltip(c.Path)
		ui.Text(fmt.Sprintf("%d × %d   ·   %g fps", c.Width, c.Height, float64(int(c.FPS*100+.5))/100)).Style(st.TextColor(cutDim), st.FontSize(12))
	})
	ui.Row().Style(st.Gap(6)).Children(func() {
		for _, entry := range []struct {
			title string
			time  time.Duration
		}{{"入点", c.In}, {"出点", c.Out}, {"时长", c.Len()}} {
			ui.Column().Style(st.Width(0), st.Grow(1), st.Align(st.Center), st.Gap(4), st.Padding(7, 0, 7, 0), st.Background(cutTile), st.Radius(6)).Children(func() {
				ui.Text(entry.title).Style(st.TextColor(cutDim), st.FontSize(12))
				ui.Text(movieTime(entry.time)).Style(st.FontWeight(st.Semibold), st.FontSize(12), st.SingleLine(true)).Tooltip(movieTime(entry.time))
			})
		}
	})
	if height >= 715 {
		cutRule()
	}
	ui.Column().Style(st.Gap(7)).Children(func() {
		ui.Text("播放速度").Style(st.TextColor(cutDim))
		m.speed(c)
	})
	m.volume(c.Volume, false)
	if len(clips) > 1 {
		if height >= 715 {
			cutRule()
		}
		ui.Row().Style(st.Gap(8)).Children(func() {
			cutButton("left", "片段前移", "与上一段交换", func() { m.action("left") }).Style(st.Width(0), st.Grow(1), st.Background(cutTile)).Disabled(i == 0)
			cutButton("right", "片段后移", "与下一段交换", func() { m.action("right") }).Style(st.Width(0), st.Grow(1), st.Background(cutTile)).Disabled(i+1 == len(clips))
		})
	}
	if !c.Crop.Empty() {
		m.resetCrop()
	}
}

// The slider previews volume live. Commit just one undo step on release.
func (m *movieEditor) volume(level int, music bool) {
	value := ui.NewSignal(level)
	commit := func(v int) {
		if music {
			m.setMusic(m.project.Music.Path, v)
		} else {
			m.changeVolume(v)
		}
	}
	ui.Row().Style(st.Align(st.Center), st.Gap(6)).Children(func() {
		cutButton(widget.Pick(level == 0, "silent", "sound"), "", widget.Pick(music, "静音或恢复配乐", "静音或恢复原声"), func() { m.toggleMute(level, music) })
		ui.Text(widget.Pick(music, "音量", "原声")).Style(st.TextColor(cutDim))
		var width float32
		var slider ui.Element
		slider = ui.Box().Style(st.Width(0), st.Grow(1), st.Height(26), st.Cursor(st.CursorPointer)).
			Draw(func(p *ui.Painter, r ui.Rect) {
				width = max(1, r.W-12)
				x, y := r.X+6, r.Y+r.H/2
				fill := width * float32(value.Peek()) / 100
				p.Fill(widget.Box(x, y-2, width, 4), cutLine, 2)
				p.Fill(widget.Box(x, y-2, fill, 4), cutAccent, 2)
				p.Fill(widget.Box(x+fill-6, y-6, 12, 12), widget.White, 6)
			}).OnPointer(func(ev ui.PointerEvent) {
			if ev.Button != 0 || m.busy.Peek() != "" || width <= 0 {
				return
			}
			v := int(100*widget.Clamp((ev.X-6)/width, 0, 1) + .5)
			if ev.Kind == ui.PointerCancel {
				v = level
			}
			value.Set(v)
			slider.Repaint()
			if music {
				if m.music != nil {
					m.music.SetVolume(float64(v) / 100)
				}
			} else if p := m.player.Peek(); p != nil {
				p.SetVolume(float64(v) / 100)
			}
			if ev.Kind == ui.PointerRelease {
				commit(v)
			}
		})
		ui.Text(func() string { return fmt.Sprintf("%d%%", value.Get()) }).Style(st.Width(38), st.FontSize(12))
	})
}

func (m *movieEditor) toolbar() {
	size := ui.Current().Size()
	option := func(icon, name, tip string, do func(), active func() bool) {
		ui.DynamicOn(func() bool { return size.Get().Width < 1010 }, func(small bool) {
			q := cutButton(icon, widget.Pick(small, "", name), tip, do).Label(name)
			if active != nil {
				q.Selected(active).Style(st.Background(func() st.Color { return widget.Pick(active(), cutSelected, cutPanel) }))
			}
		})
	}
	ui.Row().Disabled(m.unavailable).Style(st.Height(47), st.Padding(0, 9, 0, 9), st.Gap(2), st.Align(st.Center)).Children(func() {
		for _, b := range []struct {
			key, tip string
			enabled  func() bool
		}{
			{"undo", "撤销  Ctrl + Z", m.project.CanUndo}, {"redo", "重做  Ctrl + Y", m.project.CanRedo},
		} {
			cutButton(b.key, "", b.tip, func() { m.action(b.key) }).Disabled(func() bool { m.revision.Get(); m.textRevision.Get(); return !b.enabled() || m.busy.Get() != "" })
		}
		cutDivider()
		option("range", "区间", "框选一段视频以预览、导出或删除  R 或 Shift + 拖动", m.rangeTool, func() bool { return m.strip.rangeMode.Get() || m.strip.marked.Get() })
		ui.Dynamic(func() {
			m.revision.Get()
			if m.strip.marked.Get() || m.strip.rangeMode.Get() {
				wait := func() bool { return !m.strip.marked.Get() }
				ui.DynamicOn(m.playing.Get, func(playing bool) {
					cutButton(widget.Pick(playing, "pause", "play"), widget.Pick(playing, "暂停", "预览"), "播放或暂停选中区间  空格", m.toggle).Label("预览区间").Disabled(wait)
				})
				cutButton("export", "导出", "只导出选中的区间  Ctrl + E", m.openExport).Label("导出区间").Style(st.Background(cutSelected)).Disabled(wait)
				cutButton("trash", "删除区间", "删除橙色选区  Delete", func() { m.action("delete") }).Style(st.Background(st.Hex("#993d4b"))).Disabled(func() bool {
					sel := m.strip.selection.Get()
					return !m.strip.marked.Get() || sel.hi-sel.lo >= m.strip.total
				})
				cutButton("close", "", "取消区间选择  Esc", m.strip.clearRange).Label("取消区间")
				ui.Text(func() string {
					sel := m.strip.selection.Get()
					if sel.hi <= sel.lo {
						return "拖动选择区间"
					}
					length := "已选 " + movieTime(sel.hi-sel.lo)
					if size.Get().Width < 1160 {
						return length
					}
					return movieTime(sel.lo) + "  –  " + movieTime(sel.hi) + "     ·     " + length
				}).Style(st.SingleLine(true), st.FontSize(12), st.FontWeight(st.Semibold), st.TextColor(st.Hex("#ffbd74")),
					st.Margin(0, 6, 0, 6), st.Background(st.Hex("#3b3029")), st.Padding(5, 10, 5, 10), st.Radius(6))
				return
			}
			tab, k := m.tab.Get(), m.canvas.item.Get()
			name := "片段"
			slice, remove := len(m.project.Clips) > 0, len(m.project.Clips) > 1
			if tab == "配乐" {
				name, slice, remove = "配乐", m.project.Music.Path != "", m.project.Music.Path != ""
			} else if tab == "画面" {
				name, slice, remove = "", false, false
				if k >= 0 && k < len(m.project.Items) {
					name, slice, remove = widget.Pick(m.project.Items[k].Kind == "text", "字幕", "图片"), true, true
				} else if m.canvas.selected.Get() >= 0 {
					name, remove = "图层", true
				}
			}
			cutButton("split", "分割", "在播放头处分割  Ctrl + B", func() { m.action("split") }).Disabled(!slice || tab == "配乐")
			cutButton("trimStart", "设为开头", "裁掉当前"+name+"左侧  I", func() { m.action("in") }).Disabled(!slice)
			cutButton("trimEnd", "设为结尾", "裁掉当前"+name+"右侧  O", func() { m.action("out") }).Disabled(!slice)
			cutDivider()
			cutButton("trash", "删除"+name, "删除选中内容  Delete", func() { m.action("delete") }).Style(st.Hover(st.Background(st.Hex("#863b4b")))).Disabled(!remove)
		})
		widget.Spacer()
		option("link", "联动", "字幕和图片跟随视频剪辑，背景音乐连续播放", m.toggleLink, m.link.Get)
		option("magnet", "吸附", "自动吸附，按住 Alt 临时关闭", func() { m.strip.magnet.Set(!m.strip.magnet.Peek()) }, m.strip.magnet.Get)
		cutDivider()
		cutButton("scaleDown", "", "缩小时间轴", func() { m.strip.zoomBy(.5) })
		cutButton("scaleUp", "", "放大时间轴", func() { m.strip.zoomBy(2) })
		option("region", "适应窗口", "适应窗口，显示整段视频", func() { m.strip.zoomBy(0) }, nil)
	})
}

func (m *movieEditor) status() {
	ui.Row().Style(st.Height(32), st.Gap(8), st.Padding(0, 20, 0, 20), st.Align(st.Center)).Children(func() {
		ui.Dynamic(func() {
			note, busy, last := m.notice.Get(), m.busy.Get(), m.output.Get()
			icon, tint := "info", cutDim
			showFile := false
			switch {
			case busy != "":
				icon, tint = "timer", cutAccent
				note = busy + "  " + note
			case m.dropping.Get():
				icon, tint, note = "import", cutBright, "松开导入 MP4，或在播放头处添加一张图片或一首配乐"
			case note != "":
				tint = widget.Amber
			case last != "":
				showFile = true
				icon, tint = "check", st.Hex("#5bd9ae")
				note = widget.Pick(last == m.draft, "已保存草稿  ", "已导出  ") + filepath.Base(last)
			case m.strip.marked.Get():
				note = "拖动橙色手柄调整区间    ·    空格预览    ·    Ctrl + E 导出    ·    Delete 删除    ·    Esc 取消"
			case m.strip.rangeMode.Get():
				note = "拖动选择时间范围，选好后可预览、导出或删除    ·    Esc 取消"
			case m.theater.Get():
				note = "空格播放或暂停    ·    方向键逐帧查看"
			case m.canvas.mode.Get() == "crop":
				note = "在预览中框选要保留的画面    ·    Esc 取消"
			case m.canvas.mode.Get() == "mosaic":
				note = "在预览中框选要遮挡的区域    ·    Esc 取消"
			default:
				m.revision.Get()
				note = "拖动片段两端裁剪    ·    空格播放    ·    Ctrl + 滚轮缩放时间轴"
				if len(m.strip.lanes) > 0 {
					note = "拖标题条排序    ·    拖色块平移    ·    按住 Alt 暂停吸附    ·    Ctrl + 滚轮缩放"
				}
				if len(m.strip.lanes) > m.strip.rows() {
					note = "在下方轨道滚动切换行    ·    拖中间平移，拖两端裁剪    ·    Ctrl + 滚轮缩放"
				}
			}
			if busy != "" {
				ui.Spinner().Style(st.Size(15), st.TextColor(cutAccent))
			} else {
				widget.Glyph(icon, 15, tint)
			}
			ui.Text(note).Style(st.Width(0), st.Grow(1), st.FontSize(12), st.TextColor(tint), st.SingleLine(true)).Tooltip(note)
			if showFile {
				cutButton("folder", "打开位置", "在文件夹中查看文件", func() { mygo.Shell.ShowItemInFolder(last) })
			} else {
				ui.Text(widget.Pick(m.theater.Get(), "Esc 退出大图预览", "可直接拖入素材")).Style(st.FontSize(12), st.TextColor(cutDim))
			}
		})
	})
}
