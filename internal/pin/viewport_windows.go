package pin

import (
	"image"
	"math"

	"jietuluping/internal/widget"
)

// All viewport calculations use physical image pixels. Only the native
// window extends beyond the image, so the outline never covers a pixel.
const Border = 2

func InitialFrame(size image.Point, target, work image.Rectangle) image.Rectangle {
	work = work.Inset(Border)
	// Normal crops line up with the source. Large captures and documents
	// open within the usable area of the display instead of hiding its edges.
	center := target.Min.Add(target.Size().Div(2))
	if target.Empty() {
		center = work.Min.Add(work.Size().Div(2))
	}
	if size.X > work.Dx() || size.Y > work.Dy() {
		scale := min(float64(work.Dx())/float64(size.X), float64(work.Dy())/float64(size.Y))
		size = scaledSize(size, scale*.9)
	}
	origin := center.Sub(size.Div(2))
	return widget.Bounded(image.Rectangle{Min: origin, Max: origin.Add(size)}, work)
}

func scaledSize(size image.Point, scale float64) image.Point {
	return image.Pt(max(1, int(math.Round(float64(size.X)*scale))), max(1, int(math.Round(float64(size.Y)*scale))))
}

// A long image can be larger than a window. Keep the part under the
// pointer stationary when zooming and limit only the window to the screen.
type viewport struct {
	frame   image.Rectangle
	content image.Point
	offset  image.Point
}

func (v viewport) windowRect() image.Rectangle {
	return v.frame.Inset(-Border)
}

func (v *viewport) pan(delta image.Point) {
	next := v.offset.Add(delta)
	v.offset.X = max(0, min(next.X, v.content.X-v.frame.Dx()))
	v.offset.Y = max(0, min(next.Y, v.content.Y-v.frame.Dy()))
}

func (v viewport) zoom(size, anchor image.Point, work image.Rectangle, factor float64) viewport {
	work = work.Inset(Border)
	side := max(size.X, size.Y)
	old := float64(max(v.content.X, v.content.Y)) / float64(side)
	low := min(1., 40./float64(side), float64(work.Dx())/float64(size.X), float64(work.Dy())/float64(size.Y))
	content := scaledSize(size, max(low, min(8., old*factor)))
	win := image.Pt(min(work.Dx(), content.X), min(work.Dy(), content.Y))
	relative := anchor.Sub(v.frame.Min)
	project := func(point, from, to image.Point) image.Point {
		return image.Pt(point.X*to.X/from.X, point.Y*to.Y/from.Y)
	}
	origin := anchor.Sub(project(relative, v.frame.Size(), win))
	next := viewport{frame: widget.Bounded(image.Rectangle{Min: origin, Max: origin.Add(win)}, work), content: content}
	next.pan(project(relative.Add(v.offset), v.content, content).Sub(anchor.Sub(next.frame.Min)))
	return next
}
