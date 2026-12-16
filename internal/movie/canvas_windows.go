package movie

import (
	"image"
	"strings"
	"time"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
	"golang.org/x/image/draw"

	"jietuluping/internal/capture"
	edit "jietuluping/internal/editor"
	"jietuluping/internal/media"
	"jietuluping/internal/widget"
)

type previewFrame struct {
	clip       edit.Clip
	at         time.Duration
	size       image.Point
	generation uint64
}

type movieCanvas struct {
	m              *movieEditor
	surface        ui.Element
	size           image.Point
	mode           *ui.Signal[string]
	selected       *ui.Signal[int]
	item           *ui.Signal[int]
	endKey         *ui.Signal[bool]
	drag           string
	anchor         image.Point
	original, rect image.Rectangle
	queue          chan previewFrame
	latest         previewFrame
	bitmap         *ui.Bitmap
	cursor         *ui.Signal[st.CursorShape]
	art            map[string]*ui.Bitmap
	loading        string
	snapX, snapY   bool
	local, nowAt   time.Duration
}

func (v *movieCanvas) init(m *movieEditor) {
	v.m = m
	v.cursor = ui.NewSignal(st.CursorPointer)
	v.art = make(map[string]*ui.Bitmap)
	v.mode = ui.NewSignal("")
	v.selected = ui.NewSignal(-1)
	v.item = ui.NewSignal(-1)
	v.endKey = ui.NewSignal(false)
}

func (v *movieCanvas) close() {
	if v.queue != nil {
		close(v.queue)
		v.queue = nil
	}
	v.bitmap = nil
}

func (v *movieCanvas) repaint() {
	if v.size.X > 0 && !v.m.closed {
		v.surface.Repaint()
	}
}

func (v *movieCanvas) clearSelection() {
	v.drag = ""
	v.m.typing = false
	v.cursor.Set(st.CursorPointer)
	v.mode.Set("")
	v.selected.Set(-1)
	v.item.Set(-1)
	v.endKey.Set(false)
	v.m.caption.Set("")
	v.repaint()
}

func (v *movieCanvas) refresh() {
	p := &v.m.project
	if i, at := p.Clips.Locate(p.At); i >= 0 {
		c := p.Clips[i]
		if at == c.Out {
			at = max(c.In, c.Out-time.Duration(float64(time.Second)/c.FPS/2))
		}
		v.request(c, at)
	}
}

// The player already has the decoded picture. Draw titles, stickers and
// fades on that surface directly. Only source-pixel edits (e.g. mosaic)
// and letterboxing need the separate reader.
func (v *movieCanvas) request(c edit.Clip, at time.Duration) {
	m := v.m
	if m.closed {
		return
	}
	t := &m.project
	size := t.Snapshot().Size()
	v.nowAt = v.now()
	v.local = v.nowAt - t.Clips[:t.Selected()].Duration()
	if m.strip.drag == "in" || m.strip.drag == "out" {
		v.nowAt += c.Project(at-c.In) - v.local
		v.local = c.Project(at - c.In)
	}
	v.prepareArt()
	v.repaint()
	if m.win == nil {
		return
	}
	if !c.HasVisual() && c.Width*size.Y == c.Height*size.X {
		if v.latest.clip.Path != "" {
			v.latest = previewFrame{}
			v.close()
		}
		return
	}
	if size.X > 1280 || size.Y > 720 {
		size = capture.Fit(size, image.Pt(1280, 720)).Size()
	}
	q := previewFrame{clip: c, at: at, size: size, generation: v.latest.generation}
	if v.latest == q && v.queue != nil {
		return
	}
	if v.latest.clip.Path != c.Path || v.latest.clip.Crop != c.Crop || v.latest.clip.Overlays != c.Overlays || v.latest.size != size {
		q.generation++
		v.bitmap = nil
	}
	v.latest = q
	if v.queue == nil {
		v.queue = make(chan previewFrame, 1)
		go v.decode(v.queue)
	}
	select {
	case <-v.queue:
	default:
	}
	v.queue <- q
}

