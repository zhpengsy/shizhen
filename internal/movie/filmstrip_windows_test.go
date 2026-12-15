package movie

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestFilmstripInput(t *testing.T) {
	dir := t.TempDir()
	for _, request := range []thumbnailRequest{
		{"relative.mp4", 0},
		{filepath.Join(dir, "file.png"), 0},
		{filepath.Join(dir, "file.mp4"), -1},
	} {
		var input, output bytes.Buffer
		if err := json.NewEncoder(&input).Encode(request); err != nil {
			t.Fatal(err)
		}
		WriteFilmstrip(json.NewDecoder(&input), json.NewEncoder(&output))
		if output.Len() != 0 {
			t.Fatalf("accepted invalid request %+v", request)
		}
	}
}

func TestFilmstripFrames(t *testing.T) {
	src := testMovie(t)
	p, err := startFilmstrip(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := p.finish(); err != nil {
			t.Error("decoder did not exit cleanly", err)
		}
	}()
	var ref thumbnailReader
	defer ref.close()
	if img, err := p.frame(thumbnailRequest{filepath.Join(t.TempDir(), "missing.mp4"), 0}); err != nil || img != nil {
		t.Fatal("missing file should return an empty thumbnail", err)
	}
	for _, at := range []time.Duration{0, 600 * time.Millisecond, 250 * time.Millisecond} {
		q := thumbnailRequest{src, at}
		img, err := p.frame(q)
		if err != nil || img == nil || !reflect.DeepEqual(img, ref.frame(q)) {
			t.Fatalf("thumbnail at %v differs from the original decoder: %v", at, err)
		}
	}
}

func TestFilmstripCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	p, err := startFilmstrip(ctx)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	done := make(chan struct{})
	go func() {
		_ = p.cmd.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		p.input.Close()
		t.Fatal("decoder remained running after editor cancellation")
	}
}
