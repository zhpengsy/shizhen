package movie

import (
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	edit "jietuluping/internal/editor"
	"jietuluping/internal/widget"
)

type assetRef string

type movieLibrary struct {
	open   *ui.Signal[bool]
	paths  *ui.Signal[[]string]
	saved  int
	narrow func() bool
	known  map[string]bool
}

func (l *movieLibrary) init() {
	l.open = ui.NewSignal(false)
	l.paths = ui.NewSignalFunc([]string(nil), slices.Equal[[]string])
	l.known = make(map[string]bool)
}

func mediaKind(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp4":
		return "film"
	case ".png", ".jpg", ".jpeg":
		return "image"
	case ".mp3", ".m4a", ".wav":
		return "music"
	}
	return ""
}

// Keep library imports even when the last instance is removed from a track.
// Snapshots share the unmodified slice while a recovery file is written.
func (l *movieLibrary) add(paths ...string) int {
	old := l.paths.Peek()
	var next []string
	for _, path := range paths {
		if path == "" || mediaKind(path) == "" {
			continue
		}
		key := strings.ToLower(filepath.Clean(path))
		if l.known[key] {
			continue
		}
		l.known[key] = true
		if next == nil {
			next = slices.Clone(old)
		}
		next = append(next, path)
	}
	if next == nil {
		return 0
	}
	l.paths.Set(next)
	return len(next) - len(old)
}

func (m *movieEditor) rememberMedia() {
	l := &m.library
	var paths []string
	for _, c := range m.project.Clips {
		paths = append(paths, c.Path)
		for _, x := range c.Layers() {
			if x.Kind == "image" {
				paths = append(paths, x.Value)
			}
		}
	}
	for _, x := range m.project.Items {
		if x.Kind == "image" {
			paths = append(paths, x.Value)
		}
	}
	l.add(append(paths, m.project.Music.Path)...)
}

func (m *movieEditor) importMedia() {
	m.pause()
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: m.win, Title: "导入素材", Multiple: true,
		Filters: []mygo.FileFilter{{Name: "视频、图片或音乐", Extensions: []string{"mp4", "png", "jpg", "jpeg", "wav", "mp3", "m4a"}}}})
	if err != nil {
		m.notice.Set(err.Error())
		return
	}
	if len(paths) > 0 {
		m.collect(paths)
	}
}

func (m *movieEditor) collect(paths []string) {
	if m.busy.Peek() != "" {
		return
	}
	for _, path := range paths {
		if !filepath.IsAbs(path) || mediaKind(path) == "" {
			m.notice.Set("支持导入 MP4、PNG、JPG、MP3、WAV 和 M4A")
			return
		}
	}
	if m.library.add(paths...) > 0 {
		m.output.Set("")
		m.notice.Set("")
		m.scheduleRecovery()
	} else {
		m.notice.Set("素材已在列表中")
	}
}

func (m *movieEditor) showInspector() {
	if m.library.narrow != nil && m.library.narrow() {
		m.library.open.Set(false)
	}
}

func (m *movieEditor) placeMedia(path string, at time.Duration) {
	if m.busy.Peek() != "" || m.closed || m.strip.drag != "" {
		return
	}
	m.pause()
	m.commitCaption(true)
	m.strip.clearRange()
	m.notice.Set("")
	at = min(m.strip.total, max(0, at))
	if mediaKind(path) == "film" {
		// Reuse the original metadata, never a cropped or muted instance.
		for _, c := range m.project.Clips {
			if strings.EqualFold(path, c.Path) {
				m.insertClip(edit.Clip{Path: path, Width: c.Width, Height: c.Height, Duration: c.Duration, Out: c.Duration, FPS: c.FPS, Volume: 100}, at)
				return
			}
		}
		m.loadAt([]string{path}, at)
		return
	}
	if len(m.project.Clips) == 0 {
		m.notice.Set("请先添加视频")
		return
	}
	m.seek(at)
	if mediaKind(path) == "image" {
		m.insertImage(path)
	} else {
		m.placeMusic(path, true)
	}
}

