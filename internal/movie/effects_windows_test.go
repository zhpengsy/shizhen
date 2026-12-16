package movie

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"

	"jietuluping/assets"
	edit "jietuluping/internal/editor"
	"jietuluping/internal/testkit"
	"jietuluping/internal/widget"
)

// Reopen a saved project, including a separate WAV, then export both formats.
// This only reads generated test fixtures and never starts sound playback.
func TestNativeProject(t *testing.T) {
	if !testkit.Native() {
		t.Skip("requires a native event loop")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "拾帧操作演示.mp4")
	input, err := os.ReadFile(testMovie(t))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(src, input, 0600); err != nil {
		t.Fatal(err)
	}
	c, err := readClip(src)
	if err != nil {
		t.Fatal(err)
	}
	theme := filepath.Join(dir, "示例音乐.wav")
	f, err := os.Create(theme)
	if err != nil {
		t.Fatal(err)
	}
	samples := make([]float32, 44100*8)
	for k := range samples {
		s := float64(k) / 44100
		samples[k] = float32(.8 * math.Sin(880*math.Pi*s) * math.Exp(-math.Mod(6*s, 1)*2) * (.6 + .4*math.Cos(s*11)))
	}
	if err = audio.NewSound(44100, 1, samples).WriteWAV(f); err != nil {
		t.Fatal(err)
	}
	f.Close()
	a, b := c, c
	a.Out = c.Duration / 4
	b.In, b.Out, b.Speed, b.Volume = a.Out, 3*c.Duration/4, 150, 70
	w, h := c.Width, c.Height
	layers := edit.Layers{
		{Kind: "mosaic", Rect: image.Rect(w*70/100, h*51/100, w*92/100, h*56/100)},
	}
	b.Overlays = &layers
	a.FadeOut, b.FadeIn = a.Len()/6, a.Len()/6
	icon := filepath.Join(dir, "拾帧图标.png")
	raw := assets.Icon()
	if err = os.WriteFile(icon, raw, 0600); err != nil {
		t.Fatal(err)
	}
	end := a.Len() + b.Len()
	project := edit.Project{Clips: edit.Track{a, b}, Music: edit.Music{Path: theme, Volume: 25, Start: end / 10, In: end / 12, FadeIn: end / 8, FadeOut: end / 8}, At: a.Len() + b.Len()/5,
		Items: []edit.Item{
			{Layer: edit.Layer{Kind: "text", Value: "拾帧 · 录屏设置", Color: "#ffdc56", Font: "Microsoft YaHei", Rect: image.Rect(w/4, h*79/100, w*3/4, h*91/100)}, Start: end / 4, End: end * 4 / 5, Space: c.Bounds().Size()},
			{Layer: edit.Layer{Kind: "image", Value: icon, Rect: image.Rect(w*7/8, h*5/8, w*7/8+48, h*5/8+48)}, Space: c.Bounds().Size(), Start: end / 8, End: end * 7 / 8, To: image.Rect(w*7/8, h*6/8, w*7/8+54, h*6/8+54)},
		}}
	draft := filepath.Join(dir, "演示.sze")
	if err = writeDraft(draft, project); err != nil {
		t.Fatal(err)
	}
	m := newMovieEditor(dir)
	mygo.RunOnMain(func() { m.openWindow(); m.loadDraft(draft) })
	defer m.win.Destroy()
	until := func(fn func() bool) {
		t.Helper()
		end := time.Now().Add(28 * time.Second)
		for time.Now().Before(end) {
			var ready bool
			mygo.RunOnMain(func() { ready = fn() })
			if ready {
				return
			}
			time.Sleep(time.Millisecond * 30)
		}
		mygo.RunOnMain(func() { t.Errorf("operation failed: %q %q", m.notice.Peek(), m.busy.Peek()) })
		t.FailNow()
	}
	until(func() bool {
		return m.canvas.bitmap != nil && m.canvas.art[icon] != nil && m.music != nil && m.player.Peek() != nil && len(m.strip.wave.peaks) > 0
	})
	mygo.RunOnMain(func() { m.pickItem(0) })
	var data []byte
	for range 5 {
		data, err = m.win.CapturePage()
		if err != nil {
			t.Fatal(err)
		}
		until(func() bool { return !m.strip.loading })
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	testkit.Snapshot(t, "project", img)
	// Move a real caption while the pointer is still held. The yellow glyphs
	// must move too, and the entire drag must have exactly one undo record.
	var x, y, dy float32
	mygo.RunOnMain(func() {
		item := m.project.Items[0]
		b := m.canvas.itemBox(item, item.Rect)
		x, y, dy = b.X+b.W/2, b.Y+b.H/2, b.H*2
		m.canvas.pointer(ui.PointerEvent{Kind: ui.PointerPress, X: x, Y: y})
		for i := 1; i <= 24; i++ {
			m.canvas.pointer(ui.PointerEvent{Kind: ui.PointerMove, X: x, Y: y - dy*float32(i)/24})
		}
	})
	titleY := func(img image.Image) int {
		hist := make([]int, img.Bounds().Dy())
		for y := 0; y < len(hist)/2+40; y++ {
			for x := img.Bounds().Dx() / 4; x < img.Bounds().Dx()/2; x++ {
				r, g, b, _ := img.At(x, y).RGBA()
				if r>>8 > 190 && g>>8 > 165 && b>>8 < 145 && r > b+75*256 {
					hist[y]++
				}
			}
		}
		best := -1
		for y, count := range hist {
			if count > 5 && (best < 0 || count > hist[best]) {
				best = y
			}
		}
		return best
	}
	before := titleY(img)
	moved := -1
	for range 12 {
		frame, e := m.win.CapturePage()
		if e != nil {
			t.Fatal(e)
		}
		preview, e := png.Decode(bytes.NewReader(frame))
		if e != nil {
			t.Fatal(e)
		}
		moved = titleY(preview)
		if moved >= 0 && moved < before-15 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if moved < 0 || moved >= before-15 {
		t.Fatalf("caption pixels did not follow drag, rows %d -> %d", before, moved)
	}
	mygo.RunOnMain(func() {
		m.canvas.pointer(ui.PointerEvent{Kind: ui.PointerRelease, X: x, Y: y - dy})
		if m.project.Items[0].Rect == project.Items[0].Rect {
			t.Error("drag not committed")
		}
		m.action("undo")
		if m.project.CanUndo() || m.project.Items[0] != project.Items[0] {
			t.Error("drag not restored")
		}
	})
	// Exercise the same file destination and settings path as the dialog.
	folder := filepath.Join(dir, "成片")
	captureWindow := func(name string) {
		t.Helper()
		data, err := m.win.CapturePage()
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		testkit.Snapshot(t, name, img)
	}
	mygo.RunOnMain(func() { m.switchTab("片段"); m.toggleTheater() })
	captureWindow("editor-preview")
	mygo.RunOnMain(m.toggleTheater)
	captureWindow("editor-main")
	mygo.RunOnMain(func() {
		m.library.open.Set(true)
		m.rangeTool()
		m.strip.pointer(ui.PointerEvent{Kind: ui.PointerPress, X: m.strip.x(end / 5), Y: 62})
		m.strip.pointer(ui.PointerEvent{Kind: ui.PointerRelease, X: m.strip.x(end * 3 / 5), Y: 62})
		if !m.strip.marked.Peek() {
			t.Error("missing range")
		}
	})
	captureWindow("editor-range")
	var excerpt cutRange
	var saved edit.Project
	mygo.RunOnMain(func() {
		excerpt = m.strip.activeRange()
		saved = m.project.Snapshot()
		m.openExport()
	})
	captureWindow("excerpt")
	mygo.RunOnMain(func() {
		m.confirmExport(true, folder, edit.Output{GIFFPS: 15}, excerpt)
	})
	until(func() bool { return m.cancel == nil })
	mygo.RunOnMain(func() {
		if filepath.Ext(m.output.Peek()) != ".gif" || m.strip.activeRange() != excerpt || m.project.At != saved.At || !m.project.SameContent(saved) {
			t.Error("selection export changed project", m.output.Peek(), m.notice.Peek())
		}
	})
	mygo.RunOnMain(func() { m.library.open.Set(false); m.strip.clearRange() })
	for _, asGIF := range []bool{false, true} {
		mygo.RunOnMain(m.openExport)
		if !asGIF {
			captureWindow("editor-export")
		}
		mygo.RunOnMain(func() {
			out := m.project.Output
			out.Quality = 1
			m.confirmExport(asGIF, folder, out, cutRange{})
		})
		until(func() bool { return m.cancel == nil })
		var path, note string
		mygo.RunOnMain(func() {
			path, note = m.output.Peek(), m.notice.Peek()
			if !m.dirty() {
				t.Error("export marked an unsaved project as saved")
			}
		})
		if filepath.Dir(path) != folder || filepath.Ext(path) != widget.Pick(asGIF, ".gif", ".mp4") {
			t.Fatal(note)
		}
		if !asGIF {
			clip, err := readClip(path)
			t.Log("render", clip.Duration, "expected", project.Clips.Duration())
			if diff := clip.Duration - project.Clips.Duration(); err != nil || diff > 110*time.Millisecond || diff < -110*time.Millisecond {
				t.Fatal(clip, err)
			}
		}
	}
}

func TestEffectControls(t *testing.T) {
	m := newMovieEditor(t.TempDir())
	defer m.close()
	m.project.Append(edit.Clip{Path: "测试视频.mp4", Width: 640, Height: 360, FPS: 30, Duration: 12 * time.Second, Out: 12 * time.Second, Volume: 100})
	m.changed()
	v := ui.NewTester(m.view, 1120, 738)
	defer v.Close()
	click := func(name string) {
		t.Helper()
		if err := v.Click(name); err != nil {
			t.Fatal(name, err, v.Texts())
		}
	}
	click("2×")
	if m.project.Clips.Duration() != 6*time.Second {
		t.Fatal("rate")
	}
	click("马赛克")
	box, ok := v.Find("视频预览")
	if !ok {
		t.Fatal("preview")
	}
	pt := func(x, y float32) ui.Point { return ui.Point{X: box.X + box.W*x, Y: box.Y + box.H*y} }
	v.Drag(pt(.25, .25), pt(.5, .55))
	layers := func() edit.Layers { return m.project.Clips[0].Layers() }
	if len(layers()) != 1 || layers()[0].Kind != "mosaic" {
		t.Fatal(layers(), m.canvas.mode.Peek())
	}
	before := layers()[0].Rect
	v.Drag(pt(.36, .4), pt(.46, .5))
	if layers()[0].Rect.Min.X <= before.Min.X || layers()[0].Rect.Size() != before.Size() {
		t.Fatal(layers())
	}
	click("字幕")
	m.caption.Set("拾帧字幕")
	v.Frame()
	click("添加字幕")
	if len(layers()) != 1 || len(m.project.Items) != 1 || m.project.Items[0].Value != "拾帧字幕" || m.project.Items[0].End != 3*time.Second {
		t.Fatal("caption", m.project.Items)
	}
	click("黄色")
	click("描边")
	click("宋体")
	title := m.project.Items[0]
	if title.Color != "#ffdc56" || !title.Outline || title.Font != "SimSun" {
		t.Fatal(title)
	}
	click("终点")
	if m.project.Items[0].To != title.Rect {
		t.Fatal("keyframe", m.project.Items)
	}
	box, _ = v.Find("视频预览")
	b := m.canvas.itemBox(title, title.Rect)
	at := ui.Point{X: box.X + b.X + b.W/2, Y: box.Y + b.Y + b.H/2}
	v.Drag(at, ui.Point{X: at.X, Y: at.Y - 40})
	if x := m.project.Items[0]; x.To.Min.Y >= title.Rect.Min.Y || x.Rect != title.Rect {
		t.Fatal("end key", x)
	}
	click("裁剪")
	v.Drag(pt(.2, .15), pt(.85, .85))
	if m.project.Clips[0].Crop.Empty() {
		t.Fatal("crop")
	}
	click("还原裁剪")
	if !m.project.Clips[0].Crop.Empty() {
		t.Fatal("reset")
	}
	testkit.Snapshot(t, "movie-layers", v.Image())
	click("配乐")
	if !v.HasText("添加音乐") {
		t.Fatal("music")
	}
}

func TestMovieDraft(t *testing.T) {
	c, err := readClip(testMovie(t))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	asset := filepath.Join(dir, "贴图.png")
	raw := assets.Icon()
	if err = os.WriteFile(asset, raw, 0600); err != nil {
		t.Fatal(err)
	}
	var timeline edit.Timeline
	timeline.Append(c)
	timeline.SetSpeed(150)
	timeline.SetLayer(-1, &edit.Layer{Kind: "image", Value: asset, Rect: image.Rect(70, 70, 135, 135)})
	timeline.Seek(300 * time.Millisecond)
	timeline.Split()
	timeline.SetCrop(image.Rect(0, 0, 324, 162))
	path := filepath.Join(dir, "工程草稿.sze")
	if err = writeDraft(path, timeline.Snapshot()); err != nil {
		t.Fatal(err)
	}
	p, err := readDraft(path)
	if err != nil || !reflect.DeepEqual(p, timeline.Snapshot()) {
		t.Fatal("round trip", p, err)
	}
	if err = writeDraft(c.Path, p); err == nil {
		t.Fatal("accepted video destination")
	}
	os.Remove(asset)
	if _, err = readDraft(path); err == nil {
		t.Fatal("missing image")
	}
	if err = os.WriteFile(path, []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = readDraft(path); err == nil {
		t.Fatal("bad draft")
	}
}
