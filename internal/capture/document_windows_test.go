package capture

import (
	"fmt"
	"github.com/egoist/mygo"
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	if os.Getenv("SHIZHEN_WHEEL_TEST") != "1" {
		os.Exit(m.Run())
	}
	mygo.App.SetName("拾帧滚轮测试")
	done := make(chan int, 1)
	mygo.App.WhenReady(func() { go func() { done <- m.Run(); mygo.App.Quit() }() })
	if err := mygo.App.Run(); err != nil {
		panic(err)
	}
	os.Exit(<-done)
}

func TestScrollNativeDocument(t *testing.T) {
	var s *stitcher
	for _, offset := range []int{0, 72, 192, 308, 360, 576, 752, 892, 1000, 1216} {
		shot := ui.Render(func() {
			ui.Box().Style(st.Size(st.Fill), st.Background(st.RGB(255, 255, 255))).Draw(func(p *ui.Painter, r ui.Rect) {
				for i := offset / 46; i < offset/46+13; i++ {
					text := fmt.Sprintf("第 %d 条   ·   今日记录 %d   %s   %d", i, i*3571, []string{"聊天内容", "会议笔记", "讨论小结", "功能需求"}[i%4], i*i*29)
					y := float32(42 + i*46 - offset)
					p.Text(p.ShapeText(text, st.FontSize(16), 0), 24, y+10, st.Hex("#142745"))
					p.Fill(ui.Rect{Y: y + 45, W: r.W, H: 1}, st.Hex("#efefef"), 0)
				}
				for _, y := range []float32{0, r.H - 42} {
					p.Fill(ui.Rect{Y: y, W: r.W, H: 42}, st.Hex("#225dd9"), 0)
					p.Text(p.ShapeText("日报", st.FontSize(16), 0), 300, y+10, st.Hex("#ffffff"))
				}
			})
		}, 720, 540, 1)
		if s == nil {
			s = newStitcher(shot)
			continue
		}
		if result := s.add(shot); result != appended || s.image.Rect.Dy() != offset+540 {
			t.Fatalf("offset %d verdict %d got height %d", offset, result, s.image.Rect.Dy())
		}
	}
}
