package movie

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui/video"

	"jietuluping/internal/capture"
	edit "jietuluping/internal/editor"
	"jietuluping/internal/media"
)

func testMovie(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("SHIZHEN_TEST_DIR")
	if dir == "" {
		t.Skip("set SHIZHEN_TEST_DIR to the synthetic Media Foundation fixture directory")
	}
	src := filepath.Join(dir, "pattern.mp4")
	if _, err := os.Stat(src); err != nil {
		t.Fatal(err)
	}
	return src
}

// Decode the test tone without opening an output device.
func toneLevel(t *testing.T, data []byte, fromMS, toMS int) float64 {
	t.Helper()
	d, _, err := audio.NewDecoder(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if closer, ok := d.(io.Closer); ok {
		defer closer.Close()
	}
	n := d.SampleRate() * d.Channels()
	buf := make([]float32, n*toMS/1000)
	for read := 0; read < len(buf); {
		got, err := d.Read(buf[read:])
		read += got
		if err != nil && read < len(buf) || got == 0 {
			t.Fatalf("decoding tone after %d samples: %v", read, err)
		}
	}
	window := buf[n*fromMS/1000:]
	var sum float64
	for _, v := range window {
		sum += float64(v * v)
	}
	return math.Sqrt(sum / float64(len(window)))
}

func TestMovieRender(t *testing.T) {
	exportMovie := func(ctx context.Context, dir string, track edit.Track) (string, error) {
		return exportMovie(ctx, dir, edit.Project{Clips: track}, capture.RenderOptions{})
	}
	path := testMovie(t)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	other := filepath.Join(dir, "原始 录屏.mp4")
	if err = os.WriteFile(other, data, 0600); err != nil {
		t.Fatal(err)
	}
	clip, err := readClip(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("input %+v", clip)
	a, b := clip, clip
	a.In, a.Out, a.Volume = 500*time.Millisecond, 900*time.Millisecond, 0
	b.Path, b.Out, b.Volume = other, 350*time.Millisecond, 60
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	out, err := exportMovie(ctx, dir, edit.Track{a, b})
	if err != nil {
		t.Fatal(err)
	}
	result, err := readClip(out)
	t.Logf("export %+v", result)
	if err != nil || !media.IsCaptureName(filepath.Base(out)) || result.Duration < 680*time.Millisecond || result.Duration > 850*time.Millisecond || result.Width != a.Width || result.Height != a.Height {
		t.Fatalf("output %+v %v", result, err)
	}
	after, err := os.ReadFile(other)
	if err != nil || !bytes.Equal(data, after) {
		t.Fatal("source modified", err)
	}
	raw, err := os.ReadFile(out)
	if err != nil || !bytes.Contains(raw, []byte("mp4a")) || !bytes.Contains(raw, []byte("avc1")) {
		t.Fatal("missing AAC or H.264", err)
	}
	silent := toneLevel(t, raw, 90, 280)
	volume := toneLevel(t, raw, 545, 685) / toneLevel(t, data, 140, 280)
	t.Logf("silent RMS %.5f, volume %.3f", silent, volume)
	if silent > .005 || math.Abs(volume-.6) > .12 {
		t.Fatal("unexpected clip volume")
	}
	r, err := video.NewReader(out, video.ReaderOptions{MaxWidth: 64})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	first, _, err := r.Frame(100 * time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := r.Frame(500 * time.Millisecond)
	if err != nil || int(first.Planes[0][12]) <= int(second.Planes[0][12])+12 {
		t.Fatalf("cuts out of order %v", err)
	}
	cancel()
	if _, err := exportMovie(ctx, dir, edit.Track{a}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	timer := time.AfterFunc(180*time.Millisecond, stop)
	defer timer.Stop()
	if _, err := exportMovie(ctx, dir, edit.Track{clip, clip, clip}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel during render: %v", err)
	}
	b.Path = filepath.Join(dir, "missing.mp4")
	if _, err := exportMovie(t.Context(), dir, edit.Track{a, b}); err == nil {
		t.Fatal("missing source was accepted")
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 2 {
		t.Fatalf("partial files left %v %v", files, err)
	}
}
