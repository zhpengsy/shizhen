package media_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"jietuluping/internal/media"
	"jietuluping/internal/testkit"
)

func TestLongThumbnail(t *testing.T) {
	for _, width := range []int{1, 160, 640} {
		src := image.NewRGBA(image.Rect(0, 0, width, 2200))
		draw.Draw(src, src.Bounds(), image.Black, image.Point{}, draw.Src)
		draw.Draw(src, image.Rect(0, 0, width, 400), image.White, image.Point{}, draw.Src)
		path := filepath.Join(t.TempDir(), "long.png")
		var buf bytes.Buffer
		if err := media.EncodeImage(&buf, src, "png"); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		img, err := media.Thumbnail(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		thumb := img.(*image.RGBA)
		w := min(width, 320)
		if thumb.Rect.Size() != image.Pt(w, max(1, w*9/16)) || cap(thumb.Pix) != 4*w*thumb.Rect.Dy() {
			t.Fatal("unexpected retained thumbnail", thumb.Rect, cap(thumb.Pix))
		}
		if thumb.RGBAAt(0, thumb.Rect.Dy()-1) != (color.RGBA{255, 255, 255, 255}) {
			t.Fatal("poster did not show the beginning of the capture")
		}
	}
}

func TestGIFStreamingMatchesNative(t *testing.T) {
	// Partial, transparent frames with local palettes and each disposal
	// mode cover the recording encoder's delta format and imported clips.
	palette := color.Palette{color.Transparent, color.White, color.RGBA{R: 240, A: 255}}
	g := gif.GIF{Delay: []int{0, 1, 6, 7, 65535}, Disposal: []byte{1, 3, 2, 1, 1},
		Config: image.Config{ColorModel: palette, Width: 96, Height: 60}}
	for i := range g.Delay {
		r := image.Rect(0, 0, 96, 60)
		if i != 0 {
			r = image.Rect(i*11, 4, 68+i, 35+i)
		}
		p := palette
		if i%2 == 1 {
			p = color.Palette{color.Transparent, color.Black, color.RGBA{G: 197, A: 255}}
		}
		m := image.NewPaletted(r, p)
		for j := range m.Pix {
			m.Pix[j] = byte((j + i) % 3)
		}
		g.Image = append(g.Image, m)
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, &g); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "loop.gif")
	if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	ref, err := ui.NewGIFDecoder(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	d, err := media.OpenGIF(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	for round := range 3 {
		for i := range g.Image {
			want, err := ref.Next()
			if err != nil {
				t.Fatal(err)
			}
			got, err := d.Next()
			if err != nil {
				t.Fatal(err)
			}
			if got.Duration != want.Duration || !bytes.Equal(got.Image.(*image.RGBA).Pix, want.Image.(*image.RGBA).Pix) {
				t.Fatalf("loop %d frame %d changed", round, i)
			}
		}
		if _, err = d.Next(); err != io.EOF {
			t.Fatal("missing trailer", err)
		}
		if err = d.Rewind(); err != nil {
			t.Fatal(err)
		}
		if err = ref.Rewind(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestGIFPreviewRejectsBrokenOrOversized(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, testkit.SaveGIF(t, dir))
	ctx, stop := context.WithCancel(t.Context())
	d, err := media.OpenGIF(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	stop()
	if _, err := d.Next(); err != context.Canceled {
		t.Fatal("returned buffered frame after cancel", err)
	}
	d.Close()
	if _, err := media.OpenGIF(ctx, path); err == nil {
		t.Fatal("opened cancelled preview")
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, fi.Size()-1); err != nil {
		t.Fatal(err)
	}
	d, err = media.OpenGIF(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err = d.Next(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = d.Next(); err != io.ErrUnexpectedEOF {
		t.Fatal("truncated recording looked like a clean loop", err)
	}
	d.Close()
	for _, bad := range []string{"GIF89a", "GIF89a\xff\xff\xff\xff\x00\x00\x00", "GIF89a\x60\x00\x60\x00\x00\x00\x00\x21\xf9\x04\x00"} {
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := media.OpenGIF(t.Context(), path); err == nil {
			t.Fatal("accepted corrupt GIF")
		}
	}
}
