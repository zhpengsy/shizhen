package main

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"strings"

	"github.com/egoist/mygo"
)

// A missing preference means automatic selection. A custom binding that
// becomes busy at launch stays in the settings so the user can retry it.
const shortcutOff = "off"

type shortcutSpec struct {
	action, label, primary, fallback string
}

var shortcuts = []shortcutSpec{
	{"shot", "截图", "Ctrl+Alt+S", "Ctrl+Shift+F7"},
	{"video", "开始或停止录屏", "Ctrl+Alt+R", "Ctrl+Shift+F8"},
	{"pause", "暂停或继续录屏", "Ctrl+Alt+P", "Ctrl+Shift+F9"},
}

var shortcutPressed = mygo.NewEvent[string]("shortcutPressed")

type shortcutRegistry interface {
	Register(string, func()) error
	Unregister(string)
}

var (
	functionKey = regexp.MustCompile(`^(F([1-9]|1[013-9]|2[0-4])|PrintScreen)$`)
	regularKey  = regexp.MustCompile(`^([A-Z0-9]|Num[0-9]|Space|Enter|Insert|Delete|Home|End|PageUp|PageDown|Up|Down|Left|Right)$`)
)

// Require the same order as the editor. This also keeps aliases and repeated
// modifiers from bypassing duplicate checks. Windows reserves F12.
func validateShortcut(key string) error {
	if key == "" || key == shortcutOff {
		return nil
	}
	base, ctrl := strings.CutPrefix(key, "Ctrl+")
	base, alt := strings.CutPrefix(base, "Alt+")
	base = strings.TrimPrefix(base, "Shift+")
	if functionKey.MatchString(base) {
		return nil
	}
	if base == "F12" {
		return errors.New("F12 是系统保留键，请换一个按键")
	}
	if !regularKey.MatchString(base) {
		return errors.New("不支持这个按键，请从列表中选择")
	}
	if !ctrl && !alt {
		return errors.New("请同时按下 Ctrl 或 Alt，功能键可以单独使用")
	}
	return nil
}

// Registered hotkeys don't produce a normal WebView keydown on Windows.
// Route them to the focused shortcut editor instead of launching a capture.
func (s *Studio) ShortcutEditor(open bool) {
	s.editingKey.Store(open)
}

func (s *Studio) pressed(action, key string) {
	if s.editingKey.Load() && s.main.IsFocused() {
		_ = shortcutPressed.Emit(s.main, key)
		return
	}
	if action == "pause" {
		s.Pause()
	} else {
		s.shortcut(action)
	}
}

// Called on the MyGo UI thread, which also dispatches the callbacks.
func (s *Studio) acquireKey(reg shortcutRegistry, spec shortcutSpec, preference string) (string, error) {
	if err := validateShortcut(preference); err != nil {
		return "", err
	}
	if preference == shortcutOff {
		return "", nil
	}
	candidates := []string{preference}
	if preference == "" {
		candidates = []string{spec.primary, spec.fallback}
	}
	// A saved key can be temporarily unavailable at launch. Don't give it
	// to a second action when the other application releases it later.
	saved := s.config().Shortcuts
candidate:
	for _, key := range candidates {
		if key == s.keys[spec.action] {
			return key, nil
		}
		for _, other := range shortcuts {
			if other.action != spec.action && (s.keys[other.action] == key || saved[other.action] == key) {
				if preference != "" {
					return "", fmt.Errorf("这个快捷键已用于“%s”，请换一个", other.label)
				}
				continue candidate
			}
		}
		if reg.Register(key, func() { s.pressed(spec.action, key) }) == nil {
			return key, nil
		}
	}
	if preference == "" {
		return "", errors.New("默认和备用快捷键都已被占用，请选择其他组合")
	}
	return "", errors.New("这个快捷键已被其他程序占用或被系统保留，请换一个")
}

func (s *Studio) bindShortcuts(reg shortcutRegistry) {
	s.keys = make(map[string]string, len(shortcuts))
	// Explicit preferences take precedence over another action's defaults.
	for _, custom := range []bool{true, false} {
		for _, spec := range shortcuts {
			pref := s.cfg.Shortcuts[spec.action]
			if (pref != "") != custom {
				continue
			}
			key, _ := s.acquireKey(reg, spec, pref)
			s.keys[spec.action] = key
		}
	}
}

func (s *Studio) SetShortcut(action, preference string) error {
	for _, spec := range shortcuts {
		if spec.action == action {
			var err error
			mygo.RunOnMain(func() {
				err = s.changeShortcut(mygo.GlobalShortcut, spec, preference)
				if err == nil {
					s.updateTray("")
				}
			})
			return err
		}
	}
	return errors.New("请选择要修改的快捷键")
}

// Reserve the new key before saving. Keep the old one live until both steps
// succeed. Neither registration nor unregistration runs under Studio.mu.
func (s *Studio) changeShortcut(reg shortcutRegistry, spec shortcutSpec, preference string) error {
	if s.active() != nil {
		return errors.New("请先完成当前截图或录屏")
	}
	old := s.keys[spec.action]
	next, err := s.acquireKey(reg, spec, preference)
	if err != nil {
		return err
	}

	s.mu.Lock()
	cfg := s.cfg
	cfg.Shortcuts = maps.Clone(cfg.Shortcuts)
	if cfg.Shortcuts == nil {
		cfg.Shortcuts = make(map[string]string)
	}
	if preference == "" {
		delete(cfg.Shortcuts, spec.action)
	} else {
		cfg.Shortcuts[spec.action] = preference
	}
	err = s.saveLocked(cfg)
	if err == nil {
		// Existing State responses and in-flight jobs retain their snapshot.
		keys := maps.Clone(s.keys)
		keys[spec.action] = next
		s.keys = keys
	}
	s.mu.Unlock()
	if next != old {
		release := old
		if err != nil {
			release = next
		}
		if release != "" {
			reg.Unregister(release)
		}
	}
	return err
}
