package movie

import (
	"fmt"
	"math"
	"time"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	edit "jietuluping/internal/editor"
	"jietuluping/internal/widget"
)

type movieClipboard struct {
	clip edit.Clip
	item edit.Item
}

func (m *movieEditor) canEdit() bool {
	return !m.closed && !m.theater.Peek() && m.busy.Peek() == "" && m.strip.drag == "" && m.canvas.drag == "" && len(m.project.Clips) > 0
}

// Keep clip references local to the editor, so copying a segment never
// replaces an image or text the user left on the Windows clipboard.
func (m *movieEditor) copySelection() {
	if !m.canEdit() || m.strip.marked.Peek() {
		return
	}
	m.commitCaption(true)
	t := &m.project
	if k := m.canvas.item.Peek(); k >= 0 && k < len(t.Items) {
		m.clipboard = movieClipboard{item: t.Items[k]}
	} else if m.strip.videoSelected() {
		m.clipboard = movieClipboard{clip: t.Clips[t.Selected()]}
	} else {
		m.notice.Set("请选择视频片段、字幕或图片")
		return
	}
	m.notice.Set("已复制，移动播放头后按 Ctrl + V 粘贴")
}

func (m *movieEditor) pasteSelection() {
	if !m.canEdit() {
		return
	}
	m.pause()
	m.commitCaption(true)
	t := &m.project
	if c := m.clipboard.clip; c.Path != "" {
		m.insertClip(c, t.At)
		return
	}
	x := m.clipboard.item
	if x.Kind == "" {
		m.notice.Set("请先复制视频片段、字幕或图片")
		return
	}
	end := t.Clips.Duration()
	length := x.End - x.Start
	start := t.At
	if start >= end {
		start = max(0, end-length)
	}
	x.Start, x.End = start, min(end, start+length)
	if !t.SetItem(-1, &x) {
		m.notice.Set("无法粘贴，已达到图层上限")
		return
	}
	t.Seek(start)
	m.pickItem(len(t.Items) - 1)
	m.changed()
}

func (m *movieEditor) insertClip(c edit.Clip, at time.Duration) {
	if !m.project.Insert(at, c) {
		m.notice.Set("无法插入视频，请检查片段或图层数量")
		return
	}
	m.switchTab("片段")
	m.changed()
}

func (s *movieStrip) clearRange() {
	if !s.rangeMode.Peek() && !s.marked.Peek() && s.lo == s.hi {
		return
	}
	s.lo, s.hi = 0, 0
	s.rangeMode.Set(false)
	s.marked.Set(false)
	s.repaint()
}

func (m *movieEditor) rangeTool() {
	if !m.canEdit() {
		return
	}
	if m.strip.rangeMode.Peek() || m.strip.marked.Peek() {
		m.strip.clearRange()
		return
	}
	m.pause()
	m.commitCaption(true)
	m.switchTab("片段")
	m.strip.rangeMode.Set(true)
	m.notice.Set("")
}

func (s *movieStrip) selectRange(ev ui.PointerEvent) {
	tr := s.m.project.Clips
	a, b := tr.SnapAt(s.anchorTime), tr.SnapAt(s.at(ev.X))
	s.lo, s.hi = min(a, b), max(a, b)
	done := ev.Kind == ui.PointerRelease
	// Keep the selection's original endpoint independent of the moving
	// playhead, including when dragging right to left on a zoomed track.
	s.scrub(b, done)
	if done {
		s.cursor.Set(st.CursorPointer)
		s.rangeMode.Set(false)
		s.marked.Set(s.hi > s.lo)
		if s.lo == s.hi {
			s.m.notice.Set("区间不足一帧，请放大时间轴后重新框选")
		}
	}
	s.playhead.Repaint()
}

func (s *movieStrip) drawRange(p *ui.Painter, r ui.Rect) {
	if s.hi <= s.lo || (!s.marked.Peek() && s.drag != "range") {
		return
	}
	left, right := s.x(s.lo), s.x(s.hi)
	l, h := max(float32(stripEdge), left), min(r.W-stripRight, right)
	if h <= l {
		return
	}
	color := st.Hex("#ffb661")
	// Highlight only the tracks affected by the cut. Music stays continuous.
	bottom := stripTop + s.videoHeight() + 1
	if s.m.link.Peek() {
		first := s.firstLane()
		for row, lane := range s.lanes[first : first+s.rows()] {
			if lane.kind == "music" {
				break
			}
			bottom = s.laneStart() + float32((row+1)*laneHeight) - 4
		}
	}
	p.Fill(widget.Box(r.X+l, r.Y+22, h-l, bottom-22), st.RGBA(255, 160, 58, .25), 1)
	for _, x := range []float32{left, right} {
		if x >= stripEdge-1 && x <= r.W-stripRight+1 {
			p.Fill(widget.Box(r.X+x-1, r.Y+18, 2, bottom-18), color, 1)
			p.Fill(widget.Box(r.X+x-4, r.Y+17, 8, 10), color, 2)
		}
	}
	b := widget.Box(r.X+widget.Clamp((l+h)/2-61, 2, r.W-124), r.Y, 122, 21)
	p.Fill(b, color, 5)
	widget.Label(p, b, "已选 "+movieTime(s.hi-s.lo), 12, cutBase, true)
}

