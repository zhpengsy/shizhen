package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
)

var testStudio *Studio

func TestMain(m *testing.M) {
	if runHelper(testCapture) {
		return
	}
	if os.Getenv("SHIZHEN_NATIVE_TEST") != "1" {
		os.Exit(m.Run())
	}
	mygo.App.SetName("拾帧原生测试")
	// A test can close its last hidden window before another one opens.
	// Keep the event loop alive until m.Run returns.
	mygo.App.OnWindowAllClosed(func() {})
	testStudio = &Studio{}
	exit := make(chan int, 1)
	mygo.App.WhenReady(func() { go func() { exit <- m.Run(); mygo.App.Quit() }() })
	if err := mygo.App.Run(); err != nil {
		panic(err)
	}
	os.Exit(<-exit)
}

func testConfig(dir string) config {
	return config{Folder: dir, Options: Options{ShotArea: "region", VideoArea: "region", Format: "png", FPS: 30, Audio: "off", GIFFPS: 10,
		VideoFormat: "mp4", Copy: true, VideoCursor: true, CloseToTray: true}}
}
func snapshotTest(t *testing.T, name string, img image.Image) {
	t.Helper()
	if path := os.Getenv("SHIZHEN_PREVIEWS"); path != "" {
		f, err := os.Create(filepath.Join(path, "native-"+name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err = png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}
}
func testStudioView(t *testing.T) *dashboard {
	dir := t.TempDir()
	s := &Studio{cfg: testConfig(dir), settings: filepath.Join(dir, "settings.json"), keys: map[string]string{"shot": "Ctrl+Alt+S", "video": "Ctrl+Shift+F8", "pause": "Ctrl+Alt+P"}}
	s.desk = newDashboard(s)
	s.desk.page.Set("home")
	return s.desk
}
func TestDashboard(t *testing.T) {
	if len(glyphs) < 30 || landscape() == nil || logo() == nil {
		t.Fatal("missing graphics")
	}
	for name, svg := range vectors() {
		if svg == nil {
			t.Fatal("invalid icon", name)
		}
	}
	d := testStudioView(t)
	v := ui.NewTester(d.view, 824, 578)
	defer v.Close()
	click := func(name string) {
		t.Helper()
		if err := v.Click(name); err != nil {
			t.Fatal(err, v.Texts())
		}
	}
	snapshotTest(t, "home", v.Image())
	click("录屏")
	if d.mode.Peek() != "video" || !v.HasText("声音来源") {
		t.Fatal(v.Texts())
	}
	snapshotTest(t, "mp4", v.Image())
	click("GIF")
	if d.s.config().Options.VideoFormat != "gif" || v.HasText("声音来源") {
		t.Fatal(v.Texts())
	}
	snapshotTest(t, "gif", v.Image())
	v.Resize(680, 510)
	snapshotTest(t, "small", v.Image())
	click("截图")
	click("图片格式")
	v.Key(0, ui.KeyDown)
	v.Key(0, ui.KeyEnter)
	if d.s.config().Options.Format != "jpg" {
		t.Fatal("format dropdown not saved", d.s.config())
	}
	if v.HasText("长截图") || v.HasText("选择长截图区域") || !v.HasText("开始截图") {
		t.Fatal("unexpected screenshot mode", v.Texts())
	}
	click("全屏")
	if d.s.config().Options.ShotArea != "full" {
		t.Fatal("did not save full screen")
	}
	click("框选区域")
	if d.s.config().Options.ShotArea != "region" || !v.HasText("开始截图") {
		t.Fatal("did not restore region selection")
	}
	d.page.Set("settings")
	v.Resize(824, 578)
	snapshotTest(t, "settings", v.Image())
	click("开始或停止录屏")
	v.Key(ui.Ctrl|ui.Alt, ui.KeyF8)
	if d.keyChoice.Peek() != "Ctrl+Alt+F8" {
		t.Fatal("shortcut not captured", d.keyChoice.Peek())
	}
	v.Key(0, ui.KeyEscape)
	if d.s.editingKey.Load() {
		t.Fatal("stale shortcut recorder")
	}
}
func TestControls(t *testing.T) {
	s := &Studio{bar: ui.NewSignal(&ToolState{Stage: "recording", Kind: "video", GIF: true, Seconds: 76})}
	v := ui.NewTester(s.controlView, 258, 54)
	defer v.Close()
	snapshotTest(t, "record", v.Image())
	s.bar.Set(&ToolState{Stage: "recording", Kind: "video", GIF: true, Seconds: 77})
	v.Frame()
	if !v.HasText("00:01:17") {
		t.Fatal("clock stopped", v.Texts())
	}
	s.bar.Set(&ToolState{Stage: "scroll", Width: 1240, Height: 1800, Hint: "在蓝框内向下滚动，或点击自动滚动"})
	v.Resize(454, 60)
	snapshotTest(t, "scroll", v.Image())
	if !v.HasText("自动滚动") {
		t.Fatal(v.Texts())
	}
}
func pattern(w, h int) *image.RGBA {
	src := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.SetRGBA(x, y, color.RGBA{R: uint8(80 + x%155), G: uint8(90 + y%150), B: uint8((x + y) % 256), A: 255})
		}
	}
	return src
}
func button(t *testing.T, v *ui.Tester, e *editor, key string) {
	t.Helper()
	for _, h := range e.targets {
		if h.key == key {
			v.ClickAt(pointF(h.rect.X+h.rect.W/2, h.rect.Y+h.rect.H/2))
			return
		}
	}
	t.Fatal("missing toolbar control", key, e.area, e.tool)
}
func TestNativePicker(t *testing.T) {
	src := pattern(960, 640)
	state := ToolState{Kind: "shot", Picker: 12, Width: 960, Height: 640, Copy: true, Windows: []PickerRect{{80, 55, 680, 370}, {310, 200, 620, 412}}, Cursor: &PickerPoint{X: 92, Y: 90}}
	var choice Choice
	e := newEditor(state, src, func(c Choice) error { choice = c; return nil }, func() { t.Fatal("unexpected cancel") })
	v := ui.NewTester(e.view, 960, 640)
	defer v.Close()
	if e.hover != state.Windows[0].rect() {
		t.Fatal(e.hover)
	}
	v.MoveTo(pointF(770, 410))
	if e.hover != state.Windows[1].rect() {
		t.Fatal("did not track second window", e.hover)
	}
	v.MoveTo(pointF(510, 319))
	if e.hover != state.Windows[0].rect() {
		t.Fatal("stack order", e.hover)
	}
	v.ClickAt(pointF(510, 319))
	if e.area != state.Windows[0].rect() {
		t.Fatal("did not lock", e.area)
	}
	button(t, v, e, "reset")
	v.Drag(pointF(62, 40), pointF(904, 460))
	if e.area != image.Rect(62, 40, 904, 460) {
		t.Fatal("drag selection", e.area)
	}
	button(t, v, e, "pen")
	v.Drag(pointF(115, 110), pointF(250, 140))
	v.Key(0, ui.KeyH)
	v.Drag(pointF(205, 168), pointF(307, 168))
	button(t, v, e, "mosaic")
	v.Drag(pointF(350, 164), pointF(350, 210))
	if len(e.marks) != 2 {
		t.Fatal("empty mosaic entered the undo stack")
	}
	v.Drag(pointF(350, 164), pointF(472, 229))
	button(t, v, e, "brush")
	v.Drag(pointF(490, 230), pointF(605, 312))
	v.MoveTo(pointF(665, 210))
	if !e.hasTip || len(e.marks) != 4 {
		t.Fatalf("brush preview %v marks %d", e.hasTip, len(e.marks))
	}
	snapshotTest(t, "editor", v.Image())
	v.Key(0, ui.KeyV)
	if e.hasTip {
		t.Fatal("brush remained after switching to selection")
	}
	v.Key(0, ui.KeyP)
	if !e.hasTip {
		t.Fatal("keyboard shortcut did not show brush size")
	}
	v.Key(ui.Ctrl, ui.KeyZ)
	if len(e.marks) != 3 {
		t.Fatal("undo")
	}
	v.Key(ui.Ctrl, ui.KeyY)
	v.Key(0, ui.KeyT)
	v.ClickAt(pointF(300, 332))
	v.Type("原生标注")
	v.Key(0, ui.KeyEnter)
	if len(e.marks) != 5 || e.marks[4].text != "原生标注" {
		t.Fatal("text", len(e.marks), e.input.Peek())
	}
	for _, k := range []ui.Key{ui.KeyR, ui.KeyO, ui.KeyA} {
		v.Key(0, k)
		v.Drag(pointF(539, 68), pointF(716, 157))
	}
	v.Key(0, ui.KeyN)
	v.ClickAt(pointF(721, 275))
	v.Key(0, ui.KeyV)
	v.Drag(pointF(721, 275), pointF(701, 256))
	if e.focus != 8 || e.marks[e.focus].shift != image.Pt(-20, -19) {
		t.Fatal("move number", e.focus, len(e.marks))
	}
	v.Key(0, ui.KeyDelete)
	if len(e.marks) != 8 {
		t.Fatal("delete")
	}
	button(t, v, e, "finish")
	if choice.Picker != 12 || choice.Action != "finish" || choice.Edited == nil {
		t.Fatal("no export", choice)
	}
	sel, err := choice.validate("shot", src.Rect.Size())
	if err != nil {
		t.Fatal(err)
	}
	edited := sel.crop(src)
	snapshotTest(t, "export", edited)
	if edited.At(0, 0) != src.At(62, 40) {
		t.Fatal("transparent pixels lost", edited.At(0, 0), src.At(62, 40))
	}
	if edited.At(115-62, 110-40) == src.At(115, 110) {
		t.Fatal("pen missing")
	}
	if edited.At(364-62, 180-40) == src.At(364, 180) {
		t.Fatal("mosaic missing")
	}
	if edited.At(665-62, 210-40) != src.At(665, 210) {
		t.Fatal("cursor exported")
	}
}
func TestDPIAndTaskbar(t *testing.T) {
	src := pattern(1920, 1080)
	e := newEditor(ToolState{Kind: "shot", Full: true, Screens: []PickerScreen{
		{PickerRect{0, 0, 1920, 1080}, PickerRect{0, 0, 1920, 1032}},
	}}, src, nil, nil)
	v := ui.NewTester(e.view, 1280, 720)
	defer v.Close()
	v.SetScale(1.5)
	v.Key(0, ui.KeyR)
	for _, h := range e.targets {
		r := h.rect
		if r.Y+r.H > 688 || r.Y < 0 || r.X < 0 || r.X+r.W > 1280 {
			t.Fatal("toolbar offscreen", h)
		}
	}
	img := v.Image()
	for _, x := range []int{150, 430, 1001, 1411, 1627} {
		if img.At(x, 540) != src.At(x, 540) {
			t.Fatal("resampled pixel", x, img.At(x, 540), src.At(x, 540))
		}
	}
	e.state.Screens = []PickerScreen{{PickerRect{0, 0, 960, 1080}, PickerRect{0, 0, 960, 1040}}, {PickerRect{960, 0, 960, 1080}, PickerRect{960, 0, 960, 1020}}}
	e.area = image.Rect(920, 23, 1888, 1012)
	e.surface.Repaint()
	v.Frame()
	if e.bar.X < 640 || e.bar.Y+e.bar.H > 680 {
		t.Fatal("wrong screen", e.bar)
	}
}
func TestNativeVideoArea(t *testing.T) {
	var choice Choice
	e := newEditor(ToolState{Kind: "video", GIF: true}, pattern(960, 640), func(c Choice) error { choice = c; return nil }, nil)
	v := ui.NewTester(e.view, 960, 640)
	defer v.Close()
	v.Drag(pointF(88, 91), pointF(837, 478))
	if e.area.Size() != image.Pt(748, 386) {
		t.Fatal(e.area)
	}
	button(t, v, e, "width")
	v.Key(ui.Ctrl, ui.KeyA)
	v.Type("99999")
	button(t, v, e, "record")
	if choice.Action != "" || e.input.Peek() == nil || e.notice == "" || e.area.Dx() != 748 {
		t.Fatal("invalid width silently recorded the previous selection", choice, e.notice, e.area)
	}
	v.Key(ui.Ctrl, ui.KeyA)
	v.Type("610")
	v.Key(0, ui.KeyEnter)
	if e.area.Dx() != 610 || e.notice != "" || e.input.Peek() != nil {
		t.Fatal(e.area, e.input.Peek())
	}
	snapshotTest(t, "area", v.Image())
	button(t, v, e, "record")
	if choice.W != 610 || choice.Action != "record" {
		t.Fatal(choice)
	}
}

