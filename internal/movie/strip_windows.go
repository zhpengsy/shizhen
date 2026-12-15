package movie

import (
	"context"
	"fmt"
	"image"
	"math"
	"path/filepath"
	"slices"
	"time"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"

	"jietuluping/internal/capture"
	edit "jietuluping/internal/editor"
	"jietuluping/internal/widget"
)

const (
	stripEdge   = 54
	stripRight  = 18
	stripTop    = 34
	stripHeight = 66
	stripScroll = stripTop + stripHeight + 14
	grip        = 10
)

type movieFrame struct {
	path   string
	at     time.Duration
	visual edit.Clip
}

type movieStrip struct {
	dropping            bool
	dropAt              time.Duration
	voices              map[string]movieWave
	scanning            bool
	height              *ui.Signal[float32]
	limit               func() float32
	oldHeight           float32
	rangeMode, marked   *ui.Signal[bool]
	lo, hi, anchorTime  time.Duration
	m                   *movieEditor
	surface             ui.Element
	playhead            ui.Element
	total               time.Duration
	cursor              *ui.Signal[st.CursorShape]
	width, zoom, offset float32
	startX, oldOffset   float32
	drag                string
	index               int
	cut                 time.Duration
	cache               map[movieFrame]*ui.Bitmap
	order               []movieFrame
	loading             bool
	ctx                 context.Context
	stop                context.CancelFunc
	lanes               []movieLane
	first               int
	adjust              laneDrag
	magnet              *ui.Signal[bool]
	target              int
	guide, originalHead time.Duration
	wave                movieWave
}

func (s *movieStrip) init(m *movieEditor) {
	s.m = m
	s.voices = make(map[string]movieWave)
	s.height = ui.NewSignal(float32(0))
	s.rangeMode, s.marked = ui.NewSignal(false), ui.NewSignal(false)
	s.zoom = 1
	s.magnet = ui.NewSignal(true)
	s.cache = make(map[movieFrame]*ui.Bitmap)
	s.cursor = ui.NewSignal(st.CursorPointer)
	s.ctx, s.stop = context.WithCancel(context.Background())
}

func movieBitmap(frame *ui.YUVImage) *ui.Bitmap {
	if frame == nil {
		return nil
	}
	b := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 1, 1)))
	b.UpdateYUV(frame)
	return b
}

// Decode a small batch at a time. The next paint requests only the missing
// frames in the current viewport, even after a long jump or a zoom.
func (s *movieStrip) request(keys []movieFrame) {
	if len(keys) == 0 || s.loading || s.m.win == nil || s.m.closed {
		return
	}
	s.loading = true
	keys = keys[:min(6, len(keys))]
	go func() {
		frames := make([]*ui.YUVImage, len(keys))
		layers := make([]*image.RGBA, len(keys))
		var painter *capture.Compositor
		var previous edit.Clip
		var reader *video.Reader
		var path string
		for i, k := range keys {
			if s.ctx.Err() != nil {
				break
			}
			if k.path != path {
				if reader != nil {
					reader.Close()
				}
				path = k.path
				reader, _ = video.NewReader(path, video.ReaderOptions{MaxWidth: 180, MaxHeight: 108})
			}
			if reader != nil {
				frames[i], _, _ = reader.Frame(k.at)
				if k.visual.HasVisual() && frames[i] != nil {
					size := image.Pt(164, 96)
					if previous != k.visual {
						previous = k.visual
						painter, _ = capture.NewCompositor(k.visual, size, rasterLayer)
					}
					if painter != nil {
						img := image.NewRGBA(image.Rectangle{Max: size})
						if painter.Paint(img, frames[i]) == nil {
							layers[i] = img
						}
					}
					frames[i] = nil
				}
			}
		}
		if reader != nil {
			reader.Close()
		}
		s.m.win.Update(func() {
			if s.m.closed {
				return
			}
			for i, k := range keys {
				if _, ok := s.cache[k]; ok {
					continue
				}
				if len(s.order) >= 128 {
					delete(s.cache, s.order[0])
					s.order = s.order[1:]
				}
				s.order = append(s.order, k)
				if layers[i] != nil {
					s.cache[k] = ui.NewBitmap(layers[i])
				} else {
					s.cache[k] = movieBitmap(frames[i])
				}
			}
			s.loading = false
			s.repaint()
		})
	}()
}

