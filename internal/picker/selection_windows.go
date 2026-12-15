package picker

import (
	"errors"
	"image"

	"jietuluping/internal/capture"
	"jietuluping/internal/media"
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

type Selection struct {
	Rect   image.Rectangle
	Action string
	Edited *image.RGBA
}

func (c Choice) Validate(kind string, size image.Point) (Selection, error) {
	if c.X < 0 || c.Y < 0 || c.W < 1 || c.H < 1 || c.W > size.X || c.H > size.Y || c.X > size.X-c.W || c.Y > size.Y-c.H {
		return Selection{}, errors.New("请在画面内框选")
	}
	p := Selection{Rect: image.Rect(c.X, c.Y, c.X+c.W, c.Y+c.H), Action: c.Action}
	if kind == "video" {
		if c.Action != "record" || c.Edited != nil {
			return Selection{}, errors.New("请选择录制区域")
		}
		r, err := capture.VideoRect(p.Rect)
		p.Rect = r
		return p, err
	}
	if c.Action == "scroll" {
		if c.Edited != nil {
			return Selection{}, errors.New("请先截长图，拼接完成后再添加标注")
		}
		return p, capture.CheckScrollSize(p.Rect.Size())
	}
	if c.Action != "finish" && c.Action != "copy" && c.Action != "save" && c.Action != "pin" && c.Action != "ocr" {
		return Selection{}, errors.New("请选择有效的截图操作")
	}
	if c.Edited != nil && c.Edited.Bounds() != (image.Rectangle{Max: p.Rect.Size()}) {
		return Selection{}, errors.New("标注图层与选区不匹配，请重试")
	}
	p.Edited = c.Edited
	return p, nil
}

func (p Selection) Crop(src image.Image) image.Image {
	if p.Edited != nil {
		return p.Edited
	}
	if crop, ok := src.(interface {
		SubImage(image.Rectangle) image.Image
	}); ok {
		return crop.SubImage(p.Rect)
	}
	return media.CopyCrop(src, p.Rect)
}
