package picker

import (
	"fmt"
	"image"
	"slices"
	"strconv"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/widget"
)

// Cache the theme pairs outside Draw. Moving the pointer repaints both bars.
var (
	toolbarPanel    = widget.Pair("#ffffff", "#222b3b")
	toolbarAccent   = widget.Pair("#2b63f2", "#b4d3ff")
	toolbarActive   = widget.Pair("#e5efff", "#2d5188")
	toolbarDisabled = widget.Pair("#b2bccd", "#77859d")
	toolbarEdge     = st.LightDark(st.RGBA(40, 64, 100, .16), st.RGBA(190, 209, 249, .22))
	swatchEdge      = st.LightDark(st.RGBA(10, 24, 39, .18), st.RGBA(255, 255, 255, .24))
	scrollRail      = widget.Pair("#607190", "#42516b")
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

func (e *Editor) brushTip(p *ui.Painter) {
	m := e.makeMark(e.point(e.tip.X, e.tip.Y))
	x, y := e.tip.X, e.tip.Y
	diameter := float32(m.width) * e.zoom
	if e.tool == "number" {
		diameter = float32(m.font) * 1.45 * e.zoom
	}
	if e.tool == "mosaic" && !e.maskBrush {
		diameter = float32(m.block) * e.zoom
	}
	r := widget.Box(x-diameter/2, y-diameter/2, diameter, diameter)
	radius := diameter / 2
	if e.tool == "mosaic" && !e.maskBrush {
		p.StrokeDashed(r, widget.Navy, 1, 2.5)
		p.StrokeDashed(r, widget.White, 1, 1)
	} else {
		p.Border(widget.Box(r.X-2, r.Y-2, r.W+4, r.H+4), widget.Navy, 1, radius+2)
		p.Border(widget.Box(r.X-1, r.Y-1, r.W+2, r.H+2), widget.White, 1, radius+1)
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
		widget.Label(p, r, strconv.Itoa(m.number), float32(m.font)*.78*e.zoom, widget.Pick(m.color == widget.White, widget.Navy, widget.White), true)
	case "mosaic":
		p.Fill(widget.Box(x-2, y-2, 4, 4), widget.White, 2)
		p.Fill(widget.Box(x-1, y-1, 2, 2), widget.Navy, 1)
	}
}

func (e *Editor) targetBox(key, title string, r ui.Rect) {
	e.targets = append(e.targets, hitTarget{key, title, r})
}

func floating(p *ui.Painter, r ui.Rect) {
	p.Shadow(r, 9, 0, 3, 14, 0, st.RGBA(19, 32, 59, .20))
	p.Fill(r, toolbarPanel, 9)
	p.Border(r, toolbarEdge, 1, 9)
}

func (e *Editor) toolPosition(a, work ui.Rect, w, h, extra float32) (ui.Rect, ui.Rect) {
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
	x, y = widget.Clamp(x, left, right-w), widget.Clamp(y, top, bottom-h)
	pw := min(right-left, widget.Pick(e.tool == "mosaic", float32(202), float32(326)))
	py := y + h + 5
	if above || py+31 > bottom {
		py = y - 36
	}
	return widget.Box(x, y, w, h), widget.Box(widget.Clamp(x, left, right-pw), widget.Clamp(py, top, bottom-31), pw, 31)
}

func ToolHint(action string) string { return toolHints[action] }

// Try both outside edges before covering the selection. Leave room for
// the taller text input, even if the toolbar was moved by hand.
func (e *Editor) badgeBounds(a, work ui.Rect) ui.Rect {
	left, right := work.X+6, work.X+work.W-118
	top, bottom := work.Y+7, work.Y+work.H-30
	x := widget.Clamp(a.X, left, right)
	for _, pos := range []ui.Point{
		widget.Point(x, widget.Clamp(a.Y-32, top, bottom)),
		widget.Point(x, a.Y+a.H+8),
		widget.Point(x, a.Y+8),
		widget.Point(x, top),
		widget.Point(right, top),
		widget.Point(left, bottom),
	} {
		if pos.Y < top || pos.Y > bottom {
			continue
		}
		reserved := widget.Box(pos.X-4, pos.Y-4, 119, 38)
		if !slices.ContainsFunc(e.targets, func(h hitTarget) bool {
			return !reserved.Intersect(h.rect).Empty()
		}) {
			return widget.Box(pos.X, pos.Y, 111, 24)
		}
	}
	return ui.Rect{}
}

func (e *Editor) sizeBadge(p *ui.Painter, a, work ui.Rect, size image.Point) {
	r := e.badgeBounds(a, work)
	if r.Empty() {
		return
	}
	p.Fill(r, widget.Navy, 6)
	if e.state.Kind != "shot" || e.tool != "cursor" || e.area.Empty() || e.gesture != nil || e.finished {
		widget.Label(p, r, fmt.Sprintf("%d × %d", size.X, size.Y), 13, widget.White, true)
		return
	}
	widget.Label(p, r, "×", 12, st.Hex("#aac4ef"), false)
	for i, key := range []string{"width", "height"} {
		field := widget.Box(r.X+2+float32(i)*60, r.Y+1, 47, r.H-2)
		if widget.Inside(field, e.tip.X, e.tip.Y) {
			p.Fill(field, st.Hex("#375582"), 5)
		}
		widget.Label(p, field, strconv.Itoa(widget.Pick(i == 0, size.X, size.Y)), 13, widget.White, true)
		e.targetBox(key, "", field)
	}
}

var toolHints = map[string]string{
	"cursor": "移动或编辑 (V)   复制标注 (Ctrl+D)", "box": "矩形 (R)", "ellipse": "椭圆 (O)", "arrow": "箭头 (A)",
	"pen": "画笔 (P)", "highlighter": "荧光笔 (H)", "mosaic": "马赛克 (M)", "text": "文字 (T)", "number": "序号 (N)",
	"undo": "撤销 (Ctrl+Z)", "redo": "重做 (Ctrl+Y)", "trash": "删除标注 (Delete)", "scroll": "长截图 (L)",
	"pin":  "钉在桌面 (F3)",
	"ocr":  "识别文字 (Ctrl+Shift+C)",
	"save": "仅保存 (Ctrl+S)", "copy": "仅复制 (Ctrl+C)", "reset": "重新框选", "close": "取消 (Esc)",
	"finish": "完成 (Enter)", "record": "开始录制 (Enter)", "full": "选择全屏", "drag": "拖动工具栏",
}

func (e *Editor) toolbar(p *ui.Painter, a, work ui.Rect) {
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
	keys = append(keys, "reset", "close", e.ConfirmAction())
	stride := func(k string) float32 {
		switch k {
		case "drag", "×":
			return 16
		case "|":
			return 9
		case "width", "height":
			return 57
		case "record":
			return widget.Pick(e.state.GIF, float32(87), float32(81))
		}
		return 26
	}
	width := float32(0)
	for _, k := range keys {
		width += stride(k)
	}
	ratio := min(float32(1), (work.W-24)/width)
	showPalette := !video && (e.tool != "cursor" || e.selectedStyle() != nil)
	bar, palette := e.toolPosition(a, work, width*ratio+8, 34, widget.Pick(showPalette, float32(36), 0))
	e.bar = bar
	floating(p, bar)
	e.targetBox("", "", bar)
	x := bar.X + 4
	for _, key := range keys {
		w := stride(key) * ratio
		b := widget.Box(x, bar.Y+5, w, 24)
		x += w
		switch key {
		case "|":
			p.Fill(widget.Box(b.X+b.W/2, b.Y+5, 1, 14), widget.Stroke, 0)
			continue
		case "×":
			widget.Label(p, b, "×", 12, widget.Muted, false)
			continue
		case "width", "height":
			value := widget.Pick(key == "width", e.area.Dx(), e.area.Dy())
			e.targetBox(key, "修改录制尺寸", b)
			p.Fill(b, widget.Soft, 5)
			widget.Label(p, b, strconv.Itoa(value), 12, widget.Ink, true)
			continue
		}
		disabled := key == "undo" && len(e.undo) == 0 || key == "redo" && len(e.redo) == 0
		active := key == e.tool || widget.Inside(b, e.tip.X, e.tip.Y)
		icon, c := key, widget.Ink
		bg := widget.Box(b.X+1, b.Y, b.W-2, 24)
		if disabled {
			c = toolbarDisabled
		} else if active {
			c = toolbarAccent
			p.Fill(bg, toolbarActive, 5)
		}
		if key == "drag" {
			c = widget.Muted
		}
		if key == "scroll" {
			icon = "longShot"
			c = toolbarAccent
		}
		if key == "reset" || key == "full" {
			icon = "region"
		}
		if key == "full" {
			icon = "maximize"
		}
		title := ToolHint(key)
		if key == e.ConfirmAction() {
			p.Fill(bg, widget.Blue, 6)
			icon, c = "check", widget.White
			if video {
				widget.Label(p, b, widget.Pick(e.state.GIF, "录制 GIF", "开始录制"), 13, widget.White, true)
				e.targetBox(key, title, b)
				continue
			}
			if e.state.Copy {
				title = "保存并复制 (Enter)"
			}
		}
		size := min(b.W-2, 15*ratio)
		p.Icon(widget.Vectors()[icon], widget.Box(b.X+(b.W-size)/2, b.Y+(24-size)/2, size, size), c)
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
		b := widget.Box(widget.Clamp(h.rect.X+h.rect.W/2-w/2, work.X+5, work.X+work.W-w-5), y, w, 26)
		p.Fill(b, widget.Navy, 6)
		widget.Label(p, b, h.title, 12, widget.White, false)
	}
}

func (e *Editor) palette(p *ui.Painter, r ui.Rect) {
	floating(p, r)
	e.targetBox("", "", r)
	x := r.X + 7
	y := r.Y + r.H/2
	current, weight := colors[e.color], e.weight
	if m := e.selectedStyle(); m != nil {
		current, weight = m.color, m.weight
	}
	if e.tool == "mosaic" {
		for i, k := range []string{"mask", "brush"} {
			b := widget.Box(x, y-11, 45, 22)
			on := e.maskBrush == (i == 1)
			if on {
				p.Fill(b, toolbarActive, 5)
			}
			widget.Label(p, b, widget.Pick(i == 0, "框选", "涂抹"), 12, widget.Pick(on, toolbarAccent, widget.Ink), true)
			e.targetBox(k, "", b)
			x += 46
		}
	} else {
		gap := min(26, (r.W-104)/8)
		for i, c := range colors {
			cx := x + gap/2
			circle := widget.Box(cx-7, y-7, 14, 14)
			p.Fill(circle, c, 7)
			p.Border(circle, swatchEdge, 1, 7)
			if c == current {
				p.Border(widget.Box(cx-10, y-10, 20, 20), toolbarAccent, 1.6, 10)
			}
			e.targetBox(fmt.Sprint("color", i), "", widget.Box(x, r.Y, gap, r.H))
			x += gap
		}
	}
	p.Fill(widget.Box(x+4, r.Y+7, 1, 17), widget.Stroke, 0)
	x += 10
	title := widget.Pick(e.brushTool(), "调整粗细 (Ctrl+滚轮)", "")
	for i, d := range []float32{5, 8, 12} {
		b := widget.Box(x, y-11, 25, 22)
		if i == weight {
			p.Fill(b, toolbarActive, 5)
		}
		p.Fill(widget.Box(x+(25-d)/2, y-d/2, d, d), widget.Pick(i == weight, toolbarAccent, widget.Ink), d/2)
		e.targetBox(fmt.Sprint("weight", i), title, b)
		x += 26
	}
}

func (e *Editor) longControls(p *ui.Painter) {
	b := widget.Box(e.viewBox.W/2-118, 12, 236, 32)
	e.targetBox("", "", b)
	p.Fill(b, st.Hex("#344563"), 8)
	widget.Label(p, widget.Box(b.X, b.Y, 146, 32), widget.Pick(e.fit, "已显示完整长图", "滚动鼠标查看长图"), 13, widget.White, false)
	action := widget.Box(b.X+146, b.Y, 90, 32)
	p.Fill(action, widget.Blue, 7)
	widget.Label(p, action, widget.Pick(e.fit, "放大浏览", "查看全图"), 13, widget.White, true)
	e.targetBox("fit", "", action)
	if e.limit > 0 {
		track := widget.Box(e.viewport.X+e.viewport.W+14, e.clip.Y, 12, e.clip.H)
		p.Fill(track, scrollRail, 6)
		p.Fill(e.scrollThumb(track), widget.White, 6)
		e.targetBox("range", "", track)
	}
}

func (e *Editor) scrollThumb(track ui.Rect) ui.Rect {
	h := min(track.H, max(24, track.H*track.H/e.viewport.H))
	return widget.Box(track.X, track.Y+(track.H-h)*e.offset/e.limit, track.W, h)
}
