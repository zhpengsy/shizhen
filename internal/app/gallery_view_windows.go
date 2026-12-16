package app

import (
	"fmt"
	"path/filepath"
	"strings"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/media"
	"jietuluping/internal/widget"
)

const (
	galleryGap   = 14
	galleryTitle = 34
)

// At the minimum window size the dashboard still fits two full rows.
// A larger window reveals more files rather than just stretching the posters.
type galleryGrid struct{ cols, rows int }

func gallerySpace(height float32) float32 {
	return height - (homeHeader + homeTop + homeBottom + homeGap + galleryTitle + galleryGap) - toolHeight(height)
}

func galleryLayout(width, height float32, history bool) galleryGrid {
	cols := max(4, min(8, int((width-2*homeInset+galleryGap)/(172+galleryGap))))
	rows := min((media.RecentLimit+cols-1)/cols, max(2, int((gallerySpace(height)+galleryGap)/(127+galleryGap))))
	if history {
		rows = 0
	}
	return galleryGrid{cols, rows}
}

func (d *dashboard) gallery(history bool) {
	size := ui.Current().Size()
	ui.Row().Style(st.Align(st.Center), st.Gap(14), st.Height(galleryTitle), st.NoShrink(true)).Children(func() {
		if !history {
			ui.Text("最近文件").Style(st.FontSize(18), st.FontWeight(st.Bold))
		}
		ui.Dynamic(func() {
			widget.Segments(d.filter.Get(), []string{"all", "shot", ".mp4", ".gif"}, []string{"全部", "截图", "MP4", "GIF"}, d.selectFilter)
		})
		if history {
			ui.Text(func() string { return fmt.Sprintf("显示 %d 项", len(d.galleryItems())) }).Style(st.TextColor(widget.Muted), st.FontSize(13)).Tooltip(fmt.Sprintf("筛选最近 %d 个文件", media.RecentLimit))
		}
		widget.Spacer()
		if history {
			widget.ClickRow("剪辑视频", func() { d.startMovie("") }).Style(st.Height(30)).Children(func() {
				widget.Glyph("split", 16, widget.Muted)
				ui.Text("剪辑视频").Style(st.TextColor(widget.Muted), st.FontSize(13))
			})
			widget.ClickRow("打开目录", func() { d.check(d.s.OpenFolder()) }).Style(st.Height(30)).Children(func() {
				widget.Glyph("folder", 16, widget.Muted)
				ui.Text("打开目录").Style(st.TextColor(widget.Muted), st.FontSize(13))
			})
		} else {
			ui.Show(func() bool { return len(d.items.Get()) > 0 }, func() {
				widget.ClickRow("查看全部", func() { d.goPage("history"); d.loadGallery() }).Style(st.Height(32), st.Gap(3), st.Padding(0, 4, 0, 8)).Children(func() {
					ui.Text("查看全部").Style(st.TextColor(widget.Muted), st.FontSize(13))
					widget.Glyph("right", 15, widget.Muted)
				})
			})
		}
	})
	if !history {
		ui.Box().Style(st.Height(galleryGap))
	}
	list := ui.Column().Style(st.Grow(1), st.Height(0), st.Gap(galleryGap))
	if history {
		list.Style(st.Overflow(st.Scroll)).TrackScroll(d.historyScroll)
	}
	list.Children(func() {
		ui.DynamicOn(func() galleryGrid {
			s := size.Get()
			return galleryLayout(s.Width, s.Height, history)
		}, func(grid galleryGrid) {
			if !history {
				limit := min(media.RecentLimit, grid.rows*grid.cols)
				if limit != d.homeLimit {
					d.homeLimit = limit
					if !d.listing {
						d.loadThumbnails()
					}
				}
			}
			ui.Dynamic(func() {
				items := d.visibleItems()
				if len(items) == 0 {
					d.emptyGallery()
					return
				}
				for row := range (len(items) + grid.cols - 1) / grid.cols {
					ui.Row().Style(st.Gap(galleryGap), st.NoShrink(true), st.Height(func() st.Length {
						s := size.Get()
						if history {
							return st.Length(widget.Clamp((s.Width-56)/float32(grid.cols)*.54+26, 108, 174))
						}
						return st.Length((gallerySpace(s.Height)+galleryGap)/float32(grid.rows) - galleryGap)
					})).Children(func() {
						for col := range grid.cols {
							i := row*grid.cols + col
							if i >= len(items) {
								ui.Box().Style(st.Grow(1), st.Width(0))
								continue
							}
							d.card(items[i])
						}
					})
				}
			})
		})
	})
}

