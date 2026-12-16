package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"runtime/debug"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/capture"
	"jietuluping/internal/desktop"
	"jietuluping/internal/media"
	"jietuluping/internal/ocr"
	"jietuluping/internal/picker"
)

func (j *job) liveRect(crop image.Rectangle) image.Rectangle {
	r, monitor := j.layout.LiveRect(crop, j.screen)
	j.screen = monitor
	return r
}

func (s *Studio) capture(j *job) (Result, error) {
	o := j.config.Options
	area := o.ShotArea
	if j.kind == "video" {
		area = o.VideoArea
	}
	layout, err := desktop.LayoutAt(j.cursor, j.source == "" && area != "full")
	if err != nil {
		return Result{}, err
	}
	j.layout, j.screen = layout, layout.Screens[0]
	if j.kind == "shot" {
		return s.screenshot(j)
	}
	if err := os.MkdirAll(j.config.Folder, 0755); err != nil {
		return Result{}, fmt.Errorf("保存目录不可用，请在设置中更改 (%w)", err)
	}
	r := j.screen.Bounds
	if o.VideoArea == "region" {
		chosen, err := s.pickVideo(j)
		if err != nil {
			return Result{}, err
		}
		r = j.liveRect(chosen)
		// The selection can be much larger than the recorded region.
		// Release the frozen desktop before allocating the video buffers.
		debug.FreeOSMemory()
	}
	r, err = capture.VideoRect(r)
	if err != nil {
		return Result{}, err
	}
	j.videoRect = r
	border, err := desktop.ShowBorder(j.screen, j.layout.Bounds, r, desktop.RecordingColor)
	if err != nil {
		return Result{}, err
	}
	defer mygo.RunOnMain(border.Close)
	if err := s.countdown(j, o.VideoDelay); err != nil {
		return Result{}, err
	}
	return s.video(j, border)
}

// Keep the temporary selection bitmap out of the recording loop.
func (s *Studio) pickVideo(j *job) (image.Rectangle, error) {
	img, err := capture.Snapshot(j.layout.Bounds, false)
	if err != nil {
		return image.Rectangle{}, err
	}
	p, err := s.pick(j, img, 0)
	return p.Rect, err
}

func pickerOptions(view func()) mygo.WindowOptions {
	return mygo.WindowOptions{
		Title: appName + " · 框选", Content: ui.View(view), Width: 320, Height: 200,
		Frameless: true, DisableResize: true, DisableMaximize: true, DisableMinimize: true,
		DisableShadow: true, Hidden: true, SkipTaskbar: true, AlwaysOnTop: true,
		BackgroundColor: "#1b2436",
	}
}

// initialHeight is the original viewport height when editing a stitched image.
func (s *Studio) pick(j *job, img image.Image, initialHeight int) (picker.Selection, error) {
	long, existing := initialHeight > 0, j.source != ""
	var targets []desktop.PickerRect
	if j.kind == "shot" && !existing && !long && j.config.Options.ShotArea != "full" {
		targets = desktop.WindowTargets(j.layout)
	}
	if err := j.ctx.Err(); err != nil {
		return picker.Selection{}, err
	}
	size := img.Bounds().Size()
	s.mu.Lock()
	s.nextPicker++
	id := s.nextPicker
	j.picker, j.size = id, size
	j.allowScroll = j.kind == "shot" && !existing && !long
	s.mu.Unlock()
	var ed *picker.Editor
	defer func() {
		mygo.RunOnMain(func() {
			if w := s.pickerWindow; w != nil {
				s.pickerWindow = nil
				w.Destroy()
			}
			if ed != nil {
				ed.Release()
			}
		})
		s.mu.Lock()
		j.picker = 0
		s.mu.Unlock()
	}()
	state := picker.State{Kind: j.kind, GIF: j.isGIF(), Picker: id,
		Existing: existing, Copy: j.config.Options.Copy, Long: long,
		Full: long || existing || (j.kind == "shot" && j.config.Options.ShotArea == "full")}
	window := j.layout.Bounds
	if existing || long {
		// The editor displays a separate image and can use the work area directly.
		window = j.screen.Work
	} else {
		state.Screens = j.layout.PickerScreens()
		if len(targets) > 0 {
			state.Windows, state.Cursor = targets, desktop.PickerCursor(window)
		}
	}
	if long && size.Y == initialHeight {
		state.Hint = "没有拼接到新内容，当前只有第一屏"
	}
	var openErr error
	mygo.RunOnMain(func() {
		if j.ctx.Err() != nil {
			return
		}
		ed = picker.New(state, img, s.Submit, j.stop)
		w := mygo.NewWindow(pickerOptions(ed.View))
		s.pickerWindow = w
		w.OnClose(s.closeTools)
		if openErr = desktop.PlacePicker(w, window); openErr == nil {
			w.Show()
			w.Focus()
		}
	})
	if openErr != nil {
		return picker.Selection{}, openErr
	}
	return s.awaitSelection(j, ed, s.showOCRSelection)
}

