package main

import (
	"errors"
	"fmt"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jietuluping/internal/capture"
)

func round(n float32) int { return int(math.Round(float64(n))) }
func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
func clamp(n, low, high float32) float32 { return max(low, min(high, n)) }
func rectF(r image.Rectangle) ui.Rect {
	return box(float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy()))
}
func (r PickerRect) rect() image.Rectangle   { return image.Rect(r.X, r.Y, r.X+r.W, r.Y+r.H) }
func inside(r ui.Rect, x, y float32) bool    { return x >= r.X && y >= r.Y && x < r.X+r.W && y < r.Y+r.H }
func pointF(x, y float32) ui.Point           { return ui.Point{X: x, Y: y} }
func frame(a, b image.Point) image.Rectangle { return image.Rect(a.X, a.Y, b.X, b.Y) }
func bounded(r, limit image.Rectangle) image.Rectangle {
	if r.Empty() {
		return image.Rectangle{}
	}
	size := r.Size()
	start := image.Pt(max(limit.Min.X, min(r.Min.X, limit.Max.X-size.X)), max(limit.Min.Y, min(r.Min.Y, limit.Max.Y-size.Y)))
	return image.Rectangle{Min: start, Max: start.Add(size)}.Intersect(limit)
}

type gesture struct {
	action       string
	start        image.Point
	point        ui.Point
	area, target image.Rectangle
	bar          ui.Rect
	draft        *mark
	clicks       int
}
type editField struct {
	kind  string
	field *ui.TextInputElement
	pos   image.Point
	rect  ui.Rect
	value *ui.Signal[string]
	index int
}
type hitTarget struct {
	key, title string
	rect       ui.Rect
}
type editor struct {
	state   ToolState
	src     image.Image
	submit  func(Choice) error
	cancel  func()
	surface ui.Element
	cursor  *ui.Signal[st.CursorShape]
	input   *ui.Signal[*editField]
	// All selection and annotation coordinates stay in bitmap pixels.
	// Only the viewport and the floating controls use DIPs.
	area, hover             image.Rectangle
	screen                  int
	zoom, offset, limit     float32
	viewBox, viewport, clip ui.Rect
	fit, long, finished     bool
	tip                     ui.Point
	hasTip                  bool
	gesture                 *gesture
	focus                   int
	tool                    string
	color, weight           int
	maskBrush               bool
	grid                    *pixelGrid
	marks                   []*mark
	undo, redo              [][]*mark
	sourceTiles             map[image.Point]*ui.Bitmap
	bar                     ui.Rect
	manual                  *ui.Point
	targets                 []hitTarget
	notice                  string
}

func newEditor(state ToolState, src image.Image, submit func(Choice) error, cancel func()) *editor {
	e := &editor{state: state, src: src, submit: submit, cancel: cancel, tool: "cursor", weight: 1, focus: -1, zoom: 1,
		input: ui.NewSignal[*editField](nil), cursor: ui.NewSignal(st.CursorCrosshair),
		sourceTiles: make(map[image.Point]*ui.Bitmap), notice: state.Hint}
	if state.Full {
		e.area = src.Bounds()
	}
	if c := state.Cursor; c != nil {
		e.snap(image.Pt(c.X, c.Y), false)
	}
	return e
}
func (e *editor) allowScroll() bool {
	return !e.state.Existing && !e.state.Long && e.state.Kind == "shot"
}
func (e *editor) confirm() string {
	return pick(e.state.Kind == "video", "record", "finish")
}
func (e *editor) view() {
	ui.Box().Style(st.Size(st.Fill)).Children(func() {
		e.surface = ui.Box().Style(st.Size(st.Fill), st.Cursor(e.cursor)).Focusable().AutoFocus().
			Draw(e.paint).OnPointer(e.pointer).OnKey(e.key).
			OnPointerMove(func(x, y float32) { e.move(x, y, ui.Current().Modifiers()) }).
			OnHover(func(in bool) {
				if !in && e.gesture == nil {
					e.hasTip = false
					e.surface.Repaint()
				}
			}).
			OnScroll(func(ev ui.ScrollEvent) bool {
				if !e.long || e.fit || e.gesture != nil || e.input.Peek() != nil {
					return false
				}
				_, dy := ev.Distance()
				e.offset = clamp(e.offset+dy, 0, e.limit)
				e.surface.Repaint()
				return true
			})
		ui.DynamicOn(e.input.Get, func(f *editField) {
			if f == nil {
				return
			}
			r := f.rect
			style := st.Of(st.Position(st.Absolute), st.Left(r.X), st.Top(r.Y), st.Width(r.W),
				st.BorderWidth(1), st.BorderColor(blue), st.Background(white), st.Radius(5))
			if f.kind == "text" {
				text := ui.TextArea(f.value).Lines(1, 6).Placeholder("输入文字")
				text.OnTextKey(func(k ui.TextKey) bool {
					if text.Composing() {
						return false
					}
					if k.Key == ui.KeyEscape {
						e.endInput(false)
						return true
					}
					if k.Key == ui.KeyEnter && k.Mods&ui.Shift == 0 {
						e.endInput(true)
						return true
					}
					return false
				})
				text.Style(style, st.FontSize([3]int{17, 24, 34}[e.weight]), st.TextColor(pick(e.color == 6, ink, colors[e.color])),
					st.FontWeight(st.Semibold), st.Padding(4)).AutoFocus()
			} else {
				t := ui.TextInput(f.value).OnSubmit(func() { e.endInput(true) })
				f.field = t
				t.OnTextKey(func(k ui.TextKey) bool {
					if k.Key == ui.KeyEscape {
						e.endInput(false)
						return true
					}
					return false
				})
				t.Style(style, st.Height(29), st.FontSize(13), st.Padding(3)).AutoFocus()
			}
		})
	})
}