func (s *movieStrip) view() {
	s.surface = ui.Box().Focusable().Label("剪辑时间轴").Style(st.Width(st.Fill), st.Height(func() float32 {
		s.m.revision.Get()
		return s.barY() + 17
	}), st.Cursor(func() st.CursorShape {
		if s.rangeMode.Get() {
			return st.CursorCrosshair
		}
		return s.cursor.Get()
	})).
		OnDrop(s.mediaDrop).OnDragMove(s.mediaMove).OnDragOver(s.mediaOver).
		Draw(s.draw).OnPointer(s.pointer).OnScroll(s.wheel).OnMenuPress(s.menuPress).PopoverMenu(s.menu).
		OnPointerMove(func(x, y float32) {
			if s.drag != "" {
				return
			}
			_, edge, ok := s.hitLane(x, y)
			switch {
			case s.edge(x, y) != "" || ok && edge != "":
				s.cursor.Set(st.CursorResizeEW)
			case ok || s.titleAt(x, y):
				s.cursor.Set(st.CursorGrab)
			default:
				s.cursor.Set(st.CursorPointer)
			}
		})
	// A moving playhead needn't re-layout labels or repaint every thumbnail.
	s.surface.Children(func() {
		s.playhead = ui.Box().Style(st.Size(st.Fill)).Draw(s.drawHead)
	})
}

func (s *movieStrip) repaint() {
	if s.width > 0 {
		s.surface.Repaint()
		s.playhead.Repaint()
	}
}

func (s *movieStrip) span() float32 { return max(1, s.width-stripEdge-stripRight) }

func (s *movieStrip) scale() float32 {
	return s.span() * s.zoom / float32(max(.00001, s.total.Seconds()))
}

func (s *movieStrip) x(at time.Duration) float32 {
	return stripEdge + float32(at.Seconds())*s.scale() - s.offset
}

func (s *movieStrip) at(x float32) time.Duration {
	return time.Duration(float64((x-stripEdge+s.offset)/s.scale()) * float64(time.Second))
}

func (s *movieStrip) scroll(offset float32) { s.offset = widget.Clamp(offset, 0, s.span()*(s.zoom-1)) }

func (s *movieStrip) follow() {
	if s.width == 0 {
		return
	}
	x := s.x(s.m.project.At)
	s.scroll(s.offset + x - widget.Clamp(x, stripEdge, s.width-stripRight))
}

func (s *movieStrip) resize(factor, anchor float32) {
	if len(s.m.project.Clips) == 0 || s.drag != "" {
		return
	}
	old := s.zoom
	s.zoom = widget.Clamp(old*factor, 1, 4096)
	point := widget.Clamp(anchor-stripEdge, 0, s.span())
	s.scroll((point+s.offset)*s.zoom/old - point)
	s.repaint()
}

func (s *movieStrip) zoomBy(factor float32) { s.resize(factor, s.x(s.m.project.At)) }

func (s *movieStrip) wheel(ev ui.ScrollEvent) bool {
	dx, dy := ev.Distance()
	if ev.Mods&ui.Ctrl != 0 {
		s.resize(widget.Pick(dy > 0, float32(.8), float32(1.25)), ev.X)
	} else if len(s.lanes) > s.rows() && ev.Y >= s.laneStart() && dy != 0 && s.drag == "" {
		s.first = max(0, min(s.firstLane()+widget.Pick(dy > 0, 1, -1), len(s.lanes)-s.rows()))
		s.repaint()
	} else {
		s.scroll(s.offset + dx + dy)
		s.repaint()
	}
	return true
}

func (s *movieStrip) videoSelected() bool {
	tab := s.m.tab.Peek()
	return tab == "片段" || tab == "转场"
}

func (s *movieStrip) edge(x, y float32) string {
	t := &s.m.project
	i := t.Selected()
	if i < 0 || y < stripTop || y > stripTop+s.videoHeight() || !s.videoSelected() {
		return ""
	}
	begin := t.Clips[:i].Duration()
	l, r := s.x(begin), s.x(begin+t.Clips[i].Len())
	d := min(float32(grip), (r-l)/2)
	if x >= l-2 && x < l+d {
		return "in"
	}
	if x > r-d && x <= r+2 {
		return "out"
	}
	return ""
}

