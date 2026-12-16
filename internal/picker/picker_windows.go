// Package picker edits a frozen bitmap and submits a validated selection to its host.
package picker

import (
	"errors"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/capture"
	"jietuluping/internal/desktop"
	"jietuluping/internal/media"
	"jietuluping/internal/widget"
)

type gesture struct {
	action       string
	edge         string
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

type Editor struct {
	state   State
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
	scrollReturn            float32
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

func New(state State, src image.Image, submit func(Choice) error, cancel func()) *Editor {
	e := &Editor{state: state, src: src, submit: submit, cancel: cancel, tool: "cursor", weight: 1, focus: -1, zoom: 1,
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

func (e *Editor) allowScroll() bool {
	return !e.state.Existing && !e.state.Long && e.state.Kind == "shot"
}

func (e *Editor) ConfirmAction() string {
	return widget.Pick(e.state.Kind == "video", "record", "finish")
}

func (e *Editor) View() {
	ui.Box().Style(st.Size(st.Fill)).Children(func() {
		e.surface = ui.Box().Style(st.Size(st.Fill), st.Cursor(e.cursor)).Focusable().AutoFocus().
			Draw(e.paint).OnPointer(e.Pointer).OnKey(e.key).
			OnPointerMove(func(x, y float32) { e.move(x, y, ui.Current().Modifiers()) }).
			OnHover(func(in bool) {
				if !in && e.gesture == nil {
					e.hasTip = false
					e.surface.Repaint()
				}
			}).
			OnScroll(func(ev ui.ScrollEvent) bool {
				if e.finished || e.gesture != nil || e.input.Peek() != nil {
					return false
				}
				_, dy := ev.Distance()
				if ev.Mods&ui.Ctrl != 0 && !e.area.Empty() && e.brushTool() && dy != 0 {
					next := max(0, min(2, e.weight+widget.Pick(dy < 0, 1, -1)))
					if next != e.weight {
						e.weight = next
						e.surface.Repaint()
					}
					return true
				}
				if !e.long || e.fit {
					return false
				}
				e.offset = widget.Clamp(e.offset+dy, 0, e.limit)
				e.surface.Repaint()
				return true
			})
		ui.DynamicOn(e.input.Get, func(f *editField) {
			if f == nil {
				return
			}
			r := f.rect
			style := st.Of(st.Position(st.Absolute), st.Left(r.X), st.Top(r.Y), st.Width(r.W),
				st.BorderWidth(1), st.BorderColor(widget.Blue), st.Background(widget.Surface), st.Radius(5))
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
				weight, ink := e.weight, colors[e.color]
				if f.index >= 0 {
					m := e.marks[f.index]
					weight, ink = m.weight, m.color
				}
				// Show the actual ink even when it matches the current surface.
				background := widget.Surface
				if ink == colors[6] {
					background = widget.Navy
				} else if ink == colors[7] {
					background = widget.White
				}
				text.Style(style, st.Background(background), st.FontSize([3]int{17, 24, 34}[weight]), st.TextColor(ink),
					st.FontWeight(st.Semibold), st.Padding(4)).AutoFocus()
			} else {
				t := ui.TextInput(f.value).OnSubmit(func() { e.endInput(true) })
				t.SetTextSelection(0, len(f.value.Peek()))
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

func (e *Editor) layout(r ui.Rect, scale float32) {
	e.viewBox, e.clip = r, r
	e.zoom = 1 / scale
	w, h := float32(e.src.Bounds().Dx()), float32(e.src.Bounds().Dy())
	e.viewport = widget.Box(0, 0, w*e.zoom, h*e.zoom)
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
	e.clip = widget.Box(0, 58, r.W, avail)
	e.limit = max(0, h-avail)
	e.offset = widget.Clamp(e.offset, 0, e.limit)
	e.viewport = widget.Box((r.W-w)/2, e.clip.Y+max(0, (avail-h)/2)-e.offset, w, h)
}

func (e *Editor) project(r image.Rectangle) ui.Rect {
	return widget.Box(e.viewport.X+float32(r.Min.X)*e.zoom, e.viewport.Y+float32(r.Min.Y)*e.zoom, float32(r.Dx())*e.zoom, float32(r.Dy())*e.zoom)
}

func (e *Editor) point(x, y float32) image.Point {
	return image.Pt(widget.Round((x-e.viewport.X)/e.zoom), widget.Round((y-e.viewport.Y)/e.zoom))
}

func (e *Editor) pixel(x, y float32) image.Point {
	// Desktop pointer events originate at integral physical pixels. Undo
	// fractional DPI scaling by rounding, just as drag and resize do.
	if !e.state.Existing && !e.state.Long {
		return e.point(x, y)
	}
	return image.Pt(int(math.Floor(float64((x-e.viewport.X)/e.zoom))), int(math.Floor(float64((y-e.viewport.Y)/e.zoom))))
}

func (e *Editor) track(pt image.Point) {
	for i, s := range e.state.Screens {
		if pt.In(s.Bounds.Pixels()) {
			e.screen = i
			return
		}
	}
}

func (e *Editor) snap(pt image.Point, alt bool) {
	e.track(pt)
	e.hover = image.Rectangle{}
	if alt || !e.area.Empty() || e.state.Kind != "shot" {
		return
	}
	for _, w := range e.state.Windows {
		if pt.In(w.Pixels()) {
			e.hover = w.Pixels().Intersect(e.src.Bounds())
			return
		}
	}
}

func (e *Editor) work() ui.Rect {
	if len(e.state.Screens) == 0 {
		return e.viewBox
	}
	choice := e.area
	if choice.Empty() {
		choice = e.hover
	}
	best, index := 0, e.screen
	for i, s := range e.state.Screens {
		part := choice.Intersect(s.Bounds.Pixels())
		if n := part.Dx() * part.Dy(); n > best {
			best, index = n, i
		}
	}
	return e.project(e.state.Screens[index].WorkArea.Pixels())
}

func (e *Editor) whole() {
	e.area = e.src.Bounds()
	if len(e.state.Screens) > 0 {
		e.area = e.state.Screens[e.screen].Bounds.Pixels()
	}
	if e.state.Kind == "video" {
		e.area, _ = capture.VideoRect(e.area)
	}
	e.tool, e.focus, e.manual = "cursor", -1, nil
	e.hover = image.Rectangle{}
}

func (e *Editor) commit(next []*mark) {
	e.undo = append(e.undo, e.marks)
	if len(e.undo) > 100 {
		e.undo = slices.Clone(e.undo[len(e.undo)-100:])
	}
	e.redo = nil
	e.marks = next
}

func (e *Editor) add(m *mark) { e.commit(append(slices.Clone(e.marks), m)) }

func (e *Editor) replace(i int, m *mark) {
	next := slices.Clone(e.marks)
	if m == nil {
		next = slices.Delete(next, i, i+1)
	} else {
		next[i] = m
	}
	e.commit(next)
}

func (e *Editor) history(forward bool) {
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

func (e *Editor) finish(action string) error {
	if e.finished || e.area.Empty() {
		return errors.New("请先框选区域")
	}
	r := e.area
	if len(e.state.Screens) > 0 && !slices.ContainsFunc(e.state.Screens, func(s desktop.PickerScreen) bool {
		return r.Overlaps(s.Bounds.Pixels())
	}) {
		return errors.New("选区位于屏幕之外，请将选区移回显示器内")
	}
	c := Choice{Picker: e.state.Picker, X: r.Min.X, Y: r.Min.Y, W: r.Dx(), H: r.Dy(), Action: action}
	if action == "scroll" {
		if !e.allowScroll() {
			return errors.New("请从桌面重新框选滚动区域")
		}
		if len(e.marks) != 0 {
			return errors.New("请先截长图，拼接完成后再添加标注")
		}
	} else if len(e.marks) > 0 {
		c.Edited = media.CopyCrop(e.src, r)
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

func (e *Editor) beginText(pt image.Point, index int) {
	value := ""
	if index >= 0 {
		m := e.marks[index]
		pt = m.from.Add(m.shift)
		value = m.text
	}
	screen := e.work()
	pos := e.project(image.Rectangle{Min: pt, Max: pt})
	width := min(420, screen.W-18)
	pos.X = widget.Clamp(pos.X-4, screen.X+6, screen.X+screen.W-width-6)
	pos.Y = widget.Clamp(pos.Y-4, screen.Y+6, screen.Y+screen.H-130)
	pos.W = width
	e.input.Set(&editField{kind: "text", value: ui.NewSignal(value), rect: pos, index: index, pos: pt})
	e.hasTip = false
	e.cursor.Set(st.CursorDefault)
}

func (e *Editor) endInput(apply bool) bool {
	f := e.input.Peek()
	if f == nil {
		return true
	}
	e.notice = ""
	v := strings.TrimSpace(f.value.Peek())
	if apply && f.kind == "text" {
		if f.index >= 0 {
			m := *e.marks[f.index]
			if v == "" {
				e.replace(f.index, nil)
				e.focus = -1
			} else if v != m.text {
				m.text = v
				e.replace(f.index, &m)
			}
		} else if v != "" {
			m := e.makeMark(f.pos)
			m.kind, m.text = "text", v
			e.add(m)
		}
	} else if apply {
		n, err := strconv.Atoi(v)
		size := e.area.Size()
		if f.kind == "width" {
			size.X = n
		} else {
			size.Y = n
		}
		video := e.state.Kind == "video"
		smallest := widget.Pick(video, 64, 2)
		if err != nil || size.X < smallest || size.Y < smallest || size.X > e.src.Bounds().Dx() || size.Y > e.src.Bounds().Dy() {
			e.notice = widget.Pick(video, "录制尺寸至少 64 × 64，且不能超出屏幕", "截图尺寸至少 2 × 2，且不能超出原图")
			f.field.Focus()
			e.surface.Repaint()
			return false
		}
		if video {
			size.X -= size.X % 2
			size.Y -= size.Y % 2
		}
		e.area = widget.Bounded(image.Rectangle{Min: e.area.Min, Max: e.area.Min.Add(size)}, e.src.Bounds())
	}
	e.input.Set(nil)
	e.surface.Focus()
	e.surface.Repaint()
	return true
}

func (e *Editor) target(x, y float32) *hitTarget {
	for i := len(e.targets) - 1; i >= 0; i-- {
		h := &e.targets[i]
		if widget.Inside(h.rect, x, y) {
			return h
		}
	}
	return nil
}

func (e *Editor) Command(key string) {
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
	case "duplicate":
		e.duplicate()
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
		if e.fit {
			e.scrollReturn, e.offset = e.offset, 0
		} else {
			e.offset = e.scrollReturn
		}
	case "mask", "brush":
		e.maskBrush = key == "brush"
	case "width", "height":
		n := widget.Pick(key == "width", e.area.Dx(), e.area.Dy())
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
			color, _ := strconv.Atoi(key[5:])
			e.setStyle(color, -1)
		case strings.HasPrefix(key, "weight"):
			weight, _ := strconv.Atoi(key[6:])
			e.setStyle(-1, weight)
		default:
			e.tool, e.focus = key, -1
			// Keyboard tool switches have no pointer event to refresh the tip.
			e.move(e.tip.X, e.tip.Y, 0)
		}
	}
	e.surface.Repaint()
}

func (e *Editor) scrollKey(key ui.Key) bool {
	step := max(1, e.clip.H-36)
	switch key {
	case ui.KeyHome:
		e.offset = 0
	case ui.KeyEnd:
		e.offset = e.limit
	case ui.KeyPageUp:
		e.offset = max(0, e.offset-step)
	case ui.KeyPageDown:
		e.offset = min(e.limit, e.offset+step)
	default:
		return false
	}
	e.surface.Repaint()
	return true
}

func (e *Editor) key(k ui.KeyEvent) bool {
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
		e.Command("full")
		return true
	}
	if e.area.Empty() {
		return false
	}
	if e.long && !e.fit && k.Mods == 0 && e.scrollKey(k.Key) {
		return true
	}
	if k.Key == ui.KeyEnter {
		e.Command(e.ConfirmAction())
		return true
	}
	n := widget.Pick(k.Mods&ui.Shift != 0, 10, 1)
	if delta, ok := map[ui.Key]image.Point{ui.KeyLeft: {X: -n}, ui.KeyRight: {X: n}, ui.KeyUp: {Y: -n}, ui.KeyDown: {Y: n}}[k.Key]; ok {
		if e.focus >= 0 && e.tool == "cursor" {
			m := *e.marks[e.focus]
			m.shift = m.shift.Add(delta)
			if m.bounds().Inset(-1).Overlaps(e.area) {
				m.resampleMosaic(e.src)
				e.replace(e.focus, &m)
			}
		} else if ctrl {
			video := e.state.Kind == "video"
			minSize := widget.Pick(video, 64, 2)
			if n == 1 && video {
				delta = delta.Mul(2)
			}
			s := e.area.Size().Add(delta)
			if s.X >= minSize && s.Y >= minSize && s.X <= e.src.Bounds().Dx() && s.Y <= e.src.Bounds().Dy() {
				e.area = widget.Bounded(image.Rectangle{Min: e.area.Min, Max: e.area.Min.Add(s)}, e.src.Bounds())
			}
		} else {
			e.area = widget.Bounded(e.area.Add(delta), e.src.Bounds())
		}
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
		key = map[ui.Key]string{ui.KeyC: widget.Pick(shift, "ocr", "copy"), ui.KeyS: "save", ui.KeyD: "duplicate", ui.KeyY: "redo", ui.KeyZ: widget.Pick(shift, "redo", "undo")}[k.Key]
	}
	if key == "" {
		return false
	}
	e.Command(key)
	return true
}

func (e *Editor) move(x, y float32, mods ui.Modifiers) {
	if e.finished || e.gesture != nil || e.input.Peek() != nil {
		return
	}
	last := e.tip
	e.tip = widget.Point(x, y)
	pt := e.pixel(x, y)
	prev, prevScreen := e.hover, e.screen
	e.snap(pt, mods&ui.Alt != 0)
	cur := st.CursorCrosshair
	over := e.target(x, y)
	oldTip := e.hasTip
	e.hasTip = false
	if over != nil {
		cur = st.CursorPointer
	} else if edge := e.objectEdge(x, y); edge != "" {
		cur = edgeCursor(edge)
	} else if edge := e.edge(x, y); edge != "" {
		cur = edgeCursor(edge)
	} else if pt.In(e.area) && widget.Inside(e.clip, x, y) {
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

func (e *Editor) edge(x, y float32) string {
	if e.area.Empty() || !widget.Inside(e.clip, x, y) {
		return ""
	}
	r := e.project(e.area)
	for _, h := range handles(r) {
		if widget.Abs(widget.Round(h.x-x)) <= 5 && widget.Abs(widget.Round(h.y-y)) <= 5 {
			return h.id
		}
	}
	// Allow resizing anywhere along the outline in selection mode. Drawing
	// tools can still reach the very edge between the handles.
	if e.tool == "cursor" {
		switch {
		case x >= r.X && x <= r.X+r.W && widget.Abs(widget.Round(y-r.Y)) <= 3:
			return "n"
		case x >= r.X && x <= r.X+r.W && widget.Abs(widget.Round(y-r.Y-r.H)) <= 3:
			return "s"
		case y >= r.Y && y <= r.Y+r.H && widget.Abs(widget.Round(x-r.X)) <= 3:
			return "w"
		case y >= r.Y && y <= r.Y+r.H && widget.Abs(widget.Round(x-r.X-r.W)) <= 3:
			return "e"
		}
	}
	return ""
}

func (e *Editor) Pointer(ev ui.PointerEvent) {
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
	e.tip = widget.Point(x, y)
	switch ev.Kind {
	case ui.PointerPress:
		if f := e.input.Peek(); f != nil {
			h := e.target(x, y)
			discard := f.kind != "text" && h != nil && (h.key == "close" || h.key == "reset" || h.key == "full")
			if !e.endInput(!discard) {
				return
			}
			if h != nil && h.key != "" {
				e.Command(h.key)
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
				e.Command(h.key)
				return
			}
			g.action, g.bar = h.key, e.bar
			if h.key == "range" {
				// Keep the exact grab point on the thumb while dragging.
				thumb := e.scrollThumb(h.rect)
				grab := thumb.H / 2
				if widget.Inside(thumb, x, y) {
					grab = y - thumb.Y
				}
				g.bar = h.rect
				g.bar.Y += grab
				g.bar.H = max(1, h.rect.H-thumb.H)
			}
		} else if edge := e.objectEdge(x, y); edge != "" {
			copy := *e.marks[e.focus]
			g.action, g.edge, g.draft = "reshape", edge, &copy
		} else if edge := e.edge(x, y); edge != "" {
			e.focus = -1
			g.action, g.edge = "resize", edge
		} else if !widget.Inside(e.viewport, x, y) || !widget.Inside(e.clip, x, y) {
			return
		} else if !e.pixel(x, y).In(e.area) {
			e.snap(e.pixel(x, y), ev.Mods&ui.Alt != 0)
			g.action, g.target = "create", e.hover
			e.focus, e.manual = -1, nil
		} else if e.tool == "cursor" {
			e.focus = -1
			g.action = "move"
			for i := len(e.marks) - 1; i >= 0; i-- {
				if e.marks[i].hit(pt, max(1, widget.Round(4/e.zoom))) {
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
		case "reshape":
			if *g.draft != *e.marks[e.focus] {
				e.replace(e.focus, g.draft)
			}
		case "object":
			m := g.draft
			if m.shift != e.marks[e.focus].shift && m.bounds().Inset(-1).Overlaps(e.area) {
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

func (e *Editor) drag(ev ui.PointerEvent) {
	g := e.gesture
	p := e.point(ev.X, ev.Y)
	bounds := e.src.Bounds()
	p.X = max(0, min(bounds.Max.X, p.X))
	p.Y = max(0, min(bounds.Max.Y, p.Y))
	switch g.action {
	case "range":
		e.offset = e.limit * widget.Clamp((ev.Y-g.bar.Y)/g.bar.H, 0, 1)
	case "drag":
		p := widget.Point(g.bar.X+ev.X-g.point.X, g.bar.Y+ev.Y-g.point.Y)
		e.manual = &p
	case "create":
		if !g.target.Empty() && widget.Abs(widget.Round(ev.X-g.point.X)) < 4 && widget.Abs(widget.Round(ev.Y-g.point.Y)) < 4 {
			return
		}
		g.target, e.hover = image.Rectangle{}, image.Rectangle{}
		e.area = widget.Frame(g.start, p).Intersect(bounds)
	case "move":
		e.area = widget.Bounded(g.area.Add(p.Sub(g.start)), bounds)
	case "object":
		g.draft.shift = e.marks[e.focus].shift.Add(p.Sub(g.start))
	case "reshape":
		e.reshape(g, p.Sub(g.start))
	case "draw":
		p.X = max(e.area.Min.X, min(p.X, e.area.Max.X-1))
		p.Y = max(e.area.Min.Y, min(p.Y, e.area.Max.Y-1))
		g.draft.extend(p, ev.Mods&ui.Shift != 0, e.src)
	case "resize":
		e.area = resizeBox(g.area, g.edge, e.point(ev.X, ev.Y).Sub(g.start), bounds)
	}
}

func (e *Editor) paint(p *ui.Painter, r ui.Rect) {
	e.layout(r, p.Scale())
	e.targets = e.targets[:0]
	p.Fill(r, widget.Navy, 0)
	choice := e.area
	if choice.Empty() {
		choice = e.hover
	}
	a := e.project(choice)
	visible := widget.Frame(e.point(e.clip.X, e.clip.Y), e.point(e.clip.X+e.clip.W, e.clip.Y+e.clip.H)).Inset(-1).Intersect(e.src.Bounds())
	p.Clip(e.clip, 0, func() {
		widget.DrawImageTiles(p, e.src, e.sourceTiles, visible, e.project)
		shade := st.RGBA(13, 31, 60, .41)
		if choice.Empty() {
			p.Fill(r, shade, 0)
			return
		}
		widget.ShadeOutside(p, r, a, shade)
		if !e.area.Empty() {
			p.Clip(a, 0, func() {
				var selected *mark
				p.Transform(ui.Matrix{A: e.zoom, D: e.zoom, X: e.viewport.X, Y: e.viewport.Y}, func() {
					for i, m := range e.marks {
						if f := e.input.Peek(); f != nil && f.kind == "text" && f.index == i {
							continue
						}
						if i == e.focus && e.gesture != nil && (e.gesture.action == "object" || e.gesture.action == "reshape") {
							m = e.gesture.draft
						}
						m.draw(p, visible)
						if i == e.focus {
							selected = m
							if m.kind != "arrow" {
								p.StrokeDashed(widget.Rect(m.bounds().Inset(-4)), widget.Blue, 1, 1/e.zoom)
							}
						}
					}
					if g := e.gesture; g != nil && g.action == "draw" {
						g.draft.draw(p, visible)
						if g.draft.rectMask != nil {
							p.StrokeDashed(widget.Rect(g.draft.bounds()), widget.Blue, 1, 1/e.zoom)
						}
					}
				})
				if selected != nil {
					e.drawObjectHandles(p, selected)
				}
				if e.hasTip && e.input.Peek() == nil {
					e.brushTip(p)
				}
			})
		}
		p.Border(widget.Box(a.X-1, a.Y-1, a.W+2, a.H+2), st.Hex("#308aff"), 1.5, 0)
		if !e.area.Empty() {
			for _, h := range handles(a) {
				knob := widget.Box(h.x-3.5, h.y-3.5, 7, 7)
				p.Fill(knob, widget.White, 1)
				p.Border(knob, widget.Blue, 1, 1)
			}
		}
	})
	work := e.work()
	if !e.finished && !e.area.Empty() && (e.gesture == nil || e.gesture.action == "drag" || e.gesture.action == "range") {
		e.toolbar(p, a, work)
	}
	if e.long {
		e.longControls(p)
	}
	if !choice.Empty() {
		e.sizeBadge(p, a, work, choice.Size())
	}
	if e.notice != "" || e.area.Empty() && e.state.Kind == "video" {
		t := e.notice
		if t == "" {
			t = "框选录制区域   ·   Esc 取消"
		}
		b := widget.Box(work.X+work.W/2-190, work.Y+18, 380, 34)
		if e.long {
			b.Y += 44
		}
		p.Fill(b, widget.Navy, 8)
		widget.Label(p, b, t, 13, widget.White, true)
	}
}