func TestNativeLong(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 340, 12000))
	draw.Draw(src, src.Rect, image.White, image.Point{}, draw.Src)
	e := newEditor(ToolState{Kind: "shot", Long: true, Full: true}, src, func(c Choice) error { return nil }, nil)
	v := ui.NewTester(e.view, 900, 660)
	defer v.Close()
	v.Scroll(pointF(425, 346), 0, 520)
	if e.offset == 0 {
		t.Fatal("long image cannot scroll")
	}
	var track ui.Rect
	for _, h := range e.targets {
		if h.key == "range" {
			track = h.rect
		}
	}
	if track.H == 0 {
		t.Fatal("no scrollbar")
	}
	thumb := e.scrollThumb(track)
	grip := pointF(thumb.X+5, thumb.Y+thumb.H-3)
	before := e.offset
	v.ClickAt(grip)
	if abs(round(e.offset-before)) > 1 {
		t.Fatal("scrollbar jumped on press", before, e.offset)
	}
	v.Drag(grip, pointF(grip.X, track.Y+track.H-1))
	if e.offset != e.limit {
		t.Fatal("cannot reach last row", e.offset, e.limit)
	}
	button(t, v, e, "fit")
	if !e.fit || e.viewport.H > e.clip.H+1 {
		t.Fatal("long image fit", e.viewport)
	}
	if e.finish("scroll") == nil {
		t.Fatal("repeat stitch")
	}
}

