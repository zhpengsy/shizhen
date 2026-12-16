package capture

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	"jietuluping/internal/editor"
)

func TestVoiceWAV(t *testing.T) {
	const sec = time.Second
	path := filepath.Join(t.TempDir(), "语音.wav")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	// A one-second trim skips the loud intro. A 2x clip then plays
	// one positive and one negative second in half a second each.
	data := make([]float32, 3*sampleRate)
	for i := range data {
		data[i] = []float32{.8, .25, -.25}[i/sampleRate]
	}
	err = audio.NewSound(sampleRate, 1, data).WriteWAV(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	clips := editor.Track{{Path: "muted.mp4", Out: sec, Duration: sec, Volume: 0}, {Path: path, In: sec, Out: 3 * sec, Duration: 3 * sec, Volume: 100, Speed: 200}}
	wav, err := VoiceWAV(t.Context(), clips, sec/2, 2*sec)
	if err != nil || len(wav) != 44+3*voiceRate || string(wav[:4]) != "RIFF" || binary.LittleEndian.Uint32(wav[24:]) != voiceRate {
		t.Fatal(err, len(wav))
	}
	sample := func(ms int) int16 { return int16(binary.LittleEndian.Uint16(wav[44+2*voiceRate*ms/1000:])) }
	if sample(250) != 0 || sample(750) < 7900 || sample(750) > 8450 || sample(1250) > -7900 {
		t.Fatal(sample(250), sample(750), sample(1250))
	}
	wav, err = VoiceWAV(t.Context(), clips, 0, sec)
	if err != nil || len(wav) != 0 {
		t.Fatal("muted source", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = VoiceWAV(ctx, clips, 0, sec); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