func (v *movieCanvas) decode(queue chan previewFrame) {
	var r *video.Reader
	var comp *capture.Compositor
	var last previewFrame
	var spare, shown *image.RGBA
	var visible *ui.YUVImage
	ready := make(chan struct{}, 1)
	defer func() {
		if r != nil {
			r.Close()
		}
	}()
	for q := range queue {
		var err error
		if q.generation != last.generation || comp == nil || r == nil {
			visible = nil
			if r != nil && (last.clip.Path != q.clip.Path || last.clip.Crop != q.clip.Crop || q.size != last.size) {
				r.Close()
				r = nil
			}
			comp, err = capture.NewCompositor(q.clip, q.size, rasterLayer)
			if err == nil && r == nil {
				opts := video.ReaderOptions{}
				if q.clip.Crop.Empty() {
					opts.MaxWidth, opts.MaxHeight = q.size.X, q.size.Y
				}
				r, err = video.NewReader(q.clip.Path, opts)
			}
			last = q
		}
		var src *ui.YUVImage
		if r != nil && comp != nil {
			src, _, err = r.Frame(q.at)
			if err == nil {
				if src == visible {
					continue
				}
				if spare == nil || spare.Rect.Size() != q.size {
					spare = image.NewRGBA(image.Rectangle{Max: q.size})
				}
				err = comp.Paint(spare, src)
			}
		}
		if err == nil && src == nil {
			continue
		}
		// The bitmap holds its pixels until Update swaps them. Reuse the old
		// buffer only after the UI thread has finished that swap.
		v.m.win.Update(func() {
			defer func() { ready <- struct{}{} }()
			if v.m.closed || v.queue != queue || v.latest.generation != q.generation {
				return
			}
			if err != nil {
				v.m.pause()
				v.m.notice.Set("画面预览失败，" + err.Error())
				v.close()
				return
			}
			if !v.m.playing.Peek() && v.latest.at != q.at && v.m.strip.drag == "" {
				return
			}
			if v.bitmap == nil {
				v.bitmap = ui.NewBitmap(spare)
			} else {
				v.bitmap.Update(spare)
			}
			shown, spare = spare, shown
			visible = src
			last = q
			v.repaint()
		})
		select {
		case <-ready:
		case <-v.m.strip.ctx.Done():
			return
		}
	}
}

// Load one sticker at a time, with a short lookahead. Only the on-screen
// artwork and the next half-second are kept. Never decode files in Draw.
func (v *movieCanvas) prepareArt() {
	if v.m.win == nil || v.m.closed {
		return
	}
	items := v.m.project.Items
	near := func(x edit.Item) bool {
		return x.Kind == "image" && x.Start <= v.nowAt+500*time.Millisecond && x.End > v.nowAt
	}
	for path := range v.art {
		keep := false
		for _, x := range items {
			if x.Value == path && near(x) {
				keep = true
				break
			}
		}
		if !keep {
			delete(v.art, path)
			v.m.library.refreshCover(path)
		}
	}
	if v.loading != "" {
		return
	}
	for _, x := range items {
		if _, ok := v.art[x.Value]; ok || !near(x) {
			continue
		}
		path := x.Value
		v.loading = path
		go func() {
			img, err := media.ReadFirstFrame(path)
			if err == nil && max(img.Bounds().Dx(), img.Bounds().Dy()) > 1024 {
				size := capture.Fit(img.Bounds().Size(), image.Pt(1024, 1024)).Size()
				dst := image.NewRGBA(image.Rectangle{Max: size})
				draw.ApproxBiLinear.Scale(dst, dst.Rect, img, img.Bounds(), draw.Src, nil)
				img = dst
			}
			v.m.win.Update(func() {
				if v.m.closed {
					return
				}
				v.loading = ""
				if err != nil {
					v.art[path] = nil
					v.m.notice.Set("无法预览图片，" + err.Error())
				} else {
					v.art[path] = ui.NewBitmap(img)
					v.m.library.refreshCover(path)
				}
				v.prepareArt()
				v.repaint()
			})
		}()
		break
	}
}

