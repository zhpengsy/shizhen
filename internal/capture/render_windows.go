package capture

import (
	"context"
	"errors"
	"image"
	"os"
	"runtime"
	"time"

	"github.com/egoist/mygo/ui/video"
	"jietuluping/internal/editor"
)

type RenderOptions struct {
	GIF      bool
	Raster   Rasterize
	Progress func(int)
}

// Simple MP4 trims use the system composition. Edited pictures use a single
// streaming pass through the recorder's existing MP4 or delta GIF writer.
func RenderProject(ctx context.Context, p editor.Project, path string, o RenderOptions) (err error) {
	if !p.Valid() {
		return errors.New("视频、轨道或导出设置无效")
	}
	if !o.GIF && !p.RenderFrames() {
		return RenderMP4(ctx, p.Clips, path)
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	size, fps := p.Format(o.GIF)
	if size.X < 1 || size.Y < 1 || size.X > 16384 || size.Y > 16384 || size.X*size.Y > 40_000_000 {
		return errors.New("导出尺寸超出限制")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var sink mfSink
	var gif *gifSink
	var mixer movieMixer
	if o.GIF {
		f, e := os.Create(path)
		if e != nil {
			return e
		}
		defer func() {
			if e := f.Close(); err == nil {
				err = e
			}
		}()
		gif = newGIFSink(f, size)
	} else {
		if err = startupMF(); err != nil {
			return err
		}
		defer shutdownMF()
		bg := p.Music
		mixer.bg, err = openMix(bg.Path, bg.In, 1, bg.Volume, false)
		if err != nil {
			return err
		}
		defer mixer.bg.close()
		if s := mixer.bg; s != nil {
			var duration time.Duration
			if s.dec.Len() > 0 {
				duration = time.Duration(float64(s.dec.Len()) / float64(s.dec.SampleRate()) * float64(time.Second))
			}
			s.rangeAt(bg.Start, bg.End(p.Clips.Duration(), duration), bg.FadeIn, bg.FadeOut)
		}
		sink.spec = videoSpec{path: path, w: size.X, h: size.Y, fps: fps, sound: true, quality: p.Output.Quality}
		defer free(&sink.writer)
		if err = sink.open(true); err != nil {
			free(&sink.writer)
			if err = sink.open(false); err != nil {
				return err
			}
		}
	}
	rgba := image.NewRGBA(image.Rectangle{Max: size})
	total := p.Clips.Duration().Nanoseconds() / 100
	progress := -1
	var elapsed time.Duration
	for _, clip := range p.Clips {
		if err = ctx.Err(); err != nil {
			return err
		}
		// Scope all readers, decoded artwork and samples to the current clip.
		err = func() error {
			canvas, err := NewCompositor(clip, size, o.Raster)
			if err != nil {
				return err
			}
			reader, err := video.NewReader(clip.Path, video.ReaderOptions{})
			if err != nil {
				return err
			}
			defer reader.Close()
			var voice *mixStream
			if gif == nil {
				voice, err = openMix(clip.Path, clip.In, clip.Rate(), clip.Volume, true)
				if err != nil {
					return err
				}
				defer voice.close()
				if voice != nil {
					voice.rangeAt(elapsed, elapsed+clip.Len(), clip.FadeIn, clip.FadeOut)
				}
			}
			start, end := elapsed.Nanoseconds()/100, (elapsed+clip.Len()).Nanoseconds()/100
			for i := int64(0); ; i++ {
				if err := ctx.Err(); err != nil {
					return err
				}
				stamp := start + i*ticksPerSecond/int64(fps)
				if stamp >= end {
					break
				}
				next := min(end, start+(i+1)*ticksPerSecond/int64(fps))
				if end-next < ticksPerSecond/int64(fps)/2 {
					next = end
				}
				sourceAt := min(clip.Out-1, clip.In+clip.Source(time.Duration(stamp-start)*100))
				frame, _, err := reader.Frame(sourceAt)
				if err != nil {
					return err
				}
				local := time.Duration(stamp-start) * 100
				if err = canvas.PaintAt(rgba, frame, Scene{Local: local, At: elapsed + local, Items: p.Items}); err != nil {
					return err
				}
				// The same in-place red/blue swap maps RGBA back to BGRA.
				bgraToRGBA(rgba.Pix, rgba.Pix)
				if gif != nil {
					err = gif.frame(rgba.Pix, stamp, next-stamp)
				} else {
					err = sink.frame(rgba.Pix, stamp, next-stamp)
					if err == nil {
						err = mixer.writeUntil(&sink, voice, next)
					}
				}
				if err != nil {
					return err
				}
				if o.Progress != nil {
					n := int(100 * next / total)
					if n != progress {
						progress = n
						o.Progress(n)
					}
				}
				if next == end {
					break
				}
			}
			return nil
		}()
		if err != nil {
			return err
		}
		elapsed += clip.Len()
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if gif != nil {
		return gif.finish(total)
	}
	return sink.finish()
}
