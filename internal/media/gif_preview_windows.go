package media

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/draw"
	"image/gif"
	"io"
	"os"
	"time"

	"github.com/egoist/mygo/ui"
)

// MyGo copies each VideoFrame before asking for the next. Keep just the
// compositing canvas, not all the decompressed frames of a recording.
type GIFPreview struct {
	file          *os.File
	source        contextReader
	stream        *bufio.Reader
	header        []byte
	bounds        image.Rectangle
	canvas, saved *image.RGBA
	previous      image.Rectangle
	disposal      byte
	first         ui.VideoFrame
}

func OpenGIF(ctx context.Context, path string) (*GIFPreview, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	d := &GIFPreview{file: f, source: contextReader{ctx, f}}
	d.stream = bufio.NewReaderSize(d.source, 64<<10)
	if err = d.readHeader(); err == nil {
		// NewVideoPlayer asks for the first frame on the UI thread.
		d.first, err = d.Next()
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return d, nil
}

func (d *GIFPreview) readHeader() error {
	head, err := d.stream.Peek(13)
	if err != nil {
		return err
	}
	n := 13
	if flags := head[10]; flags&0x80 != 0 {
		n += 3 << ((flags & 7) + 1)
	}
	d.header = make([]byte, n, n+8)
	if _, err = io.ReadFull(d.stream, d.header); err != nil {
		return err
	}
	cfg, err := gif.DecodeConfig(bytes.NewReader(d.header))
	if err != nil || !ValidImageSize(cfg) {
		return errors.New("GIF 尺寸或格式无效")
	}
	d.bounds = image.Rect(0, 0, cfg.Width, cfg.Height)
	return nil
}

func (d *GIFPreview) Rewind() error {
	if _, err := d.file.Seek(int64(len(d.header)), io.SeekStart); err != nil {
		return err
	}
	d.stream.Reset(d.source)
	clear(d.canvas.Pix)
	d.disposal = 0
	d.saved = nil
	d.first = ui.VideoFrame{}
	return nil
}

func (d *GIFPreview) Close() error { return d.file.Close() }

// gif.Decode consumes one image. Supplying ReadByte prevents a second
// buffering layer from reading past that image into the next control block.
type gifFrameReader struct {
	prefix []byte
	stream *bufio.Reader
}

func (r *gifFrameReader) Read(p []byte) (int, error) {
	if len(r.prefix) == 0 {
		return r.stream.Read(p)
	}
	n := copy(p, r.prefix)
	r.prefix = r.prefix[n:]
	return n, nil
}

func (r *gifFrameReader) ReadByte() (byte, error) {
	if len(r.prefix) == 0 {
		return r.stream.ReadByte()
	}
	v := r.prefix[0]
	r.prefix = r.prefix[1:]
	return v, nil
}

// Retain the graphics control extension for transparency, timing and
// disposal. Skip metadata (including loop hints) without buffering it.
func (d *GIFPreview) frameHeader() ([]byte, error) {
	prefix := d.header
	for {
		next, err := d.stream.Peek(1)
		if err == io.EOF {
			return nil, io.ErrUnexpectedEOF
		}
		if err != nil {
			return nil, err
		}
		switch next[0] {
		case 0x3b:
			return nil, io.EOF
		case 0x2c:
			return prefix, nil
		case 0x21:
			d.stream.Discard(1)
			label, err := d.stream.ReadByte()
			if err != nil {
				return nil, err
			}
			if label == 0xf9 {
				prefix = append(d.header, 0x21, 0xf9, 0, 0, 0, 0, 0, 0)
				block := prefix[len(d.header)+2:]
				if _, err = io.ReadFull(d.stream, block); err != nil {
					return nil, err
				}
				if block[0] != 4 || block[5] != 0 {
					return nil, errors.New("GIF 控制块无效")
				}
				continue
			}
			for {
				size, err := d.stream.ReadByte()
				if err != nil {
					return nil, err
				}
				if size == 0 {
					break
				}
				if _, err = d.stream.Discard(int(size)); err != nil {
					return nil, err
				}
			}
		default:
			return nil, errors.New("GIF 帧无效")
		}
	}
}

func (d *GIFPreview) Next() (ui.VideoFrame, error) {
	if err := d.source.ctx.Err(); err != nil {
		return ui.VideoFrame{}, err
	}
	if d.first.Image != nil {
		first := d.first
		d.first = ui.VideoFrame{}
		return first, nil
	}
	prefix, err := d.frameHeader()
	if err != nil {
		return ui.VideoFrame{}, err
	}
	img, err := gif.Decode(&gifFrameReader{prefix, d.stream})
	if err != nil {
		return ui.VideoFrame{}, err
	}
	// Allocate the logical screen only after a real frame decoded.
	if d.canvas == nil {
		d.canvas = image.NewRGBA(d.bounds)
	}
	switch d.disposal {
	case gif.DisposalBackground:
		draw.Draw(d.canvas, d.previous, image.Transparent, image.Point{}, draw.Src)
	case gif.DisposalPrevious:
		draw.Draw(d.canvas, d.previous, d.saved, image.Point{}, draw.Src)
	}
	d.previous = img.Bounds()
	d.disposal = 0
	var delay uint16
	if ctrl := prefix[len(d.header):]; len(ctrl) != 0 {
		d.disposal = (ctrl[3] >> 2) & 7
		delay = binary.LittleEndian.Uint16(ctrl[4:6])
	}
	if d.disposal == gif.DisposalPrevious {
		d.saved = CopyCrop(d.canvas, d.previous)
	} else {
		d.saved = nil
	}
	draw.Draw(d.canvas, d.previous, img, d.previous.Min, draw.Over)
	if delay < 2 {
		delay = 10
	}
	return ui.VideoFrame{Image: d.canvas, Duration: time.Duration(delay) * 10 * time.Millisecond}, nil
}