func (e *editor) layout(r ui.Rect, scale float32) {
	e.viewBox, e.clip = r, r
	e.zoom = 1 / scale
	w, h := float32(e.src.Bounds().Dx()), float32(e.src.Bounds().Dy())
	e.viewport = box(0, 0, w*e.zoom, h*e.zoom)
	if !e.state.Existing && !e.state.Long {
		return
	}
	e.long = e.state.Long || h > w*1.6 && h > r.H-165
	avail := max(1, r.H-155)
	e.zoom = min((r.W-80)/w, avail/h, 2)
	if e.long && !e.fit {
		e.zoom = min((r.W-80)/w, 1)
	}
	e.zoom = max(.001, e.zoom)
	w *= e.zoom
	h *= e.zoom
	e.clip = box(0, 58, r.W, avail)
	e.limit = max(0, h-avail)
	e.offset = clamp(e.offset, 0, e.limit)
	e.viewport = box((r.W-w)/2, e.clip.Y+max(0, (avail-h)/2)-e.offset, w, h)
}
func (e *editor) project(r image.Rectangle) ui.Rect {
	return box(e.viewport.X+float32(r.Min.X)*e.zoom, e.viewport.Y+float32(r.Min.Y)*e.zoom, float32(r.Dx())*e.zoom, float32(r.Dy())*e.zoom)
}
func (e *editor) point(x, y float32) image.Point {
	return image.Pt(round((x-e.viewport.X)/e.zoom), round((y-e.viewport.Y)/e.zoom))
}
func (e *editor) pixel(x, y float32) image.Point {
	return image.Pt(int(math.Floor(float64((x-e.viewport.X)/e.zoom))), int(math.Floor(float64((y-e.viewport.Y)/e.zoom))))
}
func (e *editor) track(pt image.Point) {
	for i, s := range e.state.Screens {
		if pt.In(s.Bounds.rect()) {
			e.screen = i
			return
		}
	}
}
func (e *editor) snap(pt image.Point, alt bool) {
	e.track(pt)
	e.hover = image.Rectangle{}
	if alt || !e.area.Empty() || e.state.Kind != "shot" {
		return
	}
	for _, w := range e.state.Windows {
		if pt.In(w.rect()) {
			e.hover = w.rect().Intersect(e.src.Bounds())
			return
		}
	}
}
func (e *editor) work() ui.Rect {
	if len(e.state.Screens) == 0 {
		return e.viewBox
	}
	best, index := 0, e.screen
	for i, s := range e.state.Screens {
		part := e.area.Intersect(s.Bounds.rect())
		if n := part.Dx() * part.Dy(); n > best {
			best, index = n, i
		}
	}
	return e.project(e.state.Screens[index].WorkArea.rect())
}
func (e *editor) whole() {
	e.area = e.src.Bounds()
	if len(e.state.Screens) > 0 {
		e.area = e.state.Screens[e.screen].Bounds.rect()
	}
	if e.state.Kind == "video" {
		e.area, _ = capture.VideoRect(e.area)
	}
	e.tool, e.focus, e.manual = "cursor", -1, nil
	e.hover = image.Rectangle{}
}
func (e *editor) commit(next []*mark) {
	e.undo = append(e.undo, e.marks)
	if len(e.undo) > 100 {
		e.undo = slices.Clone(e.undo[len(e.undo)-100:])
	}
	e.redo = nil
	e.marks = next
}
func (e *editor) add(m *mark) { e.commit(append(slices.Clone(e.marks), m)) }
func (e *editor) replace(i int, m *mark) {
	next := slices.Clone(e.marks)
	if m == nil {
		next = slices.Delete(next, i, i+1)
	} else {
		next[i] = m
	}
	e.commit(next)
}
func (e *editor) history(forward bool) {
	from, to := &e.undo, &e.redo
	if forward {
		from, to = to, from
	}
	if n := len(*from); n > 0 {
		*to = append(*to, e.marks)
		e.marks = (*from)[n-1]
		(*from)[n-1] = nil
		*from = (*from)[:n-1]
		e.focus = -1
	}
}
func (e *editor) finish(action string) error {
	if e.finished || e.area.Empty() {
		return errors.New("请先框选区域")
	}
	r := e.area
	c := Choice{Picker: e.state.Picker, X: r.Min.X, Y: r.Min.Y, W: r.Dx(), H: r.Dy(), Action: action}
	if action == "scroll" {
		if !e.allowScroll() {
			return errors.New("请从桌面重新框选滚动区域")
		}
		if len(e.marks) != 0 {
			return errors.New("请先截长图，拼接完成后再添加标注")
		}
	} else if len(e.marks) > 0 {
		c.Edited = copyCrop(e.src, r)
		paintInk(c.Edited, e.marks, r)
	}
	if err := e.submit(c); err != nil {
		return err
	}
	if action == "ocr" {
		e.notice = "正在识别文字…   Esc 取消"
	}
	e.finished = true
	return nil
}
func (e *editor) beginText(pt image.Point, index int) {
	value := ""
	if index >= 0 {
		m := e.marks[index]
		pt = m.from.Add(m.shift)
		value = m.text
		for i, c := range colors {
			if c == m.color {
				e.color = i
			}
		}
		e.weight = 1
		if float32(m.font)*e.zoom < 21 {
			e.weight = 0
		} else if float32(m.font)*e.zoom > 28 {
			e.weight = 2
		}
	}
	screen := e.work()
	pos := e.project(image.Rectangle{Min: pt, Max: pt})
	width := min(420, screen.W-18)
	pos.X = clamp(pos.X-4, screen.X+6, screen.X+screen.W-width-6)
	pos.Y = clamp(pos.Y-4, screen.Y+6, screen.Y+screen.H-130)
	pos.W = width
	e.input.Set(&editField{kind: "text", value: ui.NewSignal(value), rect: pos, index: index, pos: pt})
	e.hasTip = false
	e.cursor.Set(st.CursorDefault)
}
func (e *editor) endInput(apply bool) bool {
	f := e.input.Peek()
	if f == nil {
		return true
	}
	e.notice = ""
	v := strings.TrimSpace(f.value.Peek())
	if apply && f.kind == "text" {
		if v != "" {
			m := e.makeMark(f.pos)
			m.kind, m.text = "text", v
			if f.index >= 0 {
				m.font = e.marks[f.index].font
				e.replace(f.index, m)
			} else {
				e.add(m)
			}
		} else if f.index >= 0 {
			e.replace(f.index, nil)
			e.focus = -1
		}
	} else if apply {
		n, err := strconv.Atoi(v)
		size := e.area.Size()
		if f.kind == "width" {
			size.X = n
		} else {
			size.Y = n
		}
		if err != nil || size.X < 64 || size.Y < 64 || size.X > e.src.Bounds().Dx() || size.Y > e.src.Bounds().Dy() {
			e.notice = "录制尺寸至少 64 × 64，且不能超出屏幕"
			f.field.Focus()
			e.surface.Repaint()
			return false
		}
		size.X -= size.X % 2
		size.Y -= size.Y % 2
		e.area = bounded(image.Rectangle{Min: e.area.Min, Max: e.area.Min.Add(size)}, e.src.Bounds())
	}
	e.input.Set(nil)
	e.surface.Focus()
	e.surface.Repaint()
	return true
}
func (e *editor) target(x, y float32) *hitTarget {
	for i := len(e.targets) - 1; i >= 0; i-- {
		h := &e.targets[i]
		if inside(h.rect, x, y) {
			return h
		}
	}
	return nil
}
func (e *editor) command(key string) {
	e.notice = ""
	switch key {
	case "finish", "save", "copy", "record", "scroll", "pin", "ocr":
		if err := e.finish(key); err != nil {
			e.notice = err.Error()
		}
	case "close":
		e.cancel()
	case "undo", "redo":
		e.history(key == "redo")
	case "trash":
		if e.focus >= 0 {
			e.replace(e.focus, nil)
			e.focus = -1
		}
	case "reset":
		e.area = image.Rectangle{}
		e.hover = image.Rectangle{}
		e.tool, e.manual, e.focus = "cursor", nil, -1
		e.hasTip = false
		e.cursor.Set(st.CursorCrosshair)
	case "full":
		e.whole()
		e.move(e.tip.X, e.tip.Y, 0)
	case "fit":
		e.fit = !e.fit
		e.offset = 0
	case "mask", "brush":
		e.maskBrush = key == "brush"
	case "width", "height":
		n := pick(key == "width", e.area.Dx(), e.area.Dy())
		for _, h := range e.targets {
			if h.key == key {
				e.input.Set(&editField{kind: key, value: ui.NewSignal(strconv.Itoa(n)), rect: h.rect})
				break
			}
		}
	case "", "drag", "range":
	default:
		switch {
		case strings.HasPrefix(key, "color"):
			e.color, _ = strconv.Atoi(key[5:])
		case strings.HasPrefix(key, "weight"):
			e.weight, _ = strconv.Atoi(key[6:])
		default:
			e.tool, e.focus = key, -1
			// Keyboard tool switches have no pointer event to refresh the tip.
			e.move(e.tip.X, e.tip.Y, 0)
		}
	}
	e.surface.Repaint()
}
func (e *editor) key(k ui.KeyEvent) bool {
	if e.finished {
		if k.Key == ui.KeyEscape && e.cancel != nil {
			e.cancel()
		}
		return true
	}
	if k.Key == ui.KeyEscape {
		if e.input.Peek() != nil {
			e.endInput(false)
		} else if e.gesture != nil {
			e.area = e.gesture.area
			e.gesture = nil
			e.surface.Repaint()
		} else {
			e.cancel()
		}
		return true
	}
	if e.gesture != nil || e.input.Peek() != nil || k.Mods&ui.Alt != 0 {
		return false
	}
	ctrl := k.Mods&ui.Ctrl != 0
	if ctrl && k.Key == ui.KeyA {
		e.command("full")
		return true
	}
	if e.area.Empty() {
		return false
	}
	if k.Key == ui.KeyEnter {
		e.command(e.confirm())
		return true
	}
	n := pick(k.Mods&ui.Shift != 0, 10, 1)
	if delta, ok := map[ui.Key]image.Point{ui.KeyLeft: {X: -n}, ui.KeyRight: {X: n}, ui.KeyUp: {Y: -n}, ui.KeyDown: {Y: n}}[k.Key]; ok {
		e.area = bounded(e.area.Add(delta), e.src.Bounds())
		e.surface.Repaint()
		return true
	}
	if e.state.Kind == "video" {
		return false
	}
	key := map[ui.Key]string{ui.KeyV: "cursor", ui.KeyR: "box", ui.KeyO: "ellipse", ui.KeyA: "arrow", ui.KeyP: "pen",
		ui.KeyH: "highlighter", ui.KeyM: "mosaic", ui.KeyT: "text", ui.KeyN: "number", ui.KeyL: "scroll",
		ui.KeyDelete: "trash", ui.KeyBackspace: "trash", ui.KeyF3: "pin"}[k.Key]
	if ctrl {
		shift := k.Mods&ui.Shift != 0
		key = map[ui.Key]string{ui.KeyC: pick(shift, "ocr", "copy"), ui.KeyS: "save", ui.KeyY: "redo", ui.KeyZ: pick(shift, "redo", "undo")}[k.Key]
	}
	if key == "" {
		return false
	}
	e.command(key)
	return true
}

