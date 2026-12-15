package widget

import (
	"image"

	"github.com/egoist/mygo/ui"

	"jietuluping/internal/media"
)

func DrawImageTiles(p *ui.Painter, src image.Image, tiles map[image.Point]*ui.Bitmap, visible image.Rectangle, project func(image.Rectangle) ui.Rect) {
	// Do not hand a 32k-tall bitmap to the GPU. Normal screens are one
	// texture; tall images are uploaded only as they enter the viewport.
	bounds := src.Bounds()
	dim := 4096
	if bounds.Dx() <= 8192 && bounds.Dy() <= 8192 {
		dim = 8192
	}
	for y := visible.Min.Y / dim * dim; y < visible.Max.Y; y += dim {
		for x := visible.Min.X / dim * dim; x < visible.Max.X; x += dim {
			pos := image.Pt(x, y)
			r := image.Rect(x, y, x+dim, y+dim).Intersect(bounds)
			if tiles[pos] == nil {
				tiles[pos] = ui.NewBitmap(media.RGBAView(src, r)).Pixelated()
			}
			p.Image(tiles[pos], project(r), ui.FillBox)
		}
	}
}
