package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSelectionBounds(t *testing.T) {
	j := &job{ctx: context.Background(), picker: 4, size: image.Pt(1920, 1080), layout: captureLayout{bounds: image.Rect(-1920, 0, 0, 1080)}, selection: make(chan selection, 1), kind: "video"}
	s := &Studio{job: j}
	for _, r := range [][4]int{{0, 0, 0, 0}, {-1, 0, 640, 480}, {1700, 800, 640, 480}, {3, 3, 7, 9}, {1 << 62, 0, 50, 50}} {
		if s.Submit(Choice{Picker: 4, Action: "record", X: r[0], Y: r[1], W: r[2], H: r[3]}) == nil {
			t.Fatalf("invalid region accepted %v", r)
		}
	}
	c := Choice{Picker: 4, Action: "record", X: 20, Y: 40, W: 641, H: 481}
	if err := s.Submit(c); err != nil {
		t.Fatal(err)
	}
	if r := j.liveRect((<-j.selection).rect); r != image.Rect(-1900, 40, -1260, 520) {
		t.Fatal(r)
	}
	if s.Submit(c) == nil {
		t.Fatal("duplicate selection accepted")
	}
}

func TestEditSavedImage(t *testing.T) {
	dir := t.TempDir()
	opts := Options{Format: "png"}
	src := image.NewRGBA(image.Rect(0, 0, 120, 80))
	draw.Draw(src, src.Bounds(), image.Black, image.Point{}, draw.Src)
	src.Set(43, 24, color.White)
	src.Set(44, 24, color.White)
	original, err := saveScreenshot(dir, src, opts, false)
	if err != nil {
		t.Fatal(err)
	}
	j := &job{ctx: context.Background(), picker: 2, kind: "shot", source: original.Name, selection: make(chan selection, 1), size: src.Bounds().Size()}
	s := &Studio{cfg: config{Folder: dir}, job: j}
	img, err := s.readImage(original.Name)
	if err != nil {
		t.Fatal(err)
	}
	mark := copyCrop(img, image.Rect(40, 20, 100, 60))
	red := color.RGBA{R: 255, A: 255}
	mark.Set(3, 4, red)
	c := Choice{Picker: 1, X: 40, Y: 20, W: 60, H: 40, Edited: mark, Action: "finish"}
	if s.Submit(c) == nil {
		t.Fatal("stale editor accepted")
	}
	c.Picker = 2
	c.W = 61
	if s.Submit(c) == nil {
		t.Fatal("incorrectly sized overlay accepted")
	}
	c.W = 60
	if err := s.Submit(c); err != nil {
		t.Fatal(err)
	}
	p := <-j.selection
	if p.crop(img) != mark {
		t.Fatal("copied an already composited crop")
	}
	edited, err := saveScreenshot(dir, p.crop(img), opts, true)
	if err != nil {
		t.Fatal(err)
	}
	if edited.Name == original.Name {
		t.Fatal("original replaced")
	}
	copy, err := s.readImage(edited.Name)
	if err != nil {
		t.Fatal(err)
	}
	if copy.Bounds().Size() != image.Pt(60, 40) || copy.At(3, 4) != red || copy.At(4, 4) != src.At(44, 24) {
		t.Errorf("bad composite: %v %v %v", copy.Bounds(), copy.At(3, 4), copy.At(4, 4))
	}
	old, err := s.readImage(original.Name)
	if err != nil || old.At(43, 24) != src.At(43, 24) {
		t.Fatal("original changed", err)
	}
}

