package capture

import (
	"errors"
	"image"
	"image/color"
	"image/draw"
	"math"
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	scaler "golang.org/x/image/draw"
	"jietuluping/internal/editor"
)

// Rasterize prepares one static title or sticker, outside the per-frame loop.
type Rasterize func(editor.Layer, image.Point) (*image.RGBA, error)

type visual struct {
	rect   image.Rectangle
	pixels *image.RGBA // nil for a mosaic, which samples the current frame
}

// Compositor projects source pixels and annotations through the same crop.
// It owns assets for one clip and never retains video frames.
type Compositor struct {
	clip     editor.Clip
	size     image.Point
	dst      image.Rectangle
	xmap     []int
	srcWidth int
	layers   []visual
	raster   Rasterize
	active   map[editor.Item]*image.RGBA
}

// Fit centers the entire picture without changing its aspect ratio.
func Fit(src, canvas image.Point) image.Rectangle {
	scale := min(float64(canvas.X)/float64(src.X), float64(canvas.Y)/float64(src.Y))
	w, h := max(1, int(math.Round(float64(src.X)*scale))), max(1, int(math.Round(float64(src.Y)*scale)))
	return image.Rect(0, 0, w, h).Add(image.Pt((canvas.X-w)/2, (canvas.Y-h)/2))
}

func NewCompositor(c editor.Clip, size image.Point, raster Rasterize) (*Compositor, error) {
	if !c.Valid() || size.X < 1 || size.Y < 1 || size.X > 16384 || size.Y > 16384 || size.X*size.Y > 40_000_000 {
		return nil, errors.New("画面尺寸无效或过大")
	}
	src := c.View()
	dst := Fit(src.Size(), size)
	p := &Compositor{clip: c, size: size, dst: dst, xmap: make([]int, dst.Dx()), raster: raster}
	remaining := 32_000_000
	for _, l := range c.Layers() {
		if !l.Rect.Overlaps(src) {
			continue
		}
		// Round outwards to keep the entire selected mosaic covered.
		r := l.Rect.Sub(src.Min)
		sx, sy := float64(dst.Dx())/float64(src.Dx()), float64(dst.Dy())/float64(src.Dy())
		r = image.Rect(int(math.Floor(float64(r.Min.X)*sx)), int(math.Floor(float64(r.Min.Y)*sy)),
			int(math.Ceil(float64(r.Max.X)*sx)), int(math.Ceil(float64(r.Max.Y)*sy))).Add(dst.Min)
		v := visual{rect: r.Intersect(dst)}
		if l.Kind != "mosaic" {
			if raster == nil || r.Dx() > 16384 || r.Dy() > 16384 || r.Dx()*r.Dy() > remaining {
				return nil, errors.New("叠加图片过大，请缩小或移除部分图片")
			}
			remaining -= r.Dx() * r.Dy()
			img, err := raster(l, r.Size())
			if err != nil {
				return nil, err
			}
			if img == nil || img.Rect.Size() != r.Size() {
				return nil, errors.New("无法生成画面叠加层")
			}
			img.Rect = r
			v.pixels = img
		}
		p.layers = append(p.layers, v)
	}
	return p, nil
}

// VideoReader supplies NV12 on Windows. Sample at pixel centers, selecting
// the correct range and YUV matrix for both SD imports and HD recordings.
func (p *Compositor) Paint(out *image.RGBA, frame *ui.YUVImage) error {
	if frame == nil || frame.Format != ui.NV12 || frame.Width <= 0 || frame.Height <= 0 || out.Rect != (image.Rectangle{Max: p.size}) {
		return errors.New("无法解码视频画面")
	}
	c, dst := p.clip, p.dst
	src := c.View()
	if dst != out.Rect {
		draw.Draw(out, out.Rect, image.Black, image.Point{}, draw.Src)
	}
	if p.srcWidth != frame.Width {
		p.srcWidth = frame.Width
		for x := range p.xmap {
			p.xmap[x] = (src.Min.X*2*dst.Dx() + (2*x+1)*src.Dx()) * frame.Width / (2 * dst.Dx() * c.Width)
		}
	}
	yoff, ys, rv, gu, gv, bu := 16, 298, 409, 100, 208, 516
	switch frame.Matrix {
	case ui.BT709:
		rv, gu, gv, bu = 459, 55, 136, 541
	case ui.BT2020:
		rv, gu, gv, bu = 430, 48, 167, 548
	}
	if frame.FullRange {
		yoff, ys = 0, 256
		rv, gu, gv, bu = rv*224/255, gu*224/255, gv*224/255, bu*224/255
	}
	// Each worker reads the same immutable YUV planes and writes a disjoint
	// band of rows. Leave thumbnails, small crops and low-core PCs serial.
	workers := min(8, runtime.GOMAXPROCS(0), max(1, dst.Dx()*dst.Dy()/(180*1024)))
	paintRows := func(begin, end int) {
		for y := begin; y < end; y++ {
			sy := (src.Min.Y*2*dst.Dy() + (2*y+1)*src.Dy()) * frame.Height / (2 * dst.Dy() * c.Height)
			luma, chroma := frame.Planes[0][sy*frame.Strides[0]:], frame.Planes[1][(sy/2)*frame.Strides[1]:]
			row := out.Pix[(y+dst.Min.Y)*out.Stride+dst.Min.X*4:]
			for x, sx := range p.xmap {
				l := (int(luma[sx])-yoff)*ys + 128
				u, v := int(chroma[sx&^1])-128, int(chroma[sx|1])-128
				i := x * 4
				row[i+3] = 255
				row[i] = byte(max(0, min(255, (l+rv*v)>>8)))
				row[i+1] = byte(max(0, min(255, (l-gu*u-gv*v)>>8)))
				row[i+2] = byte(max(0, min(255, (l+bu*u)>>8)))
			}
		}
	}
	if workers == 1 {
		paintRows(0, dst.Dy())
	} else {
		var wg sync.WaitGroup
		for n := 1; n < workers; n++ {
			wg.Go(func() { paintRows(dst.Dy()*n/workers, dst.Dy()*(n+1)/workers) })
		}
		paintRows(0, dst.Dy()/workers)
		wg.Wait()
	}
	for _, layer := range p.layers {
		if layer.pixels != nil {
			draw.Draw(out, layer.rect, layer.pixels, layer.rect.Min, draw.Over)
		} else {
			block := max(4, int(math.Round(float64(dst.Dx())*max(12, float64(c.Width)/85)/float64(src.Dx()))))
			pixelate(out, layer.rect, block)
		}
	}
	return nil
}

