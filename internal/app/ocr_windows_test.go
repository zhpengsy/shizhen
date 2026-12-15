package app

import (
	"errors"
	"image"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/ocr"
	"jietuluping/internal/picker"
	"jietuluping/internal/testkit"
	"jietuluping/internal/widget"
)

// Exercise the real child process and OCR language pack with a synthetic
// image. Dismiss the first result, reopen, and copy only the second line.
func TestNativeOCR(t *testing.T) {
	if testStudio == nil || os.Getenv("SHIZHEN_OCR_TEST") != "1" {
		t.Skip("requires Windows Chinese OCR")
	}
	var v *ui.Tester
	var e *picker.Editor
	j := newJob("shot", "", testConfig(t.TempDir()), mygo.Point{})
	defer j.stop()
	s := &Studio{job: j}
	mygo.RunOnMain(func() {
		src := testkit.OCRSample()
		j.picker, j.size = 1, src.Rect.Size()
		e = picker.New(picker.State{Kind: "shot", Picker: 1}, src, s.Submit, j.stop)
		v = ui.NewTester(e.View, 720, 336)
		v.Drag(widget.Point(55, 53), widget.Point(160, 196))
		v.Key(ui.Ctrl|ui.Shift, ui.KeyC)
	})
	defer mygo.RunOnMain(v.Close)
	copied := ""
	shown := 0
	ready := make(chan error, 1)
	go func() {
		p, err := s.awaitSelection(j, e, func(_ *picker.Editor, text string, done func(bool)) error {
			shown++
			if !strings.Contains(text, "图片") || !strings.Contains(text, "Windows 11 OCR 2026") {
				t.Error("unexpected OCR result", text)
			}
			panel := ocr.NewPanel(text, func(part string) error { copied = part; return nil }, done)
			w, h := ocr.TextSize(text, 396)
			result := ui.NewTester(panel.View, float32(w), float32(h))
			defer result.Close()
			if shown == 1 {
				result.Key(0, ui.KeyEscape)
				return nil
			}
			result.Key(ui.Ctrl, ui.KeyHome)
			result.Key(0, ui.KeyDown)
			result.Key(ui.Shift, ui.KeyEnd)
			testkit.Snapshot(t, "ocr-select", result.Image())
			result.Key(ui.Ctrl, ui.KeyC)
			return nil
		})
		if err == nil && p.Action != "ocr" {
			err = errors.New("unexpected action")
		}
		ready <- err
	}()
	start := time.Now()
	retried := false
	for time.Since(start) < 6*time.Second {
		mygo.RunOnMain(func() {
			if !e.Finished() && !retried && strings.Contains(e.Notice(), "未识别到文字") {
				if copied != "" || e.Area() != image.Rect(55, 53, 160, 196) {
					t.Error("blank OCR changed selection or clipboard")
				}
				retried = true
				e.Command("reset")
				v.Drag(widget.Point(61, 51), widget.Point(659, 214))
				v.Key(ui.Ctrl|ui.Shift, ui.KeyC)
			} else if !e.Finished() && retried && shown == 1 {
				if copied != "" || e.Area() != image.Rect(61, 51, 659, 214) {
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
			notice = e.Notice()
		}
	})
	t.Fatal("OCR panel timed out", notice)
}
