package movie

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"jietuluping/internal/capture"
	edit "jietuluping/internal/editor"
	"jietuluping/internal/testkit"
)

func TestMosaicFrame(t *testing.T) {
	layers := edit.Layers{{Kind: "mosaic", Rect: image.Rect(10, 4, 26, 18)}}
	c := edit.Clip{Path: "a", Width: 32, Height: 20, FPS: 30, Duration: time.Second, Out: time.Second, Overlays: &layers, Crop: image.Rect(4, 0, 32, 20)}
	p, err := capture.NewCompositor(c, c.View().Size(), nil)
	if err != nil {
		t.Fatal(err)
	}
	yuv := &ui.YUVImage{Width: 32, Height: 20, Format: ui.NV12, FullRange: true, Strides: [3]int{32, 32}, Planes: [3][]byte{make([]byte, 640), bytes.Repeat([]byte{128}, 320)}}
	for i := range yuv.Planes[0] {
		yuv.Planes[0][i] = byte(i % 32 * 6)
	}
	out := image.NewRGBA(image.Rect(0, 0, 28, 20))
	if err = p.Paint(out, yuv); err != nil {
		t.Fatal(err)
	}
	if out.RGBAAt(6, 4) != out.RGBAAt(17, 15) || out.RGBAAt(5, 4).R != 54 || out.RGBAAt(22, 4).R != 156 {
		t.Fatal("mosaic outside requested crop")
	}
}

func TestMovieEffects(t *testing.T) {
	src := testMovie(t)
	c, err := readClip(src)
	if err != nil {
		t.Fatal(err)
	}
	d := t.TempDir()
	icon := filepath.Join(d, "贴纸.png")
	f, err := os.Create(icon)
	if err != nil {
		t.Fatal(err)
	}
	im := image.NewRGBA(image.Rect(0, 0, 32, 32))
	draw.Draw(im, im.Rect, image.NewUniform(color.RGBA{G: 255, A: 255}), image.Point{}, draw.Src)
	if err = png.Encode(f, im); err != nil {
		t.Fatal(err)
	}
	f.Close()
	layers := edit.Layers{{Kind: "text", Rect: image.Rect(60, 110, 298, 164), Value: "拾帧 · 演示"}, {Kind: "image", Rect: image.Rect(32, 20, 84, 72), Value: icon}}
	c.Crop = image.Rect(16, 10, 336, 190)
	c.Overlays = &layers
	c.Speed = 200
	c.Volume = 0
	p := edit.Project{Clips: edit.Track{c}, Music: edit.Music{Path: src, Volume: 35}}
	last := -1
	opts := capture.RenderOptions{Raster: func(l edit.Layer, size image.Point) (*image.RGBA, error) {
		if l.Kind == "text" {
			return renderCaption(l.Value, size), nil
		}
		return rasterLayer(l, size)
	}, Progress: func(n int) { last = n }}
	path, err := exportMovie(t.Context(), d, p, opts)
	if err != nil {
		t.Fatal(err)
	}
	clip, err := readClip(path)
	if err != nil || last != 100 || clip.Width != 320 || clip.Height != 180 || clip.Duration < 480*time.Millisecond || clip.Duration > 600*time.Millisecond {
		t.Fatal(err, clip, last)
	}
	data, _ := os.ReadFile(path)
	in, _ := os.ReadFile(src)
	level := toneLevel(t, data, 115, 355) / toneLevel(t, in, 115, 355)
	if math.Abs(level-.35) > .1 {
		t.Fatal("music level", level)
	}
	opts.GIF = true
	path, err = exportMovie(t.Context(), d, p, opts)
	if err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(path)
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil || len(g.Image) < 3 {
		t.Fatal("gif", err)
	}
	var delay int
	for _, n := range g.Delay {
		delay += n
	}
	if delay < 49 || delay > 54 || g.Config.Width != 320 || g.Config.Height != 180 {
		t.Fatal("GIF duration/size", delay, g.Config)
	}
	first := g.Image[0]
	red, green, _, _ := first.At(40, 30).RGBA()
	if green < 50000 || red > 10000 {
		t.Fatal("missing sticker")
	}
	testkit.Snapshot(t, "movie-output", first)
	t.Logf("MP4 %v, GIF %d cs, music %.2f", clip.Duration, delay, level)
}