func TestNativeWindow(t *testing.T) {
	if testStudio == nil {
		t.Skip("set SHIZHEN_NATIVE_TEST=1 for a hidden native window")
	}
	s := testStudio
	s.cfg = testConfig(t.TempDir())
	var w *mygo.Window
	mygo.RunOnMain(func() {
		s.desk = newDashboard(s)
		s.desk.page.Set("home")
		w = mygo.NewWindow(mygo.WindowOptions{Width: 824, Height: 578, Hidden: true, SkipTaskbar: true, DisableFocus: true, Frameless: true, Content: ui.View(s.desk.view)})
		s.main = w
	})
	if w.Page() != nil || w.IsVisible() {
		t.Fatal("expected hidden native window")
	}
	raw, err := w.CapturePage()
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	snapshotTest(t, "window", img)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	j := &job{ctx: ctx, stop: cancel, config: s.cfg, kind: "shot", source: "test", screen: monitor{work: image.Rect(0, 0, 960, 640)}, selection: make(chan selection, 1)}
	s.mu.Lock()
	s.job = j
	s.mu.Unlock()
	// This exercises the real create/place/destroy path in a hidden window,
	// using a generated pattern. Never read the desktop or clipboard.
	src := pattern(960, 640)
	start := time.Now()
	var picker *mygo.Window
	mygo.RunOnMain(func() {
		ed := newEditor(ToolState{Full: true, Kind: "shot"}, src, s.Submit, cancel)
		opts := pickerOptions(ed.view)
		opts.DisableFocus = true
		picker = mygo.NewWindow(opts)
		if err := placePicker(picker, j.screen.work); err != nil {
			t.Error(err)
		}
	})
	t.Log("hidden picker creation and positioning", time.Since(start))
	if picker.Page() != nil {
		t.Fatal("picker unexpectedly has a page")
	}
	frameBytes, err := picker.CapturePage()
	if err != nil {
		t.Fatal(err)
	}
	frozen, err := png.Decode(bytes.NewReader(frameBytes))
	if err != nil || frozen.Bounds() != src.Rect {
		t.Fatal("wrong dimensions after native placement", err)
	}
	for _, pt := range []image.Point{{X: 110, Y: 90}, {X: 365, Y: 256}, {X: 931, Y: 536}} {
		if color.RGBAModel.Convert(frozen.At(pt.X, pt.Y)) != src.At(pt.X, pt.Y) {
			t.Fatal("changed source pixel", pt)
		}
	}
	picker.Destroy()
	s.mu.Lock()
	s.job = nil
	s.mu.Unlock()
}

