package capture

import (
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"runtime"
	"time"

	"github.com/egoist/mygo/plugins/audiocapture"
)

const ticksPerSecond = 10_000_000 // Media Foundation time is in units of 100 ns.

type Options struct {
	Rect   image.Rectangle
	Path   string
	Format string
	FPS    int
	Audio  string
	Cursor bool
}

type Progress struct {
	Elapsed time.Duration
	Paused  bool
	Saving  bool
}

// VideoRect trims at most the last column and row for 4:2:0 input.
func VideoRect(r image.Rectangle) (image.Rectangle, error) {
	if r.Dx() < 64 || r.Dy() < 64 {
		return image.Rectangle{}, errors.New("录制区域至少需要 64 × 64 像素")
	}
	r.Max.X -= r.Dx() % 2
	r.Max.Y -= r.Dy() % 2
	return r, nil
}

// Record runs until cancellation and then finalizes the selected format.
// A non-empty warning together with a nil error indicates a playable partial file.
func Record(ctx context.Context, opts Options, toggle <-chan struct{}, notify func(Progress)) (warning string, err error) {
	r, err := VideoRect(opts.Rect)
	if err != nil {
		return "", err
	}
	opts.Rect = r
	return guardRecording(ctx, opts, time.Second, availableSpace, func(run context.Context) (string, error) {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		surface, err := newSurface(r)
		if err != nil {
			return "", err
		}
		defer surface.close()
		return recordFrames(run, opts, toggle, notify, nil, func() ([]byte, error) {
			return surface.pixels, surface.grab(opts.Cursor)
		})
	})
}

