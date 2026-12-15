package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
	"jietuluping/internal/capture"
	edit "jietuluping/internal/editor"
)

func chooseMovies(parent *mygo.Window, multiple bool) ([]string, error) {
	filter := mygo.FileFilter{Name: "MP4 视频", Extensions: []string{"mp4"}}
	if !multiple {
		filter = mygo.FileFilter{Name: "视频或拾帧草稿", Extensions: []string{"mp4", "sze"}}
	}
	return mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent: parent, Title: pick(multiple, "添加视频到时间轴", "选择要剪辑的视频或草稿"), Multiple: multiple,
		Filters: []mygo.FileFilter{filter},
	})
}

// The tray never owns an editing session, decoder or history. A user can
// close the whole editor even if an unrelated capture is still in progress.
func (d *dashboard) startMovie(name string) {
	var path string
	if name == "" {
		paths, err := chooseMovies(d.s.main, false)
		if !d.check(err) || len(paths) == 0 {
			return
		}
		path = paths[0]
	} else {
		file, err := d.s.file(name)
		if !d.check(err) {
			return
		}
		path = file
	}
	cmd, err := helper(context.Background(), movieArg)
	if !d.check(err) {
		return
	}
	cmd.Args = append(cmd.Args, d.s.config().Folder, path)
	if !d.check(cmd.Start()) {
		return
	}
	borderUser.NewProc("AllowSetForegroundWindow").Call(uintptr(cmd.Process.Pid))
	if d.s.tray != nil {
		d.s.hideToTray()
	} else {
		d.stopPreview()
	}
	go func() {
		err := cmd.Wait()
		mygo.RunOnMain(func() {
			if err != nil {
				d.s.reportError(errors.New("剪辑窗口异常退出，原视频已保留"))
				return
			}
			if p := d.page.Peek(); p == "home" || p == "history" {
				d.loadGallery()
			}
		})
	}()
}

func runMovieEditor(args []string) {
	if len(args) != 2 || !filepath.IsAbs(args[0]) || !filepath.IsAbs(args[1]) {
		return
	}
	ext := strings.ToLower(filepath.Ext(args[1]))
	if ext != ".mp4" && ext != draftExt {
		return
	}
	mygo.App.SetName("拾帧 · 视频剪辑")
	mygo.App.WhenReady(func() {
		m := newMovieEditor(args[0])
		m.openWindow()
		m.win.Show()
		m.win.Focus()
		m.openInitial(args[1])
	})
	_ = mygo.App.Run()
}

type movieEditor struct {
	recovery                            *recoveryFile
	backedUp, noRecovery                *ui.Signal[bool]
	cleanExit                           bool
	library                             movieLibrary
	clipboard                           movieClipboard
	link                                *ui.Signal[bool]
	lastVolume                          map[string]int
	win                                 *mygo.Window
	folder                              string
	draft                               string
	project                             edit.Timeline
	saved                               edit.Project
	savedUnlinked                       bool
	closed, confirming, discard         bool
	busy, notice, output                *ui.Signal[string]
	cancel                              context.CancelFunc
	revision                            *ui.Signal[int]
	head                                *ui.Signal[time.Duration]
	active                              *ui.Signal[int]
	playing                             *ui.Signal[bool]
	player                              *ui.Signal[*ui.VideoPlayer]
	source                              string
	haveSeek                            bool
	lastSeek                            time.Duration
	seekSource                          string
	clock                               *time.Timer
	strip                               movieStrip
	canvas                              movieCanvas
	tab, caption                        *ui.Signal[string]
	captionField                        *ui.TextInputElement
	textRevision                        *ui.Signal[int]
	music                               *audio.Player
	musicPath                           string
	typing                              bool
	theater, help, exportOpen, dropping *ui.Signal[bool]
	exportFolder                        string
	exportGIF                           bool
	projectTitle                        string
	progress                            ui.Element
	seekWidth                           float32
}

func newMovieEditor(folder string) *movieEditor {
	m := &movieEditor{folder: folder, busy: ui.NewSignal(""), notice: ui.NewSignal(""), output: ui.NewSignal(""),
		revision: ui.NewSignal(0), head: ui.NewSignal(time.Duration(0)), active: ui.NewSignal(-1),
		playing: ui.NewSignal(false), player: ui.NewSignal[*ui.VideoPlayer](nil)}
	m.theater, m.help, m.exportOpen, m.dropping = ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(false)
	m.exportFolder = folder
	m.link = ui.NewSignal(true)
	m.lastVolume = make(map[string]int)
	m.backedUp, m.noRecovery = ui.NewSignal(false), ui.NewSignal(false)
	m.library.init()
	m.strip.init(m)
	m.tab, m.caption = ui.NewSignal("片段"), ui.NewSignal("")
	m.textRevision = ui.NewSignal(0)
	m.canvas.init(m)
	return m
}