func (d *dashboard) emptyGallery() {
	ui.Column().Style(st.Grow(1), st.Gap(8), st.Radius(14), st.Background(widget.Pair("#f7f9fc", "#1c222e")), st.Align(st.Center), st.Justify(st.Center)).Children(func() {
		ui.Image(homeArt()["empty"]).Style(st.Size(100, 76))
		hint := "截图和录屏会显示在这里"
		if d.filter.Get() != "all" {
			hint = "最近文件里没有这类内容"
		}
		ui.Text(hint).Style(st.TextColor(widget.Muted), st.FontSize(14))
	})
}

func (d *dashboard) card(item media.Item) {
	poster := d.posters[item.Name]
	ext := strings.ToUpper(strings.TrimPrefix(filepath.Ext(item.Name), "."))
	preview := func() { d.showPreview(item) }
	action, icon, run := "定位", "folder", func() { d.check(d.s.Reveal(item.Name)) }
	screenshot := media.IsScreenshot(item.Name)
	switch {
	case ext == "MP4":
		action, icon, run = "剪辑", "split", func() { d.startMovie(item.Name) }
	case screenshot:
		action, icon, run = "编辑", "pen", func() { d.check(d.s.Edit(item.Name)) }
	}
	ui.Column().Style(st.Grow(1), st.Width(0), st.Height(st.Fill), st.Gap(4)).Children(func() {
		ui.Box().Role(ui.RoleButton).Label(item.Name).Focusable().OnClick(preview).Tooltip(item.Name+"    "+fileSize(item.Size)).
			PopoverMenu(func(m *ui.Menu) {
				m.Item("预览").OnClick(preview)
				if action != "定位" {
					m.Item(action).Disabled(screenshot && d.isRecording()).OnClick(run)
				}
				m.Separator()
				m.Item("在文件夹中显示").OnClick(func() { d.check(d.s.Reveal(item.Name)) })
				m.Item("用系统应用打开").OnClick(func() { d.check(d.s.OpenFile(item.Name)) })
			}).
			Style(st.Height(0), st.Grow(1), st.Radius(10), st.Overflow(st.Clip), st.Cursor(st.CursorPointer), st.Background(widget.Soft),
				st.BorderWidth(1), st.BorderColor(widget.Stroke), st.Hover(st.BorderColor(widget.Link)), st.FocusVisible(st.BorderColor(widget.Link))).
			Children(func() {
				ui.Dynamic(func() {
					if poster != nil && poster.Get() != nil {
						ui.Image(poster.Peek()).Fit(ui.Cover).Style(st.Size(st.Fill))
					}
				})
			}).DrawOver(func(p *ui.Painter, r ui.Rect) {
			badge := widget.Box(r.X+7, r.Y+7, 35, 19)
			p.Fill(badge, st.RGBA(19, 33, 60, .8), 5)
			widget.Label(p, badge, ext, 11, widget.White, true)
			if !media.IsScreenshot(item.Name) {
				x, y := r.X+r.W/2, r.Y+r.H/2
				p.Fill(widget.Box(x-16, y-16, 32, 32), st.RGBA(19, 33, 60, .65), 16)
				p.Icon(widget.Vectors()["play"], widget.Box(x-7, y-8, 17, 17), widget.White)
			}
		})
		ui.Row().Style(st.Align(st.Center), st.Height(24), st.Gap(4)).Children(func() {
			ui.Text(fileDate(item.Created)).Style(st.FontSize(12), st.SingleLine(true), st.TextColor(widget.Muted))
			widget.Spacer()
			ui.Text(fileSize(item.Size)).Style(st.FontSize(11), st.TextColor(widget.Muted), st.SingleLine(true))
			widget.IconButton(icon, action+" "+item.Name, run).
				Disabled(func() bool { return screenshot && d.isRecording() }).
				Style(st.Size(24), st.Disabled(st.Opacity(.42)))
		})
	})
}
