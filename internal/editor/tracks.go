package editor

import (
	"image"
	"math"
	"slices"
	"time"
)

// Enough for several hours of spoken captions. The draft size limit also
// applies to unusually long text or paths.
const MaxItems = 4096

// Item is anchored to project time. Space is the canvas on which it was
// placed, so a later crop, a different clip or a smaller export is safe.
type Item struct {
	Layer
	Space      image.Point
	Start, End time.Duration
	To         image.Rectangle // optional position and size at the second keyframe
}

func (i Item) Valid(end time.Duration) bool {
	bounds := image.Rectangle{Max: i.Space}
	if i.Start < 0 || i.Start >= i.End || i.End > end || i.Space.X < 1 || i.Space.Y < 1 ||
		i.Space.X > 16384 || i.Space.Y > 16384 || i.Rect.Empty() || !i.Rect.In(bounds) ||
		(i.To != (image.Rectangle{}) && (i.To.Empty() || !i.To.In(bounds))) {
		return false
	}
	return i.Kind == "text" && i.validText() || i.Kind == "image" && i.Value != ""
}
func (i Item) Active(at time.Duration) bool { return i.Start <= at && at < i.End }
func (i Item) Position(at time.Duration) image.Rectangle {
	if i.To.Empty() || at <= i.Start {
		return i.Rect
	}
	if at >= i.End {
		return i.To
	}
	f := float64(at-i.Start) / float64(i.End-i.Start)
	lerp := func(a, b int) int { return a + int(math.Round(float64(b-a)*f)) }
	return image.Rect(lerp(i.Rect.Min.X, i.To.Min.X), lerp(i.Rect.Min.Y, i.To.Min.Y),
		lerp(i.Rect.Max.X, i.To.Max.X), lerp(i.Rect.Max.Y, i.To.Max.Y))
}

func (t *Timeline) SetItem(index int, item *Item) bool {
	p := t.state
	if item != nil && !item.Valid(p.Clips.Duration()) {
		return false
	}
	switch {
	case index == -1 && item != nil && len(p.Items) < MaxItems:
		p.Items = append(slices.Clone(p.Items), *item)
	case index < 0 || index >= len(p.Items):
		return false
	case item == nil:
		p.Items = slices.Delete(slices.Clone(p.Items), index, index+1)
	default:
		p.Items = slices.Clone(p.Items)
		p.Items[index] = *item
	}
	return t.commitProject(p)
}

func (t *Timeline) SplitItem(index int) bool {
	p := t.state
	if index < 0 || index >= len(p.Items) || len(p.Items) >= MaxItems {
		return false
	}
	a, b := p.Items[index], p.Items[index]
	if p.At <= a.Start || p.At >= a.End {
		return false
	}
	if !a.To.Empty() {
		a.To = a.Position(p.At)
		b.Rect = a.To
	}
	a.End, b.Start = p.At, p.At
	p.Items = slices.Replace(slices.Clone(p.Items), index, index+1, a, b)
	return t.commitProject(p)
}

// Clamp independent tracks at the new end without mutating undo snapshots.
func (p *Project) shorten(end time.Duration) {
	for _, i := range p.Items {
		if i.End <= end {
			continue
		}
		items := make([]Item, 0, len(p.Items))
		for _, x := range p.Items {
			if x.Start >= end {
				continue
			}
			if x.End > end {
				if !x.To.Empty() {
					x.To = x.Position(end)
				}
				x.End = end
			}
			items = append(items, x)
		}
		p.Items = items
		break
	}
	if p.Music.Start >= end {
		p.Music = Music{}
	} else if p.Music.Length > end-p.Music.Start {
		p.Music.Length = end - p.Music.Start
	}
}

func validFades(in, out time.Duration) bool {
	return in >= 0 && out >= 0 && in <= 10*time.Second && out <= 10*time.Second
}
func (m Music) valid(total time.Duration) bool {
	return m.Volume >= 0 && m.Volume <= 100 && m.Start >= 0 && m.Start < total && m.In >= 0 &&
		m.In <= 365*24*time.Hour && m.Length >= 0 && m.Length <= total-m.Start && validFades(m.FadeIn, m.FadeOut)
}

// End returns the exclusive project end. A zero source duration means unknown.
func (m Music) End(total, duration time.Duration) time.Duration {
	if m.Length > 0 {
		total = min(total, m.Start+m.Length)
	}
	if duration > 0 {
		total = min(total, m.Start+max(0, duration-m.In))
	}
	return total
}
func Fade(at, length, in, out time.Duration) float64 {
	if at < 0 || at >= length {
		return 0
	}
	in, out = min(length, in), min(length, out)
	if in+out > length {
		in = time.Duration(float64(length) * float64(in) / float64(in+out))
		out = length - in
	}
	if at < in {
		return float64(at) / float64(in)
	}
	if at > length-out {
		return float64(length-at) / float64(out)
	}
	return 1
}
func (c Clip) Fade(at time.Duration) float64 {
	return Fade(at, c.Len(), c.FadeIn, c.FadeOut)
}
func (t *Timeline) SetFades(in, out time.Duration) bool {
	return t.revise(func(c *Clip) { c.FadeIn, c.FadeOut = in, out })
}

// Fade through black without shortening the project or overlapping dialogue.
func (t *Timeline) Transition(after int, d time.Duration) bool {
	if after < 0 || after+1 >= len(t.Clips) || !validFades(d, d) {
		return false
	}
	next := slices.Clone(t.Clips)
	next[after].FadeOut = d
	next[after+1].FadeIn = d
	return t.commit(next, t.At)
}
