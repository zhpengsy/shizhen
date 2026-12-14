package main

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

func TestTrayActions(t *testing.T) {
	s := Studio{keys: map[string]string{"shot": "F3", "video": "F4", "pause": "F5"}}
	menu := s.trayMenu()
	for _, id := range []string{"open", "shot", "video", "folder", "settings", "quit"} {
		it := menu.ItemByID(id)
		if it == nil || it.Click == nil || it.Accelerator != s.keys[id] {
			t.Fatalf("bad idle command %s", id)
		}
	}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	s.cfg.Options.VideoFormat = "gif"
	if item := s.trayMenu().ItemByID("video"); item.Label != "开始录制 GIF" || item.Accelerator != "F4" {
		t.Fatal("GIF tray action")
	}
	j := &job{ctx: ctx, stop: stop, kind: "video", toggle: make(chan struct{}, 1)}
	s.job = j
	menu = s.trayMenu()
	if menu.ItemByID("cancel") == nil || menu.ItemByID("shot") != nil {
		t.Fatal("unexpected selection commands")
	}
	j.recording.Store(true)
	menu = s.trayMenu()
	pause := menu.ItemByID("pause")
	if pause == nil || pause.Label != "暂停录制" || pause.Accelerator != "F5" {
		t.Fatal("pause missing")
	}
	pause.Click(pause, nil)
	select {
	case <-j.toggle:
	default:
		t.Fatal("pause not sent")
	}
	j.paused.Store(true)
	menu = s.trayMenu()
	if menu.ItemByID("pause").Label != "继续录制" || menu.ItemByID("settings") != nil {
		t.Fatal("unexpected paused commands")
	}
	end := menu.ItemByID("stop")
	if end == nil || end.Accelerator != "F4" {
		t.Fatal("missing stop shortcut")
	}
	end.Click(end, nil)
	if ctx.Err() == nil || s.trayMenu().ItemByID("stop") != nil {
		t.Fatal("stop was not sent")
	}
}

func TestQuitWaitsForCapture(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	j := &job{kind: "video", ctx: ctx, stop: stop}
	j.recording.Store(true)
	s := Studio{job: j}
	event := &mygo.QuitEvent{}
	s.beforeQuit(event)
	if !event.DefaultPrevented() || !s.quitting || ctx.Err() == nil {
		t.Fatal("quit must wait for the encoder")
	}
	s.job = nil
	final := &mygo.QuitEvent{}
	s.beforeQuit(final)
	main, tools := &mygo.CloseEvent{}, &mygo.CloseEvent{}
	s.closeMain(main)
	s.closeTools(tools)
	if final.DefaultPrevented() || main.DefaultPrevented() || tools.DefaultPrevented() {
		t.Fatal("the final quit attempt must be allowed to close both windows")
	}
}

func TestScrollControls(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	j := &job{kind: "shot", ctx: ctx, stop: stop, finishScroll: make(chan struct{}, 1), toggle: make(chan struct{}, 1)}
	s := &Studio{keys: map[string]string{"shot": "F3"}}
	if s.trayMenu().ItemByID("scroll") == nil {
		t.Fatal("missing tray shortcut")
	}
	s.job = j
	s.ToggleScroll()
	if len(j.toggle) != 0 {
		t.Fatal("enabled auto scroll before picking a region")
	}
	j.scrolling.Store(true)
	s.ToggleScroll()
	select {
	case <-j.toggle:
	default:
		t.Fatal("scroll button did not toggle auto scroll")
	}
	s.shortcut("shot")
	select {
	case <-j.finishScroll:
	default:
		t.Fatal("shortcut did not finish the long shot")
	}
	menu := s.trayMenu()
	end := menu.ItemByID("finishScroll")
	if end == nil || end.Accelerator != "F3" {
		t.Fatal("missing tray command")
	}
	end.Click(end, nil)
	select {
	case <-j.finishScroll:
	default:
		t.Fatal("tray did not finish the long shot")
	}
	if ctx.Err() != nil {
		t.Fatal("finish must leave the editor alive")
	}
	s.Stop()
	if ctx.Err() == nil {
		t.Fatal("cancel must end long capture")
	}
}

