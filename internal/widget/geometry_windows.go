package widget

import (
	"image"
	"math"

	"github.com/egoist/mygo/ui"
)

func Round(n float32) int { return int(math.Round(float64(n))) }

func Abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func Clamp(n, low, high float32) float32 { return max(low, min(high, n)) }

func Rect(r image.Rectangle) ui.Rect {
	return Box(float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy()))
}

func Inside(r ui.Rect, x, y float32) bool { return x >= r.X && y >= r.Y && x < r.X+r.W && y < r.Y+r.H }

func Point(x, y float32) ui.Point { return ui.Point{X: x, Y: y} }

func Frame(a, b image.Point) image.Rectangle { return image.Rect(a.X, a.Y, b.X, b.Y) }

func Bounded(r, limit image.Rectangle) image.Rectangle {
	if r.Empty() {
		return image.Rectangle{}
	}
	size := r.Size()
	start := image.Pt(max(limit.Min.X, min(r.Min.X, limit.Max.X-size.X)), max(limit.Min.Y, min(r.Min.Y, limit.Max.Y-size.Y)))
	return image.Rectangle{Min: start, Max: start.Add(size)}.Intersect(limit)
}
