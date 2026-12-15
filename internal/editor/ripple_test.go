package editor

import (
	"image"
	"testing"
	"time"
)

func overlay(start, end time.Duration) Item {
	return Item{Layer: Layer{Kind: "text", Value: "标记", Rect: image.Rect(0, 0, 40, 20)}, Space: image.Pt(640, 360), Start: start, End: end}
}
func TestRangeRipple(t *testing.T) {
	const s = time.Second
	var p Timeline
	a, b := source("A"), source("B")
	b.Speed = 200
	p.Append(a, b)
	p.SetMusic(Music{Path: "bed", Start: s, Length: 12 * s})
	for _, pair := range [][2]time.Duration{{s, 3 * s}, {4 * s, 7 * s}, {5 * s, 9 * s}, {7 * s, 13 * s}, {10 * s, 14 * s}, {13 * s, 15 * s}} {
		x := overlay(pair[0], pair[1])
		p.SetItem(-1, &x)
	}
	before := p.Snapshot()
	if p.DeleteRange(0, 16*s) || p.DeleteRange(s, s+time.Millisecond) || !p.Snapshot().SameContent(before) {
		t.Fatal("invalid delete changed project")
	}
	if !p.DeleteRange(12*s, 6*s) || p.Clips.Duration() != 9*s || p.Clips[0].Out != 6*s || p.Clips[1].In != 4*s || p.At != 6*s || !p.Snapshot().Valid() {
		t.Fatal(p.Snapshot())
	}
	if p.Music.Start != s || p.Music.Length != 8*s {
		t.Fatal("music", p.Music)
	}
	if len(p.Items) != 6 {
		t.Fatal(p.Items)
	}
	for k, pair := range [][2]time.Duration{{s, 3 * s}, {4 * s, 6 * s}, {5 * s, 6 * s}, {6 * s, 7 * s}, {6 * s, 8 * s}, {7 * s, 9 * s}} {
		if x := p.Items[k]; x.Start != pair[0] || x.End != pair[1] {
			t.Fatal(k, x)
		}
	}
	if !p.Undo() || !p.Snapshot().SameContent(before) || !p.Redo() || !p.Undo() {
		t.Fatal("undo history")
	}
	p.Unlinked = true
	if !p.DeleteRange(s, 3*s) || p.Items[1] != before.Items[1] {
		t.Fatal("unlinked")
	}
}
func TestRangeAnimationAndInsert(t *testing.T) {
	const s = time.Second
	var p Timeline
	a := source("a")
	p.Append(a)
	x := overlay(s, 9*s)
	x.To = x.Rect.Add(image.Pt(200, 80))
	p.SetItem(-1, &x)
	y := overlay(4*s, 5*s)
	p.SetItem(-1, &y)
	if !p.DeleteRange(3*s, 7*s) || len(p.Items) != 2 || p.Items[0].To != x.Position(3*s) || p.Items[1].Rect != x.Position(7*s) || p.Items[1].Start != 3*s {
		t.Fatal("motion", p.Items)
	}
	if !p.Undo() || !p.Insert(2*s, source("B")) || len(p.Clips) != 3 || p.Clips[1].Path != "B" || p.Items[2].Start != 14*s || !p.Snapshot().Valid() {
		t.Fatal("insert", p.Snapshot())
	}
	if !p.Undo() || !p.SetSpeed(200) || p.Items[1].Start != 2*s {
		t.Fatal("speed", p.Items)
	}
	if !p.Trim(0, true, 2*s) || p.Items[1].Start != s || !p.Trim(0, true, 0) || p.Items[1].Start != 2*s {
		t.Fatal("trim", p.Items)
	}
	if !p.Append(source("B")) || !p.Move(-1) || p.Items[1].Start != 12*s || !p.Move(1) || p.Items[1].Start != 2*s {
		t.Fatal("move", p.Items)
	}
}
