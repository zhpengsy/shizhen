// 拾帧 is a Windows desktop capture tool built with MyGo.
package main

import (
	"context"
	"embed"
	"errors"
	"image"
	"io/fs"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
)

const appName = "拾帧"

//go:generate go run ./cmd/resource
//go:embed web assets/NOTICES.txt
var files embed.FS

var (
	toolsChanged = mygo.NewEvent[ToolState]("tools")
	completed    = mygo.NewEvent[Result]("completed")
)

type Result struct {
	Name    string `json:"name"`
	Message string `json:"message"`
	Warning string `json:"warning"`
	Error   string `json:"error"`
}

type ToolState struct {
	Stage      string         `json:"stage"`
	Kind       string         `json:"kind"`
	GIF        bool           `json:"gif,omitempty"`
	Seconds    int            `json:"seconds"`
	Width      int            `json:"width"`
	Height     int            `json:"height"`
	Screens    []PickerScreen `json:"screens,omitempty"`
	Windows    []PickerRect   `json:"windows,omitempty"`
	Cursor     *PickerPoint   `json:"cursor,omitempty"`
	Paused     bool           `json:"paused"`
	StopKey    string         `json:"stopKey"`
	PauseKey   string         `json:"pauseKey"`
	Picker     int            `json:"picker"`
	Full       bool           `json:"full"`
	Existing   bool           `json:"existing"`
	Copy       bool           `json:"copy"`
	ScrollPick bool           `json:"scrollPick"`
	Long       bool           `json:"long"`
	Hint       string         `json:"hint"`
	Warning    bool           `json:"warning"`
	AutoScroll bool           `json:"autoScroll"`
	ScrollFull bool           `json:"scrollFull"`
}

type State struct {
	Options       Options           `json:"options"`
	Folder        string            `json:"folder"`
	Keys          map[string]string `json:"keys"`
	Shortcuts     map[string]string `json:"shortcuts"`
	Defaults      map[string]string `json:"defaults"`
	TrayAvailable bool              `json:"trayAvailable"`
	OpenAtLogin   bool              `json:"openAtLogin"`
}

type Studio struct {
	main, tools *mygo.Window
	tray        *mygo.Tray
	editingKey  atomic.Bool
	settings    string
	ready       chan struct{}
	once        sync.Once

	// Never call a MyGo window method under this mutex. A shortcut or
	// OnClose callback on the main thread may be waiting for the same lock.
	mu         sync.Mutex
	cfg        config
	keys       map[string]string
	job        *job
	quitting   bool
	frozen     []byte
	nextPicker int
}

type job struct {
	ctx          context.Context
	stop         context.CancelFunc
	toggle       chan struct{}
	selection    chan selection
	prepared     chan bool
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
	if !mygo.WebViewAvailable() {
		return errors.New("请先安装 Microsoft Edge WebView2 运行时。")
	}
	cfg, path, err := loadConfig()
	if err != nil {
		return err
	}
	web, err := fs.Sub(files, "web")
	if err != nil {
		return err
	}
	mygo.SetFrontend(web)
	s := &Studio{cfg: cfg, settings: path, ready: make(chan struct{})}
	mygo.Protocol.HandleFunc("captures", s.serve)
	mygo.Bind(s)
	mygo.App.WhenReady(s.setup)
	return mygo.App.Run()
}

