package app

import (
	"errors"
	"fmt"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"

	"jietuluping/internal/widget"
)

// A background capture should return to the application the user was working
// in. Keep a minimized window on the taskbar and a hidden one in the tray.
type mainVisibility int

const (
	inTray mainVisibility = iota
	minimized
	unfocused
	foreground
)

func (s *Studio) installTray(icon []byte) {
	tray, err := mygo.NewTray(mygo.TrayOptions{ID: "shizhen", Icon: icon, ToolTip: appName})
	if err != nil {
		// Without a working tray, keep the standard close-to-quit behavior.
		return
	}
	s.tray = tray
	tray.OnClick(func() { s.activate(false) })
	// Windows dispatches RightClicked immediately before opening the menu.
	// Take a fresh snapshot here, including changed shortcuts and pause state.
	tray.OnRightClick(func() { tray.SetMenu(s.trayMenu()) })
	s.updateTray("")
}

func trayItem(id, label, key string, fn func()) *mygo.MenuItem {
	return &mygo.MenuItem{ID: id, Label: label, Accelerator: key, Click: func(*mygo.MenuItem, *mygo.Window) { fn() }}
}

func (s *Studio) trayMenu() *mygo.Menu {
	s.mu.Lock()
	j, keys, quitting, format := s.job, s.keys, s.quitting, s.cfg.Options.VideoFormat
	s.mu.Unlock()
	open := trayItem("open", "打开拾帧", "", func() { s.activate(false) })
	items := []*mygo.MenuItem{open, mygo.Separator()}
	exitLabel := "退出拾帧"
	switch {
	case quitting || j != nil && j.ctx.Err() != nil && !j.saving.Load():
		return mygo.NewMenu([]*mygo.MenuItem{{Label: "正在结束，请稍候…", Disabled: true}})
	case j == nil:
		recordLabel := "开始录屏"
		if format == "gif" {
			recordLabel = "开始录制 GIF"
		}
		items = append(items,
			trayItem("shot", "截图", keys["shot"], func() { s.shortcut("shot") }),
			trayItem("video", recordLabel, keys["video"], func() { s.shortcut("video") }))
		if len(s.pins) != 0 {
			show := !s.pinsVisible()
			label := fmt.Sprintf("%s全部贴图 (%d)", widget.Pick(show, "显示", "隐藏"), len(s.pins))
			items = append(items, trayItem("pins", label, "", func() { s.showPins(show) }))
		}
		items = append(items,
			mygo.Separator(),
			trayItem("folder", "打开保存目录", "", func() {
				if err := s.OpenFolder(); err != nil {
					s.reportError(err)
				}
			}),
			trayItem("settings", "设置", "", func() { s.activate(true) }))
	case j.scrolling.Load():
		open.Label = "显示长截图控制条"
		items = append(items, trayItem("finishScroll", "完成长截图", keys["shot"], s.FinishScroll),
			trayItem("cancel", "取消长截图", "", j.stop))
		exitLabel = "取消长截图并退出"
	case j.saving.Load():
		items = append(items, &mygo.MenuItem{Label: "正在保存录制内容", Disabled: true})
		exitLabel = "保存完成后退出"
	case j.recording.Load():
		label := "暂停录制"
		if j.paused.Load() {
			label = "继续录制"
		}
		items = append(items,
			trayItem("controls", "显示录制控制条", "", func() { s.focusCapture(j) }),
			trayItem("pause", label, keys["pause"], func() {
				if s.active() == j {
					s.Pause()
				}
			}),
			trayItem("stop", "停止并保存", keys["video"], j.stop))
		exitLabel = "停止录制并退出"
	default:
		open.Label = "返回捕获窗口"
		items = append(items, trayItem("cancel", "取消本次操作", "", j.stop))
		exitLabel = "取消操作并退出"
	}
	return mygo.NewMenu(append(items, mygo.Separator(), trayItem("quit", exitLabel, "", s.Quit)))
}

