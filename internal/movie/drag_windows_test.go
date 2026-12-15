package movie

import (
	"image"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	edit "jietuluping/internal/editor"
)

func TestTrackGestures(t *testing.T) {
	m := newMovieEditor(t.TempDir())
	defer m.close()
	c := edit.Clip{Path: "A.mp4", Width: 640, Height: 360, Volume: 100, FPS: 30, Duration: 4 * time.Second, Out: 4 * time.Second}
	b, d := c, c
	b.Path, d.Path = "B.mp4", "C.mp4"
	p := &m.project
	p.Append(c, b, d)
	p.Seek(time.Second)
	m.newItem(edit.Layer{Kind: "text", Value: "我的字幕", Rect: image.Rect(60, 80, 200, 160)})
	m.switchTab("片段")
	v := ui.NewTester(m.view, 1160, 790)
	defer v.Close()
	main, _ := v.Find("剪辑时间轴")
	at := func(s float32, y float32) ui.Point {
		return ui.Point{X: main.X + stripEdge + s*(main.W-stripEdge-stripRight)/12, Y: main.Y + y}
	}
	v.Drag(at(1, 44), at(11, 44))
	if p.Clips[0].Path != "B.mp4" || p.Clips[1].Path != "C.mp4" || p.Clips[2].Path != "A.mp4" || p.Selected() != 2 {
		t.Fatal("reorder", p.Clips, p.At)
	}
	v.Key(ui.Ctrl, ui.KeyZ)
	if p.Clips[0] != c || len(p.Items) != 1 {
		t.Fatal("undo reorder")
	}
	// Move the left edge to within four pixels of a cut.
	v.Drag(at(2, laneTop+12), at(4.96, laneTop+12))
	if p.Items[0].Start != 4*time.Second || p.Items[0].End != 7*time.Second {
		t.Fatal("snap", p.Items[0])
	}
	v.Key(ui.Ctrl, ui.KeyZ)
	v.HoldModifiers(ui.Alt)
	v.PressButton(at(2, laneTop+12), 0, 1)
	v.MoveTo(at(4.96, laneTop+12))
	v.ReleaseButton(at(4.96, laneTop+12), 0)
	v.HoldModifiers(0)
	if math.Abs(p.Items[0].Start.Seconds()-3.96) > .002 {
		t.Fatal("bypass snap", p.Items[0])
	}
	v.Key(ui.Ctrl, ui.KeyZ)
	s := &m.strip
	before := p.Items[0]
	s.pointer(ui.PointerEvent{Kind: ui.PointerPress, X: s.x(2 * time.Second), Y: laneTop + 10})
	s.pointer(ui.PointerEvent{Kind: ui.PointerMove, X: s.x(6 * time.Second), Y: laneTop + 10})
	v.Key(0, ui.KeyEscape)
	s.pointer(ui.PointerEvent{Kind: ui.PointerRelease, X: s.x(6 * time.Second), Y: laneTop + 10})
	if s.drag != "" || p.Items[0] != before {
		t.Fatal("cancel drag")
	}
	m.switchTab("片段")
	m.seek(2 * time.Second)
	v.Frame()
	stage, _ := v.Find("视频预览")
	bounds := m.canvas.itemBox(before, before.Rect)
	x := ui.Point{X: stage.X + bounds.X + bounds.W/2, Y: stage.Y + bounds.Y + bounds.H/2}
	center := ui.Point{X: stage.X + stage.W/2 + 2, Y: stage.Y + stage.H/2 + 2}
	v.Drag(x, center)
	if m.tab.Peek() != "画面" || m.playing.Peek() || p.Items[0].Rect != image.Rect(250, 140, 390, 220) {
		t.Fatal("direct manipulation", p.Items[0].Rect, m.tab.Peek())
	}
	if err := v.Focus("字幕文字"); err != nil {
		t.Fatal(err, v.Texts())
	}
	v.Key(ui.Ctrl, ui.KeyA)
	v.Type("新字幕")
	if err := v.Click("黄色"); err != nil {
		t.Fatal(err)
	}
	if p.Items[0].Value != "新字幕" || p.Items[0].Color != "#ffdc56" {
		t.Fatal("lost pending caption or click", p.Items[0])
	}
	if !v.HasText("删除字幕") {
		t.Fatal("wrong target", v.Texts())
	}
	motion := p.Items[0]
	motion.To = motion.Rect.Add(image.Pt(64, -72))
	m.updateItem(0, motion)
	m.seek(2500 * time.Millisecond)
	v.Frame()
	middle := p.At
	bounds = m.canvas.itemBox(motion, motion.Position(middle))
	x = ui.Point{X: stage.X + bounds.X + bounds.W/2, Y: stage.Y + bounds.Y + bounds.H/2}
	v.Drag(x, ui.Point{X: x.X + 38, Y: x.Y})
	result := p.Items[0]
	if p.At != middle || result.Rect.Min.X <= motion.Rect.Min.X || result.To.Min.Sub(result.Rect.Min) != motion.To.Min.Sub(motion.Rect.Min) {
		t.Fatal("drag changed the path or jumped in time", p.At, result)
	}
	v.Key(0, ui.KeyDelete)
	v.Key(0, ui.KeyDelete)
	if len(p.Items) != 0 || len(p.Clips) != 3 {
		t.Fatal("delete escaped the overlay track")
	}
	m.switchTab("配乐")
	v.Key(0, ui.KeyDelete)
	if len(p.Clips) != 3 {
		t.Fatal("deleted a clip when no music")
	}
	// A burst of scrub events must finish at the last position.
	m.switchTab("片段")
	s.pointer(ui.PointerEvent{Kind: ui.PointerPress, X: stripEdge + 1, Y: 15})
	for j := 0; j < 200; j++ {
		s.pointer(ui.PointerEvent{Kind: ui.PointerMove, X: 25 + float32((j*37)%990), Y: 15})
	}
	s.pointer(ui.PointerEvent{Kind: ui.PointerRelease, X: s.x(6 * time.Second), Y: 15})
	if math.Abs(p.At.Seconds()-6) > .001 || m.active.Peek() != 1 || s.drag != "" {
		t.Fatal("position", p.At)
	}
}