func (v *movieCanvas) drawItems(p *ui.Painter, r ui.Rect, c edit.Clip) {
	if c.FadeIn > 0 || c.FadeOut > 0 {
		if gain := c.Fade(v.local); gain < 1 {
			frame := capture.Fit(v.m.project.Snapshot().Size(), v.size)
			p.Fill(widget.Box(r.X+float32(frame.Min.X), r.Y+float32(frame.Min.Y), float32(frame.Dx()), float32(frame.Dy())), st.RGBA(0, 0, 0, float32(1-gain)), 0)
		}
	}
	for k, x := range v.m.project.Items {
		if !x.Active(v.nowAt) {
			continue
		}
		pos := x.Position(v.nowAt)
		if k == v.item.Peek() && (v.drag == "item-move" || v.drag == "item-resize") {
			pos = v.rect
		}
		b := v.itemBox(x, pos)
		b.X += r.X
		b.Y += r.Y
		if x.Kind == "text" {
			if v.item.Peek() == k && v.mode.Peek() == "text" {
				if text := strings.TrimSpace(v.m.caption.Peek()); text != "" {
					x.Value = text
				}
			}
			drawTitle(p, b, x.Layer)
		} else if bmp := v.art[x.Value]; bmp != nil {
			p.Image(bmp, b, ui.Contain)
		}
	}
	if v.mode.Peek() == "text" && v.item.Peek() < 0 && v.selected.Peek() < 0 {
		if text := strings.TrimSpace(v.m.caption.Peek()); text != "" {
			l := v.m.captionLayer(text)
			b := v.itemBox(edit.Item{Space: v.m.project.Snapshot().Size()}, l.Rect)
			b.X += r.X
			b.Y += r.Y
			drawTitle(p, b, l)
		}
	}
}

func (v *movieCanvas) bounds(c edit.Clip) image.Rectangle {
	frame := capture.Fit(v.m.project.Snapshot().Size(), v.size)
	return capture.Fit(c.View().Size(), frame.Size()).Add(frame.Min)
}

func (v *movieCanvas) source(c edit.Clip, x, y float32) image.Point {
	r, src := v.bounds(c), c.View()
	return image.Pt(src.Min.X+widget.Round(widget.Clamp((x-float32(r.Min.X))/float32(r.Dx()), 0, 1)*float32(src.Dx())),
		src.Min.Y+widget.Round(widget.Clamp((y-float32(r.Min.Y))/float32(r.Dy()), 0, 1)*float32(src.Dy())))
}

func (v *movieCanvas) project(c edit.Clip, r image.Rectangle) ui.Rect {
	b, src := v.bounds(c), c.View()
	scaleX, scaleY := float32(b.Dx())/float32(src.Dx()), float32(b.Dy())/float32(src.Dy())
	r = r.Sub(src.Min)
	return widget.Box(float32(b.Min.X)+float32(r.Min.X)*scaleX, float32(b.Min.Y)+float32(r.Min.Y)*scaleY, float32(r.Dx())*scaleX, float32(r.Dy())*scaleY)
}