func (s *Studio) awaitSelection(j *job, ed *picker.Editor, show func(*picker.Editor, string, func(bool)) error) (picker.Selection, error) {
	for {
		select {
		case <-j.ctx.Done():
			return picker.Selection{}, context.Canceled
		case r := <-j.selection:
			if r.Action != "ocr" {
				return r, nil
			}
			// Only an explicit copy finishes the capture. Closing the panel
			// returns to the same selection, including annotations and undo.
			text, err := ocr.Extract(j.ctx, ed.Image(r))
			if err == nil {
				done := make(chan bool, 1)
				mygo.RunOnMain(func() {
					if j.ctx.Err() != nil {
						return
					}
					ed.ClearNotice()
					err = show(ed, text, func(copied bool) { done <- copied })
				})
				if err == nil {
					select {
					case <-j.ctx.Done():
						return picker.Selection{}, context.Canceled
					case copied := <-done:
						if copied {
							return picker.Selection{Action: "ocr"}, nil
						}
					}
				}
			}
			mygo.RunOnMain(func() {
				if j.ctx.Err() != nil {
					return
				}
				s.mu.Lock()
				j.picker = ed.ID()
				s.mu.Unlock()
				ed.Resume(err)
			})
		}
	}
}

func (s *Studio) mini(j *job) {
	mygo.RunOnMain(s.ensureTools)
	s.tools.SetBounds(desktop.ControllerBounds(j.screen.Display, j.screen.Bounds, j.videoRect))
	if j.kind == "video" {
		s.tools.SetContentProtection(true)
	}
}

func (s *Studio) countdown(j *job, seconds int) error {
	if seconds == 0 {
		return j.ctx.Err()
	}
	s.mini(j)
	for n := seconds; n > 0; n-- {
		s.control(controlState{Stage: "countdown", Seconds: n, Kind: j.kind, GIF: j.isGIF()})
		if n == seconds {
			s.tools.Show()
			s.tools.Focus()
		}
		if err := wait(j.ctx, time.Second); err != nil {
			return err
		}
	}
	if j.kind == "shot" {
		s.tools.Hide()
		return wait(j.ctx, 100*time.Millisecond)
	}
	return nil
}

