package app

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"

	"jietuluping/internal/desktop"
	"jietuluping/internal/media"
	"jietuluping/internal/picker"
	"jietuluping/internal/testkit"
	"jietuluping/internal/widget"
)

var testStudio *Studio

func TestMain(m *testing.M) {
	if runHelper(testCapture) {
		return
	}
	if testkit.Native() {
		testStudio = &Studio{}
	}
	testkit.Run(m)
}

func testConfig(dir string) config {
	return config{Folder: dir, Options: Options{ShotArea: "region", VideoArea: "region", Format: "png", FPS: 30, Audio: "off", GIFFPS: 10,
		VideoFormat: "mp4", Copy: true, VideoCursor: true, CloseToTray: true}}
}

func testStudioView(t *testing.T) *dashboard {
	dir := t.TempDir()
	s := &Studio{cfg: testConfig(dir), settings: filepath.Join(dir, "settings.json"), keys: map[string]string{"shot": "Ctrl+Alt+S", "video": "Ctrl+Shift+F8", "pause": "Ctrl+Alt+P"}}
	s.desk = newDashboard(s)
	s.desk.page.Set("home")
	return s.desk
}

func TestDashboard(t *testing.T) {
	if len(widget.Vectors()) < 30 || widget.Logo() == nil {
		t.Fatal("missing graphics")
	}
	for name, svg := range homeArt() {
		if svg == nil {
			t.Fatal("invalid home artwork", name)
		}
	}
	for name, svg := range widget.Vectors() {
		if svg == nil {
			t.Fatal("invalid icon", name)
		}
	}
	d := testStudioView(t)
	v := ui.NewTester(d.view, homeWidth, homeHeight)
	defer v.Close()
	click := func(name string) {
		t.Helper()
		if err := v.Click(name); err != nil {
			t.Fatal(err, v.Texts())
		}
	}
	testkit.Snapshot(t, "home", v.Image())
	click("录屏设置")
	if !v.HasText("声音来源") {
		t.Fatal(v.Texts())
	}
	testkit.Snapshot(t, "mp4", v.Image())
	click("GIF")
	if d.s.config().Options.VideoFormat != "gif" || v.HasText("声音来源") {
		t.Fatal(v.Texts())
	}
	testkit.Snapshot(t, "gif", v.Image())
	v.Resize(680, 510)
	testkit.Snapshot(t, "small", v.Image())
	v.Key(0, ui.KeyEscape)
	click("截图设置")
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
	testkit.Snapshot(t, "settings", v.Image())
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
	s := &Studio{bar: ui.NewSignal(&controlState{Stage: "recording", Kind: "video", GIF: true, Seconds: 76})}
	v := ui.NewTester(s.controlView, 258, 54)
	defer v.Close()
	testkit.Snapshot(t, "record", v.Image())
	v.SetDark(true)
	testkit.Snapshot(t, "record-dark", v.Image())
	v.SetDark(false)
	s.bar.Set(&controlState{Stage: "recording", Kind: "video", GIF: true, Seconds: 77})
	v.Frame()
	if !v.HasText("00:01:17") {
		t.Fatal("clock stopped", v.Texts())
	}
	s.bar.Set(&controlState{Stage: "saving", Kind: "video", Seconds: 77})
	v.Frame()
	testkit.Snapshot(t, "saving", v.Image())
	if _, ok := v.Find("停止并保存  "); ok || !v.HasText("正在保存录屏") || !v.HasText("00:01:17") {
		t.Fatal("saving controls", v.Texts())
	}
	s.bar.Set(&controlState{Stage: "scroll", Width: 1240, Height: 1800, Hint: "在蓝框内向下滚动，或点击自动滚动"})
	v.Resize(454, 60)
	testkit.Snapshot(t, "scroll", v.Image())
	if !v.HasText("自动滚动") {
		t.Fatal(v.Texts())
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
		w = mygo.NewWindow(mygo.WindowOptions{Width: homeWidth, Height: homeHeight, Hidden: true, SkipTaskbar: true, DisableFocus: true, Frameless: true, Content: ui.View(s.desk.view)})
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
	testkit.Snapshot(t, "window", img)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	j := &job{ctx: ctx, stop: cancel, config: s.cfg, kind: "shot", source: "test", screen: desktop.Monitor{Work: image.Rect(0, 0, 960, 640)}, selection: make(chan picker.Selection, 1)}
	s.mu.Lock()
	s.job = j
	s.mu.Unlock()
	// This exercises the real create/place/destroy path in a hidden window,
	// using a generated pattern. Never read the desktop or clipboard.
	src := testkit.Pattern(960, 640)
	start := time.Now()
	var overlay *mygo.Window
	mygo.RunOnMain(func() {
		ed := picker.New(picker.State{Full: true, Kind: "shot"}, src, s.Submit, cancel)
		opts := pickerOptions(ed.View)
		opts.DisableFocus = true
		overlay = mygo.NewWindow(opts)
		if err := desktop.PlacePicker(overlay, j.screen.Work); err != nil {
			t.Error(err)
		}
	})
	t.Log("hidden picker creation and positioning", time.Since(start))
	if overlay.Page() != nil {
		t.Fatal("picker unexpectedly has a page")
	}
	frameBytes, err := overlay.CapturePage()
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
	overlay.Destroy()
	s.mu.Lock()
	s.job = nil
	s.mu.Unlock()
}

func TestGalleryView(t *testing.T) {
	d := testStudioView(t)
	items := []media.Item{}
	for i, ext := range []string{"png", "gif", "jpg", "mp4", "jpg", "gif", "png", "mp4", "png"} {
		name := "capture" + string('A'+rune(i)) + "." + ext
		items = append(items, media.Item{Name: name, Created: 1787761570145, Size: 54832})
		d.posters[name] = ui.NewSignal(ui.NewBitmap(testkit.Pattern(130, 84)))
	}
	d.items.Set(items)
	v := ui.NewTester(d.view, 824, 578)
	defer v.Close()
	testkit.Snapshot(t, "gallery", v.Image())
	v.Resize(680, 510)
	testkit.Snapshot(t, "recent-small", v.Image())
	d.page.Set("history")
	v.Frame()
	testkit.Snapshot(t, "history", v.Image())
	if !v.HasText("显示 9 项") {
		t.Fatal(v.Texts())
	}
	d.file.Set(items[0])
	d.photo = newPhoto(testkit.Pattern(220, 1260), nil)
	d.page.Set("preview")
	v.Frame()
	v.Frame()
	testkit.Snapshot(t, "long", v.Image())
	img := v.Image()
	v.Scroll(widget.Point(355, 220), 0, 360)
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

func TestGalleryNavigation(t *testing.T) {
	d := testStudioView(t)
	items := []media.Item{{Name: "A.png"}, {Name: "B.gif"}, {Name: "C.jpg"}, {Name: "D.mp4"}, {Name: "E.gif"}}
	d.items.Set(items)
	d.goPage("history")
	v := ui.NewTester(d.view, 680, 510)
	defer v.Close()
	click := func(name string) {
		t.Helper()
		if err := v.Click(name); err != nil {
			t.Fatal(name, err, v.Texts())
		}
	}
	click("截图")
	if !v.HasText("显示 2 项") {
		t.Fatal("incorrect screenshot count", v.Texts())
	}
	click("A.png")
	if !v.HasText("1 / 2") || d.backPage != "history" {
		t.Fatal("preview did not inherit the filtered order", v.Texts())
	}
	v.Key(0, ui.KeyLeft)
	if d.file.Peek() != items[0] {
		t.Fatal("wrapped before the first file")
	}
	d.photo = newPhoto(testkit.Pattern(32, 48), nil)
	d.revision.Set(d.revision.Peek() + 1)
	v.Frame()
	if !v.HasText("复制") {
		t.Fatal("missing screenshot controls")
	}
	v.Key(0, ui.KeyRight)
	if d.file.Peek() != items[2] || !v.HasText("2 / 2") || d.photo != nil || v.HasText("复制") || v.HasText("100%") || !v.HasText("C.jpg") {
		t.Fatal("wrong file or stale controls", v.Texts())
	}
	v.Key(0, ui.KeyRight)
	click("上一个文件")
	if d.file.Peek() != items[0] {
		t.Fatal("previous file")
	}
	click("下一个文件")
	v.Key(0, ui.KeyEscape)
	if d.page.Peek() != "history" || !v.HasText("显示 2 项") || d.filter.Peek() != "shot" {
		t.Fatal("wrong return page", v.Texts())
	}
	click("MP4")
	click("D.mp4")
	if !v.HasText("剪辑") || !v.HasText("文件预览") {
		t.Fatal("single video", v.Texts())
	}
	click("返回")
	click("GIF")
	click("B.gif")
	v.Key(0, ui.KeyRight)
	if d.file.Peek() != items[4] || v.HasText("剪辑") {
		t.Fatal("wrong GIF", v.Texts())
	}
	v.Key(0, ui.KeyEscape)
	click("返回")
	if d.page.Peek() != "home" || d.filter.Peek() != "all" {
		t.Fatal("filter leaked to home", v.Texts())
	}
	click("A.png")
	click("下一个文件")
	if !v.HasText("2 / 5") || !v.HasText("B.gif") {
		t.Fatal("home navigation", v.Texts())
	}
	v.Key(0, ui.KeyEscape)
	if d.page.Peek() != "home" {
		t.Fatal("wrong starting page")
	}
}

func TestGalleryScrollRestore(t *testing.T) {
	d := testStudioView(t)
	items := make([]media.Item, media.RecentLimit)
	for i := range items {
		items[i].Name = fmt.Sprintf("拾帧_20261215_150000_%03d.png", i)
	}
	d.items.Set(items)
	d.goPage("history")
	v := ui.NewTester(d.view, 680, 510)
	defer v.Close()
	v.Frame()
	v.Scroll(widget.Point(320, 315), 0, 340)
	v.Frame()
	y := d.historyScroll.Y()
	if y <= 0 {
		t.Fatal("missing history scrolling")
	}
	d.showPreview(items[12])
	v.Frame()
	v.Key(0, ui.KeyEscape)
	if d.historyScroll.Y() != y {
		t.Fatal("return lost scroll position", y, d.historyScroll.Y())
	}
	if err := v.Click("截图"); err != nil || d.historyScroll.Y() != 0 {
		t.Fatal("filter should start at the top", err, d.historyScroll.Y())
	}
	if err := v.Click("GIF"); err != nil || !v.HasText("显示 0 项") || !v.HasText("最近文件里没有这类内容") {
		t.Fatal("missing empty filter", err, v.Texts())
	}
}

func TestNativeGallery(t *testing.T) {
	if testStudio == nil {
		t.Skip("requires a MyGo event loop")
	}
	dir := t.TempDir()
	s := &Studio{cfg: testConfig(dir), settings: filepath.Join(dir, "settings.json")}
	s.cfg.Options.Copy = false
	still, err := saveScreenshot(dir, testkit.Pattern(630, 2400), s.cfg.Options, false)
	if err != nil {
		t.Fatal(err)
	}
	gifName := testkit.SaveGIF(t, dir)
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
	// Change filters while a directory scan is pending. Only the GIF
	// should get a poster. Other items start decoding when made visible.
	mygo.RunOnMain(func() {
		d.suspend()
		d.goPage("history")
		d.loadGallery()
		d.selectFilter(".gif")
	})
	waitFor("filtered gallery", func() bool {
		p := d.posters[gifName]
		return !d.listing && p != nil && p.Peek() != nil
	})
	var kept *ui.Bitmap
	mygo.RunOnMain(func() {
		kept = d.posters[gifName].Peek()
		for name, p := range d.posters {
			if name != gifName && p.Peek() != nil {
				t.Error("decoded hidden file", name)
			}
		}
		d.selectFilter("shot")
		d.selectFilter(".gif")
		d.selectFilter("all")
	})
	waitFor("resume visible posters", func() bool {
		for _, p := range d.posters {
			if p.Peek() == nil {
				return false
			}
		}
		return len(d.posters) == want
	})
	mygo.RunOnMain(func() {
		if d.posters[gifName].Peek() != kept {
			t.Error("switching filters discarded a decoded poster")
		}
		d.back()
	})
	var previous *ui.Signal[*ui.Bitmap]
	mygo.RunOnMain(func() {
		previous = d.posters[gifName]
		// Rapid navigation must discard a pending large PNG safely.
		d.showPreview(media.Item{Name: still.Name})
		d.showPreview(media.Item{Name: gifName})
	})
	waitFor("animated preview", func() bool { return d.player != nil && d.player.Loop() })
	mygo.RunOnMain(func() {
		d.togglePreview()
		if d.player.Playing() {
			t.Error("GIF did not pause")
		}
		d.togglePreview()
		if !d.player.Playing() {
			t.Error("GIF did not resume")
		}
		d.back()
	})
	waitFor("return to gallery", func() bool {
		p := d.posters[gifName]
		return p != nil && p != previous && p.Peek() == previous.Peek() && p.Peek() != nil
	})
	if want == 3 {
		mygo.RunOnMain(func() {
			d.previewMuted.Set(true)
			d.showPreview(media.Item{Name: "拾帧_20231204_120101_222.mp4"})
		})
		waitFor("video preview", func() bool {
			return d.player != nil && d.player.Muted() && d.player.Duration() > 0 && d.photo == nil
		})
		mygo.RunOnMain(func() {
			d.showPreview(media.Item{Name: still.Name})
			if d.player != nil || d.backPage != "home" {
				t.Error("previous video retained on transition")
			}
			d.back()
		})
	}
	broken := "拾帧_20230101_000000_000.png"
	if err := os.WriteFile(filepath.Join(dir, broken), []byte("not a PNG"), 0600); err != nil {
		t.Fatal(err)
	}
	mygo.RunOnMain(func() { d.showPreview(media.Item{Name: broken}) })
	waitFor("broken file", func() bool { return d.previewFailed && d.player == nil })
	mygo.RunOnMain(func() {
		d.back()
		d.showPreview(media.Item{Name: gifName})
		d.back()
		d.showPreview(media.Item{Name: still.Name})
	})
	waitFor("long preview", func() bool { return d.photo != nil && d.photo.long && d.player == nil })
	if err := os.Remove(filepath.Join(dir, still.Name)); err != nil {
		t.Fatal(err)
	}
	var copied []byte
	mygo.RunOnMain(func() {
		d.copyPreview(func(data []byte) error { copied = data; return nil })
	})
	waitFor("copy currently displayed pixels", func() bool { return !d.copying && copied != nil })
	img, err := png.Decode(bytes.NewReader(copied))
	if err != nil || img.Bounds().Size() != image.Pt(630, 2400) || img.At(300, 2048) != testkit.Pattern(630, 2400).At(300, 2048) {
		t.Fatal("wrong preview content", err)
	}
	mygo.RunOnMain(func() {
		if d.previewFailed {
			t.Error("error retained on valid preview")
		}
		d.copyPreview(func([]byte) error { t.Error("stale preview wrote to clipboard"); return nil })
		d.suspend()
		if len(d.items.Peek()) != 0 || len(d.posters) != 0 || d.photo != nil || d.copying || d.player != nil {
			t.Error("cache retained")
		}
	})

	// An older GIF should be searchable on the home page without opening
	// a decoder until it is actually in the grid.
	var small bytes.Buffer
	if err := png.Encode(&small, testkit.Pattern(64, 48)); err != nil {
		t.Fatal(err)
	}
	for i := range 8 {
		name := fmt.Sprintf("拾帧_20991231_235959_%03d.png", i)
		if err := os.WriteFile(filepath.Join(dir, name), small.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
	}
	mygo.RunOnMain(func() { d.open(false) })
	waitFor("home posters", func() bool {
		if d.listing || len(d.visibleItems()) != 8 {
			return false
		}
		for _, item := range d.visibleItems() {
			if d.posters[item.Name].Peek() == nil {
				return false
			}
		}
		return true
	})
	mygo.RunOnMain(func() {
		if p := d.posters[gifName]; p == nil || p.Peek() != nil {
			t.Error("expected metadata only for hidden GIF")
		}
		d.selectFilter(".gif")
	})
	waitFor("older GIF on home", func() bool {
		p := d.posters[gifName]
		return len(d.visibleItems()) == 1 && p != nil && p.Peek() != nil
	})
}

func TestScrollFromSelectionToolbar(t *testing.T) {
	src := testkit.Pattern(840, 610)
	window := desktop.PickerRect{X: 90, Y: 60, W: 640, H: 410}
	for _, tc := range []struct {
		name string
		want image.Rectangle
	}{
		{"window", window.Pixels()},
		{"drag", image.Rect(125, 130, 665, 399)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			j := &job{kind: "shot", ctx: t.Context(), picker: 5, size: src.Rect.Size(),
				allowScroll: true, selection: make(chan picker.Selection, 1)}
			s := &Studio{job: j, cfg: testConfig(t.TempDir())}
			e := picker.New(picker.State{Kind: "shot", Picker: j.picker, Windows: []desktop.PickerRect{window}}, src, s.Submit, nil)
			v := ui.NewTester(e.View, float32(src.Rect.Dx()), float32(src.Rect.Dy()))
			defer v.Close()
			v.MoveTo(widget.Point(170, 150))
			v.Key(0, ui.KeyL)
			if !e.Area().Empty() || e.ButtonBounds("scroll").W > 0 || len(j.selection) != 0 {
				t.Fatal("hover alone must not start a long screenshot")
			}
			if tc.name == "window" {
				v.ClickAt(widget.Point(170, 150))
			} else {
				v.Drag(widget.Point(125, 130), widget.Point(665, 399))
			}
			if e.Area() != tc.want || e.ConfirmAction() != "finish" {
				t.Fatal("expected a normal screenshot selection", e.Area())
			}
			clickPicker(t, v, e, "scroll", "scroll-"+tc.name)
			select {
			case p := <-j.selection:
				if p.Action != "scroll" || p.Rect != tc.want || s.config().Options.ShotArea != "region" {
					t.Fatal("wrong area or persisted action", p)
				}
			default:
				t.Fatal("toolbar did not start scrolling", e.Notice())
			}
		})
	}
}

func TestRecordingClockDoesNotInterruptClick(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	j := &job{kind: "video", ctx: ctx, stop: stop, toggle: make(chan struct{}, 1)}
	j.recording.Store(true)
	s := Studio{job: j, bar: ui.NewSignal(&controlState{Stage: "recording", Kind: "video", PauseKey: "F3"})}
	var events []workerEvent
	s.report = func(e workerEvent) { events = append(events, e) }
	v := ui.NewTester(s.controlView, 258, 54)
	defer v.Close()
	if err := v.Click("打开拾帧主界面"); err != nil || len(events) != 1 || !events[0].OpenMain || len(j.toggle) != 0 || ctx.Err() != nil {
		t.Fatal("home button should only wake the host", err, events)
	}
	pos := widget.Point(187, 26)
	v.PressButton(pos, 0, 1)
	s.bar.Set(&controlState{Stage: "recording", Kind: "video", Seconds: 1, PauseKey: "F3"})
	v.Frame()
	v.ReleaseButton(pos, 0)
	if len(j.toggle) != 1 {
		t.Fatal("missed pause while clock changed")
	}
	v.ClickAt(widget.Point(235, 25))
	if ctx.Err() == nil {
		t.Fatal("missed stop")
	}
}

func clickPicker(t *testing.T, v *ui.Tester, e *picker.Editor, action, preview string) {
	t.Helper()
	r := e.ButtonBounds(action)
	if r.W <= 0 || r.H <= 0 {
		t.Fatal("missing picker control", action)
	}
	pt := widget.Point(r.X+r.W/2, r.Y+r.H/2)
	v.MoveTo(pt)
	testkit.Snapshot(t, preview, v.Image())
	v.ClickAt(pt)
}
