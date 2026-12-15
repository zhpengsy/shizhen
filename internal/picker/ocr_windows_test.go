package picker

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"jietuluping/internal/testkit"
	"jietuluping/internal/widget"
)

func TestOCRUI(t *testing.T) {
	src := testkit.OCRSample()
	for _, action := range []string{"button", "shortcut", "copy"} {
		var c Choice
		var canceled bool
		e := New(State{Kind: "shot", Picker: 11}, src, func(in Choice) error { c = in; return nil }, func() { canceled = true })
		v := ui.NewTester(e.View, 720, 336)
		v.Key(ui.Ctrl|ui.Shift, ui.KeyC)
		if c.Action != "" {
			t.Fatal("OCR before selection")
		}
		v.Drag(widget.Point(61, 51), widget.Point(659, 214))
		switch action {
		case "button":
			for _, target := range e.targets {
				if target.key == "ocr" {
					v.MoveTo(widget.Point(target.rect.X+12, target.rect.Y+12))
					testkit.Snapshot(t, "ocr", v.Image())
					break
				}
			}
			button(t, v, e, "ocr")
		case "shortcut":
			v.Key(0, ui.KeyP)
			v.Drag(widget.Point(200, 106), widget.Point(495, 106))
			v.Key(ui.Ctrl|ui.Shift, ui.KeyC)
			if c.Edited == nil || c.Edited.RGBAAt(239, 55) == src.RGBAAt(300, 106) {
				t.Fatal("OCR missed visible annotations")
			}
		case "copy":
			v.Key(ui.Ctrl, ui.KeyC)
		}
		if c.Action != widget.Pick(action == "copy", "copy", "ocr") || c.W != 598 || c.H != 163 {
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
	if _, err := (Choice{Action: "ocr", W: 60, H: 80}).Validate("video", src.Rect.Size()); err == nil {
		t.Fatal("recording accepted OCR")
	}
}
