package editor

import (
	"image"
	"testing"
	"time"
)

func TestCaptionBatch(t *testing.T) {
	var timeline Timeline
	timeline.Append(source("a"))
	original := Item{Layer: Layer{Kind: "text", Value: "旧字幕", Rect: image.Rect(0, 20, 100, 60)}, Space: image.Pt(640, 360), Start: time.Second, End: 9 * time.Second, To: image.Rect(300, 120, 420, 170)}
	logo := original
	logo.Kind, logo.Value = "image", "图.png"
	if !timeline.SetItem(-1, &original) || !timeline.SetItem(-1, &logo) {
		t.Fatal("setup")
	}
	before := timeline.Snapshot()
	start, end := 3*time.Second, 7*time.Second
	next := original
	next.Start, next.End, next.To, next.Value = start, end, image.Rectangle{}, "新字幕"
	next.Font, next.Color, next.Plain, next.Outline = "KaiTi", "#ffdc56", true, true
	if err := timeline.AddCaptions([]Item{next, logo}, start, end, true); err == nil || !timeline.Snapshot().SameContent(before) {
		t.Fatal("partial update", err)
	}
	if err := timeline.AddCaptions([]Item{next}, start, end, true); err != nil {
		t.Fatal(err)
	}
	items := timeline.Items
	if len(items) != 4 || items[0].End != start || items[0].To != original.Position(start) || items[1].Start != end || items[1].Rect != original.Position(end) || items[2] != logo || items[3] != next || !timeline.Snapshot().Valid() {
		t.Fatal(items)
	}
	after := timeline.Snapshot()
	if !timeline.CopyCaptionStyle(3) || timeline.Items[2] != logo || timeline.Items[0].Font != next.Font || timeline.Items[1].Rect != items[1].Rect || timeline.Items[0].To != items[0].To || !timeline.Items[1].Outline {
		t.Fatal(timeline.Items)
	}
	if !timeline.Undo() || !timeline.Snapshot().SameContent(after) || !timeline.Undo() || !timeline.Snapshot().SameContent(before) || !timeline.Redo() || !timeline.Snapshot().SameContent(after) {
		t.Fatal("batch history")
	}
}

func TestCaptionLimit(t *testing.T) {
	var timeline Timeline
	timeline.Append(source("a"))
	batch := make([]Item, MaxItems)
	for i := range batch {
		batch[i] = Item{Layer: Layer{Kind: "text", Value: "测试", Rect: image.Rect(0, 10, 80, 50)}, Space: image.Pt(640, 360), Start: time.Duration(i) * time.Millisecond, End: time.Duration(i+1) * time.Millisecond}
	}
	end := timeline.Clips.Duration()
	if err := timeline.AddCaptions(batch, 0, end, false); err != nil || !timeline.Snapshot().Valid() {
		t.Fatal(err)
	}
	if err := timeline.AddCaptions(batch[:1], 0, end, false); err == nil || len(timeline.Items) != MaxItems {
		t.Fatal("overflow")
	}
	if !timeline.Undo() || len(timeline.Items) != 0 {
		t.Fatal("single undo")
	}
}
