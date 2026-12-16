package capture

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"testing"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

func document(w, h int, text bool) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	if text {
		draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
		d := font.Drawer{Dst: img, Src: image.Black, Face: basicfont.Face7x13}
		for i := 0; i < h/28; i++ {
			d.Dot = fixed.P(24, 22+28*i)
			d.DrawString(fmt.Sprintf("Message %05d  Order %d - item %d", i, i*137+421, i*i*31))
		}
		return img
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{byte(y), byte(x + y*13), byte((y*y + x*7) >> 4), 255})
		}
	}
	return img
}

func scrollView(src *image.RGBA, offset, height, top, bottom int) *image.RGBA {
	w := src.Rect.Dx()
	view := image.NewRGBA(image.Rect(0, 0, w, height))
	draw.Draw(view, view.Bounds(), src, image.Pt(0, offset), draw.Src)
	draw.Draw(view, image.Rect(0, 0, w, top), image.NewUniform(color.RGBA{33, 61, 78, 255}), image.Point{}, draw.Src)
	draw.Draw(view, image.Rect(0, height-bottom, w, height), image.NewUniform(color.RGBA{119, 152, 214, 255}), image.Point{}, draw.Src)
	return view
}

func TestScrollStitches(t *testing.T) {
	for _, text := range []bool{false, true} {
		for _, bars := range [][2]int{{0, 0}, {45, 32}} {
			doc := document(360, 3600, text)
			view := func(offset int) *image.RGBA { return scrollView(doc, offset, 520, bars[0], bars[1]) }
			s := newStitcher(view(0))
			for _, pos := range []int{27, 142, 300, 320, 541, 673, 755, 880, 1051, 1204, 1450, 1688} {
				if status := s.add(view(pos)); status != appended {
					t.Fatalf("text %v, bars %v, pos %d, status %d", text, bars, pos, status)
				}
				if s.add(view(pos)) != unchanged {
					t.Fatal("duplicate frame")
				}
				expected := scrollView(doc, 0, pos+520, bars[0], bars[1])
				if !bytes.Equal(s.image.Pix, expected.Pix) {
					t.Fatalf("seam or size error at %d got %d", pos, s.image.Rect.Dy())
				}
			}
		}
	}
}

func BenchmarkMatchScroll(b *testing.B) {
	doc := document(760, 1400, true)
	prev, cur := make([]scanRow, 1080), make([]scanRow, 1080)
	describe(scrollView(doc, 0, 1080, 42, 16), prev)
	describe(scrollView(doc, 161, 1080, 42, 16), cur)
	var matcher rowMatcher
	b.ReportAllocs()
	for b.Loop() {
		if shift, _, status := matcher.match(prev, cur); shift != 161 || status != appended {
			b.Fatal(shift, status)
		}
	}
}

func BenchmarkScrollDocument(b *testing.B) {
	doc := document(760, 12000, true)
	first := doc.SubImage(image.Rect(0, 0, 760, 1080)).(*image.RGBA)
	b.ReportAllocs()
	for b.Loop() {
		s := newStitcher(first)
		for y := 156; y <= 10920; y += 156 {
			view := doc.SubImage(image.Rect(0, y, 760, y+1080)).(*image.RGBA)
			if status := s.add(view); status != appended {
				b.Fatal(y, status)
			}
		}
		if s.image.Rect != doc.Rect {
			b.Fatal(s.image.Rect)
		}
	}
}
func TestScrollRecovery(t *testing.T) {
	doc := document(321, 2000, true)
	view := func(offset int) *image.RGBA { return scrollView(doc, offset, 480, 40, 28) }
	s := newStitcher(view(0))
	if s.add(view(200)) != appended {
		t.Fatal("first scroll")
	}
	if s.add(view(100)) != reversed {
		t.Fatal("reverse not detected")
	}
	if s.add(view(1100)) == appended {
		t.Fatal("unrelated page accepted")
	}
	if s.add(view(385)) != appended || !bytes.Equal(s.image.Pix, scrollView(doc, 0, 865, 40, 28).Pix) {
		t.Fatal("failed to recover")
	}
	blank := image.NewRGBA(image.Rect(0, 0, 321, 480))
	if s.add(blank) != unmatched {
		t.Fatal("blank jump did not ask the user to realign")
	}
}
func TestScrollColorAndBounds(t *testing.T) {
	for _, size := range []image.Point{image.Pt(63, 400), image.Pt(400, 95), image.Pt(400, 30001), image.Pt(4000, 7300)} {
		if CheckScrollSize(size) == nil {
			t.Fatalf("unexpectedly allowed %v", size)
		}
	}
	if err := CheckScrollSize(image.Pt(800, 30000)); err != nil {
		t.Fatal(err)
	}
	pixels := []byte{1, 2, 3, 0, 254, 200, 7, 128}
	bgraToRGBA(pixels, pixels)
	if !bytes.Equal(pixels, []byte{3, 2, 1, 255, 7, 200, 254, 255}) {
		t.Fatal("wrong GDI colors", pixels)
	}
}

