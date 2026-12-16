package app

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"jietuluping/assets"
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
	j := &job{ctx: ctx, stop: stop, kind: "video", toggle: make(chan struct{}, 1), focus: make(chan struct{}, 1)}
	s.job = j
	menu = s.trayMenu()
	if menu.ItemByID("cancel") == nil || menu.ItemByID("shot") != nil {
		t.Fatal("unexpected selection commands")
	}
	s.activate(false)
	if len(j.focus) != 1 || j.homeOpened {
		t.Fatal("must return to the selection before recording starts")
	}
	<-j.focus
	j.recording.Store(true)
	menu = s.trayMenu()
	if menu.ItemByID("open").Label != "打开拾帧" || menu.ItemByID("controls") == nil {
		t.Fatal("recording needs separate home and controller commands")
	}
	menu.ItemByID("controls").Click(nil, nil)
	if len(j.focus) != 1 || j.homeOpened {
		t.Fatal("controller command should only request focus")
	}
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
	j.saving.Store(true)
	s.Pause()
	menu = s.trayMenu()
	quit := menu.ItemByID("quit")
	if menu.ItemByID("pause") != nil || menu.ItemByID("stop") != nil || len(j.toggle) != 0 || quit == nil || quit.Label != "保存完成后退出" {
		t.Fatal("recording actions remained while flushing file")
	}
}

// Exercise native show/hide without capturing the desktop, registering a tray
// icon or taking focus from the user's applications.
func attachRecordingDashboard(t *testing.T, s *Studio) {
	t.Helper()
	mygo.RunOnMain(func() {
		s.desk = newDashboard(s)
		s.main = mygo.NewWindow(mygo.WindowOptions{Width: homeWidth, Height: homeHeight,
			Hidden: true, DisableFocus: true, Frameless: true, DisableShadow: true,
			SkipTaskbar: true, IgnoreMouseEvents: true, Content: ui.View(s.desk.view)})
		s.main.SetOpacity(0)
	})
	t.Cleanup(func() {
		mygo.RunOnMain(func() {
			s.desk.suspend()
			if s.idleTimer != nil {
				s.idleTimer.Stop()
			}
			s.main.Destroy()
		})
	})
}

func TestNativeRecordingHome(t *testing.T) {
	if testStudio == nil {
		t.Skip("requires MyGo event loop")
	}
	cfg := testConfig(t.TempDir())
	cfg.Options.VideoFormat = "gif"
	j := newJob("video", "", cfg, mygo.Point{})
	defer j.stop()
	s := &Studio{job: j, cfg: cfg}
	attachRecordingDashboard(t, s)
	mygo.RunOnMain(func() {
		previous := s.beginCapture()
		j.recording.Store(true)
		s.updateTray("")
		s.openRecordingHome()
		if !s.main.IsVisible() || s.desk.recording.Peek() != recRunning || s.active() != j || j.ctx.Err() != nil {
			t.Error("in-process recording could not open home")
		}
		s.hideToTray()
		s.trayMenu().ItemByID("open").Click(nil, nil)
		if !s.main.IsVisible() || s.desk.page.Peek() != "home" || j.ctx.Err() != nil {
			t.Error("tray did not reopen home")
		}
		s.Stop()
		j.saving.Store(true)
		s.updateTray("")
		if s.desk.recording.Peek() != recSaving {
			t.Error("lost saving state")
		}
		s.finishCapture(previous, Result{Message: "GIF 动图已保存"})
		if !s.main.IsVisible() || s.desk.toast.Peek() != "GIF 动图已保存" || s.desk.recording.Peek() != recIdle {
			t.Error("background recording ignored the reopened dashboard")
		}
	})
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
	if menu := s.trayMenu(); menu.ItemByID("scroll") != nil || menu.ItemByID("shot") == nil {
		t.Fatal("long screenshots should start only after a screenshot selection")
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
	if s.main != nil || s.tools != nil || s.desk.page.Peek() != "sleep" {
		t.Fatal("background launched a page")
	}
	if s.tray == nil || !mygo.GlobalShortcut.IsRegistered("Ctrl+Alt+Shift+F23") {
		t.Fatal("unexpected initial tray, window or shortcut state")
	}
	var started bool
	mygo.RunOnMain(func() {
		s.pressed("shot", "Ctrl+Alt+Shift+F23")
		started = s.active() != nil
		s.Stop() // cancel before the first frame, without reading the desktop
	})
	deadline := time.Now().Add(3 * time.Second)
	for s.active() != nil && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
	}
	if !started || s.active() != nil || s.main != nil || s.tools != nil {
		t.Fatal("shortcut and cancel did not return to tray")
	}
}

