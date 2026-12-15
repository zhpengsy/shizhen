package movie

import (
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/widget"
)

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
	if h := s.height.Get(); h > 0 {
		lo, hi := s.boundsHeight()
		return widget.Clamp(h, lo, hi)
	}
	return stripScroll + float32(min(len(s.lanes), maxLanes))*laneHeight
}

func (s *movieStrip) rows() int {
	return min(len(s.lanes), max(1, int((s.barY()-(stripScroll-16))/laneHeight)))
}

func (s *movieStrip) laneStart() float32 { return s.barY() - 9 - float32(s.rows()*laneHeight) }

func (s *movieStrip) firstLane() int { return min(s.first, len(s.lanes)-s.rows()) }

func (s *movieStrip) videoHeight() float32 { return s.laneStart() - stripTop - 5 }

func (s *movieStrip) splitter() {
	size := ui.Current().Size()
	s.limit = func() float32 { return size.Get().Height - 342 }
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
		ui.Box().Style(st.Size(44, 3), st.Radius(2), st.Background(cutLine), st.GroupHover(st.Background(cutBright)))
	})
}
