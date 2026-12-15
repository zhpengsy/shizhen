package main

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"testing"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/windows"
)

// Windows 11 x64 PROCESS_MEMORY_COUNTERS_EX2, measured inside a test
// process. Test windows never take focus or receive the user's input.
func workingSet() string {
	var data struct {
		size, faults                                                          uint32
		peak, working, poolPeak, pool, nonPagedPeak, nonPaged, page, peakPage uintptr
		commit, privateWS, shared                                             uintptr
	}
	data.size = uint32(unsafe.Sizeof(data))
	ok, _, err := windows.NewLazySystemDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo").Call(
		uintptr(windows.CurrentProcess()), uintptr(unsafe.Pointer(&data)), uintptr(data.size))
	if ok == 0 {
		return err.Error()
	}
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	return fmt.Sprintf("private WS %.1f MiB  working set %.1f MiB  heap %.1f MiB  commit %.1f MiB",
		float64(data.privateWS)/1048576, float64(data.working)/1048576, float64(mem.HeapAlloc)/1048576, float64(data.commit)/1048576)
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
		layout, err := desktopLayout(true)
		if err != nil {
			t.Fatal(err)
		}
		r = layout.bounds
		data, err := os.ReadFile(filepath.Join(mixed, "pattern.mp4"))
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, "拾帧_20231204_120101_222.mp4"), data, 0600); err != nil {
			t.Fatal(err)
		}
		saveTestGIF(t, dir)
		for range 2 {
			if _, err := saveScreenshot(dir, pattern(1920, 1080), s.cfg.Options, false); err != nil {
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
	t.Log("startup in tray", workingSet())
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
	t.Log("gallery", workingSet())
	mygo.RunOnMain(s.hideToTray)
	time.Sleep(1700 * time.Millisecond)
	t.Log("idle after gallery", workingSet())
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
			t.Log("after worker exit", workingSet())
		}
	}
	time.Sleep(1900 * time.Millisecond)
	t.Log("after idle release", workingSet())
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
		j.layout.bounds = image.Rect(-480, -160, 0, 160)
		j.screen.work = j.layout.bounds
		return j.pinSelection(pattern(480, 320), selection{rect: image.Rect(65, 42, 426, 270)}, false), nil
	default:
		return Result{}, fmt.Errorf("unknown synthetic tool")
	}
	r := image.Rect(0, 0, 1920, 1080)
	if os.Getenv("SHIZHEN_TEST_DIR") != "" {
		layout, err := desktopLayout(true)
		if err != nil {
			return Result{}, err
		}
		r = layout.bounds
	}
	ready := make(chan time.Duration, 1)
	var w *mygo.Window
	var openErr error
	src := pattern(r.Dx(), r.Dy())
	start := time.Now()
	mygo.RunOnMain(func() {
		e := newEditor(ToolState{Kind: "shot", Full: true}, src, nil, nil)
		w = mygo.NewWindow(mygo.WindowOptions{Hidden: true, DisableFocus: true, Frameless: true, DisableShadow: true, DisableResize: true,
			SkipTaskbar: true, IgnoreMouseEvents: true, Width: 320, Height: 200, Content: ui.View(func() {
				e.view()
				if tool == "cursor" {
					return
				}
				e.tool = tool
				e.maskBrush = true
				var began time.Time
				var index int
				ui.OnFrame(func(_ ui.Frame) bool {
					index++
					if index == 5 {
						began = time.Now()
						e.pointer(ui.PointerEvent{Kind: ui.PointerPress, X: 10, Y: 420, Clicks: 1})
					}
					if index >= 5 && index < 65 {
						e.pointer(ui.PointerEvent{Kind: ui.PointerMove, X: 10 + float32(index-5)*30, Y: 420 + float32(index%6)*8})
					}
					if index == 65 {
						ready <- time.Since(began)
						return false
					}
					return true
				})
			})})
		w.SetOpacity(0)
		if err := placePicker(w, r); err != nil {
			openErr = err
			return
		}
		w.ShowInactive()
	})
	defer w.Destroy()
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
	return Result{Message: timing + " " + workingSet()}, nil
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
			case <-timeout:
				return Result{}, fmt.Errorf("toggle timeout")
			}
		}
		select {
		case <-j.ctx.Done():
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
			s := &Studio{job: j}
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
				check(j.paused.Load)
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
				if r.Name != want || r.Error != "" {
					t.Fatal(r)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("worker did not exit")
			}
		})
	}
}

func BenchmarkBrush(b *testing.B) {
	src := pattern(1920, 1080)
	for _, tool := range []string{"pen", "mosaic"} {
		b.Run(tool, func(b *testing.B) {
			ed := newEditor(ToolState{Kind: "shot"}, src, nil, nil)
			ed.tool, ed.maskBrush = tool, true
			b.ReportAllocs()
			var m *mark
			for i := 0; i < b.N; i++ {
				if i%120 == 0 {
					m = ed.startMark(image.Pt(0, 400))
				}
				m.extend(image.Pt(i%120*15, 400+(i%9)*2), false, src)
			}
		})
	}
}
