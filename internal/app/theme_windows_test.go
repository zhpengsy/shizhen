package app

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/testkit"
	"jietuluping/internal/widget"
)

func TestThemeSettings(t *testing.T) {
	d := testStudioView(t)
	v := ui.NewTester(d.view, homeWidth, homeHeight)
	defer v.Close()
	if themeSource(d.options.Peek().Theme) != mygo.ThemeSystem {
		t.Fatal("old settings should follow system")
	}
	homeClick(t, v, "设置")
	homeClick(t, v, "深色")
	saved, err := readEditorTheme(d.s.settings)
	if err != nil || saved != mygo.ThemeDark || d.options.Peek().Theme != saved {
		t.Fatal(saved, err)
	}
	// The headless tester emulates a change from the native backend.
	v.SetDark(true)
	testkit.Snapshot(t, "theme-dark", v.Image())
	v.Resize(680, 510)
	v.Frame()
	for _, name := range []string{"跟随系统", "浅色", "深色"} {
		r, ok := v.Find(name)
		if !ok || r.W < 68 || r.X+r.W > 680 {
			t.Fatal("unreachable theme", name, r)
		}
	}
	testkit.Snapshot(t, "theme-small", v.Image())
	v.Resize(homeWidth, homeHeight)
	v.Key(0, ui.KeyEscape)
	if v.Image().RGBAAt(4, 4).R > 60 {
		t.Fatal("dashboard still light")
	}
	testkit.Snapshot(t, "home-dark", v.Image())
	homeClick(t, v, "录屏设置")
	testkit.Snapshot(t, "options-dark", v.Image())
	v.Key(0, ui.KeyEscape)
	homeClick(t, v, "设置")
	homeClick(t, v, "浅色")
	if source, err := readEditorTheme(d.s.settings); err != nil || source != mygo.ThemeLight {
		t.Fatal(source, err)
	}
	v.SetDark(false)
	if v.Image().RGBAAt(4, 4).R < 220 {
		t.Fatal("settings still dark")
	}
	testkit.Snapshot(t, "theme-light", v.Image())
	homeClick(t, v, "跟随系统")
	if source, err := readEditorTheme(d.s.settings); err != nil || source != mygo.ThemeSystem {
		t.Fatal(source, err)
	}
	d.s.settings = filepath.Join(d.s.settings, "missing", "settings.json")
	homeClick(t, v, "深色")
	if d.options.Peek().Theme != mygo.ThemeSystem || d.s.config().Options.Theme != mygo.ThemeSystem {
		t.Fatal("failed save applied")
	}
}

func TestThemeCompatibility(t *testing.T) {
	o := testConfig(t.TempDir()).Options
	if err := json.Unmarshal([]byte(`{"theme":"unknown","shotArea":"scroll","format":"jpg"}`), &o); err != nil || !o.valid() || o.Theme != mygo.ThemeSystem || o.Format != "jpg" || o.ShotArea != "region" {
		t.Fatal(err, o)
	}
	o.Theme = "unknown"
	if o.valid() {
		t.Fatal("invalid option accepted")
	}
	for _, mode := range []mygo.ThemeSource{"", mygo.ThemeSystem, mygo.ThemeLight, mygo.ThemeDark} {
		o.Theme = mode
		b, err := json.Marshal(captureRequest{Options: o})
		if err != nil {
			t.Fatal(err)
		}
		var req captureRequest
		if err = json.Unmarshal(b, &req); err != nil || !req.Options.valid() || req.Options != o {
			t.Fatal(err, req.Options)
		}
	}
}

// Exercise an open native window, including the case where no settings file
// existed when the editor launched. All writes stay under t.TempDir().
func TestNativeTheme(t *testing.T) {
	if !testkit.Native() {
		t.Skip("set SHIZHEN_NATIVE_TEST=1")
	}
	s := testStudioView(t).s
	original := mygo.Theme.Source()
	defer mygo.Theme.SetSource(original)
	var watcher *mygo.FileWatcher
	mygo.RunOnMain(func() {
		watcher = followEditorTheme(s.settings)
		s.main = mygo.NewWindow(mygo.WindowOptions{Width: homeWidth, Height: homeHeight, Hidden: true, SkipTaskbar: true, DisableFocus: true, Frameless: true, BackgroundColor: widget.SurfaceBackground, Content: ui.View(s.desk.view)})
	})
	defer s.main.Destroy()
	if watcher == nil {
		t.Fatal("no file watcher")
	}
	defer watcher.Close()
	systemDark := mygo.Theme.IsDark()
	check := func(mode mygo.ThemeSource, dark bool) {
		t.Helper()
		until := time.Now().Add(3 * time.Second)
		for time.Now().Before(until) {
			if mygo.Theme.Source() == mode && mygo.Theme.IsDark() == dark {
				data, err := s.main.CapturePage()
				if err != nil {
					t.Fatal(err)
				}
				img, err := png.Decode(bytes.NewReader(data))
				if err != nil {
					t.Fatal(err)
				}
				r, _, _, _ := img.At(5, 5).RGBA()
				if (r < 0x8000) == dark {
					return
				}
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("window did not follow", mode, mygo.Theme.Source(), mygo.Theme.IsDark())
	}
	for _, mode := range []mygo.ThemeSource{mygo.ThemeDark, mygo.ThemeLight, mygo.ThemeSystem} {
		cfg := s.config()
		cfg.Options.Theme = mode
		if err := writeConfig(s.settings, cfg); err != nil {
			t.Fatal(err)
		}
		check(mode, mode == mygo.ThemeDark || mode == mygo.ThemeSystem && systemDark)
	}
	if err := watcher.Close(); err != nil {
		t.Fatal(err)
	}
	<-watcher.Done()
	mygo.RunOnMain(func() {
		next := s.config().Options
		next.Theme = mygo.ThemeDark
		s.desk.save(next)
	})
	check(mygo.ThemeDark, true)
	if _, err := os.Stat(s.settings); err != nil {
		t.Fatal(err)
	}
}
