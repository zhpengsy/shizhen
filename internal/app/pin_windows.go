package app

import (
	"errors"
	"image"
	"slices"

	"jietuluping/internal/desktop"
	"jietuluping/internal/media"
	"jietuluping/internal/picker"
	"jietuluping/internal/pin"
)

// Size is the original selection in pixels. Frame is the initial image
// on the physical desktop. The actual pixels never go through JSON.
type pinImage struct {
	Size   image.Point
	Frame  image.Rectangle
	pixels *image.RGBA
}

func (j *job) pinSelection(shot image.Image, p picker.Selection, document bool) Result {
	// A SubImage can hold an entire multi-monitor desktop alive. Retain
	// exactly the crop, or take ownership of the already composited image.
	img := p.Edited
	if img == nil {
		if p.Rect == shot.Bounds() {
			img = media.RGBAView(shot, p.Rect)
		} else {
			img = media.CopyCrop(shot, p.Rect)
		}
	}
	var target image.Rectangle
	if !document {
		target = j.liveRect(p.Rect)
	}
	size := img.Rect.Size()
	frame := pin.InitialFrame(size, target, j.screen.Work)
	return Result{Message: "截图已钉在桌面", Pin: &pinImage{Size: size, Frame: frame, pixels: img}}
}

func (s *Studio) newPin(data *pinImage) (*pin.Window, error) {
	if data.pixels == nil || data.Size != data.pixels.Rect.Size() {
		return nil, errors.New("无法显示贴图，图片内容或尺寸无效")
	}
	p := pin.New(data.pixels, data.Frame, pin.Actions{
		Recognize: s.startOCR, ReportError: s.reportError, Closed: s.pinClosed,
		Save: func(img image.Image) error {
			cfg := s.config()
			cfg.Options.Copy = false
			_, err := saveScreenshot(cfg.Folder, img, cfg.Options, false)
			return err
		},
		AfterOutput: func(saved bool) {
			if saved && s.main != nil && s.main.IsVisible() {
				if page := s.desk.page.Peek(); page == "home" || page == "history" {
					s.desk.loadGallery()
				}
			}
			s.releaseWhenIdle()
		},
	})
	if err := p.Open(); err != nil {
		return nil, err
	}
	s.pins = append(s.pins, p)
	return p, nil
}

func (s *Studio) pinClosed(p *pin.Window) {
	if i := slices.Index(s.pins, p); i >= 0 {
		s.pins = slices.Delete(s.pins, i, i+1)
	}
	if !s.quitting {
		s.releaseWhenIdle()
	}
}

func (d *dashboard) pinPreview() {
	if d.photo == nil || d.s.active() != nil {
		return
	}
	layout, err := desktop.Current(false)
	if !d.check(err) {
		return
	}
	size := d.photo.src.Rect.Size()
	frame := pin.InitialFrame(size, image.Rectangle{}, layout.Screens[0].Work)
	pin, err := d.s.newPin(&pinImage{Size: size, Frame: frame, pixels: d.photo.src})
	if !d.check(err) {
		return
	}
	if d.s.tray != nil {
		d.s.hideToTray()
	} else {
		d.s.main.Minimize()
	}
	pin.Native().ShowInactive()
}

func (s *Studio) pinsVisible() bool {
	for _, p := range s.pins {
		if p.Native().IsVisible() {
			return true
		}
	}
	return false
}

func (s *Studio) showPins(visible bool) {
	for _, p := range s.pins {
		if visible {
			p.Native().ShowInactive()
		} else {
			p.Hide()
		}
	}
}
