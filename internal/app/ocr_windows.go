package app

import (
	"context"

	"image"

	"github.com/egoist/mygo"

	"jietuluping/internal/desktop"
	"jietuluping/internal/ocr"
	"jietuluping/internal/picker"
	"jietuluping/internal/widget"
)

// A pin or gallery preview owns its OCR task and any resulting panel.
// Hiding it cancels recognition and closes the panel without copying.
func (s *Studio) startOCR(parent *mygo.Window, img *image.RGBA, done func(bool, error)) func() {
	ctx, cancel := context.WithCancel(context.Background())
	var panel *mygo.Window
	go func() {
		text, err := ocr.Extract(ctx, img)
		mygo.RunOnMain(func() {
			if ctx.Err() != nil {
				return
			}
			if err == nil {
				panel, err = ocr.OpenPanel(parent, image.Rectangle{}, text, func(copied bool) {
					if ctx.Err() == nil {
						cancel()
						done(copied, nil)
					}
				})
			}
			if err != nil {
				cancel()
				done(false, err)
			}
			s.releaseWhenIdle()
		})
	}()
	return func() {
		cancel()
		if panel != nil && !panel.IsDestroyed() {
			panel.Destroy()
		}
	}
}

func (d *dashboard) recognizeText() {
	if d.copying || d.photo == nil {
		return
	}
	d.cancelLoading()
	d.copying = true
	d.message("正在识别文字…")
	d.stopLoading = d.s.startOCR(d.s.main, d.photo.src, func(copied bool, err error) {
		d.stopLoading, d.copying = nil, false
		if d.check(err) {
			d.message(widget.Pick(copied, "文字已复制", ""))
		}
	})
}

// The picker can cover several displays. Convert its projected image back
// to the same desktop coordinates used by the floating results window.
func (s *Studio) showOCRSelection(e *picker.Editor, text string, done func(bool)) error {
	w := s.pickerWindow
	frame, err := desktop.WindowPixels(w)
	if err != nil {
		return err
	}
	anchor := e.Anchor(frame)
	_, err = ocr.OpenPanel(w, anchor, text, done)
	return err
}