func (v *movieCanvas) draw(p *ui.Painter, r ui.Rect) {
	v.size = image.Pt(widget.Round(r.W), widget.Round(r.H))
	m := v.m
	i := m.project.Selected()
	if i < 0 || v.size.X <= 0 || v.size.Y <= 0 {
		return
	}
	c := m.project.Clips[i]
	if v.latest.clip.Path != "" {
		// Never let a raw frame flash through when the mosaic isn't ready.
		p.Fill(r, cutStage, 0)
		if v.bitmap != nil {
			p.Image(v.bitmap, r, ui.Contain)
		}
	}
	v.drawItems(p, r, c)
	if m.playing.Peek() || m.theater.Peek() || m.tab.Peek() != "画面" {
		return
	}
	if k := v.item.Peek(); k >= 0 && k < len(m.project.Items) {
		item := m.project.Items[k]
		now := v.now()
		if !item.Active(now) {
			return
		}
		b := v.itemBox(item, item.Position(now))
		if v.drag == "item-move" || v.drag == "item-resize" {
			b = v.itemBox(item, v.rect)
		}
		v.handles(p, r, b)
		return
	}
	var selected image.Rectangle
	if k := v.selected.Peek(); k >= 0 && k < len(c.Layers()) {
		selected = c.Layers()[k].Rect
	}
	if v.drag != "" {
		selected = v.rect
	}
	if selected.Empty() {
		return
	}
	b := v.project(c, selected.Intersect(c.View()))
	v.handles(p, r, b)
}

func (v *movieCanvas) handles(p *ui.Painter, r, b ui.Rect) {
	b.X += r.X
	b.Y += r.Y
	if v.drag == "item-move" {
		frame := capture.Fit(v.m.project.Snapshot().Size(), v.size)
		guide := st.Hex("#5de3ca")
		if v.snapX {
			p.Fill(widget.Box(r.X+r.W/2, r.Y+float32(frame.Min.Y), 1, float32(frame.Dy())), guide, 0)
		}
		if v.snapY {
			p.Fill(widget.Box(r.X+float32(frame.Min.X), r.Y+r.H/2, float32(frame.Dx()), 1), guide, 0)
		}
	} else if v.drag != "" && v.drag != "item-resize" {
		p.Fill(b, st.RGBA(64, 131, 255, .22), 0)
	}
	p.Border(b, widget.White, 3, 2)
	p.Border(b, cutAccent, 2, 2)
	p.Fill(widget.Box(b.X+b.W-5, b.Y+b.H-5, 10, 10), cutAccent, 2)
}

func (v *movieCanvas) pointer(ev ui.PointerEvent) {
	m := v.m
	i := m.project.Selected()
	if ev.Kind == ui.PointerCancel {
		v.drag = ""
		v.refresh()
		v.repaint()
		return
	}
	if i < 0 || ev.Button != 0 || m.busy.Peek() != "" || v.size.X <= 0 {
		return
	}
	c := m.project.Clips[i]
	pt := v.source(c, ev.X, ev.Y)
	if ev.Kind == ui.PointerPress {
		v.surface.Focus()
		m.commitCaption(false)
		v.anchor = pt
		v.rect = image.Rectangle{}
		v.drag = "play"
		if m.theater.Peek() || m.playing.Peek() {
			return
		}
		if v.mode.Peek() == "crop" || v.mode.Peek() == "mosaic" {
			if !image.Pt(int(ev.X), int(ev.Y)).In(v.bounds(c)) {
				v.drag = ""
				return
			}
			v.drag = v.mode.Peek()
			return
		}
		if v.pressItem(ev.X, ev.Y) {
			if ev.Clicks >= 2 && v.mode.Peek() == "text" {
				v.drag = ""
				if v.m.captionField != nil {
					v.m.captionField.Focus()
				}
			}
			return
		}
		for k := len(c.Layers()) - 1; k >= 0; k-- {
			l := c.Layers()[k]
			b := v.project(c, l.Rect)
			handle := widget.Box(b.X+b.W-9, b.Y+b.H-9, 18, 18)
			resize := v.selected.Peek() == k && widget.Inside(handle, ev.X, ev.Y)
			if !resize && !widget.Inside(b, ev.X, ev.Y) {
				continue
			}
			m.tab.Set("画面")
			m.pickLayer(k)
			v.original, v.rect = l.Rect, l.Rect
			v.drag = widget.Pick(resize, "resize", "move")
			return
		}
		if v.selected.Peek() >= 0 || v.item.Peek() >= 0 {
			v.drag = ""
			m.switchTab("片段")
		}
		return
	}
	if v.drag == "" {
		return
	}
	defer v.repaint()
	switch v.drag {
	case "item-move", "item-resize":
		v.moveItem(ev)
		return
	case "play":
		if ev.Kind == ui.PointerRelease {
			v.drag = ""
			m.toggle()
		}
		return
	case "move":
		d := pt.Sub(v.anchor)
		lo, hi := c.Bounds().Min.Sub(v.original.Min), c.Bounds().Max.Sub(v.original.Max)
		d.X = min(hi.X, max(lo.X, d.X))
		d.Y = min(hi.Y, max(lo.Y, d.Y))
		v.rect = v.original.Add(d)
	case "resize":
		v.rect = image.Rectangle{Min: v.original.Min, Max: pt}
	default:
		v.rect = image.Rect(v.anchor.X, v.anchor.Y, pt.X, pt.Y)
	}
	if ev.Kind != ui.PointerRelease {
		return
	}
	action, r := v.drag, v.rect
	v.drag = ""
	if r.Dx() < 4 || r.Dy() < 4 {
		m.notice.Set("请在画面上拖动框选区域")
		return
	}
	switch action {
	case "crop":
		if m.project.SetCrop(r) {
			v.clearSelection()
			m.changed()
		} else {
			m.notice.Set("裁剪区域最小为 16 × 16")
		}
	case "mosaic":
		m.putLayer(-1, edit.Layer{Kind: "mosaic", Rect: r})
	case "move", "resize":
		k := v.selected.Peek()
		if k >= 0 && k < len(c.Layers()) && r != v.original {
			l := c.Layers()[k]
			l.Rect = r
			m.putLayer(k, l)
		}
	}
}

