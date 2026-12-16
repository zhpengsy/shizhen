package picker

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"strconv"
	"strings"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/widget"
)

var colors = []st.Color{
	st.Hex("#ff384c"), st.Hex("#ff862c"), st.Hex("#ffce32"), st.Hex("#51e7bc"),
	st.Hex("#2477ff"), st.Hex("#ad55ff"), widget.White, st.Hex("#152038"),
}

type mark struct {
	kind                               string
	from, to, shift                    image.Point
	width, font, block, number, weight int
	color                              st.Color
	text                               string
	pixels                             *brush
	rectMask                           *pixelGrid
}

func strokeSize(w int, zoom float32) (int, int) {
	return max(1, widget.Round(float32([3]int{2, 4, 7}[w])/zoom)), max(1, widget.Round(float32([3]int{17, 24, 34}[w])/zoom))
}

func (e *Editor) makeMark(pt image.Point) *mark {
	scaled := func(n int) int { return max(1, widget.Round(float32(n)/e.zoom)) }
	w := e.weight
	width, font := strokeSize(w, e.zoom)
	m := &mark{kind: e.tool, from: pt, to: pt, width: width, font: font, weight: w, color: colors[e.color]}
	switch m.kind {
	case "highlighter":
		m.width = scaled([3]int{10, 18, 28}[w])
	case "mosaic":
		m.block = max(3, scaled([3]int{8, 15, 26}[w]))
		m.width = m.block * 3
	case "number":
		m.number = 1
		for _, other := range e.marks {
			m.number = max(m.number, other.number+1)
		}
	}
	return m
}

func (e *Editor) brushTool() bool {
	return e.tool == "pen" || e.tool == "highlighter" || e.tool == "mosaic"
}

func (e *Editor) startMark(pt image.Point) *mark {
	m := e.makeMark(pt)
	if m.kind == "mosaic" && !e.maskBrush {
		if e.grid == nil || e.grid.block != m.block {
			e.grid = newPixelGrid(e.src, m.block)
		}
		m.rectMask = e.grid
	} else if e.brushTool() {
		m.pixels = &brush{tiles: make(map[image.Point]*patch)}
		if m.kind == "mosaic" {
			m.pixels.seen = make(map[image.Point]bool)
		}
		m.extend(pt, false, e.src)
	}
	return m
}

func (m *mark) extend(end image.Point, shift bool, img image.Image) {
	if m.pixels != nil {
		if end == m.to && !m.pixels.bounds.Empty() {
			return
		}
		if m.kind == "mosaic" {
			m.mosaicLine(img, m.to, end)
		} else {
			m.penLine(img.Bounds(), m.to, end)
		}
	} else if shift {
		delta := end.Sub(m.from)
		switch m.kind {
		case "box", "ellipse":
			n := max(widget.Abs(delta.X), widget.Abs(delta.Y))
			end = m.from.Add(image.Pt(widget.Pick(delta.X < 0, -n, n), widget.Pick(delta.Y < 0, -n, n)))
		case "arrow":
			d := math.Hypot(float64(delta.X), float64(delta.Y))
			a := math.Round(math.Atan2(float64(delta.Y), float64(delta.X))*4/math.Pi) * math.Pi / 4
			end = m.from.Add(image.Pt(int(math.Round(math.Cos(a)*d)), int(math.Round(math.Sin(a)*d))))
		}
	}
	m.to = end
}

// Brushes allocate only touched tiles. A frame uploads each dirty tile once,
// even when Windows delivered several pointer samples since the last frame.
const patchSize = 64

type patch struct {
	rgba    *image.RGBA
	texture *ui.Bitmap
	dirty   bool
	spare   []byte
}

type brush struct {
	tiles  map[image.Point]*patch
	seen   map[image.Point]bool
	bounds image.Rectangle
}

