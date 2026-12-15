package capture

import (
	"context"
	"errors"
	"image"
	"testing"
)

func TestOCRSpacing(t *testing.T) {
	word := func(text string, x, w float32) ocrWord {
		z := ocrWord{text: text}
		z.box.x, z.box.w, z.box.h = x, w, 20
		return z
	}
	row := []ocrWord{
		word("截", 0, 20), word("图", 21, 19), word("，", 41, 4),
		word("Win", 54, 40), word("dows", 96, 50), word("1", 154, 7), word("1", 167, 7),
		word("OCR", 186, 36), word("98", 230, 25), word("．", 256, 2), word("76", 260, 24), word("％", 286, 18),
	}
	if got := joinOCRWords(row); got != "截图，Windows 11 OCR 98.76%" {
		t.Fatal(got)
	}
}

func TestOCRLongImage(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 12, 46))
	// A text stroke crosses the first possible split at row 20.
	img.Pix[19*img.Stride+3] = 255
	var rows []int
	result, err := recognizePages(t.Context(), img, 20, func(page *image.Gray) ([]string, error) {
		rows = append(rows, page.Rect.Dy())
		return []string{"内容"}, nil
	})
	if err != nil || result != "内容\n内容\n内容" || len(rows) != 3 || rows[0] != 19 || rows[1] != 20 || rows[2] != 7 {
		t.Fatal("unexpected page boundary or scaling", rows, result, err)
	}
	blank := func(*image.Gray) ([]string, error) { return nil, nil }
	if text, err := recognizePages(t.Context(), img, 20, blank); err == nil || text != "" {
		t.Fatal("blank OCR accepted")
	}
	if _, err := recognizePages(t.Context(), img, 10, blank); err == nil {
		t.Fatal("oversized OCR accepted")
	}
	ctx, cancel := context.WithCancel(t.Context())
	calls := 0
	text, err := recognizePages(ctx, img, 20, func(*image.Gray) ([]string, error) {
		calls++
		cancel()
		return []string{"partial"}, nil
	})
	if !errors.Is(err, context.Canceled) || text != "" || calls != 1 {
		t.Fatal("returned partial result after cancel", text, err, calls)
	}
}
