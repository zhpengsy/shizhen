package capture

import (
	"context"
	"errors"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRecordingSpace(t *testing.T) {
	dir := t.TempDir()
	if _, err := availableSpace(dir); err != nil {
		t.Fatal(err)
	}
	opts := Options{Format: "gif", FPS: 15, Path: filepath.Join(dir, "test.gif"), Rect: image.Rect(0, 0, 160, 96)}
	full := func(string) (uint64, error) { return 0, nil }
	if _, err := guardRecording(t.Context(), opts, time.Second, full, func(context.Context) (string, error) {
		t.Fatal("started recording on a full volume")
		return "", nil
	}); !errors.Is(err, errSpace) {
		t.Fatal(err)
	}
	large := opts
	large.Rect = image.Rect(0, 0, 7680, 4320)
	limited := func(string) (uint64, error) { return 40 << 20, nil }
	if _, err := guardRecording(t.Context(), large, time.Second, limited, func(context.Context) (string, error) {
		t.Fatal("large GIF started without space for its last frame")
		return "", nil
	}); !errors.Is(err, errSpace) {
		t.Fatal("missing large GIF limit", err)
	}
	unknown := func(string) (uint64, error) { return 0, os.ErrPermission }
	if _, err := guardRecording(t.Context(), opts, time.Second, unknown, func(context.Context) (string, error) {
		return "", os.ErrClosed
	}); !errors.Is(err, os.ErrClosed) {
		t.Fatal("lost actual writer error", err)
	}
	// Simulate space running out during a pause, when no frame arrives.
	var paused atomic.Bool
	check := func(string) (uint64, error) {
		if paused.Load() {
			return 0, nil
		}
		return 1 << 30, nil
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	var saved bool
	warning, err := guardRecording(ctx, opts, time.Millisecond*5, check, func(run context.Context) (string, error) {
		toggle := make(chan struct{}, 1)
		toggle <- struct{}{}
		return recordFrames(run, opts, toggle, func(p Progress) {
			if p.Paused {
				paused.Store(true)
			}
			saved = p.Saving
		}, nil, func() ([]byte, error) { return make([]byte, 160*96*4), nil })
	})
	if err != nil || !paused.Load() || !saved || !strings.Contains(warning, "空间不足") {
		t.Fatal("expected early save", warning, err)
	}
	f, err := os.Open(opts.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	decodeAnimation(t, f, opts.Rect.Size())
	paused.Store(false)
	warning, err = guardRecording(ctx, opts, 5*time.Millisecond, check, func(run context.Context) (string, error) {
		paused.Store(true)
		<-run.Done()
		return "", os.ErrClosed
	})
	if warning != "" || !errors.Is(err, os.ErrClosed) {
		t.Fatal("early stop hid a failure to finish the file", warning, err)
	}
}

// Start, pause, resume and finalize both real encoders repeatedly, using
// generated pixels and no audio devices, screen access or persistent files.
func TestRecordingCycles(t *testing.T) {
	if os.Getenv("SHIZHEN_MEDIA_TEST") != "1" {
		t.Skip("requires Windows Media Foundation")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	dir := t.TempDir()
	opts := Options{Rect: image.Rect(-320, 0, 0, 180), FPS: 15, Audio: "off"}
	src := make([]byte, 320*180*4)
	for i := range 20 {
		opts.Format = []string{"mp4", "gif"}[i%2]
		opts.Path = filepath.Join(dir, "cycle."+opts.Format)
		ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
		toggle := make(chan struct{}, 1)
		frames, stage := 0, 0
		warn, err := recordFrames(ctx, opts, toggle, func(p Progress) {
			switch {
			case stage == 0 && !p.Paused, stage == 1 && p.Paused:
				stage++
				toggle <- struct{}{}
			case stage == 2 && !p.Paused:
				stage++
			case stage == 3 && p.Saving:
				stage++
			}
		}, nil, func() ([]byte, error) {
			frames++
			src[0] += 80
			if frames == 3 {
				cancel()
			}
			return src, nil
		})
		cancel()
		if err != nil || warn != "" || stage != 4 || frames != 3 {
			t.Fatalf("cycle %d stage %d frames %d: %v %s", i, stage, frames, err, warn)
		}
		if opts.Format == "mp4" {
			checkMP4(t, opts.Path, nil)
		} else {
			f, err := os.Open(opts.Path)
			if err != nil {
				t.Fatal(err)
			}
			decodeAnimation(t, f, opts.Rect.Size())
			f.Close()
		}
		if err := os.Remove(opts.Path); err != nil {
			t.Fatal("encoder retained a file handle", err)
		}
	}
}
