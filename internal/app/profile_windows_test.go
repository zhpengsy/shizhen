package app

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/desktop"
	"jietuluping/internal/picker"
	"jietuluping/internal/testkit"
)

// Exercise the resident CPU path in a dedicated process. No hotkeys,
// desktop pixels, clipboard, tray registration or persistent preferences.
func TestNativeCaptureSoak(t *testing.T) {
	batches, _ := strconv.Atoi(os.Getenv("SHIZHEN_SOAK"))
	if !testkit.Native() || batches < 1 || os.Getenv("MYGO_GPU") != "0" {
		t.Skip("set SHIZHEN_NATIVE_TEST=1, MYGO_GPU=0 and SHIZHEN_SOAK to the number of batches of ten")
	}
	s := &Studio{cfg: testConfig(t.TempDir())}
	s.cfg.Options.Copy = false
	t.Setenv("SHIZHEN_PROFILE_TOOL", "cursor")
	var warm testkit.Usage
	for batch := 1; batch <= batches; batch++ {
		for range 10 {
			j := newJob("shot", "", s.config(), mygo.Point{})
			s.mu.Lock()
			s.job = j
			s.mu.Unlock()
			out := s.executeCapture(j, time.Time{}, testCapture)
			j.stop()
			if out.Error != "" || out.Message == "" {
				t.Fatal(out)
			}
			mygo.RunOnMain(func() { s.finishCapture(inTray, out) })
		}
		// Allow the normal idle release to run, without forcing a GC here.
		time.Sleep(1800 * time.Millisecond)
		u, err := testkit.Resources()
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("after %d selections: %v", batch*10, u)
		if batch == 1 {
			warm = u
		} else if u.GDI > warm.GDI+8 || u.USER > warm.USER+8 || u.Handles > warm.Handles+32 || u.Heap > warm.Heap+12<<20 {
			t.Errorf("resources did not settle, first batch: %v", warm)
		}
	}
}

