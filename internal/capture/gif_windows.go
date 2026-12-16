package capture

import (
	"bufio"
	"bytes"
	"compress/lzw"
	"encoding/binary"
	"image"
	"io"
	"math/bits"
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

// Desktops have long runs of a single background color. Pack eight
// indices at once for those runs, with no extra copy of the BGRA screen.
func (g *gifSink) indexPixels(dst, src []byte) {
	const repeat = 0x0101010101010101
	for len(dst) >= 8 {
		p := src[:32]
		a, b := binary.LittleEndian.Uint64(p), binary.LittleEndian.Uint64(p[8:])
		c, d := binary.LittleEndian.Uint64(p[16:]), binary.LittleEndian.Uint64(p[24:])
		if a == b && a == c && a == d && uint32(a) == uint32(a>>32) {
			v := g.lookup[gifColor(p[0], p[1], p[2])]
			binary.LittleEndian.PutUint64(dst, uint64(v)*repeat)
		} else {
			for j := range 8 {
				dst[j] = g.lookup[gifColor(p[4*j], p[4*j+1], p[4*j+2])]
			}
		}
		dst, src = dst[8:], src[32:]
	}
	for i := range dst {
		dst[i] = g.lookup[gifColor(src[4*i], src[4*i+1], src[4*i+2])]
	}
}

// Encode only the changed span of each row. Regions between changed rows
// must remain transparent, including the blank space between two cursors.
func gifDelta(row, prev []byte) (int, int) {
	left, right := len(row), 0
	x := 0
	for ; x+8 <= len(row); x += 8 {
		cur := binary.LittleEndian.Uint64(row[x:])
		diff := cur ^ binary.LittleEndian.Uint64(prev[x:])
		if diff == 0 {
			binary.LittleEndian.PutUint64(row[x:], ^uint64(0))
			continue
		}
		// Test eight bytes independently. Adding 127 to each low seven
		// bits sets that byte's high bit iff any of those bits were set.
		// Include the original high bits and expand zero bytes to 0xff.
		const low = 0x7f7f7f7f7f7f7f7f
		same := ^((diff&low + low) | diff | low)
		binary.LittleEndian.PutUint64(prev[x:], cur)
		binary.LittleEndian.PutUint64(row[x:], cur|(same>>7)*255)
		left = min(left, x+bits.TrailingZeros64(diff)/8)
		right = x + 8 - bits.LeadingZeros64(diff)/8
	}
	for ; x < len(row); x++ {
		if row[x] == prev[x] {
			row[x] = 255
		} else {
			prev[x] = row[x]
			left, right = min(left, x), x+1
		}
	}
	return left, right
}

func (g *gifSink) frame(pixels []byte, stamp, _ int64) error {
	first := g.bounds.Empty()
	if first {
		g.header(pixels)
	}
	w, h := g.size.X, g.size.Y
	left, top, right, bottom := 0, 0, w, h
	g.indexPixels(g.delta, pixels)
	if first {
		copy(g.previous, g.delta)
	} else {
		left, top, right, bottom = w, h, 0, 0
		for y := range h {
			start, end := gifDelta(g.delta[y*w:(y+1)*w], g.previous[y*w:(y+1)*w])
			if end > 0 {
				left, right = min(left, start), max(right, end)
				top, bottom = min(top, y), y+1
			}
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
