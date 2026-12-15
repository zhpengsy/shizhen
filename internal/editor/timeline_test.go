package editor

import (
	"slices"
	"testing"
	"time"
)

func source(path string) Clip {
	return Clip{Path: path, Width: 640, Height: 360, Duration: 10 * time.Second, Out: 10 * time.Second, FPS: 25, Volume: 100}
}

func TestSplitDelete(t *testing.T) {
	var p Timeline
	if !p.Append(source("a")) || p.CanUndo() || p.Split() || p.Delete() {
		t.Fatal("initial state")
	}
	p.Seek(202 * time.Millisecond)
	if !p.Split() || p.At != 200*time.Millisecond || p.Selected() != 1 {
		t.Fatal(p)
	}
	p.Seek(4 * time.Second)
	if !p.Split() || p.Clips.Duration() != 10*time.Second {
		t.Fatal(p)
	}
	p.Step(-1)
	if p.At != 3960*time.Millisecond || p.Selected() != 1 {
		t.Fatal(p)
	}
	if !p.Delete() || p.At != 200*time.Millisecond || p.Clips.Duration() != 6200*time.Millisecond {
		t.Fatal(p)
	}
	if i, at := p.Clips.Locate(p.At); i != 1 || at != 4*time.Second {
		t.Fatal(i, at)
	}
	if !p.Undo() || len(p.Clips) != 3 || p.At != 3960*time.Millisecond || !p.Redo() || len(p.Clips) != 2 {
		t.Fatal("restore", p)
	}
	p.Seek(p.Clips.Duration())
	if p.Split() || !p.Delete() || p.At != 200*time.Millisecond || p.Selected() != 0 {
		t.Fatal(p)
	}
}

func TestTrimAndReorder(t *testing.T) {
	var p Timeline
	a, b := source("a"), source("b")
	p.Append(a)
	p.Append(b)
	if !p.Trim(1, true, 2*time.Second) || !p.Trim(1, false, 7*time.Second) || p.Clips.Duration() != 15*time.Second {
		t.Fatal(p)
	}
	if p.Trim(1, true, 8*time.Second) || p.Trim(1, false, 2*time.Second) {
		t.Fatal("empty/negative clip")
	}
	if !p.SetVolume(37) || !p.Move(-1) || p.Selected() != 0 {
		t.Fatal("move")
	}
	if p.Clips[0].Volume != 37 || p.Clips[1] != a || p.Move(-1) {
		t.Fatal("unexpected change")
	}
	for p.CanUndo() {
		p.Undo()
	}
	if !slices.Equal(p.Clips, Track{a}) || !p.Redo() || !slices.Equal(p.Clips, Track{a, b}) {
		t.Fatal("undo leaked changes")
	}
	p.SetVolume(1)
	if p.CanRedo() {
		t.Fatal("redo survived replacement")
	}
}

func TestEndWithAudioTail(t *testing.T) {
	c := source("tail")
	c.Out += 4 * time.Millisecond
	c.Duration = c.Out
	var p Timeline
	p.Append(c)
	p.Seek(c.Duration)
	if p.Split() || p.Trim(0, true, 10*time.Second) {
		t.Fatal("created a sub-frame tail")
	}
	if !p.Trim(0, false, time.Second) || !p.Trim(0, false, c.Duration) || p.Clips[0] != c {
		t.Fatal("failed to restore full clip")
	}
}

func TestStepFractional(t *testing.T) {
	var p Timeline
	c := source("a")
	c.FPS = 30000.0 / 1001
	p.Append(c)
	for range 240 {
		p.Step(1)
	}
	if p.At != 8008*time.Millisecond {
		t.Fatal(p.At)
	}
	for range 240 {
		p.Step(-1)
	}
	if p.At != 0 {
		t.Fatal(p.At)
	}
	p.Seek(c.Duration)
	p.Step(-1)
	if p.At >= c.Duration || p.At < c.Duration-34*time.Millisecond {
		t.Fatal(p.At)
	}
}