func (s *movieStrip) pointer(ev ui.PointerEvent) {
	m := s.m
	if m.busy.Peek() != "" || len(m.project.Clips) == 0 || ev.Button != 0 && ev.Kind != ui.PointerCancel {
		return
	}
	if ev.Kind == ui.PointerCancel {
		s.cancelDrag()
		return
	}
	if ev.Kind != ui.PointerPress && s.drag == "" {
		return
	}
	if ev.Kind == ui.PointerPress {
		s.surface.Focus()
		if (s.rangeMode.Peek() || ev.Mods&ui.Shift != 0) && ev.X >= stripEdge-3 && ev.X <= s.width-stripRight+3 && ev.Y < s.barY()-6 {
			m.pause()
			m.commitCaption(true)
			m.switchTab("片段")
			m.notice.Set("")
			s.originalHead, s.oldOffset = m.project.At, s.offset
			s.drag = "range"
			s.anchorTime = s.at(ev.X)
			s.rangeMode.Set(true)
			s.selectRange(ev)
			return
		}
		s.clearRange()
		if ev.X < stripEdge-2 {
			if ev.Y >= stripTop && ev.Y < s.laneStart() {
				m.switchTab("片段")
			} else if ev.Y >= s.laneStart() {
				row := int((ev.Y-s.laneStart())/laneHeight) + s.firstLane()
				if row < len(s.lanes) && row < s.firstLane()+s.rows() {
					m.pause()
					s.selectLane(row)
				}
			}
			return
		}
		if ev.X > s.width-stripRight+2 {
			return
		}
		m.pause()
		s.startX, s.oldOffset = ev.X, s.offset
		s.originalHead, s.guide = m.project.At, -1
		s.index = m.project.Selected()
		s.drag = s.edge(ev.X, ev.Y)
		if k, edge, ok := s.hitLane(ev.X, ev.Y); ok {
			s.beginLane(k, edge, ev.X)
			if edge == "" {
				s.cursor.Set(st.CursorGrabbing)
			}
		} else if s.drag == "" && s.titleAt(ev.X, ev.Y) {
			s.drag = "reorder"
			s.cursor.Set(st.CursorGrabbing)
			m.seek(s.at(ev.X))
			s.index = m.project.Selected()
			s.target = s.index
		} else if ev.Y >= s.barY()-7 && s.zoom > 1 {
			s.drag = "scroll"
			if x := ev.X - stripEdge - s.offset/s.zoom; x < 0 || x > s.span()/s.zoom {
				s.oldOffset = (ev.X-stripEdge)*s.zoom - s.span()/2
			}
		}
		if s.drag == "" {
			s.drag = "seek"
		}
		if ev.Y >= stripTop && ev.Y < s.laneStart() && s.drag != "scroll" && m.tab.Peek() != "转场" {
			m.switchTab("片段")
		}
	}
	switch s.drag {
	case "range":
		s.selectRange(ev)
		return
	case "lane":
		s.dragLane(ev)
	case "reorder":
		s.reorder(ev)
	case "seek":
		s.scrub(s.at(ev.X), ev.Kind == ui.PointerRelease)
		return
	case "scroll":
		s.scroll(s.oldOffset + (ev.X-s.startX)*s.zoom)
	case "in", "out":
		c := m.project.Clips[s.index]
		left := s.drag == "in"
		base := widget.Pick(left, c.In, c.Out)
		delta := c.Source(s.at(ev.X) - s.at(s.startX))
		frame := time.Duration(float64(time.Second) / c.FPS)
		s.cut = c.Snap(base + delta)
		if left {
			s.cut = min(s.cut, max(0, c.Out-frame))
		} else {
			s.cut = max(s.cut, min(c.Duration, c.In+frame))
		}
		if ev.Kind == ui.PointerRelease {
			if math.Abs(float64(ev.X-s.startX)) >= 1 && m.project.Trim(s.index, left, s.cut) {
				m.changed()
			} else {
				m.syncPreview()
			}
		} else if p := m.player.Peek(); p != nil && p.Duration() > 0 {
			at := widget.Pick(left, s.cut, max(0, s.cut-frame/2))
			m.haveSeek = false
			p.Seek(at)
			m.canvas.request(c, at)
		}
	}
	if ev.Kind == ui.PointerRelease {
		s.drag = ""
		s.cursor.Set(st.CursorPointer)
	}
	s.repaint()
}

func (s *movieStrip) scrub(at time.Duration, release bool) {
	m := s.m
	m.project.Seek(at)
	if release {
		s.drag = ""
		m.pause()
		m.syncPreview()
		return
	}
	m.updatePosition()
	// Coalesce hardware pointer events to one decode per display tick.
	if m.win != nil && m.clock == nil {
		m.afterFrame(m.syncPreview)
	}
}

