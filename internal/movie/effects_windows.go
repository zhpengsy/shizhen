package movie

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/capture"
	edit "jietuluping/internal/editor"
	"jietuluping/internal/media"
	"jietuluping/internal/widget"
)

func (m *movieEditor) switchTab(tab string) {
	m.showInspector()
	m.strip.clearRange()
	m.typing = false
	m.canvas.clearSelection()
	m.tab.Set(tab)
	if tab == "配乐" {
		m.strip.showLane(musicKey)
	}
	m.strip.repaint()
	m.canvas.repaint()
}

func (m *movieEditor) speed(c edit.Clip) {
	ui.Row().Style(st.Height(28), st.Align(st.Center), st.Gap(2)).Children(func() {
		for _, rate := range movieRates {
			text := fmt.Sprintf("%g×", float64(rate)/100)
			on := c.Rate() == float64(rate)/100
			widget.ClickRow(text, func() { m.changeSpeed(rate) }).Tooltip("片段速度 "+text).Style(st.Width(0), st.Grow(1), st.Height(26), st.Radius(5),
				st.Background(widget.Pick(on, widget.Blue, cutTile)), st.Hover(st.Background(widget.Pick(on, widget.Blue, cutLine)))).Children(func() {
				ui.Text(text).Style(st.FontSize(12), st.TextColor(widget.Pick(on, widget.White, cutDim)))
			})
		}
	})
}

func (m *movieEditor) tool(kind string) {
	if m.busy.Peek() != "" || m.project.Selected() < 0 || m.strip.drag != "" || m.canvas.drag != "" {
		return
	}
	m.pause()
	m.commitCaption(true)
	m.theater.Set(false)
	m.showInspector()
	m.notice.Set("")
	switch kind {
	case "music":
		m.switchTab("配乐")
	case "transition":
		m.switchTab("转场")
	case "layers":
		m.switchTab("画面")
	case "image":
		m.addImage()
	case "text", "crop", "mosaic":
		m.switchTab("画面")
		m.canvas.mode.Set(kind)
	}
}

func (m *movieEditor) pickLayer(index int) {
	c := m.project.Clips[m.project.Selected()]
	if index < 0 || index >= len(c.Layers()) {
		return
	}
	l := c.Layers()[index]
	m.canvas.item.Set(-1)
	m.canvas.selected.Set(index)
	m.canvas.mode.Set(widget.Pick(l.Kind == "text", "text", ""))
	m.caption.Set(widget.Pick(l.Kind == "text", l.Value, ""))
	m.canvas.repaint()
}

func (m *movieEditor) putLayer(index int, l edit.Layer) {
	if m.busy.Peek() != "" {
		return
	}
	m.pause()
	if !m.project.SetLayer(index, &l) {
		if index < 0 {
			m.notice.Set("请检查内容，每段最多支持 64 个叠加项")
		}
		return
	}
	if index < 0 {
		index = len(m.project.Clips[m.project.Selected()].Layers()) - 1
	}
	m.pickLayer(index)
	m.changed()
}

func (m *movieEditor) removeLayer(index int) {
	if m.busy.Peek() != "" {
		return
	}
	m.pause()
	if m.project.SetLayer(index, nil) {
		m.canvas.clearSelection()
		m.changed()
	}
}

func (m *movieEditor) captionLayer(text string) edit.Layer {
	r := image.Rectangle{Max: m.project.Snapshot().Size()}
	h := min(r.Dy(), max(4, r.Dy()/8))
	w := min(r.Dx(), max(r.Dx()/5, int(float64(h)*(.68*float64(len([]rune(text)))+1))))
	x, y := r.Min.X+(r.Dx()-w)/2, r.Max.Y-h-r.Dy()/12
	return edit.Layer{Kind: "text", Value: text, Rect: image.Rect(x, y, x+w, y+h)}
}

func (m *movieEditor) captionInput() *ui.TextInputElement {
	field := ui.TextInput(m.caption).MaxLength(256).Placeholder("输入文字，回车确认").OnSubmit(m.setCaption).OnChange(func() {
		m.canvas.repaint()
	})
	field.Label("字幕文字")
	field.OnFocus(func(on bool) {
		m.typing = on
		if !on {
			m.commitCaption(false)
		}
	})
	m.captionField = field
	return field
}

