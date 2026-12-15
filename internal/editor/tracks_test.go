package editor

import (
	"image"
	"testing"
	"time"
)

func TestTimedOverlays(t *testing.T) {
	var p Timeline
	p.Append(source("a"))
	p.Seek(5 * time.Second)
	item := Item{Layer: Layer{Kind: "text", Value: "跨片段", Rect: image.Rect(0, 20, 40, 60)}, Space: image.Pt(640, 360), Start: time.Second, End: 9 * time.Second, To: image.Rect(100, 120, 180, 200)}
	if !p.SetItem(-1, &item) || !p.Split() || len(p.Items) != 1 || p.Items[0] != item {
		t.Fatal("video split changed title")
	}
	middle := image.Rect(50, 70, 110, 130)
	if item.Active(item.End) || !item.Active(item.Start) || item.Position(p.At) != middle {
		t.Fatal(item.Position(p.At))
	}
	if !p.SplitItem(0) || p.Items[0].To != middle || p.Items[1].Rect != middle || !p.Undo() || p.Items[0] != item {
		t.Fatal("motion split", p.Items)
	}
	if !p.SetMusic(Music{Path: "theme", Volume: 60, Start: time.Second, In: time.Second, Length: 8 * time.Second}) {
		t.Fatal("music")
	}
	orig := p.Snapshot()
	if !p.Delete() || p.Items[0].End != p.Clips.Duration() || p.Items[0].To != middle || p.Music.Length != 4*time.Second || !p.Snapshot().Valid() {
		t.Fatal("shorten", p.Snapshot())
	}
	if !p.Undo() || !p.Snapshot().SameContent(orig) || p.Items[0] != item || p.Music.Length != 8*time.Second {
		t.Fatal("lost history")
	}
	if !p.Transition(0, time.Second) || p.Clips[0].Fade(4500*time.Millisecond) != .5 || p.Clips[1].Fade(0) != 0 || p.Clips[1].Fade(time.Second) != 1 {
		t.Fatal("fade")
	}
	if !p.SetOutput(Output{LongSide: 1280, FPS: 60, Quality: 1, GIFFPS: 15}) || !p.Snapshot().RenderFrames() {
		t.Fatal("output")
	}
	if s, f := p.Snapshot().Format(false); s != image.Pt(1280, 720) || f != 60 {
		t.Fatal(s, f)
	}
	if s, f := p.Snapshot().Format(true); s != image.Pt(640, 360) || f != 15 {
		t.Fatal(s, f)
	}
	if p.SetOutput(Output{FPS: 1000}) || p.SetMusic(Music{Path: "a", Start: -1}) || p.SetFades(-time.Second, 0) {
		t.Fatal("invalid settings accepted")
	}
	item.To = image.Rect(-1, 0, 80, 80)
	if p.SetItem(0, &item) {
		t.Fatal("out of bounds accepted")
	}
	item.To = image.Rectangle{}
	item.Font = "invalid"
	if p.SetItem(0, &item) {
		t.Fatal("invalid style accepted")
	}
}
