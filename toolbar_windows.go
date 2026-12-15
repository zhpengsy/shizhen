package main

import (
	"fmt"
	"strconv"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type handle struct {
	id   string
	x, y float32
}

func handles(a ui.Rect) [8]handle {
	x, y, r, b := a.X, a.Y, a.X+a.W, a.Y+a.H
	mx, my := (x+r)/2, (y+b)/2
	return [8]handle{{"nw", x, y}, {"n", mx, y}, {"ne", r, y}, {"e", r, my}, {"se", r, b}, {"s", mx, b}, {"sw", x, b}, {"w", x, my}}
}
func (e *editor) brushTip(p *ui.Painter) {
	m := e.makeMark(e.point(e.tip.X, e.tip.Y))
	x, y := e.tip.X, e.tip.Y
	diameter := float32(m.width) * e.zoom
	if e.tool == "number" {
		diameter = float32(m.font) * 1.45 * e.zoom
	}
	if e.tool == "mosaic" && !e.maskBrush {
		diameter = float32(m.block) * e.zoom
	}
	r := box(x-diameter/2, y-diameter/2, diameter, diameter)
	radius := diameter / 2
	if e.tool == "mosaic" && !e.maskBrush {
		p.StrokeDashed(r, ink, 1, 2.5)
		p.StrokeDashed(r, white, 1, 1)
	} else {
		p.Border(box(r.X-2, r.Y-2, r.W+4, r.H+4), ink, 1, radius+2)
		p.Border(box(r.X-1, r.Y-1, r.W+2, r.H+2), white, 1, radius+1)
		c := m.color
		if e.tool == "highlighter" {
			c = st.RGBA(c.R, c.G, c.B, .41)
		}
		if e.tool != "mosaic" {
			p.Fill(r, c, radius)
		}
	}
	switch e.tool {
	case "number":
		label(p, r, strconv.Itoa(m.number), float32(m.font)*.78*e.zoom, pick(m.color == white, ink, white), true)
	case "mosaic":
		p.Fill(box(x-2, y-2, 4, 4), white, 2)
		p.Fill(box(x-1, y-1, 2, 2), ink, 1)
	}
}
func (e *editor) targetBox(key, title string, r ui.Rect) {
	e.targets = append(e.targets, hitTarget{key, title, r})
}
func floating(p *ui.Painter, r ui.Rect) {
	p.Shadow(r, 9, 0, 3, 14, 0, st.RGBA(19, 32, 59, .20))
	p.Fill(r, white, 9)
	p.Border(r, st.RGBA(40, 64, 100, .16), 1, 9)
}
func (e *editor) toolPosition(a, work ui.Rect, w, h, extra float32) (ui.Rect, ui.Rect) {
	left, top, right, bottom := work.X+8, work.Y+8, work.X+work.W-8, work.Y+work.H-8
	x, y := a.X+a.W-w, a.Y+a.H+9
	above := false
	if e.manual != nil {
		x, y = e.manual.X, e.manual.Y
	} else if e.long {
		x, y = work.X+(work.W-w)/2, bottom-h-8
	} else if y+h+extra > bottom {
		if a.Y-top > h+extra+10 {
			above = true
			y = a.Y - h - 9
		} else {
			x = a.X + (a.W-w)/2
			y = bottom - h - 7
		}
	}
	x, y = clamp(x, left, right-w), clamp(y, top, bottom-h)
	pw := min(right-left, pick(e.tool == "mosaic", float32(202), float32(326)))
	py := y + h + 5
	if above || py+31 > bottom {
		py = y - 36
	}
	return box(x, y, w, h), box(clamp(x, left, right-pw), clamp(py, top, bottom-31), pw, 31)
}

var toolHints = map[string]string{
	"cursor": "移动选区或标注 (V)", "box": "矩形 (R)", "ellipse": "椭圆 (O)", "arrow": "箭头 (A)",
	"pen": "画笔 (P)", "highlighter": "荧光笔 (H)", "mosaic": "马赛克 (M)", "text": "文字 (T)", "number": "序号 (N)",
	"undo": "撤销 (Ctrl+Z)", "redo": "重做 (Ctrl+Y)", "trash": "删除标注 (Delete)", "scroll": "长截图 (L)",
	"pin":  "钉在桌面 (F3)",
	"ocr":  "识别文字 (Ctrl+Shift+C)",
	"save": "仅保存 (Ctrl+S)", "copy": "仅复制 (Ctrl+C)", "reset": "重新框选", "close": "取消 (Esc)",
	"finish": "完成 (Enter)", "record": "开始录制 (Enter)", "full": "选择全屏", "drag": "拖动工具栏",
}

func (e *editor) toolbar(p *ui.Painter, a, work ui.Rect) {
	keys := []string{"drag"}
	video := e.state.Kind == "video"
	if !video {
		keys = append(keys, "cursor", "box", "ellipse", "arrow", "pen", "highlighter", "mosaic", "text", "number", "|", "undo", "redo")
		if e.focus >= 0 {
			keys = append(keys, "trash")
		}
		keys = append(keys, "|")
		if e.allowScroll() {
			keys = append(keys, "scroll")
		}
		keys = append(keys, "ocr", "pin", "save", "copy")
	} else {
		keys = append(keys, "width", "×", "height", "|", "full")
	}
	keys = append(keys, "reset", "close", e.confirm())
	stride := func(k string) float32 {
		switch k {
		case "drag", "×":
			return 16
		case "|":
			return 9
		case "width", "height":
			return 57
		case "record":
			return pick(e.state.GIF, float32(87), float32(81))
		}
		return 26
	}
	width := float32(0)
	for _, k := range keys {
		width += stride(k)
	}
	ratio := min(float32(1), (work.W-24)/width)
	showPalette := !video && e.tool != "cursor"
	bar, palette := e.toolPosition(a, work, width*ratio+8, 34, pick(showPalette, float32(36), 0))
	e.bar = bar
	floating(p, bar)
	e.targetBox("", "", bar)
	x := bar.X + 4
	for _, key := range keys {
		w := stride(key) * ratio
		b := box(x, bar.Y+5, w, 24)
		x += w
		switch key {
		case "|":
			p.Fill(box(b.X+b.W/2, b.Y+5, 1, 14), stroke, 0)
			continue
		case "×":
			label(p, b, "×", 12, muted, false)
			continue
		case "width", "height":
			value := pick(key == "width", e.area.Dx(), e.area.Dy())
			e.targetBox(key, "修改录制尺寸", b)
			p.Fill(b, soft, 5)
			label(p, b, strconv.Itoa(value), 12, ink, true)
			continue
		}
		disabled := key == "undo" && len(e.undo) == 0 || key == "redo" && len(e.redo) == 0
		active := key == e.tool || inside(b, e.tip.X, e.tip.Y)
		icon, c := key, ink
		bg := box(b.X+1, b.Y, b.W-2, 24)
		if disabled {
			c = st.Hex("#b2bccd")
		} else if active {
			c = blue
			p.Fill(bg, pale, 5)
		}
		if key == "drag" {
			c = muted
		}
		if key == "scroll" {
			icon = "longShot"
			c = blue
		}
		if key == "reset" || key == "full" {
			icon = "region"
		}
		if key == "full" {
			icon = "maximize"
		}
		title := toolHints[key]
		if key == e.confirm() {
			p.Fill(bg, blue, 6)
			icon, c = "check", white
			if video {
				label(p, b, pick(e.state.GIF, "录制 GIF", "开始录制"), 13, white, true)
				e.targetBox(key, title, b)
				continue
			}
			if e.state.Copy {
				title = "保存并复制 (Enter)"
			}
		}
		size := min(b.W-2, 15*ratio)
		p.Icon(vectors()[icon], box(b.X+(b.W-size)/2, b.Y+(24-size)/2, size, size), c)
		if !disabled {
			e.targetBox(key, title, b)
		}
	}
	if showPalette {
		e.palette(p, palette)
	}
	if h := e.target(e.tip.X, e.tip.Y); h != nil && h.title != "" && e.input.Peek() == nil && e.gesture == nil {
		y := bar.Y - 33
		if showPalette && palette.Y < bar.Y {
			y = palette.Y - 33
		}
		if y < work.Y+6 {
			y = bar.Y + bar.H + 5
			if showPalette && palette.Y > bar.Y {
				y = palette.Y + 36
			}
		}
		w := max(70, float32(len([]rune(h.title)))*11+12)
		b := box(clamp(h.rect.X+h.rect.W/2-w/2, work.X+5, work.X+work.W-w-5), y, w, 26)
		p.Fill(b, ink, 6)
		label(p, b, h.title, 12, white, false)
	}
}
func (e *editor) palette(p *ui.Painter, r ui.Rect) {
	floating(p, r)
	e.targetBox("", "", r)
	x := r.X + 7
	y := r.Y + r.H/2
	if e.tool == "mosaic" {
		for i, k := range []string{"mask", "brush"} {
			b := box(x, y-11, 45, 22)
			on := e.maskBrush == (i == 1)
			if on {
				p.Fill(b, pale, 5)
			}
			label(p, b, pick(i == 0, "框选", "涂抹"), 12, pick(on, blue, ink), true)
			e.targetBox(k, "", b)
			x += 46
		}
	} else {
		gap := min(26, (r.W-104)/8)
		for i, c := range colors {
			cx := x + gap/2
			circle := box(cx-7, y-7, 14, 14)
			p.Fill(circle, c, 7)
			p.Border(circle, st.RGBA(10, 24, 39, .18), 1, 7)
			if i == e.color {
				p.Border(box(cx-10, y-10, 20, 20), blue, 1.6, 10)
			}
			e.targetBox(fmt.Sprint("color", i), "", box(x, r.Y, gap, r.H))
			x += gap
		}
	}
	p.Fill(box(x+4, r.Y+7, 1, 17), stroke, 0)
	x += 10
	for i, d := range []float32{5, 8, 12} {
		b := box(x, y-11, 25, 22)
		if i == e.weight {
			p.Fill(b, pale, 5)
		}
		p.Fill(box(x+(25-d)/2, y-d/2, d, d), pick(i == e.weight, blue, ink), d/2)
		e.targetBox(fmt.Sprint("weight", i), "", b)
		x += 26
	}
}
func (e *editor) longControls(p *ui.Painter) {
	b := box(e.viewBox.W/2-118, 12, 236, 32)
	p.Fill(b, st.Hex("#344563"), 8)
	label(p, box(b.X, b.Y, 146, 32), pick(e.fit, "已显示完整长图", "滚动鼠标查看长图"), 13, white, false)
	action := box(b.X+146, b.Y, 90, 32)
	p.Fill(action, blue, 7)
	label(p, action, pick(e.fit, "放大浏览", "查看全图"), 13, white, true)
	e.targetBox("fit", "", action)
	if e.limit > 0 {
		track := box(e.viewport.X+e.viewport.W+14, e.clip.Y, 12, e.clip.H)
		p.Fill(track, muted, 6)
		p.Fill(e.scrollThumb(track), white, 6)
		e.targetBox("range", "", track)
	}
}

func (e *editor) scrollThumb(track ui.Rect) ui.Rect {
	h := min(track.H, max(24, track.H*track.H/e.viewport.H))
	return box(track.X, track.Y+(track.H-h)*e.offset/e.limit, track.W, h)
}
