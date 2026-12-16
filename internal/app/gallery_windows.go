package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"

	"jietuluping/internal/media"
	"jietuluping/internal/widget"
	"jietuluping/internal/worker"
)

func (d *dashboard) cancelLoading() {
	d.epoch++
	d.listing = false
	if d.stopLoading != nil {
		d.stopLoading()
		d.stopLoading = nil
	}
}

func (d *dashboard) loadGallery() {
	d.cancelLoading()
	w := d.s.main
	if w == nil {
		return
	}
	epoch := d.epoch
	ctx, cancel := context.WithCancel(context.Background())
	d.stopLoading = cancel
	d.listing = true
	history := d.page.Peek() == "history"
	folder := d.s.config().Folder
	// Snapshot on the UI thread. Switching pages should not start another
	// process for a movie whose thumbnail is already displayed.
	cached := make(map[media.Item]*ui.Bitmap)
	if d.posterFolder == folder {
		for _, item := range d.items.Peek() {
			if poster := d.posters[item.Name]; poster != nil && poster.Peek() != nil {
				cached[item] = poster.Peek()
			}
		}
	}
	go func() {
		items, err := media.Recent(ctx, folder)
		if ctx.Err() != nil {
			return
		}
		visible := items
		if !history {
			visible = items[:min(4, len(items))]
		}
		w.Update(func() {
			if ctx.Err() != nil || epoch != d.epoch {
				return
			}
			d.check(err)
			d.posterFolder = folder
			d.posters = make(map[string]*ui.Signal[*ui.Bitmap], len(visible))
			for _, item := range visible {
				d.posters[item.Name] = ui.NewSignal(cached[item])
			}
			d.items.Set(items)
			d.listing = false
			d.loadThumbnails()
		})
	}()
}

func (d *dashboard) selectFilter(filter string) {
	if d.filter.Peek() == filter {
		return
	}
	d.historyScroll.ScrollTo(0, 0)
	d.filter.Set(filter)
	// A pending directory scan will pick up the new filter on completion.
	if !d.listing {
		d.loadThumbnails()
	}
}

func (d *dashboard) loadThumbnails() {
	w := d.s.main
	if w == nil {
		return
	}
	d.cancelLoading()
	var pending []string
	for _, item := range d.galleryItems() {
		if p := d.posters[item.Name]; p != nil && p.Peek() == nil {
			pending = append(pending, item.Name)
		}
	}
	if len(pending) == 0 {
		return
	}
	epoch := d.epoch
	ctx, cancel := context.WithCancel(context.Background())
	d.stopLoading = cancel
	go func() {
		// Images can be decoded locally. A single, short-lived decoder serves
		// all visible movies, without pinning a video device in the tray.
		var movies []string
		for _, name := range pending {
			if ctx.Err() != nil {
				return
			}
			path, err := d.s.file(name)
			if err != nil {
				continue
			}
			if filepath.Ext(path) == ".mp4" {
				movies = append(movies, path)
				continue
			}
			still, err := media.Thumbnail(ctx, path)
			if err != nil || ctx.Err() != nil {
				continue
			}
			w.Update(func() {
				if epoch == d.epoch {
					d.posters[name].Set(ui.NewBitmap(still))
				}
			})
		}
		loadPosters(ctx, movies, func(name string, frame *ui.YUVImage) {
			w.Update(func() {
				if epoch != d.epoch {
					return
				}
				bmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 1, 1)))
				bmp.UpdateYUV(frame)
				d.posters[name].Set(bmp)
			})
		})
		// A long PNG can be much bigger than the visible thumbnails.
		if ctx.Err() == nil {
			mygo.RunOnMain(func() {
				if epoch == d.epoch {
					d.s.releaseWhenIdle()
				}
			})
		}
	}()
}