func (b *brush) writable(origin image.Point, size int) *image.RGBA {
	tile := b.tiles[origin]
	if tile == nil {
		tile = &patch{rgba: image.NewRGBA(image.Rect(0, 0, size, size).Add(origin))}
		b.tiles[origin] = tile
	}
	// MyGo reads the last submitted frame until the next texture update.
	if tile.texture != nil && !tile.dirty {
		if tile.spare == nil {
			tile.spare = make([]byte, len(tile.rgba.Pix))
		}
		copy(tile.spare, tile.rgba.Pix)
		tile.spare, tile.rgba.Pix = tile.rgba.Pix, tile.spare
	}
	tile.dirty = true
	return tile.rgba
}

func (b *brush) each(r image.Rectangle, paint func(*image.RGBA, image.Rectangle)) {
	if r.Empty() {
		return
	}
	b.bounds = b.bounds.Union(r)
	for y := r.Min.Y / patchSize * patchSize; y < r.Max.Y; y += patchSize {
		for x := r.Min.X / patchSize * patchSize; x < r.Max.X; x += patchSize {
			dst := b.writable(image.Pt(x, y), patchSize)
			paint(dst, r.Intersect(dst.Rect))
		}
	}
}

func (b *brush) draw(p *ui.Painter, visible image.Rectangle, scale int) {
	for _, tile := range b.tiles {
		r := tile.rgba.Rect
		r.Min, r.Max = r.Min.Mul(scale), r.Max.Mul(scale)
		if !r.Overlaps(visible) {
			continue
		}
		if tile.texture == nil || tile.dirty {
			frame := *tile.rgba
			frame.Rect = image.Rectangle{Max: frame.Rect.Size()}
			if tile.texture == nil {
				tile.texture = ui.NewBitmap(&frame)
				if scale > 1 {
					tile.texture.Pixelated()
				}
			} else {
				tile.texture.Update(&frame)
			}
		}
		tile.dirty = false
		p.Image(tile.texture, widget.Rect(r), ui.FillBox)
	}
}

func (b *brush) seal() {
	for _, tile := range b.tiles {
		tile.spare = nil
	}
}

// A mosaic stores one color per block. Leave untouched cells transparent
// and expand with nearest-neighbor sampling in both preview and export.
func (m *mark) paintCell(src image.Image, pt image.Point) {
	const cells = 16
	r := image.Rect(0, 0, m.block, m.block).Add(pt).Intersect(src.Bounds())
	m.pixels.bounds = m.pixels.bounds.Union(r)
	cell := pt.Div(m.block)
	dst := m.pixels.writable(cell.Div(cells).Mul(cells), cells)
	dst.SetRGBA(cell.X, cell.Y, average(src, r.Add(m.shift)))
}

func (m *mark) resampleMosaic(src image.Image) {
	if m.kind != "mosaic" || m.pixels == nil {
		return
	}
	cells := m.pixels.seen
	m.pixels = &brush{tiles: make(map[image.Point]*patch), seen: cells}
	for pt := range cells {
		m.paintCell(src, pt)
	}
}

func distance2(x, y, x0, y0, dx, dy, den float64) float64 {
	t := min(1., max(0., ((x-x0)*dx+(y-y0)*dy)/den))
	a, b := x-x0-t*dx, y-y0-t*dy
	return a*a + b*b
}

func (m *mark) penLine(bounds image.Rectangle, a, b image.Point) {
	delta := b.Sub(a)
	// Split long jumps so a diagonal line visits a narrow strip.
	if max(widget.Abs(delta.X), widget.Abs(delta.Y)) > 48 {
		mid := a.Add(delta.Div(2))
		m.penLine(bounds, a, mid)
		m.penLine(bounds, mid, b)
		return
	}
	dx, dy := float64(delta.X), float64(delta.Y)
	den := max(1., dx*dx+dy*dy)
	radius := float64(m.width) / 2
	c := m.color
	opacity := widget.Pick(m.kind == "highlighter", 105., 255.)
	r := image.Rect(a.X, a.Y, b.X+1, b.Y+1).Inset(-m.width/2 - 2).Intersect(bounds)
	m.pixels.each(r, func(dst *image.RGBA, clip image.Rectangle) {
		for y := clip.Min.Y; y < clip.Max.Y; y++ {
			i := dst.PixOffset(clip.Min.X, y)
			for x := clip.Min.X; x < clip.Max.X; x++ {
				d := distance2(float64(x)+.5, float64(y)+.5, float64(a.X), float64(a.Y), dx, dy, den)
				alpha := uint32(opacity*min(1., max(0., radius+.5-math.Sqrt(d))) + .5)
				pixel := dst.Pix[i : i+4 : i+4]
				// One highlighter stroke has one opacity even at crossings.
				if alpha > uint32(pixel[3]) {
					pixel[0] = uint8(uint32(c.R) * alpha / 255)
					pixel[1] = uint8(uint32(c.G) * alpha / 255)
					pixel[2] = uint8(uint32(c.B) * alpha / 255)
					pixel[3] = uint8(alpha)
				}
				i += 4
			}
		}
	})
}