func (v *movieCanvas) now() time.Duration {
	return min(v.m.project.At, v.m.project.Clips.Duration()-1)
}

func (v *movieCanvas) itemBox(item edit.Item, r image.Rectangle) ui.Rect {
	frame := capture.Fit(v.m.project.Snapshot().Size(), v.size)
	sx, sy := float32(frame.Dx())/float32(item.Space.X), float32(frame.Dy())/float32(item.Space.Y)
	return widget.Box(float32(frame.Min.X)+sx*float32(r.Min.X), float32(frame.Min.Y)+sy*float32(r.Min.Y), sx*float32(r.Dx()), sy*float32(r.Dy()))
}

func (v *movieCanvas) itemPoint(item edit.Item, x, y float32) image.Point {
	frame := capture.Fit(v.m.project.Snapshot().Size(), v.size)
	return image.Pt(widget.Round((x-float32(frame.Min.X))*float32(item.Space.X)/float32(frame.Dx())), widget.Round((y-float32(frame.Min.Y))*float32(item.Space.Y)/float32(frame.Dy())))
}

func (v *movieCanvas) hover(x, y float32) {
	if v.drag != "" {
		return
	}
	cursor := st.CursorPointer
	if !v.m.theater.Peek() && !v.m.playing.Peek() && v.size.X > 0 {
		if k, resize := v.hitItem(x, y); k >= 0 {
			cursor = widget.Pick(resize, st.CursorResizeNWSE, st.CursorMove)
		}
	}
	v.cursor.Set(cursor)
}

func (v *movieCanvas) hitItem(x, y float32) (int, bool) {
	now := v.now()
	for k := len(v.m.project.Items) - 1; k >= 0; k-- {
		item := v.m.project.Items[k]
		if !item.Active(now) {
			continue
		}
		b := v.itemBox(item, item.Position(now))
		resize := v.item.Peek() == k && widget.Inside(widget.Box(b.X+b.W-9, b.Y+b.H-9, 18, 18), x, y)
		if !resize && !widget.Inside(b, x, y) {
			continue
		}
		return k, resize
	}
	return -1, false
}

