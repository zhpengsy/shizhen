package media

import (
	"context"
	"errors"
	"image"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"

	"golang.org/x/image/draw"
)

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

func ValidImageSize(cfg image.Config) bool {
	return cfg.Width > 0 && cfg.Height > 0 && cfg.Width <= 32768 && cfg.Height <= 32768 && cfg.Width*cfg.Height <= 100_000_000
}

func ReadFirstFrame(path string) (image.Image, error) {
	return DecodeStill(context.Background(), path)
}

func DecodeStill(ctx context.Context, path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	reader := contextReader{ctx, f}
	meta, _, err := image.DecodeConfig(reader)
	if err != nil || !ValidImageSize(meta) {
		return nil, errors.New("图片尺寸或格式无效")
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	img, _, err := image.Decode(reader)
	return img, err
}

func EncodeImage(w io.Writer, img image.Image, format string) error {
	if format == "jpg" {
		return jpeg.Encode(w, img, &jpeg.Options{Quality: 94})
	}
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	return enc.Encode(w, img)
}

func IsLongImage(size image.Point) bool { return size.Y > 640 && size.Y > size.X*3/2 }

// Overview is for fit-to-window only. Build it beside the decoder so
// fitting a 100 MP capture never builds a mipmap chain for every strip
// on the UI thread. Ordinary screenshots need no extra image.
func Overview(src *image.RGBA) *image.RGBA {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	if w*h <= 8<<20 && max(w, h) <= 8192 {
		return nil
	}
	for w*h > 1<<20 || max(w, h) > 4096 {
		w, h = (w+1)/2, (h+1)/2
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.ApproxBiLinear.Scale(dst, dst.Rect, src, src.Rect, draw.Src, nil)
	return dst
}

// Decode just one frame, then keep only a small poster in the gallery.
func Thumbnail(ctx context.Context, path string) (image.Image, error) {
	img, err := DecodeStill(ctx, path)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	size := img.Bounds().Size()
	if IsLongImage(size) && IsScreenshot(path) {
		// Show the top of a long capture instead of stretching a few pixels
		// from the middle. Always allocate a detached thumbnail: a sub-image
		// alone would keep the entire document alive.
		src := img.Bounds()
		src.Max.Y = src.Min.Y + max(1, size.X*9/16)
		w := min(320, size.X)
		thumb := image.NewRGBA(image.Rect(0, 0, w, max(1, w*9/16)))
		draw.ApproxBiLinear.Scale(thumb, thumb.Bounds(), img, src, draw.Src, nil)
		return thumb, nil
	}
	if longest := max(size.X, size.Y); longest > 480 {
		thumb := image.NewRGBA(image.Rect(0, 0, max(1, size.X*480/longest), max(1, size.Y*480/longest)))
		draw.ApproxBiLinear.Scale(thumb, thumb.Bounds(), img, img.Bounds(), draw.Src, nil)
		return thumb, nil
	}
	return img, nil
}
