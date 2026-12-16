package movie

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"

	"jietuluping/internal/capture"
	edit "jietuluping/internal/editor"
	"jietuluping/internal/testkit"
)

func TestTrackControls(t *testing.T) {
	m := newMovieEditor(t.TempDir())
	defer m.close()
	track := &m.project
	track.Append(edit.Clip{Path: "demo.mp4", Width: 640, Height: 360, Duration: 10 * time.Second, Out: 10 * time.Second, Volume: 100, FPS: 25})
	track.Seek(5 * time.Second)
	track.Split()
	track.Seek(2 * time.Second)
	m.newItem(edit.Layer{Kind: "text", Value: "跟着播放头", Rect: image.Rect(200, 200, 440, 250)})
	v := ui.NewTester(m.view, 1160, 790)
	defer v.Close()
	click := func(name string) {
		t.Helper()
		if err := v.Click(name); err != nil {
			t.Fatal(err, v.Texts())
		}
	}
	point := func(seconds float32, row int) ui.Point {
		r, _ := v.Find("剪辑时间轴")
		return ui.Point{X: r.X + stripEdge + (r.W-stripEdge-stripRight)*seconds/10, Y: r.Y + laneTop + float32(row)*laneHeight + 10}
	}
	near := func(got time.Duration, want float64) {
		t.Helper()
		if math.Abs(got.Seconds()-want) > .002 {
			t.Fatal(got, want)
		}
	}
	v.Drag(point(3, 0), point(4, 0))
	near(track.Items[0].Start, 3)
	near(track.Items[0].End, 6)
	v.Drag(point(5.97, 0), point(6.97, 0))
	near(track.Items[0].End, 7)
	v.Key(ui.Ctrl, ui.KeyZ)
	near(track.Items[0].End, 6)
	v.ClickAt(point(4, 0))
	v.Key(ui.Ctrl, ui.KeyB)
	if len(track.Items) != 2 || len(track.Clips) != 2 {
		t.Fatal("split wrong track", track.Items)
	}
	v.Key(0, ui.KeyDelete)
	if len(track.Items) != 1 || len(track.Clips) != 2 {
		t.Fatal("deleted video", track.Items)
	}
	near(track.Items[0].End, 4)
	click("转场")
	click("添加淡黑转场")
	if track.Clips[0].FadeOut != 500*time.Millisecond || track.Clips[1].FadeIn != 500*time.Millisecond {
		t.Fatal("transition")
	}
	testkit.Snapshot(t, "transitions", v.Image())
	click("导出")
	click("高清")
	click("60")
	click("1280")
	if !v.HasText("1280 × 720     ·     60 fps     ·     00:10.000") || track.Output != (edit.Output{}) {
		t.Fatal("export preview or unconfirmed settings", track.Output, v.Texts())
	}
	testkit.Snapshot(t, "output-settings", v.Image())
	click("恢复默认")
	click("取消")
	if track.Output != (edit.Output{}) {
		t.Fatal(track.Output)
	}
	m.newItem(edit.Layer{Kind: "image", Value: "本地.png", Rect: image.Rect(50, 20, 200, 170)})
	music := filepath.Join(m.folder, "背景.wav")
	writeTone(t, music)
	track.SetMusic(edit.Music{Path: music, Volume: 80})
	m.changed()
	v.Frame()
	v.Drag(point(.03, 2), point(.23, 2))
	near(track.Music.Start, .2)
	near(track.Music.In, .2)
	near(track.Music.Length, .8)
	v.Drag(point(.6, 2), point(2.6, 2))
	near(track.Music.Start, 2.2)
	near(track.Music.In, .2)
	v.Resize(840, 590)
	v.Frame()
	if s := &m.strip; s.firstLane()+s.rows() < len(s.lanes) {
		t.Fatal("resize hid the selected music track", s.firstLane(), s.rows(), len(s.lanes))
	}
	testkit.Snapshot(t, "tracks-small", v.Image())
	header, _ := v.Find("返回视频片段  Esc")
	panel, ok := v.Find("属性设置")
	if !ok {
		t.Fatal("missing properties")
	}
	v.Scroll(ui.Point{X: panel.X + 40, Y: panel.Y + 50}, 0, 350)
	if visible, ok := v.Find("返回视频片段  Esc"); !ok || visible.Y != header.Y {
		t.Fatal("property header lost after scrolling")
	}
	if reset, ok := v.Find("还原配乐范围"); !ok || reset.Y+reset.H > panel.Y+panel.H || reset.Y < panel.Y {
		t.Fatal("cannot reach lower controls", reset)
	}
	testkit.Snapshot(t, "tracks-scroll", v.Image())
	if r, ok := v.Find("视频预览"); !ok || r.H < 140 {
		t.Fatal("preview collapsed", r)
	}
	v.Key(0, ui.KeyDelete)
	if track.Music.Path != "" || len(track.Clips) != 2 {
		t.Fatal("wrong delete", track.Music)
	}
}

