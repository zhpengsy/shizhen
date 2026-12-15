package app

import (
	"errors"

	"jietuluping/internal/picker"
)

func (s *Studio) Submit(c picker.Choice) error {
	expired := errors.New("此选区已关闭，请重新框选")
	s.mu.Lock()
	j := s.job
	if j == nil || j.picker == 0 || j.picker != c.Picker {
		s.mu.Unlock()
		return expired
	}
	if c.Action == "scroll" && !j.allowScroll {
		s.mu.Unlock()
		return errors.New("请从桌面重新框选滚动区域")
	}
	size := j.size
	s.mu.Unlock()
	p, err := c.Validate(j.kind, size)
	if err != nil {
		return err
	}

	// A delayed export must never complete a later screenshot or recording.
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.job != j || j.picker != c.Picker || j.ctx.Err() != nil {
		return expired
	}
	j.picker = 0
	j.selection <- p
	return nil
}
