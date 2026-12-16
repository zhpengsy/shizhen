package movie

import (
	"image"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"jietuluping/assets"
	edit "jietuluping/internal/editor"
	"jietuluping/internal/testkit"
)

func TestMovieTheme(t *testing.T) {
	m, v := editWorkspace(t)
	v.Key(0, ui.KeyT)
	v.Type("保留输入")
	before := m.project.Snapshot()
	v.SetDark(true)
	if !v.Focused("字幕文字") || v.Image().RGBAAt(3, 3).R > 80 || !before.SameContent(m.project.Snapshot()) {
		t.Fatal("theme change reset the editor")
	}
	v.Type("内容")
	v.Key(0, ui.KeyEnter)
	if len(m.project.Items) != 2 || m.project.Items[1].Value != "保留输入内容" {
		t.Fatal("lost caption", m.project.Items)
	}
	v.Resize(824, 581)
	v.Frame()
	testkit.Snapshot(t, "movie-compact-dark", v.Image())
	movieClick(t, v, "导出")
	v.SetDark(false)
	if !m.exportOpen.Peek() || !v.HasText("导出 MP4") {
		t.Fatal("theme change dismissed the modal")
	}
}

func TestMoviePanels(t *testing.T) {
	m, v := editWorkspace(t)
	width := func() float32 {
		v.Frame()
		r, ok := v.Find("视频预览")
		if !ok || r.W < 480 {
			t.Fatal("preview too narrow", r)
		}
		return r.W
	}
	original := width()
	movieClick(t, v, "素材库")
	both := width()
	if both >= original || !m.inspectorVisible() {
		t.Fatal("wide workspace should show both panels")
	}
	movieClick(t, v, "属性")
	if width() <= both || m.inspectorVisible() {
		t.Fatal("closing properties did not enlarge the preview")
	}
	v.Key(0, ui.KeyT)
	if width() != both || !v.Focused("字幕文字") {
		t.Fatal("caption tool did not reopen properties")
	}
	v.Type("缩放时继续输入")
	v.SetScale(1.5)
	v.Resize(824, 581)
	width()
	if !v.Focused("字幕文字") || m.library.open.Peek() {
		t.Fatal("resizing interrupted caption input")
	}
	v.Type("。")
	v.Key(0, ui.KeyEnter)
	if len(m.project.Items) != 2 || m.project.Items[1].Value != "缩放时继续输入。" {
		t.Fatal("caption lost after resizing", m.project.Items)
	}
	movieClick(t, v, "素材库")
	width()
	if !m.library.open.Peek() || m.inspectorVisible() || m.typing {
		t.Fatal("narrow workspace should show only the library")
	}
	movieClick(t, v, "属性")
	width()
	if m.library.open.Peek() || !m.inspectorVisible() {
		t.Fatal("inspector should replace the library")
	}
}

func TestMovieZoomSlider(t *testing.T) {
	m, v := editWorkspace(t)
	r, ok := v.Find("时间轴缩放")
	if !ok || r.W <= 12 {
		t.Fatal("missing slider")
	}
	pt := func(f float32) ui.Point { return ui.Point{X: r.X + 6 + (r.W-12)*f, Y: r.Y + r.H/2} }
	s := &m.strip
	anchor := s.x(m.project.At)
	before := m.project.Snapshot()
	v.Drag(pt(0), pt(.25))
	if math.Abs(float64(s.zoom-8)) > .001 || math.Abs(float64(s.x(m.project.At)-anchor)) > .01 || s.drag != "" {
		t.Fatal("zoom changed the playhead position", s.zoom, s.x(m.project.At), anchor)
	}
	zoom, offset := s.zoom, s.offset
	v.PressButton(pt(.25), 0, 1)
	v.MoveTo(pt(.5))
	if s.drag != "zoom" || s.zoom <= zoom {
		t.Fatal("slider did not track pointer")
	}
	v.Key(0, ui.KeyEscape)
	v.ReleaseButton(pt(.5), 0)
	if s.drag != "" || s.zoom != zoom || s.offset != offset {
		t.Fatal("escape did not restore zoom", s.zoom, s.offset)
	}
	v.PressButton(pt(.25), 0, 2)
	v.ReleaseButton(pt(.25), 0)
	if s.zoom != 1 || s.offset != 0 || m.project.At != before.At || !before.SameContent(m.project.Snapshot()) {
		t.Fatal("double click should fit without editing")
	}
}

