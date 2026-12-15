package movie

import (
	"context"
	"io"
	"math"
	"os"
	"time"

	"github.com/egoist/mygo/audio"
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/widget"
)

type movieWave struct {
	path      string
	cancel    context.CancelFunc
	peaks     []audio.Peak
	perSecond float64
}

// Keep at most 32K peak pairs, even for tracks of unknown duration. The
// waveform has its own decoder, so reading ahead cannot move the player.
func readWave(ctx context.Context, path string) movieWave {
	w := movieWave{path: path}
	f, err := os.Open(path)
	if err != nil {
		return w
	}
	defer f.Close()
	d, _, err := audio.NewDecoder(f)
	if err != nil {
		return w
	}
	if closer, ok := d.(io.Closer); ok {
		defer closer.Close()
	}
	ch, rate := d.Channels(), d.SampleRate()
	if ch < 1 || ch > 32 || rate < 1 || rate > 768000 {
		return w
	}
	const limit = 32768
	group := max(1, rate/200, int(d.Len()/limit)+1)
	buf := make([]float32, ch*2048)
	count := 0
	var peak audio.Peak
	for ctx.Err() == nil {
		n, err := d.Read(buf)
		for j := 0; j+ch <= n; j += ch {
			for _, x := range buf[j : j+min(ch, 2)] {
				if x == x {
					peak.Min = min(peak.Min, max(-1, x))
					peak.Max = max(peak.Max, min(1, x))
				}
			}
			count++
			if count == group {
				w.peaks = append(w.peaks, peak)
				peak = audio.Peak{}
				count = 0
				if len(w.peaks) == limit {
					for i := range limit / 2 {
						a, b := w.peaks[2*i], w.peaks[2*i+1]
						w.peaks[i] = audio.Peak{Min: min(a.Min, b.Min), Max: max(a.Max, b.Max)}
					}
					w.peaks = w.peaks[:limit/2]
					group *= 2
				}
			}
		}
		if err != nil || n == 0 {
			break
		}
	}
	if count > 0 {
		w.peaks = append(w.peaks, peak)
	}
	w.perSecond = float64(rate) / float64(group)
	return w
}

func (s *movieStrip) loadWave(path string) {
	if s.m.win == nil || s.wave.path == path {
		return
	}
	if s.wave.cancel != nil {
		s.wave.cancel()
	}
	s.wave = movieWave{path: path}
	if path == "" {
		return
	}
	ctx, cancel := context.WithCancel(s.ctx)
	s.wave.cancel = cancel
	go func() {
		defer cancel()
		w := readWave(ctx, path)
		if ctx.Err() != nil {
			return
		}
		s.m.win.Update(func() {
			if !s.m.closed && s.wave.path == path {
				s.wave = w
				s.repaint()
			}
		})
	}()
}

func (s *movieStrip) drawWave(p *ui.Painter, r, b ui.Rect, offset time.Duration, c st.Color) {
	s.paintWave(p, r, b, s.wave, offset, 1, c)
}

func (s *movieStrip) paintWave(p *ui.Painter, r, b ui.Rect, w movieWave, offset time.Duration, rate float64, c st.Color) {
	if len(w.peaks) == 0 {
		return
	}
	step := w.perSecond * rate / float64(s.scale())
	at := offset.Seconds() * w.perSecond
	mid := b.Y + b.H/2
	for x := max(r.X+stripEdge, b.X); x < min(b.X+b.W, r.X+r.W-stripRight); x += 3 {
		n := at + float64(x-b.X)*step
		from := max(0, int(n))
		to := min(len(w.peaks), max(from+1, int(math.Ceil(n+3*step))))
		if from >= to {
			break
		}
		var height float32
		for _, a := range w.peaks[from:to] {
			height = max(height, -a.Min, a.Max)
		}
		h := max(1, float32(math.Sqrt(float64(height)))*(b.H-4))
		p.Fill(widget.Box(x, mid-h/2, 2, h), c, 1)
	}
}

// Request visible sources one at a time. The cache is bounded even after
// browsing many files. Cache misses for silent videos are remembered too.
func (s *movieStrip) requestVoice(visible map[string]bool, path string) {
	if path == "" || s.scanning || s.m.win == nil || s.m.closed {
		return
	}
	capacity := max(24, len(visible))
	if len(s.voices) >= capacity {
		for k := range s.voices {
			if !visible[k] {
				delete(s.voices, k)
				if len(s.voices) < capacity {
					break
				}
			}
		}
		if len(s.voices) >= capacity {
			return
		}
	}
	s.scanning = true
	go func() {
		w := readWave(s.ctx, path)
		if s.ctx.Err() != nil {
			return
		}
		s.m.win.Update(func() {
			if s.m.closed {
				return
			}
			s.scanning = false
			s.voices[path] = w
			s.repaint()
		})
	}()
}
