package movie

import (
	"cmp"
	"math"
	"path/filepath"
	"slices"
	"time"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/widget"
)

const (
	laneTop    = stripTop + stripHeight + 5
	laneHeight = 31
	maxLanes   = 3
	musicKey   = -1
)

type movieLane struct {
	kind string
	keys []int
}

type laneDrag struct {
	key                int
	edge               string
	start, end, offset time.Duration
}

func (m *movieEditor) orderedItems(kind string) []int {
	t := &m.project
	var indexes []int
	for k, item := range t.Items {
		if item.Kind == kind {
			indexes = append(indexes, k)
		}
	}
	slices.SortStableFunc(indexes, func(a, b int) int { return cmp.Compare(t.Items[a].Start, t.Items[b].Start) })
	return indexes
}

// Overlapping objects of the same kind occupy separate rows. The order of
// the project slice (and therefore the stacking order) stays unchanged.
func (s *movieStrip) rebuild() {
	t := &s.m.project
	s.total = t.Clips.Duration()
	s.lanes = nil
	for _, kind := range []string{"text", "image"} {
		first := len(s.lanes)
		for _, k := range s.m.orderedItems(kind) {
			n := first
			for ; n < len(s.lanes); n++ {
				keys := s.lanes[n].keys
				if t.Items[keys[len(keys)-1]].End <= t.Items[k].Start {
					break
				}
			}
			if n == len(s.lanes) {
				s.lanes = append(s.lanes, movieLane{kind: kind})
			}
			s.lanes[n].keys = append(s.lanes[n].keys, k)
		}
	}
	if t.Music.Path != "" {
		s.lanes = append(s.lanes, movieLane{kind: "music", keys: []int{musicKey}})
	}
	s.first = max(0, min(s.first, len(s.lanes)-s.rows()))
	s.revealSelection()
}

func (s *movieStrip) revealSelection() {
	if k := s.m.canvas.item.Peek(); k >= 0 || s.m.tab.Peek() == "配乐" {
		s.showLane(k)
	}
}

func (s *movieStrip) showLane(key int) {
	for i, l := range s.lanes {
		if slices.Contains(l.keys, key) {
			s.first = max(i-s.rows()+1, min(i, s.firstLane()))
			break
		}
	}
	s.repaint()
}

// The track name selects the item under the playhead or the nearest item
// on that row. This keeps even very short segments easy to reach.
func (s *movieStrip) selectLane(row int) {
	var best int
	now := s.m.project.At
	dist := time.Duration(1<<63 - 1)
	for _, k := range s.lanes[row].keys {
		start, end := s.interval(k)
		if d := max(0, start-now, now-end+1); d < dist {
			best, dist = k, d
		}
	}
	if best == musicKey {
		s.m.switchTab("配乐")
	} else {
		s.m.pickItem(best)
	}
	if dist > 0 {
		start, _ := s.interval(best)
		s.m.seek(start)
	}
}

func (s *movieStrip) interval(k int) (time.Duration, time.Duration) {
	if k == musicKey {
		return s.m.project.Music.Start, s.m.musicEnd()
	}
	i := s.m.project.Items[k]
	return i.Start, i.End
}

func (s *movieStrip) hitLane(x, y float32) (int, string, bool) {
	laneTop := s.laneStart()
	row := int((y - laneTop) / laneHeight)
	if y < laneTop || row >= s.rows() || row+s.firstLane() >= len(s.lanes) || x < stripEdge-2 || x > s.width-stripRight+2 {
		return 0, "", false
	}
	for _, k := range s.lanes[row+s.firstLane()].keys {
		start, end := s.interval(k)
		left, right := s.x(start), s.x(end)
		if x < left || x > max(left+2, right) {
			continue
		}
		grip := min(float32(9), (right-left)/4)
		switch {
		case x < left+grip:
			return k, "in", true
		case x > right-grip:
			return k, "out", true
		default:
			return k, "", true
		}
	}
	return 0, "", false
}

func (s *movieStrip) beginLane(k int, edge string, x float32) {
	a, b := s.interval(k)
	s.drag = "lane"
	s.adjust = laneDrag{key: k, edge: edge, start: a, end: b}
	if k == musicKey {
		s.m.switchTab("配乐")
		s.adjust.offset = s.m.project.Music.In
	} else {
		s.m.pickItem(k)
	}
	s.m.seek(max(a, min(b-1, s.at(x))))
}

