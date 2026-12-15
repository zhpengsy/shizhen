package main

import (
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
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
		d, err := openGIF(b.Context(), path)
		if err != nil {
			b.Fatal(err)
		}
		if _, err = d.Next(); err != nil {
			b.Fatal(err)
		}
		d.Close()
	}
}

func BenchmarkRecentFiles(b *testing.B) {
	dir := b.TempDir()
	s := &Studio{cfg: testConfig(dir)}
	for i := range 1500 {
		name := fmt.Sprintf("拾帧_20261215_%06d_000.png", i)
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0600); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		list, err := s.Recent()
		if err != nil || len(list) != 40 {
			b.Fatal(len(list), err)
		}
	}
}

func BenchmarkSmallAnnotation(b *testing.B) {
	r := image.Rect(0, 0, 1920, 1080)
	out := image.NewRGBA(r)
	m := &mark{kind: "box", from: image.Pt(65, 140), to: image.Pt(305, 200), width: 4, color: colors[0]}
	b.ReportAllocs()
	for b.Loop() {
		paintInk(out, []*mark{m}, r)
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
			strips = append(strips, ui.NewBitmap(rgbaView(img, r)))
		}
	}
}
