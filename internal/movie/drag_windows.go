package movie

import (
	"fmt"
	"math"
	"time"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/widget"
)

func (s *movieStrip) cancelDrag() {
	if s.drag == "" {
		return
	}
	if s.drag == "zoom" {
		s.drag = ""
		s.zoom = s.oldZoom
		s.scroll(s.oldOffset)
		s.zoomDial.Repaint()
		s.repaint()
		return
	}
	if s.drag == "height" {
		s.drag = ""
		s.height.Set(s.oldHeight)
		s.repaint()
		return
	}
	if s.drag == "range" && s.beforeResize.hi > s.beforeResize.lo {
		s.selection.Set(s.beforeResize)
		s.beforeResize = cutRange{}
	} else if s.drag != "scroll" {
		s.clearRange()
	}
	s.drag = ""
	s.cursor.Set(st.CursorPointer)
	s.scroll(s.oldOffset)
	s.m.seek(s.originalHead)
	s.repaint()
}

func (s *movieStrip) titleAt(x, y float32) bool {
	return len(s.m.project.Clips) > 1 && x >= stripEdge && x <= s.width-stripRight && y >= stripTop && y < stripTop+21
}

func (s *movieStrip) reorder(ev ui.PointerEvent) {
	if math.Abs(float64(ev.X-s.startX)) < 4 {
		s.target = s.index
		s.guide = -1
		return
	}
	t := &s.m.project
	at := s.at(ev.X)
	s.target = s.index
	s.guide = -1
	var start time.Duration
	for i, c := range t.Clips {
		if i < s.index && at < start+c.Len()/2 {
			s.target, s.guide = i, start
			break
		}
		if i > s.index && at >= start+c.Len()/2 {
			s.target, s.guide = i, start+c.Len()
		}
		start += c.Len()
	}
	if ev.Kind == ui.PointerRelease && s.target != s.index && t.Reorder(s.index, s.target) {
		s.m.changed()
	}
}

// Pick a single correction for both edges. A whole-block drag must preserve
// duration, and the tolerance is in screen pixels regardless of zoom.
func (s *movieStrip) snapLane(d *laneDrag, lo, hi time.Duration) {
	var shift time.Duration
	best := float32(6)
	start, end := d.start, d.end
	consider := func(target time.Duration) {
		test := func(value time.Duration) {
			diff := target - value
			dist := float32(math.Abs(diff.Seconds())) * s.scale()
			if dist >= best || d.edge != "out" && start+diff < lo || d.edge != "in" && end+diff > hi {
				return
			}
			if d.edge == "in" && start+diff > end-40*time.Millisecond || d.edge == "out" && end+diff < start+40*time.Millisecond {
				return
			}
			best, shift, s.guide = dist, diff, target
		}
		if d.edge != "out" {
			test(start)
		}
		if d.edge != "in" {
			test(end)
		}
	}
	consider(s.originalHead)
	var cut time.Duration
	consider(0)
	for _, c := range s.m.project.Clips {
		cut += c.Len()
		consider(cut)
	}
	for k, item := range s.m.project.Items {
		if k != d.key {
			consider(item.Start)
			consider(item.End)
		}
	}
	if bg := s.m.project.Music; bg.Path != "" && d.key != musicKey {
		consider(bg.Start)
		consider(s.m.musicEnd())
	}
	if d.edge != "out" {
		d.start += shift
	}
	if d.edge != "in" {
		d.end += shift
	}
}

func (s *movieStrip) drawGuide(p *ui.Painter, r ui.Rect) {
	if s.drag != "lane" && s.drag != "reorder" || s.guide < 0 {
		return
	}
	x := s.x(s.guide)
	if x < stripEdge-1 || x > r.W-stripRight+1 {
		return
	}
	text := movieTime(s.guide)
	if s.drag == "reorder" {
		text = fmt.Sprintf("移到第 %d 段", s.target+1)
	}
	x += r.X
	accent := cutTeal
	p.Fill(widget.Box(x-1, r.Y+20, 2, s.barY()-27), accent, 0)
	b := widget.Box(widget.Clamp(x-48, r.X, r.X+r.W-96), r.Y, 96, 21)
	p.Fill(b, accent, 4)
	widget.Label(p, b, text, 11, cutBase, true)
}
