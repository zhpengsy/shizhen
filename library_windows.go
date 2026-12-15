package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif" // image.Decode reads the first frame for the library.
	"image/jpeg"
	"image/png"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"golang.org/x/image/draw"
	"golang.org/x/sys/windows"
)

type Options struct {
	GPU         bool   `json:"gpu,omitempty"`
	ShotArea    string `json:"shotArea"`
	VideoArea   string `json:"videoArea"`
	ShotDelay   int    `json:"shotDelay"`
	VideoDelay  int    `json:"videoDelay"`
	Format      string `json:"format"`
	VideoFormat string `json:"videoFormat"`
	GIFFPS      int    `json:"gifFPS"`
	Copy        bool   `json:"copy"`
	ShotCursor  bool   `json:"shotCursor"`
	VideoCursor bool   `json:"videoCursor"`
	CloseToTray bool   `json:"closeToTray"`
	Audio       string `json:"audio"`
	FPS         int    `json:"fps"`
}
type config struct {
	Folder    string            `json:"folder"`
	Options   Options           `json:"options"`
	Shortcuts map[string]string `json:"shortcuts,omitempty"`
}

// Older settings and running tray processes can still send the former
// scroll preset. Keep their other options and start a normal selection.
func (o *Options) UnmarshalJSON(data []byte) error {
	type plain Options
	if err := json.Unmarshal(data, (*plain)(o)); err != nil {
		return err
	}
	if o.ShotArea == "scroll" {
		o.ShotArea = "region"
	}
	return nil
}

func (o Options) valid() bool {
	area := func(v string) bool { return v == "region" || v == "full" }
	delay := func(n int) bool { return n == 0 || n == 3 || n == 5 || n == 10 }
	return area(o.ShotArea) && area(o.VideoArea) && delay(o.ShotDelay) && delay(o.VideoDelay) &&
		(o.Format == "png" || o.Format == "jpg") && (o.Audio == "off" || o.Audio == "system" || o.Audio == "mic") &&
		(o.FPS == 15 || o.FPS == 24 || o.FPS == 30) &&
		(o.VideoFormat == "" || o.VideoFormat == "mp4" || o.VideoFormat == "gif") &&
		(o.GIFFPS == 0 || o.GIFFPS == 5 || o.GIFFPS == 10 || o.GIFFPS == 15)
}

func loadConfig() (config, string, error) {
	home, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return config{}, "", err
	}
	pics, err := mygo.App.Path(mygo.PathPictures)
	if err != nil {
		return config{}, "", err
	}
	c := config{Folder: filepath.Join(pics, appName), Options: Options{
		ShotArea: "region", VideoArea: "region", VideoDelay: 3, Format: "png", Copy: true, VideoCursor: true, Audio: "off", FPS: 30,
		CloseToTray: true, VideoFormat: "mp4", GIFFPS: 10,
	}}
	path := filepath.Join(home, "settings.json")
	if data, err := os.ReadFile(path); err == nil {
		saved := c
		if json.Unmarshal(data, &saved) == nil && saved.Options.valid() && filepath.IsAbs(saved.Folder) {
			c = saved
		}
	}
	return c, path, nil
}

func writeConfig(path string, c config) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".settings-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

func (s *Studio) config() config {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg
}

func (s *Studio) save(change func(*config)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.cfg
	change(&next)
	return s.saveLocked(next)
}

func (s *Studio) saveLocked(next config) error {
	if s.job != nil {
		return errors.New("请先完成当前截图或录屏")
	}
	if next.Folder == s.cfg.Folder && next.Options == s.cfg.Options && maps.Equal(next.Shortcuts, s.cfg.Shortcuts) {
		return nil
	}
	if err := writeConfig(s.settings, next); err != nil {
		return fmt.Errorf("无法保存设置 (%w)", err)
	}
	s.cfg = next
	return nil
}
func (s *Studio) Configure(opts Options) error {
	if !opts.valid() {
		return errors.New("设置无效，请检查范围、延时和格式")
	}
	return s.save(func(c *config) { c.Options = opts })
}

func (s *Studio) ChooseFolder() (string, error) {
	current := s.config().Folder
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: s.main, Title: "选择保存位置", DefaultPath: current, Directory: true})
	if err != nil || len(paths) == 0 {
		return current, err
	}
	if err = s.save(func(c *config) { c.Folder = paths[0] }); err != nil {
		return current, err
	}
	return paths[0], nil
}
func (s *Studio) OpenFolder() error {
	path := s.config().Folder
	if err := os.MkdirAll(path, 0755); err != nil {
		return fmt.Errorf("无法打开保存目录 (%w)", err)
	}
	return mygo.Shell.OpenPath(path)
}

