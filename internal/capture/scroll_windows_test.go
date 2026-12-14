package capture

import (
	"image"
	"testing"
	"time"
)

func TestScrollControl(t *testing.T) {
	now := time.Unix(1900000000, 0)
	steps := 0
	c := scrollControl{wheel: func() bool { steps++; return true }}
	observe := func(ms int, status scrollStatus, height int) {
		c.observe(status, height, now.Add(time.Duration(ms)*time.Millisecond))
	}
	observe(0, unchanged, 600)
	observe(100, appended, 675)
	if steps != 0 || c.Auto {
		t.Fatal("manual mode generated input")
	}
	c.toggleAuto()
	observe(300, unchanged, 675)
	observe(540, unchanged, 675)
	observe(610, unmatched, 675)
	observe(670, appended, 700)
	observe(710, appended, 744)
	observe(750, unchanged, 744)
	if steps != 1 || !c.Auto || c.Warning {
		t.Fatal("advanced while previous scroll was still moving")
	}
	observe(830, unchanged, 744)
	observe(1200, unchanged, 744)
	observe(1840, unchanged, 744)
	if steps != 2 || c.Auto || c.Height != 744 {
		t.Fatal("no-progress timeout failed")
	}
	c.toggleAuto()
	observe(1900, unchanged, 744)
	c.toggleAuto()
	observe(2100, appended, 835)
	observe(2500, unchanged, 835)
	if steps != 3 || c.Auto {
		t.Fatal("pause did not prevent the next step")
	}
	c.toggleAuto()
	observe(2600, unchanged, 835)
	observe(2650, unmatched, 835)
	observe(2950, unmatched, 835)
	if !c.Warning || c.Auto || steps != 4 {
		t.Fatal("lost alignment did not pause auto scroll")
	}
	observe(3000, reversed, 835)
	observe(3200, appended, 909)
	if c.Warning || c.Height != 909 || steps != 4 {
		t.Fatal("could not recover manually")
	}
	c.wheel = func() bool { return false }
	c.toggleAuto()
	observe(3600, unchanged, 909)
	if c.Auto || !c.Warning {
		t.Fatal("unavailable target left auto mode active")
	}
	observe(3700, atLimit, 909)
	c.toggleAuto()
	if !c.Full || c.Auto {
		t.Fatal("resumed after size limit")
	}
}

func TestAutoScrollStitchesAndStops(t *testing.T) {
	// An animated page takes several frames to move after each notch.
	doc := document(520, 3000, true)
	view := func(y int) *image.RGBA { return scrollView(doc, y, 540, 45, 38) }
	s := newStitcher(view(0))
	pos, target, steps := 0, 0, 0
	control := scrollControl{wheel: func() bool {
		target = min(1383, target+165)
		steps++
		return true
	}}
	control.toggleAuto()
	for tick := 0; tick < 200 && control.Auto; tick++ {
		pos = min(target, pos+51)
		result := s.add(view(pos))
		control.observe(result, s.image.Rect.Dy(), time.Unix(1900000000, int64(tick)*int64(40*time.Millisecond)))
	}
	if control.Auto || control.Height != 1923 || pos != 1383 || steps != 10 {
		t.Fatalf("height %d, scrolled %d, steps %d, status %+v", control.Height, pos, steps, control.ScrollProgress)
	}
	want := scrollView(doc, 0, 1923, 45, 38)
	for i, v := range want.Pix {
		if s.image.Pix[i] != v {
			t.Fatalf("wrong pixel at row %d", i/want.Stride)
		}
	}
}
