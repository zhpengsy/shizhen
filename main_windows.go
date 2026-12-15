// 拾帧 is a Windows desktop capture tool built with MyGo.
package main

import (
	"context"
	"embed"
	"errors"
	"image"
	"os"
	"runtime"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/windows"
)

const appName = "拾帧"

//go:generate go run ./cmd/resource
//go:embed assets
var files embed.FS

type Result struct {
	Name    string
	Message string
	Warning string
	Error   string
	Pin     *pinImage `json:",omitempty"`
}

type ToolState struct {
	Stage      string
	Kind       string
	GIF        bool
	Seconds    int
	Width      int
	Height     int
	Screens    []PickerScreen
	Windows    []PickerRect
	Cursor     *PickerPoint
	Paused     bool
	StopKey    string
	PauseKey   string
	Picker     int
	Full       bool
	Existing   bool
	Copy       bool
	Long       bool
	Hint       string
	Warning    bool
	AutoScroll bool
	ScrollFull bool
}

type Studio struct {
	main, tools   *mygo.Window
	tray          *mygo.Tray
	editingKey    atomic.Bool
	settings      string
	desk          *dashboard
	bar           *ui.Signal[*ToolState]
	pickerWindow  *mygo.Window
	pins          []*desktopPin
	idleTimer     *time.Timer
	lastBounds    mygo.Rectangle
	lastMaximized bool
	report        func(workerEvent)

	// Never call a MyGo window method under this mutex. A shortcut or
	// OnClose callback on the main thread may be waiting for the same lock.
	mu         sync.Mutex
	cfg        config
	keys       map[string]string
	job        *job
	quitting   bool
	nextPicker int
}

type job struct {
	ctx          context.Context
	stop         context.CancelFunc
	toggle       chan struct{}
	focus        chan struct{}
	cursor       mygo.Point
	selection    chan selection
	finishScroll chan struct{}
	scrolling    atomic.Bool
	allowScroll  bool
	picker       int
	size         image.Point
	source       string
	kind         string
	config       config
	layout       captureLayout
	screen       monitor
	videoRect    image.Rectangle
	keys         map[string]string
	recording    atomic.Bool
	paused       atomic.Bool
}

func main() {
	if runHelper((*Studio).capture) {
		return
	}
	if err := launch(); err != nil {
		title, _ := windows.UTF16PtrFromString(appName)
		msg, _ := windows.UTF16PtrFromString("无法启动拾帧。\n" + err.Error())
		_, _ = windows.MessageBox(0, msg, title, windows.MB_OK|windows.MB_ICONERROR)
	}
}

func launch() error {
	mygo.App.SetName(appName)
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	cfg, path, err := loadConfig()
	if err != nil {
		return err
	}
	s := &Studio{cfg: cfg, settings: path}
	mygo.App.WhenReady(s.setup)
	return mygo.App.Run()
}

// Pick the renderer once, before MyGo mounts any native views. The
// process-local override never changes a Windows or user setting.
func (s *Studio) setup() {
	if _, specified := os.LookupEnv("MYGO_GPU"); !specified && !s.cfg.Options.GPU {
		_ = os.Setenv("MYGO_GPU", "0")
	}
	mygo.Theme.SetSource(mygo.ThemeLight)
	s.desk = newDashboard(s)
	s.bar = ui.NewSignal(&ToolState{})
	// Closing the last native surface should leave the tray and shortcuts live.
	mygo.App.OnWindowAllClosed(func() {})
	icon, _ := files.ReadFile("assets/icon.png")
	s.bindShortcuts(mygo.GlobalShortcut)
	s.installTray(icon)
	mygo.App.OnBeforeQuit(s.beforeQuit)
	mygo.App.OnWillQuit(s.cleanup)
	mygo.App.OnSecondInstance(func(_ []string, _ string) { s.activate(false) })
	mygo.App.OnNotificationClick(func(_ string) { s.activate(false) })
	mygo.Screen.OnDisplaysChanged(func() {
		s.lastBounds = mygo.Rectangle{}
		s.lastMaximized = false
		if j := s.active(); j != nil {
			j.stop()
		}
		for _, p := range s.pins {
			p.resetSize()
		}
	})
	if s.tray == nil || !mygo.App.WasOpenedAtLogin() {
		s.ensureMain()
		s.desk.open(false)
		s.main.Show()
	}
}

// These windows own renderers even when hidden. Only create a surface
// when a user action needs it. All window pointers change on the UI thread.
func (s *Studio) ensureMain() {
	if s.main != nil {
		return
	}
	s.main = mygo.NewWindow(mygo.WindowOptions{
		Title: appName, Width: 824, Height: 578, MinWidth: 680, MinHeight: 510,
		TitleBarStyle: mygo.TitleBarHidden, TitleBarHeight: 48, HideWindowButtons: true,
		BackgroundColor: "#ffffff", Hidden: true, Content: ui.View(s.desk.view),
	})
	icon, _ := files.ReadFile("assets/icon.png")
	_ = s.main.SetIcon(icon)
	s.main.OnClose(s.closeMain)
	if s.lastBounds.Width > 0 {
		s.main.SetBounds(s.lastBounds)
	}
}

func (s *Studio) ensureTools() {
	if s.tools != nil {
		return
	}
	s.tools = mygo.NewWindow(mygo.WindowOptions{
		Title: appName + " · 捕获", Width: 260, Height: 52, Frameless: true, Hidden: true,
		DisableResize: true, DisableMaximize: true, DisableMinimize: true, AlwaysOnTop: true,
		DisableShadow: true, SkipTaskbar: true, BackgroundColor: "#17243D", Content: ui.View(s.controlView),
	})
	icon, _ := files.ReadFile("assets/icon.png")
	_ = s.tools.SetIcon(icon)
	s.tools.OnClose(s.closeTools)
}