// Run separately with the same launch argument that MyGo uses on Windows.
// This exercises setup and the final quit listeners without changing login settings.
func TestLoginToTray(t *testing.T) {
	s := testStudio
	if s == nil || !mygo.App.WasOpenedAtLogin() {
		t.Skip("requires MyGo's login launch argument")
	}
	s.cfg = config{
		Folder: t.TempDir(), Options: Options{CloseToTray: true, ShotArea: "region", VideoArea: "region", Format: "png", FPS: 24, Audio: "off"},
		Shortcuts: map[string]string{"shot": "Ctrl+Alt+Shift+F23", "video": "off", "pause": "off"},
	}
	mygo.RunOnMain(s.setup)
	select {
	case <-s.ready:
	case <-time.After(10 * time.Second):
		t.Fatal("tools page never became ready")
	}
	deadline := time.Now().Add(3 * time.Second)
	for !s.main.Page().IsSuspended() && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
	}
	if s.tray == nil || s.main.IsVisible() || s.tools.IsVisible() || !mygo.GlobalShortcut.IsRegistered("Ctrl+Alt+Shift+F23") {
		t.Fatal("unexpected initial tray, window or shortcut state")
	}
	var started bool
	mygo.RunOnMain(func() {
		s.pressed("shot", "Ctrl+Alt+Shift+F23")
		started = s.active() != nil
		s.Stop() // cancel before the first frame, without reading the desktop
	})
	deadline = time.Now().Add(3 * time.Second)
	for s.active() != nil && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
	}
	if !started || s.active() != nil || s.main.IsVisible() || s.tools.IsVisible() {
		t.Fatal("shortcut and cancel did not return to tray")
	}
}

