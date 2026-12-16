package movie

import (
	"time"

	"github.com/egoist/mygo/ui/video"
)

func (m *movieEditor) pause() {
	if m.music != nil {
		m.music.Pause()
	}
	if m.clock != nil {
		m.clock.Stop()
		m.clock = nil
	}
	m.playing.Set(false)
	if p := m.player.Peek(); p != nil && p.Playing() {
		p.Pause()
	}
	m.canvas.repaint()
}

func (m *movieEditor) toggle() {
	if m.busy.Peek() != "" || len(m.project.Clips) == 0 || m.strip.drag != "" {
		return
	}
	if m.playing.Peek() {
		m.pause()
		return
	}
	m.commitCaption(true)
	if r := m.strip.activeRange(); r.hi > r.lo {
		if m.project.At < r.lo || m.project.At >= r.hi {
			m.project.Seek(r.lo)
		}
	} else if m.project.At >= m.project.Clips.Duration() {
		m.project.Seek(0)
	}
	m.playing.Set(true)
	m.syncPreview()
}

func (m *movieEditor) updateHead() {
	m.updatePosition()
	m.canvas.refresh()
}

func (m *movieEditor) updatePosition() {
	selected := m.project.Selected()
	changed := m.active.Peek() != selected
	if changed && m.canvas.item.Peek() < 0 {
		m.canvas.clearSelection()
	}
	m.active.Set(selected)
	m.head.Set(m.project.At)
	if m.seekWidth > 0 {
		m.progress.Repaint()
	}
	previous := m.strip.offset
	m.strip.follow()
	if changed || previous != m.strip.offset {
		m.strip.repaint()
	} else if m.strip.width > 0 {
		m.strip.playhead.Repaint()
	}
}

// Only one Media Foundation player is mounted. Reuse it for edits to the
// same source. Seeking a newly opened file must wait for its metadata.
func (m *movieEditor) syncPreview() {
	m.updateHead()
	t := &m.project
	i, at := t.Clips.Locate(t.At)
	if i < 0 || m.win == nil || m.closed {
		return
	}
	c := t.Clips[i]
	p := m.player.Peek()
	if p == nil || m.source != c.Path {
		if p != nil {
			p.Close()
		}
		next, err := video.Open(c.Path)
		if err != nil {
			m.player.Set(nil)
			m.pause()
			m.notice.Set("无法打开视频，请检查原文件")
			return
		}
		next.Pause()
		m.haveSeek = false
		m.source = c.Path
		m.player.Set(next)
		p = next
	}
	p.SetVolume(float64(c.Volume) / 100 * c.Fade(t.At-t.Clips[:i].Duration()))
	if p.Err() != nil {
		m.pause()
		m.notice.Set("无法播放此视频，请检查 Windows 媒体组件")
		return
	}
	if p.Duration() <= 0 {
		m.afterFrame(m.syncPreview)
		return
	}
	// The out point is exclusive, including when parked at the end.
	if at == c.Out {
		at = max(c.In, c.Out-time.Duration(float64(time.Second)/c.FPS/2))
	}
	if p.Rate() != c.Rate() {
		p.SetRate(c.Rate())
	}
	if !m.haveSeek || m.seekSource != c.Path || m.lastSeek != at || p.Ended() {
		p.Seek(at)
		m.lastSeek, m.seekSource, m.haveSeek = at, c.Path, true
	}
	if m.playing.Peek() {
		m.haveSeek = false
		p.Play()
		m.playMusic(true)
		m.afterFrame(m.tick)
	}
}

// Read the media clock rather than incrementing time on UI frames. MyGo's
// reactive Position signal updates only every 250 ms, too coarse for cuts.
func (m *movieEditor) afterFrame(fn func()) {
	if m.clock != nil {
		m.clock.Stop()
	}
	var timer *time.Timer
	timer = time.AfterFunc(time.Second/60, func() {
		m.win.Update(func() {
			if !m.closed && m.clock == timer {
				m.clock = nil
				fn()
			}
		})
	})
	m.clock = timer
}

func (m *movieEditor) tick() {
	if !m.playing.Peek() {
		return
	}
	t := &m.project
	i, _ := t.Clips.Locate(t.At)
	c := t.Clips[i]
	p := m.player.Peek()
	if p == nil || p.Err() != nil {
		m.pause()
		m.notice.Set("视频播放中断")
		return
	}
	pos := p.Position()
	start := t.Clips[:i].Duration()
	if r := m.strip.activeRange(); r.hi > r.lo && r.hi <= start+c.Len() &&
		(p.Ended() || pos >= c.Out || pos >= c.In+c.Source(r.hi-start)) {
		m.pause()
		t.Seek(r.lo)
		m.syncPreview()
		return
	}
	if p.Ended() || pos >= c.Out {
		t.Seek(start + c.Len())
		if i+1 == len(t.Clips) {
			m.pause()
			m.syncPreview()
			return
		}
		next := t.Clips[i+1]
		if !p.Ended() && next.Path == c.Path && next.In == c.Out {
			// A split without a removed range needs no seek or audio gap.
			p.SetVolume(float64(next.Volume) / 100 * next.Fade(0)).SetRate(next.Rate())
		} else {
			p.Pause()
			m.syncPreview()
			return
		}
	} else {
		t.Seek(start + min(c.Len()-1, c.Project(max(0, pos-c.In))))
		if c.FadeIn != 0 || c.FadeOut != 0 {
			p.SetVolume(float64(c.Volume) / 100 * c.Fade(t.At-start))
		}
	}
	m.playMusic(false)
	m.updateHead()
	m.afterFrame(m.tick)
}
