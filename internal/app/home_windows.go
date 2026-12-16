package app

import (
	"strconv"
	"strings"
	"sync"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"jietuluping/assets"
	"jietuluping/internal/widget"
)

const (
	homeWidth     = 884
	homeHeight    = 608
	homeMinWidth  = 680
	homeMinHeight = 510
	homeHeader    = 64
	homeTop       = 6
	homeBottom    = 18
	homeInset     = 24
	homeGap       = 20
	toolGap       = 14
	toolInset     = 12
	toolButton    = 42
)

type homeTool struct {
	mode, title, icon            string
	pale, accent, pressed, label st.Color
}

var homeTools = [...]homeTool{
	{"shot", "屏幕截图", "camera", widget.Pair("#eaf2ff", "#1b2c49"), st.Hex("#2860ed"), st.Hex("#194bcc"), widget.Link},
	{"video", "屏幕录制", "video", widget.Pair("#ffefea", "#38252f"), st.Hex("#db3d4b"), st.Hex("#bf2839"), widget.Pair("#db3d4b", "#ff939b")},
	{"edit", "视频剪辑", "split", widget.Pair("#f1edff", "#2b2547"), st.Hex("#7049db"), st.Hex("#5733bd"), widget.Pair("#7049db", "#b7a3ff")},
}

func toolHeight(h float32) float32 {
	// Window borders can leave less space than the requested minimum.
	// Shrink the illustration first so all six recording options still fit.
	if h < homeMinHeight {
		return max(118, 154-(homeMinHeight-h))
	}
	return widget.Clamp(h*.30, 154, 206)
}

var homeArt = sync.OnceValue(func() map[string]*ui.SVG {
	art := make(map[string]*ui.SVG, len(homeTools)+1)
	for _, tool := range homeTools {
		art[tool.mode], _ = ui.ParseSVG(assets.HomeArt(tool.mode))
	}
	art["empty"], _ = ui.ParseSVG(assets.HomeArt("empty"))
	return art
})

func drawToolArt(p *ui.Painter, r ui.Rect, mode string) {
	r.X += toolInset
	r.W -= 2 * toolInset
	w := min(r.H*1.14, r.W-113, 160)
	h := w * 124 / 144
	if art := homeArt()[mode]; art != nil && w > 0 {
		p.Image(art, widget.Box(r.X+r.W-w+4, r.Y+(r.H-h)/2, w, h), ui.Contain)
	}
}

func (d *dashboard) toolShortcut(mode string) string {
	if mode != "edit" {
		return d.s.keys[mode]
	}
	const open = "Ctrl+O"
	for _, key := range d.s.keys {
		if key == open {
			return ""
		}
	}
	return open
}

func showShortcut(width float32, key string) bool {
	// Preserve the entire action label. A long custom key stays in the tooltip.
	space := (width-2*homeInset-2*toolGap)/float32(len(homeTools)) - 2*toolInset
	return width >= 735 && space >= float32(122+7*len(key))
}

func (d *dashboard) home() {
	size := ui.Current().Size()
	dropping := ui.NewSignal(false)
	if d.toolShortcut("edit") != "" {
		ui.Shortcut(ui.Ctrl, ui.KeyO, func() { d.startMovie("") })
	}
	ui.Column().Style(st.Grow(1), st.Height(0), st.Padding(homeTop, homeInset, homeBottom, homeInset)).
		OnFileDragOver(dropping.Set).OnFileDrop(func(paths []string) {
		dropping.Set(false)
		d.dropMovie(paths)
	}).Children(func() {
		ui.Row().Style(st.Gap(toolGap), st.NoShrink(true), st.Height(func() st.Length {
			return st.Length(toolHeight(size.Get().Height))
		})).Children(func() {
			for _, tool := range homeTools {
				d.toolPanel(tool)
			}
		})
		ui.Box().Style(st.Height(homeGap))
		d.gallery(false)
		ui.Show(dropping.Get, func() {
			ui.Column().Style(st.Position(st.Absolute), st.Top(homeTop), st.Right(homeInset), st.Bottom(homeBottom), st.Left(homeInset),
				st.Align(st.Center), st.Justify(st.Center), st.Gap(12), st.Background(st.LightDark(st.RGBA(245, 247, 255, .96), st.RGBA(25, 33, 49, .96))),
				st.Radius(16), st.BorderWidth(2), st.BorderColor(widget.Blue)).Children(func() {
				widget.Glyph("import", 36, widget.Link)
				ui.Text("松开鼠标，打开视频或草稿").Style(st.FontSize(18), st.FontWeight(st.Bold))
				ui.Text("支持单个 MP4 或 SZE 文件").Style(st.TextColor(widget.Muted))
			})
		})
	})
}

func toolSummary(mode string, o Options) string {
	if mode == "edit" {
		return "拖入视频或草稿"
	}
	area, format := o.ShotArea, o.Format
	if mode == "video" {
		area, format = o.VideoArea, o.VideoFormat
	}
	return widget.Pick(area == "full", "全屏", "框选") + " · " + strings.ToUpper(format)
}

