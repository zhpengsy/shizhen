package movie

import (
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	edit "jietuluping/internal/editor"
	"jietuluping/internal/widget"
)

func openMusic(path string) (*audio.Player, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	player, err := audio.OpenStream(f)
	if err != nil {
		f.Close()
		return nil, errors.New("无法解码配乐，请选择 MP3、WAV 或 AAC 格式的 M4A 文件")
	}
	return player, nil
}

func (m *movieEditor) chooseMusic() {
	if m.busy.Peek() != "" {
		return
	}
	m.pause()
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: m.win, Title: "添加背景音乐", Filters: []mygo.FileFilter{{Name: "音频", Extensions: []string{"mp3", "wav", "m4a"}}}})
	if err != nil {
		m.notice.Set(err.Error())
		return
	}
	if len(paths) == 0 {
		return
	}
	m.insertMusic(paths[0])
}

func (m *movieEditor) insertMusic(path string) { m.placeMusic(path, false) }

func (m *movieEditor) placeMusic(path string, usePlayhead bool) {
	p, err := openMusic(path)
	if err != nil {
		m.notice.Set(err.Error())
		return
	}
	if m.music != nil {
		m.music.Close()
	}
	m.music, m.musicPath = p, path
	m.switchTab("配乐")
	t := &m.project
	start := t.At
	if !usePlayhead && t.Music.Path != "" {
		start = t.Music.Start
	}
	if start >= t.Clips.Duration() {
		start = 0
	}
	if t.SetMusic(edit.Music{Path: path, Volume: 30, Start: start}) {
		m.edited()
	}
	m.syncMusic()
}

func (m *movieEditor) setMusic(path string, volume int) {
	if m.busy.Peek() != "" {
		return
	}
	bg := m.project.Music
	if path == "" {
		bg = edit.Music{}
	}
	bg.Path, bg.Volume = path, volume
	if m.project.SetMusic(bg) {
		m.edited()
		m.syncMusic()
	}
}

func (m *movieEditor) syncMusic() {
	bg := m.project.Music
	if m.musicPath != bg.Path {
		if m.music != nil {
			m.music.Close()
		}
		m.music, m.musicPath = nil, ""
		if bg.Path != "" {
			p, err := openMusic(bg.Path)
			if err != nil {
				m.notice.Set(err.Error())
				return
			}
			m.music, m.musicPath = p, bg.Path
		}
	}
	if m.music != nil {
		m.music.SetVolume(float64(bg.Volume) / 100)
	}
	m.strip.loadWave(bg.Path)
}

func (m *movieEditor) musicDuration() time.Duration {
	if m.music == nil {
		return 0
	}
	return m.music.Duration()
}

func (m *movieEditor) musicEnd() time.Duration {
	return m.project.Music.End(m.project.Clips.Duration(), m.musicDuration())
}

func (m *movieEditor) playMusic(seek bool) {
	if m.music == nil {
		return
	}
	bg, now := m.project.Music, m.project.At
	end := m.musicEnd()
	if now < bg.Start || now >= end {
		if m.music.Playing() {
			m.music.Pause()
		}
		return
	}
	gain := edit.Fade(now-bg.Start, end-bg.Start, bg.FadeIn, bg.FadeOut)
	m.music.SetVolume(float64(bg.Volume) / 100 * gain)
	if seek || !m.music.Playing() {
		m.music.Seek(bg.In + now - bg.Start)
		m.music.Play()
	}
}

func (m *movieEditor) musicPanel() {
	bg := m.project.Music

	if bg.Path != "" {
		ui.Text(filepath.Base(bg.Path)).Style(st.TextColor(cutLight), st.Padding(10), st.Background(cutTile), st.Radius(7), st.SingleLine(true)).Tooltip(bg.Path)
		m.volume(bg.Volume, true)
	}
	cutButton("music", widget.Pick(bg.Path == "", "添加音乐", "更换音乐"), "MP3、WAV、M4A", m.chooseMusic).Style(st.Background(widget.Pick(bg.Path == "", widget.Blue, cutTile)), st.Width(st.Fill))
	cutRule()
	if bg.Path != "" {
		m.musicFades(bg)
	} else {
		ui.Text("拖入 MP3、WAV 或 M4A 文件，从播放头处开始播放。拖动绿色音轨可调整位置和时长。").Style(st.FontSize(12), st.TextColor(cutDim))
	}
}
