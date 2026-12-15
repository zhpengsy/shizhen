package picker

import (
	"image"
	"testing"

	"jietuluping/internal/testkit"
)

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