func posterFrame(path string) *ui.YUVImage {
	reader, err := video.NewReader(path, video.ReaderOptions{MaxWidth: 480, MaxHeight: 300})
	if err != nil {
		return nil
	}
	defer reader.Close()
	frame, _, err := reader.Frame(0)
	if err != nil {
		return nil
	}
	return frame
}

func writePosters(in *json.Decoder, out *json.Encoder) {
	var paths []string
	if in.Decode(&paths) != nil || len(paths) > media.RecentLimit {
		return
	}
	for _, path := range paths {
		if !filepath.IsAbs(path) || !media.IsCaptureName(filepath.Base(path)) || filepath.Ext(path) != ".mp4" {
			return
		}
		if out.Encode(posterFrame(path)) != nil {
			return
		}
	}
}

func loadPosters(ctx context.Context, paths []string, apply func(string, *ui.YUVImage)) {
	if len(paths) == 0 || ctx.Err() != nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd, err := worker.Command(ctx, worker.Posters)
	if err != nil {
		return
	}
	data, _ := json.Marshal(paths)
	cmd.Stdin = bytes.NewReader(data)
	output, err := cmd.StdoutPipe()
	if err != nil {
		return
	}
	defer output.Close()
	if err = cmd.Start(); err != nil {
		return
	}
	dec := json.NewDecoder(output)
	for _, path := range paths {
		var frame *ui.YUVImage
		if dec.Decode(&frame) != nil {
			cancel()
			break
		}
		if frame != nil && ctx.Err() == nil {
			apply(filepath.Base(path), frame)
		}
	}
	_ = cmd.Wait()
}

