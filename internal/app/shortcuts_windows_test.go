package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type testKeys map[string]func()

func (r testKeys) Register(key string, fn func()) error {
	if _, busy := r[key]; busy {
		return errors.New("already registered")
	}
	r[key] = fn
	return nil
}

func (r testKeys) Unregister(key string) { delete(r, key) }

func TestValidateShortcut(t *testing.T) {
	for _, key := range []string{"", "off", "Ctrl+Alt+A", "F1", "F10", "F11", "Ctrl+F13", "F24", "PrintScreen", "Shift+F9", "Alt+Num4", "Ctrl+Shift+Left", "Alt+2", "Ctrl+Alt+Shift+Enter"} {
		if err := validateShortcut(key); err != nil {
			t.Errorf("rejected %q: %v", key, err)
		}
	}
	for _, key := range []string{"Ctrl+", "Shift+Q", "8", "F0", "F12", "Alt+F12", "F25", "A", "Esc", "Win+G", "Alt+Ctrl+T", "Ctrl+Ctrl+T", "Ctrl+home", "Ctrl+Space+Z"} {
		if err := validateShortcut(key); err == nil {
			t.Errorf("unexpected key %q", key)
		}
	}
}

func TestShortcutChanges(t *testing.T) {
	dir := t.TempDir()
	opts := Options{ShotArea: "full", VideoArea: "region", FPS: 30, Audio: "off", Format: "png", Copy: true}
	s := &Studio{settings: filepath.Join(dir, "settings.json"), cfg: config{Folder: dir, Options: opts}}
	reg := testKeys{"Ctrl+Alt+S": nil, "Ctrl+Alt+A": nil}
	s.bindShortcuts(reg)
	shot, video, pause := shortcuts[0], shortcuts[1], shortcuts[2]
	previous := s.keys
	if s.keys["shot"] != shot.fallback {
		t.Fatal("missing automatic fallback")
	}
	for _, key := range []string{"Ctrl+Alt+A", "Ctrl+Alt+R", "Ctrl+Shift+P+S"} {
		err := s.changeShortcut(reg, shot, key)
		if err == nil || s.keys["shot"] != shot.fallback || reg[shot.fallback] == nil {
			t.Fatal("conflict lost previous binding", key)
		}
		if key == video.primary && !strings.Contains(err.Error(), video.label) {
			t.Fatal("duplicate did not identify its owner", err)
		}
	}
	change := func(spec shortcutSpec, key string) {
		t.Helper()
		if err := s.changeShortcut(reg, spec, key); err != nil {
			t.Fatal(err)
		}
	}
	change(shot, "F7")
	change(shot, "F7")
	if s.keys["shot"] != "F7" || previous["shot"] != shot.fallback || reg["F7"] == nil || reg[shot.fallback] != nil {
		t.Fatal("bad replacement", s.keys)
	}
	change(video, "Alt+Shift+2")
	change(pause, "Ctrl+Shift+K")
	j := &job{toggle: make(chan struct{}, 1)}
	j.recording.Store(true)
	s.job = j
	reg["Ctrl+Shift+K"]()
	if len(j.toggle) != 1 {
		t.Fatal("new pause key did not trigger")
	}
	if s.changeShortcut(reg, video, "F9") == nil {
		t.Fatal("allowed rebinding during a recording")
	}
	s.job = nil
	change(pause, shortcutOff)
	if reg["Ctrl+Shift+K"] != nil || s.keys["pause"] != "" {
		t.Fatal("disabled key is still registered")
	}
	opts.FPS = 24
	if err := s.Configure(opts); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(s.settings)
	if err != nil {
		t.Fatal(err)
	}
	restart := &Studio{settings: s.settings}
	if err := json.Unmarshal(raw, &restart.cfg); err != nil {
		t.Fatal(err)
	}
	newReg := testKeys{"F7": nil}
	restart.bindShortcuts(newReg)
	if restart.cfg.Folder != dir || restart.cfg.Options != opts || restart.cfg.Shortcuts["shot"] != "F7" || restart.keys["shot"] != "" || restart.keys["video"] != "Alt+Shift+2" || restart.keys["pause"] != "" {
		t.Fatalf("incorrect persisted state %+v %+v", restart.cfg, restart.keys)
	}
	delete(newReg, "F7")
	if err := restart.changeShortcut(newReg, video, "F7"); err == nil {
		t.Fatal("an inactive preference was assigned to a second action")
	}
	if err := restart.changeShortcut(newReg, shot, "F7"); err != nil || newReg["F7"] == nil {
		t.Fatal("could not retry busy key", err)
	}
	if err := restart.changeShortcut(newReg, shot, ""); err != nil || restart.keys["shot"] != shot.primary || restart.cfg.Shortcuts["shot"] != "" || newReg["F7"] != nil {
		t.Fatal("could not restore default", err)
	}
}

func TestShortcutRollback(t *testing.T) {
	s := &Studio{settings: filepath.Join(t.TempDir(), "missing", "settings.json")}
	reg := testKeys{}
	s.bindShortcuts(reg)
	old := s.keys["shot"]
	if err := s.changeShortcut(reg, shortcuts[0], "Ctrl+Alt+H"); err == nil {
		t.Fatal("expected settings write failure")
	}
	if s.keys["shot"] != old || reg[old] == nil || reg["Ctrl+Alt+H"] != nil || len(s.cfg.Shortcuts) != 0 {
		t.Fatal("settings failure changed active shortcuts")
	}
}

func TestCustomShortcutBeforeFallback(t *testing.T) {
	s := &Studio{cfg: config{Shortcuts: map[string]string{"pause": "Ctrl+Alt+S"}}}
	reg := testKeys{}
	s.bindShortcuts(reg)
	if s.keys["pause"] != "Ctrl+Alt+S" || s.keys["shot"] != "Ctrl+Shift+F7" {
		t.Fatal(s.keys)
	}
}
