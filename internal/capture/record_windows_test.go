package capture

import (
	"bytes"
	"context"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/audiocapture"
)

func TestVideoRect(t *testing.T) {
	r, err := VideoRect(image.Rect(-505, 0, 0, 731))
	if err != nil || r != image.Rect(-505, 0, -1, 730) {
		t.Fatalf("%v %v", r, err)
	}
	if _, err := VideoRect(image.Rect(0, 0, 35, 300)); err == nil {
		t.Fatal("tiny region accepted")
	}
}

func TestNV12(t *testing.T) {
	src := []byte{0, 0, 0, 0, 255, 255, 255, 0, 0, 0, 255, 0, 255, 0, 0, 0}
	dst := make([]byte, 6)
	bgraToNV12(dst, src, 2, 2)
	if !bytes.Equal(dst[:4], []byte{16, 235, 63, 32}) {
		t.Fatalf("unexpected Y plane %v", dst)
	}
	const w, h = 136, 722
	src = make([]byte, 4*w*h)
	for i := range src {
		src[i] = byte(i ^ (i >> 7))
	}
	dst = make([]byte, 3*w*h/2)
	want := make([]byte, len(dst))
	for row := range h / 2 {
		nv12Rows(want, src, w, h, row)
	}
	bgraToNV12(dst, src, w, h)
	if !bytes.Equal(want, dst) {
		t.Fatal("parallel conversion changed a row")
	}
}

func BenchmarkNV12(b *testing.B) {
	for _, size := range []image.Point{{X: 320, Y: 180}, {X: 1920, Y: 1080}} {
		b.Run(size.String(), func(b *testing.B) {
			n := size.X * size.Y
			src, dst := make([]byte, 4*n), make([]byte, 3*n/2)
			for i := range src {
				src[i] = byte(i)
			}
			b.ReportAllocs()
			for b.Loop() {
				bgraToNV12(dst, src, size.X, size.Y)
			}
		})
	}
}

func BenchmarkDesktopColor(b *testing.B) {
	src := make([]byte, 4480*1600*4)
	dst := make([]byte, len(src))
	for i := range src {
		src[i] = byte(i)
	}
	b.SetBytes(int64(len(src)))
	b.ReportAllocs()
	for b.Loop() {
		bgraToRGBA(dst, src)
	}
}
func TestColorConversion(t *testing.T) {
	src := []byte{12, 45, 67, 255, 99, 41, 30, 0, 240, 20, 81, 147}
	want := []byte{67, 45, 12, 255, 30, 41, 99, 255, 81, 20, 240, 255}
	dst := make([]byte, len(src))
	bgraToRGBA(dst, src)
	bgraToRGBA(src, src)
	if !bytes.Equal(dst, want) || !bytes.Equal(src, want) {
		t.Fatalf("copy %v, in place %v", dst, src)
	}
	// Exercise uneven chunks on both sides of each worker boundary.
	src = make([]byte, (3<<20+5)*4)
	want = make([]byte, len(src))
	for i := 0; i < len(src); i += 4 {
		b, g, r := byte(i), byte(i>>8), byte(i>>16)
		src[i], src[i+1], src[i+2] = b, g, r
		want[i], want[i+1], want[i+2], want[i+3] = r, g, b, 255
	}
	dst = make([]byte, len(src))
	bgraToRGBA(dst, src)
	bgraToRGBA(src, src)
	if !bytes.Equal(dst, want) || !bytes.Equal(src, want) {
		t.Fatal("parallel conversion lost pixels")
	}
}

// This test uses a synthetic color pattern and sine tone, not a microphone.
func TestMediaFoundation(t *testing.T) {
	if os.Getenv("SHIZHEN_MEDIA_TEST") == "" {
		t.Skip("set SHIZHEN_MEDIA_TEST=1 for the real Windows encoder")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	path := filepath.Join(t.TempDir(), "彩色测试.mp4")
	if d := os.Getenv("SHIZHEN_TEST_DIR"); d != "" {
		path = filepath.Join(d, "pattern.mp4")
	}
	const fps = 24
	w, h, frameCount := 640, 360, fps
	// The editor profile measures three seconds of steady playback after
	// loading. Generate a longer clip only for this opt-in test.
	if os.Getenv("SHIZHEN_EDITOR_PROFILE") == "1" {
		w, h, frameCount = 1280, 720, 6*fps
	}
	opts := Options{Rect: image.Rect(0, 0, w, h), Path: path, FPS: fps, Format: "mp4", Audio: "mic"}
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	// Keep the synthetic device live until the recorder stops it.
	tone := audiocapture.NewToneBackend(440, 0.4, audiocapture.PresetStudio, 0, true)
	toggle := make(chan struct{}, 1)
	pixels := make([]byte, w*h*4)
	var states []Progress
	frames := 0
	warning, err := recordFrames(ctx, opts, toggle, func(p Progress) {
		states = append(states, p)
		if p.Paused {
			time.AfterFunc(100*time.Millisecond, func() { toggle <- struct{}{} })
		}
	}, tone, func() ([]byte, error) {
		for p := 0; p < len(pixels); p += 4 {
			if p < len(pixels)/2 {
				pixels[p+2] = 255
			} else {
				pixels[p] = 255
			}
			pixels[p+1] = byte(frames * 5)
		}
		frames++
		switch frames {
		case fps / 2:
			toggle <- struct{}{}
		case frameCount:
			cancel()
		}
		return pixels, nil
	})
	resumed := false
	for i, p := range states {
		if i > 0 && states[i-1].Paused && !p.Paused && p.Elapsed == states[i-1].Elapsed {
			resumed = true
		}
	}
	if err != nil || warning != "" || frames < frameCount || !resumed {
		t.Fatalf("MP4 progress %v, frames %d, warning %q, err %v", states, frames, warning, err)
	}
	checkMP4(t, path, []byte("mp4a"))
}

func checkMP4(t *testing.T, path string, extra []byte) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, atom := range [][]byte{[]byte("ftyp"), []byte("moov"), []byte("mdat"), []byte("avc1"), extra} {
		if !bytes.Contains(data, atom) {
			t.Fatalf("missing %q in %d bytes", atom, len(data))
		}
	}
}

// Requires an interactive desktop. The file is removed by the test framework.
func TestDesktop(t *testing.T) {
	if os.Getenv("SHIZHEN_DESKTOP_TEST") == "" {
		t.Skip("set SHIZHEN_DESKTOP_TEST=1 to exercise screen capture")
	}
	r := image.Rect(0, 0, 320, 180)
	shot, err := Snapshot(r, false)
	if err != nil || shot.Bounds() != r || shot.Pix[3] != 255 {
		t.Fatalf("snapshot %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	toggle := make(chan struct{}, 1)
	path := filepath.Join(t.TempDir(), "录屏.mp4")
	var states []bool
	opts := Options{Rect: r, Path: path, FPS: 15, Audio: "off", Cursor: true}
	warning, err := Record(ctx, opts, toggle, func(p Progress) {
		states = append(states, p.Paused)
		switch len(states) {
		case 1, 2:
			time.AfterFunc(200*time.Millisecond, func() { toggle <- struct{}{} })
		case 3:
			time.AfterFunc(300*time.Millisecond, cancel)
		}
	})
	if err != nil || warning != "" || len(states) < 3 || !states[1] || states[2] {
		t.Fatalf("pause/resume %v %s %v", states, warning, err)
	}
	checkMP4(t, path, nil)
}