func actionLabel(mode string, o Options) string {
	switch mode {
	case "shot":
		return "开始截图"
	case "video":
		return widget.Pick(o.VideoFormat == "gif", "录制 GIF", "开始录屏")
	default:
		return "打开文件"
	}
}

func (d *dashboard) toolPanel(tool homeTool) {
	ui.Column().Style(st.Grow(1), st.Width(0), st.Height(st.Fill), st.Background(tool.pale),
		st.Overflow(st.Clip), st.Radius(16), st.Padding(0, 0, toolInset, 0)).Children(func() {
		ui.DynamicOn(func() bool { return tool.mode != "edit" && d.isRecording() }, func(busy bool) {
			if busy {
				d.recordingPanel(tool)
				return
			}
			d.toolActions(tool)
		})
	})
}

func (d *dashboard) toolActions(tool homeTool) {
	size := ui.Current().Size()
	open := ui.NewSignal(false)
	editor := tool.mode == "edit"
	options := widget.Pick(tool.mode == "shot", "截图设置", "录屏设置")
	start := func() {
		if editor {
			d.startMovie("")
			return
		}
		d.check(d.s.Start(tool.mode))
	}
	// Keep this anchor mounted while controls inside the popover change.
	info := ui.Row().Role(ui.RoleButton).Focusable().Style(st.Grow(1), st.Height(0), st.Align(st.Center),
		st.Padding(0, 0, 0, toolInset+6), st.Cursor(st.CursorPointer), st.Radius(12),
		st.Hover(st.Background(st.LightDark(st.RGBA(255, 255, 255, .22), st.RGBA(255, 255, 255, .055)))), st.FocusVisible(st.Background(st.LightDark(st.RGBA(255, 255, 255, .6), st.RGBA(255, 255, 255, .085))))).
		Draw(func(p *ui.Painter, r ui.Rect) { drawToolArt(p, r, tool.mode) })
	if editor {
		info.Label("视频剪辑").Tooltip("打开 MP4 视频或拾帧草稿").OnClick(start)
	} else {
		info.Label(options).Tooltip(options).OnClick(func() { open.Set(!open.Peek()) })
	}
	info.Children(func() {
		ui.Column().Style(st.Gap(7), st.Align(st.Start)).Children(func() {
			ui.Text(tool.title).Style(st.SingleLine(true), st.FontWeight(st.Bold), st.FontSize(20))
			summary := ui.Row().Style(st.Align(st.Center), st.Gap(3), st.Height(26))
			if !editor {
				summary.Style(st.Radius(7), st.Padding(0, 5, 0, 7), st.Background(st.LightDark(st.RGBA(255, 255, 255, .68), st.RGBA(0, 0, 0, .19))), st.Hover(st.Background(widget.Surface)))
			}
			summary.Children(func() {
				ui.Text(func() string { return toolSummary(tool.mode, d.options.Get()) }).Style(st.TextColor(widget.Pair("#495873", "#c2cce1")), st.FontSize(13), st.SingleLine(true))
				if !editor {
					widget.Glyph("down", 15, tool.label)
				}
			})
		})
	})
	if !editor {
		ui.Popover(info, open, func(panel ui.Element) {
			panel.Label(options).Style(st.Width(326), st.Radius(13), st.Padding(8, 16, 8, 16), st.Gap(0),
				st.Background(widget.Surface), st.BorderColor(widget.Stroke), st.Shadow(st.BoxShadow{Y: 5, Blur: 22, Color: st.RGBA(16, 32, 66, .18)}))
			ui.Row().Style(st.Height(34), st.Align(st.Center), st.Gap(7)).Children(func() {
				widget.Glyph(tool.icon, 18, tool.label)
				sectionTitle(options)
				if tool.mode == "video" {
					ui.Show(func() bool { return d.options.Get().VideoFormat == "gif" }, func() {
						ui.Text("GIF 无声").Style(st.FontSize(12), st.TextColor(widget.Muted))
					})
				}
				widget.Spacer()
				widget.IconButton("close", "关闭"+options, func() { open.Set(false) })
			})
			ui.Dynamic(func() {
				d.revision.Get()
				d.captureOptions(tool.mode, d.options.Get())
			})
		}, ui.Placement{Side: ui.SideBottom, Align: widget.Pick(tool.mode == "shot", st.Start, st.Center), Offset: toolButton + toolInset + 6})
	}
	shortcut := d.toolShortcut(tool.mode)
	ui.DynamicOn(func() string { return actionLabel(tool.mode, d.options.Get()) }, func(title string) {
		button := widget.ClickRow(title, start).Style(st.Height(toolButton), st.Margin(0, toolInset, 0, toolInset), st.Gap(7), st.Radius(10),
			st.Background(tool.accent), st.Hover(st.Background(tool.pressed)), st.Pressed(st.Opacity(.86)))
		if shortcut != "" {
			button.Tooltip(title + "   " + shortcut)
		}
		button.Children(func() {
			widget.Glyph(tool.icon, 18, widget.White)
			ui.Text(title).Style(st.FontSize(15), st.FontWeight(st.Semibold), st.TextColor(widget.White), st.SingleLine(true), st.NoShrink(true))
			if shortcut != "" {
				ui.Show(func() bool { return showShortcut(size.Get().Width, shortcut) }, func() {
					ui.Text(shortcut).Style(st.FontSize(11), st.FontWeight(st.Semibold), st.TextColor(widget.White),
						st.Padding(3, 6, 3, 6), st.Background(st.RGBA(255, 255, 255, .16)), st.SingleLine(true), st.Radius(5))
				})
			}
		})
	})
}