func (m *movieEditor) mediaPanel() {
	size := ui.Current().Size()
	l := &m.library
	l.narrow = func() bool { return size.Get().Width < 1090 }
	ui.Column().Hidden(func() bool { return !l.open.Get() || m.theater.Get() }).Disabled(func() bool { return m.busy.Get() != "" }).
		OnFileDrop(m.collect).Label("项目素材").Style(st.Width(func() float32 { return widget.Clamp(size.Get().Width*.18, 198, 252) }), st.Height(st.Fill), st.Radius(9), st.Background(cutPanel), st.Overflow(st.Clip)).Children(func() {
		ui.Row().Style(st.Height(44), st.Align(st.Center), st.Padding(0, 8, 0, 14), st.Gap(8)).Children(func() {
			ui.Text("素材库").Style(st.FontWeight(st.Semibold), st.FontSize(15))
			widget.Spacer()
			cutButton("add", "导入", "选择视频、图片或音乐", m.importMedia).Style(st.Background(cutTile))
			cutButton("close", "", "收起素材库", func() { l.open.Set(false) })
		})
		cutRule()
		ui.Column().Style(st.Height(0), st.Grow(1), st.Padding(9), st.Overflow(st.Scroll), st.Gap(6)).Children(func() {
			ui.DynamicOn(func() int { return len(l.paths.Get()) }, func(_ int) {
				for _, path := range l.paths.Peek() {
					name, kind := filepath.Base(path), mediaKind(path)
					ink := widget.Pick(kind == "film", cutBright, widget.Pick(kind == "music", st.Hex("#6be5c2"), st.Hex("#ffbc85")))
					row := widget.ClickRow("使用 "+name, func() { m.placeMedia(path, m.project.At) }).Tooltip(path + "\n点击插入到播放头，或拖到时间轴").Drag(assetRef(path))
					row.Style(st.Height(53), st.Background(cutTile), st.Padding(0, 9, 0, 9), st.Gap(9), st.Cursor(st.CursorGrab), st.Hover(st.Background(cutLine))).Children(func() {
						ui.Box().Style(st.Size(34), st.Radius(6), st.Background(cutBase), st.Align(st.Center), st.Justify(st.Center)).Children(func() { widget.Glyph(kind, 19, ink) })
						ui.Column().Style(st.Width(0), st.Grow(1), st.Gap(3)).Children(func() {
							ui.Text(name).Style(st.SingleLine(true), st.TextColor(cutLight))
							ui.Text(strings.ToUpper(strings.TrimPrefix(filepath.Ext(path), "."))).Style(st.TextColor(ink), st.FontSize(11))
						})
						widget.Glyph("add", 15, cutDim)
					})
				}
			})
		})
		ui.Text("拖到时间轴，或点击插入").Style(st.TextColor(cutDim), st.FontSize(12), st.Padding(10))
	})
}

func (s *movieStrip) dropTime(pt ui.Point) time.Duration {
	return min(s.total, max(0, s.at(pt.X-s.surface.Bounds().X)))
}

func (s *movieStrip) mediaMove(path assetRef, pt ui.Point) {
	if s.m.busy.Peek() != "" {
		return
	}
	s.dropping = true
	s.dropAt = s.dropTime(pt)
	if mediaKind(string(path)) == "film" {
		s.dropAt = s.m.project.Clips.SnapAt(s.dropAt)
	}
	s.playhead.Repaint()
}

func (s *movieStrip) mediaOver(_ assetRef, over bool) {
	if !over {
		s.dropping = false
		s.playhead.Repaint()
	}
}

func (s *movieStrip) mediaDrop(path assetRef, pt ui.Point) {
	s.dropping = false
	s.playhead.Repaint()
	s.m.placeMedia(string(path), s.dropTime(pt))
}

func (s *movieStrip) drawInsertion(p *ui.Painter, r ui.Rect) {
	if !s.dropping {
		return
	}
	x := r.X + s.x(s.dropAt)
	c := st.Hex("#66e4be")
	p.Fill(widget.Box(x-1, r.Y+18, 2, s.barY()-22), c, 1)
	b := widget.Box(widget.Clamp(x-50, r.X, r.X+r.W-100), r.Y, 100, 22)
	p.Fill(b, c, 4)
	widget.Label(p, b, movieTime(s.dropAt), 12, cutBase, true)
}