func (m *movieEditor) openWindow() {
	work := mygo.Screen.PrimaryDisplay().WorkArea
	w, h := min(1240, max(840, work.Width-24)), min(830, max(590, work.Height-24))
	m.win = mygo.NewWindow(mygo.WindowOptions{
		Title: "拾帧 · 视频剪辑", Width: w, Height: h, MinWidth: 840, MinHeight: 590,
		TitleBarStyle: mygo.TitleBarHidden, TitleBarHeight: 52, HideWindowButtons: true,
		Hidden: true, BackgroundColor: "#111318", Content: ui.View(m.view),
	})
	icon, _ := files.ReadFile("assets/icon.png")
	_ = m.win.SetIcon(icon)
	m.win.OnClose(m.beforeClose)
	m.win.OnClosed(m.close)
}

func (m *movieEditor) beforeClose(e *mygo.CloseEvent) {
	if m.cancel != nil {
		e.PreventDefault()
		m.notice.Set("正在导出，请先取消导出或等待完成")
		return
	}
	m.commitCaption(true)
	if m.discard || !m.dirty() {
		m.cleanExit = true
		return
	}
	e.PreventDefault()
	if m.confirming {
		return
	}
	m.pause()
	m.confirming = true
	go func() {
		answer, err := mygo.Dialog.Message(mygo.MessageOptions{Parent: m.win, Type: mygo.MessageQuestion,
			Title: "关闭视频剪辑", Message: "还有未保存的修改，要退出剪辑吗？", Detail: "保存草稿后可以继续剪辑，原视频会保留。",
			Buttons: []string{"保存草稿并退出", "放弃修改", "继续剪辑"}, CancelButton: 2, DefaultButton: 0})
		m.win.Update(func() {
			m.confirming = false
			if err != nil || m.closed {
				return
			}
			if answer.Button == 1 || (answer.Button == 0 && m.storeDraft(false)) {
				m.discard = true
				m.win.Close()
			}
		})
	}()
}
func (m *movieEditor) close() {
	m.closed = true
	if m.recovery != nil {
		m.recovery.release(m.cleanExit && len(m.project.Clips) > 0)
	}
	if m.clock != nil {
		m.clock.Stop()
	}
	if p := m.player.Peek(); p != nil {
		p.Close()
	}
	m.strip.stop()
	m.canvas.close()
	if m.music != nil {
		m.music.Close()
	}
	if m.cancel != nil {
		m.cancel()
	}
}

func (m *movieEditor) load(paths []string) { m.loadAt(paths, -1) }
func (m *movieEditor) loadAt(paths []string, at time.Duration) {
	if len(paths) == 0 || m.busy.Peek() != "" || m.closed {
		return
	}
	m.pause()
	m.commitCaption(true)
	m.theater.Set(false)
	m.busy.Set("正在读取视频…")
	m.notice.Set("")
	go func() {
		var clips edit.Track
		var err error
		for _, path := range paths {
			var c edit.Clip
			c, err = readClip(path)
			if err != nil {
				break
			}
			clips = append(clips, c)
		}
		m.win.Update(func() {
			if m.closed {
				return
			}
			m.busy.Set("")
			if err != nil {
				m.notice.Set(err.Error())
				return
			}
			first := len(m.project.Clips) == 0
			if at >= 0 && !first {
				m.insertClip(clips[0], at)
				return
			}
			if !m.project.Append(clips...) {
				m.notice.Set("无法添加这些视频，原有片段已保留")
				return
			}
			m.switchTab("片段")
			if first {
				m.projectTitle = filepath.Base(clips[0].Path)
			}
			if first && len(clips) == 1 {
				m.rememberMedia()
				m.markSaved(m.project.Snapshot())
			}
			m.strip.zoom = 1
			m.changed()
		})
	}()
}

func (m *movieEditor) add() {
	if m.busy.Peek() != "" || m.strip.drag != "" || m.canvas.drag != "" {
		return
	}
	m.pause()
	paths, err := chooseMovies(m.win, true)
	if err != nil {
		m.notice.Set(err.Error())
		return
	}
	m.load(paths)
}

func (m *movieEditor) exportAs(gif bool) {
	if m.busy.Peek() != "" || len(m.project.Clips) == 0 || m.strip.drag != "" || m.canvas.drag != "" {
		return
	}
	m.pause()
	m.commitCaption(true)
	project := m.project.Snapshot()
	ctx, cancel := context.WithCancel(context.Background())
	folder := m.exportFolder
	m.cancel = cancel
	m.output.Set("")
	m.notice.Set("")
	title := "正在导出 " + pick(gif, "GIF", "MP4")
	m.busy.Set(title + "…")
	go func() {
		defer cancel()
		opts := capture.RenderOptions{GIF: gif, Raster: rasterLayer, Progress: func(n int) {
			m.win.Update(func() {
				if !m.closed && ctx.Err() == nil {
					m.busy.Set(fmt.Sprintf("%s  %d%%", title, n))
				}
			})
		}}
		path, err := exportMovie(ctx, folder, project, opts)
		m.win.Update(func() {
			if m.closed {
				return
			}
			m.cancel = nil
			m.busy.Set("")
			switch {
			case errors.Is(err, context.Canceled):
				m.notice.Set("已取消导出")
			case err != nil:
				m.notice.Set(fmt.Sprintf("导出失败，%v", err))
			default:
				if m.draft == "" {
					m.markSaved(project)
					m.textRevision.Set(m.textRevision.Peek() + 1)
				}
				m.output.Set(path)
				m.notice.Set("")
			}
		})
	}()
}