func writeTone(t *testing.T, path string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	samples := make([]float32, 48000)
	for i := range samples {
		if i >= 12000 {
			samples[i] = float32(.5 * math.Sin(440*2*math.Pi*float64(i)/48000))
		}
	}
	if err = audio.NewSound(48000, 1, samples).WriteWAV(f); err != nil {
		t.Fatal(err)
	}
}

func TestTrackExport(t *testing.T) {
	dir := t.TempDir()
	music := filepath.Join(dir, "music.wav")
	writeTone(t, music)
	w := readWave(t.Context(), music)
	if len(w.peaks) < 100 || w.peaks[0].Max != 0 || w.peaks[85].Max < .49 {
		t.Fatal("waveform", len(w.peaks))
	}
	c, err := readClip(testMovie(t))
	if err != nil {
		t.Fatal(err)
	}
	c.Volume = 0
	a, b := c, c
	a.Out = 500 * time.Millisecond
	b.In = a.Out
	a.FadeOut, b.FadeIn = 100*time.Millisecond, 100*time.Millisecond
	x := edit.Item{Layer: edit.Layer{Kind: "text", Value: "跨片段", Rect: image.Rect(40, 60, 140, 160)}, Space: image.Pt(640, 360), Start: 200 * time.Millisecond, End: 800 * time.Millisecond, To: image.Rect(400, 60, 500, 160)}
	p := edit.Project{Clips: edit.Track{a, b}, Items: []edit.Item{x}, Music: edit.Music{Path: music, Volume: 80, In: 250 * time.Millisecond, Start: 200 * time.Millisecond, Length: 600 * time.Millisecond, FadeIn: 150 * time.Millisecond, FadeOut: 150 * time.Millisecond}, Output: edit.Output{LongSide: 854, FPS: 30, Quality: 1, GIFFPS: 5}}
	path := filepath.Join(dir, "test.sze")
	if err = writeDraft(path, p); err != nil {
		t.Fatal(err)
	}
	saved, err := readDraft(path)
	if err != nil || !saved.SameContent(p) {
		t.Fatal(err, saved)
	}
	legacy, _ := json.Marshal(movieDraft{Version: 1, Project: edit.Project{Clips: edit.Track{c}}})
	if err = os.WriteFile(path, legacy, 0600); err != nil {
		t.Fatal(err)
	}
	if prev, err := readDraft(path); err != nil || prev.Clips[0] != c {
		t.Fatal("v1", prev, err)
	}
	opts := capture.RenderOptions{Raster: func(l edit.Layer, s image.Point) (*image.RGBA, error) {
		img := image.NewRGBA(image.Rectangle{Max: s})
		draw.Draw(img, img.Rect, image.NewUniform(color.RGBA{G: 255, A: 255}), image.Point{}, draw.Src)
		return img, nil
	}}
	out, err := exportMovie(t.Context(), dir, p, opts)
	if err != nil {
		t.Fatal(err)
	}
	got, err := readClip(out)
	if err != nil || got.Width != 854 || got.Height != 480 || math.Abs(got.FPS-30) > 2 {
		t.Fatal(err, got)
	}
	data, _ := os.ReadFile(out)
	levels := []float64{toneLevel(t, data, 40, 165), toneLevel(t, data, 235, 280), toneLevel(t, data, 410, 590), toneLevel(t, data, 760, 795), toneLevel(t, data, 870, 975)}
	t.Log("RMS", levels, "MP4", got.Width, got.Height, got.FPS)
	if levels[0] > .005 || levels[1] < .02 || levels[1] > .19 || levels[2] < .24 || levels[3] > .2 || levels[4] > .005 {
		t.Fatal("music timing", levels)
	}
	r, err := video.NewReader(out, video.ReaderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for _, ms := range []int{100, 350, 500, 670, 900} {
		at := time.Duration(ms) * time.Millisecond
		frame, _, err := r.Frame(at)
		if err != nil {
			t.Fatal(err)
		}
		pos := x.Position(at)
		xx := (pos.Min.X + 50) * frame.Width / 640 &^ 1
		yy := 110 * frame.Height / 360
		uv := frame.Planes[1][yy/2*frame.Strides[1]+xx:]
		green := uv[0] < 85 && uv[1] < 75
		if green != x.Active(at) {
			t.Errorf("overlay at %dms, UV %v", ms, uv[:2])
		}
	}
	opts.GIF = true
	out, err = exportMovie(t.Context(), dir, p, opts)
	if err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(out)
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil || len(g.Image) < 4 || len(g.Image) > 6 {
		t.Fatal("GIF frame rate", err)
	}
	// Cutting into the middle of a moving overlay must not restart it,
	// the backing track, or its fades. This segment crosses a split.
	opts.Start, opts.End = 350*time.Millisecond, 750*time.Millisecond
	out, err = exportMovie(t.Context(), dir, p, opts)
	if err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	g, err = gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	cs := 0
	for _, d := range g.Delay {
		cs += d
	}
	at := x.Position(opts.Start).Min
	first := color.RGBAModel.Convert(g.Image[0].At(at.X+50, at.Y+50)).(color.RGBA)
	if cs != 40 || first.G < 210 || first.R > 40 || first.B > 40 {
		t.Fatal("wrong GIF interval or motion offset", cs, first)
	}
	opts.GIF = false
	out, err = exportMovie(t.Context(), dir, p, opts)
	if err != nil {
		t.Fatal(err)
	}
	part, err := readClip(out)
	if err != nil || part.Duration < 360*time.Millisecond || part.Duration > 460*time.Millisecond {
		t.Fatal("wrong MP4 interval", part, err)
	}
	data, err = os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if rms := toneLevel(t, data, 50, 185); rms < .22 {
		t.Fatal("audio restarted inside range", rms)
	}
	if !p.SameContent(saved) {
		t.Fatal("range export mutated project")
	}
	opts.Start = opts.End
	if _, err = exportMovie(t.Context(), dir, p, opts); err == nil {
		t.Fatal("empty interval exported")
	}
}

func TestMovieSingleFrame(t *testing.T) {
	dir := t.TempDir()
	c, err := readClip(testMovie(t))
	if err != nil {
		t.Fatal(err)
	}
	// An unavailable file outside the selected range must not be opened.
	skipped := c
	skipped.Path = filepath.Join(dir, "missing.mp4")
	p := edit.Project{Clips: edit.Track{skipped, c, skipped}}
	width := time.Duration(math.Round(float64(time.Second) / c.FPS))
	opts := capture.RenderOptions{Start: c.Len(), End: c.Len() + width}
	out, err := exportMovie(t.Context(), dir, p, opts)
	if err != nil {
		t.Fatal(err)
	}
	part, err := readClip(out)
	if err != nil || part.Duration <= 0 || part.Duration > width+50*time.Millisecond {
		t.Fatal("one frame MP4", part, err)
	}
	opts.GIF = true
	out, err = exportMovie(t.Context(), dir, p, opts)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil || len(g.Image) != 1 || g.Delay[0] != max(2, int(math.Round(width.Seconds()*100))) {
		t.Fatal("one frame GIF", err)
	}
	t.Log("frame", width, "MP4", part.Duration, "GIF", g.Delay[0]*10, "ms")
}
