package capture

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// An optional test against real WebView2 text rendering. CapturePage reads
// only the test document, without touching the desktop or the mouse.
func TestMain(m *testing.M) {
	if os.Getenv("SHIZHEN_PAGE_TEST") != "1" {
		os.Exit(m.Run())
	}
	mygo.App.SetName("拾帧拼接测试")
	done := make(chan int, 1)
	mygo.App.WhenReady(func() { go func() { done <- m.Run(); mygo.App.Quit() }() })
	if err := mygo.App.Run(); err != nil {
		panic(err)
	}
	os.Exit(<-done)
}

func TestScrollWebPage(t *testing.T) {
	if os.Getenv("SHIZHEN_PAGE_TEST") != "1" {
		t.Skip("set SHIZHEN_PAGE_TEST=1 for WebView2 text rendering")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	w := mygo.NewWindow(mygo.WindowOptions{Width: 720, Height: 540, Frameless: true, DisableFocus: true, Hidden: true, SkipTaskbar: true})
	ready := make(chan struct{}, 1)
	page := w.Page()
	page.OnDidFinishLoad(func() {
		select {
		case ready <- struct{}{}:
		default:
		}
	})
	page.LoadHTML(`<meta charset="utf-8"><style>
body{margin:0;background:white;color:#142745;font:16px/25px "Microsoft YaHei UI"}
header,footer{position:fixed;left:0;right:0;height:42px;background:#225dd9;color:white;text-align:center;line-height:42px}
header{top:0}footer{bottom:0}p{padding:10px 24px;margin:0;border-bottom:1px solid #efefef}
</style><body><header>日报</header><footer>页脚</footer><script>
for(let i=1;i<150;i++){
  const p=document.createElement("p");
  p.textContent="第 "+i+" 条  ·  今日记录 "+(i*3571)+"  "+["聊天内容","会议笔记","讨论小结","功能需求"][i%4]+"  "+(i*i*29);
  document.body.append(p);
}
</script>`, "")
	select {
	case <-ready:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	var s *stitcher
	for _, offset := range []int{0, 72, 192, 308, 360, 576, 752, 892, 1000, 1216} {
		actual, err := page.EvalContext(ctx, fmt.Sprintf("window.scrollTo(0,%d);return window.scrollY*devicePixelRatio", offset))
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(110 * time.Millisecond)
		raw, err := w.CapturePage()
		if err != nil {
			t.Fatal(err)
		}
		src, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		shot := image.NewRGBA(src.Bounds())
		draw.Draw(shot, shot.Bounds(), src, image.Point{}, draw.Src)
		if s == nil {
			s = newStitcher(shot)
			continue
		}
		pixels := int(math.Round(actual.(float64)))
		if result := s.add(shot); result != appended || s.image.Rect.Dy() != pixels+shot.Rect.Dy() {
			t.Fatalf("CSS offset %d, pixel offset %d, verdict %d, assembled %d, expected %d", offset, pixels, result, s.image.Rect.Dy(), pixels+shot.Rect.Dy())
		}
	}
}
