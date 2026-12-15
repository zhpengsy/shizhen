package editor

import (
	"image"
	"testing"
	"time"
)

func TestSpeedAndLayers(t *testing.T) {
	var p Timeline
	p.Append(source("a"))
	p.Seek(4 * time.Second)
	if !p.SetSpeed(200) || p.At != 2*time.Second || p.Clips.Duration() != 5*time.Second {
		t.Fatal(p)
	}
	if !p.SetLayer(-1, &Layer{Kind: "text", Rect: image.Rect(10, 10, 140, 42), Value: "剪辑测试"}) || !p.Split() {
		t.Fatal(p)
	}
	if p.Clips[1].In != 4*time.Second || p.Selected() != 1 {
		t.Fatal("split source", p)
	}
	p.Step(-1)
	if p.At != 1980*time.Millisecond || p.Selected() != 0 {
		t.Fatal("previous frame", p.At)
	}
	p.Step(1)
	if !p.SetSpeed(50) || !p.SetLayer(0, nil) || p.Clips.Duration() != 14*time.Second || len(p.Clips[0].Layers()) != 1 {
		t.Fatal(p)
	}
	if !p.Undo() || len(p.Clips[1].Layers()) != 1 {
		t.Fatal("lost original layer")
	}
	if !p.Trim(1, true, 6*time.Second) || p.Clips.Duration() != 10*time.Second {
		t.Fatal("trim", p)
	}
	if i, at := p.Clips.Locate(3 * time.Second); i != 1 || at != 6500*time.Millisecond {
		t.Fatal(i, at)
	}
	if !p.SetMusic(Music{Path: "theme.wav", Volume: 28}) || !p.Undo() || p.Music.Path != "" || !p.Redo() || p.Music.Volume != 28 {
		t.Fatal("music history")
	}
	if p.SetSpeed(300) || p.SetCrop(image.Rect(0, 0, 5000, 2000)) || p.SetLayer(-1, &Layer{Kind: "mosaic"}) {
		t.Fatal("bad effect accepted")
	}
}