func TestPublishAndPreview(t *testing.T) {
	dir := t.TempDir()
	s := &Studio{cfg: config{Folder: dir}}
	still := image.NewRGBA(image.Rect(0, 0, 51, 33))
	still.Set(5, 4, color.White)
	for _, ext := range []string{"png", "jpg"} {
		var buf bytes.Buffer
		if err := encodeImage(&buf, still.SubImage(image.Rect(2, 1, 46, 30)), ext); err != nil {
			t.Fatal(err)
		}
		decoded, kind, err := image.Decode(bytes.NewReader(buf.Bytes()))
		if err != nil || decoded.Bounds().Size() != image.Pt(44, 29) || (kind != "jpeg" && kind != "png") {
			t.Fatal("bad crop", err)
		}
		f := filepath.Join(dir, "write.tmp")
		if err := os.WriteFile(f, buf.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		name, err := publish(f, ext)
		if err != nil {
			t.Fatal(err)
		}
		thumb, err := thumbnail(t.Context(), filepath.Join(dir, name))
		if err != nil || thumb.Bounds().Size() != decoded.Bounds().Size() {
			t.Fatal("bad thumbnail", err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "private.png"), []byte("not ours"), 0600); err != nil {
		t.Fatal(err)
	}
	list, err := s.Recent()
	if err != nil || len(list) != 2 {
		t.Fatal(list, err)
	}
	for _, name := range []string{"../" + list[0].Name, "private.png", list[0].Name + ".exe", `..\secrets.txt`} {
		if _, err := s.file(name); err == nil {
			t.Fatalf("unexpected access to %q", name)
		}
	}

}

func TestScreenshotDestinations(t *testing.T) {
	dir := t.TempDir()
	unwritable := filepath.Join(dir, "file-not-directory")
	if err := os.WriteFile(unwritable, nil, 0600); err != nil {
		t.Fatal(err)
	}
	src := pattern(54, 37).SubImage(image.Rect(7, 4, 39, 21))
	busy := errors.New("busy")
	for _, format := range []string{"png", "jpg"} {
		opts := Options{Format: format, Copy: true}
		var data []byte
		send := func(b []byte) error {
			data = b
			return nil
		}
		out, err := outputScreenshot(unwritable, src, opts, false, send)
		if err != nil || out.Name != "" || !strings.Contains(out.Warning, "已复制") {
			t.Fatal("missing copy fallback", out, err)
		}
		img, kind, err := image.Decode(bytes.NewReader(data))
		if err != nil || kind != "png" || img.Bounds().Size() != src.Bounds().Size() || img.At(0, 0) != src.At(7, 4) {
			t.Fatal("bad clipboard crop", err)
		}
		fail := func([]byte) error { return busy }
		if _, err := outputScreenshot(unwritable, src, opts, false, fail); !errors.Is(err, busy) {
			t.Fatal("lost clipboard error", err)
		}
		out, err = outputScreenshot(dir, src, opts, false, fail)
		if err != nil || out.Warning == "" || filepath.Ext(out.Name) != "."+format {
			t.Fatal("lost saved file", out, err)
		}
		file, err := os.ReadFile(filepath.Join(dir, out.Name))
		if err != nil || len(file) == 0 || (format == "png" && !bytes.Equal(file, data)) {
			t.Fatal("bad saved file", err)
		}
		opts.Copy, data = false, nil
		if _, err = outputScreenshot(unwritable, src, opts, false, send); err == nil || data != nil {
			t.Fatal("save-only must not touch the clipboard", err)
		}
	}
}

func TestRecentBounded(t *testing.T) {
	dir := t.TempDir()
	name := func(i int) string { return fmt.Sprintf("拾帧_20260101_100000_%03d.png", i) }
	for i := range 267 {
		if err := os.WriteFile(filepath.Join(dir, name((i*83)%267)), []byte{1}, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, name(999)), 0700); err != nil {
		t.Fatal(err)
	}
	items, err := recentFiles(t.Context(), dir)
	if err != nil || len(items) != recentLimit {
		t.Fatal("wrong gallery count", len(items), err)
	}
	for i, item := range items {
		if item.Name != name(266-i) || item.Size != 1 {
			t.Fatal("wrong order or metadata", i, item)
		}
	}
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if _, err := recentFiles(ctx, dir); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled gallery", err)
	}
	if list, err := recentFiles(t.Context(), filepath.Join(dir, "not-created-yet")); err != nil || len(list) > 0 {
		t.Fatal("missing folder", err)
	}
}

func saveTestGIF(t *testing.T, dir string) string {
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
	name, err := publish(path, "gif")
	if err != nil {
		t.Fatal(err)
	}
	return name
}

func TestGIFLibrary(t *testing.T) {
	dir := t.TempDir()
	s := Studio{cfg: config{Folder: dir}}
	name := saveTestGIF(t, dir)
	items, err := s.Recent()
	if err != nil || len(items) != 1 || items[0].Name != name {
		t.Fatal(items, err)
	}
	if _, err := s.readImage(name); s.Edit(name) == nil || err == nil {
		t.Fatal("GIF treated as a still image")
	}
	path, err := s.file(name)
	if err != nil {
		t.Fatal(err)
	}
	poster, err := thumbnail(t.Context(), path)
	if err != nil || poster.Bounds().Size() != image.Pt(120, 80) {
		t.Fatal("bad GIF poster", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil || len(g.Image) != 2 {
		t.Fatal("animation lost", err)
	}
}

func TestRecordingOptions(t *testing.T) {
	j := job{kind: "video", videoRect: image.Rect(-100, 20, 40, 110)}
	o := &j.config.Options
	*o = Options{ShotArea: "region", VideoArea: "full", Audio: "system", VideoCursor: true, FPS: 24, Format: "png"}
	if p := j.recordingOptions(); !o.valid() || p.Format != "mp4" || p.FPS != 24 || p.Audio != "system" {
		t.Fatal("legacy options", p)
	}
	o.VideoFormat = "gif"
	if p := j.recordingOptions(); p.FPS != 10 || p.Audio != "off" || p.Format != "gif" || !p.Cursor || p.Rect != j.videoRect {
		t.Fatal(p)
	}
	for _, fps := range []int{5, 10, 15} {
		o.GIFFPS = fps
		if !o.valid() || j.recordingOptions().FPS != fps || o.Audio != "system" || o.FPS != 24 {
			t.Fatal(o)
		}
	}
	o.GIFFPS = 30
	if o.valid() {
		t.Fatal("invalid GIF rate")
	}
	o.GIFFPS, o.VideoFormat = 10, "../gif"
	if o.valid() {
		t.Fatal("invalid recording format")
	}
}

func TestLegacyScrollPreset(t *testing.T) {
	c := testConfig(t.TempDir())
	c.Options.ShotArea = "scroll"
	c.Options.VideoArea = "full"
	c.Options.Format = "jpg"
	c.Shortcuts = map[string]string{"shot": "Ctrl+Alt+A"}
	if c.Options.valid() {
		t.Fatal("scroll cannot be saved as a screenshot range")
	}
	data, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	var restored config
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	c.Options.ShotArea = "region"
	if !restored.Options.valid() || restored.Options != c.Options || restored.Folder != c.Folder || restored.Shortcuts["shot"] != c.Shortcuts["shot"] {
		t.Fatal("legacy settings lost", restored)
	}
}

func TestPreferences(t *testing.T) {
	dir := t.TempDir()
	c := config{Folder: dir, Options: Options{ShotArea: "region", VideoArea: "full", Audio: "off", FPS: 30, Format: "png"}}
	s := &Studio{settings: filepath.Join(dir, "settings.json"), cfg: c}
	next := c.Options
	next.FPS = 14
	if s.Configure(next) == nil {
		t.Fatal("invalid fps accepted")
	}
	next.FPS = 15
	if err := s.Configure(next); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(s.settings)
	if err != nil {
		t.Fatal(err)
	}
	var saved config
	if err = json.Unmarshal(data, &saved); err != nil || saved.Options != next || saved.Folder != dir {
		t.Fatal(saved, err)
	}
	s.job = &job{}
	if err = s.Configure(c.Options); err == nil {
		t.Fatal("settings changed during capture")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if wait(ctx, 1_000_000_000) != context.Canceled {
		t.Fatal("countdown did not cancel")
	}
}
