package testkit

import (
	"image"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/widget"
)

func OCRSample() *image.RGBA {
	return OCRSampleAtWidth(720)
}

func OCRSampleAtWidth(width float32) *image.RGBA {
	v := ui.NewTester(func() {
		ui.Box().Style(st.Size(st.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, widget.Soft, 0)
			p.Fill(widget.Box(42, 38, 636, 194), widget.White, 10)
			widget.Label(p, widget.Box(60, 58, 600, 42), "截图后直接复制图片里的文字", 22, widget.Ink, false)
			widget.Label(p, widget.Box(60, 108, 600, 42), "Windows 11 OCR 2026", 22, widget.Ink, false)
			widget.Label(p, widget.Box(60, 158, 600, 42), "项目编号 12345678", 22, widget.Ink, false)
		})
	}, width, 336)
	defer v.Close()
	return v.Image()
}
