package editor

import (
	"math"
	"slices"
	"time"
)

// Keep cuts on a real source frame, also for clips playing at a different
// speed. A clip boundary can have a fractional last frame and is exact.
func (track Track) SnapAt(at time.Duration) time.Duration {
	if at <= 0 {
		return 0
	}
	i, source := track.Locate(at)
	if i < 0 {
		return 0
	}
	c := track[i]
	begin := track[:i].Duration()
	if at <= begin {
		return begin
	}
	cut := c.Snap(source)
	if source >= c.Out || cut >= c.Out || c.Out-cut < c.frame(1)/2 {
		return begin + c.Len()
	}
	return begin + max(0, c.Project(cut-c.In))
}

// splitAt only cuts a boundary clip. It doesn't change the timeline or
// its history, even for an insertion followed by a cross-clip deletion.
func (track Track) splitAt(at time.Duration) (Track, Track) {
	i, source := track.Locate(at)
	if i < 0 {
		return nil, nil
	}
	c := track[i]
	if at <= track[:i].Duration() {
		return track[:i], track[i:]
	}
	if source >= c.Out {
		return track[:i+1], track[i+1:]
	}
	cut := c.Snap(source)
	if cut <= c.In {
		return track[:i], track[i:]
	}
	if cut >= c.Out || c.Out-cut < c.frame(1)/2 {
		return track[:i+1], track[i+1:]
	}
	left, right := c, c
	left.Out, right.In = cut, cut
	left.FadeOut, right.FadeIn = 0, 0
	return append(slices.Clone(track[:i]), left), append(Track{right}, track[i+1:]...)
}

// A span maps retained project time [lo, hi) onto [dst, dst+duration).
// A short list in destination order also describes a reorder or a rate change.
type span struct{ lo, hi, dst, duration time.Duration }

func keep(lo, hi, dst time.Duration) span { return span{lo, hi, dst, hi - lo} }

func (s span) mapTime(at time.Duration) time.Duration {
	if at <= s.lo {
		return s.dst
	}
	if at >= s.hi {
		return s.dst + s.duration
	}
	if s.hi-s.lo == s.duration {
		return s.dst + (at - s.lo)
	}
	return s.dst + time.Duration(math.Round(float64(at-s.lo)/float64(s.hi-s.lo)*float64(s.duration)))
}

func (t *Timeline) ripple(next Track, at time.Duration, spans ...span) bool {
	if len(next) == 0 {
		return false
	}
	if t.Unlinked || len(t.Items) == 0 {
		return t.commit(next, at)
	}
	p := t.state
	p.Clips, p.At = next, at
	items := make([]Item, 0, len(p.Items))
	for _, x := range p.Items {
		first := len(items)
		for _, s := range spans {
			lo, hi := max(x.Start, s.lo), min(x.End, s.hi)
			if hi <= lo {
				continue
			}
			v := x
			v.Start, v.End = s.mapTime(lo), s.mapTime(hi)
			if v.End <= v.Start {
				continue
			}
			if !x.To.Empty() {
				// Preserve both sides of a cut in the motion path.
				v.Rect, v.To = x.Position(lo), x.Position(hi)
			} else if len(items) > first && items[len(items)-1].End == v.Start {
				items[len(items)-1].End = v.End
				continue
			}
			items = append(items, v)
		}
	}
	if len(items) > MaxItems {
		return false
	}
	p.Items = items
	// Music is a continuous bed. Only the output duration limits it.
	p.shorten(next.Duration())
	return t.commitProject(p)
}

func (t *Timeline) DeleteRange(from, to time.Duration) bool {
	if from > to {
		from, to = to, from
	}
	a, b := t.Clips.SnapAt(from), t.Clips.SnapAt(to)
	if b <= a {
		return false
	}
	left, _ := t.Clips.splitAt(a)
	_, right := t.Clips.splitAt(b)
	pos := left.Duration()
	return t.ripple(slices.Concat(left, right), pos, keep(0, a, 0), keep(b, t.Clips.Duration(), pos))
}

func (t *Timeline) Insert(at time.Duration, clips ...Clip) bool {
	if len(clips) == 0 {
		return false
	}
	for _, c := range clips {
		if !c.Valid() {
			return false
		}
	}
	pos := t.Clips.SnapAt(at)
	left, right := t.Clips.splitAt(pos)
	start := left.Duration()
	return t.ripple(slices.Concat(left, Track(clips), right), start, keep(0, pos, 0), keep(pos, t.Clips.Duration(), start+Track(clips).Duration()))
}

func (t *Timeline) trimmed(next Track, i int, start bool, pos time.Duration) bool {
	before, after := t.Clips[i].Len(), next[i].Len()
	edge := next[:i].Duration()
	if !start {
		edge += min(before, after)
	}
	oldEnd, newEnd := edge+max(0, before-after), edge+max(0, after-before)
	return t.ripple(next, pos, keep(0, edge, 0), keep(oldEnd, t.Clips.Duration(), newEnd))
}

func (t *Timeline) reordered(next Track, i, j int, pos time.Duration) bool {
	lo, hi := min(i, j), max(i, j)+1
	a, b := t.Clips[:lo].Duration(), t.Clips[:hi].Duration()
	mid := a + t.Clips[i].Len()
	if i > j {
		mid = b - t.Clips[i].Len()
	}
	return t.ripple(next, pos, keep(0, a, 0), keep(mid, b, a), keep(a, mid, a+b-mid), keep(b, t.Clips.Duration(), b))
}