func (s *Studio) updateTray(message string) {
	if s.report != nil {
		j := s.active()
		s.report(workerEvent{Recording: j.recording.Load(), Paused: j.paused.Load(), Scrolling: j.scrolling.Load(), Saving: j.saving.Load()})
		return
	}
	s.mu.Lock()
	j, keys := s.job, s.keys
	s.mu.Unlock()
	// Recording transitions run on the UI thread even without a tray.
	if s.desk != nil && (j == nil || j.kind == "video") {
		s.desk.recording.Set(j.recordingPhase())
	}
	if s.tray == nil {
		return
	}
	tip := appName
	if j != nil {
		switch {
		case j.saving.Load():
			message = "正在保存录制内容"
		case j.scrolling.Load():
			message = "正在截长图"
		case j.paused.Load():
			message = "录制已暂停"
		case j.recording.Load():
			message = "正在录制"
		case j.kind == "video":
			message = "准备录屏"
		default:
			message = "正在截图"
		}
	}
	if message != "" {
		tip += " · " + message
	}
	for _, spec := range shortcuts {
		if k := keys[spec.action]; k != "" {
			tip += "\n" + spec.label + "  " + k
		}
	}
	s.tray.SetToolTip(tip)
}

// Tray clicks and a second launch may open the dashboard once the recording
// has started. Keep the picker, countdown and long screenshots undisturbed.
func (s *Studio) activate(settings bool) {
	if s.quitting {
		return
	}
	if j := s.active(); j != nil {
		phase := j.recordingPhase()
		if phase == recIdle || s.report != nil {
			s.focusCapture(j)
			return
		}
		j.homeOpened = true
		s.desk.recording.Set(phase)
		settings = false
	}
	s.ensureMain()
	s.desk.open(settings)
	s.showMain()
}

// A focus request always targets the capture UI, including in the worker
// which has no dashboard and must never echo a request back to the host.
func (s *Studio) focusCapture(j *job) {
	if s.active() != j || s.quitting {
		return
	}
	if s.pickerWindow != nil {
		s.pickerWindow.Focus()
	} else if s.tools != nil && s.tools.IsVisible() {
		s.tools.Focus()
	} else if s.report == nil {
		select {
		case j.focus <- struct{}{}:
		default:
		}
	}
}

func (s *Studio) closeMain(e *mygo.CloseEvent) {
	s.mu.Lock()
	quitting, closeToTray := s.quitting, s.cfg.Options.CloseToTray
	s.mu.Unlock()
	if quitting {
		return
	}
	e.PreventDefault()
	if !closeToTray || s.tray == nil {
		s.Quit()
		return
	}
	s.hideToTray()
}

func (s *Studio) hideToTray() {
	s.stowMain()
	s.releaseWhenIdle()
}

func (s *Studio) stowMain() {
	s.editingKey.Store(false)
	s.desk.suspend()
	if s.main != nil {
		s.lastMaximized = s.main.IsMaximized()
		if !s.lastMaximized && !s.main.IsMinimized() {
			s.lastBounds = s.main.Bounds()
		}
		s.main.Hide()
	}
}

func (s *Studio) unloadMain() {
	if w := s.main; w != nil && !w.IsVisible() && s.tray != nil {
		s.main = nil
		w.Destroy()
	}
}

func (s *Studio) closeTools(e *mygo.CloseEvent) {
	s.mu.Lock()
	quitting, j := s.quitting, s.job
	s.mu.Unlock()
	if !quitting || j != nil {
		e.PreventDefault()
		if j != nil {
			j.stop()
		}
	}
}

func (s *Studio) SetOpenAtLogin(enabled bool) error {
	if enabled && s.tray == nil {
		return errors.New("系统托盘不可用，无法在后台启动")
	}
	if err := mygo.App.SetOpenAtLogin(enabled); err != nil {
		return fmt.Errorf("无法修改登录启动设置 (%w)", err)
	}
	return nil
}

