// Package media handles local media files, image buffers and clipboard output.
package media

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

// Only files produced by this app in the current folder can be previewed.
var captureFile = regexp.MustCompile(`^拾帧_[0-9]{8}_[0-9]{6}_[0-9]{3}(_[0-9]+)?\.(png|jpg|mp4|gif)$`)

func IsCaptureName(name string) bool { return captureFile.MatchString(name) }

func IsScreenshot(name string) bool {
	ext := filepath.Ext(name)
	return ext == ".png" || ext == ".jpg"
}

type Item struct {
	Name     string
	Created  int64
	Size     int64
	modified int64 // Nanosecond resolution for poster invalidation.
}

const RecentLimit = 40

// Keep the newest names as we enumerate the directory. A gallery only
// retains one page even when the folder contains years of recordings.
func Recent(ctx context.Context, folder string) ([]Item, error) {
	dir, err := os.Open(folder)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("无法读取保存目录 (%w)", err)
	}
	defer dir.Close()
	out := make([]Item, 0, RecentLimit)
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		entries, err := dir.ReadDir(128)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("无法读取保存目录 (%w)", err)
		}
		for _, entry := range entries {
			name := entry.Name()
			if !entry.Type().IsRegular() || !captureFile.MatchString(name) {
				continue
			}
			index, _ := slices.BinarySearchFunc(out, name, func(existing Item, name string) int {
				return strings.Compare(name, existing.Name)
			})
			if index >= RecentLimit {
				continue
			}
			stat, e := entry.Info()
			if e != nil || !stat.Mode().IsRegular() {
				continue
			}
			if len(out) < RecentLimit {
				out = append(out, Item{})
			}
			copy(out[index+1:], out[index:])
			out[index] = Item{Name: name, Created: stat.ModTime().UnixMilli(), Size: stat.Size(), modified: stat.ModTime().UnixNano()}
		}
	}
	return out, nil
}

// Publish only closed files. MoveFile fails on a name collision, so a new
// capture can never replace an earlier one even if the clock moved backwards.
func Publish(temp, ext string) (string, error) {
	now := time.Now()
	stem := fmt.Sprintf("拾帧_%s_%03d", now.Format("20060102_150405"), now.Nanosecond()/1e6)
	src, err := windows.UTF16PtrFromString(temp)
	if err != nil {
		return "", err
	}
	for n := 0; n < 1000; n++ {
		name := stem
		if n > 0 {
			name += fmt.Sprintf("_%d", n)
		}
		name += "." + ext
		dst, err := windows.UTF16PtrFromString(filepath.Join(filepath.Dir(temp), name))
		if err != nil {
			return "", err
		}
		err = windows.MoveFile(src, dst)
		if err == nil {
			return name, nil
		}
		if !errors.Is(err, windows.ERROR_ALREADY_EXISTS) && !errors.Is(err, windows.ERROR_FILE_EXISTS) {
			return "", err
		}
	}
	return "", errors.New("同名文件过多")
}
