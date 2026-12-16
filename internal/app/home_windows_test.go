package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/media"
	"jietuluping/internal/movie"
	"jietuluping/internal/testkit"
	"jietuluping/internal/widget"
)

func homeClick(t *testing.T, v *ui.Tester, name string) {
	t.Helper()
	if err := v.Click(name); err != nil {
		t.Fatal(err, v.Texts())
	}
}

func TestRecordingHome(t *testing.T) {
	d := testStudioView(t)
	s := d.s
	j := newJob("video", "", s.cfg, mygo.Point{})
	defer j.stop()
	s.job = j
	j.recording.Store(true)
	s.updateTray("")
	d.items.Set([]media.Item{{Name: "示例.mp4"}, {Name: "示例.png"}})
	v := ui.NewTester(d.view, homeWidth, homeHeight)
	defer v.Close()
	v.Frame()
	if !v.HasText("录制中 · MP4") || v.HasText("开始录屏") || !v.HasText("打开文件") {
		t.Fatal(v.Texts())
	}
	if _, ok := v.Find("剪辑 示例.mp4"); !ok || !v.DragFiles(widget.Point(755, 128)) {
		t.Fatal("editor and drop target must remain available")
	}
	v.DragFilesOut()
	testkit.Snapshot(t, "recording-home", v.Image())
	homeClick(t, v, "暂停录制")
	if len(j.toggle) != 1 || j.ctx.Err() != nil {
		t.Fatal("home did not pause the current job")
	}
	<-j.toggle
	j.paused.Store(true)
	s.updateTray("")
	v.Resize(664, 480)
	v.SetScale(1.5)
	v.Frame()
	pause, ok := v.Find("继续录制")
	end, found := v.Find("停止并保存")
	if !ok || !found || pause.X+pause.W > end.X || end.W < 92 || !v.HasText("已暂停 · MP4") {
		t.Fatal("compact recording controls", pause, end, v.Texts())
	}
	testkit.Snapshot(t, "recording-paused", v.Image())
	homeClick(t, v, "继续录制")
	if len(j.toggle) != 1 {
		t.Fatal("resume missing")
	}
	j.paused.Store(false)
	s.updateTray("")
	v.Frame()
	homeClick(t, v, "停止并保存")
	if j.ctx.Err() == nil || s.active() != j {
		t.Fatal("stop must wait for the encoder")
	}
	j.saving.Store(true)
	s.updateTray("")
	v.Frame()
	if v.HasText("停止并保存") || !v.HasText("正在保存") || !v.HasText("打开文件") {
		t.Fatal("incorrect saving state", v.Texts())
	}
	s.job = nil
	s.updateTray("")
	v.Frame()
	if !v.HasText("开始录屏") || v.HasText("正在保存") {
		t.Fatal("capture actions did not recover", v.Texts())
	}
}

func TestHomeOptions(t *testing.T) {
	d := testStudioView(t)
	v := ui.NewTester(d.view, homeWidth, homeHeight)
	defer v.Close()
	homeClick(t, v, "录屏设置")
	for _, size := range [][3]float32{{homeWidth, homeHeight, 1}, {680, 510, 1.5}, {664, 480, 2}, {740, 552, 1.25}} {
		w, h := size[0], size[1]
		v.Resize(w, h)
		v.SetScale(size[2])
		v.Frame()
		start, ok := v.Find("开始录屏")
		panel, shown := v.Find("录屏设置")
		last, toggle := v.Find("切换鼠标指针")
		if !ok || !shown || !toggle || panel.Y < start.Y+start.H || panel.Y+panel.H > h+1 ||
			panel.X < 0 || panel.X+panel.W > w+1 || last.Y+last.H > h {
			t.Fatalf("%v start=%v panel=%v last control=%v", size, start, panel, last)
		}
		if w == 680 {
			testkit.Snapshot(t, "home-compact-options", v.Image())
		}
	}
	homeClick(t, v, "切换鼠标指针")
	homeClick(t, v, "全屏")
	homeClick(t, v, "GIF")
	o := d.s.config().Options
	if o.VideoArea != "full" || o.VideoCursor || o.ShotArea != "region" || o.Format != "png" ||
		!v.HasExactText("全屏 · GIF") || !v.HasExactText("录制 GIF") || !v.HasText("GIF 无声") || v.HasText("声音来源") {
		t.Fatal(o, v.Texts())
	}
	homeClick(t, v, "截图设置")
	if v.HasText("录屏范围") || !v.HasText("截图范围") {
		t.Fatal("one click should switch options", v.Texts())
	}
	homeClick(t, v, "自动复制截图")
	homeClick(t, v, "切换鼠标指针")
	o = d.s.config().Options
	if o.Copy || !o.ShotCursor || o.VideoCursor || o.VideoFormat != "gif" {
		t.Fatal("capture preferences mixed together", o)
	}
	v.Key(0, ui.KeyEscape)
	if v.HasText("截图范围") || d.page.Peek() != "home" {
		t.Fatal("Escape should just close the options", v.Texts())
	}
}

