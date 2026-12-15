package ocr

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"testing"

	"jietuluping/internal/testkit"
)

func TestOCRInput(t *testing.T) {
	src := testkit.Pattern(528, 193)
	r := image.Rect(133, 27, 457, 176)
	gray := ocrGray(src.SubImage(r))
	if gray.Rect.Size() != r.Size() || len(gray.Pix) != r.Dx()*r.Dy() {
		t.Fatal("unexpected image dimensions")
	}
	for _, pt := range []image.Point{r.Min, r.Max.Sub(image.Pt(1, 1)), image.Pt(220, 105)} {
		rel := pt.Sub(r.Min)
		if gray.GrayAt(rel.X, rel.Y) != color.GrayModel.Convert(src.At(pt.X, pt.Y)) {
			t.Fatal("incorrect selection origin", pt)
		}
	}
	for _, data := range [][]byte{nil, {255, 255, 255, 255, 8, 0, 0, 0}, {20, 0, 0, 0, 20, 0, 0, 0, 0}} {
		if r := ReadRequest(bytes.NewReader(data)); r.Error == "" || r.Text != "" {
			t.Fatal("invalid OCR input accepted")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Extract(ctx, src); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
