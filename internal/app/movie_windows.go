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
