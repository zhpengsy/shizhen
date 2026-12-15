package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"math"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
)

func (d *dashboard) cancelLoading() {
	d.epoch++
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
	history := d.page.Peek() == "history"
	folder := d.s.config().Folder
	// Snapshot on the UI thread. Switching pages should not start another
	// process for a movie whose thumbnail is already displayed.
	cached := make(map[Item]*ui.Bitmap)
	if d.posterFolder == folder {
		for _, item := range d.items.Peek() {
			if poster := d.posters[item.Name]; poster != nil && poster.Peek() != nil {
				cached[item] = poster.Peek()
			}
		}
	}
	go func() {
		items, err := recentFiles(ctx, folder)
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
		})
		// Images can be decoded locally. A single, short-lived decoder serves
		// all visible movies, without pinning a video device in the tray.
		var movies []string
		decoded := false
		for _, item := range visible {
			if ctx.Err() != nil {
				return
			}
			if cached[item] != nil {
				continue
			}
			decoded = true
			path, err := d.s.file(item.Name)
			if err != nil {
				continue
			}
			if filepath.Ext(path) == ".mp4" {
				movies = append(movies, path)
				continue
			}
			still, err := thumbnail(ctx, path)
			if err != nil || ctx.Err() != nil {
				continue
			}
			w.Update(func() {
				if epoch == d.epoch {
					d.posters[item.Name].Set(ui.NewBitmap(still))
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
		if decoded && ctx.Err() == nil {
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
	if in.Decode(&paths) != nil || len(paths) > recentLimit {
		return
	}
	for _, path := range paths {
		if !filepath.IsAbs(path) || !captureFile.MatchString(filepath.Base(path)) || filepath.Ext(path) != ".mp4" {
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
	cmd, err := helper(ctx, posterArg)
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
func (d *dashboard) gallery(history bool) {
	size := ui.Current().Size()
	ui.Row().Style(st.Align(st.Center), st.Gap(10), st.Height(26)).Children(func() {
		if !history {
			sectionTitle("最近文件")
		} else {
			ui.Text("最近 40 个文件").Style(st.TextColor(muted))
		}
		spacer()
		ui.Show(func() bool { return d.mode.Get() == "video" || history }, func() {
			clickRow("剪辑视频", func() { d.startMovie("") }).Style(st.Height(28)).Children(func() {
				glyph("split", 16, muted)
				ui.Text("剪辑视频").Style(st.TextColor(muted), st.FontSize(13))
			})
		})
		clickRow("打开目录", func() { d.check(d.s.OpenFolder()) }).Style(st.Height(28)).Children(func() {
			glyph("folder", 16, muted)
			ui.Text("打开目录").Style(st.TextColor(muted), st.FontSize(13))
		})
		if !history {
			ui.Show(func() bool { return len(d.items.Get()) > 0 }, func() {
				clickRow("查看全部", func() { d.goPage("history"); d.loadGallery() }).Style(st.Height(28)).Children(func() {
					ui.Text("查看全部").Style(st.TextColor(muted), st.FontSize(13))
					glyph("right", 15, muted)
				})
			})
		}
	})
	list := ui.Column()
	if history {
		list.Style(st.Overflow(st.Scroll))
	}
	list.Style(st.Grow(1), st.Gap(15)).Children(func() {
		ui.Dynamic(func() {
			items := d.items.Get()
			if len(items) == 0 {
				ui.Column().Style(st.Grow(1), st.MaxHeight(125), st.Gap(7), st.Radius(12), st.Background(st.Hex("#f6f8fc")), st.Align(st.Center), st.Justify(st.Center)).Children(func() {
					glyph("image", 30, st.Hex("#a5bdf3"))
					ui.Text("截图和录屏会显示在这里").Style(st.TextColor(muted), st.FontSize(13))
				})
				return
			}
			if !history {
				items = items[:min(4, len(items))]
			}
			for row := range (len(items) + 3) / 4 {
				ui.Row().Style(st.Gap(14), st.Height(func() st.Length {
					if history {
						return 116
					}
					return st.Length(clamp(size.Get().Height-408, 86, 116))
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
func (d *dashboard) card(item Item) {
	poster := d.posters[item.Name]
	ext := strings.ToUpper(strings.TrimPrefix(filepath.Ext(item.Name), "."))
	ui.Column().Role(ui.RoleButton).Label(item.Name).Focusable().Tooltip(item.Name).OnClick(func() { d.showPreview(item) }).
		Style(st.Grow(1), st.Width(0), st.Height(st.Fill), st.Gap(5), st.Cursor(st.CursorPointer), st.Radius(9), st.Hover(st.Background(soft))).Children(func() {
		ui.Box().Style(st.Height(90), st.Radius(10), st.Background(soft), st.Overflow(st.Clip)).Children(func() {
			ui.Dynamic(func() {
				if poster != nil && poster.Get() != nil {
					ui.Image(poster.Peek()).Fit(ui.Cover).Style(st.Size(st.Fill))
				}
			})
		}).DrawOver(func(p *ui.Painter, r ui.Rect) {
			badge := box(r.X+7, r.Y+7, 34, 19)
			p.Fill(badge, st.RGBA(24, 37, 62, .77), 5)
			label(p, badge, ext, 10, white, true)
			p.Border(r, st.RGBA(40, 65, 97, .08), 1, 10)
			if !isScreenshot(item.Name) {
				x, y := r.X+r.W/2, r.Y+r.H/2
				p.Fill(box(x-17, y-17, 34, 34), st.RGBA(15, 23, 42, .66), 17)
				p.Icon(vectors()["play"], box(x-8, y-9, 18, 18), white)
			}
		})
		ui.Row().Style(st.Align(st.Center), st.Gap(3)).Children(func() {
			ui.Text(fileDate(item.Created)).Style(st.FontSize(11), st.TextColor(muted))
			spacer()
			ui.Text(fileSize(item.Size)).Style(st.FontSize(11), st.TextColor(muted))
		})
	})
}
func (d *dashboard) stopPreview() {
	if d.page.Peek() == "preview" {
		d.back()
	}
}
func (d *dashboard) closePlayer() {
	if d.s.main != nil && (d.player != nil || d.still != nil) {
		d.s.releaseWhenIdle()
	}
	if d.player != nil {
		d.player.Close()
		d.player = nil
	}
	d.preview = nil
	d.still = nil
	if d.copying {
		d.cancelLoading()
		d.copying = false
		d.message("")
	}
	d.previewFailed = false
	d.strips = nil
}
func (d *dashboard) showPreview(item Item) {
	path, err := d.s.file(item.Name)
	if !d.check(err) {
		return
	}
	d.closePlayer()
	d.cancelLoading()
	ctx, cancel := context.WithCancel(context.Background())
	d.stopLoading = cancel
	epoch := d.epoch
	d.file = item
	d.backPage = d.page.Peek()
	d.goPage("preview")
	w := d.s.main
	// File IO and GIF expansion can take time. An outdated decoder must
	// never replace a later preview or start sound after hiding the app.
	go func() {
		var still *image.RGBA
		var dec *gifPreview
		var err error
		switch filepath.Ext(path) {
		case ".gif":
			dec, err = openGIF(ctx, path)
		case ".mp4":
		default:
			var img image.Image
			img, err = decodeStill(ctx, path)
			if err == nil && ctx.Err() == nil {
				still = rgbaView(img, img.Bounds())
			}
		}
		w.Update(func() {
			if d.epoch != epoch || d.page.Peek() != "preview" {
				if dec != nil {
					dec.Close()
				}
				return
			}
			if err == nil {
				switch {
				case still != nil:
					d.still = still
					size := still.Bounds().Size()
					if size.Y > 640 && size.Y > size.X*3/2 {
						// Tall captures exceed the hardware texture limit on
						// many systems. Keep each strip independently drawable.
						for y := 0; y < size.Y; y += 2048 {
							sub := rgbaView(still, image.Rect(0, y, size.X, min(size.Y, y+2048)))
							d.strips = append(d.strips, ui.NewBitmap(sub))
						}
					} else {
						d.preview = ui.NewBitmap(still)
					}
				case dec != nil:
					d.player, err = ui.NewVideoPlayer(dec)
					if err == nil {
						d.player.SetLoop(true).SetMuted(true)
					} else {
						dec.Close()
					}
				default:
					d.player, err = video.Open(path)
				}
			}
			d.previewFailed = err != nil
			d.revision.Set(d.revision.Peek() + 1)
		})
	}()
}

// Encode exactly the pixels being viewed, off the UI thread. A preview
// that was closed or replaced must not overwrite a later clipboard entry.
func (d *dashboard) copyPreview(send func([]byte) error) {
	if d.copying || d.still == nil {
		return
	}
	d.copying = true
	d.message("正在复制…")
	img, w, epoch := d.still, d.s.main, d.epoch
	go func() {
		var data bytes.Buffer
		err := encodeImage(&data, img, "png")
		w.Update(func() {
			if epoch != d.epoch || d.still != img {
				return
			}
			d.copying = false
			if err == nil {
				err = send(data.Bytes())
			}
			if d.check(err) {
				d.message("图片已复制")
			}
			d.s.releaseWhenIdle()
		})
	}()
}

func (d *dashboard) previewView() {
	item := d.file
	if isScreenshot(item.Name) {
		ui.Shortcut(0, ui.KeyF3, d.pinPreview)
		ui.Shortcut(ui.Ctrl|ui.Shift, ui.KeyC, d.recognizeText)
	}
	ui.Column().Style(st.Grow(1), st.Padding(0, 24, 18, 24), st.Gap(12)).Children(func() {
		ui.Dynamic(func() {
			d.revision.Get()
			player, still := d.player, d.preview
			ui.Box().Style(st.Grow(1), st.Height(0), st.Radius(12), st.Background(ink), st.Overflow(st.Clip), st.Align(st.Center), st.Justify(st.Center)).Children(func() {
				if player != nil {
					ui.Video(player).Fit(ui.Contain).Style(st.Size(st.Fill))
					ui.Show(func() bool { return player.Err() != nil }, func() {
						ui.Text("无法播放，请使用系统应用打开").Style(st.Position(st.Absolute), st.TextColor(white))
					})
				} else if len(d.strips) > 0 {
					ui.ScrollView().Style(st.Size(st.Fill), st.Align(st.Center)).Children(func() {
						for _, part := range d.strips {
							w, h := part.Size()
							ui.Image(part).Fit(ui.FillBox).Style(st.Width(st.Fill), st.MaxWidth(w), st.AspectRatio(float32(w)/float32(h)))
						}
					})
				} else if still != nil {
					ui.Image(still).Fit(ui.Contain).Style(st.Size(st.Fill))
				} else if d.previewFailed {
					ui.Text("无法预览此文件，请点击下方“打开”使用系统应用查看").Style(st.TextColor(white))
				} else {
					ui.Text("正在载入预览…").Style(st.TextColor(white))
				}
			})
			if player != nil {
				ui.Row().Style(st.Align(st.Center), st.Gap(12)).Children(func() {
					ui.Button(func() string { return pick(player.IsPlaying(), "暂停", "播放") }).OnClick(func() {
						if player.Playing() {
							player.Pause()
						} else {
							player.Play()
						}
					})
					if filepath.Ext(item.Name) == ".mp4" {
						seek := ui.NewSignal(0.0)
						ui.Effect(func() { seek.Set(player.Position().Seconds()) })
						ui.Watch(seek.Get, func(v, _ float64) {
							if math.Abs(v-player.Position().Seconds()) > .3 {
								player.Seek(time.Duration(v * float64(time.Second)))
							}
						})
						ui.Dynamic(func() { ui.Slider(seek, 0, max(.001, player.Duration().Seconds())).Style(st.Grow(1)) })
						ui.Text(func() string {
							sec := int(player.Position().Seconds())
							end := int(player.Duration().Seconds())
							return fmt.Sprintf("%02d:%02d / %02d:%02d", sec/60, sec%60, end/60, end%60)
						})
						ui.Button(func() string { return pick(player.Muted(), "开启声音", "静音") }).OnClick(func() { player.SetMuted(!player.Muted()) })
					}
				})
			}
		})
		ui.Row().Style(st.Align(st.Center), st.Gap(8)).Children(func() {
			ui.Text(item.Name).Style(st.Width(0), st.Grow(1), st.SingleLine(true), st.FontSize(13), st.TextColor(muted)).TooltipTruncated()
			actionButton("打开", "external", false, func() { d.check(d.s.OpenFile(item.Name)) })
			actionButton("定位", "folder", false, func() { d.check(d.s.Reveal(item.Name)) })
			if filepath.Ext(item.Name) == ".mp4" {
				actionButton("剪辑", "split", true, func() { d.startMovie(item.Name) })
			}
			if isScreenshot(item.Name) {
				ui.Show(func() bool { d.revision.Get(); return d.still != nil }, func() {
					iconButton("ocr", toolHints["ocr"], d.recognizeText)
					iconButton("pin", "钉在桌面 (F3)", d.pinPreview)
					actionButton("复制", "copy", false, func() { d.copyPreview(copyEncodedPNG) })
					actionButton("编辑", "pen", true, func() { d.check(d.s.Edit(item.Name)) })
				})
			}
		})
	})
}
