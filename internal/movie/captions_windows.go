package movie

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	edit "jietuluping/internal/editor"
	"jietuluping/internal/speech"
	"jietuluping/internal/widget"
)

func (m *movieEditor) applySubtitles(cues []speech.Cue, start, end time.Duration, replace bool) error {
	size := m.project.Snapshot().Size()
	margin := size.X / 16
	bottom := size.Y - size.Y/12
	box := image.Rect(margin, bottom-max(1, size.Y/11), size.X-margin, bottom)
	items := make([]edit.Item, 0, len(cues))
	for _, c := range cues {
		lo, hi := max(c.Start, start), min(c.End, end)
		if lo >= hi {
			continue
		}
		l := edit.Layer{Kind: "text", Value: c.Text, Rect: box, Plain: true, Outline: true}
		items = append(items, edit.Item{Layer: l, Space: size, Start: lo, End: hi})
	}
	if err := m.project.AddCaptions(items, start, end, replace); err != nil {
		return err
	}
	m.asr.open.Set(false)
	m.switchTab("字幕列表")
	m.project.Seek(items[0].Start)
	m.changed()
	m.strip.showLane(len(m.project.Items) - len(items))
	m.notice.Set(fmt.Sprintf("已添加 %d 条字幕，点击右侧文字可逐句校对，Ctrl + Z 撤销本次添加", len(items)))
	return nil
}

func (m *movieEditor) showCaptions() {
	if !m.canEdit() {
		return
	}
	m.pause()
	m.commitCaption(true)
	m.asr.open.Set(false)
	m.switchTab("字幕列表")
}

func (m *movieEditor) editCaption(k int) {
	if !m.canEdit() || k < 0 || k >= len(m.project.Items) || m.project.Items[k].Kind != "text" {
		return
	}
	m.commitCaption(false)
	m.seek(m.project.Items[k].Start)
	m.pickItem(k)
	if m.captionField != nil {
		m.captionField.Focus()
	}
}

func (m *movieEditor) captionList() {
	keys := m.orderedItems("text")
	ui.Row().Style(st.Gap(6), st.Align(st.Center), st.NoShrink(true)).Children(func() {
		cutButton("import", "导入 SRT", "按原时间追加字幕", m.importSRT).Style(st.Grow(1), st.Background(cutTile))
		cutButton("export", "导出 SRT", "导出项目的全部时间轴字幕", m.exportSRT).Style(st.Grow(1), st.Background(cutTile)).Disabled(len(keys) == 0)
	})
	if len(keys) == 0 {
		ui.Text("还没有字幕，可先导入或识别。").Style(st.TextColor(cutDim), st.FontSize(12))
		return
	}
	ui.Text(fmt.Sprintf("共 %d 条   ·   点击文字定位并编辑", len(keys))).Style(st.TextColor(cutDim), st.FontSize(12), st.Padding(2, 5, 2, 5))
	items := m.project.Items
	list := ui.List(keys, func(k int) int { return k }, func(k int, _ ui.ListRow) {
		x := items[k]
		active := func() bool { return x.Active(m.head.Get()) }
		widget.ClickRow("编辑字幕 "+x.Value, func() { m.editCaption(k) }).Checked(active).Style(st.Height(56), st.Width(st.Fill), st.Padding(6, 9, 6, 9), st.Radius(7), st.Background(cutTile),
			st.Checked(st.Background(cutSelected)), st.Hover(st.Background(cutHover))).Children(func() {
			ui.Column().Style(st.Width(0), st.Grow(1), st.Gap(4)).Children(func() {
				ui.Text(movieTime(x.Start)+"  –  "+movieTime(x.End)).Style(st.SingleLine(true), st.FontSize(11), st.TextColor(func() st.Color { return widget.Pick(active(), cutStrong, cutDim) }))
				ui.Text(x.Value).Style(st.Width(st.Fill), st.SingleLine(true), st.FontSize(13)).TooltipTruncated()
			})
		})
	}).RowHeight(61).Style(st.Height(0), st.Grow(1))
	for row, k := range keys {
		if items[k].Active(m.project.At) {
			list.ScrollTo(row, st.Center)
			break
		}
	}
}

func (m *movieEditor) importSRT() {
	if !m.canEdit() {
		return
	}
	m.pause()
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: m.win, Title: "导入 SRT 字幕", Filters: []mygo.FileFilter{{Name: "SubRip 字幕", Extensions: []string{"srt"}}}})
	if err == nil && len(paths) == 1 {
		var cues []speech.Cue
		cues, err = speech.ReadSRT(paths[0])
		if err == nil {
			err = m.applySubtitles(cues, 0, m.project.Clips.Duration(), false)
		}
	}
	if err != nil {
		if m.asr.open.Peek() {
			m.asr.problem.Set(err.Error())
		} else {
			m.notice.Set(err.Error())
		}
	}
}

func (m *movieEditor) exportSRT() {
	if !m.canEdit() {
		return
	}
	m.pause()
	var cues []speech.Cue
	for _, k := range m.orderedItems("text") {
		x := m.project.Items[k]
		cues = append(cues, speech.Cue{Start: x.Start, End: x.End, Text: x.Value})
	}
	base := filepath.Base(m.project.Clips[0].Path)
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: m.win, Title: "导出 SRT 字幕", DefaultPath: filepath.Join(m.folder, strings.TrimSuffix(base, filepath.Ext(base))+".srt"),
		Filters: []mygo.FileFilter{{Name: "SubRip 字幕", Extensions: []string{"srt"}}}})
	if err != nil {
		m.notice.Set(err.Error())
		return
	}
	if path == "" {
		return
	}
	if filepath.Ext(path) == "" {
		path += ".srt"
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			m.notice.Set("同名字幕文件已存在，请在保存窗口选择它或换一个名称")
			return
		}
	}
	if err = speech.WriteSRT(path, cues); err != nil {
		m.notice.Set(err.Error())
		return
	}
	m.notice.Set("")
	m.output.Set(path)
}
