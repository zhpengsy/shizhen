package editor

import (
	"errors"
	"slices"
	"time"
)

// AddCaptions commits the whole result once. If replacement is requested,
// retain portions of existing moving subtitles outside the selected range.
func (t *Timeline) AddCaptions(add []Item, start, end time.Duration, replace bool) error {
	p := t.state
	if len(add) == 0 || start < 0 || start >= end || end > p.Clips.Duration() {
		return errors.New("当前范围没有可添加的字幕")
	}
	if len(add) > MaxItems {
		return errors.New("字幕数量过多，请缩小识别范围")
	}
	for _, x := range add {
		if x.Kind != "text" || x.Start < start || !x.Valid(end) {
			return errors.New("字幕时间或文字无效")
		}
	}
	items := make([]Item, 0, len(p.Items)+len(add))
	for _, x := range p.Items {
		if !replace || x.Kind != "text" || x.End <= start || x.Start >= end {
			items = append(items, x)
			continue
		}
		if x.Start < start {
			left := x
			left.End = start
			if !x.To.Empty() {
				left.To = x.Position(start)
			}
			items = append(items, left)
		}
		if x.End > end {
			right := x
			right.Start = end
			if !x.To.Empty() {
				right.Rect = x.Position(end)
			}
			items = append(items, right)
		}
	}
	if len(items)+len(add) > MaxItems {
		return errors.New("字幕和图片合计超过 4096 条，请缩小范围或移除旧字幕")
	}
	p.Items = append(items, add...)
	t.commitProject(p)
	return nil
}

func (t *Timeline) CopyCaptionStyle(index int) bool {
	p := t.state
	if index < 0 || index >= len(p.Items) || p.Items[index].Kind != "text" {
		return false
	}
	src := p.Items[index]
	p.Items = slices.Clone(p.Items)
	for k, x := range p.Items {
		if x.Kind == "text" {
			x.Color, x.Font, x.Plain, x.Outline = src.Color, src.Font, src.Plain, src.Outline
			p.Items[k] = x
		}
	}
	return t.commitProject(p)
}
