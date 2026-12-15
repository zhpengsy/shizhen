package desktop

import (
	"image"

	"github.com/egoist/mygo"
)

// Avoid covering the recording or its outline when there is space. The
// controller uses MyGo display coordinates, while the movie uses pixels.
func ControllerBounds(d mygo.Display, screen, video image.Rectangle) mygo.Rectangle {
	return FloatingBounds(d, screen, video, 258, 54)
}

func FloatingBounds(d mygo.Display, screen, video image.Rectangle, width, height int) mygo.Rectangle {
	work := d.WorkArea
	center := work.X + (work.Width-width)/2
	pos := mygo.Rectangle{X: center, Y: work.Y + 22, Width: width, Height: height}
	if video.Empty() || screen.In(video) {
		return pos
	}
	toPixels := func(x, y int) image.Point {
		return screen.Min.Add(image.Pt((x-d.Bounds.X)*screen.Dx()/d.Bounds.Width,
			(y-d.Bounds.Y)*screen.Dy()/d.Bounds.Height))
	}
	// A nearly maximized capture can leave just enough room for the bar
	// beside the taskbar. Try a tighter margin before covering the image.
	best := 1.0
	for _, margin := range []image.Point{{X: 12, Y: 22}, {X: 4, Y: 4}} {
		top, bottom := work.Y+margin.Y, work.Y+work.Height-height-margin.Y
		left, right := work.X+margin.X, work.X+work.Width-width-margin.X
		for _, point := range []image.Point{
			image.Pt(center, top), image.Pt(center, bottom),
			image.Pt(left, top), image.Pt(right, top),
			image.Pt(left, bottom), image.Pt(right, bottom),
		} {
			box := image.Rectangle{Min: toPixels(point.X, point.Y), Max: toPixels(point.X+width, point.Y+height)}
			if !box.Inset(-8).Overlaps(video) {
				pos.X, pos.Y = point.X, point.Y
				return pos
			}
			overlap := box.Intersect(video)
			fraction := float64(overlap.Dx()*overlap.Dy()) / float64(max(1, box.Dx()*box.Dy()))
			if fraction < best {
				best, pos.X, pos.Y = fraction, point.X, point.Y
			}
		}
	}
	return pos
}
