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
	visible = visible.Intersect(bounds)
	if visible.Empty() {
		return
	}
	// Full-width strips can share the source pixels. Only split into
	// narrower columns if even one row exceeds the texture width.
	w, h := 8192, 8192
	if media.IsLongImage(bounds.Size()) || bounds.Dy() > h {
		h = 2048
	}
	if bounds.Dx() > w {
		w, h = 4096, 2048
	}
	if bounds.Dy() > h || bounds.Dx() > w {
		// Keep a small margin so crossing a seam back and forth reuses
		// the previous tile. Don't retain every strip visited on a long page.
		keep := visible.Inset(-256)
		for pos := range tiles {
			if !image.Rect(pos.X, pos.Y, pos.X+w, pos.Y+h).Overlaps(keep) {
				delete(tiles, pos)
			}
		}
	}
	for y := visible.Min.Y / h * h; y < visible.Max.Y; y += h {
		for x := visible.Min.X / w * w; x < visible.Max.X; x += w {
			pos := image.Pt(x, y)
			r := image.Rect(x, y, x+w, y+h).Intersect(bounds)
			if tiles[pos] == nil {
				tiles[pos] = ui.NewBitmap(media.RGBAView(src, r)).Pixelated()
			}
			p.Image(tiles[pos], project(r), ui.FillBox)
		}
	}
}