func average(img image.Image, r image.Rectangle) color.RGBA {
	r = r.Intersect(img.Bounds())
	if r.Empty() {
		return color.RGBA{}
	}
	var red, green, blue, n int
	// Bound the work on a zoomed-out long picture, sampling a regular grid.
	step := max(1, min(r.Dx(), r.Dy())/8)
	if rgba, ok := img.(*image.RGBA); ok {
		for y := r.Min.Y; y < r.Max.Y; y += step {
			i := rgba.PixOffset(r.Min.X, y)
			row := rgba.Pix[i : i+4*r.Dx()]
			for x := 0; x < len(row); x += 4 * step {
				red += int(row[x])
				green += int(row[x+1])
				blue += int(row[x+2])
				n++
			}
		}
	} else {
		for y := r.Min.Y; y < r.Max.Y; y += step {
			for x := r.Min.X; x < r.Max.X; x += step {
				c := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
				red += int(c.R)
				green += int(c.G)
				blue += int(c.B)
				n++
			}
		}
	}
	return color.RGBA{R: uint8(red / n), G: uint8(green / n), B: uint8(blue / n), A: 255}
}

func (m *mark) mosaicLine(img image.Image, a, b image.Point) {
	delta := b.Sub(a)
	block := m.block
	if max(widget.Abs(delta.X), widget.Abs(delta.Y)) > block*3 {
		mid := a.Add(delta.Div(2))
		m.mosaicLine(img, a, mid)
		m.mosaicLine(img, mid, b)
		return
	}
	dx, dy := float64(delta.X), float64(delta.Y)
	den := max(1., dx*dx+dy*dy)
	radius := float64(m.width) / 2
	r := image.Rect(a.X, a.Y, b.X+1, b.Y+1).Inset(-m.width/2 - 2).Intersect(img.Bounds())
	for y := r.Min.Y / block * block; y < r.Max.Y; y += block {
		for x := r.Min.X / block * block; x < r.Max.X; x += block {
			origin := image.Pt(x, y)
			if m.pixels.seen[origin] {
				continue
			}
			d := distance2(float64(x)+float64(block)/2, float64(y)+float64(block)/2, float64(a.X), float64(a.Y), dx, dy, den)
			if d > radius*radius {
				continue
			}
			m.pixels.seen[origin] = true
			m.paintCell(img, origin)
		}
	}
}

// A rectangular mosaic uses one texel per block. The same grid is reused
// as the rectangle grows, shrinks, moves or is undone.
type pixelGrid struct {
	src   image.Image
	block int
	tiles map[image.Point]*ui.Bitmap
}

func newPixelGrid(src image.Image, n int) *pixelGrid {
	return &pixelGrid{src, n, make(map[image.Point]*ui.Bitmap)}
}

func (g *pixelGrid) draw(p *ui.Painter, r image.Rectangle) {
	n := g.block
	r = r.Intersect(g.src.Bounds())
	if r.Empty() {
		return
	}
	const cells = 32
	size := n * cells
	p.Clip(widget.Rect(r), 0, func() {
		for y := r.Min.Y / size * size; y < r.Max.Y; y += size {
			for x := r.Min.X / size * size; x < r.Max.X; x += size {
				pos := image.Pt(x, y)
				if g.tiles[pos] == nil {
					tile := image.NewRGBA(image.Rect(0, 0, cells, cells))
					for j := range cells {
						for i := range cells {
							sample := image.Rect(i*n, j*n, (i+1)*n, (j+1)*n).Add(pos)
							tile.SetRGBA(i, j, average(g.src, sample))
						}
					}
					g.tiles[pos] = ui.NewBitmap(tile).Pixelated()
				}
				p.Image(g.tiles[pos], widget.Box(float32(x), float32(y), float32(size), float32(size)), ui.FillBox)
			}
		}
	})
}

