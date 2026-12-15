package main

import (
	"errors"
	"image"
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// All viewport calculations use physical image pixels. Only the native
// window extends beyond the image, so the outline never covers a pixel.
const pinBorder = 2

// Size is the original selection in pixels. Frame is the initial image
// on the physical desktop. The actual pixels never go through JSON.
type pinImage struct {
	Size   image.Point
	Frame  image.Rectangle
	pixels *image.RGBA
}

func (j *job) pinSelection(shot image.Image, p selection, document bool) Result {
	// A SubImage can hold an entire multi-monitor desktop alive. Retain
	// exactly the crop, or take ownership of the already composited image.
	img := p.edited
	if img == nil {
		if p.rect == shot.Bounds() {
			img = rgbaView(shot, p.rect)
		} else {
			img = copyCrop(shot, p.rect)
		}
	}
	var target image.Rectangle
	if !document {
		target = j.liveRect(p.rect)
	}
	size := img.Rect.Size()
	frame := initialPinFrame(size, target, j.screen.work)
	return Result{Message: "截图已钉在桌面", Pin: &pinImage{Size: size, Frame: frame, pixels: img}}
}

func initialPinFrame(size image.Point, target, work image.Rectangle) image.Rectangle {
	work = work.Inset(pinBorder)
	// Normal crops line up with the source. Large captures and documents
	// open within the usable area of the display instead of hiding its edges.
	center := target.Min.Add(target.Size().Div(2))
	if target.Empty() {
		center = work.Min.Add(work.Size().Div(2))
	}
	if size.X > work.Dx() || size.Y > work.Dy() {
		scale := min(float64(work.Dx())/float64(size.X), float64(work.Dy())/float64(size.Y))
		size = scaledPinSize(size, scale*.9)
	}
	origin := center.Sub(size.Div(2))
	return bounded(image.Rectangle{Min: origin, Max: origin.Add(size)}, work)
}

func scaledPinSize(size image.Point, scale float64) image.Point {
	return image.Pt(max(1, int(math.Round(float64(size.X)*scale))), max(1, int(math.Round(float64(size.Y)*scale))))
}

// A long image can be larger than a window. Keep the part under the
// pointer stationary when zooming and limit only the window to the screen.
type pinViewport struct {
	frame   image.Rectangle
	content image.Point
	offset  image.Point
}

func (v pinViewport) windowRect() image.Rectangle {
	return v.frame.Inset(-pinBorder)
}

func (v *pinViewport) pan(delta image.Point) {
	next := v.offset.Add(delta)
	v.offset.X = max(0, min(next.X, v.content.X-v.frame.Dx()))
	v.offset.Y = max(0, min(next.Y, v.content.Y-v.frame.Dy()))
}

func (v pinViewport) zoom(size, anchor image.Point, work image.Rectangle, factor float64) pinViewport {
	work = work.Inset(pinBorder)
	side := max(size.X, size.Y)
	old := float64(max(v.content.X, v.content.Y)) / float64(side)
	low := min(1., 40./float64(side), float64(work.Dx())/float64(size.X), float64(work.Dy())/float64(size.Y))
	content := scaledPinSize(size, max(low, min(8., old*factor)))
	win := image.Pt(min(work.Dx(), content.X), min(work.Dy(), content.Y))
	relative := anchor.Sub(v.frame.Min)
	project := func(point, from, to image.Point) image.Point {
		return image.Pt(point.X*to.X/from.X, point.Y*to.Y/from.Y)
	}
	origin := anchor.Sub(project(relative, v.frame.Size(), win))
	next := pinViewport{frame: bounded(image.Rectangle{Min: origin, Max: origin.Add(win)}, work), content: content}
	next.pan(project(relative.Add(v.offset), v.content, content).Sub(anchor.Sub(next.frame.Min)))
	return next
}

type desktopPin struct {
	studio  *Studio
	window  *mygo.Window
	img     *image.RGBA
	tiles   map[image.Point]*ui.Bitmap
	viewbox pinViewport
	surface ui.Element
	hover   *ui.Signal[bool]
	status  string
	timer   *time.Timer
	busy    bool
	stopOCR func()
}

func (s *Studio) newPin(data *pinImage) (*desktopPin, error) {
	if data.pixels == nil || data.Frame.Empty() || data.Size != data.pixels.Rect.Size() {
		return nil, errors.New("无法显示贴图，图片内容或尺寸无效")
	}
	p := &desktopPin{studio: s, img: data.pixels, tiles: make(map[image.Point]*ui.Bitmap),
		hover: ui.NewSignal(false), viewbox: pinViewport{frame: data.Frame, content: data.Frame.Size()}}
	w := mygo.NewWindow(mygo.WindowOptions{
		Title: appName + " · 贴图", Width: 160, Height: 100, Frameless: true, Hidden: true,
		DisableResize: true, DisableMaximize: true, DisableMinimize: true, DisableShadow: true,
		AlwaysOnTop: true, SkipTaskbar: true, BackgroundColor: "#ffffff", Content: ui.View(p.view),
	})
	p.window = w
	if err := placePixelWindow(w, p.viewbox.windowRect(), "贴图"); err != nil {
		w.Destroy()
		return nil, err
	}
	s.pins = append(s.pins, p)
	w.OnClosed(func() {
		if p.stopOCR != nil {
			p.stopOCR()
		}
		if p.timer != nil {
			p.timer.Stop()
			p.timer = nil
		}
		// The native event loop can still hold window callbacks after close.
		// Drop the image and its rendered tiles immediately. An in-flight
		// save or copy owns its own reference until it finishes.
		p.img = nil
		p.tiles = nil
		p.surface = ui.Element{}
		if i := slices.Index(s.pins, p); i >= 0 {
			s.pins = slices.Delete(s.pins, i, i+1)
		}
		if !s.quitting {
			s.releaseWhenIdle()
		}
	})
	return p, nil
}

func (d *dashboard) pinPreview() {
	if d.still == nil || d.s.active() != nil {
		return
	}
	layout, err := desktopLayout(false)
	if !d.check(err) {
		return
	}
	size := d.still.Rect.Size()
	frame := initialPinFrame(size, image.Rectangle{}, layout.screens[0].work)
	pin, err := d.s.newPin(&pinImage{Size: size, Frame: frame, pixels: d.still})
	if !d.check(err) {
		return
	}
	if d.s.tray != nil {
		d.s.hideToTray()
	} else {
		d.s.main.Minimize()
	}
	pin.window.ShowInactive()
}

func (s *Studio) pinsVisible() bool {
	for _, p := range s.pins {
		if p.window.IsVisible() {
			return true
		}
	}
	return false
}

func (s *Studio) showPins(visible bool) {
	for _, p := range s.pins {
		if visible {
			p.window.ShowInactive()
		} else {
			if p.stopOCR != nil {
				p.stopOCR()
				p.stopOCR, p.busy = nil, false
			}
			p.window.Hide()
		}
	}
}

// Query the real position after native window dragging, including when
// moving between screens with different DPI or negative coordinates.
func (p *desktopPin) placement() (pinViewport, image.Rectangle, error) {
	view := p.viewbox
	r, err := windowPixels(p.window)
	r = r.Inset(pinBorder)
	if err != nil || r.Empty() {
		return view, image.Rectangle{}, errors.New("无法读取贴图位置")
	}
	layout, err := desktopLayout(true)
	if err != nil {
		return view, image.Rectangle{}, err
	}
	work := layout.screens[0].work
	best := 0
	for _, screen := range layout.screens {
		part := r.Intersect(screen.bounds)
		if n := part.Dx() * part.Dy(); n > best {
			work, best = screen.work, n
		}
	}
	if r.Size() != view.frame.Size() {
		// Windows may resize a native drag on a DPI transition.
		view = pinViewport{frame: r, content: r.Size()}
	}
	view.frame = r
	return view, work, nil
}

func (p *desktopPin) resize(view pinViewport) {
	if err := placePixelWindow(p.window, view.windowRect(), "贴图"); err != nil {
		p.studio.reportError(err)
		return
	}
	p.viewbox = view
	p.surface.Repaint()
}

func (p *desktopPin) resetSize() {
	view, work, err := p.placement()
	if err != nil {
		return
	}
	frame := initialPinFrame(p.img.Rect.Size(), view.frame, work)
	p.resize(pinViewport{frame: frame, content: frame.Size()})
}
