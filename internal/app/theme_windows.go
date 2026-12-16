package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"github.com/egoist/mygo"
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"jietuluping/assets"
	"jietuluping/internal/widget"
)

// Old settings and capture requests have no theme field. Keep following the
// system rather than saving the particular color Windows currently shows.
func themeSource(mode mygo.ThemeSource) mygo.ThemeSource {
	switch mode {
	case mygo.ThemeLight, mygo.ThemeDark:
		return mode
	default:
		return mygo.ThemeSystem
	}
}

// These small, fixed-color previews must show both palettes even when the
// application is dark. Decode them only on the first visit to settings.
var themePreviews = sync.OnceValue(func() map[mygo.ThemeSource]*ui.SVG {
	return map[mygo.ThemeSource]*ui.SVG{
		mygo.ThemeSystem: ui.MustParseSVG(assets.HomeArt("theme-system")),
		mygo.ThemeLight:  ui.MustParseSVG(assets.HomeArt("theme-light")),
		mygo.ThemeDark:   ui.MustParseSVG(assets.HomeArt("theme-dark")),
	}
})

func (d *dashboard) themeSelector() {
	size := ui.Current().Size()
	ui.Row().Role(ui.RoleRadioGroup).Label("主题模式").Style(st.Gap(settingsGap), st.NoShrink(true), st.Height(func() st.Length {
		return st.Length(widget.Clamp(size.Get().Height*.15-9, 62, 94))
	})).Children(func() {
		for _, item := range []struct {
			mode  mygo.ThemeSource
			title string
		}{
			{mygo.ThemeSystem, "跟随系统"},
			{mygo.ThemeLight, "浅色"},
			{mygo.ThemeDark, "深色"},
		} {
			selected := func() bool { return themeSource(d.options.Get().Theme) == item.mode }
			tint := func() st.Color { return widget.Pick(selected(), widget.Link, widget.Ink) }
			widget.ClickRow(item.title, func() {
				o := d.options.Peek()
				if themeSource(o.Theme) != item.mode {
					o.Theme = item.mode
					d.save(o)
				}
			}).Role(ui.RoleRadio).Checked(selected).Style(st.Width(0), st.Grow(1), st.Height(st.Fill), st.Gap(12), st.Radius(14),
				st.Padding(0, 14, 0, 10), st.BorderWidth(1), st.BorderColor(settingsBorder), st.Background(settingsSurface),
				st.Hover(st.BorderColor(widget.Link)), st.Checked(st.Background(widget.Pair("#edf4ff", "#1c3051")),
					st.BorderColor(widget.Link), st.BorderWidth(2), st.Padding(0, 13, 0, 9))).Children(func() {
				width := func() float32 {
					s := size.Get()
					return widget.Clamp(min(s.Width*.12-12, s.Height*.25-46), 64, 104)
				}
				ui.Image(themePreviews()[item.mode]).Style(st.Width(func() st.Length { return st.Length(width()) }),
					st.Height(func() st.Length { return st.Length(width() * .6) }), st.Radius(8), st.Overflow(st.Clip))
				ui.Text(item.title).Style(st.Grow(1), st.SingleLine(true), st.FontSize(15), st.FontWeight(st.Semibold),
					st.NoShrink(true), st.TextColor(tint))
				ui.DynamicOn(selected, func(on bool) {
					ui.Row().Style(st.Size(19), st.NoShrink(true), st.Radius(10), st.Align(st.Center), st.Justify(st.Center),
						st.BorderWidth(1), st.BorderColor(widget.Pick(on, widget.Blue, widget.SwitchOff)),
						st.Background(widget.Pick(on, widget.Blue, settingsSurface))).Children(func() {
						if on {
							widget.Glyph("check", 14, widget.White)
						}
					})
				})
			})
		}
	})
}

func readEditorTheme(path string) (mygo.ThemeSource, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return mygo.ThemeSystem, nil
	}
	if err != nil {
		return "", err
	}
	var saved config
	if err = json.Unmarshal(data, &saved); err != nil {
		return "", err
	}
	return themeSource(saved.Options.Theme), nil
}

// The editor may outlive the tray. Watch the parent directory to handle both
// the first save and atomic replacement of settings.json without polling.
func followEditorTheme(path string) *mygo.FileWatcher {
	ctx := context.Background()
	w, err := mygo.WatchFiles(ctx, filepath.Dir(path), mygo.FileWatchOptions{HintsOnly: true})
	update := func() {
		if mode, err := readEditorTheme(path); err == nil && mode != mygo.Theme.Source() {
			mygo.Theme.SetSource(mode)
		}
	}
	update()
	if err != nil {
		return nil
	}
	// MyGo stops its watchers with the application event loop.
	go func() {
		for {
			if _, err := w.Next(ctx); err != nil {
				return
			}
			update()
		}
	}()
	return w
}