// Keep the editor and recent files usable while one capture owns the screen.
// The home page follows transitions only, never the per-frame recording clock.
func (d *dashboard) recordingPanel(tool homeTool) {
	shot := tool.mode == "shot"
	ui.Column().Style(st.Grow(1), st.Height(0), st.Justify(st.Center), st.Gap(7), st.Padding(0, 0, 0, toolInset+6),
		st.Opacity(widget.Pick(shot, .6, 1.0))).Draw(func(p *ui.Painter, r ui.Rect) { drawToolArt(p, r, tool.mode) }).Children(func() {
		ui.Text(tool.title).Style(st.FontSize(20), st.FontWeight(st.Bold), st.SingleLine(true))
		ui.Text(func() string {
			if shot {
				return "录制结束后可用"
			}
			phase := d.recording.Get()
			status := widget.Pick(phase == recPaused, "已暂停", widget.Pick(phase == recSaving, "保存中", "录制中"))
			return status + " · " + strings.ToUpper(d.options.Get().VideoFormat)
		}).Style(st.FontSize(13), st.Height(26), st.TextColor(widget.Pick(shot, widget.Muted, tool.label)), st.SingleLine(true))
	})
	ui.Row().Style(st.Height(toolButton), st.Margin(0, toolInset, 0, toolInset), st.Gap(6)).Children(func() {
		ui.DynamicOn(d.recording.Get, func(phase recordingPhase) {
			if shot || phase == recSaving {
				ui.Row().Style(st.Grow(1), st.Height(st.Fill), st.Radius(10), st.Background(tool.accent), st.Opacity(.52),
					st.Align(st.Center), st.Justify(st.Center), st.Gap(6)).Children(func() {
					widget.Glyph(widget.Pick(shot, "camera", "save"), 17, widget.White)
					ui.Text(widget.Pick(shot, "开始截图", "正在保存…")).Style(st.TextColor(widget.White), st.FontSize(14))
				})
				return
			}
			paused := phase == recPaused
			widget.ClickRow(widget.Pick(paused, "继续录制", "暂停录制"), d.s.Pause).Style(st.Height(st.Fill), st.Width(62), st.Gap(4),
				st.Radius(10), st.Background(widget.Surface), st.Hover(st.Background(widget.CloseHover))).Children(func() {
				widget.Glyph(widget.Pick(paused, "play", "pause"), 15, tool.label)
				ui.Text(widget.Pick(paused, "继续", "暂停")).Style(st.TextColor(tool.label), st.FontSize(13))
			})
			widget.ClickRow("停止并保存", d.s.Stop).Style(st.Height(st.Fill), st.Grow(1), st.Gap(4), st.Radius(10),
				st.Background(tool.accent), st.Hover(st.Background(tool.pressed))).Children(func() {
				widget.Glyph("stop", 17, widget.White)
				ui.Text("停止并保存").Style(st.TextColor(widget.White), st.FontSize(14), st.FontWeight(st.Semibold), st.SingleLine(true))
			})
		})
	})
}

func (d *dashboard) captureOptions(mode string, o Options) {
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
	row := func(icon, title string, body func()) {
		ui.Row().Style(st.Align(st.Center), st.Gap(8), st.Height(func() st.Length {
			return widget.Pick(size.Get().Height < 552, st.Length(36), st.Length(40))
		}), st.Padding(0, 4, 0, 3)).Children(func() {
			widget.Glyph(icon, 17, widget.Muted)
			ui.Text(title).Style(st.SingleLine(true), st.NoShrink(true))
			widget.Spacer()
			body()
		})
	}
	row("region", widget.Pick(rec, "录屏范围", "截图范围"), func() {
		widget.Segments(area, []string{"region", "full"}, []string{"框选区域", "全屏"}, changeArea)
	})
	widget.Rule()
	if rec {
		row("video", "录制格式", func() {
			widget.Segments(o.VideoFormat, []string{"mp4", "gif"}, []string{"MP4", "GIF"}, func(v string) { o.VideoFormat = v; d.save(o) })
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
		row("copy", "复制到剪贴板", func() { widget.Flip(o.Copy, func() { o.Copy = !o.Copy; d.save(o) }).Label("自动复制截图") })
	}

	widget.Rule()
	row("cursor", "包含鼠标指针", func() {
		widget.Flip(widget.Pick(rec, o.VideoCursor, o.ShotCursor), func() {
			if rec {
				o.VideoCursor = !o.VideoCursor
			} else {
				o.ShotCursor = !o.ShotCursor
			}
			d.save(o)
		}).Label("切换鼠标指针")
	})
}
