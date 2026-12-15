package capture

import (
	"bytes"
	"image"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"jietuluping/internal/editor"
)

func moviePattern(w, h int) *ui.YUVImage {
	y, uv := make([]byte, w*h), make([]byte, w*h/2)
	for i := range y {
		y[i] = byte(16 + (i/3)%220)
	}
	for i := range uv {
		uv[i] = byte(16 + (i/17)%224)
	}
	return &ui.YUVImage{Width: w, Height: h, Format: ui.NV12, Matrix: ui.BT709, Strides: [3]int{w, w}, Planes: [3][]byte{y, uv}}
}

// Compare every pixel, including uneven row partitions, padding and crops.
func TestMovieParallelRows(t *testing.T) {
	src := moviePattern(1440, 900)
	c := editor.Clip{Path: "pattern", Width: 1440, Height: 900, FPS: 30, Duration: time.Second, Out: time.Second, Crop: image.Rect(19, 33, 1379, 823)}
	a, b := image.NewRGBA(image.Rect(0, 0, 1251, 787)), image.NewRGBA(image.Rect(0, 0, 1251, 787))
	p, err := NewCompositor(c, a.Rect.Size(), nil)
	if err != nil {
		t.Fatal(err)
	}
	prev := runtime.GOMAXPROCS(1)
	defer runtime.GOMAXPROCS(prev)
	if err = p.Paint(a, src); err != nil {
		t.Fatal(err)
	}
	runtime.GOMAXPROCS(4)
	if err = p.Paint(b, src); err != nil || !bytes.Equal(a.Pix, b.Pix) {
		t.Fatal("mismatched output", err)
	}
}

func BenchmarkMovieComposite1080(b *testing.B) {
	w, h := 1920, 1080
	src := moviePattern(w, h)
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	clip := editor.Clip{Path: "synthetic", Width: w, Height: h, Duration: time.Second, Out: time.Second, FPS: 30}
	p, err := NewCompositor(clip, dst.Rect.Size(), nil)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if err = p.PaintAt(dst, src, Scene{}); err != nil {
			b.Fatal(err)
		}
	}
}
