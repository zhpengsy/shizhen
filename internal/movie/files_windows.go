package movie

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/gif"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
	"golang.org/x/image/draw"

	"jietuluping/internal/capture"
	edit "jietuluping/internal/editor"
	"jietuluping/internal/media"
	"jietuluping/internal/widget"
)

func readClip(path string) (edit.Clip, error) {
	if !filepath.IsAbs(path) || !strings.EqualFold(filepath.Ext(path), ".mp4") {
		return edit.Clip{}, errors.New("请选择 MP4 视频")
	}
	r, err := video.NewReader(path, video.ReaderOptions{})
	if err != nil {
		return edit.Clip{}, fmt.Errorf("无法读取 %s，请检查视频格式和文件位置", filepath.Base(path))
	}
	defer r.Close()
	w, h := r.Size()
	fps := r.FrameRate()
	if fps <= 0 {
		fps = 30
	}
	c := edit.Clip{Path: path, Width: w, Height: h, FPS: fps, Duration: r.Duration(), Out: r.Duration(), Volume: 100}
	if !c.Valid() {
		return edit.Clip{}, errors.New("无法读取视频时长或尺寸")
	}
	return c, nil
}

// Call from a worker. MyGo's text layout shares the native UI thread.
func rasterLayer(l edit.Layer, size image.Point) (*image.RGBA, error) {
	if l.Kind == "image" {
		src, err := media.ReadFirstFrame(l.Value)
		if err != nil {
			return nil, err
		}
		dst := image.NewRGBA(image.Rectangle{Max: size})
		draw.CatmullRom.Scale(dst, capture.Fit(src.Bounds().Size(), size), src, src.Bounds(), draw.Src, nil)
		return dst, nil
	}
	var dst *image.RGBA
	mygo.RunOnMain(func() { dst = renderTitle(l, size) })
	return dst, nil
}

func renderCaption(text string, size image.Point) *image.RGBA {
	return renderTitle(edit.Layer{Value: text}, size)
}

func renderTitle(l edit.Layer, size image.Point) *image.RGBA {
	return ui.Render(func() {
		ui.Current().Root().Style(st.Background(st.RGBA(0, 0, 0, 0)))
		ui.Box().Style(st.Size(st.Fill)).Draw(func(p *ui.Painter, r ui.Rect) { drawTitle(p, r, l) })
	}, size.X, size.Y, 1)
}

func drawTitle(p *ui.Painter, r ui.Rect, l edit.Layer) {

	if !l.Plain {
		p.Fill(r, st.RGBA(9, 13, 22, .74), min(r.H/7, 10))
	}
	font := min(r.H*.63, r.W*.9/max(1, float32(len([]rune(l.Value)))))
	shape := p.ShapeText(l.Value, st.Of(st.Font(l.Font), st.SingleLine(true), st.FontSize(max(1, font)), st.FontWeight(st.Semibold)), r.W)
	x, y := r.X+(r.W-shape.Width)/2, r.Y+(r.H-shape.Height)/2
	if l.Outline {
		w := max(1, font/20)
		for _, d := range []image.Point{{-1, -1}, {0, -1}, {1, -1}, {1, 0}, {1, 1}, {0, 1}, {-1, 1}, {-1, 0}} {
			p.Text(shape, x+w*float32(d.X), y+w*float32(d.Y), st.Hex("#0b1019"))
		}
	}
	col := widget.White
	if l.Color != "" {
		col = st.Hex(l.Color)
	}
	p.Text(shape, x, y, col)
}

// Keep incomplete renders out of the gallery. publish never replaces a file.
func exportMovie(ctx context.Context, folder string, project edit.Project, opts capture.RenderOptions) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := os.MkdirAll(folder, 0755); err != nil {
		return "", err
	}
	ext := widget.Pick(opts.GIF, "gif", "mp4")
	f, err := os.CreateTemp(folder, ".shizhen-edit-*."+ext)
	if err != nil {
		return "", err
	}
	path := f.Name()
	defer os.Remove(path)
	if err = f.Close(); err != nil {
		return "", err
	}
	if err = capture.RenderProject(ctx, project, path, opts); err != nil {
		return "", err
	}
	if opts.GIF {
		check, err := os.Open(path)
		if err != nil {
			return "", err
		}
		_, err = gif.DecodeConfig(check)
		check.Close()
		if err != nil {
			return "", err
		}
	} else {
		out, err := readClip(path)
		if err != nil {
			return "", err
		}
		if diff := out.Duration - opts.Duration(project.Clips.Duration()); diff > time.Second || diff < -time.Second {
			return "", errors.New("导出文件时长异常，请检查原视频")
		}
	}
	if err = ctx.Err(); err != nil {
		return "", err
	}
	name, err := media.Publish(path, ext)
	if err != nil {
		return "", err
	}
	return filepath.Join(folder, name), nil
}