func TestGalleryView(t *testing.T) {
	d := testStudioView(t)
	items := []Item{}
	for i, ext := range []string{"png", "gif", "jpg", "mp4", "jpg", "gif", "png", "mp4", "png"} {
		name := "capture" + string('A'+rune(i)) + "." + ext
		items = append(items, Item{Name: name, Created: 1787761570145, Size: 54832})
		d.posters[name] = ui.NewSignal(ui.NewBitmap(pattern(130, 84)))
	}
	d.items.Set(items)
	v := ui.NewTester(d.view, 824, 578)
	defer v.Close()
	snapshotTest(t, "gallery", v.Image())
	v.Resize(680, 510)
	snapshotTest(t, "recent-small", v.Image())
	d.page.Set("history")
	v.Frame()
	snapshotTest(t, "history", v.Image())
	if !v.HasText("最近 40 个文件") {
		t.Fatal(v.Texts())
	}
	d.file = items[0]
	d.still = pattern(220, 1260)
	d.strips = []*ui.Bitmap{ui.NewBitmap(pattern(220, 700)), ui.NewBitmap(pattern(220, 560))}
	d.page.Set("preview")
	v.Frame()
	snapshotTest(t, "long", v.Image())
	img := v.Image()
	v.Scroll(pointF(355, 220), 0, 360)
	if bytes.Equal(v.Image().Pix, img.Pix) {
		t.Fatal("long preview did not scroll")
	}
	d.closePlayer()
	d.previewFailed = true
	d.revision.Set(d.revision.Peek() + 1)
	v.Frame()
	if v.HasText("正在载入预览…") || !v.HasText("无法预览此文件，请点击下方“打开”使用系统应用查看") || v.HasText("复制") {
		t.Fatal("broken image actions", v.Texts())
	}
}

