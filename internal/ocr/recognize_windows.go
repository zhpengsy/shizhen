// Package ocr exchanges grayscale selections with the recognition worker and displays selectable text.
package ocr

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image"
	"image/draw"
	"io"
	"strings"
	"time"

	"jietuluping/internal/capture"
	"jietuluping/internal/media"
	"jietuluping/internal/worker"
)

const ocrTimeout = 30 * time.Second

type ocrReply struct {
	Text  string
	Error string
}

// Only the selected area crosses the pipe. A screen crop generally shares
// the stride and backing array of the entire virtual desktop.
func ocrGray(src image.Image) *image.Gray {
	r := src.Bounds()
	dst := image.NewGray(image.Rectangle{Max: r.Size()})
	img, ok := src.(*image.RGBA)
	if !ok {
		draw.Draw(dst, dst.Rect, src, r.Min, draw.Src)
		return dst
	}
	for y := 0; y < r.Dy(); y++ {
		line := img.Pix[y*img.Stride : y*img.Stride+r.Dx()*4]
		row := dst.Pix[y*dst.Stride : (y+1)*dst.Stride]
		for x := range row {
			c := line[4*x : 4*x+4]
			// The screenshot and preview use premultiplied RGBA on white.
			row[x] = uint8((19595*int(c[0])+38470*int(c[1])+7471*int(c[2])+32768)>>16) + (255 - c[3])
		}
	}
	return dst
}

// Recognize in a short-lived instance of the portable executable. WinRT
// language resources are unloaded on exit, even in software rendering mode.
func Extract(ctx context.Context, src image.Image) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	size := src.Bounds().Size()
	if !media.ValidImageSize(image.Config{Width: size.X, Height: size.Y}) {
		return "", errors.New("文字识别区域尺寸无效")
	}
	ctx, cancel := context.WithTimeout(ctx, ocrTimeout)
	defer cancel()
	cmd, err := worker.Command(ctx, worker.OCR)
	if err != nil {
		return "", err
	}
	img := ocrGray(src)
	var header [8]byte
	binary.LittleEndian.PutUint32(header[:4], uint32(size.X))
	binary.LittleEndian.PutUint32(header[4:], uint32(size.Y))
	cmd.Stdin = io.MultiReader(bytes.NewReader(header[:]), bytes.NewReader(img.Pix))
	data, err := cmd.Output()
	if ctx.Err() == context.DeadlineExceeded {
		return "", errors.New("识别超时，请缩小选区后重试")
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	var reply ocrReply
	if err != nil || json.Unmarshal(data, &reply) != nil {
		return "", errors.New("无法运行文字识别，请重试")
	}
	if reply.Error != "" {
		return "", errors.New(reply.Error)
	}
	if strings.TrimSpace(reply.Text) == "" {
		return "", errors.New("未识别到文字，请重新框选")
	}
	return reply.Text, nil
}

func ReadRequest(r io.Reader) ocrReply {
	var size [2]uint32
	if binary.Read(r, binary.LittleEndian, &size) != nil ||
		!media.ValidImageSize(image.Config{Width: int(size[0]), Height: int(size[1])}) {
		return ocrReply{Error: "文字识别区域尺寸无效"}
	}
	img := image.NewGray(image.Rect(0, 0, int(size[0]), int(size[1])))
	if _, err := io.ReadFull(r, img.Pix); err != nil {
		return ocrReply{Error: "识别图片不完整，请重试"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), ocrTimeout)
	defer cancel()
	text, err := capture.RecognizeText(ctx, img)
	if err != nil {
		return ocrReply{Error: err.Error()}
	}
	return ocrReply{Text: text}
}
