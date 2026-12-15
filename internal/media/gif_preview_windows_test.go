package media

import (
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"testing"
)

// Measure opening a clip, including the first frame that ui.NewVideoPlayer
// needs. The same full-frame palette is reused so fixture setup stays small.
func BenchmarkGIFPreview(b *testing.B) {
	path := filepath.Join(b.TempDir(), "movie.gif")
	g := new(gif.GIF)
	frame := image.NewPaletted(image.Rect(0, 0, 1280, 720), color.Palette{color.Black, color.White})
	for range 60 {
		g.Image = append(g.Image, frame)
		g.Delay = append(g.Delay, 10)
	}
	f, err := os.Create(path)
	if err != nil {
		b.Fatal(err)
	}
	if err = gif.EncodeAll(f, g); err != nil {
		b.Fatal(err)
	}
	if err = f.Close(); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		d, err := OpenGIF(b.Context(), path)
		if err != nil {
			b.Fatal(err)
		}
		if _, err = d.Next(); err != nil {
			b.Fatal(err)
		}
		d.Close()
	}
}
