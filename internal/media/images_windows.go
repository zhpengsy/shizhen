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

// Decode just one frame, then keep only a small poster in the gallery.
func Thumbnail(ctx context.Context, path string) (image.Image, error) {
	img, err := DecodeStill(ctx, path)
	if err != nil {
		return nil, err
	}
	size := img.Bounds().Size()
	if longest := max(size.X, size.Y); longest > 480 {
		thumb := image.NewRGBA(image.Rect(0, 0, max(1, size.X*480/longest), max(1, size.Y*480/longest)))
		draw.ApproxBiLinear.Scale(thumb, thumb.Bounds(), img, img.Bounds(), draw.Src, nil)
		return thumb, nil
	}
	return img, nil
}