func (v *movieCanvas) pressItem(x, y float32) bool {
	now := v.now()
	k, resize := v.hitItem(x, y)
	if k < 0 {
		return false
	}
	item := v.m.project.Items[k]
	v.snapX, v.snapY = false, false
	if v.item.Peek() != k {
		v.m.pickItem(k)
	}
	if !item.To.Empty() {
		v.endKey.Set(now == item.End-1)
	}
	v.original = item.Position(now)
	v.rect = v.original
	v.anchor = v.itemPoint(item, x, y)
	v.drag = widget.Pick(resize, "item-resize", "item-move")
	return true
}

func (v *movieCanvas) moveItem(ev ui.PointerEvent) {
	k := v.item.Peek()
	if k < 0 || k >= len(v.m.project.Items) {
		v.drag = ""
		return
	}
	item := v.m.project.Items[k]
	d := v.itemPoint(item, ev.X, ev.Y).Sub(v.anchor)
	r := v.original
	// A grab between keyframes moves the entire path without jumping in time.
	both := !item.To.Empty() && v.now() > item.Start && v.now() < item.End-1
	delta := func(a image.Rectangle) image.Rectangle { return a }
	if v.drag == "item-resize" {
		r.Max.X = min(item.Space.X, max(r.Min.X+4, r.Max.X+d.X))
		r.Max.Y = min(item.Space.Y, max(r.Min.Y+4, r.Max.Y+d.Y))
		if item.Kind == "image" {
			// Keep a sticker's proportions when resizing either keyframe.
			scale := min(float32(r.Dx())/float32(v.original.Dx()), float32(r.Dy())/float32(v.original.Dy()))
			r.Max = r.Min.Add(image.Pt(max(1, widget.Round(float32(v.original.Dx())*scale)), max(1, widget.Round(float32(v.original.Dy())*scale))))
		}
		if both {
			grow := r.Max.Sub(v.original.Max)
			grow.X = min(item.Space.X-max(item.Rect.Max.X, item.To.Max.X), max(1-min(item.Rect.Dx(), item.To.Dx()), grow.X))
			grow.Y = min(item.Space.Y-max(item.Rect.Max.Y, item.To.Max.Y), max(1-min(item.Rect.Dy(), item.To.Dy()), grow.Y))
			delta = func(a image.Rectangle) image.Rectangle { a.Max = a.Max.Add(grow); return a }
			r = delta(v.original)
		}
	} else {
		bounds := r
		if both {
			bounds = item.Rect.Union(item.To)
		}
		d.X = min(item.Space.X-bounds.Max.X, max(-bounds.Min.X, d.X))
		d.Y = min(item.Space.Y-bounds.Max.Y, max(-bounds.Min.Y, d.Y))
		r = r.Add(d)
		v.snapX, v.snapY = false, false
		if v.m.strip.magnet.Peek() && ev.Mods&ui.Alt == 0 && r != v.original {
			frame := capture.Fit(v.m.project.Snapshot().Size(), v.size)
			center := func(a, b, n, pixels int) (int, bool) {
				shift := (n-(b-a))/2 - a
				if widget.Abs(shift)*pixels <= 5*n {
					return shift, true
				}
				return 0, false
			}
			var shift image.Point
			shift.X, v.snapX = center(r.Min.X, r.Max.X, item.Space.X, frame.Dx())
			shift.Y, v.snapY = center(r.Min.Y, r.Max.Y, item.Space.Y, frame.Dy())
			if !bounds.Add(d).Add(shift).In(image.Rectangle{Max: item.Space}) {
				shift = image.Point{}
				v.snapX, v.snapY = false, false
			}
			r = r.Add(shift)
		}
		delta = func(a image.Rectangle) image.Rectangle { return a.Add(r.Min.Sub(v.original.Min)) }
	}
	v.rect = r
	if ev.Kind != ui.PointerRelease {
		v.repaint()
		return
	}
	v.drag = ""
	if r == v.original {
		v.repaint()
		return
	}
	if both {
		item.Rect, item.To = delta(item.Rect), delta(item.To)
	} else if v.endKey.Peek() && !item.To.Empty() {
		item.To = r
	} else {
		item.Rect = r
	}
	v.m.updateItem(k, item)
}
