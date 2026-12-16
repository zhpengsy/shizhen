package editor

import (
	"image"
	"slices"
	"strings"
	"time"
)

type Music struct {
	Path              string
	Volume            int
	Start, In, Length time.Duration // project start, source offset, audible length (0 = to end)
	FadeIn, FadeOut   time.Duration
}
type Layer struct {
	Kind           string          // text, image or mosaic
	Rect           image.Rectangle // absolute source pixels, before cropping
	Value          string          // caption or image path
	Font           string
	Color          string
	Outline, Plain bool
}
type Layers []Layer

func (c Clip) Layers() Layers {
	if c.Overlays == nil {
		return nil
	}
	return *c.Overlays
}
func (c Clip) Bounds() image.Rectangle { return image.Rect(0, 0, c.Width, c.Height) }
func (c Clip) View() image.Rectangle {
	if c.Crop.Empty() {
		return c.Bounds()
	}
	return c.Crop
}
func (c Clip) HasVisual() bool { return len(c.Layers()) > 0 || !c.Crop.Empty() }
func (c Clip) validEffects() bool {
	if !validFades(c.FadeIn, c.FadeOut) {
		return false
	}
	switch c.Speed {
	case 0, 50, 75, 100, 150, 200:
	default:
		return false
	}
	if c.Crop != (image.Rectangle{}) && (c.Crop.Empty() || !c.Crop.In(c.Bounds()) || c.Crop.Dx() < 16 || c.Crop.Dy() < 16) {
		return false
	}
	if len(c.Layers()) > 64 {
		return false
	}
	for _, l := range c.Layers() {
		if l.Rect.Empty() || !l.Rect.In(c.Bounds()) {
			return false
		}
		switch l.Kind {
		case "text":
			if !l.validText() {
				return false
			}
		case "image":
			if l.Value == "" {
				return false
			}
		case "mosaic":
		default:
			return false
		}
	}
	return true
}

func (t *Timeline) revise(change func(*Clip)) bool {
	i, at := t.Clips.Locate(t.At)
	if i < 0 {
		return false
	}
	next := slices.Clone(t.Clips)
	change(&next[i])
	c := next[i]
	if !c.Valid() {
		return false
	}
	begin := next[:i].Duration()
	pos := begin + c.Project(at-c.In)
	if prev := t.Clips[i].Len(); prev != c.Len() {
		return t.ripple(next, pos, keep(0, begin, 0), span{begin, begin + prev, begin, c.Len()}, keep(begin+prev, t.Clips.Duration(), begin+c.Len()))
	}
	return t.commit(next, pos)
}
func (t *Timeline) SetSpeed(percent int) bool {
	if percent == 100 {
		percent = 0
	}
	return t.revise(func(c *Clip) { c.Speed = percent })
}
func (t *Timeline) SetCrop(r image.Rectangle) bool {
	return t.revise(func(c *Clip) {
		if r == c.Bounds() {
			r = image.Rectangle{}
		}
		c.Crop = r
	})
}

// A nil layer deletes the given index. Index -1 appends a layer.
func (t *Timeline) SetLayer(index int, l *Layer) bool {
	return t.revise(func(c *Clip) {
		layers := slices.Clone(c.Layers())
		switch {
		case index == -1 && l != nil:
			layers = append(layers, *l)
		case index < 0 || index >= len(layers):
			return
		case l == nil:
			layers = slices.Delete(layers, index, index+1)
		case layers[index] == *l:
			return
		default:
			layers[index] = *l
		}
		if len(layers) == 0 {
			c.Overlays = nil
		} else {
			c.Overlays = &layers
		}
	})
}
func (t *Timeline) SetMusic(m Music) bool {
	if !m.valid(t.Clips.Duration()) || len(t.Clips) == 0 {
		return false
	}
	p := t.state
	p.Music = m
	return t.commitProject(p)
}

// A saved project contains no file handles, image buffers or undo history.
type Project struct {
	Clips  Track
	Music  Music
	At     time.Duration
	Items  []Item
	Output Output
}

func (t *Timeline) Snapshot() Project { return t.state }
func (p Project) SameContent(q Project) bool {
	return slices.Equal(p.Clips, q.Clips) && p.Music == q.Music && p.Output == q.Output && slices.Equal(p.Items, q.Items)
}
func (t *Timeline) Restore(p Project) bool {
	if !p.Valid() {
		return false
	}
	*t = Timeline{state: p}
	t.Seek(p.At)
	return true
}
func (p Project) Valid() bool {
	if len(p.Clips) == 0 || !p.Output.Valid() || len(p.Items) > MaxItems {
		return false
	}
	for _, c := range p.Clips {
		if !c.Valid() {
			return false
		}
	}
	end := p.Clips.Duration()
	for _, item := range p.Items {
		if !item.Valid(end) {
			return false
		}
	}
	return p.Music.valid(end)
}
func (p Project) RenderFrames() bool {
	if p.Music.Path != "" || len(p.Items) > 0 || p.Output.CustomMP4() {
		return true
	}
	for _, c := range p.Clips {
		if c.HasVisual() || c.Rate() != 1 || c.FadeIn != 0 || c.FadeOut != 0 {
			return true
		}
	}
	return false
}
func (l Layer) validText() bool {
	return strings.TrimSpace(l.Value) != "" && len([]rune(l.Value)) <= 256 &&
		slices.Contains([]string{"", "Microsoft YaHei", "SimSun", "KaiTi"}, l.Font) &&
		slices.Contains([]string{"", "#ffdc56", "#70edce", "#ff8d95", "#89c5ff"}, l.Color)
}
func (p Project) Size() image.Point {
	if len(p.Clips) == 0 {
		return image.Point{}
	}
	s := p.Clips[0].View().Size()
	return image.Pt((s.X+1)&^1, (s.Y+1)&^1)
}