func (s *Studio) screenshot(j *job) (Result, error) {
	o := j.config.Options
	var shot image.Image
	var err error
	if j.source != "" {
		shot, err = s.readImage(j.source)
	} else {
		if err = s.countdown(j, o.ShotDelay); err != nil {
			return Result{}, err
		}
		shot, err = capture.Snapshot(j.layout.Bounds, o.ShotCursor)
	}
	if err != nil {
		return Result{}, err
	}
	p, err := s.pick(j, shot, 0)
	if err != nil {
		return Result{}, err
	}
	scroll := p.Action == "scroll"
	if scroll {
		shot = nil
		debug.FreeOSMemory()
		shot, err = s.scrollShot(j, j.liveRect(p.Rect))
		if err != nil {
			return Result{}, err
		}
		p, err = s.pick(j, shot, p.Rect.Dy())
		if err != nil {
			return Result{}, err
		}
	}
	if j.ctx.Err() != nil {
		return Result{}, j.ctx.Err()
	}
	if p.Action == "ocr" {
		return Result{Message: "文字已复制"}, nil
	}
	if p.Action == "pin" {
		return j.pinSelection(shot, p, scroll || j.source != ""), nil
	}
	img := p.Crop(shot)
	if p.Action == "copy" {
		if err := media.CopyImage(img); err != nil {
			return Result{}, fmt.Errorf("无法复制图片 (%w)", err)
		}
		return Result{Message: "图片已复制到剪贴板"}, nil
	}
	if p.Action == "save" {
		o.Copy = false
	}
	return saveScreenshot(j.config.Folder, img, o, j.source != "")
}

func (s *Studio) scrollShot(j *job, r image.Rectangle) (*image.RGBA, error) {
	if err := wait(j.ctx, 135*time.Millisecond); err != nil {
		return nil, err
	}
	border, err := desktop.ShowBorder(j.screen, j.layout.Bounds, r, desktop.ScrollColor)
	if err != nil {
		return nil, err
	}
	defer mygo.RunOnMain(border.Close)
	mygo.RunOnMain(s.ensureTools)
	s.tools.SetBounds(desktop.FloatingBounds(j.screen.Display, j.screen.Bounds, r, 454, 60))
	s.tools.SetContentProtection(true)
	defer func() {
		j.scrolling.Store(false)
		s.tools.Hide()
		s.tools.SetContentProtection(false)

		s.updateTray("")
	}()
	return capture.Scroll(j.ctx, r, j.finishScroll, j.toggle, func(p capture.ScrollProgress) {
		s.control(controlState{Stage: "scroll", Kind: "shot", Width: r.Dx(), Height: p.Height,
			Hint: p.Hint, Warning: p.Warning, AutoScroll: p.Auto, ScrollFull: p.Full, StopKey: j.keys["shot"]})
		if !j.scrolling.Swap(true) {
			s.tools.ShowInactive()
			s.updateTray("")
		}
	})
}

func saveScreenshot(folder string, img image.Image, o Options, existing bool) (Result, error) {
	return outputScreenshot(folder, img, o, existing, media.CopyEncodedPNG)
}

// A failed save must not lose the clipboard copy, or vice versa. Share
// the encoded PNG when both destinations need the same bytes.
func outputScreenshot(folder string, img image.Image, o Options, existing bool, send func([]byte) error) (Result, error) {
	var png bytes.Buffer
	if o.Copy && o.Format == "png" {
		if err := media.EncodeImage(&png, img, "png"); err != nil {
			return Result{}, fmt.Errorf("截图编码失败 (%w)", err)
		}
	}
	name, saveErr := writeScreenshot(folder, img, o.Format, png.Bytes())
	var copyErr error
	if o.Copy {
		if png.Len() == 0 {
			copyErr = media.EncodeImage(&png, img, "png")
		}
		if copyErr == nil {
			copyErr = send(png.Bytes())
		}
	}
	if saveErr != nil {
		if !o.Copy {
			return Result{}, saveErr
		}
		if copyErr != nil {
			return Result{}, fmt.Errorf("%w，复制也失败了 (%w)", saveErr, copyErr)
		}
		return Result{Message: "图片已复制到剪贴板", Warning: "截图已复制，但未能保存。" + saveErr.Error()}, nil
	}
	result := Result{Name: name, Message: "截图已保存"}
	if existing {
		result.Message = "已另存为新图片"
	}
	if copyErr != nil {
		result.Warning = "截图已保存，复制失败，可在预览中重新复制"
	} else if o.Copy {
		result.Message += "并复制"
	}
	return result, nil
}

