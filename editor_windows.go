package main

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/png"

	"jietuluping/internal/capture"
)

// Choice uses pixels of the frozen bitmap, independent of Windows scaling.
// Ink is a transparent PNG covering exactly the selected area. The original
// screenshot never makes a round trip through the canvas or the IPC bridge.
type Choice struct {
	Picker int    `json:"picker"`
	Action string `json:"action"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	W      int    `json:"w"`
	H      int    `json:"h"`
	Ink    []byte `json:"ink"`
}

type selection struct {
	rect   image.Rectangle
	action string
	ink    image.Image
}

func (c Choice) validate(kind string, size image.Point) (selection, error) {
	if c.X < 0 || c.Y < 0 || c.W < 1 || c.H < 1 || c.W > size.X || c.H > size.Y || c.X > size.X-c.W || c.Y > size.Y-c.H {
		return selection{}, errors.New("请在画面内框选")
	}
	p := selection{rect: image.Rect(c.X, c.Y, c.X+c.W, c.Y+c.H), action: c.Action}
	if kind == "video" {
		if c.Action != "record" || len(c.Ink) > 0 {
			return selection{}, errors.New("请选择录制区域")
		}
		r, err := capture.VideoRect(p.rect)
		p.rect = r
		return p, err
	}
	if c.Action == "scroll" {
		if len(c.Ink) != 0 {
			return selection{}, errors.New("请先截长图，拼接完成后再添加标注")
		}
		return p, capture.CheckScrollSize(p.rect.Size())
	}
	if c.Action != "finish" && c.Action != "copy" && c.Action != "save" {
		return selection{}, errors.New("请选择保存或复制")
	}
	if len(c.Ink) == 0 {
		return p, nil
	}
	meta, err := png.DecodeConfig(bytes.NewReader(c.Ink))
	if err != nil || meta.Width != c.W || meta.Height != c.H || len(c.Ink) > c.W*c.H*5+65536 {
		return selection{}, errors.New("标注图层与选区不匹配，请重试")
	}
	p.ink, err = png.Decode(bytes.NewReader(c.Ink))
	if err != nil {
		return selection{}, errors.New("无法读取标注图层，请重试")
	}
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

func (p selection) flatten(src image.Image) image.Image {
	if p.ink == nil {
		if crop, ok := src.(interface {
			SubImage(image.Rectangle) image.Image
		}); ok {
			return crop.SubImage(p.rect)
		}
	}
	dst := image.NewRGBA(image.Rectangle{Max: p.rect.Size()})
	draw.Draw(dst, dst.Bounds(), src, p.rect.Min, draw.Src)
	if p.ink != nil {
		draw.Draw(dst, dst.Bounds(), p.ink, image.Point{}, draw.Over)
	}
	return dst
}
