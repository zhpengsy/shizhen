package capture

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func decodeAnimation(t *testing.T, r io.Reader, size image.Point) *gif.GIF {
	t.Helper()
	anim, err := gif.DecodeAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if anim.LoopCount != 0 || anim.Config.Width != size.X || anim.Config.Height != size.Y {
		t.Fatalf("unexpected loop count or dimensions: %d %dx%d", anim.LoopCount, anim.Config.Width, anim.Config.Height)
	}
	return anim
}

func TestGIFDeltaAndTiming(t *testing.T) {
	var buf bytes.Buffer
	size := image.Pt(320, 180)
	sink := newGIFSink(&buf, size)
	raw := make([]byte, 4*size.X*size.Y)
	frame := func(ms int64) {
		t.Helper()
		if err := sink.frame(raw, ms*ticksPerSecond/1000, 0); err != nil {
			t.Fatal(err)
		}
	}
	set := func(x, y int, b, g, r byte) {
		copy(raw[4*(size.X*y+x):], []byte{b, g, r, 0})
	}
	frame(0)
	raw[3] = 125 // unused DIB byte
	frame(100)
	set(17, 26, 0, 0, 255)
	set(54, 49, 255, 0, 0)
	frame(300)
	if buf.Len() == 0 {
		t.Fatal("frames buffered until stop")
	}
	frame(400)
	set(17, 26, 0, 0, 0)
	frame(500)
	if err := sink.finish(6 * ticksPerSecond / 10); err != nil {
		t.Fatal(err)
	}
	anim := decodeAnimation(t, &buf, size)
	if len(anim.Image) != 3 || anim.Delay[0] != 30 || anim.Delay[1] != 20 || anim.Delay[2] != 10 {
		t.Fatalf("unexpected delays: %v", anim.Delay)
	}
	if anim.Image[0].Bounds() != (image.Rectangle{Max: size}) || anim.Image[1].Bounds() != image.Rect(17, 26, 55, 50) ||
		anim.Image[2].Bounds() != image.Rect(17, 26, 18, 27) || anim.Disposal[1] != gif.DisposalNone {
		t.Fatal("invalid delta frames")
	}
	pixel := func(i, x, y int) color.Color {
		return color.RGBAModel.Convert(anim.Image[i].At(x, y))
	}
	if pixel(1, 17, 26) != (color.RGBA{255, 0, 0, 255}) || pixel(1, 54, 49) != (color.RGBA{0, 0, 255, 255}) ||
		pixel(1, 25, 30) != (color.RGBA{}) || pixel(2, 17, 26) != (color.RGBA{0, 0, 0, 255}) {
		t.Fatal("wrong color, transparency, or clearing")
	}
}

func TestGIFFractionalCadence(t *testing.T) {
	var buf bytes.Buffer
	size := image.Pt(160, 90)
	sink := newGIFSink(&buf, size)
	raw := make([]byte, size.X*size.Y*4)
	for i := range 15 {
		for p := 0; p < len(raw); p += 4 {
			raw[p], raw[p+1], raw[p+2] = byte(p/4+i*19), byte(p/64+i*7), byte(p/640+i*5)
		}
		if err := sink.frame(raw, int64(i)*ticksPerSecond/15, 0); err != nil {
			t.Fatal(err)
		}
	}
	if err := sink.finish(ticksPerSecond); err != nil {
		t.Fatal(err)
	}
	anim := decodeAnimation(t, &buf, size)
	sum := 0
	for _, d := range anim.Delay {
		sum += d
	}
	if len(anim.Image) != 15 || sum != 100 {
		t.Fatalf("cadence %v", anim.Delay)
	}
}

type failedGIFWriter struct{}

func (failedGIFWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestGIFStaticAndWriteFailure(t *testing.T) {
	size := image.Pt(64, 64)
	raw := make([]byte, 64*64*4)
	var buf bytes.Buffer
	sink := newGIFSink(&buf, size)
	if err := sink.frame(raw, 0, 0); err != nil {
		t.Fatal(err)
	}
	if err := sink.finish(700 * ticksPerSecond); err != nil {
		t.Fatal(err)
	}
	anim := decodeAnimation(t, &buf, size)
	if len(anim.Delay) != 2 || anim.Delay[0]+anim.Delay[1] != 70000 {
		t.Fatal(anim.Delay)
	}
	sink = newGIFSink(failedGIFWriter{}, size)
	if err := sink.frame(raw, 0, 0); err != nil {
		t.Fatal(err)
	}
	if err := sink.finish(1); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("write error lost: %v", err)
	}
}

// Exercise the shared recording clock with synthetic BGRA frames. No desktop,
// microphone, speakers or external programs are required.
func TestGIFRecording(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	toggle := make(chan struct{}, 1)
	opts := Options{Rect: image.Rect(-90, 10, 70, 100), Path: filepath.Join(t.TempDir(), "测试.gif"), FPS: 10, Format: "gif", Audio: "mic"}
	raw := make([]byte, opts.Rect.Dx()*opts.Rect.Dy()*4)
	var states []Progress
	frames := 0
	warning, err := recordFrames(ctx, opts, toggle, func(p Progress) {
		states = append(states, p)
		switch len(states) {
		case 1:
			toggle <- struct{}{}
		case 2:
			time.AfterFunc(350*time.Millisecond, func() { toggle <- struct{}{} })
		}
	}, nil, func() ([]byte, error) {
		frames++
		raw[0] = byte(frames * 70)
		if frames == 3 {
			cancel()
		}
		return raw, nil
	})
	if err != nil || warning != "" || len(states) < 3 || !states[1].Paused || states[2].Paused || states[1].Elapsed != states[2].Elapsed {
		t.Fatalf("recording progress: %v %s %v", states, warning, err)
	}
	f, err := os.Open(opts.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	anim := decodeAnimation(t, f, opts.Rect.Size())
	if len(anim.Image) != 3 || anim.Delay[0] > 30 {
		t.Fatalf("pause leaked into output: %v", anim.Delay)
	}
}