func TestHomeShortcuts(t *testing.T) {
	d := testStudioView(t)
	long := "Ctrl+Alt+Shift+PrintScreen"
	d.s.keys["shot"] = long
	d.s.keys["pause"] = "Ctrl+O"
	v := ui.NewTester(d.view, homeWidth, homeHeight)
	defer v.Close()
	if v.HasExactText(long) || v.HasExactText("Ctrl+O") || d.toolShortcut("edit") != "" || !v.HasExactText("Ctrl+Shift+F8") {
		t.Fatal("conflicting or oversized key label", v.Texts())
	}
	v.Resize(680, 510)
	if v.HasExactText("Ctrl+Shift+F8") || !v.HasExactText("开始录屏") {
		t.Fatal("compact mode should prioritize button labels", v.Texts())
	}
	v.Resize(1260, 760)
	if !v.HasExactText(long) {
		t.Fatal("custom key missing after resize", v.Texts())
	}
}

func TestHomeGallery(t *testing.T) {
	d := testStudioView(t)
	files := make([]media.Item, media.RecentLimit)
	for i := range files {
		files[i] = media.Item{Name: fmt.Sprintf("capture-%d.png", i), Size: 5123456789}
	}
	files[10].Name, files[20].Name, files[21].Name = "A.mp4", "B.mp4", "C.gif"
	d.items.Set(files)
	v := ui.NewTester(d.view, homeWidth, homeHeight)
	defer v.Close()
	for _, size := range [][3]int{{homeWidth, homeHeight, 8}, {1160, 820, 18}, {1920, 1032, 32}, {680, 510, 8}} {
		v.Resize(float32(size[0]), float32(size[1]))
		v.Frame()
		last := files[size[2]-1]
		btn, ok := v.Find("编辑 " + last.Name)
		if !ok || btn.Y+btn.H > float32(size[1]) || btn.X+btn.W > float32(size[0]) || len(d.visibleItems()) != size[2] {
			t.Fatal(size, "last button", btn, "visible items", len(d.visibleItems()))
		}
	}
	if _, shown := v.Find("A.mp4"); shown {
		t.Fatal("showed more thumbnails than fit")
	}
	homeClick(t, v, "MP4")
	if _, ok := v.Find("剪辑 A.mp4"); !ok || len(d.visibleItems()) != 2 {
		t.Fatal("filtered after truncating the list", v.Texts())
	}
	if err := v.RightClick("B.mp4"); err != nil || !v.HasExactText("剪辑") || !v.HasExactText("预览") {
		t.Fatal("missing video menu", err, v.Texts())
	}
	v.Key(0, ui.KeyEscape)
	homeClick(t, v, "A.mp4")
	v.Key(0, ui.KeyRight)
	if d.file.Peek().Name != "B.mp4" || !v.HasText("2 / 2") {
		t.Fatal("preview navigated outside the filter", v.Texts())
	}
	v.Key(0, ui.KeyEscape)
	if d.page.Peek() != "home" || d.filter.Peek() != ".mp4" {
		t.Fatal("lost home category on return")
	}
	homeClick(t, v, "GIF")
	if _, ok := v.Find("定位 C.gif"); !ok {
		t.Fatal("GIF should offer folder access")
	}
	homeClick(t, v, "查看全部")
	if !v.HasText("显示 1 项") || d.filter.Peek() != ".gif" {
		t.Fatal("history did not inherit filter", v.Texts())
	}
	homeClick(t, v, "全部")
	if !v.HasText("显示 40 项") {
		t.Fatal("full list should have no home limit", v.Texts())
	}
	v.Key(0, ui.KeyEscape)
	if d.page.Peek() != "home" || d.filter.Peek() != ".gif" || len(d.visibleItems()) != 1 {
		t.Fatal("history changed the home category", v.Texts())
	}
	d.suspend()
	d.open(false)
	v.Frame()
	if d.filter.Peek() != "all" {
		t.Fatal("a fresh session should show the newest capture")
	}
}

func TestHomeDrop(t *testing.T) {
	d := testStudioView(t)
	v := ui.NewTester(d.view, homeWidth, homeHeight)
	defer v.Close()
	p := widget.Point(755, 128)
	if !v.DragFiles(p) {
		t.Fatal("no drop target on editor tile")
	}
	v.Frame()
	if !v.HasText("松开鼠标") {
		t.Fatal("missing drop feedback")
	}
	v.DragFilesOut()
	v.Frame()
	if v.HasText("松开鼠标") {
		t.Fatal("drop feedback left behind")
	}
	dir := t.TempDir()
	mp4, draft, png := filepath.Join(dir, "测试 MP4.MP4"), filepath.Join(dir, "工程.sZe"), filepath.Join(dir, "a.png")
	if !movie.CanOpen(mp4) || !movie.CanOpen(draft) || movie.CanOpen(png) || movie.CanOpen("relative.mp4") {
		t.Fatal("wrong editor startup types")
	}
	if !v.DropFiles(p, mp4, draft) || !strings.Contains(d.toast.Peek(), "一个") {
		t.Fatal("multiple inputs must not silently open a single project", d.toast.Peek())
	}
	if !v.DropFiles(widget.Point(220, 350), png) || !strings.Contains(d.toast.Peek(), "MP4") || v.HasText("松开鼠标") {
		t.Fatal("unsupported drop", v.Texts())
	}
	d.goPage("settings")
	v.Frame()
	if v.DragFiles(p) {
		t.Fatal("drop handler should be scoped to the home screen")
	}
}
