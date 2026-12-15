package movie

import (
	"image"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/windows"

	edit "jietuluping/internal/editor"
	"jietuluping/internal/testkit"
)

// Only run against a generated fixture, in a fresh, hidden editor. Compare
// the same playback interval without including loading, posters or export.
func TestNativeEditorProfile(t *testing.T) {
	if !testkit.Native() || os.Getenv("SHIZHEN_EDITOR_PROFILE") != "1" {
		t.Skip("separate editor profiling process")
	}
	t.Logf("before opening media (MYGO_GPU=%q) %s", os.Getenv("MYGO_GPU"), testkit.WorkingSet())
	c, err := readClip(testMovie(t))
	if err != nil || c.Len() < 5*time.Second {
		t.Fatal("need demo video", err)
	}
	c.Volume = 0
	t.Log("after reading metadata", testkit.WorkingSet())
	opened := time.Now()
	m := newMovieEditor(t.TempDir())
	mygo.RunOnMain(func() {
		m.openWindow()
		m.project.Append(c)
		m.project.SetItem(-1, &edit.Item{Layer: edit.Layer{Kind: "text", Value: "拾帧 · 字幕预览", Rect: image.Rect(240, 390, 580, 462)}, Space: c.Bounds().Size(), End: c.Len()})
		m.changed()
	})
	defer m.win.Destroy()
	until := func(fn func() bool) {
		t.Helper()
		for range 500 {
			var ok bool
			mygo.RunOnMain(func() { ok = fn() })
			if ok {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("timed out")
	}
	until(func() bool { return m.player.Peek() != nil && m.player.Peek().Duration() > 0 })
	t.Log("loaded player", testkit.WorkingSet())
	for i := range 5 {
		if _, err = m.win.CapturePage(); err != nil {
			t.Fatal(err)
		}
		until(func() bool { return !m.strip.loading })
		if i == 0 {
			t.Log("first thumbnails since opening", time.Since(opened))
		}
	}
	t.Log("after rendering thumbnails", time.Since(opened), testkit.WorkingSet())
	cpu := func() time.Duration {
		var a, b, k, u windows.Filetime
		if err := windows.GetProcessTimes(windows.CurrentProcess(), &a, &b, &k, &u); err != nil {
			t.Fatal(err)
		}
		return time.Duration(int64(k.LowDateTime)+int64(u.LowDateTime)+(int64(k.HighDateTime)+int64(u.HighDateTime))<<32) * 100
	}
	mygo.RunOnMain(m.toggle)
	until(func() bool { return m.project.At >= time.Second/2 })
	var a, b runtime.MemStats
	runtime.ReadMemStats(&a)
	start := cpu()
	until(func() bool { return m.project.At >= 3500*time.Millisecond })
	used := cpu() - start
	runtime.ReadMemStats(&b)
	mygo.RunOnMain(m.pause)
	t.Logf("3s playback CPU %v, Go allocated %.2f MiB, %s", used, float64(b.TotalAlloc-a.TotalAlloc)/1048576, testkit.WorkingSet())
}

func BenchmarkTrackScrub(b *testing.B) {
	m := newMovieEditor("")
	defer m.close()
	c := edit.Clip{Path: "synthetic", Width: 1280, Height: 720, Duration: time.Second, Out: time.Second, FPS: 30}
	p := edit.Project{}
	for i := range 240 {
		start := time.Duration(i) * time.Second
		p.Clips = append(p.Clips, c)
		p.Items = append(p.Items, edit.Item{Layer: edit.Layer{Kind: "text", Value: "字幕", Rect: image.Rect(0, 0, 100, 20)}, Space: c.Bounds().Size(), Start: start, End: start + time.Second})
	}
	if !m.project.Restore(p) {
		b.Fatal("setup")
	}
	m.changed()
	v := ui.NewTester(m.view, 1160, 790)
	defer v.Close()
	v.Frame()
	m.strip.pointer(ui.PointerEvent{Kind: ui.PointerPress, X: stripEdge + 2, Y: 18})
	i := 0
	b.ReportAllocs()
	for b.Loop() {
		m.strip.pointer(ui.PointerEvent{Kind: ui.PointerMove, X: 50 + float32(i%1000), Y: 18})
		v.Frame()
		i++
	}
}
