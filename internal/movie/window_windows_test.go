package movie

import (
	"bytes"
	"image/png"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	edit "jietuluping/internal/editor"
	"jietuluping/internal/testkit"
)

func TestMovieControls(t *testing.T) {
	m := newMovieEditor(t.TempDir())
	defer m.close()
	clip := edit.Clip{Path: "测试录屏.mp4", Width: 1920, Height: 1080, FPS: 25, Duration: 10 * time.Second, Out: 10 * time.Second, Volume: 100}
	m.project.Append(clip)
	m.changed()
	v := ui.NewTester(m.view, 1120, 738)
	defer v.Close()
	if !v.HasText("导出") || !v.HasText("设为开头") {
		t.Fatal(v.Texts())
	}
	r, ok := v.Find("剪辑时间轴")
	if !ok || r.W < 900 {
		t.Fatalf("missing timeline %v", r)
	}
	point := func(x, y float32) ui.Point { return ui.Point{X: r.X + x, Y: r.Y + y} }
	v.ClickAt(point(stripEdge+(r.W-stripEdge-stripRight)/2, 22))
	v.Key(ui.Ctrl, ui.KeyB)
	if len(m.project.Clips) != 2 || m.project.At != 5*time.Second {
		t.Fatalf("split %#v", m.project)
	}
	v.Key(0, ui.KeyLeft)
	if m.project.Selected() != 0 {
		t.Fatal("step backwards across edit")
	}
	v.Key(0, ui.KeyDelete)
	if m.project.Clips.Duration() != 5*time.Second {
		t.Fatal("delete", m.project)
	}
	v.Key(ui.Ctrl, ui.KeyZ)
	v.Key(ui.Ctrl, ui.KeyY)
	if m.project.Clips[0].In != 5*time.Second {
		t.Fatal("redo")
	}
	v.Drag(point(stripEdge+4, 60), point(stripEdge+4+(r.W-stripEdge-stripRight)/5, 60))
	if m.project.Clips[0].In != 6*time.Second {
		t.Fatal("trim handle", m.project)
	}
	v.Key(ui.Ctrl, ui.KeyZ)
	if m.project.Clips[0].In != 5*time.Second {
		t.Fatal("drag must undo in one step")
	}
	if err := v.Click("放大时间轴"); err != nil || m.strip.zoom != 2 {
		t.Fatal("zoom", err)
	}
	v.Scroll(point(200, 50), 0, 60)
	if m.strip.offset <= 0 {
		t.Fatal("scroll")
	}
	if err := v.Click("适应窗口"); err != nil || m.strip.zoom != 1 || m.strip.offset != 0 {
		t.Fatal(err)
	}
	v.Resize(840, 590)
	v.Key(ui.Ctrl, ui.KeyZ)
	v.Frame()
	if control, ok := v.Find("片段后移"); !ok || control.Y+control.H > 351 {
		t.Fatalf("inspector clipped at minimum size %+v", control)
	}
	if preview, ok := v.Find("视频预览"); !ok || preview.H < 200 || preview.Y < 50 {
		t.Fatalf("preview collapsed at minimum size %+v", preview)
	}
	testkit.Snapshot(t, "movie-small", v.Image())
}

