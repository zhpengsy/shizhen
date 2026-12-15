package media_test

import (
	"bytes"
	"image"
	"testing"

	"github.com/egoist/mygo/ui"

	"jietuluping/internal/media"
	"jietuluping/internal/testkit"
)

func TestStripViews(t *testing.T) {
	img := testkit.Pattern(101, 6179)
	for y := 0; y < img.Rect.Dy(); y += 2048 {
		r := image.Rect(0, y, img.Rect.Dx(), min(y+2048, img.Rect.Dy()))
		part := media.RGBAView(img, r)
		if part.Rect.Min != (image.Point{}) || part.Rect.Size() != r.Size() ||
			&part.Pix[0] != &img.Pix[img.PixOffset(0, y)] || len(part.Pix) != r.Dy()*img.Stride ||
			!bytes.Equal(part.Pix, media.CopyCrop(img, r).Pix) {
			t.Fatal("incorrect strip mapping", r)
		}
	}
	r := image.Rect(7, 40, 53, 240)
	if part := media.RGBAView(img, r); part.Stride != 4*r.Dx() || !bytes.Equal(part.Pix, media.CopyCrop(img, r).Pix) {
		t.Fatal("incorrect packed tile")
	}
}

func BenchmarkLongPreviewStrips(b *testing.B) {
	img := image.NewRGBA(image.Rect(0, 0, 1200, 20000))
	var strips []*ui.Bitmap
	b.ReportAllocs()
	for b.Loop() {
		strips = strips[:0]
		for y := 0; y < img.Rect.Dy(); y += 2048 {
			r := image.Rect(0, y, img.Rect.Dx(), min(img.Rect.Dy(), y+2048))
			strips = append(strips, ui.NewBitmap(media.RGBAView(img, r)))
		}
	}
}