// Keep the input alive while typing and coalesce the whole edit into one
// undo entry. Don't rebuild the inspector during the next control's press.
func (m *movieEditor) commitCaption(includeNew bool) {
	v := &m.canvas
	if m.busy.Peek() != "" || v.mode.Peek() != "text" || m.project.Selected() < 0 {
		return
	}
	text := strings.TrimSpace(m.caption.Peek())
	if text == "" {
		return
	}
	if k := v.item.Peek(); k >= 0 && k < len(m.project.Items) {
		x := m.project.Items[k]
		if x.Kind == "text" && text != x.Value {
			x.Value = text
			if m.project.SetItem(k, &x) {
				m.strip.repaint()
				m.notice.Set("")
				m.output.Set("")
				m.textRevision.Set(m.textRevision.Peek() + 1)
				m.scheduleRecovery()
			}
		}
	} else if includeNew && v.selected.Peek() < 0 {
		m.newItem(m.captionLayer(text))
	}
}

func (m *movieEditor) setCaption() {
	text := strings.TrimSpace(m.caption.Peek())
	if text == "" || len([]rune(text)) > 256 {
		m.notice.Set("请输入 1 到 256 个字符")
		return
	}
	if m.busy.Peek() != "" || m.project.Selected() < 0 {
		return
	}
	c := m.project.Clips[m.project.Selected()]
	i := m.canvas.selected.Peek()
	if k := m.canvas.item.Peek(); k >= 0 && k < len(m.project.Items) {
		item := m.project.Items[k]
		item.Value = text
		m.updateItem(k, item)
		m.canvas.surface.Focus()
		return
	}
	if i >= 0 && i < len(c.Layers()) {
		layer := c.Layers()[i]
		layer.Value = text
		m.putLayer(i, layer)
	} else {
		m.newItem(m.captionLayer(text))
	}
	m.canvas.surface.Focus()
}

func (m *movieEditor) addImage() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: m.win, Title: "添加图片", Filters: []mygo.FileFilter{{Name: "图片", Extensions: []string{"png", "jpg", "jpeg"}}}})
	if err != nil {
		m.notice.Set(err.Error())
		return
	}
	if len(paths) == 0 {
		return
	}
	m.insertImage(paths[0])
}

func (m *movieEditor) insertImage(path string) {
	f, err := os.Open(path)
	if err != nil {
		m.notice.Set(err.Error())
		return
	}
	cfg, _, err := image.DecodeConfig(f)
	f.Close()
	if err != nil || !media.ValidImageSize(cfg) {
		m.notice.Set("图片格式或尺寸无效")
		return
	}
	view := image.Rectangle{Max: m.project.Snapshot().Size()}
	size := capture.Fit(image.Pt(cfg.Width, cfg.Height), image.Pt(view.Dx()/3, view.Dy()/3)).Size()
	origin := view.Min.Add(image.Pt(view.Dx()-size.X-view.Dx()/20, view.Dy()/16))
	m.newItem(edit.Layer{Kind: "image", Value: path, Rect: image.Rectangle{Min: origin, Max: origin.Add(size)}})
}

func (m *movieEditor) newItem(l edit.Layer) {
	t := &m.project
	end := t.Clips.Duration()
	start := t.At
	if start >= end {
		start = max(0, end-3*time.Second)
	}
	item := edit.Item{Layer: l, Space: t.Snapshot().Size(), Start: start, End: min(end, start+3*time.Second)}
	if !t.SetItem(-1, &item) {
		m.notice.Set("无法添加，请检查素材或轨道数量")
		return
	}
	t.Seek(start)
	m.pickItem(len(t.Items) - 1)
	m.changed()
}

func (m *movieEditor) pickItem(k int) {
	m.showInspector()
	m.strip.clearRange()
	if k < 0 || k >= len(m.project.Items) {
		return
	}
	i := m.project.Items[k]
	m.tab.Set("画面")
	m.canvas.selected.Set(-1)
	m.canvas.item.Set(k)
	m.canvas.endKey.Set(false)
	m.canvas.mode.Set(widget.Pick(i.Kind == "text", "text", ""))
	m.caption.Set(widget.Pick(i.Kind == "text", i.Value, ""))
	m.strip.showLane(k)
	m.canvas.repaint()
}

func (m *movieEditor) updateItem(k int, x edit.Item) {
	if m.busy.Peek() != "" {
		return
	}
	m.pause()
	if x.Kind == "text" && k == m.canvas.item.Peek() {
		if text := strings.TrimSpace(m.caption.Peek()); text != "" {
			x.Value = text
		}
	}
	if m.project.SetItem(k, &x) {
		m.changed()
	}
}