func TestNativeProfile(t *testing.T) {
	if testStudio == nil || os.Getenv("SHIZHEN_PROFILE") != "1" || !mygo.App.WasOpenedAtLogin() {
		t.Skip("requires a separate native login test process")
	}
	s := testStudio
	dir := t.TempDir()
	s.cfg = testConfig(dir)
	s.cfg.Options.GPU = os.Getenv("SHIZHEN_PROFILE_GPU") == "1"
	s.cfg.Options.Copy = false
	r := image.Rect(0, 0, 1920, 1080)
	mixed := os.Getenv("SHIZHEN_TEST_DIR")
	if mixed != "" {
		layout, err := desktop.Current(true)
		if err != nil {
			t.Fatal(err)
		}
		r = layout.Bounds
		data, err := os.ReadFile(filepath.Join(mixed, "pattern.mp4"))
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, "拾帧_20231204_120101_222.mp4"), data, 0600); err != nil {
			t.Fatal(err)
		}
		testkit.SaveGIF(t, dir)
		for range 2 {
			if _, err := saveScreenshot(dir, testkit.Pattern(1920, 1080), s.cfg.Options, false); err != nil {
				t.Fatal(err)
			}
		}
		debug.FreeOSMemory()
	}
	t.Logf("picker bounds %v, GPU %t", r, s.cfg.Options.GPU)
	s.cfg.Shortcuts = map[string]string{"shot": "off", "video": "off", "pause": "off"}
	mygo.RunOnMain(s.setup)
	if s.tray == nil || s.main != nil || s.tools != nil {
		t.Fatal("expected tray")
	}
	t.Logf("pid %d", os.Getpid())
	time.Sleep(time.Second)
	t.Log("startup in tray", testkit.WorkingSet())
	mygo.RunOnMain(func() {
		s.ensureMain()
		s.main.SetOpacity(0)
		s.main.SetIgnoreMouseEvents(true)
		s.main.SetSkipTaskbar(true)
		s.desk.open(false)
		s.main.ShowInactive()
	})
	time.Sleep(time.Second)
	if mixed != "" {
		ready := false
		for range 80 {
			mygo.RunOnMain(func() {
				ready = len(s.desk.posters) == 4
				for _, p := range s.desk.posters {
					if p.Peek() == nil {
						ready = false
					}
				}
			})
			if ready {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		if !ready {
			t.Fatal("missing poster")
		}
	}
	t.Log("gallery", testkit.WorkingSet())
	mygo.RunOnMain(s.hideToTray)
	time.Sleep(1700 * time.Millisecond)
	t.Log("idle after gallery", testkit.WorkingSet())
	mygo.RunOnMain(func() {
		if s.main != nil || s.tools != nil {
			t.Error("idle tray retained a window")
		}
	})
	tools := []string{"cursor", "pen", "mosaic"}
	if os.Getenv("SHIZHEN_PROFILE_BURST") == "1" {
		for range 7 {
			tools = append(tools, "cursor")
		}
	}
	for _, tool := range tools {
		t.Setenv("SHIZHEN_PROFILE_TOOL", tool)
		t.Setenv("SHIZHEN_PROFILE_BEGIN", time.Now().Format(time.RFC3339Nano))
		j := newJob("shot", "", s.config(), mygo.Point{})
		s.mu.Lock()
		s.job = j
		s.mu.Unlock()
		out := s.executeCapture(j, time.Time{}, testCapture)
		j.stop()
		mygo.RunOnMain(func() { s.finishCapture(inTray, out) })
		if out.Error != "" || out.Message == "" {
			t.Fatalf("profile %s: %+v", tool, out)
		}
		t.Log(tool, out.Message)
		if os.Getenv("MYGO_GPU") != "0" {
			t.Log("after worker exit", testkit.WorkingSet())
		}
	}
	time.Sleep(1900 * time.Millisecond)
	t.Log("after idle release", testkit.WorkingSet())
	mygo.RunOnMain(func() {
		s.ensureMain()
		s.main.SetOpacity(0)
		s.main.SetIgnoreMouseEvents(true)
		s.main.SetSkipTaskbar(true)
		s.desk.open(true)
		s.main.ShowInactive()
		if s.desk.page.Peek() != "settings" || s.desk.stopLoading != nil {
			t.Error("unexpected settings load")
		}
		s.hideToTray()
	})
}

// This is the ONLY capture path in the subprocess of a test binary.
// It exercises the real event loop, without reading a desktop or clipboard.
func testCapture(s *Studio, j *job) (Result, error) {
	tool := os.Getenv("SHIZHEN_PROFILE_TOOL")
	switch tool {
	case "cursor", "pen", "mosaic":
	case "controls":
		return testControls(s, j)
	case "pin":
		j.layout.Bounds = image.Rect(-480, -160, 0, 160)
		j.screen.Work = j.layout.Bounds
		return j.pinSelection(testkit.Pattern(480, 320), picker.Selection{Rect: image.Rect(65, 42, 426, 270)}, false), nil
	default:
		return Result{}, fmt.Errorf("unknown synthetic tool")
	}
	r := image.Rect(0, 0, 1920, 1080)
	if os.Getenv("SHIZHEN_TEST_DIR") != "" {
		layout, err := desktop.Current(true)
		if err != nil {
			return Result{}, err
		}
		r = layout.Bounds
	}
	ready := make(chan time.Duration, 1)
	var w *mygo.Window
	var e *picker.Editor
	var openErr error
	src := testkit.Pattern(r.Dx(), r.Dy())
	start := time.Now()
	mygo.RunOnMain(func() {
		e = picker.New(picker.State{Kind: "shot", Full: true}, src, nil, nil)
		w = mygo.NewWindow(mygo.WindowOptions{Hidden: true, DisableFocus: true, Frameless: true, DisableShadow: true, DisableResize: true,
			SkipTaskbar: true, IgnoreMouseEvents: true, Width: 320, Height: 200, Content: ui.View(func() {
				e.View()
				if tool == "cursor" {
					return
				}
				var began time.Time
				var index int
				ui.OnFrame(func(_ ui.Frame) bool {
					index++
					if index == 1 {
						e.Command(tool)
						if tool == "mosaic" {
							e.Command("brush")
						}
					}
					if index == 5 {
						began = time.Now()
						e.Pointer(ui.PointerEvent{Kind: ui.PointerPress, X: 10, Y: 420, Clicks: 1})
					}
					if index >= 5 && index < 65 {
						e.Pointer(ui.PointerEvent{Kind: ui.PointerMove, X: 10 + float32(index-5)*30, Y: 420 + float32(index%6)*8})
					}
					if index == 65 {
						ready <- time.Since(began)
						return false
					}
					return true
				})
			})})
		w.SetOpacity(0)
		if err := desktop.PlacePicker(w, r); err != nil {
			openErr = err
			return
		}
		w.ShowInactive()
	})
	defer mygo.RunOnMain(func() {
		w.Destroy()
		e.Release()
	})
	if openErr != nil {
		return Result{}, openErr
	}
	timing := fmt.Sprintf("pid %d show %v", os.Getpid(), time.Since(start))
	if began, err := time.Parse(time.RFC3339Nano, os.Getenv("SHIZHEN_PROFILE_BEGIN")); err == nil {
		timing += fmt.Sprintf(", including launch and synthetic pixels %s", time.Since(began))
	}
	if tool == "cursor" {
		time.Sleep(220 * time.Millisecond)
	} else {
		select {
		case dur := <-ready:
			timing += fmt.Sprintf(", 60 synthetic %s frames in %s", tool, dur)
		case <-time.After(6 * time.Second):
			return Result{}, fmt.Errorf("no frames for %s", tool)
		}
	}
	return Result{Message: timing + " " + testkit.WorkingSet()}, nil
}

func testControls(s *Studio, j *job) (Result, error) {
	timeout := time.After(4 * time.Second)
	mygo.RunOnMain(s.ensureTools)
	if j.kind == "video" {
		j.recording.Store(true)
		s.updateTray("")
		for _, paused := range []bool{true, false} {
			select {
			case <-j.toggle:
				j.paused.Store(paused)
				s.updateTray("")
				if paused {
					mygo.RunOnMain(s.openRecordingHome)
				}
			case <-timeout:
				return Result{}, fmt.Errorf("toggle timeout")
			}
		}
		select {
		case <-j.ctx.Done():
			j.saving.Store(true)
			s.updateTray("")
			return Result{Name: "done.mp4"}, nil
		case <-timeout:
			return Result{}, fmt.Errorf("stop timeout")
		}
	}
	j.scrolling.Store(true)
	s.updateTray("")
	select {
	case <-j.finishScroll:
		return Result{Name: "long.png"}, nil
	case <-timeout:
		return Result{}, fmt.Errorf("finish timeout")
	}
}

func TestCaptureWorkerControls(t *testing.T) {
	if testStudio == nil {
		t.Skip("requires MyGo event loop")
	}
	t.Setenv("SHIZHEN_PROFILE_TOOL", "controls")
	for _, kind := range []string{"video", "shot"} {
		t.Run(kind, func(t *testing.T) {
			j := newJob(kind, "", testConfig(t.TempDir()), mygo.Point{})
			defer j.stop()
			s := &Studio{job: j, cfg: j.config}
			if kind == "video" {
				attachRecordingDashboard(t, s)
			}
			done := make(chan Result, 1)
			go func() { r, _ := s.runCaptureWorker(j, time.Time{}); done <- r }()
			check := func(ready func() bool) {
				t.Helper()
				for range 500 {
					if ready() {
						return
					}
					select {
					case r := <-done:
						t.Fatalf("early exit %+v", r)
					case <-time.After(10 * time.Millisecond):
					}
				}
				t.Fatal("status timeout")
			}
			want := "long.png"
			if kind == "video" {
				check(j.recording.Load)
				s.Pause()
				check(func() bool { return j.paused.Load() && s.main.IsVisible() })
				mygo.RunOnMain(func() {
					if !j.homeOpened || s.desk.page.Peek() != "home" || s.desk.recording.Peek() != recPaused || !j.recording.Load() {
						t.Error("opening home from the worker lost the paused recording")
					}
					// Starting the editor hides the dashboard. Saving must not raise it.
					s.hideToTray()
				})
				s.Pause()
				check(func() bool { return !j.paused.Load() })
				s.shortcut("video")
				want = "done.mp4"
			} else {
				check(j.scrolling.Load)
				s.shortcut("shot")
			}
			select {
			case r := <-done:
				if r.Name != want || r.Error != "" || kind == "video" && !j.saving.Load() {
					t.Fatal(r)
				}
				if kind == "video" {
					mygo.RunOnMain(func() { s.finishCapture(foreground, r) })
					if s.main.IsVisible() {
						t.Fatal("recording completion covered the editor")
					}
				}
			case <-time.After(5 * time.Second):
				t.Fatal("worker did not exit")
			}
		})
	}
}