func (e *editor) move(x, y float32, mods ui.Modifiers) {
	if e.finished || e.gesture != nil || e.input.Peek() != nil {
		return
	}
	last := e.tip
	e.tip = pointF(x, y)
	pt := e.pixel(x, y)
	prev, prevScreen := e.hover, e.screen
	e.snap(pt, mods&ui.Alt != 0)
	cur := st.CursorCrosshair
	over := e.target(x, y)
	oldTip := e.hasTip
	e.hasTip = false
	if over != nil {
		cur = st.CursorPointer
	} else if edge := e.edge(x, y); edge != "" {
		cur = map[string]st.CursorShape{"n": st.CursorResizeNS, "s": st.CursorResizeNS, "e": st.CursorResizeEW, "w": st.CursorResizeEW,
			"ne": st.CursorResizeNESW, "sw": st.CursorResizeNESW, "nw": st.CursorResizeNWSE, "se": st.CursorResizeNWSE}[edge]
	} else if pt.In(e.area) && inside(e.clip, x, y) {
		switch e.tool {
		case "cursor":
			cur = st.CursorMove
		case "text":
			cur = st.CursorText
		case "pen", "highlighter", "mosaic", "number":
			cur = st.CursorNone
			e.hasTip = true
		}
	}
	e.cursor.Set(cur)
	if prev != e.hover || prevScreen != e.screen || oldTip || e.hasTip || over != nil || e.target(last.X, last.Y) != nil {
		e.surface.Repaint()
	}
}
func (e *editor) edge(x, y float32) string {
	if e.area.Empty() || !inside(e.clip, x, y) {
		return ""
	}
	r := e.project(e.area)
	for _, h := range handles(r) {
		if abs(round(h.x-x)) <= 5 && abs(round(h.y-y)) <= 5 {
			return h.id
		}
	}
	// Allow resizing anywhere along the outline in selection mode. Drawing
	// tools can still reach the very edge between the handles.
	if e.tool == "cursor" {
		switch {
		case x >= r.X && x <= r.X+r.W && abs(round(y-r.Y)) <= 3:
			return "n"
		case x >= r.X && x <= r.X+r.W && abs(round(y-r.Y-r.H)) <= 3:
			return "s"
		case y >= r.Y && y <= r.Y+r.H && abs(round(x-r.X)) <= 3:
			return "w"
		case y >= r.Y && y <= r.Y+r.H && abs(round(x-r.X-r.W)) <= 3:
			return "e"
		}
	}
	return ""
}
func (e *editor) pointer(ev ui.PointerEvent) {
	if e.finished {
		return
	}
	if ev.Button == 1 && ev.Kind == ui.PointerPress {
		e.cancel()
		return
	}
	if ev.Button != 0 && ev.Kind != ui.PointerCancel {
		return
	}
	x, y := ev.X, ev.Y
	e.tip = pointF(x, y)
	switch ev.Kind {
	case ui.PointerPress:
		if f := e.input.Peek(); f != nil {
			h := e.target(x, y)
			discard := f.kind != "text" && h != nil && (h.key == "close" || h.key == "reset" || h.key == "full")
			if !e.endInput(!discard) {
				return
			}
			if h != nil && h.key != "" {
				e.command(h.key)
			}
			return
		}
		if e.gesture != nil {
			return
		}
		e.surface.Focus()
		e.notice = ""
		pt := e.point(x, y)
		g := &gesture{start: pt, point: e.tip, area: e.area, clicks: ev.Clicks}
		if h := e.target(x, y); h != nil {
			if h.key != "drag" && h.key != "range" {
				e.command(h.key)
				return
			}
			g.action, g.bar = h.key, e.bar
			if h.key == "range" {
				// Keep the exact grab point on the thumb while dragging.
				thumb := e.scrollThumb(h.rect)
				grab := thumb.H / 2
				if inside(thumb, x, y) {
					grab = y - thumb.Y
				}
				g.bar = h.rect
				g.bar.Y += grab
				g.bar.H = max(1, h.rect.H-thumb.H)
			}
		} else if edge := e.edge(x, y); edge != "" {
			e.focus = -1
			g.action = "resize" + edge
		} else if !inside(e.viewport, x, y) || !inside(e.clip, x, y) {
			return
		} else if !e.pixel(x, y).In(e.area) {
			e.snap(e.pixel(x, y), ev.Mods&ui.Alt != 0)
			g.action, g.target = "create", e.hover
			e.focus, e.manual = -1, nil
		} else if e.tool == "cursor" {
			e.focus = -1
			g.action = "move"
			for i := len(e.marks) - 1; i >= 0; i-- {
				if e.marks[i].hit(pt, max(1, round(4/e.zoom))) {
					e.focus, g.action = i, "object"
					copy := *e.marks[i]
					g.draft = &copy
					break
				}
			}
		} else if e.tool == "text" {
			e.beginText(pt, -1)
			return
		} else if e.tool == "number" {
			e.add(e.makeMark(pt))
			e.hasTip = false
			e.cursor.Set(st.CursorCrosshair)
			e.surface.Repaint()
			return
		} else {
			g.action, g.draft = "draw", e.startMark(pt)
		}
		e.gesture = g
		e.drag(ev)
	case ui.PointerMove:
		if e.gesture != nil {
			e.drag(ev)
		}
	case ui.PointerCancel:
		if e.gesture != nil {
			e.area = e.gesture.area
			e.gesture = nil
		}
	case ui.PointerRelease:
		g := e.gesture
		if g == nil {
			return
		}
		e.drag(ev)
		e.gesture = nil
		switch g.action {
		case "draw":
			m := g.draft
			if m.pixels != nil {
				m.pixels.seal()
			}
			if m.pixels != nil || (m.from != m.to && (m.rectMask == nil || !m.bounds().Empty())) {
				e.add(m)
			}
		case "object":
			m := g.draft
			if m.shift != e.marks[e.focus].shift {
				m.resampleMosaic(e.src)
				e.replace(e.focus, m)
			} else if g.clicks >= 2 && m.kind == "text" {
				e.beginText(g.start, e.focus)
			}
		case "drag", "range":
		default:
			if g.action == "create" && !g.target.Empty() {
				e.area = g.target
			}
			if e.area.Dx() < 2 || e.area.Dy() < 2 {
				e.area = g.area
				e.notice = "请拖动鼠标框选区域"
			} else if e.state.Kind == "video" {
				r, err := capture.VideoRect(e.area)
				if err != nil {
					e.area = g.area
					e.notice = err.Error()
				} else {
					e.area = r
				}
			}
			e.hover = image.Rectangle{}
		}
		e.move(x, y, ev.Mods)
	}
	e.surface.Repaint()
}
func (e *editor) drag(ev ui.PointerEvent) {
	g := e.gesture
	p := e.point(ev.X, ev.Y)
	bounds := e.src.Bounds()
	p.X = max(0, min(bounds.Max.X, p.X))
	p.Y = max(0, min(bounds.Max.Y, p.Y))
	switch g.action {
	case "range":
		e.offset = e.limit * clamp((ev.Y-g.bar.Y)/g.bar.H, 0, 1)
	case "drag":
		p := pointF(g.bar.X+ev.X-g.point.X, g.bar.Y+ev.Y-g.point.Y)
		e.manual = &p
	case "create":
		if !g.target.Empty() && abs(round(ev.X-g.point.X)) < 4 && abs(round(ev.Y-g.point.Y)) < 4 {
			return
		}
		g.target, e.hover = image.Rectangle{}, image.Rectangle{}
		e.area = frame(g.start, p).Intersect(bounds)
	case "move":
		e.area = bounded(g.area.Add(p.Sub(g.start)), bounds)
	case "object":
		g.draft.shift = e.marks[e.focus].shift.Add(p.Sub(g.start))
	case "draw":
		p.X = max(e.area.Min.X, min(p.X, e.area.Max.X-1))
		p.Y = max(e.area.Min.Y, min(p.Y, e.area.Max.Y-1))
		g.draft.extend(p, ev.Mods&ui.Shift != 0, e.src)
	default:
		edge := strings.TrimPrefix(g.action, "resize")
		a, b := g.area.Min, g.area.Max
		if strings.Contains(edge, "n") {
			a.Y = p.Y
		}
		if strings.Contains(edge, "s") {
			b.Y = p.Y
		}
		if strings.Contains(edge, "w") {
			a.X = p.X
		}
		if strings.Contains(edge, "e") {
			b.X = p.X
		}
		e.area = frame(a, b).Intersect(bounds)
	}
}