func TestScrollWithSurfaceReuse(t *testing.T) {
	src := document(420, 2000, true)
	frame := image.NewRGBA(image.Rect(0, 0, 470, 520)).SubImage(image.Rect(20, 0, 440, 520)).(*image.RGBA)
	copyView := func(y int) { draw.Draw(frame, frame.Bounds(), src, image.Pt(0, y), draw.Src) }
	copyView(0)
	s := newStitcher(frame)
	for _, pos := range []int{31, 190, 440, 703, 1000} {
		copyView(pos)
		if s.add(frame) != appended {
			t.Fatalf("could not use new frame at %d", pos)
		}
	}
	clear(frame.Pix)
	if !bytes.Equal(s.image.Pix, src.Pix[:1520*src.Stride]) {
		t.Fatal("retained old desktop memory or produced an incorrect seam")
	}
}
func TestScrollLimit(t *testing.T) {
	for _, stride := range []int{96, 107} {
		doc := document(stride, 800, false)
		view := func(y int) *image.RGBA {
			return doc.SubImage(image.Rect(0, y, 96, y+480)).(*image.RGBA)
		}
		s := newStitcher(view(0))
		s.image = image.NewRGBA(image.Rect(0, 0, 96, maxScrollHeight-10))
		draw.Draw(s.image, image.Rect(0, maxScrollHeight-490, 96, maxScrollHeight-10), doc, image.Point{}, draw.Src)
		if s.add(view(50)) != atLimit || s.image.Rect.Dy() != maxScrollHeight || cap(s.image.Pix) != maxScrollHeight*96*4 {
			t.Fatal("missing final lines or excessive allocation")
		}
		for y := range 490 {
			if s.image.RGBAAt(50, maxScrollHeight-490+y) != doc.RGBAAt(50, y) {
				t.Fatal("last seam shifted", stride, y)
			}
		}
		if s.add(view(110)) != atLimit {
			t.Fatal("resumed after reaching height limit")
		}
	}
}

func TestScrollMovingSidebar(t *testing.T) {
	// A changing ad / timer down the right side and a highlighted row under
	// the mouse must not cause the text column to lose its place.
	doc := document(960, 2800, true)
	view := func(offset, tick int) *image.RGBA {
		img := scrollView(doc, offset, 610, 42, 32)
		fill := image.NewUniform(color.RGBA{byte(29 * tick), byte(75 * tick), byte(133 * tick), 255})
		draw.Draw(img, image.Rect(745, 42, 960, 578), fill, image.Point{}, draw.Src)
		draw.Draw(img, image.Rect(15, 302, 315, 332), fill, image.Point{}, draw.Src)
		return img
	}
	s := newStitcher(view(0, 0))
	for i, y := range []int{4, 26, 125, 360, 487, 721, 1051, 1120} {
		if result := s.add(view(y, i+1)); result != appended || s.image.Rect.Dy() != 610+y {
			t.Fatalf("offset %d, verdict %d, height %d", y, result, s.image.Rect.Dy())
		}
	}
	if result := s.add(view(1120, 18)); result == appended {
		t.Fatal("animated sidebar advanced a stationary document")
	}
}

