package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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

func (d *dashboard) themeSelector() {
	ui.Row().Style(st.Align(st.Center), st.Height(42), st.NoShrink(true)).Children(func() {
		sectionTitle("主题模式")
		widget.Spacer()
		ui.Row().Style(st.Background(widget.Soft), st.Radius(10), st.Padding(3), st.Gap(2)).Children(func() {
			for _, item := range []struct {
				mode        mygo.ThemeSource
				icon, title string
			}{
				{mygo.ThemeSystem, "system", "跟随系统"},
				{mygo.ThemeLight, "sun", "浅色"},
				{mygo.ThemeDark, "moon", "深色"},
			} {
				on := func() bool { return themeSource(d.options.Get().Theme) == item.mode }
				tint := func() st.Color { return widget.Pick(on(), widget.Link, widget.Muted) }
				widget.ClickRow(item.title, func() {
					o := d.options.Peek()
					if themeSource(o.Theme) != item.mode {
						o.Theme = item.mode
						d.save(o)
					}
				}).Checked(on).Style(st.Height(31), st.Padding(0, 14, 0, 14), st.Gap(6),
					st.Hover(st.Background(widget.Pale)), st.Checked(st.Background(widget.Raised),
						st.Shadow(st.BoxShadow{Y: 1, Blur: 4, Color: st.RGBA(10, 20, 40, .14)}))).Children(func() {
					ui.Icon(widget.Vectors()[item.icon]).Style(st.Size(16), st.TextColor(tint))
					ui.Text(item.title).Style(st.SingleLine(true), st.FontSize(13), st.FontWeight(st.Semibold), st.TextColor(tint))
				})
			}
		})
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