// A frame's local clip time and absolute project time may differ.
type Scene struct {
	Local, At time.Duration
	Items     []editor.Item
}

// PaintAt is shared by the preview and both output formats. Project overlays
// are drawn after the cut so a caption may span a fade and a change of source.
func (p *Compositor) PaintAt(out *image.RGBA, frame *ui.YUVImage, scene Scene) error {
	local, at := scene.Local, scene.At
	if err := p.Paint(out, frame); err != nil {
		return err
	}
	if gain := p.clip.Fade(local); gain < 1 {
		k := int(math.Round(gain * 256))
		for i := 0; i < len(out.Pix); i += 4 {
			for j := 0; j < 3; j++ {
				out.Pix[i+j] = byte(int(out.Pix[i+j]) * k >> 8)
			}
		}
	}
	for item := range p.active {
		if !item.Active(at) {
			delete(p.active, item)
		}
	}
	remaining := 32_000_000
	for _, item := range scene.Items {
		if !item.Active(at) {
			continue
		}
		pos := item.Position(at)
		r := projectRect(pos, item.Space, p.size)
		img := p.active[item]
		if img == nil {
			// Scale from the largest endpoint; never rasterize text per frame.
			size := projectRect(item.Rect, item.Space, p.size).Size()
			if !item.To.Empty() {
				end := projectRect(item.To, item.Space, p.size).Size()
				size.X, size.Y = max(size.X, end.X), max(size.Y, end.Y)
			}
			if p.raster == nil || size.X*size.Y > remaining {
				return errors.New("同时显示的字幕或图片过大")
			}
			var err error
			img, err = p.raster(item.Layer, size)
			if err != nil {
				return err
			}
			if img == nil || img.Rect.Size() != size {
				return errors.New("无法绘制字幕或图片")
			}
			if p.active == nil {
				p.active = make(map[editor.Item]*image.RGBA)
			}
			p.active[item] = img
		}
		remaining -= img.Rect.Dx() * img.Rect.Dy()
		if remaining < 0 {
			return errors.New("同时显示的字幕或图片过大")
		}
		if r.Size() == img.Rect.Size() {
			draw.Draw(out, r, img, img.Rect.Min, draw.Over)
		} else {
			scaler.ApproxBiLinear.Scale(out, r, img, img.Rect, draw.Over, nil)
		}
	}
	return nil
}
func projectRect(r image.Rectangle, space, size image.Point) image.Rectangle {
	scale := func(v, n, d int) int { return (v*n + d/2) / d }
	x, y := min(size.X-1, scale(r.Min.X, size.X, space.X)), min(size.Y-1, scale(r.Min.Y, size.Y, space.Y))
	return image.Rect(x, y, max(x+1, scale(r.Max.X, size.X, space.X)), max(y+1, scale(r.Max.Y, size.Y, space.Y)))
}

func pixelate(img *image.RGBA, r image.Rectangle, step int) {
	for y := r.Min.Y; y < r.Max.Y; y += step {
		for x := r.Min.X; x < r.Max.X; x += step {
			tile := image.Rect(x, y, min(x+step, r.Max.X), min(y+step, r.Max.Y))
			var red, green, blue int
			for yy := y; yy < tile.Max.Y; yy++ {
				row := img.Pix[yy*img.Stride:]
				for xx := x; xx < tile.Max.X; xx++ {
					i := xx * 4
					red += int(row[i])
					green += int(row[i+1])
					blue += int(row[i+2])
				}
			}
			n := tile.Dx() * tile.Dy()
			col := color.RGBA{byte(red / n), byte(green / n), byte(blue / n), 255}
			draw.Draw(img, tile, image.NewUniform(col), image.Point{}, draw.Src)
		}
	}
}