func (m *mark) bounds() image.Rectangle {
	var r image.Rectangle
	switch {
	case m.pixels != nil:
		r = m.pixels.bounds
	case m.kind == "number":
		r = image.Rect(-m.font, -m.font, m.font, m.font).Add(m.from)
	case m.kind == "text":
		lines := strings.Split(m.text, "\n")
		longest := 0
		for _, line := range lines {
			longest = max(longest, len([]rune(line)))
		}
		r = image.Rect(0, 0, max(1, longest)*m.font, len(lines)*m.font*3/2).Add(m.from)
	default:
		r = image.Rect(m.from.X, m.from.Y, m.to.X, m.to.Y)
		if m.kind == "arrow" {
			r = r.Inset(-max(10, m.width*4))
		}
	}
	return r.Add(m.shift)
}

func (m *mark) hit(pt image.Point, tol int) bool {
	r := m.bounds()
	margin := tol + m.width/2
	if !pt.In(r.Inset(-margin)) {
		return false
	}
	q := pt.Sub(m.shift)
	if m.pixels != nil {
		// Look up just the patches under the pointer, even for long strokes.
		probe := image.Rect(q.X-tol, q.Y-tol, q.X+tol+1, q.Y+tol+1).Intersect(m.pixels.bounds)
		if n := m.block; n > 0 {
			for y := probe.Min.Y / n * n; y < probe.Max.Y; y += n {
				for x := probe.Min.X / n * n; x < probe.Max.X; x += n {
					if m.pixels.seen[image.Pt(x, y)] {
						return true
					}
				}
			}
			return false
		}
		for ty := probe.Min.Y / patchSize * patchSize; ty < probe.Max.Y; ty += patchSize {
			for tx := probe.Min.X / patchSize * patchSize; tx < probe.Max.X; tx += patchSize {
				tile := m.pixels.tiles[image.Pt(tx, ty)]
				if tile == nil {
					continue
				}
				clip := probe.Intersect(tile.rgba.Rect)
				for y := clip.Min.Y; y < clip.Max.Y; y++ {
					for x := clip.Min.X; x < clip.Max.X; x++ {
						if tile.rgba.RGBAAt(x, y).A != 0 {
							return true
						}
					}
				}
			}
		}
		return false
	}
	switch m.kind {
	case "box":
		return r.Dx() <= 2*margin || r.Dy() <= 2*margin || !pt.In(r.Inset(margin))
	case "ellipse":
		x, y := float64(pt.X-r.Min.X)*2/float64(max(1, r.Dx()))-1, float64(pt.Y-r.Min.Y)*2/float64(max(1, r.Dy()))-1
		return math.Abs(math.Hypot(x, y)-1)*float64(min(r.Dx(), r.Dy())) <= float64(2*margin)
	case "arrow":
		dx, dy := float64(m.to.X-m.from.X), float64(m.to.Y-m.from.Y)
		return distance2(float64(q.X), float64(q.Y), float64(m.from.X), float64(m.from.Y), dx, dy, max(1., dx*dx+dy*dy)) <= float64(4*margin*margin)
	}
	return true
}