func TestNativeMovie(t *testing.T) {
	if !testkit.Native() {
		t.Skip("requires the native test loop")
	}
	src := testMovie(t)
	m := newMovieEditor(t.TempDir())
	mygo.RunOnMain(func() { m.openWindow(); m.dropFiles([]string{src}) })
	defer m.win.Destroy()
	if m.win.IsVisible() || m.win.Page() != nil {
		t.Fatal("expected hidden native editor")
	}
	until := func(what string, fn func() bool) {
		t.Helper()
		deadline := time.Now().Add(12 * time.Second)
		for time.Now().Before(deadline) {
			var ok bool
			mygo.RunOnMain(func() { ok = fn() })
			if ok {
				return
			}
			time.Sleep(25 * time.Millisecond)
		}
		mygo.RunOnMain(func() {
			t.Errorf("%s failed, notice %q busy %q playing %v, head %v, clip %d, thumbs %d", what, m.notice.Peek(), m.busy.Peek(), m.playing.Peek(), m.project.At, m.project.Selected(), len(m.strip.cache))
		})
		t.FailNow()
	}
	until("open", func() bool { return m.player.Peek() != nil && m.player.Peek().Duration() > 0 })
	mygo.RunOnMain(func() {
		m.player.Peek().SetMuted(true)
		m.seek(350 * time.Millisecond)
		m.action("split")
		m.seek(650 * time.Millisecond)
		m.action("split")
		m.step(-1)
		m.action("delete")
		m.changeVolume(65)
	})
	capture := func(name string) {
		t.Helper()
		b, err := m.win.CapturePage()
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		if name != "" {
			testkit.Snapshot(t, name, img)
		}
	}
	for range 4 {
		capture("")
		until("filmstrip", func() bool {
			for _, thumb := range m.strip.cache {
				if thumb != nil {
					return !m.strip.loading
				}
			}
			return false
		})
	}
	until("original audio waveform", func() bool { return !m.strip.scanning && len(m.strip.voices[src].peaks) > 0 })
	capture("video-editor")
	mygo.RunOnMain(func() {
		strip := &m.strip
		strip.pointer(ui.PointerEvent{Kind: ui.PointerPress, X: stripEdge + 6, Y: 20})
		for j := 0; j < 200; j++ {
			strip.pointer(ui.PointerEvent{Kind: ui.PointerMove, X: 30 + float32(j%150), Y: 20})
		}
		strip.pointer(ui.PointerEvent{Kind: ui.PointerRelease, X: strip.x(500 * time.Millisecond), Y: 20})
		_, want := m.project.Clips.Locate(m.project.At)
		if m.clock != nil || m.lastSeek != want || !m.haveSeek || m.project.Selected() != 1 {
			t.Errorf("scrub released at %v want %v", m.lastSeek, want)
		}
	})
	mygo.RunOnMain(func() {
		m.tool("text")
		m.caption.Set("拾帧 · 视频剪辑")
		m.setCaption()
	})
	mygo.RunOnMain(func() {
		if m.canvas.queue != nil || len(m.project.Items) != 1 {
			t.Error("caption should use native player surface")
		}
	})
	capture("movie-caption")
	mygo.RunOnMain(func() { m.action("undo"); m.switchTab("片段") })
	mygo.RunOnMain(func() {
		// Silence both clips. Leave the media clock active in the hidden window.
		m.changeVolume(0)
		m.seek(0)
		m.changeVolume(0)
		m.player.Peek().SetMuted(false)
		m.strip.selection.Set(cutRange{100 * time.Millisecond, 560 * time.Millisecond})
		m.strip.marked.Set(true)
		m.seek(560 * time.Millisecond)
		m.toggle()
	})
	until("preview crosses split", func() bool { return m.playing.Peek() && m.project.Selected() == 1 })
	until("preview finishes at selected boundary", func() bool { return !m.playing.Peek() && m.project.At == 100*time.Millisecond })
	mygo.RunOnMain(func() {
		m.strip.clearRange()
		m.seek(0)
		m.toggle()
	})
	until("skip deleted range", func() bool {
		return m.project.Selected() == 1 && m.player.Peek().Position() >= m.project.Clips[1].In
	})
	until("stop at end", func() bool { return !m.playing.Peek() && m.project.At == m.project.Clips.Duration() })
	mygo.RunOnMain(func() { m.action("undo"); m.action("undo") })
	mygo.RunOnMain(func() {
		if m.project.Selected() != 1 || len(m.project.Clips) != 2 || m.project.Clips[1].Volume != 65 {
			t.Error("edit", m.project)
		}
		m.exportAs(false)
	})
	until("export", func() bool { return m.cancel == nil && m.output.Peek() != "" })
	var path string
	mygo.RunOnMain(func() {
		path = m.output.Peek()
		if m.draft != "" || !m.dirty() {
			t.Error("exporting without a draft lost the unsaved edits warning")
		}
	})
	out, err := readClip(path)
	if err != nil || out.Duration < 600*time.Millisecond || out.Duration > 850*time.Millisecond {
		t.Fatal(out, err)
	}
}
