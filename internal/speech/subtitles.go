package speech

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"jietuluping/internal/editor"
)

type Cue struct {
	Start, End time.Duration
	Text       string
}

func parseTime(s string) (time.Duration, bool) {
	parts := strings.Split(strings.ReplaceAll(strings.TrimSpace(s), ".", ","), ",")
	if len(parts) != 2 || len(parts[1]) != 3 {
		return 0, false
	}
	fields := strings.Split(parts[0], ":")
	if len(fields) != 3 {
		return 0, false
	}
	var ms int
	for k, v := range append(fields, parts[1]) {
		if v == "" || len(v) > 4 || strings.Trim(v, "0123456789") != "" {
			return 0, false
		}
		n, err := strconv.Atoi(v)
		if err != nil || n > [4]int{9999, 59, 59, 999}[k] {
			return 0, false
		}
		ms = ms*[4]int{1, 60, 60, 1000}[k] + n
	}
	return time.Duration(ms) * time.Millisecond, true
}

func ParseSRT(r io.Reader) ([]Cue, error) {
	const limit = 8 << 20
	raw, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > limit {
		return nil, errors.New("字幕文件超过 8 MB")
	}
	if !utf8.Valid(raw) {
		return nil, errors.New("请使用 UTF-8 编码的 SRT 字幕")
	}
	text := strings.ReplaceAll(strings.TrimPrefix(string(raw), "\ufeff"), "\r\n", "\n")
	lines := strings.Split(strings.ReplaceAll(text, "\r", "\n"), "\n")
	var out []Cue
	for i := 0; i < len(lines); {
		if strings.TrimSpace(lines[i]) == "" {
			i++
			continue
		}
		if _, e := strconv.Atoi(strings.TrimSpace(lines[i])); e == nil && i+1 < len(lines) {
			i++
		}
		left, right, ok := strings.Cut(lines[i], "-->")
		start, valid1 := parseTime(left)
		end, valid2 := parseTime(right)
		if !ok || !valid1 || !valid2 || end <= start {
			return nil, fmt.Errorf("第 %d 行的字幕时间无效", i+1)
		}
		i++
		first := i
		for i < len(lines) && strings.TrimSpace(lines[i]) != "" {
			if strings.Contains(lines[i], "-->") {
				return nil, fmt.Errorf("第 %d 行前缺少空行", i+1)
			}
			i++
		}
		value := strings.TrimSpace(strings.Join(lines[first:i], " "))
		if value == "" {
			continue
		}
		if utf8.RuneCountInString(value) > 256 {
			return nil, fmt.Errorf("第 %d 行的字幕超过 256 字", first+1)
		}
		out = append(out, Cue{start, end, value})
		if len(out) > editor.MaxItems {
			return nil, errors.New("字幕超过 4096 条，请分段导入")
		}
	}
	slices.SortStableFunc(out, func(a, b Cue) int { return cmp.Compare(a.Start, b.Start) })
	return out, nil
}

func ReadSRT(path string) ([]Cue, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ParseSRT(f)
}

func timestamp(d time.Duration) string {
	ms := d.Milliseconds()
	return fmt.Sprintf("%02d:%02d:%02d,%03d", ms/3600000, ms/60000%60, ms/1000%60, ms%1000)
}

func WriteSRT(path string, cues []Cue) error {
	if len(cues) == 0 || !strings.EqualFold(filepath.Ext(path), ".srt") {
		return errors.New("请选择 SRT 文件并确认字幕列表不为空")
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".subtitle-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	for k, c := range cues {
		end := max(c.End, c.Start+time.Millisecond)
		if _, err = fmt.Fprintf(f, "%d\r\n%s --> %s\r\n%s\r\n\r\n", k+1, timestamp(c.Start), timestamp(end), c.Text); err != nil {
			f.Close()
			return err
		}
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
