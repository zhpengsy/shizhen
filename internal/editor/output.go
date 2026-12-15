package editor

import (
	"image"
	"math"
	"slices"
)

type Output struct {
	LongSide, FPS, Quality int // 0 = original, automatic, standard
	GIFLongSide, GIFFPS    int
}

func (o Output) Valid() bool {
	return slices.Contains([]int{0, 854, 1280, 1920}, o.LongSide) &&
		slices.Contains([]int{0, 24, 25, 30, 60}, o.FPS) && o.Quality >= -1 && o.Quality <= 1 &&
		slices.Contains([]int{0, 640, 960, 1280}, o.GIFLongSide) && slices.Contains([]int{0, 5, 10, 15}, o.GIFFPS)
}
func (o Output) CustomMP4() bool { return o.LongSide != 0 || o.FPS != 0 || o.Quality != 0 }
func (t *Timeline) SetOutput(o Output) bool {
	if !o.Valid() || len(t.Clips) == 0 {
		return false
	}
	p := t.state
	p.Output = o
	return t.commitProject(p)
}
func (p Project) Format(gif bool) (image.Point, int) {
	if len(p.Clips) == 0 {
		return image.Point{}, 0
	}
	o, size := p.Output, p.Size()
	target, fps := o.LongSide, o.FPS
	if gif {
		target, fps = o.GIFLongSide, o.GIFFPS
		if target == 0 {
			target = 960
		}
		if fps == 0 {
			fps = 10
		}
		target = min(target, max(size.X, size.Y))
	} else if fps == 0 {
		fps = max(1, min(60, int(math.Round(p.Clips[0].FPS))))
	}
	if target > 0 {
		scale := float64(target) / float64(max(size.X, size.Y))
		dim := func(v int) int {
			if gif {
				return max(1, int(math.Round(float64(v)*scale)))
			}
			return max(2, 2*int(math.Round(float64(v)*scale/2)))
		}
		size = image.Pt(dim(size.X), dim(size.Y))
	}
	return size, fps
}