// Exercise a real notification-area icon and WebView2. The test window is
// transparent, ignores input, has no taskbar entry, and cannot take focus.
func TestWebViewTray(t *testing.T) {
	s := testStudio
	if s == nil || os.Getenv("SHIZHEN_TRAY_TEST") != "1" {
		t.Skip("set SHIZHEN_WEB_TEST and SHIZHEN_TRAY_TEST to 1 for native tray checks")
	}
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 18*time.Second)
	defer cancel()
	s.cfg = config{Folder: dir, Options: Options{CloseToTray: true, ShotArea: "region", VideoArea: "region", Format: "png", FPS: 24, Audio: "off"}}
	s.settings = filepath.Join(dir, "settings.json")
	s.keys = map[string]string{"shot": "F3", "video": "F4", "pause": "F5"}
	icon, err := files.ReadFile("web/icon.png")
	if err != nil {
		t.Fatal(err)
	}
	s.installTray(icon)
	if s.tray == nil {
		t.Fatal("unable to create tray icon")
	}
	tray := s.tray
	t.Cleanup(func() { tray.Destroy(); s.tray = nil })
	tray.SetMenu(s.trayMenu())
	win := mygo.NewWindow(mygo.WindowOptions{Width: 824, Height: 578, Frameless: true, SkipTaskbar: true, Hidden: true, DisableFocus: true, DisableShadow: true})
	win.SetOpacity(0)
	win.SetIgnoreMouseEvents(true)
	s.main = win
	s.tools = mygo.NewWindow(mygo.WindowOptions{Hidden: true, SkipTaskbar: true, DisableFocus: true})
	t.Cleanup(win.OnClose(s.closeMain))
	page := win.Page()
	loaded := make(chan struct{})
	win.OnReadyToShow(func() { close(loaded) })
	page.LoadURL("/")
	select {
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	case <-loaded:
	}
	check := func(js string) {
		t.Helper()
		v, err := page.EvalContext(ctx, js)
		if err != nil || v != "ok" {
			t.Fatalf("tray page %v, %v", v, err)
		}
	}
	check(`await refresh();return $("#closeToTray").checked && $("#close").title.includes("托盘") ? "ok" : "close behavior";`)
	win.ShowInactive()
	win.Close()
	if win.IsDestroyed() || win.IsVisible() {
		t.Fatal("close did not hide the window")
	}
	deadline := time.Now().Add(1800 * time.Millisecond)
	for !page.IsSuspended() && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
	}
	t.Logf("hidden main page suspended = %v", page.IsSuspended())

	var previous mainVisibility
	mygo.RunOnMain(func() { previous = s.beginCapture() })
	if previous != inTray {
		t.Fatalf("expected a tray capture, got %v", previous)
	}
	out, err := saveScreenshot(dir, image.NewRGBA(image.Rect(0, 0, 100, 80)), s.cfg.Options, false)
	if err != nil {
		t.Fatal(err)
	}
	mygo.RunOnMain(func() { s.finishCapture(previous, out) })
	if win.IsVisible() {
		t.Fatal("background capture raised the main window")
	}
	mygo.RunOnMain(func() { s.activate(true) })
	if !win.IsVisible() || page.IsSuspended() {
		t.Fatal("failed to wake the tray window")
	}
	check(`
		for(let i=0;i<30 && (!$("#preferences").open || items.length!==1);i++) await new Promise(r=>setTimeout(r,30));
		if(!$("#preferences").open || items.length!==1) return "missing settings or capture";
		if($("#preferences").scrollWidth>$("#preferences").clientWidth) return "settings overflow";
		$("#closeToTray").click();
		await saving;
		return $("#close").title==="退出拾帧" ? "ok" : "did not toggle";
	`)
	if s.config().Options.CloseToTray {
		t.Fatal("close preference was not saved")
	}
	check(`
		$("#closeToTray").click();
		await saving;
		$("#preferences").close();
		return "ok";
	`)
	// A global shortcut may run while the main window is behind another
	// application. The Start button also needs to recover on a manual reopen.
	for _, tc := range []struct {
		prior mainVisibility
		area  string
		out   Result
	}{
		{unfocused, "region", Result{Message: "图片已复制到剪贴板"}},
		{foreground, "scroll", out},
		{foreground, "full", Result{}}, // Esc
	} {
		check(`$("#start").disabled=true;return "ok"`)
		mygo.RunOnMain(func() {
			s.mu.Lock()
			s.job = &job{ctx: ctx, kind: "shot", config: config{Options: Options{ShotArea: tc.area}}}
			s.mu.Unlock()
			s.beginCapture()
			// This test window is deliberately non-focusable. Simulate both
			// initial focus states without taking focus from the user.
			s.finishCapture(tc.prior, tc.out)
		})
		if win.IsVisible() || s.tools.IsVisible() || s.active() != nil {
			t.Fatalf("screenshot %s raised a window or left a job running", tc.area)
		}
		mygo.RunOnMain(func() { s.activate(false) })
		check(`
			for(let i=0;i<30 && $("#start").disabled;i++) await new Promise(r=>setTimeout(r,30));
			return !$("#start").disabled && $("#toast").hidden ? "ok" : "stale result on reopen";
		`)
	}
	for _, j := range []*job{{ctx: ctx, kind: "video"}, {ctx: ctx, kind: "shot", source: out.Name}} {
		mygo.RunOnMain(func() {
			s.mu.Lock()
			s.job = j
			s.mu.Unlock()
			s.finishCapture(s.beginCapture(), Result{})
		})
		if !win.IsVisible() {
			t.Fatal("recording or editing an existing file lost its main window")
		}
	}
	win.Close()
	mygo.RunOnMain(func() { s.activate(false) })
	if !win.IsVisible() || win.IsDestroyed() {
		t.Fatal("rapid reopen failed")
	}
	// Without a tray, keep the taskbar entry accessible but never restore it.
	mygo.RunOnMain(func() {
		s.tray = nil
		defer func() { s.tray = tray }()
		for range 2 {
			s.mu.Lock()
			s.job = &job{ctx: ctx, kind: "shot"}
			s.mu.Unlock()
			s.finishCapture(s.beginCapture(), out)
		}
	})
	if !win.IsMinimized() || !win.IsVisible() {
		t.Fatal("screenshot with no tray should leave a minimized window")
	}
	win.Hide()
}
