package app

import (
	"context"
	"errors"

	"github.com/egoist/mygo"

	"jietuluping/internal/desktop"
	"jietuluping/internal/movie"
	"jietuluping/internal/worker"
)

// The tray never owns an editing session, decoder or history. A user can
// close the whole editor even if an unrelated capture is still in progress.
func (d *dashboard) startMovie(name string) {
	var path string
	if name == "" {
		paths, err := movie.ChooseFiles(d.s.main, false)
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
	d.openMovie(path)
}

func (d *dashboard) dropMovie(paths []string) {
	if d.page.Peek() != "home" || len(paths) == 0 {
		return
	}
	if len(paths) != 1 {
		d.message("请先拖入一个视频或草稿，其他素材可在剪辑窗口添加")
		return
	}
	d.openMovie(paths[0])
}

func (d *dashboard) openMovie(path string) {
	if !movie.CanOpen(path) {
		d.message("请选择 MP4 视频或拾帧草稿（.sze）")
		return
	}
	cmd, err := worker.Command(context.Background(), worker.Editor)
	if !d.check(err) {
		return
	}
	cmd.Args = append(cmd.Args, d.s.config().Folder, path)
	if !d.check(cmd.Start()) {
		return
	}
	desktop.AllowForeground(cmd.Process.Pid)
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