func drawImageTiles(p *ui.Painter, src image.Image, tiles map[image.Point]*ui.Bitmap, visible image.Rectangle, project func(image.Rectangle) ui.Rect) {
	// Do not hand a 32k-tall bitmap to the GPU. Normal screens are one
	// texture; tall images are uploaded only as they enter the viewport.
	bounds := src.Bounds()
	dim := 4096
	if bounds.Dx() <= 8192 && bounds.Dy() <= 8192 {
		dim = 8192
	}
	for y := visible.Min.Y / dim * dim; y < visible.Max.Y; y += dim {
		for x := visible.Min.X / dim * dim; x < visible.Max.X; x += dim {
			pos := image.Pt(x, y)
			r := image.Rect(x, y, x+dim, y+dim).Intersect(bounds)
			if tiles[pos] == nil {
				tiles[pos] = ui.NewBitmap(rgbaView(src, r)).Pixelated()
			}
			p.Image(tiles[pos], project(r), ui.FillBox)
		}
	}
}
func (e *editor) paint(p *ui.Painter, r ui.Rect) {
	e.layout(r, p.Scale())
	e.targets = e.targets[:0]
	p.Fill(r, ink, 0)
	choice := e.area
	if choice.Empty() {
		choice = e.hover
	}
	a := e.project(choice)
	visible := frame(e.point(e.clip.X, e.clip.Y), e.point(e.clip.X+e.clip.W, e.clip.Y+e.clip.H)).Inset(-1).Intersect(e.src.Bounds())
	p.Clip(e.clip, 0, func() {
		drawImageTiles(p, e.src, e.sourceTiles, visible, e.project)
		shade := st.RGBA(13, 31, 60, .41)
		if choice.Empty() {
			p.Fill(r, shade, 0)
			return
		}
		shadeOutside(p, r, a, shade)
		if !e.area.Empty() {
			p.Clip(a, 0, func() {
				p.Transform(ui.Matrix{A: e.zoom, D: e.zoom, X: e.viewport.X, Y: e.viewport.Y}, func() {
					for i, m := range e.marks {
						if f := e.input.Peek(); f != nil && f.kind == "text" && f.index == i {
							continue
						}
						if i == e.focus && e.gesture != nil && e.gesture.action == "object" {
							m = e.gesture.draft
						}
						m.draw(p, visible)
						if i == e.focus {
							p.StrokeDashed(rectF(m.bounds().Inset(-4)), blue, 1, 1/e.zoom)
						}
					}
					if g := e.gesture; g != nil && g.action == "draw" {
						g.draft.draw(p, visible)
						if g.draft.rectMask != nil {
							p.StrokeDashed(rectF(g.draft.bounds()), blue, 1, 1/e.zoom)
						}
					}
				})
				if e.hasTip && e.input.Peek() == nil {
					e.brushTip(p)
				}
			})
		}
		p.Border(box(a.X-1, a.Y-1, a.W+2, a.H+2), st.Hex("#308aff"), 1.5, 0)
		if !e.area.Empty() {
			for _, h := range handles(a) {
				knob := box(h.x-3.5, h.y-3.5, 7, 7)
				p.Fill(knob, white, 1)
				p.Border(knob, blue, 1, 1)
			}
		}
	})
	work := e.work()
	if !choice.Empty() {
		size := fmt.Sprintf("%d × %d", choice.Dx(), choice.Dy())
		caption := box(clamp(a.X, work.X+6, work.X+work.W-118), clamp(a.Y-32, work.Y+7, work.Y+work.H-30), 111, 24)
		p.Fill(caption, ink, 6)
		label(p, caption, size, 13, white, true)
	}
	if !e.finished && !e.area.Empty() && (e.gesture == nil || e.gesture.action == "drag" || e.gesture.action == "range") {
		e.toolbar(p, a, work)
	}
	if e.long {
		e.longControls(p)
	}
	if e.notice != "" || e.area.Empty() && e.state.Kind == "video" {
		t := e.notice
		if t == "" {
			t = "框选录制区域   ·   Esc 取消"
		}
		b := box(work.X+work.W/2-190, work.Y+18, 380, 34)
		if e.long {
			b.Y += 44
		}
		p.Fill(b, ink, 8)
		label(p, b, t, 13, white, true)
	}
}
