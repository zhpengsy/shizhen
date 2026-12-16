package movie

import (
	"context"
	"encoding/json"
	"image"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"

	"jietuluping/internal/capture"
	edit "jietuluping/internal/editor"
	"jietuluping/internal/worker"
)

type thumbnailRequest struct {
	Path string
	At   time.Duration
}

// The source reader's hardware device can outlive Reader.Close for the
// lifetime of the process. Keep it out of ordinary editing sessions.
type thumbnailReader struct {
	path   string
	reader *video.Reader
}

func (r *thumbnailReader) close() {
	if r.reader != nil {
		r.reader.Close()
	}
	*r = thumbnailReader{}
}

func (r *thumbnailReader) frame(q thumbnailRequest) *ui.YUVImage {
	if r.path != q.Path {
		r.close()
		r.path = q.Path
		r.reader, _ = video.NewReader(q.Path, video.ReaderOptions{MaxWidth: 180, MaxHeight: 108})
	}
	if r.reader == nil {
		return nil
	}
	frame, _, _ := r.reader.Frame(q.At)
	return frame
}

// WriteFilmstrip serves one editor over private pipes. No window, player,
// audio engine or project state is needed to read the requested pictures.
func WriteFilmstrip(in *json.Decoder, out *json.Encoder) {
	var reader thumbnailReader
	defer reader.close()
	for {
		var q thumbnailRequest
		if in.Decode(&q) != nil || !filepath.IsAbs(q.Path) || !strings.EqualFold(filepath.Ext(q.Path), ".mp4") || q.At < 0 {
			return
		}
		if out.Encode(reader.frame(q)) != nil {
			return
		}
	}
}

type thumbnailBatch struct {
	keys  []movieFrame
	local bool
}

type filmstripPipe struct {
	cmd     *exec.Cmd
	input   io.WriteCloser
	send    *json.Encoder
	receive *json.Decoder
}

func startFilmstrip(ctx context.Context) (*filmstripPipe, error) {
	cmd, err := worker.Command(ctx, worker.Filmstrip)
	if err != nil {
		return nil, err
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		in.Close()
		out.Close()
		return nil, err
	}
	return &filmstripPipe{cmd, in, json.NewEncoder(in), json.NewDecoder(out)}, nil
}

func (p *filmstripPipe) finish() error {
	p.input.Close()
	return p.cmd.Wait()
}

func (p *filmstripPipe) frame(q thumbnailRequest) (*ui.YUVImage, error) {
	timeout := time.AfterFunc(30*time.Second, func() { _ = p.cmd.Process.Kill() })
	defer timeout.Stop()
	if err := p.send.Encode(q); err != nil {
		return nil, err
	}
	var frame *ui.YUVImage
	if err := p.receive.Decode(&frame); err != nil {
		return nil, err
	}
	return frame, nil
}

func movieBitmap(frame *ui.YUVImage) *ui.Bitmap {
	if frame == nil {
		return nil
	}
	b := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 1, 1)))
	b.UpdateYUV(frame)
	return b
}

// Decode a small batch at a time. The next paint requests only the missing
// frames in the current viewport, even after a long jump or a zoom.
func (s *movieStrip) request(keys []movieFrame) {
	if len(keys) == 0 || s.loading || s.m.win == nil || s.m.closed {
		return
	}
	s.loading = true
	if s.batches == nil {
		s.batches = make(chan thumbnailBatch, 1)
		go s.loadFilmstrip()
	}
	s.batches <- thumbnailBatch{keys: keys[:min(6, len(keys))], local: s.m.canvas.queue != nil}
}

const filmstripIdle = 750 * time.Millisecond

// Keep one decoder across adjacent batches and rapid zooms. A canvas
// already compositing source frames has its own shared device. In that
// case, or if starting a child fails, continue in the editor.
func (s *movieStrip) loadFilmstrip() {
	var pipe *filmstripPipe
	var idle <-chan time.Time
	var reader thumbnailReader
	local := false
	release := func() {
		if pipe != nil {
			pipe.finish()
			pipe = nil
		}
		reader.close()
		idle = nil
	}
	defer release()
	read := func(q thumbnailRequest) *ui.YUVImage {
		if pipe != nil {
			frame, err := pipe.frame(q)
			if err == nil {
				return frame
			}
			release()
			local = true
		}
		if s.ctx.Err() != nil {
			return nil
		}
		return reader.frame(q)
	}
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-idle:
			release()
		case batch := <-s.batches:
			if batch.local && !local {
				release()
				local = true
			}
			if pipe == nil && !local {
				pipe, _ = startFilmstrip(s.ctx)
				local = pipe == nil
			}
			s.loadBatch(batch.keys, read)
			idle = time.After(filmstripIdle)
		}
	}
}

func (s *movieStrip) loadBatch(keys []movieFrame, read func(thumbnailRequest) *ui.YUVImage) {
	frames := make([]*ui.YUVImage, len(keys))
	layers := make([]*image.RGBA, len(keys))
	var painter *capture.Compositor
	var previous edit.Clip
	for i, k := range keys {
		if s.ctx.Err() != nil {
			return
		}
		frames[i] = read(thumbnailRequest{k.path, k.at})
		if !k.visual.HasVisual() || frames[i] == nil {
			continue
		}
		size := image.Pt(164, 96)
		if previous != k.visual {
			previous = k.visual
			painter, _ = capture.NewCompositor(k.visual, size, rasterLayer)
		}
		if painter != nil {
			img := image.NewRGBA(image.Rectangle{Max: size})
			if painter.Paint(img, frames[i]) == nil {
				layers[i] = img
			}
		}
		frames[i] = nil
	}
	if s.ctx.Err() != nil {
		return
	}
	s.m.win.Update(func() {
		if s.m.closed {
			return
		}
		for i, k := range keys {
			if _, ok := s.cache[k]; ok {
				continue
			}
			if len(s.order) >= 128 {
				old := s.order[0]
				delete(s.cache, old)
				s.m.library.refreshCover(old.path)
				s.order = s.order[1:]
			}
			s.order = append(s.order, k)
			if layers[i] != nil {
				s.cache[k] = ui.NewBitmap(layers[i])
			} else {
				s.cache[k] = movieBitmap(frames[i])
			}
			s.m.library.refreshCover(k.path)
		}
		s.loading = false
		s.repaint()
	})
}
