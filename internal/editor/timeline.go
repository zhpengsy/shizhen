// Package editor describes a ripple-edited video track and timed overlays. All timestamps
// are source or project times. No decoded frames are kept in the edit history.
package editor

import (
	"image"
	"math"
	"slices"
	"time"
)

type Clip struct {
	Path            string
	Width, Height   int
	FPS             float64
	Duration        time.Duration
	In, Out         time.Duration // half-open source interval
	Volume          int           // percent
	Speed           int           // percent, zero means normal
	FadeIn, FadeOut time.Duration // project time, kept on the outer edges of a split
	Crop            image.Rectangle
	Overlays        *Layers // immutable, shared by split segments and history
}

func (c Clip) Rate() float64 {
	if c.Speed == 0 {
		return 1
	}
	return float64(c.Speed) / 100
}

// Source and project offsets are relative to the current in point.
func (c Clip) Source(dt time.Duration) time.Duration {
	return time.Duration(math.Round(float64(dt) * c.Rate()))
}
func (c Clip) Project(dt time.Duration) time.Duration {
	return time.Duration(math.Round(float64(dt) / c.Rate()))
}
func (c Clip) Len() time.Duration { return c.Project(c.Out - c.In) }

func (c Clip) Valid() bool {
	return c.Path != "" && c.Width > 0 && c.Height > 0 && c.FPS > 0 && c.FPS <= 1000 &&
		c.In >= 0 && c.Out > c.In && c.Out <= c.Duration && c.Volume >= 0 && c.Volume <= 100 && c.validEffects()
}

// Snap relative to the source, never to the pixel position or a previous
// rounded frame. This avoids accumulated drift with fractional frame rates.
func (c Clip) Snap(t time.Duration) time.Duration {
	if t >= c.Duration {
		return c.Duration
	}
	return c.frame(math.Round(t.Seconds() * c.FPS))
}
func (c Clip) frame(n float64) time.Duration {
	return min(c.Duration, max(0, time.Duration(math.Round(n*float64(time.Second)/c.FPS))))
}

type Track []Clip

func (clips Track) Duration() time.Duration {
	var total time.Duration
	for _, c := range clips {
		total += c.Len()
	}
	return total
}

// Locate maps a project timestamp to the clip and the corresponding source
// time. The endpoint belongs to the final clip so it can show its last frame.
func (clips Track) Locate(at time.Duration) (int, time.Duration) {
	at = max(0, at)
	for i, c := range clips {
		if at < c.Len() || i == len(clips)-1 {
			if at >= c.Len() {
				return i, c.Out
			}
			return i, min(c.Out-1, c.In+c.Source(at))
		}
		at -= c.Len()
	}
	return -1, 0
}

type state = Project

type Timeline struct {
	state
	undo, redo []state
	Unlinked   bool // leave timed overlays at absolute project times
}

func (t *Timeline) Selected() int         { i, _ := t.Clips.Locate(t.At); return i }
func (t *Timeline) Seek(at time.Duration) { t.At = min(t.Clips.Duration(), max(0, at)) }

func (t *Timeline) Step(dir int) {
	i, at := t.Clips.Locate(t.At)
	if i < 0 {
		return
	}
	if dir < 0 && at == t.Clips[i].In && i > 0 {
		i--
		at = t.Clips[i].Out
	}
	c := t.Clips[i]
	n := at.Seconds() * c.FPS
	// At a non-frame-aligned end take the last visible frame.
	frame := math.Floor(n+1e-6) + 1
	if dir < 0 {
		frame = math.Ceil(n-1e-6) - 1
	}
	t.Seek(t.Clips[:i].Duration() + c.Project(min(c.Out, max(c.In, c.frame(frame)))-c.In))
}

func (t *Timeline) CanUndo() bool { return len(t.undo) > 0 }
func (t *Timeline) CanRedo() bool { return len(t.redo) > 0 }

