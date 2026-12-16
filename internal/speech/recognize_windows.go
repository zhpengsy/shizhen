package speech

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
	"jietuluping/internal/capture"
	"jietuluping/internal/editor"
)

type Request struct {
	Clips      editor.Track
	Start, End time.Duration
	Model      Component
	Language   string
	Download   bool
}

// The CLI receives only the selected timeline audio. Relative ASCII paths
// keep command-line paths independent of the user's Windows code page.
func (s Store) Recognize(ctx context.Context, q Request, progress Progress) ([]Cue, error) {
	if q.Model != Base && q.Model != Small || (q.Language != "zh" && q.Language != "auto" && q.Language != "en") ||
		q.Start < 0 || q.Start >= q.End || q.End > q.Clips.Duration() {
		return nil, errors.New("语音识别参数无效")
	}
	lock, err := s.lock()
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	if progress == nil {
		progress = func(string) {}
	}
	dir, err := os.MkdirTemp(s.Root, ".voice-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	ready := false
	var result []Cue
	const chunk = 4 * time.Minute
	total := (q.End - q.Start + chunk - 1) / chunk
	for start := q.Start; start < q.End; start += chunk {
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		end := min(q.End, start+chunk)
		section := ""
		if total > 1 {
			section = fmt.Sprintf("  (%d/%d)", int((start-q.Start)/chunk)+1, int(total))
		}
		progress("提取视频原声" + section)
		wav, err := capture.VoiceWAV(ctx, q.Clips, start, end)
		if err != nil {
			return nil, err
		}
		if len(wav) == 0 {
			continue
		}
		if !ready {
			for _, c := range []Component{Engine, q.Model} {
				if !s.Installed(c) && q.Download {
					if err := s.install(ctx, c, "", progress); err != nil {
						return nil, err
					}
					continue // both the download and any extracted files were verified
				}
				progress("校验" + c.Name() + "…")
				if err := s.verify(ctx, c); err != nil {
					return nil, err
				}
			}
			ready = true
		}
		if err := os.WriteFile(filepath.Join(dir, "audio.wav"), wav, 0600); err != nil {
			return nil, err
		}
		progress("识别语音" + section + "…")
		part, err := s.transcribe(ctx, q, dir, func(n int) { progress(fmt.Sprintf("识别语音%s  %d%%", section, n)) })
		if err != nil {
			return nil, err
		}
		for _, line := range part {
			line.Start += start
			line.End = min(end, start+line.End)
			if line.End <= line.Start {
				continue
			}
			if q.Language == "zh" || (q.Language == "auto" && isChinese(line.Text)) {
				line.Text = chineseCaption(line.Text)
			}
			result = append(result, line)
			if len(result) > editor.MaxItems {
				return nil, errors.New("识别结果超过 4096 条，请分段识别")
			}
		}
	}
	if !ready {
		return nil, errors.New("没有可识别的原声，请检查视频音轨、静音和所选范围")
	}
	if len(result) == 0 {
		return nil, errors.New("没有识别到语音，请检查语言或尝试其他模型")
	}
	return result, ctx.Err()
}

type cliProgress struct {
	tail   []byte
	report func(int)
}

func (p *cliProgress) Write(b []byte) (int, error) {
	p.tail = append(p.tail, b...)
	for {
		i := bytes.IndexAny(p.tail, "\r\n")
		if i < 0 {
			break
		}
		line := string(p.tail[:i])
		p.tail = p.tail[i+1:]
		if _, after, ok := strings.Cut(line, "progress ="); ok {
			if n, err := strconv.Atoi(strings.Trim(strings.TrimSpace(after), "%")); err == nil {
				p.report(min(99, max(0, n)))
			}
		}
	}
	if len(p.tail) > 2048 {
		p.tail = nil
	}
	return len(b), nil
}

func (s Store) transcribe(ctx context.Context, q Request, dir string, percent func(int)) ([]Cue, error) {
	output := filepath.Join(dir, "result.srt")
	if err := os.Remove(output); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	threads := strconv.Itoa(max(1, min(8, runtime.NumCPU()/2)))
	// Let the engine use its token timestamps to break up long captions.
	limit := "42"
	if q.Language == "zh" {
		limit = "18"
	}
	cmd := hiddenCommand(ctx, s.path(Engine, cliName), "-m", filepath.Join("..", q.Model.Filename()), "-f", "audio.wav", "-of", "result", "-osrt", "-ng", "-t", threads, "-pp", "-l", q.Language, "-ml", limit)
	cmd.Dir = dir
	cmd.Stderr = &cliProgress{report: percent}
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("本地识别失败，请检查引擎和模型，%w", err)
	}
	return ReadSRT(output)
}

var mapChinese = windows.NewLazySystemDLL("kernel32.dll").NewProc("LCMapStringW")

// Auto detection can also return Japanese. Preserve lines containing kana.
func isChinese(text string) bool {
	han := false
	for _, r := range text {
		if unicode.In(r, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
			return false
		}
		han = han || unicode.Is(unicode.Han, r)
	}
	return han
}

func chineseCaption(text string) string {
	chars := []rune(simplified(text))
	for i, c := range chars {
		if c == ',' && i > 0 && unicode.Is(unicode.Han, chars[i-1]) {
			chars[i] = '，'
		}
	}
	return string(chars)
}

func simplified(text string) string {
	if text == "" {
		return text
	}
	src := utf16.Encode([]rune(text))
	dst := make([]uint16, len(src)*2)
	const zhCN, toSimplified = 0x0804, 0x02000000
	n, _, _ := mapChinese.Call(zhCN, toSimplified, uintptr(unsafe.Pointer(&src[0])), uintptr(len(src)), uintptr(unsafe.Pointer(&dst[0])), uintptr(len(dst)))
	if n > 0 {
		text = string(utf16.Decode(dst[:n]))
	}
	return text
}
