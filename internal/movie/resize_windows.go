package movie

import (
	"math"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/widget"
)

// Each equal step doubles the scale. Measure from the initial pointer press
// so moving back and forth doesn't introduce drift in the timeline offset.
func (s *movieStrip) zoomSlider() {
	size := ui.Current().Size()
	var anchor float32
	s.zoomDial = ui.Box().Label("时间轴缩放").Tooltip("拖动缩放时间轴，双击适应窗口").
		Hidden(func() bool { return size.Get().Width < 1080 }).
		Style(st.Size(96, 30), st.Cursor(st.CursorPointer)).
		Draw(func(p *ui.Painter, r ui.Rect) {
			x, y, width := r.X+6, r.Y+r.H/2, r.W-12
			fill := width * float32(math.Log2(float64(s.zoom))/math.Log2(maxZoom))
			p.Fill(widget.Box(x, y-2, width, 4), cutLine, 2)
			p.Fill(widget.Box(x, y-2, fill, 4), cutAccent, 2)
			p.Fill(widget.Box(x+fill-6, y-6, 12, 12), cutAccent, 6)
			p.Fill(widget.Box(x+fill-3, y-3, 6, 6), widget.White, 3)
		}).OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerCancel {
			if s.drag == "zoom" {
				s.cancelDrag()
			}
			return
		}
		if ev.Button != 0 || s.m.unavailable() {
			return
		}
		if ev.Kind == ui.PointerPress && s.drag == "" {
			if ev.Clicks >= 2 {
				s.zoomBy(0)
				return
			}
			s.drag, s.oldZoom, s.oldOffset = "zoom", s.zoom, s.offset
			anchor = s.x(s.m.project.At)
		}
		if s.drag != "zoom" {
			return
		}
		f := widget.Clamp((ev.X-6)/max(1, s.zoomDial.Bounds().W-12), 0, 1)
		s.applyZoom(float32(math.Pow(maxZoom, float64(f))), anchor, s.oldZoom, s.oldOffset)
		if ev.Kind == ui.PointerRelease {
			s.drag = ""
		}
	})
}

// Height is the scrollbar's y coordinate. Zero chooses the initial size
// from the track count. Preserve a manual resize when the window shrinks.
func (s *movieStrip) boundsHeight() (float32, float32) {
	minimum := float32(stripScroll - 16)
	if len(s.lanes) > 0 {
		minimum += laneHeight
	}
	limit := float32(480)
	if s.limit != nil {
		limit = s.limit()
	}
	return minimum, max(minimum, limit)
}

func (s *movieStrip) barY() float32 {
	h := s.height.Get()
	if h == 0 {
		h = stripScroll + float32(min(len(s.lanes), maxLanes))*laneHeight
	}
	lo, hi := s.boundsHeight()
	return widget.Clamp(h, lo, hi)
}

func (s *movieStrip) rows() int {
	return min(len(s.lanes), max(1, int((s.barY()-(stripScroll-16))/laneHeight)))
}

func (s *movieStrip) laneStart() float32 { return s.barY() - 9 - float32(s.rows()*laneHeight) }

func (s *movieStrip) firstLane() int { return min(s.first, len(s.lanes)-s.rows()) }

func (s *movieStrip) videoHeight() float32 { return s.laneStart() - stripTop - 5 }

func (s *movieStrip) splitter() {
	size := ui.Current().Size()
	// Reserve the tool rows, transport and at least 140 DIPs for video.
	s.limit = func() float32 { return size.Get().Height - 406 }
	// A resize can hide the active lane without changing the project.
	ui.Watch(func() int {
		s.m.revision.Get()
		return s.rows()
	}, func(rows, old int) {
		if rows < old {
			s.revealSelection()
		}
	})
	var startY, startHeight float32
	ui.Box().Hidden(s.m.theater.Get).Label("调整时间轴高度").Tooltip("上下拖动调整时间轴高度，双击还原").
		Style(st.Height(10), st.Width(st.Fill), st.Cursor(st.CursorResizeNS), st.Align(st.Center), st.Justify(st.Center), st.Hover(st.Background(cutTile))).
		OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerCancel {
				if s.drag == "height" {
					s.cancelDrag()
				}
				return
			}
			if ev.Button != 0 {
				return
			}
			if ev.Kind == ui.PointerPress && s.drag == "" {
				if ev.Clicks >= 2 {
					s.height.Set(0)
					s.repaint()
					return
				}
				s.drag = "height"
				startY, startHeight, s.oldHeight = ev.Window.Y, s.barY(), s.height.Peek()
			}
			if s.drag != "height" {
				return
			}
			lo, hi := s.boundsHeight()
			s.height.Set(widget.Clamp(startHeight+startY-ev.Window.Y, lo, hi))
			s.repaint()
			if ev.Kind == ui.PointerRelease {
				s.drag = ""
			}
		}).Children(func() {
		ui.Box().Style(st.Size(44, 3), st.Radius(2), st.Background(st.Hex("#c2c9da")), st.GroupHover(st.Background(cutAccent)))
	})
}
