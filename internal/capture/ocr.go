package capture

import (
	"context"
	"errors"
	"image"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/image/draw"
)

type ocrWord struct {
	box  struct{ x, y, w, h float32 } // Windows.Foundation.Rect
	text string
}

// Chinese OCR can split every character (and even parts of English words)
// with spaces. Use the original word gaps instead of splitting line.Text.
func joinOCRWords(row []ocrWord) string {
	var b strings.Builder
	for i, w := range row {
		if i > 0 && spaceBetween(row[i-1], w) {
			b.WriteByte(' ')
		}
		// The Chinese recognizer often returns full-width decimal points
		// and percent signs even in a Latin number.
		s := w.text
		if i > 0 {
			prev, _ := utf8.DecodeLastRuneInString(row[i-1].text)
			if unicode.IsDigit(prev) {
				if s == "％" {
					s = "%"
				}
				if s == "．" && i+1 < len(row) {
					next, _ := utf8.DecodeRuneInString(row[i+1].text)
					if unicode.IsDigit(next) {
						s = "."
					}
				}
			}
		}
		b.WriteString(s)
	}
	return strings.TrimSpace(b.String())
}

func spaceBetween(left, right ocrWord) bool {
	a, _ := utf8.DecodeLastRuneInString(left.text)
	b, _ := utf8.DecodeRuneInString(right.text)
	if strings.ContainsRune("，。、；：！？）】》”’％．", b) || strings.ContainsRune("，。、；：！？（【《“‘．", a) {
		return false
	}
	gap := right.box.x - left.box.x - left.box.w
	height := max(left.box.h, right.box.h)
	if gap < -height { // Right-to-left scripts
		return true
	}
	if unicode.Is(unicode.Han, a) && unicode.Is(unicode.Han, b) {
		return gap > height*.6
	}
	if unicode.IsDigit(a) && unicode.IsDigit(b) {
		return gap >= height*.46
	}
	return gap >= height*.22
}

// Keep native recognition buffers bounded on long screenshots. Prefer a
// quiet horizontal seam close to the page end, avoiding split lines.
func ocrPageRows(img *image.Gray, rows int) int {
	if rows >= img.Rect.Dy() {
		return img.Rect.Dy()
	}
	best, score := rows, math.MaxInt
	for y := rows; y > rows-max(1, rows/8); y-- {
		ink := 0
		line := img.Pix[(y-1)*img.Stride : y*img.Stride]
		for x := 1; x < len(line); x++ {
			diff := int(line[x]) - int(line[x-1])
			ink += max(diff, -diff)
		}
		if ink < score {
			best, score = y, ink
			if ink == 0 {
				break
			}
		}
	}
	return best
}

func recognizePages(ctx context.Context, img *image.Gray, limit int, read func(*image.Gray) ([]string, error)) (string, error) {
	width := img.Rect.Dx()
	if width > limit || limit <= 0 {
		return "", errors.New("选区太宽，请缩小范围后重试")
	}
	rows := min(limit, 8_000_000/width)
	enlarge := max(width, img.Rect.Dy())*3/2 <= limit && width*img.Rect.Dy() <= 3_000_000
	var lines []string
	for !img.Rect.Empty() {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n := ocrPageRows(img, rows)
		page := &image.Gray{Pix: img.Pix[: width*n : width*n], Stride: width, Rect: image.Rect(0, 0, width, n)}
		// A modest enlargement helps small desktop fonts. Keep the cubic
		// filter's large scratch buffer off the full-screen capture path.
		if enlarge {
			large := image.NewGray(image.Rect(0, 0, width*3/2, n*3/2))
			var filter draw.Scaler = draw.ApproxBiLinear
			if width*n <= 320_000 {
				filter = draw.CatmullRom
			}
			filter.Scale(large, large.Rect, page, page.Rect, draw.Src, nil)
			page = large
		}
		part, err := read(page)
		if err != nil {
			return "", err
		}
		lines = append(lines, part...)
		img = &image.Gray{Pix: img.Pix[width*n:], Stride: width, Rect: image.Rect(0, 0, width, img.Rect.Dy()-n)}
	}
	text := strings.TrimSpace(strings.Join(lines, "\n"))
	if text == "" {
		return "", errors.New("未识别到文字，请框选清晰的文字区域")
	}
	return text, nil
}