func TestMovieWorkspace(t *testing.T) {
	m := newMovieEditor(t.TempDir())
	defer m.close()
	c := edit.Clip{Path: "演示视频.mp4", Width: 1920, Height: 1080, Volume: 100, FPS: 30, Out: 10 * time.Second, Duration: 10 * time.Second}
	m.project.Append(c)
	m.saved = m.project.Snapshot()
	m.changed()
	v := ui.NewTester(m.view, 840, 590)
	defer v.Close()
	click := func(name string) {
		t.Helper()
		if err := v.Click(name); err != nil {
			t.Fatal(err, v.Texts())
		}
	}
	find := func(name string) ui.Rect {
		t.Helper()
		r, ok := v.Find(name)
		if !ok || r.W <= 0 || r.H <= 0 {
			t.Fatal("missing", name, v.Texts())
		}
		return r
	}
	for _, size := range []image.Point{{824, 581}, {1024, 650}, {1240, 830}, {1600, 950}, {840, 590}} {
		v.Resize(float32(size.X), float32(size.Y))
		v.Frame()
		last := float32(0)
		for _, name := range []string{"素材库", "添加视频", "字幕", "识别字幕", "图片", "配乐", "转场", "裁剪", "马赛克", "图层", "属性"} {
			r := find(name)
			if r.X < last || r.X+r.W > float32(size.X) || r.Y+r.H > find("视频预览").Y || r.H < 30 {
				t.Fatal("tool overlaps", size, name, r)
			}
			last = r.X + r.W
		}
		if r := find("快捷键"); r.Y+r.H > find("字幕").Y {
			t.Fatal("shortcut control overlaps creation tools", size, r)
		}
		if r := find("剪辑时间轴"); r.W < float32(size.X)-2*editorGutter-1 || r.Y+r.H > float32(size.Y) {
			t.Fatal("timeline should span the workspace", size, r)
		}
		last = 0
		for _, name := range []string{"分割", "设为开头", "设为结尾", "删除片段", "吸附", "缩小时间轴", "放大时间轴", "适应窗口"} {
			r := find(name)
			if r.X < last || r.X+r.W > float32(size.X) {
				t.Fatal("timeline tool overlaps", size, name, r)
			}
			last = r.X + r.W
		}
	}
	v.Key(0, ui.KeyF1)
	if !m.help.Peek() || !v.HasText("剪辑快捷键") {
		t.Fatal("help missing")
	}
	testkit.Snapshot(t, "editor-keys", v.Image())
	v.Key(0, ui.KeyEscape)
	if m.help.Peek() {
		t.Fatal("help remained open")
	}
	click("放大时间轴")
	prev := find("视频预览")
	v.Key(0, ui.KeyF)
	v.Frame()
	full := find("视频预览")
	if !m.theater.Peek() || full.W < prev.W+200 || full.H < prev.H+100 {
		t.Fatal("preview didn't expand", prev, full)
	}
	v.Key(ui.Ctrl, ui.KeyB)
	v.Key(0, ui.KeyDelete)
	if len(m.project.Clips) != 1 || m.project.CanUndo() {
		t.Fatal("edit escaped into theater mode")
	}
	r := find("播放进度")
	to := func(f float32) ui.Point { return ui.Point{X: r.X + 10 + (r.W-20)*f, Y: r.Y + r.H/2} }
	v.Drag(to(.25), to(.75))
	if m.project.At != 7500*time.Millisecond || m.strip.drag != "" || m.strip.zoom != 2 {
		t.Fatal("global progress follows zoom", m.project.At)
	}
	v.Key(0, ui.KeyEscape)
	v.Frame()
	if m.theater.Peek() || find("视频预览") != prev {
		t.Fatal("did not return to workspace")
	}
	v.Key(0, ui.KeyT)
	v.Frame()
	if !v.Focused("字幕文字") {
		t.Fatal("typing should start immediately", v.Texts())
	}
	v.Type("第一条字幕")
	v.Key(0, ui.KeyEnter)
	if len(m.project.Items) != 1 || m.project.Items[0].Value != "第一条字幕" || m.project.Items[0].Start != 7500*time.Millisecond {
		t.Fatal("enter did not insert at head", m.project.Items)
	}
	v.Key(0, ui.KeyEscape)
	v.Key(0, ui.KeyHome)
	tr := find("剪辑时间轴")
	v.ClickAt(ui.Point{X: tr.X + 20, Y: tr.Y + laneTop + 12})
	if m.canvas.item.Peek() != 0 || m.project.At != 7500*time.Millisecond {
		t.Fatal("shortcut to nearest item", m.canvas.item.Peek(), m.project.At)
	}
	v.ClickAt(ui.Point{X: tr.X + 20, Y: tr.Y + stripTop + 15})
	if m.tab.Peek() != "片段" || m.canvas.item.Peek() != -1 || m.project.At != 7500*time.Millisecond {
		t.Fatal("video header moved playhead")
	}
	v.Key(ui.Ctrl, ui.KeyE)
	click("GIF 动图")
	click("15")
	if !v.HasText("导出 GIF") || v.HasText("高清") {
		t.Fatal("wrong output controls", v.Texts())
	}
	testkit.Snapshot(t, "editor-gif", v.Image())
	v.Key(0, ui.KeyDelete)
	v.Key(0, ui.KeyEscape)
	if len(m.project.Items) != 1 || m.project.Output != (edit.Output{}) || m.exportOpen.Peek() {
		t.Fatal("cancel changed project")
	}
	v.Key(ui.Ctrl, ui.KeyZ)
	if len(m.project.Items) != 0 {
		t.Fatal("cancel changed history")
	}
	asset := filepath.Join(m.folder, "贴图.png")
	raw := assets.Icon()
	if err := os.WriteFile(asset, raw, 0600); err != nil {
		t.Fatal(err)
	}
	pt := ui.Point{X: prev.X + 10, Y: prev.Y + 10}
	if !v.DragFiles(pt) || !m.dropping.Peek() {
		t.Fatal("no drop target")
	}
	v.DragFilesOut()
	if m.dropping.Peek() {
		t.Fatal("drop highlight stuck")
	}
	if !v.DropFiles(pt, asset, filepath.Join(m.folder, "video.mp4")) || len(m.project.Items) != 0 || m.busy.Peek() != "" {
		t.Fatal("partial drop")
	}
	if !v.DropFiles(pt, asset) || len(m.project.Items) != 1 || m.canvas.item.Peek() != 0 || m.project.Items[0].Value != asset {
		t.Fatal("image drop failed")
	}
	music := filepath.Join(m.folder, "音乐.wav")
	writeTone(t, music)
	if !v.DropFiles(pt, music) || m.project.Music.Path != music || m.tab.Peek() != "配乐" || m.canvas.item.Peek() != -1 {
		t.Fatal("music drop failed")
	}
	v.Key(ui.Ctrl, ui.KeyZ)
	if m.project.Music.Path != "" || len(m.project.Items) != 1 {
		t.Fatal("drop undo")
	}
	m.draft = filepath.Join(m.folder, "演示.sze")
	v.Key(ui.Ctrl, ui.KeyS)
	if _, err := os.Stat(m.draft); err != nil || !m.saved.SameContent(m.project.Snapshot()) || !v.HasText("草稿已保存") {
		t.Fatal("draft save", m.notice.Peek(), err, v.Texts())
	}
}
