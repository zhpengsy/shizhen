package movie

import (
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"jietuluping/assets"
	edit "jietuluping/internal/editor"
	"jietuluping/internal/testkit"
)

func editWorkspace(t *testing.T) (*movieEditor, *ui.Tester) {
	t.Helper()
	m := newMovieEditor(t.TempDir())
	c := edit.Clip{Path: filepath.Join(m.folder, "测试.mp4"), Width: 640, Height: 360, FPS: 25, Duration: 10 * time.Second, Out: 10 * time.Second, Volume: 67}
	m.project.Append(c)
	m.project.Seek(7 * time.Second)
	m.newItem(edit.Layer{Kind: "text", Value: "后段字幕", Rect: image.Rect(20, 30, 220, 90)})
	m.switchTab("片段")
	m.seek(time.Second)
	v := ui.NewTester(m.view, 1240, 830)
	t.Cleanup(func() { v.Close(); m.close() })
	v.Frame()
	return m, v
}

func movieClick(t *testing.T, v *ui.Tester, name string) {
	t.Helper()
	if err := v.Click(name); err != nil {
		t.Fatal(err, v.Texts())
	}
}

func trackPos(t *testing.T, v *ui.Tester, f, y float32) ui.Point {
	t.Helper()
	r, ok := v.Find("剪辑时间轴")
	if !ok {
		t.Fatal("missing timeline")
	}
	return ui.Point{X: r.X + stripEdge + (r.W-stripEdge-stripRight)*f, Y: r.Y + y}
}

func TestMovieLinkedEdits(t *testing.T) {
	m, v := editWorkspace(t)
	p := &m.project
	click := func(name string) { t.Helper(); movieClick(t, v, name) }
	at := func(f float32) ui.Point { return trackPos(t, v, f, 60) }
	click("区间")
	v.Drag(at(.2), at(.5))
	if sel := m.strip.selection.Peek(); !m.strip.marked.Peek() || sel.lo != 2*time.Second || sel.hi != 5*time.Second {
		t.Fatal(sel)
	}
	testkit.Snapshot(t, "range", v.Image())
	click("删除区间")
	if p.Clips.Duration() != 7*time.Second || len(p.Clips) != 2 || p.Items[0].Start != 4*time.Second {
		t.Fatal("missing ripple", p.Snapshot())
	}
	v.Key(ui.Ctrl, ui.KeyZ)
	if len(p.Clips) != 1 || p.Items[0].Start != 7*time.Second {
		t.Fatal("undo ripple")
	}
	click("联动")
	v.HoldModifiers(ui.Shift)
	v.PressButton(at(.4), 0, 1)
	v.MoveTo(at(.2))
	v.ReleaseButton(at(.2), 0)
	v.HoldModifiers(0)
	v.Key(0, ui.KeyDelete)
	if p.Clips.Duration() != 8*time.Second || p.Items[0].Start != 7*time.Second || p.Items[0].End != 8*time.Second {
		t.Fatal("independent tracks", p.Snapshot())
	}
	v.Key(ui.Ctrl, ui.KeyZ)
	click("联动")
	v.Key(0, ui.KeyR)
	v.Drag(at(.1), at(.6))
	v.Key(0, ui.KeyEscape)
	if m.strip.marked.Peek() || p.Clips.Duration() != 10*time.Second {
		t.Fatal("escape")
	}
	v.RightClickAt(at(.4))
	testkit.Snapshot(t, "menu", v.Image())
	click("静音")
	if p.Clips[0].Volume != 0 || p.At != 4*time.Second {
		t.Fatal("context mute", p.Snapshot())
	}
	v.RightClickAt(at(.4))
	click("取消静音")
	if p.Clips[0].Volume != 67 {
		t.Fatal("mute lost volume")
	}
	v.RightClickAt(at(.4))
	click("分割")
	if len(p.Clips) != 2 || p.Clips[0].Out != 4*time.Second {
		t.Fatal("split", p.Snapshot())
	}
	v.RightClickAt(at(.2))
	click("复制")
	v.Key(0, ui.KeyEnd)
	v.Key(ui.Ctrl, ui.KeyV)
	if len(p.Clips) != 3 || p.Clips[2].Len() != 4*time.Second {
		t.Fatal("paste video", p.Snapshot())
	}
	v.Key(ui.Ctrl, ui.KeyZ)
	v.ClickAt(trackPos(t, v, .8, laneTop+10))
	v.Key(ui.Ctrl, ui.KeyC)
	v.Key(0, ui.KeyHome)
	v.Key(ui.Ctrl, ui.KeyV)
	if len(p.Items) != 2 || p.Items[1].Start != 0 || p.Items[1].End != 3*time.Second || p.Items[1].Value != "后段字幕" {
		t.Fatal("paste subtitle", p.Items)
	}
}

