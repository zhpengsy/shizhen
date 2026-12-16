package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
)

type Options struct {
	Theme       mygo.ThemeSource `json:"theme,omitempty"`
	GPU         bool             `json:"gpu,omitempty"`
	ShotArea    string           `json:"shotArea"`
	VideoArea   string           `json:"videoArea"`
	ShotDelay   int              `json:"shotDelay"`
	VideoDelay  int              `json:"videoDelay"`
	Format      string           `json:"format"`
	VideoFormat string           `json:"videoFormat"`
	GIFFPS      int              `json:"gifFPS"`
	Copy        bool             `json:"copy"`
	ShotCursor  bool             `json:"shotCursor"`
	VideoCursor bool             `json:"videoCursor"`
	CloseToTray bool             `json:"closeToTray"`
	Audio       string           `json:"audio"`
	FPS         int              `json:"fps"`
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
	if o.Theme != "" {
		o.Theme = themeSource(o.Theme)
	}
	return nil
}

func (o Options) valid() bool {
	area := func(v string) bool { return v == "region" || v == "full" }
	delay := func(n int) bool { return n == 0 || n == 3 || n == 5 || n == 10 }
	return (o.Theme == "" || o.Theme == themeSource(o.Theme)) &&
		area(o.ShotArea) && area(o.VideoArea) && delay(o.ShotDelay) && delay(o.VideoDelay) &&
		(o.Format == "png" || o.Format == "jpg") && (o.Audio == "off" || o.Audio == "system" || o.Audio == "mic") &&
		(o.FPS == 15 || o.FPS == 24 || o.FPS == 30) &&
		(o.VideoFormat == "" || o.VideoFormat == "mp4" || o.VideoFormat == "gif") &&
		(o.GIFFPS == 0 || o.GIFFPS == 5 || o.GIFFPS == 10 || o.GIFFPS == 15)
}

func settingsPath() (string, error) {
	home, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "settings.json"), nil
}

func loadConfig() (config, string, error) {
	path, err := settingsPath()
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
