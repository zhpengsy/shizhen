package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func ocrSample() *image.RGBA {
	return ocrSampleAtWidth(720)
}

func ocrSampleAtWidth(width float32) *image.RGBA {
	v := ui.NewTester(func() {
		ui.Box().Style(st.Size(st.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, soft, 0)
			p.Fill(box(42, 38, 636, 194), white, 10)
			label(p, box(60, 58, 600, 42), "截图后直接复制图片里的文字", 22, ink, false)
			label(p, box(60, 108, 600, 42), "Windows 11 OCR 2026", 22, ink, false)
			label(p, box(60, 158, 600, 42), "项目编号 12345678", 22, ink, false)
		})
	}, width, 336)
	defer v.Close()
	return v.Image()
}

func TestOCRUI(t *testing.T) {
	src := ocrSample()
	for _, action := range []string{"button", "shortcut", "copy"} {
		var c Choice
		var canceled bool
		e := newEditor(ToolState{Kind: "shot", Picker: 11}, src, func(in Choice) error { c = in; return nil }, func() { canceled = true })
		v := ui.NewTester(e.view, 720, 336)
		v.Key(ui.Ctrl|ui.Shift, ui.KeyC)
		if c.Action != "" {
			t.Fatal("OCR before selection")
		}
		v.Drag(pointF(61, 51), pointF(659, 214))
		switch action {
		case "button":
			for _, target := range e.targets {
				if target.key == "ocr" {
					v.MoveTo(pointF(target.rect.X+12, target.rect.Y+12))
					snapshotTest(t, "ocr", v.Image())
					break
				}
			}
			button(t, v, e, "ocr")
		case "shortcut":
			v.Key(0, ui.KeyP)
			v.Drag(pointF(200, 106), pointF(495, 106))
			v.Key(ui.Ctrl|ui.Shift, ui.KeyC)
			if c.Edited == nil || c.Edited.RGBAAt(239, 55) == src.RGBAAt(300, 106) {
				t.Fatal("OCR missed visible annotations")
			}
		case "copy":
			v.Key(ui.Ctrl, ui.KeyC)
		}
		if c.Action != pick(action == "copy", "copy", "ocr") || c.W != 598 || c.H != 163 {
			t.Fatal("incorrect selection action", action, c)
		}
		if action == "button" {
			v.Key(0, ui.KeyEscape)
			if !canceled {
				t.Fatal("cannot cancel OCR")
			}
		}
		v.Close()
	}
	if _, err := (Choice{Action: "ocr", W: 60, H: 80}).validate("video", src.Rect.Size()); err == nil {
		t.Fatal("recording accepted OCR")
	}
}

func TestOCRInput(t *testing.T) {
	src := pattern(528, 193)
	r := image.Rect(133, 27, 457, 176)
	gray := ocrGray(src.SubImage(r))
	if gray.Rect.Size() != r.Size() || len(gray.Pix) != r.Dx()*r.Dy() {
		t.Fatal("unexpected image dimensions")
	}
	for _, pt := range []image.Point{r.Min, r.Max.Sub(image.Pt(1, 1)), image.Pt(220, 105)} {
		rel := pt.Sub(r.Min)
		if gray.GrayAt(rel.X, rel.Y) != color.GrayModel.Convert(src.At(pt.X, pt.Y)) {
			t.Fatal("incorrect selection origin", pt)
		}
	}
	for _, data := range [][]byte{nil, {255, 255, 255, 255, 8, 0, 0, 0}, {20, 0, 0, 0, 20, 0, 0, 0, 0}} {
		if r := readOCRRequest(bytes.NewReader(data)); r.Error == "" || r.Text != "" {
			t.Fatal("invalid OCR input accepted")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := extractText(ctx, src); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

// Exercise the real child process and OCR language pack with a synthetic
// image. Dismiss the first result, reopen, and copy only the second line.
func TestNativeOCR(t *testing.T) {
	if testStudio == nil || os.Getenv("SHIZHEN_OCR_TEST") != "1" {
		t.Skip("requires Windows Chinese OCR")
	}
	var v *ui.Tester
	var e *editor
	j := newJob("shot", "", testConfig(t.TempDir()), mygo.Point{})
	defer j.stop()
	s := &Studio{job: j}
	mygo.RunOnMain(func() {
		src := ocrSample()
		j.picker, j.size = 1, src.Rect.Size()
		e = newEditor(ToolState{Kind: "shot", Picker: 1}, src, s.Submit, j.stop)
		v = ui.NewTester(e.view, 720, 336)
		v.Drag(pointF(55, 53), pointF(160, 196))
		v.Key(ui.Ctrl|ui.Shift, ui.KeyC)
	})
	defer mygo.RunOnMain(v.Close)
	copied := ""
	shown := 0
	ready := make(chan error, 1)
	go func() {
		p, err := s.awaitSelection(j, e, func(_ *editor, text string, done func(bool)) error {
			shown++
			if !strings.Contains(text, "图片") || !strings.Contains(text, "Windows 11 OCR 2026") {
				t.Error("unexpected OCR result", text)
			}
			panel := &ocrPanel{text: text, send: func(part string) error { copied = part; return nil }, close: done}
			w, h := ocrTextSize(text, 396)
			result := ui.NewTester(panel.view, float32(w), float32(h))
			defer result.Close()
			if shown == 1 {
				result.Key(0, ui.KeyEscape)
				return nil
			}
			result.Key(ui.Ctrl, ui.KeyHome)
			result.Key(0, ui.KeyDown)
			result.Key(ui.Shift, ui.KeyEnd)
			snapshotTest(t, "ocr-select", result.Image())
			result.Key(ui.Ctrl, ui.KeyC)
			return nil
		})
		if err == nil && p.action != "ocr" {
			err = errors.New("unexpected action")
		}
		ready <- err
	}()
	start := time.Now()
	retried := false
	for time.Since(start) < 6*time.Second {
		mygo.RunOnMain(func() {
			if !e.finished && !retried && strings.Contains(e.notice, "未识别到文字") {
				if copied != "" || e.area != image.Rect(55, 53, 160, 196) {
					t.Error("blank OCR changed selection or clipboard")
				}
				retried = true
				e.command("reset")
				v.Drag(pointF(61, 51), pointF(659, 214))
				v.Key(ui.Ctrl|ui.Shift, ui.KeyC)
			} else if !e.finished && retried && shown == 1 {
				if copied != "" || e.area != image.Rect(61, 51, 659, 214) {
					t.Error("dismissing OCR changed selection or clipboard")
				}
				v.Key(ui.Ctrl|ui.Shift, ui.KeyC)
			}
		})
		select {
		case err := <-ready:
			t.Logf("selected text after retrying and reopening the panel in %v\n%s", time.Since(start), copied)
			if err != nil || !retried || shown != 2 || copied != "Windows 11 OCR 2026" {
				t.Fatal("OCR failed", err)
			}
			return
		case <-time.After(10 * time.Millisecond):
		}
	}
	var notice string
	mygo.RunOnMain(func() {
		if e != nil {
			notice = e.notice
		}
	})
	t.Fatal("OCR panel timed out", notice)
}