func (s *Studio) Quit() { mygo.App.Quit() }

// Defer quitting until the encoder has
// finalized the recording and the recording border has been removed.
func (s *Studio) beforeQuit(e *mygo.QuitEvent) {
	s.mu.Lock()
	s.quitting = true
	j := s.job
	s.mu.Unlock()
	if j != nil {
		if !e.SessionEnding {
			e.PreventDefault()
		}
		j.stop()
	}
}

func (s *Studio) cleanup(_ *mygo.QuitEvent) {
	if s.desk.models.cancel != nil {
		s.desk.models.cancel()
	}
	if s.idleTimer != nil {
		s.idleTimer.Stop()
	}
	s.desk.suspend()
	mygo.GlobalShortcut.UnregisterAll()
	if s.tray != nil {
		s.tray.Destroy()
	}
}

func (s *Studio) beginCapture() mainVisibility {
	s.desk.stopPreview()
	s.desk.cancelLoading()
	s.updateTray("")
	if s.main == nil || !s.main.IsVisible() {
		return inTray
	}
	if s.main.IsMinimized() {
		return minimized
	}
	previous := unfocused
	if s.main.IsFocused() {
		previous = foreground
	}
	s.main.Hide()
	return previous
}

func (s *Studio) finishCapture(previous mainVisibility, out Result) {
	s.mu.Lock()
	j := s.job
	s.job = nil
	quitting := s.quitting
	s.mu.Unlock()

	if quitting {
		if out.Error != "" || out.Warning != "" {
			title, _ := windows.UTF16PtrFromString(appName)
			body, _ := windows.UTF16PtrFromString(out.Error + out.Warning)
			_, _ = windows.MessageBox(0, body, title, windows.MB_OK|windows.MB_ICONWARNING)
		}
		s.Quit()
		return
	}
	if out.Pin != nil && out.Error == "" {
		if pin, err := s.newPin(out.Pin); err != nil {
			out.Error, out.Message = err.Error(), ""
		} else {
			pin.Native().ShowInactive()
		}
	}
	s.releaseWhenIdle()
	s.updateTray(out.Message)
	// An explicit reopen supersedes the state at the start of recording.
	// In particular, launching the editor hides the dashboard again.
	if j != nil && j.homeOpened {
		switch {
		case s.main == nil || !s.main.IsVisible():
			previous = inTray
		case s.main.IsMinimized():
			previous = minimized
		default:
			s.desk.result(out)
			return
		}
	}
	// A fresh screenshot should leave the user's paste destination alone.
	// Even ShowInactive would bring the hidden window back over that app.
	if j != nil && j.kind == "shot" && (j.source == "" || out.Pin != nil) && (previous == foreground || previous == unfocused) {
		if s.tray != nil {
			if s.main != nil {
				s.stowMain()
			}
			previous = inTray
		} else {
			// Keep a way back in if the Windows notification area is unavailable.
			s.main.Minimize()
			previous = minimized
		}
	}
	if previous == inTray || previous == minimized {
		// Background successes stay quiet. The tray tooltip reports the last
		// result and reopening the app reloads the file list.
		if out.Error != "" || out.Warning != "" {
			s.notify(out.Error + out.Warning)
		}
		if previous == inTray {
			return
		}
	} else if previous == foreground {
		s.showMain()
	} else {
		s.main.ShowInactive()
	}
	s.desk.result(out)
}

func (s *Studio) notify(message string) {
	n := mygo.NewNotification(mygo.NotificationOptions{ID: "capture", Title: appName, Body: message, Silent: true})
	if err := n.Show(); err != nil {
		if s.tray != nil {
			s.updateTray(message)
			return
		}
		s.showMain()
		s.desk.message(message)
	}
}

func (s *Studio) reportError(err error) {
	if s.main == nil || !s.main.IsVisible() || s.main.IsMinimized() {
		s.notify(err.Error())
		return
	}
	s.desk.message(err.Error())
}
