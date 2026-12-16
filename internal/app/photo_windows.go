package app

import (
	"fmt"
	"image"
	"math"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/media"
	"jietuluping/internal/widget"
)

// Manual zoom is expressed in physical pixels per source pixel. Offsets
// and pointer positions are local to the viewer and measured in DIPs.
const (
	photoFit   float32 = 0
	photoWidth float32 = -1
	photoRead  float32 = -2
)

type photoView struct {
	src      *image.RGBA
	overview *ui.Bitmap
	tiles    map[image.Point]*ui.Bitmap
	surface  ui.Element
	percent  *ui.Signal[int]
	cursor   *ui.Signal[st.CursorShape]
	long     bool
	zoom     float32
	w, h     float32
	dpi, k   float32
	x, y     float32
	dragging bool
	grab     ui.Point
	book     ui.Point
}

func newPhoto(src, overview *image.RGBA) *photoView {
	long := media.IsLongImage(src.Rect.Size())
	v := &photoView{
		src: src, tiles: make(map[image.Point]*ui.Bitmap), long: long,
		percent: ui.NewSignal(0), cursor: ui.NewSignal(st.CursorDefault),
		zoom: widget.Pick(long, photoRead, photoFit),
	}
	if overview != nil {
		v.overview = ui.NewBitmap(overview)
	}
	return v
}

func (v *photoView) scale(zoom float32) float32 {
	width := v.w / float32(v.src.Rect.Dx())
	switch zoom {
	case photoFit:
		return min(width, v.h/float32(v.src.Rect.Dy()), 1/v.dpi)
	case photoWidth:
		return min(width, 8/v.dpi)
	case photoRead:
		return min(width, 1/v.dpi)
	default:
		return zoom / v.dpi
	}
}

func (v *photoView) place(x, y float32) {
	limit := func(pos, space float32) float32 {
		if space >= 0 {
			return space / 2
		}
		return widget.Clamp(pos, space, 0)
	}
	v.x = limit(x, v.w-float32(v.src.Rect.Dx())*v.k)
	v.y = limit(y, v.h-float32(v.src.Rect.Dy())*v.k)
}

func (v *photoView) layout(w, h, dpi float32) {
	if w == v.w && h == v.h && dpi == v.dpi {
		return
	}
	// Keep the same detail in the middle across resizes and DPI changes.
	var cx, cy float32
	if v.k > 0 {
		cx, cy = (v.w/2-v.x)/v.k, (v.h/2-v.y)/v.k
	}
	v.w, v.h, v.dpi = w, h, dpi
	v.k = v.scale(v.zoom)
	v.place(w/2-cx*v.k, h/2-cy*v.k)
}

func (v *photoView) syncControls() {
	v.percent.Set(max(1, widget.Round(v.k*v.dpi*100)))
	canMove := v.k*float32(v.src.Rect.Dx()) > v.w+.5 || v.k*float32(v.src.Rect.Dy()) > v.h+.5
	v.cursor.Set(widget.Pick(v.dragging, st.CursorGrabbing, widget.Pick(canMove, st.CursorGrab, st.CursorDefault)))
}

func (v *photoView) zoomAt(zoom, x, y float32) {
	if v.k <= 0 {
		return
	}
	if zoom > 0 {
		zoom = widget.Clamp(zoom, v.scale(photoFit)*v.dpi, 8)
	}
	old := v.k
	if zoom == photoFit && v.zoom != photoFit {
		v.book = widget.Point((v.w/2-v.x)/old, (v.h/2-v.y)/old)
	}
	v.zoom, v.k = zoom, v.scale(zoom)
	v.place(x-(x-v.x)*v.k/old, y-(y-v.y)*v.k/old)
	v.syncControls()
	v.surface.Repaint()
}

func (v *photoView) center(zoom float32) {
	restore := v.zoom == photoFit && zoom != photoFit && v.book != (ui.Point{})
	v.zoomAt(zoom, v.w/2, v.h/2)
	if restore {
		v.place(v.w/2-v.book.X*v.k, v.h/2-v.book.Y*v.k)
	}
}

func (v *photoView) pan(dx, dy float32) {
	v.place(v.x-dx, v.y-dy)
	v.surface.Repaint()
}

func (v *photoView) wheel(ev ui.ScrollEvent) bool {
	if v.dragging {
		return false
	}
	dx, dy := ev.Distance()
	switch {
	case ev.Mods&ui.Shift != 0:
		v.pan(dx+dy, 0)
	case ev.Mods&ui.Ctrl == 0 && (v.long || dy == 0):
		v.pan(dx, dy)
	case dy != 0:
		factor := widget.Pick(dy > 0, float32(.8), float32(1.25))
		if ev.Precise {
			factor = float32(math.Exp(float64(widget.Clamp(-dy/300, -.25, .25))))
		}
		v.zoomAt(v.k*v.dpi*factor, ev.X, ev.Y)
	}
	return true
}

func (v *photoView) pointer(ev ui.PointerEvent) {
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Clicks >= 2 {
			target := float32(1)
			if v.percent.Peek() == 100 {
				target = photoFit
			}
			v.zoomAt(target, ev.X, ev.Y)
			return
		}
		v.dragging = v.cursor.Peek() == st.CursorGrab
		v.grab = widget.Point(ev.X-v.x, ev.Y-v.y)
		v.syncControls()
	case ui.PointerMove, ui.PointerRelease, ui.PointerCancel:
		if v.dragging {
			if ev.Kind != ui.PointerCancel {
				v.place(ev.X-v.grab.X, ev.Y-v.grab.Y)
				v.surface.Repaint()
			}
			if ev.Kind != ui.PointerMove {
				v.dragging = false
				v.syncControls()
			}
		}
	}
}

