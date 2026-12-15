// Package pin owns the lifetime, rendering and interaction of a pinned screenshot.
package pin

import (
	"errors"
	"image"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/desktop"
	"jietuluping/internal/release"
)

// Actions keeps the tray and gallery out of the pin window. Save runs in
// the background. The other callbacks run on the MyGo UI thread.
type Actions struct {
	Save        func(image.Image) error
	ReportError func(error)
	Recognize   func(*mygo.Window, *image.RGBA, func(bool, error)) func()
	AfterOutput func(saved bool)
	Closed      func(*Window)
}

type Window struct {
	actions Actions
	window  *mygo.Window
	img     *image.RGBA
	tiles   map[image.Point]*ui.Bitmap
	viewbox viewport
	surface ui.Element
	hover   *ui.Signal[bool]
	status  string
	timer   *time.Timer
	busy    bool
	stopOCR func()
}

// New keeps the original pixels. Resizing only changes the viewport.
func New(img *image.RGBA, frame image.Rectangle, actions Actions) *Window {
	return &Window{actions: actions, img: img, tiles: make(map[image.Point]*ui.Bitmap),
		hover: ui.NewSignal(false), viewbox: viewport{frame: frame, content: frame.Size()}}
}

func (p *Window) Open() error {
	if p.img == nil || p.viewbox.frame.Empty() {
		return errors.New("无法显示贴图，图片内容或尺寸无效")
	}
	w := mygo.NewWindow(mygo.WindowOptions{
		Title: release.Name + " · 贴图", Width: 160, Height: 100, Frameless: true, Hidden: true,
		DisableResize: true, DisableMaximize: true, DisableMinimize: true, DisableShadow: true,
		AlwaysOnTop: true, SkipTaskbar: true, BackgroundColor: "#ffffff", Content: ui.View(p.View),
	})
	p.window = w
	if err := desktop.PlacePixelWindow(w, p.viewbox.windowRect(), "贴图"); err != nil {
		w.Destroy()
		return err
	}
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
		p.actions.Closed(p)
	})
	return nil
}

func (p *Window) Native() *mygo.Window    { return p.window }
func (p *Window) Bounds() image.Rectangle { return p.viewbox.windowRect() }
func (p *Window) Busy() bool              { return p.busy }
func (p *Window) Hide() {
	if p.stopOCR != nil {
		p.stopOCR()
		p.stopOCR, p.busy = nil, false
	}
	p.window.Hide()
}

// Query the real position after native window dragging, including when
// moving between screens with different DPI or negative coordinates.
func (p *Window) placement() (viewport, image.Rectangle, error) {
	view := p.viewbox
	r, err := desktop.WindowPixels(p.window)
	r = r.Inset(Border)
	if err != nil || r.Empty() {
		return view, image.Rectangle{}, errors.New("无法读取贴图位置")
	}
	layout, err := desktop.Current(true)
	if err != nil {
		return view, image.Rectangle{}, err
	}
	work := layout.MonitorFor(r, layout.Screens[0]).Work
	if r.Size() != view.frame.Size() {
		// Windows may resize a native drag on a DPI transition.
		view = viewport{frame: r, content: r.Size()}
	}
	view.frame = r
	return view, work, nil
}

func (p *Window) resize(view viewport) {
	if err := desktop.PlacePixelWindow(p.window, view.windowRect(), "贴图"); err != nil {
		p.actions.ReportError(err)
		return
	}
	p.viewbox = view
	p.surface.Repaint()
}

func (p *Window) ResetSize() {
	view, work, err := p.placement()
	if err != nil {
		return
	}
	frame := InitialFrame(p.img.Rect.Size(), view.frame, work)
	p.resize(viewport{frame: frame, content: frame.Size()})
}

func (p *Window) recognizeText() {
	if p.busy || p.img == nil {
		return
	}
	p.busy = true
	p.flash("识别中")
	p.stopOCR = p.actions.Recognize(p.window, p.img, func(copied bool, err error) {
		p.stopOCR, p.busy = nil, false
		if err != nil {
			p.actions.ReportError(err)
		} else if copied {
			p.flash("已复制")
		}
	})
}
