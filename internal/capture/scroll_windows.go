package capture

import (
	"context"
	"image"
	"runtime"
	"time"
)

type ScrollProgress struct {
	Height  int
	Hint    string
	Warning bool
	Auto    bool
	Full    bool
}

type scrollControl struct {
	ScrollProgress
	wheel                   func() bool
	sent, changed, badSince time.Time
	stepHeight              int
}

func (c *scrollControl) toggleAuto() {
	if c.Full {
		return
	}
	c.Auto = !c.Auto
	c.sent = time.Time{}
	c.Warning = false
	c.Hint = "已暂停，可手动向下滚动"
	if c.Auto {
		c.Hint = "自动滚动中，随时可暂停"
	}
}

func (c *scrollControl) observe(result scrollStatus, height int, now time.Time) {
	c.Height = height
	if result == atLimit {
		c.Auto, c.Full, c.Warning = false, true, true
		c.Hint = "已达长度上限，请点完成"
		return
	}
	if result == unmatched || result == reversed {
		if c.badSince.IsZero() {
			c.badSince = now
		}
		// Wait out the intermediate frames of smooth scrolling.
		if now.Sub(c.badSince) >= 200*time.Millisecond {
			c.Auto, c.Warning = false, true
			c.Hint = "未对齐，请向上回滚一点"
			if result == reversed {
				c.Hint = "已截过这里，请向下滚动"
			}
		}
		return
	}
	if result == appended || !c.badSince.IsZero() {
		c.badSince = time.Time{}
		c.Warning = false
		c.Hint = "已对齐，可继续滚动或完成"
		if c.Auto {
			c.Hint = "自动滚动中，随时可暂停"
		}
	}
	if result == appended {
		c.changed = now
	}
	if !c.Auto {
		return
	}

	// Only advance again after the previous step was actually stitched.
	// An unsupported target or the end of the page stops at one empty step.
	if !c.sent.IsZero() && height == c.stepHeight {
		if now.Sub(c.sent) >= 950*time.Millisecond {
			c.Auto = false
			c.Hint = "没有新内容，可手动滚动或完成"
		}
		return
	}
	if now.Sub(c.sent) < 240*time.Millisecond || now.Sub(c.changed) < 85*time.Millisecond {
		return
	}
	if !c.wheel() {
		c.Auto, c.Warning = false, true
		c.Hint = "自动滚动已暂停，请手动滚动"
		return
	}
	c.sent, c.stepHeight = now, height
}

// Scroll defaults to manual scrolling. A separate explicit toggle enables
// one wheel step at a time, scoped to the window the user selected.
func Scroll(ctx context.Context, r image.Rectangle, finish, toggle <-chan struct{}, report func(ScrollProgress)) (*image.RGBA, error) {
	if err := CheckScrollSize(r.Size()); err != nil {
		return nil, err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	screen, err := newSurface(r)
	if err != nil {
		return nil, err
	}
	defer screen.close()
	if err := screen.grab(false); err != nil {
		return nil, err
	}
	// The matcher treats the first three channels symmetrically. Use GDI's
	// BGRA directly and swap red/blue once, only for the finished document.
	frame := &image.RGBA{Pix: screen.pixels, Stride: r.Dx() * 4, Rect: image.Rectangle{Max: r.Size()}}
	s := newStitcher(frame)
	last := ScrollProgress{Height: r.Dy(), Hint: "在框内向下滚动，或点自动滚动"}
	control := scrollControl{ScrollProgress: last, wheel: scrollTarget(r)}
	report(last)
	ticker := time.NewTicker(40 * time.Millisecond)
	defer ticker.Stop()
	var finishing time.Time
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-finish:
			if finishing.IsZero() {
				finishing = time.Now()
			}
			control.Auto = false
			toggle, finish = nil, nil
		case <-toggle:
			control.toggleAuto()
		case <-ticker.C:
		}
		if !control.Full {
			if err := screen.grab(false); err != nil {
				return nil, err
			}
			result := s.add(frame)
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if len(finish) > 0 || len(toggle) > 0 {
				continue
			}
			control.observe(result, s.image.Rect.Dy(), time.Now())
			if control.Full {
				ticker.Stop()
				toggle = nil
			}
		}
		if !finishing.IsZero() {
			// A final flick can still be in flight when the user clicks Done.
			elapsed := time.Since(finishing)
			if control.Full || elapsed >= 400*time.Millisecond || (elapsed >= 120*time.Millisecond && time.Since(control.changed) >= 90*time.Millisecond) {
				break
			}
		} else if control.ScrollProgress != last {
			last = control.ScrollProgress
			report(last)
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	bgraToRGBA(s.image.Pix, s.image.Pix)
	return s.image, nil
}
