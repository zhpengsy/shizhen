package testkit

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func Snapshot(t *testing.T, name string, img image.Image) {
	t.Helper()
	if path := os.Getenv("SHIZHEN_PREVIEWS"); path != "" {
		f, err := os.Create(filepath.Join(path, "native-"+name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err = png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}
}

func Pattern(w, h int) *image.RGBA {
	src := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.SetRGBA(x, y, color.RGBA{R: uint8(80 + x%155), G: uint8(90 + y%150), B: uint8((x + y) % 256), A: 255})
		}
	}
	return src
}
