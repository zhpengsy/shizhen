package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
	mark := image.NewRGBA(image.Rect(0, 0, 60, 40))
	red := color.RGBA{R: 255, A: 255}
	mark.Set(3, 4, red)
	var buf bytes.Buffer
	if err := encodeImage(&buf, mark, "png"); err != nil {
		t.Fatal(err)
	}
	c := Choice{Picker: 1, X: 40, Y: 20, W: 60, H: 40, Ink: buf.Bytes(), Action: "finish"}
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
	edited, err := saveScreenshot(dir, p.flatten(img), opts, true)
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
		response := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/"+name, nil)
		req.Header.Set("Range", "bytes=2-8")
		s.serve(response, req)
		if response.Code != 206 || !bytes.Equal(response.Body.Bytes(), buf.Bytes()[2:9]) {
			t.Fatal("bad range response", response.Code)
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
	response := httptest.NewRecorder()
	s.serve(response, httptest.NewRequest(http.MethodGet, "/selection", nil))
	if response.Code != 404 {
		t.Fatal("frozen screen still available after capture")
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
	if s.Edit(name) == nil || s.CopyImage(name) == nil {
		t.Fatal("GIF treated as a still image")
	}
	for query, kind := range map[string]string{"": "gif", "?poster=1": "png"} {
		w := httptest.NewRecorder()
		s.serve(w, httptest.NewRequest(http.MethodGet, "/"+name+query, nil))
		if w.Code != 200 || w.Header().Get("Content-Type") != "image/"+kind {
			t.Fatal(w.Code, w.Header())
		}
		if kind == "gif" {
			g, err := gif.DecodeAll(w.Body)
			if err != nil || len(g.Image) != 2 {
				t.Fatal("animation lost", err)
			}
		} else if _, format, err := image.Decode(w.Body); err != nil || format != "png" {
			t.Fatal("bad GIF poster", err)
		}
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