// Exercise a real notification-area icon and native view. The test window is
// transparent, ignores input, has no taskbar entry, and cannot take focus.
func TestNativeTray(t *testing.T) {
	s := testStudio
	if s == nil || os.Getenv("SHIZHEN_TRAY_TEST") != "1" {
		t.Skip("set SHIZHEN_NATIVE_TEST and SHIZHEN_TRAY_TEST to 1 for native tray checks")
	}
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 18*time.Second)
	defer cancel()
	s.cfg = config{Folder: dir, Options: Options{CloseToTray: true, ShotArea: "region", VideoArea: "region", Format: "png", FPS: 24, Audio: "off"}}
	s.settings = filepath.Join(dir, "settings.json")
	s.keys = map[string]string{"shot": "F3", "video": "F4", "pause": "F5"}
	icon := assets.Icon()
	s.installTray(icon)
	if s.tray == nil {
		t.Fatal("unable to create tray icon")
	}
	tray := s.tray
	t.Cleanup(func() { mygo.RunOnMain(func() { s.desk.suspend(); tray.Destroy(); s.tray = nil }) })
	tray.SetMenu(s.trayMenu())
	var win *mygo.Window
	mygo.RunOnMain(func() {
		s.desk = newDashboard(s)
		s.desk.page.Set("home")
		s.bar = ui.NewSignal(&controlState{})
		win = mygo.NewWindow(mygo.WindowOptions{Width: 824, Height: 578, Frameless: true, SkipTaskbar: true, Hidden: true, DisableFocus: true, DisableShadow: true, Content: ui.View(s.desk.view)})
		win.SetOpacity(0)
		win.SetIgnoreMouseEvents(true)
		s.main = win
		s.tools = mygo.NewWindow(mygo.WindowOptions{Hidden: true, SkipTaskbar: true, DisableFocus: true, Content: ui.View(s.controlView)})
		t.Cleanup(win.OnClose(s.closeMain))
		win.ShowInactive()
		win.Close()
	})
	if win.IsDestroyed() || win.IsVisible() {
		t.Fatal("close did not hide the window")
	}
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
	if !win.IsVisible() {
		t.Fatal("failed to wake tray window")
	}
	mygo.RunOnMain(func() {
		if s.desk.page.Peek() != "settings" {
			t.Error("settings did not open")
		}
		o := s.config().Options
		o.CloseToTray = false
		s.desk.save(o)
		if s.config().Options.CloseToTray {
			t.Error("close preference not saved")
		}
		o.CloseToTray = true
		s.desk.save(o)
	})
	// A global shortcut may run while the main window is behind another
	// application. The Start button also needs to recover on a manual reopen.
	for _, tc := range []struct {
		prior mainVisibility
		area  string
		out   Result
	}{
		{unfocused, "region", Result{Message: "图片已复制到剪贴板"}},
		{foreground, "region", out},
		{foreground, "full", Result{}}, // Esc
	} {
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
		mygo.RunOnMain(func() {
			if s.desk.page.Peek() != "home" || s.desk.toast.Peek() != "" {
				t.Error("stale result on reopen")
			}
		})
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