func (m *movieEditor) deleteRange() {
	s := &m.strip
	if !s.marked.Peek() {
		return
	}
	if s.lo <= 0 && s.hi >= s.total {
		m.notice.Set("至少保留一帧视频，请重新框选")
		return
	}
	if !m.project.DeleteRange(s.lo, s.hi) {
		m.notice.Set("无法删除该区间，请调整选区或减少图层")
		return
	}
	m.switchTab("片段")
	m.changed()
}

func (m *movieEditor) toggleLink() {
	m.project.Unlinked = !m.project.Unlinked
	m.link.Set(!m.project.Unlinked)
	m.strip.repaint()
	m.scheduleRecovery()
	m.notice.Set(widget.Pick(m.project.Unlinked, "已关闭联动，字幕和图片保留在原时间", "已开启联动，字幕和图片跟随视频剪切"))
}

func (s *movieStrip) menuPress(pt ui.Point) {
	m := s.m
	if !m.canEdit() {
		return
	}
	s.surface.Focus()
	m.pause()
	r := s.surface.Bounds()
	x, y := pt.X-r.X, pt.Y-r.Y
	at := s.at(x)
	if s.marked.Peek() && at >= s.lo && at <= s.hi {
		return
	}
	s.clearRange()
	if k, _, ok := s.hitLane(x, y); ok {
		if k == musicKey {
			m.switchTab("配乐")
		} else {
			m.pickItem(k)
		}
		start, end := s.interval(k)
		m.seek(max(start, min(end-1, at)))
	} else if x >= stripEdge-2 && x <= s.width-stripRight+2 {
		m.switchTab("片段")
		m.seek(at)
	}
}

func (s *movieStrip) menu(menu *ui.Menu) {
	m := s.m
	if !m.canEdit() {
		return
	}
	t := &m.project
	menu.Style(st.Background(cutPanel), st.TextColor(cutLight), st.BorderWidth(1), st.BorderColor(cutLine), st.Radius(9)).
		ItemStyle(st.TextColor(cutLight), st.FontSize(13), st.Hover(st.Background(cutLine)))
	if s.marked.Peek() {
		menu.Item("删除区间").Shortcut(0, ui.KeyDelete).Danger().OnClick(func() { m.action("delete") })
		menu.Item("取消选择").Shortcut(0, ui.KeyEscape).OnClick(s.clearRange)
		return
	}
	video := s.videoSelected()
	music := m.tab.Peek() == "配乐" && t.Music.Path != ""
	canCopy := video || m.canvas.item.Peek() >= 0
	if canCopy {
		menu.Item("分割").Shortcut(ui.Ctrl, ui.KeyB).OnClick(func() { m.action("split") })
		menu.Item("复制").Shortcut(ui.Ctrl, ui.KeyC).OnClick(m.copySelection)
	}
	menu.Item("粘贴").Shortcut(ui.Ctrl, ui.KeyV).Disabled(m.clipboard.clip.Path == "" && m.clipboard.item.Kind == "").OnClick(m.pasteSelection)
	if video || music {
		menu.Separator()
		volume := t.Clips[t.Selected()].Volume
		if music {
			volume = t.Music.Volume
		}
		menu.Item(widget.Pick(volume == 0, "取消静音", "静音")).OnClick(func() { m.toggleMute(volume, music) })
		if video {
			rate := int(math.Round(t.Clips[t.Selected()].Rate() * 100))
			menu.Submenu("播放速度", func(sub *ui.Menu) {
				for _, v := range movieRates {
					sub.Item(fmt.Sprintf("%g×", float64(v)/100)).Radio(rate == v).OnClick(func() { m.changeSpeed(v) })
				}
			})
		}
	}
	menu.Separator()
	menu.Item("删除").Shortcut(0, ui.KeyDelete).Danger().Disabled(video && len(t.Clips) == 1 || !canCopy && !music && m.canvas.selected.Peek() < 0).OnClick(func() { m.action("delete") })
}

var movieRates = []int{50, 75, 100, 150, 200}

func (m *movieEditor) changeSpeed(rate int) {
	if !m.canEdit() {
		return
	}
	m.pause()
	if m.project.SetSpeed(rate) {
		m.changed()
	}
}

func (m *movieEditor) toggleMute(level int, music bool) {
	if !m.canEdit() {
		return
	}
	c := m.project.Clips[m.project.Selected()]
	key := c.Path
	if music {
		key = m.project.Music.Path
	}
	n := 0
	if level > 0 {
		m.lastVolume[key] = level
	} else {
		n = m.lastVolume[key]
		if n == 0 {
			n = widget.Pick(music, 30, 100)
		}
	}
	if music {
		m.setMusic(key, n)
	} else {
		m.changeVolume(n)
	}
}