func (s *Studio) shortcut(kind string) {
	if j := s.active(); j != nil {
		if kind == "shot" && j.scrolling.Load() {
			s.FinishScroll()
		}
		if kind == "video" && j.kind == kind {
			j.stop()
		}
		return
	}
	if err := s.Start(kind); err != nil {
		s.reportError(err)
	}
}

func (s *Studio) showMain() {
	s.ensureMain()
	if s.main.IsMinimized() {
		s.main.Restore()
	}
	s.main.Show()
	if s.lastMaximized {
		s.main.Maximize()
		s.lastMaximized = false
	}
	s.main.Focus()
}

func (s *Studio) Notices() string {
	data, _ := files.ReadFile("assets/NOTICES.txt")
	return string(data)
}

func (s *Studio) active() *job {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.job
}
func (s *Studio) Stop() {
	if j := s.active(); j != nil {
		j.stop()
	}
}
func (s *Studio) FinishScroll() {
	if j := s.active(); j != nil && j.scrolling.Load() {
		select {
		case j.finishScroll <- struct{}{}:
		default:
		}
	}
}
func (s *Studio) ToggleScroll() {
	if j := s.active(); j != nil && j.scrolling.Load() {
		select {
		case j.toggle <- struct{}{}:
		default:
		}
	}
}
func (s *Studio) Pause() {
	if j := s.active(); j != nil && j.recording.Load() {
		select {
		case j.toggle <- struct{}{}:
		default:
		}
	}
}
func (s *Studio) Start(kind string) error {
	return s.start(kind, "")
}

func (s *Studio) Edit(name string) error {
	if !captureFile.MatchString(name) || !isScreenshot(name) {
		return errors.New("请选择一张截图")
	}
	return s.start("shot", name)
}

func (s *Studio) start(kind, source string) error {
	if kind != "shot" && kind != "video" {
		return errors.New("无效的捕获模式")
	}
	j := newJob(kind, source, s.config(), mygo.Screen.CursorScreenPoint())
	s.mu.Lock()
	if s.job != nil || s.quitting {
		s.mu.Unlock()
		j.stop()
		return errors.New("请先完成当前截图或录屏")
	}
	j.keys = s.keys
	s.job = j
	s.mu.Unlock()
	go s.run(j)
	return nil
}

func newJob(kind, source string, c config, cursor mygo.Point) *job {
	ctx, cancel := context.WithCancel(context.Background())
	return &job{ctx: ctx, stop: cancel, source: source, kind: kind, config: c, cursor: cursor,
		selection: make(chan selection, 1), toggle: make(chan struct{}, 1), focus: make(chan struct{}, 1), finishScroll: make(chan struct{}, 1)}
}

func (s *Studio) run(j *job) {
	defer j.stop()
	var previous mainVisibility
	mygo.RunOnMain(func() {
		previous = s.beginCapture()
		// A new screenshot always goes back to the tray. Drop the hidden
		// dashboard before the full-desktop renderer needs the memory.
		if s.tray != nil && previous != minimized && j.kind == "shot" && j.source == "" && s.main != nil {
			s.stowMain()
			s.unloadMain()
		}
	})
	var ready time.Time
	if previous != inTray && previous != minimized {
		ready = time.Now().Add(110 * time.Millisecond)
	}
	out := s.executeCapture(j, ready, (*Studio).capture)
	mygo.RunOnMain(func() {
		if s.tools != nil {
			s.tools.Destroy()
			s.tools = nil
		}
		s.finishCapture(previous, out)
	})
}

type captureFunc func(*Studio, *job) (Result, error)

func (s *Studio) executeCapture(j *job, ready time.Time, local captureFunc) Result {
	if j.ctx.Err() != nil {
		return Result{}
	}
	// GPU drivers and Media Foundation can keep large native allocations
	// for the process lifetime. Leave CPU-only snapshots in the tray.
	if os.Getenv("MYGO_GPU") != "0" || j.kind == "video" && !j.isGIF() {
		if out, started := s.runCaptureWorker(j, ready); started {
			return out
		}
	}
	out := s.performCapture(j, ready, local)
	// Reuse the previous frame's storage if another hotkey arrives
	// before the idle timer can return the pages to Windows.
	runtime.GC()
	return out
}

func (s *Studio) performCapture(j *job, ready time.Time, capture captureFunc) Result {
	if delay := time.Until(ready); delay > 0 {
		if wait(j.ctx, delay) != nil {
			return Result{}
		}
	}
	if j.ctx.Err() != nil {
		return Result{}
	}
	out, err := capture(s, j)
	if err != nil && !errors.Is(err, context.Canceled) {
		out.Error = err.Error()
	}
	return out
}

// Screenshot buffers and large encodes can otherwise remain resident on
// the Go heap between captures. Coalesce bursts and skip active sessions.
func (s *Studio) releaseWhenIdle() {
	if s.idleTimer != nil {
		s.idleTimer.Stop()
	}
	var timer *time.Timer
	timer = time.AfterFunc(1200*time.Millisecond, func() {
		release := false
		mygo.RunOnMain(func() {
			if timer != s.idleTimer || s.active() != nil || s.quitting {
				return
			}
			s.idleTimer = nil
			s.unloadMain()
			release = true
		})
		if release {
			debug.FreeOSMemory()
		}
	})
	s.idleTimer = timer
}

func wait(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}
