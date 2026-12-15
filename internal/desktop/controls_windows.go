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
	top, bottom := work.Y+22, work.Y+work.Height-height-22
	pos := mygo.Rectangle{X: center, Y: top, Width: width, Height: height}
	if video.Empty() {
		return pos
	}
	toPixels := func(x, y int) image.Point {
		return screen.Min.Add(image.Pt((x-d.Bounds.X)*screen.Dx()/d.Bounds.Width,
			(y-d.Bounds.Y)*screen.Dy()/d.Bounds.Height))
	}
	for _, point := range []image.Point{
		image.Pt(center, top), image.Pt(center, bottom),
		image.Pt(work.X+12, top), image.Pt(work.X+work.Width-width-12, top),
		image.Pt(work.X+12, bottom), image.Pt(work.X+work.Width-width-12, bottom),
	} {
		box := image.Rectangle{Min: toPixels(point.X, point.Y), Max: toPixels(point.X+width, point.Y+height)}
		if !box.Inset(-8).Overlaps(video) {
			pos.X, pos.Y = point.X, point.Y
			break
		}
	}
	return pos
}