// Both encoders share the pause clock and capture cadence. GIF never opens
// Media Foundation or an audio device, even if MP4 has sound enabled.
func recordFrames(ctx context.Context, opts Options, toggle <-chan struct{}, notify func(Progress),
	backend audiocapture.Backend, grab func() ([]byte, error)) (warning string, err error) {
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	var sink mfSink
	var animation *gifSink
	var audio *audiocapture.Recorder
	frame := sink.frame
	switch opts.Format {
	case "gif":
		if opts.FPS != 5 && opts.FPS != 10 && opts.FPS != 15 {
			return "", errors.New("GIF 帧率需为 5、10 或 15")
		}
		file, e := os.Create(opts.Path)
		if e != nil {
			return "", e
		}
		defer func() {
			if e := file.Close(); err == nil {
				err = e
			}
		}()
		animation = newGIFSink(file, opts.Rect.Size())
		frame = animation.frame
	case "", "mp4":
		if opts.FPS != 15 && opts.FPS != 24 && opts.FPS != 30 {
			return "", errors.New("MP4 帧率需为 15、24 或 30")
		}
		if err = startupMF(); err != nil {
			return "", err
		}
		defer shutdownMF()
		sink.spec = videoSpec{path: opts.Path, w: opts.Rect.Dx(), h: opts.Rect.Dy(), fps: opts.FPS, sound: opts.Audio != "off"}
		defer free(&sink.writer)
		if err = sink.open(true); err != nil {
			free(&sink.writer)
			if err = sink.open(false); err != nil {
				return "", err
			}
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		audio, err = openAudio(opts.Audio, backend)
		if err != nil {
			return "", err
		}
		if audio != nil {
			defer audio.Close()
		}
	default:
		return "", errors.New("不支持的录制格式")
	}
	pixels, err := grab()
	if err != nil {
		return "", err
	}
	begin := time.Now()
	period := time.Second / time.Duration(opts.FPS)
	frameTicks := int64(period / 100)
	if err = frame(pixels, 0, frameTicks); err != nil {
		return "", err
	}

	var pausedAt time.Time
	var elapsed time.Duration
	var lastTick int64
	var soundFrames int64
	ticker := time.NewTicker(period)
	defer ticker.Stop()
	notify(Progress{})
	var lastUpdate time.Duration
loop:
	for {
		select {
		case <-ctx.Done():
			break loop
		case <-toggle:
			if pausedAt.IsZero() {
				pausedAt = time.Now()
				elapsed = pausedAt.Sub(begin)
				ticker.Stop()
				if audio != nil {
					if err = audio.Pause(); err != nil {
						err = fmt.Errorf("无法暂停声音采集 (%w)", err)
						break loop
					}
				}
			} else {
				begin = begin.Add(time.Since(pausedAt))
				pausedAt = time.Time{}
				if audio != nil {
					if err = audio.Resume(); err != nil {
						err = fmt.Errorf("无法恢复声音采集 (%w)", err)
						break loop
					}
				}
				ticker.Reset(period)
			}
			notify(Progress{Elapsed: elapsed, Paused: !pausedAt.IsZero()})
		case <-ticker.C:
			if !pausedAt.IsZero() {
				continue
			}
			if pixels, err = grab(); err != nil {
				break loop
			}
			elapsed = time.Since(begin)
			// Use the monotonic clock instead of a frame count. A busy encoder
			// can drop frames without speeding up the resulting movie.
			stamp := int64(elapsed / 100)
			if stamp-lastTick < frameTicks/2 {
				continue
			}
			if err = frame(pixels, stamp, frameTicks); err != nil {
				break loop
			}
			lastTick = stamp
			if audio != nil {
				// Keep a small margin for the device and resampler latency.
				until := stamp*sampleRate/ticksPerSecond - sampleRate/10
				soundFrames, err = sink.soundTo(audio, soundFrames, until)
				if err != nil {
					break loop
				}
			}
			if elapsed/time.Second != lastUpdate/time.Second {
				notify(Progress{Elapsed: elapsed})
				lastUpdate = elapsed
			}
		}
	}
	if pausedAt.IsZero() {
		elapsed = time.Since(begin)
	}
	if audio != nil {
		_ = audio.Stop()
	}
	notify(Progress{Elapsed: elapsed, Saving: true})
	if audio != nil && err == nil {
		_, err = sink.soundTo(audio, soundFrames, (lastTick+frameTicks)*sampleRate/ticksPerSecond)
	}
	if err != nil {
		warning = "录制提前结束，已保留可用部分。" + err.Error()
	}
	if animation != nil {
		return warning, animation.finish(int64(elapsed / 100))
	}
	return warning, sink.finish()
}

func openAudio(mode string, backend audiocapture.Backend) (*audiocapture.Recorder, error) {
	if mode == "off" {
		return nil, nil
	}
	if mode != "system" && mode != "mic" {
		return nil, errors.New("请选择有效的声音来源")
	}
	rec, err := audiocapture.Open(audiocapture.Options{
		SystemAudio: mode == "system", Format: audiocapture.PresetStudio, Backend: backend,
	})
	if err == nil {
		if err = rec.Start(); err == nil {
			return rec, nil
		}
		_ = rec.Close()
	}
	return nil, fmt.Errorf("声音设备不可用，请检查设备和录音权限，或选择静音重试 (%w)", err)
}

func (s *mfSink) soundTo(rec *audiocapture.Recorder, from, to int64) (int64, error) {
	if err := rec.Err(); err != nil {
		return from, fmt.Errorf("声音采集中断 (%w)", err)
	}
	for from < to {
		n := min(to-from, sampleRate/10)
		start, end := from*ticksPerSecond/sampleRate, (from+n)*ticksPerSecond/sampleRate
		err := s.write(s.audio, int(n)*4, func(buf []byte) {
			// WASAPI loopback may deliver no packets while the desktop is
			// silent. Fill that gap with silence instead of stalling video.
			ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
			defer cancel()
			for len(buf) > 0 {
				read, err := rec.ReadPCM16(ctx, buf)
				buf = buf[read:]
				if read == 0 || err != nil {
					clear(buf)
					break
				}
			}
		}, start, end-start)
		if err != nil {
			return from, err
		}
		from += n
	}
	return from, nil
}