func TestMovieLinkDraftStatus(t *testing.T) {
	m, v := editWorkspace(t)
	m.markSaved(m.project.Snapshot())
	movieClick(t, v, "联动")
	if !m.dirty() || !v.HasText("有未保存的修改") {
		t.Fatal("link setting missing from draft status")
	}
	movieClick(t, v, "联动")
	if m.dirty() || v.HasText("有未保存的修改") {
		t.Fatal("link setting did not return to saved state")
	}
}

func TestMovieRangeHandles(t *testing.T) {
	m, v := editWorkspace(t)
	s := &m.strip
	v.Resize(840, 590)
	v.Frame()
	at := func(f float32) ui.Point { return trackPos(t, v, f, 24) }
	check := func(lo, hi time.Duration) {
		t.Helper()
		if !s.marked.Peek() || s.selection.Peek() != (cutRange{lo, hi}) || s.drag != "" {
			t.Fatalf("selection %v drag %q", s.selection.Peek(), s.drag)
		}
	}
	v.Key(0, ui.KeyR)
	v.Drag(at(.5), at(.2))
	check(2*time.Second, 5*time.Second)
	// Grabbing slightly off center must not move the cut by a frame.
	left := at(.2)
	left.X += 5
	v.ClickAt(left)
	check(2*time.Second, 5*time.Second)
	v.Drag(at(.2), at(.3))
	v.Drag(at(.5), at(.6))
	check(3*time.Second, 6*time.Second)
	if !v.HasText("已选 00:03.000") {
		t.Fatal(v.Texts())
	}
	testkit.Snapshot(t, "range-small", v.Image())
	v.PressButton(at(.3), 0, 1)
	v.MoveTo(at(.1))
	v.Key(0, ui.KeyEscape)
	v.ReleaseButton(at(.1), 0)
	check(3*time.Second, 6*time.Second)
	if m.project.At != 6*time.Second {
		t.Fatal("cancel moved playhead", m.project.At)
	}
	v.Drag(at(.3), at(.6))
	check(3*time.Second, 6*time.Second)
	v.Key(0, ui.KeyDelete)
	if m.project.Clips.Duration() != 7*time.Second || m.project.Clips[0].Out != 3*time.Second || m.project.Clips[1].In != 6*time.Second {
		t.Fatal("wrong resized cut", m.project.Clips)
	}
	v.Key(ui.Ctrl, ui.KeyZ)
	if m.project.Clips.Duration() != 10*time.Second {
		t.Fatal("resizing added undo steps")
	}
	v.Key(0, ui.KeyR)
	v.Drag(at(0), at(1))
	v.Key(0, ui.KeyDelete)
	check(0, 10*time.Second)
	v.Drag(at(1), at(.8))
	check(0, 8*time.Second)
}

func TestMovieRangePreview(t *testing.T) {
	m, v := editWorkspace(t)
	before := m.project.Snapshot()
	v.Key(0, ui.KeyR)
	v.Drag(trackPos(t, v, .2, 59), trackPos(t, v, .5, 59))
	v.Key(0, ui.KeySpace)
	if !m.playing.Peek() || m.project.At != 2*time.Second {
		t.Fatal("selection did not start at the left edge", m.project.At)
	}
	v.Key(0, ui.KeySpace)
	if m.playing.Peek() {
		t.Fatal("preview did not pause")
	}
	for _, w := range []float32{1240, 1160, 1050, 1010, 840} {
		v.Resize(w, 590)
		v.Frame()
		var end float32
		for _, name := range []string{"区间", "预览区间", "导出区间", "删除区间", "取消区间", "联动", "吸附", "放大时间轴", "适应窗口"} {
			r, ok := v.Find(name)
			if !ok || r.X < end || r.X+r.W > w || r.W < 20 {
				t.Fatalf("%s cut off at %v: %v", name, w, r)
			}
			end = r.X + r.W
		}
	}
	movieClick(t, v, "导出区间")
	if !m.exportOpen.Peek() || !v.HasText("仅选中区间") || !v.HasText("640 × 360     ·     25 fps     ·     00:03.000") {
		t.Fatal(v.Texts())
	}
	testkit.Snapshot(t, "range-export", v.Image())
	movieClick(t, v, "整个视频")
	if !v.HasText("640 × 360     ·     25 fps     ·     00:10.000") {
		t.Fatal(v.Texts())
	}
	movieClick(t, v, "仅选中区间")
	movieClick(t, v, "GIF 动图")
	v.Key(0, ui.KeyEscape)
	if m.exportOpen.Peek() || !m.strip.marked.Peek() || !m.project.SameContent(before) {
		t.Fatal("cancel changed timeline")
	}
	movieClick(t, v, "预览区间")
	v.Key(0, ui.KeyEscape)
	if m.playing.Peek() || m.strip.marked.Peek() {
		t.Fatal("Esc left preview running")
	}
	v.Key(0, ui.KeyR)
	v.Drag(trackPos(t, v, 0, 59), trackPos(t, v, 1, 59))
	if r := m.strip.activeRange(); r.lo != 0 || r.hi != m.project.Clips.Duration() {
		t.Fatal("expected whole selection", r)
	}
	v.Key(0, ui.KeyDelete)
	if !m.project.SameContent(before) {
		t.Fatal("entire video was removed")
	}
	v.Key(ui.Ctrl, ui.KeyE)
	if !m.exportOpen.Peek() || v.HasText("仅选中区间") || !v.HasText("640 × 360     ·     25 fps     ·     00:10.000") {
		t.Fatal("whole selection must offer a single range", v.Texts())
	}
}