func (m *mark) draw(p *ui.Painter, visible image.Rectangle) {
	if !visible.Overlaps(m.bounds().Inset(-m.width - 2)) {
		return
	}
	if m.rectMask != nil {
		m.rectMask.draw(p, m.bounds().Intersect(visible))
		return
	}
	p.Transform(ui.Matrix{A: 1, D: 1, X: float32(m.shift.X), Y: float32(m.shift.Y)}, func() {
		if m.pixels != nil {
			if m.block > 0 {
				// The last block at an image edge can be only partly filled.
				p.Clip(widget.Rect(m.pixels.bounds), 0, func() {
					m.pixels.draw(p, visible.Sub(m.shift), m.block)
				})
			} else {
				m.pixels.draw(p, visible.Sub(m.shift), 1)
			}
			return
		}
		x, y := float32(m.from.X), float32(m.from.Y)
		w, font := float32(m.width), float32(m.font)
		r := widget.Rect(image.Rect(m.from.X, m.from.Y, m.to.X, m.to.Y))
		var path ui.Path
		switch m.kind {
		case "box":
			p.Border(widget.Box(r.X-w/2, r.Y-w/2, r.W+w, r.H+w), m.color, w, w/2)
		case "ellipse":
			rx, ry := r.W/2, r.H/2
			cx, cy := r.X+rx, r.Y+ry
			const k = .55228475
			path.MoveTo(cx+rx, cy).CubeTo(cx+rx, cy+k*ry, cx+k*rx, cy+ry, cx, cy+ry).
				CubeTo(cx-k*rx, cy+ry, cx-rx, cy+k*ry, cx-rx, cy).
				CubeTo(cx-rx, cy-k*ry, cx-k*rx, cy-ry, cx, cy-ry).
				CubeTo(cx+k*rx, cy-ry, cx+rx, cy-k*ry, cx+rx, cy).Close()
			p.StrokePath(&path, w, m.color)
		case "arrow":
			tx, ty := float32(m.to.X), float32(m.to.Y)
			dx, dy := tx-x, ty-y
			length := max(1, float32(math.Hypot(float64(dx), float64(dy))))
			head := min(max(w*3.5, 9), length*.52)
			u, v := dx*head/length, dy*head/length
			path.MoveTo(x, y).LineTo(tx, ty).MoveTo(tx-u-v*.54, ty-v+u*.54).LineTo(tx, ty).LineTo(tx-u+v*.54, ty-v-u*.54)
			p.StrokePath(&path, w, m.color)
		case "number":
			diameter := font * 1.45
			r = widget.Box(x-diameter/2, y-diameter/2, diameter, diameter)
			p.Fill(r, m.color, diameter/2)
			p.Border(r, widget.White, 1, diameter/2)
			widget.Label(p, r, strconv.Itoa(m.number), font*.78, widget.Pick(m.color == widget.White, widget.Navy, widget.White), true)
		case "text":
			l := p.ShapeText(m.text, st.Of(st.FontSize(font), st.FontWeight(st.Semibold)), 0)
			p.Text(l, x, y, m.color)
		}
	})
}

// Composite only touched tiles directly onto the export. This avoids an
// additional full-size transparent bitmap, especially for long screenshots.
func paintInk(out *image.RGBA, marks []*mark, area image.Rectangle) {
	for y := area.Min.Y; y < area.Max.Y; y += 1024 {
		for x := area.Min.X; x < area.Max.X; x += 2048 {
			tile := image.Rect(x, y, x+2048, y+1024).Intersect(area)
			var r image.Rectangle
			for _, m := range marks {
				part := m.bounds().Inset(-m.width - 2).Intersect(tile)
				// Text hit bounds are approximate. Keep all glyph overhangs.
				if m.kind == "text" && !part.Empty() {
					r = tile
					break
				}
				r = r.Union(part)
			}
			if r.Empty() {
				continue
			}
			layer := ui.Render(func() {
				ui.Current().Root().Style(st.Background(st.RGBA(0, 0, 0, 0)))
				ui.Box().Style(st.Size(st.Fill)).Draw(func(p *ui.Painter, _ ui.Rect) {
					p.Transform(ui.Matrix{A: 1, D: 1, X: -float32(r.Min.X), Y: -float32(r.Min.Y)}, func() {
						for _, m := range marks {
							m.draw(p, r)
						}
					})
				})
			}, r.Dx(), r.Dy(), 1)
			draw.Draw(out, r.Sub(area.Min), layer, image.Point{}, draw.Over)
		}
	}
}
