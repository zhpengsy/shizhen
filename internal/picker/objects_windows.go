package picker

import (
	"image"
	"strings"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/widget"
)

// Editing a vector changes just that mark. The next drawing tool keeps its
// own color and size. Bitmap strokes retain their original baked pixels.
func (e *Editor) selectedStyle() *mark {
	if e.tool == "cursor" && e.focus >= 0 && e.focus < len(e.marks) {
		m := e.marks[e.focus]
		switch m.kind {
		case "box", "ellipse", "arrow", "text", "number":
			return m
		}
	}
	return nil
}

func (e *Editor) setStyle(color, weight int) {
	m := e.selectedStyle()
	if m == nil {
		if color >= 0 {
			e.color = color
		}
		if weight >= 0 {
			e.weight = weight
		}
		return
	}
	next := *m
	if color >= 0 {
		next.color = colors[color]
	}
	if weight >= 0 && weight != m.weight {
		next.weight = weight
		next.width, next.font = strokeSize(weight, e.zoom)
	}
	if next != *m {
		e.replace(e.focus, &next)
	}
}

func (e *Editor) duplicate() {
	if e.tool != "cursor" || e.focus < 0 {
		return
	}
	m := *e.marks[e.focus]
	if m.kind == "number" {
		for _, other := range e.marks {
			m.number = max(m.number, other.number+1)
		}
	}
	n := max(1, widget.Round(16/e.zoom))
	for _, delta := range []image.Point{{X: n, Y: n}, {X: -n, Y: -n}, {X: n, Y: -n}, {X: -n, Y: n}} {
		if m.bounds().Add(delta).In(e.area) {
			m.shift = m.shift.Add(delta)
			break
		}
	}
	m.resampleMosaic(e.src)
	e.add(&m)
	e.focus = len(e.marks) - 1
}

func (e *Editor) objectHandles(m *mark) [8]handle {
	if m.kind == "arrow" {
		r := e.project(image.Rectangle{Min: m.from, Max: m.to}.Add(m.shift))
		return [8]handle{{"from", r.X, r.Y}, {"to", r.X + r.W, r.Y + r.H}}
	}
	if m.kind == "box" || m.kind == "ellipse" || m.rectMask != nil {
		r := e.project(m.bounds())
		all := handles(r)
		// An ellipse is picked by its four points on the outline.
		for i := range all {
			if (m.kind == "ellipse" && i%2 == 0) || (i%2 != 0 && m.kind != "ellipse" && min(r.W, r.H) < 22) {
				all[i].id = ""
			}
		}
		return all
	}
	return [8]handle{}
}

func (e *Editor) objectEdge(x, y float32) string {
	if e.tool != "cursor" || e.focus < 0 || !widget.Inside(e.clip, x, y) || !widget.Inside(e.project(e.area), x, y) {
		return ""
	}
	best, dist := "", float32(36)
	for _, h := range e.objectHandles(e.marks[e.focus]) {
		if d := (x-h.x)*(x-h.x) + (y-h.y)*(y-h.y); h.id != "" && d < dist {
			best, dist = h.id, d
		}
	}
	return best
}

func (e *Editor) drawObjectHandles(p *ui.Painter, m *mark) {
	for _, h := range e.objectHandles(m) {
		if h.id == "" {
			continue
		}
		r := widget.Box(h.x-4, h.y-4, 8, 8)
		p.Fill(r, widget.White, 4)
		p.Border(r, widget.Blue, 1.5, 4)
	}
}

func edgeCursor(edge string) st.CursorShape {
	switch edge {
	case "n", "s":
		return st.CursorResizeNS
	case "w", "e":
		return st.CursorResizeEW
	case "nw", "se":
		return st.CursorResizeNWSE
	case "ne", "sw":
		return st.CursorResizeNESW
	default:
		return st.CursorCrosshair
	}
}

// Use the distance from the original press, not the absolute pointer.
// Clicking a few pixels off center must never resize the selection.
func resizeBox(r image.Rectangle, edge string, delta image.Point, bounds image.Rectangle) image.Rectangle {
	a, b := r.Min, r.Max
	if strings.Contains(edge, "n") {
		a.Y = max(bounds.Min.Y, min(bounds.Max.Y, a.Y+delta.Y))
	}
	if strings.Contains(edge, "s") {
		b.Y = max(bounds.Min.Y, min(bounds.Max.Y, b.Y+delta.Y))
	}
	if strings.Contains(edge, "w") {
		a.X = max(bounds.Min.X, min(bounds.Max.X, a.X+delta.X))
	}
	if strings.Contains(edge, "e") {
		b.X = max(bounds.Min.X, min(bounds.Max.X, b.X+delta.X))
	}
	return image.Rect(a.X, a.Y, b.X, b.Y)
}

func (e *Editor) reshape(g *gesture, delta image.Point) {
	src := e.marks[e.focus]
	m := g.draft
	if delta == (image.Point{}) {
		*m = *src
		return
	}
	if src.kind == "arrow" {
		a, b := src.from, src.to
		pt := &b
		if g.edge == "from" {
			pt = &a
		}
		limit := e.area.Sub(src.shift)
		pt.X = max(limit.Min.X, min(limit.Max.X-1, pt.X+delta.X))
		pt.Y = max(limit.Min.Y, min(limit.Max.Y-1, pt.Y+delta.Y))
		if a != b {
			m.from, m.to = a, b
		}
		return
	}
	r := resizeBox(src.bounds(), g.edge, delta, e.area).Sub(src.shift)
	if !r.Empty() {
		m.from, m.to = r.Min, r.Max
	} else {
		*m = *src
	}
}
