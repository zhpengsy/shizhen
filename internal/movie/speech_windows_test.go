package movie

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"jietuluping/internal/speech"
	"jietuluping/internal/testkit"
)

func TestMovieSpeech(t *testing.T) {
	m, v := editWorkspace(t)
	m.asr.store = speech.Store{Root: t.TempDir()}
	v.Resize(824, 581)
	v.Frame()
	before := m.project.Snapshot()
	v.Key(0, ui.KeyR)
	v.Drag(trackPos(t, v, .2, 59), trackPos(t, v, .5, 59))
	movieClick(t, v, "识别字幕")
	if !m.asr.open.Peek() || !v.HasExactText("下载并识别") || !v.HasExactText("选中区间") {
		t.Fatal(v.Texts())
	}
	testkit.Snapshot(t, "asr", v.Image())
	movieClick(t, v, "标准版 Small")
	movieClick(t, v, "自动检测")
	if m.asr.model.Peek() != speech.Small || m.asr.language.Peek() != 1 {
		t.Fatal(v.Texts())
	}
	v.Key(0, ui.KeyEscape)
	if !m.project.Snapshot().SameContent(before) || m.asr.open.Peek() || !m.strip.marked.Peek() {
		t.Fatal("cancel changed the project or range")
	}
	movieClick(t, v, "识别字幕")
	cues := []speech.Cue{{Start: time.Second, End: 3 * time.Second, Text: "第一句"}, {Start: 3 * time.Second, End: 6 * time.Second, Text: "第二句"}}
	if err := m.applySubtitles(cues, 2*time.Second, 5*time.Second, false); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	if len(m.project.Items) != 3 || m.project.Items[1].Start != 2*time.Second || m.project.Items[2].End != 5*time.Second || m.tab.Peek() != "字幕列表" {
		t.Fatal(m.project.Items)
	}
	v.Resize(1240, 830)
	v.Frame()
	testkit.Snapshot(t, "caption-list", v.Image())
	movieClick(t, v, "编辑字幕 第二句")
	movieClick(t, v, "上一句")
	if m.caption.Peek() != "第一句" {
		t.Fatal(m.caption.Peek())
	}
	movieClick(t, v, "下一句")
	if m.project.At != 3*time.Second || m.canvas.item.Peek() != 2 || m.caption.Peek() != "第二句" {
		t.Fatal(m.project.At, m.canvas.item.Peek(), m.caption.Peek())
	}
	movieClick(t, v, "黄色")
	movieClick(t, v, "统一样式")
	for _, x := range m.project.Items {
		if x.Color != "#ffdc56" {
			t.Fatal(x)
		}
	}
	movieClick(t, v, "字幕列表")
	if !v.HasExactText("导出 SRT") {
		t.Fatal(v.Texts())
	}
	for range 3 {
		v.Key(ui.Ctrl, ui.KeyZ)
	}
	if !m.project.Snapshot().SameContent(before) {
		t.Fatal("undo captions and styles", m.project.Items)
	}
}

func TestMovieSpeechLong(t *testing.T) {
	m, v := editWorkspace(t)
	before := m.project.Snapshot()
	cues := make([]speech.Cue, 2000)
	for i := range cues {
		cues[i] = speech.Cue{Start: time.Duration(i) * 5 * time.Millisecond, End: time.Duration(i+1) * 5 * time.Millisecond, Text: fmt.Sprintf("讲解 %d", i)}
	}
	if err := m.applySubtitles(cues, 0, 10*time.Second, true); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	if _, ok := v.Find("编辑字幕 讲解 1999"); ok {
		t.Fatal("list created rows outside the viewport")
	}
	m.seek(cues[1750].Start)
	m.pickItem(1750)
	v.Frame()
	movieClick(t, v, "字幕列表")
	v.Frame()
	if _, ok := v.Find("编辑字幕 讲解 1750"); !ok {
		t.Fatal("lost position in list", v.Texts())
	}
	if err := writeDraft(filepath.Join(m.folder, "字幕.sze"), m.project.Snapshot()); err != nil {
		t.Fatal(err)
	}
	v.Key(ui.Ctrl, ui.KeyZ)
	if !m.project.Snapshot().SameContent(before) {
		t.Fatal("long list did not undo")
	}
}
