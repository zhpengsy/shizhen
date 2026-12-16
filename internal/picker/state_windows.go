package picker

import (
	"image"

	"github.com/egoist/mygo/ui"

	"jietuluping/internal/desktop"
	"jietuluping/internal/widget"
)

// State describes a frozen frame. Live recording controls have a separate lifetime.
type State struct {
	Kind                            string
	Picker                          int
	GIF, Full, Existing, Copy, Long bool
	Screens                         []desktop.PickerScreen
	Windows                         []desktop.PickerRect
	Cursor                          *desktop.PickerPoint
	Hint                            string
}

// Selection access stays on the UI thread except for Image, which reads
// only the frozen bitmap and the immutable crop delivered by Submit.
func (e *Editor) ID() int                         { return e.state.Picker }
func (e *Editor) Area() image.Rectangle           { return e.area }
func (e *Editor) Finished() bool                  { return e.finished }
func (e *Editor) Notice() string                  { return e.notice }
func (e *Editor) Image(sel Selection) image.Image { return sel.Crop(e.src) }

// Release runs on the UI thread after the native picker is destroyed.
// Pending window callbacks can still reference the editor. Detach all
// buffers, leaving the caller's frozen frame and submitted crop untouched.
func (e *Editor) Release() {
	e.finished = true
	// A retained draw command may outlive the editor. MyGo's bitmap
	// shares the source slice, so clearing the Go map alone isn't enough.
	// The destroyed picker will never need to restore those textures.
	for _, tile := range e.sourceTiles {
		tile.ReleasePixelsWith(func() (image.Image, error) { return nil, nil })
	}
	e.src, e.grid, e.sourceTiles = nil, nil, nil
	e.marks, e.undo, e.redo, e.gesture = nil, nil, nil, nil
	e.submit, e.cancel = nil, nil
	e.surface = ui.Element{}
}

func (e *Editor) ClearNotice() {
	e.notice = ""
	e.surface.Repaint()
}

// Resume returns to the same selection after dismissing OCR or a failed request.
func (e *Editor) Resume(err error) {
	e.finished = false
	e.notice = ""
	if err != nil {
		e.notice = err.Error()
	}
	e.surface.Focus()
	e.surface.Repaint()
}

// Anchor projects the bitmap selection into the desktop's physical pixels.
func (e *Editor) Anchor(frame image.Rectangle) image.Rectangle {
	sx, sy := float32(frame.Dx())/e.viewBox.W, float32(frame.Dy())/e.viewBox.H
	r := e.project(e.area)
	return image.Rect(widget.Round(r.X*sx), widget.Round(r.Y*sy), widget.Round((r.X+r.W)*sx), widget.Round((r.Y+r.H)*sy)).Add(frame.Min).Intersect(frame)
}

func (e *Editor) ButtonBounds(action string) ui.Rect {
	for _, h := range e.targets {
		if h.key == action {
			return h.rect
		}
	}
	return ui.Rect{}
}