func TestScrollFastAndSmall(t *testing.T) {
	for _, tc := range []struct{ height, step int }{{640, 560}, {136, 90}, {520, 1}} {
		doc := document(460, 3200, true)
		view := func(offset int) *image.RGBA { return scrollView(doc, offset, tc.height, 8, 7) }
		s := newStitcher(view(0))
		for i := 1; i <= 4; i++ {
			y := i * tc.step
			if result := s.add(view(y)); result != appended || s.image.Rect.Dy() != tc.height+y {
				t.Fatalf("view %d offset %d, verdict %d, height %d", tc.height, y, result, s.image.Rect.Dy())
			}
			if !bytes.Equal(s.image.Pix, scrollView(doc, 0, tc.height+y, 8, 7).Pix) {
				t.Fatalf("seam at %d", y)
			}
		}
	}
}

func TestScrollRepeatedRows(t *testing.T) {
	doc := document(380, 2000, true)
	for y := 28; y < doc.Rect.Dy(); y++ {
		copy(doc.Pix[y*doc.Stride:][:doc.Stride], doc.Pix[(y%28)*doc.Stride:][:doc.Stride])
	}
	s := newStitcher(scrollView(doc, 0, 500, 30, 30))
	if s.add(scrollView(doc, 45, 500, 30, 30)) == appended || s.image.Rect.Dy() != 500 {
		t.Fatal("ambiguous identical lines should not create a guessed section")
	}
}

func TestScrollFaintText(t *testing.T) {
	// Light grey text on a white page has clear matching scanlines but
	// doesn't pass the noise tolerance of the approximate matcher.
	doc := document(760, 2900, true)
	for i := 0; i < len(doc.Pix); i += 4 {
		if doc.Pix[i] == 0 {
			doc.Pix[i], doc.Pix[i+1], doc.Pix[i+2] = 246, 246, 246
		}
	}
	view := func(y int) *image.RGBA { return scrollView(doc, y, 740, 56, 33) }
	s := newStitcher(view(0))
	for _, pos := range []int{155, 207, 498, 820, 821, 1004} {
		if status := s.add(view(pos)); status != appended || !bytes.Equal(s.image.Pix, scrollView(doc, 0, 740+pos, 56, 33).Pix) {
			t.Fatalf("faint page at %d: status %v, height %d", pos, status, s.image.Rect.Dy())
		}
	}
	if s.add(view(820)) != reversed || s.add(view(1004)) != unchanged {
		t.Fatal("revisiting old content duplicated a section")
	}
}

func TestScrollChangingPanel(t *testing.T) {
	doc := document(950, 2200, true)
	view := func(offset, tick int) *image.RGBA {
		img := scrollView(doc, offset, 600, 38, 32)
		// Simulate an animated preview occupying the rightmost fifth.
		n := uint32(139 + tick)
		for y := 60; y < 560; y++ {
			for x := 770; x < 950; x++ {
				n = n*1664525 + 1013904223
				img.SetRGBA(x, y, color.RGBA{byte(n >> 8), byte(n >> 16), byte(n >> 24), 255})
			}
		}
		return img
	}
	s := newStitcher(view(0, 0))
	for i, y := range []int{66, 150, 306, 420, 598} {
		if result := s.add(view(y, i+1)); result != appended || s.image.Rect.Dy() != 600+y {
			t.Fatalf("offset %d verdict %d, height %d", y, result, s.image.Rect.Dy())
		}
	}
	if s.add(view(598, 11)) != unchanged {
		t.Fatal("a changing side panel interrupted stationary text")
	}
}
