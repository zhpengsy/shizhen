package testkit

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"os"
	"path/filepath"
	"testing"

	"jietuluping/internal/media"
)

// SaveGIF creates a two-frame gallery fixture in a test directory.
func SaveGIF(t *testing.T, dir string) string {
	t.Helper()
	colors := color.Palette{color.Black, color.White}
	r := image.Rect(0, 0, 120, 80)
	first, second := image.NewPaletted(r, colors), image.NewPaletted(r, colors)
	draw.Draw(second, r, image.White, image.Point{}, draw.Src)
	var data bytes.Buffer
	if err := gif.EncodeAll(&data, &gif.GIF{Image: []*image.Paletted{first, second}, Delay: []int{10, 10}}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, ".shizhen-test.gif")
	if err := os.WriteFile(path, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	name, err := media.Publish(path, "gif")
	if err != nil {
		t.Fatal(err)
	}
	return name
}