func (t *Timeline) Undo() bool { return t.restore(&t.undo, &t.redo) }
func (t *Timeline) Redo() bool { return t.restore(&t.redo, &t.undo) }
func (t *Timeline) restore(from, to *[]state) bool {
	n := len(*from)
	if n == 0 {
		return false
	}
	*to = append(*to, t.state)
	t.state = (*from)[n-1]
	(*from)[n-1] = state{}
	*from = (*from)[:n-1]
	return true
}

// Mutations build a new slice. The undo stack shares the immutable old slices.
func (t *Timeline) commit(next Track, at time.Duration) bool {
	p := t.state
	p.Clips, p.At = next, at
	if end := next.Duration(); end < t.Clips.Duration() {
		p.shorten(end)
	}
	return t.commitProject(p)
}
func (t *Timeline) commitProject(p Project) bool {
	if t.state.SameContent(p) {
		return false
	}
	if len(t.Clips) > 0 {
		const maxUndo = 100
		if len(t.undo) == maxUndo {
			t.undo = slices.Delete(t.undo, 0, 1)
		}
		t.undo = append(t.undo, t.state)
	}
	t.redo = nil
	t.state = p
	t.Seek(p.At)
	return true
}

func (t *Timeline) Append(clips ...Clip) bool {
	for _, c := range clips {
		if !c.Valid() {
			return false
		}
	}
	return t.commit(append(slices.Clone(t.Clips), clips...), t.Clips.Duration())
}

func (t *Timeline) Split() bool {
	i, at := t.Clips.Locate(t.At)
	if i < 0 {
		return false
	}
	left, right := t.Clips[i], t.Clips[i]
	cut := left.Snap(at)
	// Container audio can trail the last picture by a few milliseconds.
	if cut <= left.In || cut >= left.Out || left.Out-cut < left.frame(1)/2 {
		return false
	}
	left.Out, right.In = cut, cut
	left.FadeOut, right.FadeIn = 0, 0
	return t.commit(slices.Replace(slices.Clone(t.Clips), i, i+1, left, right), t.Clips[:i].Duration()+left.Len())
}

func (t *Timeline) Delete() bool {
	if len(t.Clips) < 2 {
		return false
	}
	i := t.Selected()
	at := t.Clips[:i].Duration()
	return t.DeleteRange(at, at+t.Clips[i].Len())
}

func (t *Timeline) Move(dir int) bool {
	i := t.Selected()
	return t.Reorder(i, i+dir)
}

// Move one clip to its final index in one undo step. Keep the playhead
// on the same source frame when dragging the active clip.
func (t *Timeline) Reorder(i, j int) bool {
	if i == j || i < 0 || i >= len(t.Clips) || j < 0 || j >= len(t.Clips) {
		return false
	}
	var offset time.Duration
	if i == t.Selected() {
		offset = min(t.Clips[i].Len()-1, t.At-t.Clips[:i].Duration())
	}
	next := slices.Clone(t.Clips)
	if i < j {
		copy(next[i:j], next[i+1:j+1])
	} else {
		copy(next[j+1:i+1], next[j:i])
	}
	next[j] = t.Clips[i]
	return t.reordered(next, i, j, next[:j].Duration()+offset)
}

func (t *Timeline) SetVolume(volume int) bool {
	i := t.Selected()
	if i < 0 {
		return false
	}
	next := slices.Clone(t.Clips)
	next[i].Volume = min(100, max(0, volume))
	return t.commit(next, t.At)
}

// Trim changes just one edge, in source time. Extending a previously
// shortened clip is allowed, without modifying adjacent clips.
func (t *Timeline) Trim(i int, start bool, at time.Duration) bool {
	if i < 0 || i >= len(t.Clips) {
		return false
	}
	next := slices.Clone(t.Clips)
	c := &next[i]
	at = c.Snap(at)
	pos := next[:i].Duration()
	if start {
		if at >= c.Out || c.Out-at < c.frame(1)/2 {
			return false
		}
		c.In = at
	} else {
		if at <= c.In {
			return false
		}
		c.Out = at
		// Keep the playhead inside the trimmed clip, on its last frame.
		pos += max(0, c.Len()-c.Project(c.frame(1)))
	}
	return t.trimmed(next, i, start, pos)
}