func writeScreenshot(folder string, img image.Image, format string, encoded []byte) (string, error) {
	if err := os.MkdirAll(folder, 0755); err != nil {
		return "", fmt.Errorf("无法创建保存目录 (%w)", err)
	}
	f, err := os.CreateTemp(folder, ".shizhen-*.tmp")
	if err != nil {
		return "", fmt.Errorf("无法创建截图文件，请检查保存位置 (%w)", err)
	}
	defer os.Remove(f.Name())
	if len(encoded) > 0 {
		_, err = f.Write(encoded)
	} else {
		err = media.EncodeImage(f, img, format)
	}
	closeErr := f.Close()
	if err != nil {
		return "", fmt.Errorf("写入截图失败 (%w)", err)
	}
	if closeErr != nil {
		return "", fmt.Errorf("写入截图失败 (%w)", closeErr)
	}
	name, err := media.Publish(f.Name(), format)
	if err != nil {
		return "", fmt.Errorf("保存截图失败 (%w)", err)
	}
	return name, nil
}

func (j *job) isGIF() bool {
	return j.kind == "video" && j.config.Options.VideoFormat == "gif"
}

func (j *job) recordingOptions() capture.Options {
	o := j.config.Options
	opts := capture.Options{Rect: j.videoRect, Format: "mp4", FPS: o.FPS, Audio: o.Audio, Cursor: o.VideoCursor}
	if j.isGIF() {
		opts.Format, opts.FPS, opts.Audio = "gif", o.GIFFPS, "off"
		if opts.FPS == 0 {
			opts.FPS = 10
		}
	}
	return opts
}

func (s *Studio) video(j *job, border *desktop.Border) (Result, error) {
	opts := j.recordingOptions()
	f, err := os.CreateTemp(j.config.Folder, ".shizhen-*."+opts.Format)
	if err != nil {
		return Result{}, fmt.Errorf("无法创建录制文件，请检查保存位置 (%w)", err)
	}
	path := f.Name()
	if err = f.Close(); err != nil {
		os.Remove(path)
		return Result{}, err
	}
	if j.config.Options.VideoDelay == 0 {
		s.mini(j)
	}
	s.control(controlState{Stage: "starting", Kind: "video", GIF: j.isGIF()})
	s.tools.ShowInactive()
	if err = wait(j.ctx, 135*time.Millisecond); err != nil {
		os.Remove(path)
		return Result{}, err
	}
	opts.Path = path
	warning, err := capture.Record(j.ctx, opts, j.toggle, func(p capture.Progress) {
		if p.Saving {
			j.saving.Store(true)
			s.control(controlState{Stage: "saving", Kind: "video", GIF: j.isGIF(), Seconds: int(p.Elapsed / time.Second)})
			mygo.RunOnMain(func() { s.updateTray("") })
			return
		}
		first := !j.recording.Swap(true)
		changed := j.paused.Swap(p.Paused) != p.Paused
		if first || changed {
			mygo.RunOnMain(func() { s.updateTray("") })
		}
		if p.Paused != border.Paused() {
			mygo.RunOnMain(func() { border.SetPaused(p.Paused) })
		}
		s.control(controlState{Stage: "recording", Kind: "video", GIF: j.isGIF(), Seconds: int(p.Elapsed / time.Second),
			Paused: p.Paused, StopKey: j.keys["video"], PauseKey: j.keys["pause"]})
	})
	if err != nil {
		if st, e := os.Stat(path); e == nil && st.Size() > 0 && (j.recording.Load() || st.Size() > 4096) && !errors.Is(err, context.Canceled) {
			return Result{}, fmt.Errorf("%w。未完成的录制文件保留在 %s", err, path)
		}
		os.Remove(path)
		return Result{}, err
	}
	name, err := media.Publish(path, opts.Format)
	if err != nil {
		return Result{}, fmt.Errorf("重命名失败，录制文件已保存在 %s (%w)", path, err)
	}
	if j.isGIF() {
		return Result{Name: name, Message: "GIF 动图已保存", Warning: warning}, nil
	}
	return Result{Name: name, Message: "录屏已保存", Warning: warning}, nil
}