func TestStripViews(t *testing.T) {
	img := pattern(101, 6179)
	for y := 0; y < img.Rect.Dy(); y += 2048 {
		r := image.Rect(0, y, img.Rect.Dx(), min(y+2048, img.Rect.Dy()))
		part := rgbaView(img, r)
		if part.Rect.Min != (image.Point{}) || part.Rect.Size() != r.Size() ||
			&part.Pix[0] != &img.Pix[img.PixOffset(0, y)] || len(part.Pix) != r.Dy()*img.Stride ||
			!bytes.Equal(part.Pix, copyCrop(img, r).Pix) {
			t.Fatal("incorrect strip mapping", r)
		}
	}
	r := image.Rect(7, 40, 53, 240)
	if part := rgbaView(img, r); part.Stride != 4*r.Dx() || !bytes.Equal(part.Pix, copyCrop(img, r).Pix) {
		t.Fatal("incorrect packed tile")
	}
}

func TestNativeGallery(t *testing.T) {
	if testStudio == nil {
		t.Skip("requires a MyGo event loop")
	}
	dir := t.TempDir()
	s := &Studio{cfg: testConfig(dir), settings: filepath.Join(dir, "settings.json")}
	s.cfg.Options.Copy = false
	still, err := saveScreenshot(dir, pattern(630, 2400), s.cfg.Options, false)
	if err != nil {
		t.Fatal(err)
	}
	gifName := saveTestGIF(t, dir)
	want := 2
	if input := os.Getenv("SHIZHEN_TEST_DIR"); input != "" {
		data, err := os.ReadFile(filepath.Join(input, "pattern.mp4"))
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "拾帧_20231204_120101_222.mp4")
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		want++
		var movie *ui.VideoPlayer
		mygo.RunOnMain(func() {
			movie, err = video.Open(path)
			if err == nil {
				movie.SetMuted(true)
				movie.Pause()
			}
		})
		if err != nil {
			t.Fatal("open MP4", err)
		}
		defer mygo.RunOnMain(movie.Close)
	}
	mygo.RunOnMain(func() {
		s.desk = newDashboard(s)
		s.main = mygo.NewWindow(mygo.WindowOptions{Width: 824, Height: 578, Hidden: true, SkipTaskbar: true, DisableFocus: true, Frameless: true, Content: ui.View(s.desk.view)})
		s.desk.open(false)
	})
	d := s.desk
	defer mygo.RunOnMain(d.suspend)
	waitFor := func(name string, check func() bool) {
		t.Helper()
		for range 200 {
			done := false
			mygo.RunOnMain(func() { done = check() })
			if done {
				return
			}
			time.Sleep(15 * time.Millisecond)
		}
		t.Fatal("timeout", name)
	}
	waitFor("gallery", func() bool {
		if len(d.items.Peek()) != want {
			return false
		}
		for _, p := range d.posters {
			if p.Peek() == nil {
				return false
			}
		}
		return true
	})
	if s.main.Page() != nil {
		t.Fatal("found non-native page")
	}
	var previous *ui.Signal[*ui.Bitmap]
	mygo.RunOnMain(func() {
		previous = d.posters[gifName]
		d.showPreview(Item{Name: gifName})
	})
	waitFor("animated preview", func() bool { return d.player != nil && d.player.Loop() })
	mygo.RunOnMain(func() {
		d.player.Pause()
		if d.player.Playing() {
			t.Error("GIF did not pause")
		}
		d.player.Play()
		if !d.player.Playing() {
			t.Error("GIF did not resume")
		}
		d.back()
	})
	waitFor("return to gallery", func() bool {
		p := d.posters[gifName]
		return p != nil && p != previous && p.Peek() == previous.Peek() && p.Peek() != nil
	})
	broken := "拾帧_20230101_000000_000.png"
	if err := os.WriteFile(filepath.Join(dir, broken), []byte("not a PNG"), 0600); err != nil {
		t.Fatal(err)
	}
	mygo.RunOnMain(func() { d.showPreview(Item{Name: broken}) })
	waitFor("broken file", func() bool { return d.previewFailed && d.player == nil })
	mygo.RunOnMain(func() {
		d.back()
		d.showPreview(Item{Name: gifName})
		d.back()
		d.showPreview(Item{Name: still.Name})
	})
	waitFor("long preview", func() bool { return len(d.strips) == 2 && d.player == nil })
	if err := os.Remove(filepath.Join(dir, still.Name)); err != nil {
		t.Fatal(err)
	}
	var copied []byte
	mygo.RunOnMain(func() {
		d.copyPreview(func(data []byte) error { copied = data; return nil })
	})
	waitFor("copy currently displayed pixels", func() bool { return !d.copying && copied != nil })
	img, err := png.Decode(bytes.NewReader(copied))
	if err != nil || img.Bounds().Size() != image.Pt(630, 2400) || img.At(300, 2048) != pattern(630, 2400).At(300, 2048) {
		t.Fatal("wrong preview content", err)
	}
	mygo.RunOnMain(func() {
		if d.previewFailed {
			t.Error("error retained on valid preview")
		}
		d.copyPreview(func([]byte) error { t.Error("stale preview wrote to clipboard"); return nil })
		d.suspend()
		if len(d.items.Peek()) != 0 || len(d.posters) != 0 || d.strips != nil || d.still != nil || d.copying || d.player != nil {
			t.Error("cache retained")
		}
	})
}