func (v *photoView) view() {
	ui.Shortcut(0, ui.KeyHome, func() { v.pan(0, v.y) })
	ui.Shortcut(0, ui.KeyEnd, func() { v.pan(0, float32(v.src.Rect.Dy())*v.k) })
	ui.Shortcut(0, ui.KeyPageUp, func() { v.pan(0, -v.h*.9) })
	ui.Shortcut(0, ui.KeyPageDown, func() { v.pan(0, v.h*.9) })
	v.surface = ui.Box().Label("图片预览").Style(st.Size(st.Fill), st.Cursor(v.cursor)).
		OnPointer(v.pointer).OnScroll(v.wheel).Draw(v.draw)
	size, dpi := v.surface.Size(), ui.Current().Scale()
	ui.Watch(func() [3]float32 {
		s := size.Get()
		return [3]float32{s.Width, s.Height, dpi.Get()}
	}, func(current, _ [3]float32) {
		if current[0] > 0 && current[1] > 0 {
			v.layout(current[0], current[1], current[2])
			v.syncControls()
		}
	})
}

func (v *photoView) draw(p *ui.Painter, r ui.Rect) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	v.layout(r.W, r.H, p.Scale())
	visible := image.Rect(int(-v.x/v.k), int(-v.y/v.k), int((r.W-v.x)/v.k)+1, int((r.H-v.y)/v.k)+1)
	snap := func(x float32) float32 { return float32(widget.Round(x*v.dpi)) / v.dpi }
	p.Clip(r, 12, func() {
		project := func(tile image.Rectangle) ui.Rect {
			// Round shared edges, not strip heights, to avoid hairline gaps.
			x := snap(r.X + v.x + float32(tile.Min.X)*v.k)
			y := snap(r.Y + v.y + float32(tile.Min.Y)*v.k)
			return widget.Box(x, y, snap(r.X+v.x+float32(tile.Max.X)*v.k)-x, snap(r.Y+v.y+float32(tile.Max.Y)*v.k)-y)
		}
		preview := false
		if v.overview != nil {
			w, h := v.overview.Size()
			preview = v.k*v.dpi*float32(v.src.Rect.Dx()) <= float32(w) && v.k*v.dpi*float32(v.src.Rect.Dy()) <= float32(h)
		}
		if preview {
			clear(v.tiles)
			p.Image(v.overview, project(v.src.Rect), ui.FillBox)
		} else {
			widget.DrawImageTiles(p, v.src, v.tiles, visible, project)
		}
		// Indicate the current page without putting controls over the image.
		bar := func(offset, view, content float32) (float32, float32) {
			span := view - 24
			length := max(18, span*view/content)
			return 12 - offset*(span-length)/(content-view), length
		}
		if h := float32(v.src.Rect.Dy()) * v.k; h > r.H+1 && r.H > 48 {
			y, length := bar(v.y, r.H, h)
			p.Fill(widget.Box(r.X+r.W-8, r.Y+y, 4, length), st.RGBA(132, 152, 184, .8), 2)
		}
		if w := float32(v.src.Rect.Dx()) * v.k; w > r.W+1 && r.W > 48 {
			x, length := bar(v.x, r.W, w)
			p.Fill(widget.Box(r.X+x, r.Y+r.H-8, length, 4), st.RGBA(132, 152, 184, .8), 2)
		}
	})
}

func (v *photoView) controls() {
	fit := func() { v.center(photoFit) }
	actual := func() { v.center(1) }
	minus := func() { v.center(v.k * v.dpi * .8) }
	plus := func() { v.center(v.k * v.dpi * 1.25) }
	ui.Shortcut(ui.Ctrl, ui.Key0, fit)
	ui.Shortcut(ui.Ctrl, ui.Key1, actual)
	ui.Shortcut(ui.Ctrl, ui.KeyMinus, minus)
	ui.Shortcut(ui.Ctrl, ui.KeyEqual, plus)
	ui.Row().Style(st.Align(st.Center), st.Radius(10), st.Background(widget.Soft), st.Padding(3), st.Gap(2)).Children(func() {
		button := func(icon, name, tip string, fn func()) {
			widget.IconButton(icon, tip, fn).Label(name).Style(st.Hover(st.Background(widget.Raised)))
		}
		button("scaleDown", "缩小图片", "缩小  Ctrl + -", minus)
		widget.ClickRow("实际大小", actual).Tooltip("实际大小  Ctrl + 1  ·  双击图片切换").
			Style(st.Width(51), st.Height(32), st.Hover(st.Background(widget.Raised))).Children(func() {
			ui.Text(func() string {
				if n := v.percent.Get(); n > 0 {
					return fmt.Sprintf("%d%%", n)
				}
				return "—"
			}).Style(st.FontSize(13), st.FontWeight(st.Semibold))
		})
		button("scaleUp", "放大图片", "放大  Ctrl + 滚轮", plus)
		ui.Box().Style(st.Size(1, 16), st.Background(widget.Stroke))
		button("expand", "适应窗口", "适应窗口  Ctrl + 0", fit)
		button("fitWidth", "适应宽度", "适应宽度", func() { v.center(photoWidth) })
	})
}
