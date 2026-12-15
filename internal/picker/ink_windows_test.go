package picker

import (
	"bytes"
	"image"
	"image/draw"
	"testing"

	"jietuluping/internal/testkit"
)

func TestMosaicBrushPixels(t *testing.T) {
	src := testkit.Pattern(635, 549)
	ed := New(State{Kind: "shot", Full: true}, src, nil, nil)
	ed.tool, ed.maskBrush = "mosaic", true
	for weight := range 3 {
		ed.weight = weight
		m := ed.startMark(image.Pt(19, 12))
		m.extend(image.Pt(633, 547), false, src)
		m.pixels.seal()
		ed.add(m)
		crop := image.Rect(7, 5, 635, 549)
		check := func(m *mark) {
			t.Helper()
			got := image.NewRGBA(image.Rectangle{Max: crop.Size()})
			paintInk(got, []*mark{m}, crop)
			want := image.NewRGBA(got.Rect)
			for origin := range m.pixels.seen {
				r := image.Rect(0, 0, m.block, m.block).Add(origin).Intersect(src.Rect).Add(m.shift)
				fill := image.NewUniform(average(src, r))
				draw.Draw(want, r.Sub(crop.Min), fill, image.Point{}, draw.Src)
				if !m.hit(r.Min, 0) {
					t.Fatal("missing cell after move", weight, r)
				}
			}
			if !bytes.Equal(got.Pix, want.Pix) || m.hit(image.Pt(574, 31), 1) {
				t.Fatal("mosaic must match clipped solid blocks", weight, m.shift)
			}
		}
		check(m)
		moved := *m
		moved.shift = image.Pt(-17, -12)
		moved.resampleMosaic(src)
		ed.replace(len(ed.marks)-1, &moved)
		check(&moved)
		ed.history(false)
		check(ed.marks[len(ed.marks)-1])
	}
}

func BenchmarkSmallAnnotation(b *testing.B) {
	r := image.Rect(0, 0, 1920, 1080)
	out := image.NewRGBA(r)
	m := &mark{kind: "box", from: image.Pt(65, 140), to: image.Pt(305, 200), width: 4, color: colors[0]}
	b.ReportAllocs()
	for b.Loop() {
		paintInk(out, []*mark{m}, r)
	}
}

func BenchmarkBrush(b *testing.B) {
	src := testkit.Pattern(1920, 1080)
	for _, tool := range []string{"pen", "mosaic"} {
		b.Run(tool, func(b *testing.B) {
			ed := New(State{Kind: "shot"}, src, nil, nil)
			ed.tool, ed.maskBrush = tool, true
			b.ReportAllocs()
			var m *mark
			for i := 0; i < b.N; i++ {
				if i%120 == 0 {
					m = ed.startMark(image.Pt(0, 400))
				}
				m.extend(image.Pt(i%120*15, 400+(i%9)*2), false, src)
			}
		})
	}
}
