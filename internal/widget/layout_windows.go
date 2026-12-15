package widget

import (
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func Segments(active string, ids, titles, icons []string, set func(string)) {
	tabs := len(icons) > 0
	ui.Row().Style(st.Background(Soft), st.Padding(Pick(tabs, 4, 3)), st.Gap(2), st.Radius(Pick(tabs, 12, 8))).Children(func() {
		for i, id := range ids {
			selected := id == active
			c := Pick(selected, Blue, Muted)
			el := ClickRow(titles[i], func() { set(id) }).Style(st.Height(Pick(tabs, 34, 27)), st.Padding(0, 9, 0, 9))
			if tabs {
				el.Style(st.Width(96))
			} else if len(ids) == 2 {
				el.Style(st.Width(74))
			}
			if selected {
				el.Style(st.Background(White), st.Hover(st.Background(White)),
					st.Shadow(st.BoxShadow{Y: 1, Blur: 4, Color: st.RGBA(35, 56, 103, .14)}))
			}
			el.Children(func() {
				if tabs {
					Glyph(icons[i], 18, c)
				}
				ui.Text(titles[i]).Style(st.SingleLine(true), st.TextColor(c), st.FontSize(Pick(tabs, 14, 13)), st.FontWeight(Pick(selected, st.Semibold, st.Regular)))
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
	}).Label(title).Style(st.Width(108), st.Height(30), st.FontSize(13), st.BorderWidth(0), st.Background(White))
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
