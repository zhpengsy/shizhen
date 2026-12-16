package app

import (
	"fmt"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/widget"
)

// The control bar is never used to hold screen pixels. Its window can stay
// small between jobs and be shown without taking focus from a scrolling app.
type controlState struct {
	Stage, Kind                     string
	GIF                             bool
	Seconds, Width, Height          int
	Paused                          bool
	StopKey, PauseKey               string
	Hint                            string
	Warning, AutoScroll, ScrollFull bool
}

type recordingPhase uint8

const (
	recIdle recordingPhase = iota
	recRunning
	recPaused
	recSaving
)

func (j *job) recordingPhase() recordingPhase {
	switch {
	case j == nil || j.kind != "video":
		return recIdle
	case j.saving.Load():
		return recSaving
	case !j.recording.Load():
		return recIdle
	case j.ctx.Err() != nil:
		return recSaving
	case j.paused.Load():
		return recPaused
	default:
		return recRunning
	}
}

func (s *Studio) openRecordingHome() {
	j := s.active()
	if s.quitting || j.recordingPhase() == recIdle {
		return
	}
	if s.report != nil {
		s.report(workerEvent{OpenMain: true})
		return
	}
	s.activate(false)
}

func (s *Studio) control(state controlState) {
	s.tools.Update(func() { s.bar.Set(&state) })
}

func (s *Studio) controlView() {
	ui.Shortcut(0, ui.KeyEscape, func() {
		if stage := s.bar.Peek().Stage; stage != "recording" && stage != "saving" {
			s.Stop()
		}
	})
	ui.Row().Style(st.Size(st.Fill), st.Align(st.Center), st.Padding(0, 9, 0, 9), st.Gap(8), st.Background(widget.Surface), st.BorderWidth(1), st.BorderColor(widget.Stroke)).Children(func() {
		// Updating the clock or stitched height must not replace a button
		// between its press and release.
		type layout struct {
			stage, stopKey, pauseKey string
			paused, full             bool
		}
		ui.DynamicOn(func() layout {
			b := s.bar.Get()
			return layout{b.Stage, b.StopKey, b.PauseKey, b.Paused, b.ScrollFull}
		}, func(_ layout) {
			b := s.bar.Peek()
			keyButton := func(name, tip string, c st.Color, fn func()) {
				ink, hover := widget.Ink, widget.Pale
				if c == widget.Blue || c == widget.Coral {
					ink, hover = widget.White, widget.Pick(c == widget.Blue, st.Hex("#1e51db"), st.Hex("#d9324e"))
				}
				widget.ClickRow(tip, fn).Tooltip(tip).Style(st.Size(34), st.Radius(9), st.Background(c),
					st.Hover(st.Background(hover))).Children(func() { widget.Glyph(name, 19, ink) })
			}
			bg := widget.Soft
			ui.Row().DragWindow().Style(st.Grow(1), st.Height(st.Fill), st.Align(st.Center), st.Gap(7)).Children(func() {
				if b.Stage != "recording" {
					widget.Glyph("drag", 15, widget.Muted)
				}
				ui.Box().Style(st.Size(9), st.Radius(6), st.Background(func() st.Color {
					q := s.bar.Get()
					if q.Stage == "saving" {
						return widget.Link
					}
					return widget.Pick(q.Paused || q.Warning, widget.Amber, widget.Coral)
				}))
				ui.Column().Style(st.Grow(1), st.Gap(1)).Children(func() {
					ui.Text(func() string {
						b := s.bar.Get()
						t := widget.Pick(b.GIF, "GIF", "录屏")
						if b.Kind == "shot" {
							t = "截图"
						}
						switch b.Stage {
						case "countdown":
							t = fmt.Sprintf("%s倒计时   %d", t, b.Seconds)
						case "scroll":
							t = fmt.Sprintf("长截图    %d × %d", b.Width, b.Height)
						case "starting":
							t = "正在准备" + t + "…"
						case "saving":
							t = fmt.Sprintf("正在保存%s   %02d:%02d:%02d", t, b.Seconds/3600, b.Seconds/60%60, b.Seconds%60)
						case "recording":
							t = fmt.Sprintf("%s  %02d:%02d:%02d", widget.Pick(b.Paused, "暂停", t), b.Seconds/3600, b.Seconds/60%60, b.Seconds%60)
						}
						return t
					}).Style(st.TextColor(widget.Ink), st.FontSize(widget.Pick(b.Stage == "recording", 13, 14)), st.FontWeight(st.Semibold), st.SingleLine(true))
					if b.Stage == "scroll" {
						ui.Text(func() string { return s.bar.Get().Hint }).Style(st.SingleLine(true), st.FontSize(12), st.TextColor(func() st.Color {
							return widget.Pick(s.bar.Get().Warning, widget.Warning, widget.Muted)
						})).Tooltip(func() string { return s.bar.Get().Hint })
					}
				})
			})
			switch b.Stage {
			case "scroll":
				if !b.ScrollFull {
					widget.ClickRow("自动滚动", s.ToggleScroll).Style(st.Height(33), st.Width(74), st.Background(bg), st.Hover(st.Background(widget.Pale))).Children(func() {
						ui.Text(func() string { return widget.Pick(s.bar.Get().AutoScroll, "暂停滚动", "自动滚动") }).Style(st.TextColor(widget.Ink), st.FontSize(13))
					})
				}
				keyButton("close", "取消长截图", bg, s.Stop)
				keyButton("check", "完成长截图  "+b.StopKey, widget.Blue, s.FinishScroll)
			case "recording":
				keyButton("home", "打开拾帧主界面", bg, s.openRecordingHome)
				keyButton(widget.Pick(b.Paused, "play", "pause"), widget.Pick(b.Paused, "继续录制", "暂停录制")+"  "+b.PauseKey, bg, s.Pause)
				keyButton("stop", "停止并保存  "+b.StopKey, widget.Coral, s.Stop)
			case "saving":
				widget.Glyph("save", 18, widget.Ink)
			default:
				keyButton("close", "取消", bg, s.Stop)
			}
		})
	})
}
