package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/windows"
)

// Both helpers use the installed executable. The tray keeps the instance
// lock, settings and global hotkeys. Only small control messages and
// results cross the capture pipe. A frozen desktop stays in its renderer.
const (
	captureArg = "--shizhen-capture"
	posterArg  = "--shizhen-posters"
)

func helper(ctx context.Context, arg string) (*exec.Cmd, error) {
	path, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, path, arg)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	return cmd, nil
}

func runHelper(capture captureFunc) bool {
	if len(os.Args) != 2 || (os.Args[1] != captureArg && os.Args[1] != posterArg) {
		return false
	}
	for _, f := range []*os.File{os.Stdin, os.Stdout} {
		if kind, err := windows.GetFileType(windows.Handle(f.Fd())); err != nil || kind != windows.FILE_TYPE_PIPE {
			return true
		}
	}
	in, out := json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)
	if os.Args[1] == posterArg {
		writePosters(in, out)
		return true
	}
	var req captureRequest
	if in.Decode(&req) != nil || (req.Kind != "shot" && req.Kind != "video") ||
		!req.Options.valid() || !filepath.IsAbs(req.Folder) ||
		req.Source != "" && (!isScreenshot(req.Source) || !captureFile.MatchString(req.Source)) {
		return true
	}
	j := newJob(req.Kind, req.Source, config{Options: req.Options, Folder: req.Folder}, req.Cursor)
	j.keys = req.Keys
	defer j.stop()
	s := &Studio{job: j, cfg: j.config, keys: j.keys}
	s.report = func(ev workerEvent) {
		if out.Encode(ev) != nil {
			j.stop()
		}
	}
	mygo.App.SetName(appName)
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnBeforeQuit(s.beforeQuit)
	var result Result
	mygo.App.WhenReady(func() {
		mygo.Theme.SetSource(mygo.ThemeLight)
		s.bar = ui.NewSignal(&ToolState{})
		// Let MyGo prepare D3D on the small controller while we read the
		// screen. Otherwise the first desktop-sized frame is drawn twice.
		if os.Getenv("MYGO_GPU") != "0" {
			s.ensureTools()
		}
		go s.readControls(j, in)
		go func() {
			r := s.performCapture(j, req.Ready, capture)
			mygo.RunOnMain(func() {
				result = r
				s.mu.Lock()
				s.job = nil
				s.mu.Unlock()
				if s.tools != nil {
					s.tools.Destroy()
				}
				s.Quit()
			})
		}()
	})
	if err := mygo.App.Run(); err != nil {
		result.Error = err.Error()
	}
	s.report(workerEvent{Result: &result})
	return true
}

type captureRequest struct {
	Kind, Source, Folder string
	Options              Options
	Keys                 map[string]string
	Cursor               mygo.Point
	Ready                time.Time
}

type workerEvent struct {
	Recording, Paused, Scrolling bool
	Result                       *Result
}

// EOF also stops an orphaned recording, allowing the encoder to finalize.
func (s *Studio) readControls(j *job, in *json.Decoder) {
	defer j.stop()
	for {
		var op string
		if in.Decode(&op) != nil {
			return
		}
		switch op {
		case "stop":
			return
		case "toggle":
			select {
			case j.toggle <- struct{}{}:
			default:
			}
		case "finish":
			s.FinishScroll()
		case "focus":
			mygo.RunOnMain(func() {
				if s.active() == j {
					s.activate(false)
				}
			})
		}
	}
}

func (j *job) sendControls(out *json.Encoder, done <-chan struct{}) {
	for {
		var op string
		select {
		case <-done:
			return
		case <-j.ctx.Done():
			_ = out.Encode("stop")
			return
		case <-j.toggle:
			op = "toggle"
		case <-j.finishScroll:
			op = "finish"
		case <-j.focus:
			op = "focus"
		}
		if out.Encode(op) != nil {
			return
		}
	}
}

// Never use the recording context to kill the process. Stop is a request
// to save, and the last event arrives only after the file is finalized.
// If Start fails it is safe to fall back to an in-process capture.
func (s *Studio) runCaptureWorker(j *job, ready time.Time) (Result, bool) {
	cmd, err := helper(context.Background(), captureArg)
	if err != nil {
		return Result{}, false
	}
	input, err := cmd.StdinPipe()
	if err != nil {
		return Result{}, false
	}
	defer input.Close()
	output, err := cmd.StdoutPipe()
	if err != nil {
		return Result{}, false
	}
	defer output.Close()
	if err = cmd.Start(); err != nil {
		return Result{}, false
	}
	// Pass on the right to focus the picker after the user's shortcut.
	borderUser.NewProc("AllowSetForegroundWindow").Call(uintptr(cmd.Process.Pid))
	done := make(chan struct{})
	defer close(done)
	out, in := json.NewEncoder(input), json.NewDecoder(output)
	req := captureRequest{Kind: j.kind, Source: j.source, Folder: j.config.Folder, Options: j.config.Options,
		Keys: j.keys, Cursor: j.cursor, Ready: ready}
	var result *Result
	if err = out.Encode(req); err == nil {
		go j.sendControls(out, done)
		for {
			var ev workerEvent
			if err = in.Decode(&ev); err != nil {
				break
			}
			if ev.Result != nil {
				result = ev.Result
				break
			}
			j.recording.Store(ev.Recording)
			j.paused.Store(ev.Paused)
			j.scrolling.Store(ev.Scrolling)
			mygo.RunOnMain(func() { s.updateTray("") })
		}
	}
	_ = input.Close()
	_ = cmd.Wait()
	if result != nil {
		return *result, true
	}
	return Result{Error: "捕获进程异常退出，请重试"}, true
}
