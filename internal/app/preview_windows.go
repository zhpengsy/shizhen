package app

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"path/filepath"
	"slices"
	"time"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"

	"jietuluping/internal/media"
	"jietuluping/internal/picker"
	"jietuluping/internal/widget"
)

func (d *dashboard) stopPreview() {
	if d.page.Peek() == "preview" {
		d.back()
	}
}

func (d *dashboard) closePlayer() {
	if d.page.Peek() == "preview" {
		d.cancelLoading()
		d.message("")
	}
	if d.s.main != nil && (d.player != nil || d.still != nil) {
		d.s.releaseWhenIdle()
	}
	if d.player != nil {
		d.player.Close()
		d.player = nil
	}
	d.preview = nil
	d.still = nil
	d.copying = false
	d.previewFailed = false
	d.strips = nil
}

func (d *dashboard) showPreview(item media.Item) {
	if d.page.Peek() == "preview" {
		d.closePlayer()
	} else {
		d.backPage = d.page.Peek()
		d.cancelLoading()
	}
	d.file.Set(item)
	d.goPage("preview")
	w := d.s.main
	if w == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.stopLoading = cancel
	epoch := d.epoch
	// File IO and GIF expansion can take time. An outdated decoder must
	// never replace a later preview or start sound after hiding the app.
	go func() {
		var still *image.RGBA
		var dec *media.GIFPreview
		path, err := d.s.file(item.Name)
		if err == nil && ctx.Err() == nil {
			switch filepath.Ext(path) {
			case ".gif":
				dec, err = media.OpenGIF(ctx, path)
			case ".mp4":
			default:
				var img image.Image
				img, err = media.DecodeStill(ctx, path)
				if err == nil && ctx.Err() == nil {
					still = media.RGBAView(img, img.Bounds())
				}
			}
		}
		if ctx.Err() != nil {
			if dec != nil {
				dec.Close()
			}
			return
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
					if media.IsLongImage(size) {
						// Tall captures exceed the hardware texture limit on
						// many systems. Keep each strip independently drawable.
						for y := 0; y < size.Y; y += 2048 {
							sub := media.RGBAView(still, image.Rect(0, y, size.X, min(size.Y, y+2048)))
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
					if err == nil {
						d.player.SetMuted(d.previewMuted.Peek())
					}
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
		err := media.EncodeImage(&data, img, "png")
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

// Navigation uses the exact order of the current filter. Only the open
// file owns decoded pixels or a player; the rest keep their small posters.
func (d *dashboard) previewNavigation() {
	ui.Dynamic(func() {
		items, name := d.galleryItems(), d.file.Get().Name
		i := slices.IndexFunc(items, func(it media.Item) bool { return it.Name == name })
		if i < 0 || len(items) < 2 {
			ui.Text("文件预览").Style(st.FontWeight(st.Bold), st.FontSize(18))
			return
		}
		step := func(delta int) {
			next := i + delta
			if next >= 0 && next < len(items) {
				d.showPreview(items[next])
			}
		}
		ui.Shortcut(0, ui.KeyLeft, func() { step(-1) })
		ui.Shortcut(0, ui.KeyRight, func() { step(1) })
		ui.Row().Style(st.Align(st.Center), st.Radius(10), st.Background(widget.Soft), st.Padding(3), st.Gap(6)).Children(func() {
			arrow := func(icon, label, tip string, delta int) {
				widget.IconButton(icon, tip, func() { step(delta) }).Label(label).
					Disabled(i+delta < 0 || i+delta >= len(items)).
					Style(st.Hover(st.Background(widget.White)), st.Disabled(st.Opacity(.35), st.Cursor(st.CursorDefault)))
			}
			arrow("left", "上一个文件", "上一个文件  ←", -1)
			ui.Row().Style(st.Width(56), st.Justify(st.Center)).Children(func() {
				ui.Text(fmt.Sprintf("%d / %d", i+1, len(items))).Style(st.FontSize(14), st.FontWeight(st.Semibold))
			})
			arrow("right", "下一个文件", "下一个文件  →", 1)
		})
	})
}

func (d *dashboard) togglePreview() {
	if p := d.player; p != nil {
		if p.Playing() {
			p.Pause()
		} else {
			p.Play()
		}
	}
}

func (d *dashboard) previewView(item media.Item) {
	copyImage := func() { d.copyPreview(media.CopyEncodedPNG) }
	if media.IsScreenshot(item.Name) {
		ui.Shortcut(ui.Ctrl, ui.KeyC, copyImage)
		ui.Shortcut(0, ui.KeyF3, d.pinPreview)
		ui.Shortcut(ui.Ctrl|ui.Shift, ui.KeyC, d.recognizeText)
	} else {
		ui.Shortcut(0, ui.KeySpace, d.togglePreview)
	}
	ui.Column().Style(st.Grow(1), st.Padding(0, 24, 18, 24), st.Gap(12)).Children(func() {
		ui.Dynamic(func() {
			d.revision.Get()
			player, still := d.player, d.preview
			ui.Box().Style(st.Grow(1), st.Height(0), st.Radius(12), st.Background(widget.Ink), st.Overflow(st.Clip), st.Align(st.Center), st.Justify(st.Center)).Children(func() {
				if player != nil {
					ui.Video(player).Fit(ui.Contain).Style(st.Size(st.Fill))
					ui.Show(func() bool { return player.Err() != nil }, func() {
						ui.Text("无法播放，请使用系统应用打开").Style(st.Position(st.Absolute), st.TextColor(widget.White))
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
					ui.Text("无法预览此文件，请点击下方“打开”使用系统应用查看").Style(st.TextColor(widget.White))
				} else {
					ui.Text("正在载入预览…").Style(st.TextColor(widget.White))
				}
			})
			if player != nil {
				ui.Row().Style(st.Align(st.Center), st.Gap(12)).Children(func() {
					ui.Button(func() string { return widget.Pick(player.IsPlaying(), "暂停", "播放") }).Tooltip("播放或暂停  空格").OnClick(d.togglePreview)
					if filepath.Ext(item.Name) == ".mp4" {
						seek := ui.NewSignal(0.0)
						// Distinguish clock updates from an actual slider move. A
						// short clip still needs seeks smaller than 300 ms.
						var clock float64
						ui.Watch(player.Position, func(at, _ time.Duration) {
							clock = at.Seconds()
							seek.Set(clock)
						})
						ui.Watch(seek.Get, func(v, _ float64) {
							if v != clock {
								player.Seek(time.Duration(v * float64(time.Second)))
							}
						})
						ui.DynamicOn(player.Duration, func(duration time.Duration) {
							ui.Slider(seek, 0, max(.001, duration.Seconds())).Label("播放进度").Style(st.Grow(1))
						})
						ui.Text(func() string {
							sec := int(player.Position().Seconds())
							end := int(player.Duration().Seconds())
							return fmt.Sprintf("%02d:%02d / %02d:%02d", sec/60, sec%60, end/60, end%60)
						})
						ui.Button(func() string { return widget.Pick(d.previewMuted.Get(), "开启声音", "静音") }).OnClick(func() {
							d.previewMuted.Set(!d.previewMuted.Peek())
							player.SetMuted(d.previewMuted.Peek())
						})
					}
				})
			}
		})
		ui.Row().Style(st.Align(st.Center), st.Gap(8)).Children(func() {
			ui.Column().Style(st.Width(0), st.Grow(1), st.Gap(3)).Children(func() {
				ui.Text(item.Name).Style(st.SingleLine(true), st.FontSize(13), st.FontWeight(st.Semibold)).TooltipTruncated()
				ui.Text(func() string {
					d.revision.Get()
					w, h := 0, 0
					if d.still != nil {
						w, h = d.still.Rect.Dx(), d.still.Rect.Dy()
					} else if d.player != nil {
						w, h = d.player.Size()
					}
					if w > 0 && h > 0 {
						return fmt.Sprintf("%d × %d    ·    %s", w, h, fileSize(item.Size))
					}
					return fileSize(item.Size)
				}).Style(st.SingleLine(true), st.FontSize(12), st.TextColor(widget.Muted))
			})
			widget.ActionButton("打开", "external", false, func() { d.check(d.s.OpenFile(item.Name)) })
			widget.ActionButton("定位", "folder", false, func() { d.check(d.s.Reveal(item.Name)) })
			if filepath.Ext(item.Name) == ".mp4" {
				widget.ActionButton("剪辑", "split", true, func() { d.startMovie(item.Name) })
			}
			if media.IsScreenshot(item.Name) {
				ui.Show(func() bool { d.revision.Get(); return d.still != nil }, func() {
					widget.IconButton("ocr", picker.ToolHint("ocr"), d.recognizeText)
					widget.IconButton("pin", "钉在桌面 (F3)", d.pinPreview)
					widget.ActionButton("复制", "copy", false, copyImage)
					widget.ActionButton("编辑", "pen", true, func() { d.check(d.s.Edit(item.Name)) })
				})
			}
		})
	})
}