func (m *movieEditor) resetCrop() {
	cutButton("crop", "还原裁剪", "恢复此片段的画面", func() {
		if m.busy.Peek() != "" {
			return
		}
		m.pause()
		if m.project.SetCrop(image.Rectangle{}) {
			m.canvas.clearSelection()
			m.changed()
		}
	}).Style(st.Background(cutTile))
}

func (m *movieEditor) visualPanel(i int) {
	c := m.project.Clips[i]
	mode, sel := m.canvas.mode.Get(), m.canvas.selected.Get()
	if k := m.canvas.item.Get(); k >= 0 && k < len(m.project.Items) {
		m.itemPanel(k, m.project.Items[k])
		return
	}
	switch mode {
	case "text":
		ui.Text("字幕内容").Style(st.TextColor(cutDim))
		field := m.captionInput()
		field.Style(st.Height(34), st.Padding(7), st.FontSize(13), st.Background(cutBase), st.TextColor(cutLight), st.BorderWidth(1), st.BorderColor(cutLine), st.FocusWithin(st.BorderColor(cutAccent)), st.Radius(6))
		if sel < 0 {
			field.AutoFocus()
		}
		cutButton("check", widget.Pick(sel < 0, "添加字幕", "更新字幕"), "按 Enter 应用", m.setCaption).Style(st.Background(widget.Blue), st.Width(st.Fill))
		if sel < 0 {
			ui.Text("从当前播放位置开始，默认显示 3 秒。按回车添加，拖动紫色轨道两端调整时长。").Style(st.TextColor(cutDim), st.FontSize(12))
			return
		}
	case "crop", "mosaic":
		ui.Text("在预览中拖出" + widget.Pick(mode == "crop", "要保留的画面", "要遮挡的区域") + "，松开鼠标应用。").Style(st.TextColor(cutLight))
		cutButton("close", "取消框选", "取消框选  Esc", func() { m.switchTab("片段") }).Style(st.Background(cutTile))
		if mode == "crop" && !c.Crop.Empty() {
			m.resetCrop()
		}
		return
	default:
		if sel >= 0 {
			ui.Text("拖动选中项可移动，拖动右下角可调整大小。").Style(st.FontSize(12), st.TextColor(cutDim))
		}
	}
	if !c.Crop.Empty() {
		m.resetCrop()
	}
	ui.Text("字幕与图片 · 当前片段的图层").Style(st.TextColor(cutDim), st.FontSize(12))
	if len(c.Layers()) == 0 && len(m.project.Items) == 0 {
		ui.Text("还没有图层。点击左侧的字幕、图片或马赛克即可添加。").Style(st.FontSize(12), st.TextColor(cutDim))
	}
	for k, item := range m.project.Items {
		title := item.Value
		if item.Kind == "image" {
			title = filepath.Base(title)
		}
		widget.ClickRow(title, func() { m.pickItem(k); m.seek(item.Start) }).Style(st.Height(32), st.Padding(0, 8, 0, 8), st.Background(cutTile), st.Hover(st.Background(cutLine))).Children(func() {
			widget.Glyph(item.Kind, 15, cutLight)
			ui.Text(title).Style(st.SingleLine(true), st.Width(0), st.Grow(1)).TooltipTruncated()
			ui.Text(movieTime(item.Start)).Style(st.FontSize(11), st.TextColor(cutDim))
		})
	}
	for k := len(c.Layers()) - 1; k >= 0; k-- {
		l := c.Layers()[k]
		title := l.Value
		switch l.Kind {
		case "image":
			title = filepath.Base(title)
		case "mosaic":
			title = fmt.Sprintf("马赛克  %d × %d", l.Rect.Dx(), l.Rect.Dy())
		}
		ui.Row().Style(st.Height(34), st.Align(st.Center), st.Background(widget.Pick(k == sel, st.Hex("#244783"), cutTile)), st.Radius(6)).Children(func() {
			widget.ClickRow(title, func() { m.pause(); m.pickLayer(k) }).Style(st.Height(34), st.Width(0), st.Grow(1), st.Padding(0, 8, 0, 8), st.Hover(st.Background(cutLine))).Children(func() {
				widget.Glyph(l.Kind, 15, cutLight)
				ui.Text(title).Style(st.SingleLine(true), st.Width(0), st.Grow(1)).TooltipTruncated()
			})
			cutButton("close", "", "移除叠加项", func() { m.removeLayer(k) })
		})
	}
}