func rulerSpacing(scale float32) float64 {
	want := 90 / float64(scale)
	unit := math.Pow(10, math.Floor(math.Log10(want)))
	for _, n := range []float64{1, 2, 5, 10} {
		if n*unit >= want {
			return n * unit
		}
	}
	return unit * 10
}

func (s *movieStrip) draw(p *ui.Painter, r ui.Rect) {
	if r.W <= stripEdge+stripRight {
		return
	}
	if s.width != r.W {
		if s.width > 0 {
			s.offset *= float32(r.W-stripEdge-stripRight) / s.span()
		}
		s.width = r.W
		s.follow()
	}
	t := &s.m.project
	if len(t.Clips) == 0 {
		return
	}
	scale := s.scale()
	interval := rulerSpacing(scale)
	left := s.at(stripEdge).Seconds()
	dur := s.total.Seconds()
	// A ruler tick is always computed from its integer index, even when
	// panning hours into a file with fractional frame times.
	for n := int(math.Floor(left * 5 / interval)); ; n++ {
		sec := float64(n) * interval / 5
		x := stripEdge + float32(sec)*scale - s.offset
		if x > r.W-stripRight+1 || sec > dur+.00001 {
			break
		}
		if x < stripEdge-1 {
			continue
		}
		h := float32(4)
		if n%5 == 0 {
			h = 8
			txt := movieTime(time.Duration(math.Round(sec*1000)) * time.Millisecond)
			if interval >= 1 {
				txt = txt[:len(txt)-4]
			}
			w := float32(68)
			widget.Label(p, widget.Box(r.X+widget.Clamp(x-w/2, 4, r.W-w-4), r.Y+1, w, 18), txt, 12, cutDim, false)
		}
		p.Fill(widget.Box(r.X+x, r.Y+29-h, 1, h), cutLine, 0)
	}
	var needed []movieFrame
	var voiceRequest string
	visible := make(map[string]bool)
	var start time.Duration
	selected := t.Selected()
	videoSelected := s.videoSelected()
	stripHeight := s.videoHeight()
	widget.Label(p, widget.Box(r.X, r.Y+stripTop, stripEdge, stripHeight), "视频", 12, widget.Pick(videoSelected, cutBright, cutDim), true)
	p.Clip(widget.Box(r.X+stripEdge-1, r.Y+stripTop-1, s.span()+2, stripHeight+2), 6, func() {
		for i, c := range t.Clips {
			l := stripEdge + float32(start.Seconds())*scale - s.offset
			end := stripEdge + float32((start+c.Len()).Seconds())*scale - s.offset
			start += c.Len()
			if end <= stripEdge || l >= r.W-stripRight {
				continue
			}
			b := widget.Box(r.X+l, r.Y+stripTop, max(1, end-l-1), stripHeight)
			on := selected == i && videoSelected
			color := widget.Pick(on, cutAccent, cutLine)
			if b.W < 16 {
				p.Fill(b, widget.Pick(on, cutAccent, cutLine), 1)
				continue
			}
			p.Clip(b, 5, func() {
				p.Fill(b, cutTile, 0)
				thumbHeight := stripHeight - 21
				if s.m.win != nil {
					visible[c.Path] = true
					w, loaded := s.voices[c.Path]
					if !loaded && voiceRequest == "" {
						voiceRequest = c.Path
					}
					if len(w.peaks) > 0 {
						h := widget.Clamp(stripHeight*.27, 14, 52)
						thumbHeight -= h
						area := widget.Box(b.X, b.Y+b.H-h, b.W, h)
						p.Fill(area, st.Hex("#172d47"), 0)
						s.paintWave(p, r, area, w, c.In, c.Rate(), widget.Pick(c.Volume > 0, cutBright, st.Hex("#637288")))
					}
				}
				// Tile in source time. Panning reuses the same timestamps.
				const tile = 94
				for n := max(0, int((stripEdge-l)/tile)); ; n++ {
					x := l + float32(n)*tile
					if x >= end || x >= r.W-stripRight {
						break
					}
					offset := time.Duration(float64(n*tile) / float64(scale) * float64(time.Second))
					at := max(c.In, min(c.Out-1, c.Snap(c.In+c.Source(offset))))
					k := movieFrame{path: c.Path, at: at}
					if c.HasVisual() {
						k.visual = c
						// Non-visual edits don't invalidate decoded pixels.
						k.visual.Volume, k.visual.Speed, k.visual.In, k.visual.Out = 0, 0, 0, c.Duration
						k.visual.FadeIn, k.visual.FadeOut = 0, 0
					}
					if bmp, ok := s.cache[k]; ok {
						if bmp != nil {
							p.Image(bmp, widget.Box(r.X+x, b.Y+21, tile, thumbHeight), ui.Cover)
						}
					} else if len(needed) < 6 && !s.loading && s.m.win != nil && !slices.Contains(needed, k) {
						needed = append(needed, k)
					}
				}
				p.Fill(widget.Box(b.X, b.Y, b.W, 21), widget.Pick(on, st.Hex("#244783"), cutTile), 0)
				if b.W > 60 {
					txt := fmt.Sprintf("%02d    %s", i+1, movieTime(c.Len()))
					if c.Rate() != 1 {
						txt += fmt.Sprintf("   ·   %g×", c.Rate())
					}
					if c.HasVisual() {
						txt += "   ·   画面"
					}
					if c.FadeIn > 0 {
						txt += "   ·   淡入"
					}
					if c.FadeOut > 0 {
						txt += "   ·   淡出"
					}
					if c.Volume < 100 {
						txt += fmt.Sprintf("     ·     %d%%", c.Volume)
					}
					left := max(r.X+stripEdge+8, b.X+15)
					room := min(b.X+b.W, r.X+r.W-stripRight) - left - 12
					if len(t.Clips) > 1 && room > 110 {
						for row := range 3 {
							for col := range 2 {
								p.Fill(widget.Box(left+float32(col*4), b.Y+5+float32(row*4), 2, 2), cutDim, 1)
							}
						}
						left += 13
						room -= 13
					}
					if room > 225 {
						txt += "    ·    " + filepath.Base(c.Path)
					}
					if room > 16 {
						lay := p.ShapeText(txt, st.Of(st.SingleLine(true), st.FontSize(12)), room)
						p.Text(lay, left, b.Y+(21-lay.Height)/2, widget.White)
					}
				}
				if on {
					w := min(float32(grip), b.W/2)
					for _, x := range []float32{b.X, b.X + b.W - w} {
						p.Fill(widget.Box(x, b.Y, w, b.H), color, 0)
						if w >= 6 {
							p.Fill(widget.Box(x+w/2-1, b.Y+(stripHeight-18)/2, 2, 18), widget.White, 1)
						}
					}
				}
			})
			p.Border(b, color, widget.Pick(on, float32(2), float32(1)), 5)
		}
	})
	s.request(needed)
	s.requestVoice(visible, voiceRequest)
	s.drawLanes(p, r)
	p.Fill(widget.Box(r.X+stripEdge, r.Y+s.barY(), s.span(), 5), cutTile, 3)
	p.Fill(widget.Box(r.X+stripEdge+s.offset/s.zoom, r.Y+s.barY(), s.span()/s.zoom, 5), widget.Pick(s.zoom > 1, cutDim, cutLine), 3)
}