func fileSize(n int64) string {
	if n < 1024*1024 {
		return fmt.Sprintf("%d KB", max(1, n/1024))
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
}

func fileDate(ms int64) string {
	tm := time.UnixMilli(ms)
	if tm.Format("20060102") == time.Now().Format("20060102") {
		return tm.Format("今天 15:04")
	}
	return tm.Format("01-02 15:04")
}

// Filtering only changes which of the recent files are visible. Keep the
// same order and the same decoded posters while switching categories.
func (d *dashboard) galleryItems() []media.Item {
	items, filter := d.items.Get(), d.filter.Get()
	if filter == "all" {
		return items
	}
	out := make([]media.Item, 0, len(items))
	for _, item := range items {
		if filter == "shot" && media.IsScreenshot(item.Name) || filepath.Ext(item.Name) == filter {
			out = append(out, item)
		}
	}
	return out
}

func (d *dashboard) gallery(history bool) {
	size := ui.Current().Size()
	ui.Row().Style(st.Align(st.Center), st.Gap(14), st.Height(widget.Pick(history, 36, 26))).Children(func() {
		if !history {
			sectionTitle("最近文件")
		} else {
			ui.Dynamic(func() {
				widget.Segments(d.filter.Get(), []string{"all", "shot", ".mp4", ".gif"}, []string{"全部", "截图", "MP4", "GIF"}, nil, d.selectFilter)
			})
			ui.Text(func() string {
				return fmt.Sprintf("显示 %d 项", len(d.galleryItems()))
			}).Style(st.TextColor(widget.Muted), st.FontSize(13)).Tooltip(fmt.Sprintf("筛选最近 %d 个文件", media.RecentLimit))
		}
		widget.Spacer()
		ui.Show(func() bool { return d.mode.Get() == "video" || history }, func() {
			widget.ClickRow("剪辑视频", func() { d.startMovie("") }).Style(st.Height(28)).Children(func() {
				widget.Glyph("split", 16, widget.Muted)
				ui.Text("剪辑视频").Style(st.TextColor(widget.Muted), st.FontSize(13))
			})
		})
		widget.ClickRow("打开目录", func() { d.check(d.s.OpenFolder()) }).Style(st.Height(28)).Children(func() {
			widget.Glyph("folder", 16, widget.Muted)
			ui.Text("打开目录").Style(st.TextColor(widget.Muted), st.FontSize(13))
		})
		if !history {
			ui.Show(func() bool { return len(d.items.Get()) > 0 }, func() {
				widget.ClickRow("查看全部", func() { d.goPage("history"); d.loadGallery() }).Style(st.Height(28)).Children(func() {
					ui.Text("查看全部").Style(st.TextColor(widget.Muted), st.FontSize(13))
					widget.Glyph("right", 15, widget.Muted)
				})
			})
		}
	})
	list := ui.Column()
	if history {
		list.Style(st.Overflow(st.Scroll)).TrackScroll(d.historyScroll)
	}
	list.Style(st.Grow(1), st.Gap(12)).Children(func() {
		ui.Dynamic(func() {
			items := d.galleryItems()
			if len(items) == 0 {
				ui.Column().Style(st.Grow(1), st.MaxHeight(125), st.Gap(7), st.Radius(12), st.Background(st.Hex("#f6f8fc")), st.Align(st.Center), st.Justify(st.Center)).Children(func() {
					widget.Glyph("image", 30, st.Hex("#a5bdf3"))
					hint := "截图和录屏会显示在这里"
					if d.filter.Peek() != "all" {
						hint = "最近文件里没有这类内容"
					}
					ui.Text(hint).Style(st.TextColor(widget.Muted), st.FontSize(13))
				})
				return
			}
			if !history {
				items = items[:min(4, len(items))]
			}
			for row := range (len(items) + 3) / 4 {
				ui.Row().Style(st.Gap(14), st.Height(func() st.Length {
					if history {
						// Leave room for dates under the third row at minimum height.
						return st.Length(widget.Clamp((size.Get().Height-172)/3, 100, 116))
					}
					return st.Length(widget.Clamp(size.Get().Height-408, 86, 116))
				})).Children(func() {
					for col := range 4 {
						i := 4*row + col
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
}

func (d *dashboard) card(item media.Item) {
	poster := d.posters[item.Name]
	ext := strings.ToUpper(strings.TrimPrefix(filepath.Ext(item.Name), "."))
	ui.Column().Role(ui.RoleButton).Label(item.Name).Focusable().Tooltip(item.Name).OnClick(func() { d.showPreview(item) }).
		Style(st.Grow(1), st.Width(0), st.Height(st.Fill), st.Gap(5), st.Cursor(st.CursorPointer), st.Radius(9), st.Hover(st.Background(widget.Soft))).Children(func() {
		ui.Box().Style(st.Height(90), st.Radius(10), st.Background(widget.Soft), st.Overflow(st.Clip)).Children(func() {
			ui.Dynamic(func() {
				if poster != nil && poster.Get() != nil {
					ui.Image(poster.Peek()).Fit(ui.Cover).Style(st.Size(st.Fill))
				}
			})
		}).DrawOver(func(p *ui.Painter, r ui.Rect) {
			badge := widget.Box(r.X+7, r.Y+7, 34, 19)
			p.Fill(badge, st.RGBA(24, 37, 62, .77), 5)
			widget.Label(p, badge, ext, 10, widget.White, true)
			p.Border(r, st.RGBA(40, 65, 97, .08), 1, 10)
			if !media.IsScreenshot(item.Name) {
				x, y := r.X+r.W/2, r.Y+r.H/2
				p.Fill(widget.Box(x-17, y-17, 34, 34), st.RGBA(15, 23, 42, .66), 17)
				p.Icon(widget.Vectors()["play"], widget.Box(x-8, y-9, 18, 18), widget.White)
			}
		})
		ui.Row().Style(st.Align(st.Center), st.Gap(3)).Children(func() {
			ui.Text(fileDate(item.Created)).Style(st.FontSize(11), st.TextColor(widget.Muted))
			widget.Spacer()
			ui.Text(fileSize(item.Size)).Style(st.FontSize(11), st.TextColor(widget.Muted))
		})
	})
}