func TestMovieEmptyRangeKeepsClips(t *testing.T) {
	m, v := editWorkspace(t)
	v.Key(ui.Ctrl, ui.KeyB)
	if len(m.project.Clips) != 2 {
		t.Fatal("need two clips")
	}
	v.Key(0, ui.KeyR)
	v.ClickAt(trackPos(t, v, .5, 57))
	v.Key(0, ui.KeyDelete)
	if !m.strip.rangeMode.Peek() || len(m.project.Clips) != 2 || m.project.Clips.Duration() != 10*time.Second {
		t.Fatal("an empty range deleted a clip")
	}
	v.Key(0, ui.KeyEscape)
	if m.strip.rangeMode.Peek() || m.notice.Peek() != "" {
		t.Fatal("could not exit range mode")
	}
}

func TestMovieMediaAndHeight(t *testing.T) {
	m, v := editWorkspace(t)
	p := &m.project
	click := func(name string) { t.Helper(); movieClick(t, v, name) }
	click("素材库")
	r, ok := v.Find("项目素材")
	if !ok {
		t.Fatal("shelf", v.Texts())
	}
	asset := filepath.Join(m.folder, "图标.png")
	raw := assets.Icon()
	if err := os.WriteFile(asset, raw, 0600); err != nil {
		t.Fatal(err)
	}
	song := filepath.Join(m.folder, "提示音.wav")
	writeTone(t, song)
	if !v.DropFiles(ui.Point{X: r.X + 10, Y: r.Y + 60}, asset, song, asset) || len(m.library.paths.Peek()) != 3 || len(p.Items) != 1 || p.Music.Path != "" {
		t.Fatal("collect", m.library.paths.Peek())
	}
	place := func(name string, frac float32) {
		t.Helper()
		r, ok := v.Find("使用 " + name)
		if !ok {
			t.Fatal("source missing", name, v.Texts())
		}
		v.Drag(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, trackPos(t, v, frac, 60))
	}
	place("图标.png", .25)
	if len(p.Items) != 2 || p.Items[1].Start != 2500*time.Millisecond || p.Items[1].Value != asset {
		t.Fatal("place image", p.Items)
	}
	v.Key(ui.Ctrl, ui.KeyC)
	v.Key(0, ui.KeyHome)
	v.Key(ui.Ctrl, ui.KeyV)
	if len(p.Items) != 3 || p.Items[2].Value != asset || p.Items[2].Start != 0 {
		t.Fatal("paste image")
	}
	v.Key(ui.Ctrl, ui.KeyZ)
	place("提示音.wav", .5)
	if p.Music.Path != song || p.Music.Start != 5*time.Second {
		t.Fatal("place music", p.Music)
	}
	place("测试.mp4", .5)
	if len(p.Clips) != 3 || p.Clips.Duration() != 20*time.Second || p.Clips[1].In != 0 || p.Clips[1].Out != 10*time.Second || p.Items[0].Start != 17*time.Second {
		t.Fatal("place clip", p.Snapshot())
	}
	testkit.Snapshot(t, "shelf", v.Image())
	split, ok := v.Find("调整时间轴高度")
	if !ok {
		t.Fatal("splitter missing")
	}
	start := ui.Point{X: split.X + 180, Y: split.Y + 4}
	before := m.strip.barY()
	v.Drag(start, ui.Point{X: start.X, Y: start.Y - 78})
	if m.strip.barY() != before+78 || m.strip.drag != "" {
		t.Fatal("resize", m.strip.barY(), before, m.strip.drag)
	}
	split, _ = v.Find("调整时间轴高度")
	start.Y = split.Y + 4
	v.PressButton(start, 0, 2)
	v.ReleaseButton(start, 0)
	if m.strip.barY() != before {
		t.Fatal("reset height", m.strip.barY())
	}
	v.Resize(840, 590)
	v.Frame()
	testkit.Snapshot(t, "shelf-small", v.Image())
	click("字幕")
	if m.library.open.Peek() || !v.Focused("字幕文字") {
		t.Fatal("inspector hidden", v.Texts())
	}
}
