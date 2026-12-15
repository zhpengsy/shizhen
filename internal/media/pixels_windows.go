package media

import (
	"image"
	"image/draw"
)

func CopyCrop(src image.Image, area image.Rectangle) *image.RGBA {
	dst := image.NewRGBA(image.Rectangle{Max: area.Size()})
	draw.Draw(dst, dst.Bounds(), src, area.Min, draw.Src)
	return dst
}

// MyGo can wrap a tightly packed, zero-origin RGBA directly. Rebase
// full-width strips without copying any pixels. For display only, never
// draw annotations into a view of the source.
func RGBAView(src image.Image, r image.Rectangle) *image.RGBA {
	if img, ok := src.(*image.RGBA); ok && r.In(img.Rect) && img.Stride == r.Dx()*4 {
		start := img.PixOffset(r.Min.X, r.Min.Y)
		end := start + img.Stride*r.Dy()
		return &image.RGBA{Pix: img.Pix[start:end:end], Stride: img.Stride, Rect: image.Rectangle{Max: r.Size()}}
	}
	return CopyCrop(src, r)
}
