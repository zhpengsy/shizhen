package app

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/windows"

	"jietuluping/internal/desktop"
	"jietuluping/internal/media"
	"jietuluping/internal/movie"
	"jietuluping/internal/ocr"
	"jietuluping/internal/worker"
)

func runHelper(capture captureFunc) bool {
	if len(os.Args) >= 2 && os.Args[1] == worker.Editor {
		// Resolve the shared settings before the editor sets its own app name.
		mygo.App.SetName(appName)
		if path, err := settingsPath(); err == nil {
			mygo.App.WhenReady(func() { followEditorTheme(path) })
		}
		movie.Run(os.Args[2:])
		return true
	}
	if len(os.Args) != 2 {
		return false
	}
	switch os.Args[1] {
	case worker.Capture, worker.Posters, worker.Filmstrip, worker.OCR:
	default:
		return false
	}
	for _, f := range []*os.File{os.Stdin, os.Stdout} {
		if kind, err := windows.GetFileType(windows.Handle(f.Fd())); err != nil || kind != windows.FILE_TYPE_PIPE {
			return true
		}
	}
	if os.Args[1] == worker.OCR {
		_ = json.NewEncoder(os.Stdout).Encode(ocr.ReadRequest(os.Stdin))
		return true
	}
	in, out := json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)
	if os.Args[1] == worker.Posters {
		writePosters(in, out)
		return true
	}
	if os.Args[1] == worker.Filmstrip {
		movie.WriteFilmstrip(in, out)
		return true
	}
	var req captureRequest
	if in.Decode(&req) != nil || (req.Kind != "shot" && req.Kind != "video") ||
		!req.Options.valid() || !filepath.IsAbs(req.Folder) ||
		req.Source != "" && (!media.IsScreenshot(req.Source) || !media.IsCaptureName(req.Source)) {
		return true
	}
	j := newJob(req.Kind, req.Source, config{Options: req.Options, Folder: req.Folder}, req.Cursor)
	j.keys = req.Keys
	defer j.stop()
	s := &Studio{job: j, cfg: j.config, keys: j.keys}
	s.report = func(ev workerEvent) {
		if ev.OpenMain {
			// The mouse click belongs to the floating bar in this process.
			desktop.AllowForeground(os.Getppid())
		}
		if out.Encode(ev) != nil {
			j.stop()
		}
	}
	mygo.App.SetName(appName)
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnBeforeQuit(s.beforeQuit)
	var result Result
	mygo.App.WhenReady(func() {
		mygo.Theme.SetSource(themeSource(req.Options.Theme))
		s.bar = ui.NewSignal(&controlState{})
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
	// A previous version of the tray may still be running after an upgrade.
	// It will not read a pixel payload after the final status event.
	if result.Pin != nil && !req.CanPin {
		result = Result{Error: "请从托盘退出并重新启动拾帧，然后再使用贴图"}
	}
	if out.Encode(workerEvent{Result: &result}) == nil && result.Pin != nil {
		// Send tightly packed RGBA directly, with no base64 copy or temp file.
		_, _ = os.Stdout.Write(result.Pin.pixels.Pix)
	}
	return true
}

type captureRequest struct {
	Kind, Source, Folder string
	CanPin               bool
	Options              Options
	Keys                 map[string]string
	Cursor               mygo.Point
	Ready                time.Time
}

func readPinPixels(p *pinImage, in *json.Decoder, pipe io.Reader) error {
	if !media.ValidImageSize(image.Config{Width: p.Size.X, Height: p.Size.Y}) || p.Frame.Empty() {
		return errors.New("贴图尺寸无效")
	}
	// Decode can read ahead into the binary body. Consume exactly the LF
	// emitted by Encoder.Encode, since any pixel byte can be whitespace.
	r := io.MultiReader(in.Buffered(), pipe)
	var sep [1]byte
	if _, err := io.ReadFull(r, sep[:]); err != nil || sep[0] != '\n' {
		return errors.New("贴图数据格式无效")
	}
	img := image.NewRGBA(image.Rectangle{Max: p.Size})
	if _, err := io.ReadFull(r, img.Pix); err != nil {
		return errors.New("贴图数据不完整，请重新截图")
	}
	p.pixels = img
	return nil
}

type workerEvent struct {
	Recording, Paused, Scrolling, Saving bool
	OpenMain                             bool `json:",omitempty"`
	Result                               *Result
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
			mygo.RunOnMain(func() { s.focusCapture(j) })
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
	cmd, err := worker.Command(context.Background(), worker.Capture)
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
	desktop.AllowForeground(cmd.Process.Pid)
	done := make(chan struct{})
	defer close(done)
	out, in := json.NewEncoder(input), json.NewDecoder(output)
	req := captureRequest{Kind: j.kind, Source: j.source, Folder: j.config.Folder, Options: j.config.Options,
		Keys: j.keys, Cursor: j.cursor, Ready: ready, CanPin: true}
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
				if result.Pin != nil {
					if err := readPinPixels(result.Pin, in, output); err != nil {
						result = &Result{Error: err.Error()}
					}
				}
				break
			}
			if ev.OpenMain {
				// A button click is not a recording state transition.
				mygo.RunOnMain(func() {
					if s.active() == j {
						s.openRecordingHome()
					}
				})
				continue
			}
			j.recording.Store(ev.Recording)
			j.paused.Store(ev.Paused)
			j.saving.Store(ev.Saving)
			j.scrolling.Store(ev.Scrolling)
			mygo.RunOnMain(func() { s.updateTray("") })
		}
	}
	_ = input.Close()
	_ = output.Close()
	_ = cmd.Wait()
	if result != nil {
		return *result, true
	}
	return Result{Error: "捕获进程异常退出，请重试"}, true
}
