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
}

// This test uses a synthetic color pattern and sine tone, not a microphone.
func TestMediaFoundation(t *testing.T) {
	if os.Getenv("SHIZHEN_MEDIA_TEST") == "" {
		t.Skip("set SHIZHEN_MEDIA_TEST=1 for the real Windows encoder")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := startupMF(); err != nil {
		t.Fatal(err)
	}
	defer shutdownMF()
	path := filepath.Join(t.TempDir(), "彩色测试.mp4")
	if d := os.Getenv("SHIZHEN_TEST_DIR"); d != "" {
		path = filepath.Join(d, "pattern.mp4")
	}
	const w, h, fps = 640, 360, 24
	s := mfSink{spec: videoSpec{path: path, w: w, h: h, fps: fps, sound: true}}
	defer free(&s.writer)
	if err := s.open(true); err != nil {
		t.Fatal(err)
	}
	tone, err := audiocapture.Open(audiocapture.Options{
		Backend: audiocapture.NewToneBackend(440, 0.4, audiocapture.PresetStudio, sampleRate, false),
		Format:  audiocapture.PresetStudio,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer tone.Close()
	if err = tone.Start(); err != nil {
		t.Fatal(err)
	}
	pixels := make([]byte, w*h*4)
	var from int64
	for i := range fps {
		for p := 0; p < len(pixels); p += 4 {
			if p < len(pixels)/2 {
				pixels[p+2] = 255
			} else {
				pixels[p] = 255
			}
			pixels[p+1] = byte(i * 5)
		}
		if err = s.frame(pixels, int64(i)*ticksPerSecond/fps, ticksPerSecond/fps); err != nil {
			t.Fatal(err)
		}
		from, err = s.soundTo(tone, from, int64(i+1)*sampleRate/fps)
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := s.finish(); err != nil {
		t.Fatal(err)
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