func TestBrushAndTileEdges(t *testing.T) {
	src := pattern(2331, 1208)
	ed := newEditor(ToolState{Kind: "shot", Full: true}, src, nil, nil)
	ed.tool = "pen"
	m := ed.startMark(image.Pt(1987, 993))
	m.extend(image.Pt(2160, 1105), false, src)
	r := src.Rect
	layer := image.NewRGBA(r)
	paintInk(layer, []*mark{m}, r)
	for x := 1992; x < 2150; x++ {
		y := 993 + (x-1987)*112/173
		if layer.RGBAAt(x, y).A < 100 {
			t.Fatalf("gap at %d,%d", x, y)
		}
	}
	m.shift = image.Pt(-173, -116)
	if !m.hit(m.shift.Add(image.Pt(2048, 1033)), 3) || m.hit(image.Pt(2048, 1033), 3) {
		t.Fatal("wrong hit test after moving across patch boundaries")
	}
	ed.tool = "mosaic"
	ed.maskBrush = true
	m = ed.startMark(image.Pt(40, 65))
	m.extend(image.Pt(1450, 930), false, src)
	count := len(m.pixels.seen)
	for range 25 {
		m.extend(m.to, false, src)
	}
	if len(m.pixels.seen) != count {
		t.Fatal("stationary input dirtied more blocks")
	}
	if len(m.pixels.tiles) >= 45 {
		t.Fatal("allocated patches outside stroke", len(m.pixels.tiles))
	}
}

