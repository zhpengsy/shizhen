package speech

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"jietuluping/internal/editor"
)

func TestSpeechArtifacts(t *testing.T) {
	s := Store{t.TempDir()}
	bad := filepath.Join(s.Root, "file.bin")
	if err := os.WriteFile(bad, []byte("not a model"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.Install(t.Context(), Base, bad, func(string) {}); err == nil || s.Installed(Base) {
		t.Fatal("accepted a broken model")
	}
	f, err := s.lock()
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Remove(Base); err == nil {
		t.Fatal("removed a model during recognition")
	}
	f.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err = s.Install(ctx, Base, bad, func(string) {}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if parts, _ := filepath.Glob(filepath.Join(s.Root, ".part-*")); len(parts) != 0 {
		t.Fatal(parts)
	}
	if simplified("錄製視頻，打開軟件") != "录制视频，打开软件" {
		t.Fatal("Chinese conversion")
	}
	if chineseCaption("大家好,這裡是1,000") != "大家好，这里是1,000" || isChinese("今日は") || !isChinese("大家好") {
		t.Fatal("mixed punctuation and language")
	}
}

func TestSubtitleFile(t *testing.T) {
	text := "\ufeff1\r\n00:00:03,800 --> 00:00:04,700\r\n第二句\r\n\r\n2\r\n00:00:01,100 --> 00:00:03,320\r\n第一句\r\ntest\r\n"
	lines, err := ParseSRT(strings.NewReader(text))
	if err != nil || len(lines) != 2 || lines[0].Text != "第一句 test" || lines[1].End != 4700*time.Millisecond {
		t.Fatal(lines, err)
	}
	path := filepath.Join(t.TempDir(), "示例.srt")
	if err := WriteSRT(path, lines); err != nil {
		t.Fatal(err)
	}
	read, err := ReadSRT(path)
	if err != nil || len(read) != 2 || read[0] != lines[0] || read[1] != lines[1] {
		t.Fatal(err, read)
	}
	for _, invalid := range []string{"00:99:00,000 --> 01:00:12,300\na", "0", "01:00:01,000 --> 00:00:30,000\nx", "00:00:00,000 --> 00:00:01,000\n" + strings.Repeat("a", 257)} {
		if _, err := ParseSRT(strings.NewReader(invalid)); err == nil {
			t.Fatal("accepted invalid subtitles")
		}
	}
}

// Uses only a synthesized spoken fixture and verified official binaries in a
// temporary directory. Normal go test neither downloads nor runs the engine.
func TestSpeechOffline(t *testing.T) {
	dir := os.Getenv("SHIZHEN_SPEECH_TEST_DIR")
	if dir == "" {
		t.Skip("set SHIZHEN_SPEECH_TEST_DIR")
	}
	s := Store{filepath.Join(t.TempDir(), "本地 语音")}
	for _, c := range []Component{Engine, Base} {
		path := filepath.Join(dir, c.Filename())
		if err := s.Install(t.Context(), c, path, func(string) {}); err != nil {
			t.Fatal(err)
		}
		if !s.Installed(c) {
			t.Fatal(c)
		}
	}
	c := editor.Clip{Path: filepath.Join(dir, "voice.wav"), Duration: 14600 * time.Millisecond, Out: 14600 * time.Millisecond, Volume: 100, Width: 640, Height: 360, FPS: 24}
	quiet := c
	quiet.Volume = 0
	quiet.Out = 2 * time.Second
	q := Request{Clips: editor.Track{quiet, c}, Model: Base, Language: "zh", Start: quiet.Len(), End: quiet.Len() + c.Len()}
	lines, err := s.Recognize(t.Context(), q, func(text string) { t.Log(text) })
	if err != nil || len(lines) < 2 || lines[0].Start < quiet.Len() || lines[len(lines)-1].End > q.End || !strings.Contains(lines[0].Text, "大家好") {
		t.Fatal(err, lines)
	}
	t.Log(lines)
	q.Start = 0
	q.End = quiet.Len()
	if _, err = s.Recognize(t.Context(), q, nil); err == nil {
		t.Fatal("recognized silence")
	}
	if err = s.Remove(Base); err != nil || s.Installed(Base) || !s.Installed(Engine) {
		t.Fatal("remove", err)
	}
	if err = s.Remove(Engine); err != nil || s.Installed(Engine) {
		t.Fatal("remove engine", err)
	}
}
