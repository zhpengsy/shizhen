package capture

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"time"

	"jietuluping/internal/editor"
)

const voiceRate = 16000

// VoiceWAV reuses the export decoder and clip speed mapping. Only original
// voices are transcribed. Muted clips occupy their time but contribute silence.
// Bound the buffer even if a caller accidentally requests the entire project.
func VoiceWAV(ctx context.Context, clips editor.Track, start, end time.Duration) ([]byte, error) {
	if start < 0 || end <= start || end-start > 5*time.Minute || end > clips.Duration() {
		return nil, errors.New("语音识别区间无效")
	}
	frames := func(t time.Duration) int64 { return int64(t) * voiceRate / int64(time.Second) }
	count := frames(end - start)
	if count == 0 {
		return nil, nil
	}
	wav := make([]byte, 44+2*count)
	copy(wav, "RIFF")
	binary.LittleEndian.PutUint32(wav[4:], uint32(len(wav)-8))
	copy(wav[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(wav[16:], 16)
	binary.LittleEndian.PutUint16(wav[20:], 1)
	binary.LittleEndian.PutUint16(wav[22:], 1)
	binary.LittleEndian.PutUint32(wav[24:], voiceRate)
	binary.LittleEndian.PutUint32(wav[28:], voiceRate*2)
	binary.LittleEndian.PutUint16(wav[32:], 2)
	binary.LittleEndian.PutUint16(wav[34:], 16)
	copy(wav[36:], "data")
	binary.LittleEndian.PutUint32(wav[40:], uint32(len(wav)-44))
	var position time.Duration
	voiced := 0
	for _, c := range clips {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		base := position
		position += c.Len()
		if base >= end {
			break
		}
		if position <= start || c.Volume == 0 {
			continue
		}
		lo, hi := max(start, base), min(end, position)
		voice, err := openMix(c.Path, c.In+c.Source(lo-base), c.Rate(), 100, true)
		if err != nil {
			return nil, err
		}
		if voice == nil {
			continue
		}
		first, last := frames(lo-start), frames(hi-start)
		n, err := voice.readVoice(ctx, wav[44+2*first:44+2*last])
		voice.close()
		if err != nil {
			return nil, err
		}
		voiced += n
	}
	if voiced < voiceRate/100 {
		return nil, nil
	}
	return wav, nil
}

// Average the two channels and three 48 kHz frames for each 16 kHz sample.
func (s *mixStream) readVoice(ctx context.Context, dst []byte) (int, error) {
	const stride = 2 * sampleRate / voiceRate
	var input [1024 * stride]float32
	s.end = int64(len(dst)/2) * stride / 2
	voiced := 0
	for len(dst) > 0 {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		n := min(len(dst)/2, len(input)/stride)
		buf := input[:n*stride]
		clear(buf)
		if err := s.mix(buf, 0); err != nil {
			return 0, err
		}
		for i := 0; i < n; i++ {
			var value float64
			for _, sample := range buf[i*stride : (i+1)*stride] {
				value += float64(sample)
			}
			value /= stride
			if math.Abs(value) > .002 {
				voiced++
			}
			sample := int16(math.Round(max(-1, min(1, value)) * 32767))
			binary.LittleEndian.PutUint16(dst[2*i:], uint16(sample))
		}
		dst = dst[2*n:]
	}
	return voiced, nil
}