func (s *Studio) setup() {
	mygo.Theme.SetSource(mygo.ThemeLight)
	s.main = mygo.NewWindow(mygo.WindowOptions{
		Title: appName, Width: 824, Height: 578, MinWidth: 680, MinHeight: 510,
		TitleBarStyle: mygo.TitleBarHidden, TitleBarHeight: 48, HideWindowButtons: true,
		BackgroundColor: "#ffffff", Hidden: true,
	})
	s.tools = mygo.NewWindow(mygo.WindowOptions{
		Title: appName + " · 捕获", Width: 260, Height: 52, Frameless: true, Hidden: true,
		DisableResize: true, DisableMaximize: true, DisableMinimize: true, AlwaysOnTop: true,
		DisableShadow: true, SkipTaskbar: true, Transparent: true,
	})
	icon, _ := files.ReadFile("web/icon.png")
	_ = s.main.SetIcon(icon)
	_ = s.tools.SetIcon(icon)
	s.bindShortcuts(mygo.GlobalShortcut)
	s.installTray(icon)
	s.tools.Page().SetMemoryTarget(mygo.MemoryLow)
	s.main.OnClose(s.closeMain)
	s.tools.OnClose(s.closeTools)
	mygo.App.OnBeforeQuit(s.beforeQuit)
	mygo.App.OnWillQuit(s.cleanup)
	mygo.App.OnSecondInstance(func(_ []string, _ string) { s.activate(false) })
	mygo.App.OnNotificationClick(func(_ string) { s.activate(false) })
	mygo.Screen.OnDisplaysChanged(func() {
		if j := s.active(); j != nil {
			j.stop()
		}
	})
	if s.tray != nil && mygo.App.WasOpenedAtLogin() {
		s.main.OnReadyToShow(func() {
			if !s.main.IsVisible() {
				s.sleepMain()
			}
		})
	} else {
		s.main.OnReadyToShow(s.main.Show)
	}
	s.tools.Page().LoadURL("/tools.html")
	s.main.Page().LoadURL("/")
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
	s.main.Page().Resume()
	s.main.Page().SetMemoryTarget(mygo.MemoryNormal)
	if s.main.IsMinimized() {
		s.main.Restore()
	}
	s.main.Show()
	s.main.Focus()
}

func (s *Studio) State() State {
	s.mu.Lock()
	c, keys := s.cfg, s.keys
	s.mu.Unlock()
	out := State{Folder: c.Folder, Options: c.Options, Keys: keys, Shortcuts: c.Shortcuts}
	out.TrayAvailable = s.tray != nil
	out.OpenAtLogin = mygo.App.OpenAtLogin()
	out.Defaults = make(map[string]string, len(shortcuts))
	for _, spec := range shortcuts {
		out.Defaults[spec.action] = spec.primary
	}
	return out
}
func (s *Studio) Notices() string {
	data, _ := files.ReadFile("assets/NOTICES.txt")
	return string(data)
}

func (s *Studio) ToolsReady() { s.once.Do(func() { close(s.ready) }) }

// The editor decodes the new image while the native window stays hidden.
// Ignore callbacks from a previous picker, including a long shot's first pass.
func (s *Studio) PickerReady(id int, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.job; j != nil && id != 0 && j.picker == id && j.prepared != nil {
		select {
		case j.prepared <- ok:
		default:
		}
	}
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
	c := s.config()
	if kind == "scroll" {
		kind = "shot"
		c.Options.ShotArea = "scroll"
	}
	if kind != "shot" && kind != "video" {
		return errors.New("无效的捕获模式")
	}
	area := c.Options.ShotArea
	if kind == "video" {
		area = c.Options.VideoArea
	}
	layout, err := desktopLayout(source == "" && area != "full")
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	j := &job{ctx: ctx, stop: cancel, source: source, selection: make(chan selection, 1), toggle: make(chan struct{}, 1),
		finishScroll: make(chan struct{}, 1),
		kind:         kind, config: c, layout: layout, screen: layout.screens[0]}
	s.mu.Lock()
	if s.job != nil || s.quitting {
		s.mu.Unlock()
		cancel()
		return errors.New("请先完成当前截图或录屏")
	}
	j.keys = s.keys
	s.job = j
	s.mu.Unlock()
	go s.run(j)
	return nil
}

func (s *Studio) run(j *job) {
	defer j.stop()
	var previous mainVisibility
	mygo.RunOnMain(func() { previous = s.beginCapture() })
	var out Result
	var err error
	select {
	case <-s.ready:
		// A tray shortcut has no main window to wait for.
		if previous != inTray && previous != minimized {
			err = wait(j.ctx, 150*time.Millisecond)
		}
		if err == nil && j.ctx.Err() == nil {
			out, err = s.capture(j)
		}
	case <-time.After(5 * time.Second):
		err = errors.New("控制窗口加载超时，请重新启动拾帧")
	case <-j.ctx.Done():
	}
	s.tools.Hide()
	if j.kind == "video" {
		s.tools.SetContentProtection(false)
	}
	_ = toolsChanged.Emit(s.tools, ToolState{Stage: "hidden"})
	if err != nil && !errors.Is(err, context.Canceled) {
		out.Error = err.Error()
	}
	mygo.RunOnMain(func() { s.finishCapture(previous, out) })
}

func wait(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}
