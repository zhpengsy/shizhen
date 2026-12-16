package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"

	"jietuluping/internal/media"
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
		w.Update(func() {
			if ctx.Err() != nil || epoch != d.epoch {
				return
			}
			d.check(err)
			d.posterFolder = folder
			d.posters = make(map[string]*ui.Signal[*ui.Bitmap], len(items))
			for _, item := range items {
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
	if d.page.Peek() == "home" {
		// The history page starts here, but changing its filter is local to it.
		d.homeFilter = filter
	}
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
	for _, item := range d.visibleItems() {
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
	if n >= 1<<30 {
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	}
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

// Apply the limit after filtering. An older MP4 is still visible even if
// the eight newest files are screenshots. Preview navigation uses all matches.
func (d *dashboard) visibleItems() []media.Item {
	items := d.galleryItems()
	if d.page.Peek() == "home" {
		return items[:min(d.homeLimit, len(items))]
	}
	return items
}