func (s *movieStrip) dragLane(ev ui.PointerEvent) {
	d, m := &s.adjust, s.m
	t := &m.project
	a, b := s.interval(d.key)
	delta := s.at(ev.X) - s.at(s.startX)
	s.guide = -1
	total := t.Clips.Duration()
	length := min(b-a, 40*time.Millisecond)
	from, to := time.Duration(0), total
	if d.key == musicKey {
		from = max(0, a-t.Music.In)
		if src := m.musicDuration(); src > 0 {
			to = min(to, a+src-t.Music.In)
		}
	}
	switch d.edge {
	case "in":
		d.start = min(b-length, max(from, a+delta))
		if d.key == musicKey {
			d.offset = t.Music.In + d.start - a
		}
	case "out":
		d.end = max(a+length, min(to, b+delta))
	default:
		from, to = 0, total
		d.start = min(total-(b-a), max(0, a+delta))
		d.end = d.start + (b - a)
	}
	if s.magnet.Peek() && ev.Mods&ui.Alt == 0 && math.Abs(float64(ev.X-s.startX)) >= 1 {
		s.snapLane(d, from, to)
		if d.key == musicKey && d.edge == "in" {
			d.offset = t.Music.In + d.start - a
		}
	}
	if ev.Kind != ui.PointerRelease || math.Abs(float64(ev.X-s.startX)) < 1 || d.start == a && d.end == b {
		return
	}
	var changed bool
	if d.key == musicKey {
		bg := t.Music
		bg.Start, bg.In, bg.Length = d.start, d.offset, d.end-d.start
		changed = t.SetMusic(bg)
	} else {
		item := t.Items[d.key]
		item.Start, item.End = d.start, d.end
		changed = t.SetItem(d.key, &item)
	}
	if changed {
		pos := d.start
		if d.edge == "out" {
			pos = max(d.start, d.end-time.Millisecond)
		}
		t.Seek(pos)
		m.changed()
	}
}

func drawTrackLabel(p *ui.Painter, x, y, h float32, icon, title string, ink st.Color) {
	p.Icon(widget.Vectors()[icon], widget.Box(x+15, y+(h-16)/2, 16, 16), ink)
	widget.Label(p, widget.Box(x+34, y, stripEdge-44, h), title, 13, ink, true)
}

func (s *movieStrip) drawLanes(p *ui.Painter, r ui.Rect) {
	if len(s.lanes) == 0 {
		return
	}
	laneTop, first, rows := s.laneStart(), s.firstLane(), s.rows()
	for row, l := range s.lanes[first : first+rows] {
		y := r.Y + laneTop + float32(row)*laneHeight
		track := widget.Box(r.X+stripEdge, y, s.span(), laneHeight-5)
		base, accent, tag := st.Hex("#eee7ff"), cutStrong, "字幕"
		switch l.kind {
		case "image":
			base, accent, tag = st.Hex("#ffead4"), st.Hex("#a6510a"), "图片"
		case "music":
			base, accent, tag = st.Hex("#cdf5e9"), cutTeal, "配乐"
		}
		drawTrackLabel(p, r.X, y, track.H, l.kind, tag, accent)
		p.Clip(track, 4, func() {
			p.Fill(track, cutTile, 0)
			for _, k := range l.keys {
				start, end := s.interval(k)
				off := s.m.project.Music.In
				moving := s.drag == "lane" && s.adjust.key == k
				if moving {
					start, end, off = s.adjust.start, s.adjust.end, s.adjust.offset
				}
				left, right := s.x(start), s.x(end)
				if right < stripEdge || left > r.W-stripRight {
					continue
				}
				b := widget.Box(r.X+left, y, max(2, right-left-1), track.H)
				if b.W < 10 && !moving {
					p.Fill(b, base, 1)
					if k >= 0 && k == s.m.canvas.item.Peek() {
						p.Border(b, accent, 1, 1)
					}
					continue
				}
				selected := s.m.canvas.item.Peek() == k
				if k == musicKey {
					selected = s.m.tab.Peek() == "配乐"
				}
				p.Clip(b, 4, func() {
					p.Fill(b, base, 0)
					text := ""
					if k == musicKey {
						text = filepath.Base(s.m.project.Music.Path)
						s.drawWave(p, r, b, off, st.Hex("#31af93"))
					} else {
						item := s.m.project.Items[k]
						text = item.Value
						if item.Kind == "image" {
							text = filepath.Base(text)
						}
						if !item.To.Empty() {
							text = "◆  " + text + "   ◆"
						}
					}
					if moving {
						text = movieTime(start) + " – " + movieTime(end)
					}
					x := max(track.X, b.X) + 11
					width := min(track.X+track.W, b.X+b.W) - x - 10
					if width > 22 {
						shape := p.ShapeText(text, st.Of(st.SingleLine(true), st.FontSize(12)), width)
						if k == musicKey {
							p.Fill(widget.Box(x-4, b.Y+3, shape.Width+8, b.H-6), base, 3)
						}
						p.Text(shape, x, b.Y+(b.H-shape.Height)/2, accent)
					}
					if selected && b.W > 16 {
						for _, x := range []float32{b.X + 4, b.X + b.W - 6} {
							p.Fill(widget.Box(x, b.Y+6, 2, b.H-12), accent, 1)
						}
					}
				})
				if selected {
					p.Border(b, accent, 2, 4)
				}
			}
		})
	}
	if len(s.lanes) > rows {
		x, h := r.X+r.W-14, float32(laneHeight*rows-5)
		p.Fill(widget.Box(x, r.Y+laneTop, 4, h), cutTile, 2)
		unit := h / float32(len(s.lanes))
		p.Fill(widget.Box(x, r.Y+laneTop+unit*float32(first), 4, unit*float32(rows)), cutDim, 2)
	}
}
