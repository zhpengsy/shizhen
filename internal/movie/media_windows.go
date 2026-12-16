package movie

import (
	"path/filepath"
	"slices"
	"strconv"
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
	open      *ui.Signal[bool]
	paths     *ui.Signal[[]string]
	saved     int
	narrow    func() bool
	known     map[string]bool
	covers    map[string]ui.Element
	durations map[string]time.Duration
}

func (l *movieLibrary) init() {
	l.open = ui.NewSignal(false)
	l.paths = ui.NewSignalFunc([]string(nil), slices.Equal[[]string])
	l.known = make(map[string]bool)
	l.covers = make(map[string]ui.Element)
	l.durations = make(map[string]time.Duration)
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
		l.durations[c.Path] = c.Duration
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
	m.propertiesOpen.Set(true)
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
	over := ui.NewSignal(false)
	ui.Column().Hidden(func() bool { return !l.open.Get() || m.theater.Get() }).Disabled(func() bool { return m.busy.Get() != "" }).
		OnFileDrop(m.collect).OnFileDragOver(over.Set).Label("项目素材").
		Style(st.Width(func() float32 { return widget.Clamp(size.Get().Width*.194, 211, 284) }),
			st.Height(st.Fill), st.Radius(12), st.Background(cutPanel), st.Overflow(st.Clip)).Children(func() {
		ui.Row().Style(st.Height(44), st.NoShrink(true), st.Align(st.Center), st.Padding(0, 8, 0, 14), st.Gap(7)).Children(func() {
			ui.Text("项目素材").Style(st.FontWeight(st.Semibold), st.FontSize(15))
			ui.Text(func() string { return strconv.Itoa(len(l.paths.Get())) }).Style(st.TextColor(cutDim), st.FontSize(12))
			widget.Spacer()
			cutButton("close", "", "收起素材库", func() { l.open.Set(false) })
		})
		cutRule()
		editorButton("import", "导入素材", "导入视频、图片或音乐到素材库", cutStrong, m.importMedia).
			Label("导入").Style(st.Background(cutSelected), st.Hover(st.Background(widget.Pair("#e3dcff", "#46366f"))), st.Height(34), st.Margin(10, 12, 4, 12))
		ui.Column().Style(st.Height(0), st.Grow(1), st.Padding(4, 9, 4, 9), st.Overflow(st.Scroll), st.Gap(2)).Children(func() {
			ui.Dynamic(func() {
				clear(l.covers)
				for _, path := range l.paths.Get() {
					m.mediaRow(path)
				}
			})
		})
		ui.Text("点击插入，或拖到时间轴").Style(st.TextColor(cutDim), st.FontSize(12), st.Padding(10, 14, 12, 14))
		ui.Show(over.Get, func() {
			ui.Column().Style(st.Position(st.Absolute), st.Top(3), st.Left(3), st.Bottom(3), st.Right(3),
				st.Radius(10), st.Align(st.Center), st.Justify(st.Center), st.Gap(8), st.BorderWidth(2), st.BorderColor(cutAccent),
				st.Background(st.LightDark(st.RGBA(244, 240, 255, .96), st.RGBA(45, 36, 72, .96)))).Children(func() {
				widget.Glyph("import", 28, cutAccent)
				ui.Text("松开加入素材库").Style(st.TextColor(cutStrong), st.FontWeight(st.Semibold))
			})
		})
	})
}

func (m *movieEditor) mediaRow(path string) {
	name, kind := filepath.Base(path), mediaKind(path)
	bg, ink := cutVideo, widget.Link
	switch kind {
	case "music":
		bg, ink = cutMusicTrack, cutTeal
	case "image":
		bg, ink = cutImageTrack, cutImageInk
	}
	row := widget.ClickRow("使用 "+name, func() { m.placeMedia(path, m.project.At) }).Tooltip(path + "\n点击插入到播放头，或拖到时间轴").Drag(assetRef(path))
	row.Style(st.Height(48), st.Padding(0, 6, 0, 6), st.Gap(8), st.Cursor(st.CursorGrab), st.Hover(st.Background(cutTile))).Children(func() {
		m.library.covers[path] = ui.Box().Style(st.Size(60, 36), st.Radius(6), st.Background(bg), st.Overflow(st.Clip)).
			Draw(func(p *ui.Painter, r ui.Rect) {
				if cover := m.mediaCover(path, kind); cover != nil {
					p.Clip(r, 6, func() { p.Image(cover, r, widget.Pick(kind == "image", ui.Contain, ui.Cover)) })
					return
				}
				p.Icon(widget.Vectors()[kind], widget.Box(r.X+20, r.Y+8, 20, 20), ink)
			})
		ui.Column().Style(st.Width(0), st.Grow(1), st.Gap(4)).Children(func() {
			ui.Text(name).Style(st.SingleLine(true), st.FontWeight(st.Semibold))
			ext := strings.ToUpper(strings.TrimPrefix(filepath.Ext(path), "."))
			ui.Text(func() string {
				if kind == "film" {
					m.revision.Get()
					if duration := m.library.durations[path]; duration > 0 {
						d := movieTime(duration)
						return ext + "  ·  " + d[:len(d)-4]
					}
				}
				return ext
			}).Style(st.TextColor(cutDim), st.FontSize(12), st.SingleLine(true))
		})
		widget.Glyph("add", 16, cutDim)
	})
}

// Read existing thumbnails by reference. A library row never creates a
// second decoder or holds onto the original image after eviction.
func (m *movieEditor) mediaCover(path, kind string) *ui.Bitmap {
	if kind == "image" {
		return m.canvas.art[path]
	}
	if kind == "film" {
		for _, k := range m.strip.order {
			if k.path == path && !k.visual.HasVisual() && m.strip.cache[k] != nil {
				return m.strip.cache[k]
			}
		}
	}
	return nil
}

func (l *movieLibrary) refreshCover(path string) {
	if box, ok := l.covers[path]; ok {
		box.Repaint()
	}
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
	c := cutTeal
	p.Fill(widget.Box(x-1, r.Y+18, 2, s.barY()-22), c, 1)
	b := widget.Box(widget.Clamp(x-50, r.X, r.X+r.W-100), r.Y, 100, 22)
	p.Fill(b, c, 4)
	widget.Label(p, b, movieTime(s.dropAt), 12, cutBase, true)
}
