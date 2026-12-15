package capture

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/aac"
	_ "github.com/egoist/mygo/audio/mp3"
	"jietuluping/internal/editor"
)

// Each stream keeps a small decoded block. Advance in source samples for
// every output sample so clip rate, decoder rate and output rate may differ.
type mixStream struct {
	file             *os.File
	dec              audio.Decoder
	buf              []float32
	ch, offset, used int
	cur, next        [2]float32
	phase, ratio     float64
	gain             float32
	start, end       int64
	fadeIn, fadeOut  time.Duration
	eof              bool
}

func openMix(path string, at time.Duration, rate float64, volume int, optional bool) (*mixStream, error) {
	if path == "" || volume == 0 {
		return nil, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	d, _, err := audio.NewDecoder(f)
	if err != nil {
		f.Close()
		// MyGo currently reports a video-only movie using a plain error.
		// An unsupported codec must fail the export, never silently lose sound.
		if optional && err.Error() == "mp4: no sound track" {
			return nil, nil
		}
		return nil, fmt.Errorf("无法解码 %s 的声音，%w", filepath.Base(path), err)
	}
	s := &mixStream{file: f, dec: d, ch: d.Channels(), gain: float32(volume) / 100, ratio: rate * float64(d.SampleRate()) / sampleRate}
	if s.ch < 1 || s.ch > 32 || d.SampleRate() < 1 || d.SampleRate() > 768000 {
		s.close()
		return nil, errors.New("音频采样参数无效")
	}
	s.buf = make([]float32, s.ch*4096)
	if at > 0 {
		frame := int64(at.Seconds() * float64(d.SampleRate()))
		if d.Len() >= 0 && frame >= d.Len() {
			s.close()
			return nil, nil
		}
		if err = d.SetPosition(frame); err != nil {
			s.close()
			return nil, err
		}
	}
	s.cur, err = s.read()
	if err == nil {
		s.next, err = s.read()
	}
	if err != nil {
		s.close()
		return nil, err
	}
	return s, nil
}
func (s *mixStream) close() {
	if s == nil {
		return
	}
	if c, ok := s.dec.(io.Closer); ok {
		c.Close()
	}
	s.file.Close()
}
func (s *mixStream) read() ([2]float32, error) {
	if s.offset >= s.used {
		if s.eof {
			return [2]float32{}, nil
		}
		n, err := s.dec.Read(s.buf)
		if err != nil && err != io.EOF {
			return [2]float32{}, err
		}
		s.eof = err == io.EOF
		if n == 0 && s.eof {
			return [2]float32{}, nil
		}
		if n < s.ch || n%s.ch != 0 {
			return [2]float32{}, io.ErrUnexpectedEOF
		}
		s.offset, s.used = 0, n
	}
	x := s.offset
	s.offset += s.ch
	return [2]float32{s.buf[x], s.buf[x+min(1, s.ch-1)]}, nil
}
func (s *mixStream) rangeAt(from, to, in, out time.Duration) {
	s.start, s.end = from.Nanoseconds()/100*sampleRate/ticksPerSecond, to.Nanoseconds()/100*sampleRate/ticksPerSecond
	s.fadeIn, s.fadeOut = in, out
}
func sampleTime(n int64) time.Duration {
	return time.Duration(n/sampleRate)*time.Second + time.Duration(n%sampleRate)*time.Second/sampleRate
}
func (s *mixStream) mix(dst []float32, at int64) error {
	if s == nil {
		return nil
	}
	// Intersect the buffer with the audible interval before reading. Leading
	// silence must not consume source samples.
	lo, hi := max(0, s.start-at), min(int64(len(dst)/2), s.end-at)
	for i := lo; i < hi; i++ {
		gain := s.gain
		if s.fadeIn != 0 || s.fadeOut != 0 {
			gain *= float32(editor.Fade(sampleTime(at+i-s.start), sampleTime(s.end-s.start), s.fadeIn, s.fadeOut))
		}
		for channel := range 2 {
			v := s.cur[channel] + (s.next[channel]-s.cur[channel])*float32(s.phase)
			dst[2*int(i)+channel] += v * gain
		}
		s.phase += s.ratio
		for s.phase >= 1 {
			s.phase--
			s.cur = s.next
			var err error
			s.next, err = s.read()
			if err != nil {
				return err
			}
		}
	}
	return nil
}

type movieMixer struct {
	bg      *mixStream
	written int64
	pcm     [4096]float32
}

func (m *movieMixer) writeUntil(s *mfSink, voice *mixStream, end int64) error {
	until := end * sampleRate / ticksPerSecond
	for m.written < until {
		n := min(until-m.written, int64(len(m.pcm)/2))
		buf := m.pcm[:2*n]
		clear(buf)
		if err := voice.mix(buf, m.written); err != nil {
			return err
		}
		if err := m.bg.mix(buf, m.written); err != nil {
			return err
		}
		from, to := m.written*ticksPerSecond/sampleRate, (m.written+n)*ticksPerSecond/sampleRate
		err := s.write(s.audio, len(buf)*2, func(dst []byte) {
			for i, value := range buf {
				sample := int16(math.Round(float64(max(-1, min(1, value))) * 32767))
				binary.LittleEndian.PutUint16(dst[i*2:], uint16(sample))
			}
		}, from, to-from)
		if err != nil {
			return err
		}
		m.written += n
	}
	return nil
}
