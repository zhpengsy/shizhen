package main

import (
	"errors"
	"image"
	"image/draw"

	"jietuluping/internal/capture"
)

// Choice uses pixels of the frozen bitmap, independent of Windows scaling.
// Edited holds the final crop only when annotations were applied.
type Choice struct {
	Picker int
	Action string
	X      int
	Y      int
	W      int
	H      int
	Edited *image.RGBA
}

type selection struct {
	rect   image.Rectangle
	action string
	edited *image.RGBA
}

func (c Choice) validate(kind string, size image.Point) (selection, error) {
	if c.X < 0 || c.Y < 0 || c.W < 1 || c.H < 1 || c.W > size.X || c.H > size.Y || c.X > size.X-c.W || c.Y > size.Y-c.H {
		return selection{}, errors.New("请在画面内框选")
	}
	p := selection{rect: image.Rect(c.X, c.Y, c.X+c.W, c.Y+c.H), action: c.Action}
	if kind == "video" {
		if c.Action != "record" || c.Edited != nil {
			return selection{}, errors.New("请选择录制区域")
		}
		r, err := capture.VideoRect(p.rect)
		p.rect = r
		return p, err
	}
	if c.Action == "scroll" {
		if c.Edited != nil {
			return selection{}, errors.New("请先截长图，拼接完成后再添加标注")
		}
		return p, capture.CheckScrollSize(p.rect.Size())
	}
	if c.Action != "finish" && c.Action != "copy" && c.Action != "save" && c.Action != "pin" && c.Action != "ocr" {
		return selection{}, errors.New("请选择有效的截图操作")
	}
	if c.Edited != nil && c.Edited.Bounds() != (image.Rectangle{Max: p.rect.Size()}) {
		return selection{}, errors.New("标注图层与选区不匹配，请重试")
	}
	p.edited = c.Edited
	return p, nil
}

func (s *Studio) Submit(c Choice) error {
	expired := errors.New("此选区已关闭，请重新框选")
	s.mu.Lock()
	j := s.job
	if j == nil || j.picker == 0 || j.picker != c.Picker {
		s.mu.Unlock()
		return expired
	}
	if c.Action == "scroll" && !j.allowScroll {
		s.mu.Unlock()
		return errors.New("请从桌面重新框选滚动区域")
	}
	size := j.size
	s.mu.Unlock()
	p, err := c.validate(j.kind, size)
	if err != nil {
		return err
	}

	// A delayed export must never complete a later screenshot or recording.
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.job != j || j.picker != c.Picker || j.ctx.Err() != nil {
		return expired
	}
	j.picker = 0
	j.selection <- p
	return nil
}

func (p selection) crop(src image.Image) image.Image {
	if p.edited != nil {
		return p.edited
	}
	if crop, ok := src.(interface {
		SubImage(image.Rectangle) image.Image
	}); ok {
		return crop.SubImage(p.rect)
	}
	return copyCrop(src, p.rect)
}

func copyCrop(src image.Image, area image.Rectangle) *image.RGBA {
	dst := image.NewRGBA(image.Rectangle{Max: area.Size()})
	draw.Draw(dst, dst.Bounds(), src, area.Min, draw.Src)
	return dst
}

// MyGo can wrap a tightly packed, zero-origin RGBA directly. Rebase
// full-width strips without copying any pixels. For display only, never
// draw annotations into a view of the source.
func rgbaView(src image.Image, r image.Rectangle) *image.RGBA {
	if img, ok := src.(*image.RGBA); ok && r.In(img.Rect) && img.Stride == r.Dx()*4 {
		start := img.PixOffset(r.Min.X, r.Min.Y)
		end := start + img.Stride*r.Dy()
		return &image.RGBA{Pix: img.Pix[start:end:end], Stride: img.Stride, Rect: image.Rectangle{Max: r.Size()}}
	}
	return copyCrop(src, r)
}