func (m *movieEditor) action(key string) {
	if m.busy.Peek() != "" || m.closed || len(m.project.Clips) == 0 || m.strip.drag != "" || m.canvas.drag != "" {
		return
	}
	t := &m.project
	m.pause()
	m.notice.Set("")
	if m.strip.marked.Peek() && key == "delete" {
		m.deleteRange()
		return
	}
	if m.strip.rangeMode.Peek() && key == "delete" {
		m.notice.Set("请先拖动框选要删除的区间")
		return
	}
	m.strip.clearRange()
	if key == "split" || key == "delete" || key == "in" || key == "out" {
		if k := m.canvas.item.Peek(); k >= 0 && k < len(t.Items) {
			item := t.Items[k]
			switch key {
			case "delete":
				if t.SetItem(k, nil) {
					m.canvas.clearSelection()
					m.changed()
				}
			case "split":
				if t.SplitItem(k) {
					m.pickItem(k + 1)
					m.changed()
				} else {
					m.notice.Set("将播放头移到字幕或图片中间再分割")
				}
			case "in", "out":
				if key == "in" {
					item.Start = t.At
				} else {
					item.End = t.At
				}
				if !item.Valid(t.Clips.Duration()) {
					m.notice.Set("结束时间需要晚于开始时间")
					return
				}
				m.updateItem(k, item)
			}
			return
		}
		if m.tab.Peek() == "配乐" {
			if t.Music.Path == "" {
				m.notice.Set("请先添加配乐，或点击主轨选择视频片段")
			} else if key == "delete" {
				m.setMusic("", 0)
			} else if key == "in" || key == "out" {
				bg, end := t.Music, m.musicEnd()
				if t.At <= bg.Start || t.At >= end {
					m.notice.Set("请将播放头移到绿色配乐片段内")
					return
				}
				if key == "in" {
					bg.In += t.At - bg.Start
					bg.Start = t.At
				} else {
					end = t.At
				}
				bg.Length = end - bg.Start
				if t.SetMusic(bg) {
					m.changed()
				}
			} else {
				m.notice.Set("拖动绿色音轨两端裁剪配乐，点击视频轨可编辑视频")
			}
			return
		}
		if key == "delete" && m.tab.Peek() == "画面" && m.canvas.selected.Peek() >= 0 {
			m.removeLayer(m.canvas.selected.Peek())
			return
		}
		if m.tab.Peek() == "画面" {
			m.notice.Set("请先在时间轴选中要编辑的内容")
			return
		}
	}
	var ok bool
	switch key {
	case "split":
		ok = t.Split()
		if !ok {
			m.notice.Set("将播放头移到片段中间再分割")
		}
	case "delete":
		ok = t.Delete()
		if !ok {
			m.notice.Set("至少保留一个片段")
		}
	case "undo":
		ok = t.Undo()
	case "redo":
		ok = t.Redo()
	case "left":
		ok = t.Move(-1)
	case "right":
		ok = t.Move(1)
	case "in", "out":
		i, at := t.Clips.Locate(t.At)
		ok = t.Trim(i, key == "in", at)
		if !ok {
			m.notice.Set("请把播放头移到片段内")
		}
	}
	if ok {
		m.canvas.clearSelection()
		m.changed()
	}
}

func (m *movieEditor) changeVolume(percent int) {
	if m.busy.Peek() != "" || !m.project.SetVolume(percent) {
		return
	}
	if p := m.player.Peek(); p != nil {
		p.SetVolume(float64(percent) / 100)
	}
	m.edited()
}

func (m *movieEditor) edited() {
	m.strip.clearRange()
	m.rememberMedia()
	m.strip.rebuild()
	m.notice.Set("")
	m.output.Set("")
	m.revision.Set(m.revision.Peek() + 1)
	m.scheduleRecovery()
	m.strip.repaint()
}
func (m *movieEditor) changed() {
	m.edited()
	m.syncMusic()
	m.syncPreview()
}
func (m *movieEditor) selectClip(i int) {
	if i >= 0 && i < len(m.project.Clips) {
		if m.tab.Peek() != "转场" {
			m.switchTab("片段")
		}
		m.seek(m.project.Clips[:i].Duration())
	}
}
func (m *movieEditor) seek(at time.Duration) {
	if m.busy.Peek() != "" || len(m.project.Clips) == 0 {
		return
	}
	m.pause()
	m.project.Seek(at)
	m.syncPreview()
}
func (m *movieEditor) step(dir int) {
	if m.busy.Peek() != "" || len(m.project.Clips) == 0 {
		return
	}
	m.pause()
	m.project.Step(dir)
	m.syncPreview()
}