func TestScrollFromSelectionToolbar(t *testing.T) {
	src := pattern(840, 610)
	window := PickerRect{90, 60, 640, 410}
	for _, tc := range []struct {
		name string
		want image.Rectangle
	}{
		{"window", window.rect()},
		{"drag", image.Rect(125, 130, 665, 399)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			j := &job{kind: "shot", ctx: t.Context(), picker: 5, size: src.Rect.Size(),
				allowScroll: true, selection: make(chan selection, 1)}
			s := &Studio{job: j, cfg: testConfig(t.TempDir())}
			e := newEditor(ToolState{Kind: "shot", Picker: j.picker, Windows: []PickerRect{window}}, src, s.Submit, nil)
			v := ui.NewTester(e.view, float32(src.Rect.Dx()), float32(src.Rect.Dy()))
			defer v.Close()
			v.MoveTo(pointF(170, 150))
			v.Key(0, ui.KeyL)
			if !e.area.Empty() || len(e.targets) != 0 || len(j.selection) != 0 {
				t.Fatal("hover alone must not start a long screenshot")
			}
			if tc.name == "window" {
				v.ClickAt(pointF(170, 150))
			} else {
				v.Drag(pointF(125, 130), pointF(665, 399))
			}
			if e.area != tc.want || e.confirm() != "finish" {
				t.Fatal("expected a normal screenshot selection", e.area)
			}
			for _, h := range e.targets {
				if h.key == "scroll" {
					v.MoveTo(pointF(h.rect.X+h.rect.W/2, h.rect.Y+h.rect.H/2))
					snapshotTest(t, "scroll-"+tc.name, v.Image())
					break
				}
			}
			button(t, v, e, "scroll")
			select {
			case p := <-j.selection:
				if p.action != "scroll" || p.rect != tc.want || s.config().Options.ShotArea != "region" {
					t.Fatal("wrong area or persisted action", p)
				}
			default:
				t.Fatal("toolbar did not start scrolling", e.notice)
			}
		})
	}
}

func TestSelectionGestures(t *testing.T) {
	src := pattern(840, 610)
	var c Choice
	e := newEditor(ToolState{Kind: "shot", Windows: []PickerRect{{90, 60, 640, 410}}}, src, func(choice Choice) error { c = choice; return nil }, nil)
	v := ui.NewTester(e.view, 840, 610)
	defer v.Close()
	v.MoveTo(pointF(170, 150))
	if e.hover.Empty() {
		t.Fatal("absent snap target")
	}
	v.HoldModifiers(ui.Alt)
	v.MoveTo(pointF(175, 140))
	if !e.hover.Empty() {
		t.Fatal("Alt did not suppress snap")
	}
	v.HoldModifiers(0)
	v.Drag(pointF(125, 130), pointF(665, 399))
	if e.area != image.Rect(125, 130, 665, 399) {
		t.Fatal("free selection lost to snap", e.area)
	}
	v.Drag(pointF(665, 220), pointF(681, 220))
	if e.area.Max.X != 681 {
		t.Fatal("edge resize", e.area)
	}
	v.Drag(pointF(152, 218), pointF(212, 228))
	if e.area != image.Rect(185, 140, 741, 409) {
		t.Fatal("move", e.area)
	}
	v.Key(ui.Shift, ui.KeyUp)
	if e.area.Min.Y != 130 {
		t.Fatal("nudge")
	}
	v.Key(0, ui.KeyL)
	if c.Action != "scroll" || c.W != 556 || c.H != 269 {
		t.Fatal("scroll pick", c)
	}
}

func TestRecordingClockDoesNotInterruptClick(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	j := &job{kind: "video", ctx: ctx, stop: stop, toggle: make(chan struct{}, 1)}
	j.recording.Store(true)
	s := Studio{job: j, bar: ui.NewSignal(&ToolState{Stage: "recording", Kind: "video", PauseKey: "F3"})}
	v := ui.NewTester(s.controlView, 258, 54)
	defer v.Close()
	pos := pointF(187, 26)
	v.PressButton(pos, 0, 1)
	s.bar.Set(&ToolState{Stage: "recording", Kind: "video", Seconds: 1, PauseKey: "F3"})
	v.Frame()
	v.ReleaseButton(pos, 0)
	if len(j.toggle) != 1 {
		t.Fatal("missed pause while clock changed")
	}
	v.ClickAt(pointF(235, 25))
	if ctx.Err() == nil {
		t.Fatal("missed stop")
	}
}