// Only files produced by this app in the current folder can be previewed.
var captureFile = regexp.MustCompile(`^拾帧_[0-9]{8}_[0-9]{6}_[0-9]{3}(_[0-9]+)?\.(png|jpg|mp4|gif)$`)

func isScreenshot(name string) bool {
	ext := filepath.Ext(name)
	return ext == ".png" || ext == ".jpg"
}

type Item struct {
	Name     string
	Created  int64
	Size     int64
	modified int64 // Nanosecond resolution for poster invalidation.
}

const recentLimit = 40

func (s *Studio) Recent() ([]Item, error) {
	return recentFiles(context.Background(), s.config().Folder)
}

// Keep the newest names as we enumerate the directory. A gallery only
// retains one page even when the folder contains years of recordings.
func recentFiles(ctx context.Context, folder string) ([]Item, error) {
	dir, err := os.Open(folder)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("无法读取保存目录 (%w)", err)
	}
	defer dir.Close()
	out := make([]Item, 0, recentLimit)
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
			if index >= recentLimit {
				continue
			}
			stat, e := entry.Info()
			if e != nil || !stat.Mode().IsRegular() {
				continue
			}
			if len(out) < recentLimit {
				out = append(out, Item{})
			}
			copy(out[index+1:], out[index:])
			out[index] = Item{Name: name, Created: stat.ModTime().UnixMilli(), Size: stat.Size(), modified: stat.ModTime().UnixNano()}
		}
	}
	return out, nil
}

func (s *Studio) file(name string) (string, error) {
	if !captureFile.MatchString(name) {
		return "", errors.New("无效的文件名")
	}
	path := filepath.Join(s.config().Folder, name)
	stat, err := os.Lstat(path)
	if err != nil || !stat.Mode().IsRegular() {
		return "", errors.New("文件已移动或删除")
	}
	return path, nil
}
func (s *Studio) Reveal(name string) error {
	path, err := s.file(name)
	if err != nil {
		return err
	}
	mygo.Shell.ShowItemInFolder(path)
	return nil
}
func (s *Studio) OpenFile(name string) error {
	path, err := s.file(name)
	if err != nil {
		return err
	}
	return mygo.Shell.OpenPath(path)
}
func (s *Studio) readImage(name string) (image.Image, error) {
	path, err := s.file(name)
	if err != nil {
		return nil, err
	}
	if !isScreenshot(path) {
		return nil, errors.New("请选择一张截图")
	}
	return readFirstFrame(path)
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

func validImageSize(cfg image.Config) bool {
	return cfg.Width > 0 && cfg.Height > 0 && cfg.Width <= 32768 && cfg.Height <= 32768 && cfg.Width*cfg.Height <= 100_000_000
}

func readFirstFrame(path string) (image.Image, error) {
	return decodeStill(context.Background(), path)
}

func decodeStill(ctx context.Context, path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	reader := contextReader{ctx, f}
	meta, _, err := image.DecodeConfig(reader)
	if err != nil || !validImageSize(meta) {
		return nil, errors.New("图片尺寸或格式无效")
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	img, _, err := image.Decode(reader)
	return img, err
}
func copyImage(img image.Image) error {
	var buf bytes.Buffer
	if err := encodeImage(&buf, img, "png"); err != nil {
		return err
	}
	return copyEncodedPNG(buf.Bytes())
}

// Only called with the result of our own successful PNG encoder. Passing
// the PNG representation directly avoids decoding a whole screenshot for
// validation, while keeping MyGo's native paste formats and exit flush.
func copyEncodedPNG(data []byte) error {
	return mygo.Clipboard.Write(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, data))))
}
func encodeImage(w io.Writer, img image.Image, format string) error {
	if format == "jpg" {
		return jpeg.Encode(w, img, &jpeg.Options{Quality: 94})
	}
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	return enc.Encode(w, img)
}

// Decode just one frame, then keep only a small poster in the gallery.
func thumbnail(ctx context.Context, path string) (image.Image, error) {
	img, err := decodeStill(ctx, path)
	if err != nil {
		return nil, err
	}
	size := img.Bounds().Size()
	if longest := max(size.X, size.Y); longest > 480 {
		thumb := image.NewRGBA(image.Rect(0, 0, max(1, size.X*480/longest), max(1, size.Y*480/longest)))
		draw.ApproxBiLinear.Scale(thumb, thumb.Bounds(), img, img.Bounds(), draw.Src, nil)
		return thumb, nil
	}
	return img, nil
}

// Publish only closed files. MoveFile fails on a name collision, so a new
// capture can never replace an earlier one even if the clock moved backwards.
func publish(temp, ext string) (string, error) {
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