func (s *movieStrip) drawHead(p *ui.Painter, r ui.Rect) {
	t := &s.m.project
	if len(t.Clips) == 0 || s.width <= stripEdge+stripRight {
		return
	}
	x := s.x(t.At)
	editing := s.drag == "in" || s.drag == "out"
	if editing {
		c := t.Clips[s.index]
		x = s.x(t.Clips[:s.index].Duration() + c.Project(s.cut-c.In))
		x = widget.Clamp(x, stripEdge, r.W-stripRight)
	}
	if x >= stripEdge-1 && x <= r.W-stripRight+1 {
		x += r.X
		p.Fill(widget.Box(x-1, r.Y+22, 2, s.barY()-29), widget.White, 1)
		p.Fill(widget.Box(x-5, r.Y+17, 10, 11), widget.White, 3)
		if editing || s.drag == "seek" || s.drag == "progress" {
			b := widget.Box(widget.Clamp(x-47, r.X, r.X+r.W-94), r.Y, 94, 21)
			p.Fill(b, widget.Blue, 5)
			widget.Label(p, b, movieTime(widget.Pick(editing, s.cut, t.At)), 12, widget.White, true)
		}
	}
	s.drawInsertion(p, r)
	s.drawRange(p, r)
	s.drawGuide(p, r)
}
