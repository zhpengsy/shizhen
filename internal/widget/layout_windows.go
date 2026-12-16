package widget

import (
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func Segments(active string, ids, titles []string, set func(string)) {
	ui.Row().Style(st.Background(Soft), st.Padding(3), st.Gap(2), st.Radius(8)).Children(func() {
		for i, id := range ids {
			selected := id == active
			c := Pick(selected, Link, Muted)
			el := ClickRow(titles[i], func() { set(id) }).Style(st.Height(27), st.Padding(0, 9, 0, 9))
			if len(ids) == 2 {
				el.Style(st.Width(74))
			}
			if selected {
				el.Style(st.Background(Raised), st.Hover(st.Background(Raised)),
					st.Shadow(st.BoxShadow{Y: 1, Blur: 4, Color: st.RGBA(35, 56, 103, .14)}))
			}
			el.Children(func() {
				ui.Text(titles[i]).Style(st.SingleLine(true), st.TextColor(c), st.FontSize(13), st.FontWeight(Pick(selected, st.Semibold, st.Regular)))
			})
		}
	})
}

func Dropdown(title, cur string, ids, names []string, fn func(string)) {
	selected := ui.NewSignal(cur)
	ui.SelectNamed(selected, ids, func(val string) string {
		for i, id := range ids {
			if id == val {
				return names[i]
			}
		}
		return val
	}).Label(title).Style(st.Width(108), st.Height(30), st.FontSize(13), st.BorderWidth(0), st.Background(Surface), st.TextColor(Ink))
	ui.Watch(selected.Get, func(v, _ string) { fn(v) })
}

func ShadeOutside(p *ui.Painter, r, a ui.Rect, c st.Color) {
	for _, b := range []ui.Rect{Box(r.X, r.Y, r.W, a.Y-r.Y), Box(r.X, a.Y+a.H, r.W, r.Y+r.H-a.Y-a.H),
		Box(r.X, a.Y, a.X-r.X, a.H), Box(a.X+a.W, a.Y, r.X+r.W-a.X-a.W, a.H)} {
		if b.W > 0 && b.H > 0 {
			p.Fill(b, c, 0)
		}
	}
}
