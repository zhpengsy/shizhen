package capture

import (
	"bufio"
	"bytes"
	"compress/lzw"
	"image"
	"io"
	"slices"
)

// gifSink keeps two index buffers and one compressed frame, independent of
// recording length. The next visible change determines the previous delay.
type gifSink struct {
	out      *bufio.Writer
	size     image.Point
	lookup   [1 << 15]byte
	previous []byte
	delta    []byte
	bounds   image.Rectangle
	since    int64 // hundredths of a second
	data     bytes.Buffer
	encoder  lzw.Writer
}

func newGIFSink(w io.Writer, size image.Point) *gifSink {
	n := size.X * size.Y
	return &gifSink{out: bufio.NewWriterSize(w, 64<<10), size: size, previous: make([]byte, n), delta: make([]byte, n)}
}

// The fourth byte of a desktop DIB is unused. Quantize each RGB channel
// to five bits so the per-pixel work during recording is a single lookup.
func gifColor(b, g, r byte) int {
	return int(r>>3)<<10 | int(g>>3)<<5 | int(b>>3)
}

func gifRGB(key int) (int, int, int) {
	return (key >> 10) * 255 / 31, (key >> 5 & 31) * 255 / 31, (key & 31) * 255 / 31
}

func (g *gifSink) header(pixels []byte) {
	// Keep the palette stable across frames. Reserve a color cube for new
	// content, gray levels for text and the remaining slots for this desktop.
	var table [256][3]byte
	n := 0
	add := func(r, green, b int) {
		table[n] = [3]byte{byte(r), byte(green), byte(b)}
		n++
	}
	for r := range 5 {
		for green := range 5 {
			for b := range 5 {
				add(r*255/4, green*255/4, b*255/4)
			}
		}
	}
	for i := range 32 {
		v := i * 255 / 31
		add(v, v, v)
	}
	var freq [1 << 15]int
	var keys []int
	step := 4 * max(1, len(g.previous)/65536)
	for i := 0; i < len(pixels); i += step {
		key := gifColor(pixels[i], pixels[i+1], pixels[i+2])
		if freq[key] == 0 {
			keys = append(keys, key)
		}
		freq[key]++
	}
	slices.SortFunc(keys, func(a, b int) int { return freq[b] - freq[a] })
	for _, key := range keys {
		if n == 255 { // Index 255 is transparent in delta frames.
			break
		}
		r, green, b := gifRGB(key)
		if r != green || green != b {
			add(r, green, b)
		}
	}
	for key := range g.lookup {
		r, green, b := gifRGB(key)
		best := 1 << 30
		for i, c := range table[:n] {
			dr, dg, db := r-int(c[0]), green-int(c[1]), b-int(c[2])
			if dist := 2*dr*dr + 3*dg*dg + db*db; dist < best {
				best, g.lookup[key] = dist, byte(i)
			}
		}
	}

	w, h := g.size.X, g.size.Y
	g.out.WriteString("GIF89a")
	g.out.Write([]byte{byte(w), byte(w >> 8), byte(h), byte(h >> 8), 0xf7, 0, 0})
	for _, c := range table {
		g.out.Write(c[:])
	}
	g.out.WriteString("\x21\xff\x0bNETSCAPE2.0\x03\x01\x00\x00\x00") // Loop indefinitely.
}

func (g *gifSink) frame(pixels []byte, stamp, _ int64) error {
	first := g.bounds.Empty()
	if first {
		g.header(pixels)
	}
	w, h := g.size.X, g.size.Y
	left, top, right, bottom := w, h, 0, 0
	for y := range h {
		start, end := w, 0
		for x := range w {
			i := y*w + x
			p := i * 4
			v := g.lookup[gifColor(pixels[p], pixels[p+1], pixels[p+2])]
			if !first && g.previous[i] == v {
				g.delta[i] = 255
				continue
			}
			g.previous[i], g.delta[i] = v, v
			start, end = min(start, x), x+1
		}
		if end > 0 {
			left, right = min(left, start), max(right, end)
			top, bottom = min(top, y), y+1
		}
	}
	if right == 0 {
		return nil // Hold the current image while the desktop is still.
	}
	if !first {
		if err := g.emit(stamp); err != nil {
			return err
		}
	}
	g.bounds = image.Rect(left, top, right, bottom)
	g.data.Reset()
	g.encoder.Reset(&g.data, lzw.LSB, 8)
	for y := top; y < bottom; y++ {
		if _, err := g.encoder.Write(g.delta[y*w+left : y*w+right]); err != nil {
			return err
		}
	}
	return g.encoder.Close()
}

// Use absolute timestamps so 15 FPS alternates between 6 and 7 centiseconds
// without accumulating rounding errors. Long static holds may need repeats.
func (g *gifSink) emit(stamp int64) error {
	const unit = ticksPerSecond / 100
	end := max(g.since+2, (stamp+unit/2)/unit)
	r := g.bounds
	x, y, w, h := r.Min.X, r.Min.Y, r.Dx(), r.Dy()
	for g.since < end {
		delay := min(end-g.since, 65535)
		// Disposal 1 retains the previous canvas under transparent pixels.
		g.out.Write([]byte{0x21, 0xf9, 4, 5, byte(delay), byte(delay >> 8), 255, 0})
		g.out.Write([]byte{0x2c, byte(x), byte(x >> 8), byte(y), byte(y >> 8),
			byte(w), byte(w >> 8), byte(h), byte(h >> 8), 0, 8})
		for data := g.data.Bytes(); len(data) > 0; {
			n := min(len(data), 255)
			g.out.WriteByte(byte(n))
			g.out.Write(data[:n])
			data = data[n:]
		}
		g.out.WriteByte(0)
		g.since += delay
	}
	return g.out.Flush()
}

func (g *gifSink) finish(stamp int64) error {
	if err := g.emit(stamp); err != nil {
		return err
	}
	g.out.WriteByte(0x3b)
	return g.out.Flush()
}
