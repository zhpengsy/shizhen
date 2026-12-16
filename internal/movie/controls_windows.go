package movie

import (
	"fmt"
	"image"
	"path/filepath"
	"slices"
	"time"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	edit "jietuluping/internal/editor"
	"jietuluping/internal/widget"
)

func cutOptions(title string, labels []string, active int, apply func(int)) {
	ui.Row().Style(st.Height(27), st.Align(st.Center), st.Gap(3)).Children(func() {
		if title != "" {
			ui.Text(title).Style(st.FontSize(12), st.TextColor(cutDim), st.Width(38))
		}
		for k, name := range labels {
			on := k == active
			widget.ClickRow(name, func() { apply(k) }).Style(st.Width(0), st.Grow(1), st.Height(26), st.Radius(5),
				st.Background(widget.Pick(on, cutAccent, cutTile)), st.Hover(st.Background(widget.Pick(on, cutAccent, cutLine)))).Children(func() {
				ui.Text(name).Style(st.FontSize(12), st.TextColor(widget.Pick(on, widget.White, cutDim)), st.SingleLine(true))
			})
		}
	})
}

func cutTimeSpan(start, end time.Duration) {
	ui.Row().Style(st.Align(st.Center), st.Gap(7)).Children(func() {
		widget.Glyph("timer", 14, cutDim)
		ui.Text(movieTime(start)+"  —  "+movieTime(end)).Style(st.TextColor(cutInk), st.FontSize(12))
	})
}

func (m *movieEditor) itemPanel(k int, x edit.Item) {
	cutTimeSpan(x.Start, x.End)
	if x.Kind == "text" {
		ui.Row().Style(st.Gap(5), st.Align(st.Center)).Children(func() {
			m.captionInput().Style(st.Width(0), st.Grow(1), st.Height(32), st.Padding(6), st.Background(cutBase), st.TextColor(cutInk), st.BorderWidth(1), st.BorderColor(cutLine), st.FocusWithin(st.BorderColor(cutAccent)), st.Radius(6))
			cutPrimary("check", "", "更新文字", m.setCaption)
		})
		fonts := []string{"", "Microsoft YaHei", "SimSun", "KaiTi"}
		cutOptions("字体", []string{"默认", "雅黑", "宋体", "楷体"}, slices.Index(fonts, x.Font), func(i int) {
			next := x
			next.Font = fonts[i]
			m.updateItem(k, next)
		})
		ui.Row().Style(st.Height(25), st.Align(st.Center), st.Gap(10)).Children(func() {
			ui.Text("颜色").Style(st.FontSize(12), st.TextColor(cutDim), st.Width(29))
			for i, color := range []string{"", "#ffdc56", "#70edce", "#ff8d95", "#89c5ff"} {
				name := []string{"白色", "黄色", "绿色", "粉色", "浅蓝"}[i]
				c := widget.White
				if color != "" {
					c = st.Hex(color)
				}
				widget.ClickRow(name, func() { next := x; next.Color = color; m.updateItem(k, next) }).Style(st.Size(24), st.Radius(12),
					st.Background(widget.Pick(x.Color == color, cutAccent, cutPanel)), st.Hover(st.Background(cutHover))).Children(func() {
					ui.Box().Style(st.Size(17), st.Radius(9), st.Background(c), st.BorderWidth(1), st.BorderColor(st.RGBA(20, 30, 54, .16)))
				})
			}
		})
		cutOptions("样式", []string{"底色", "描边", "纯色"}, widget.Pick(x.Outline, 1, widget.Pick(x.Plain, 2, 0)), func(i int) {
			next := x
			next.Outline, next.Plain = i == 1, i != 0
			m.updateItem(k, next)
		})
		ui.Row().Style(st.Gap(4)).Children(func() {
			cutButton("captions", "字幕列表", "按时间查看和校对字幕", m.showCaptions).Style(st.Background(cutTile), st.Grow(1))
			cutButton("", "统一样式", "将字体、颜色和样式应用到全部时间轴字幕", func() {
				m.commitCaption(false)
				if m.project.CopyCaptionStyle(k) {
					m.changed()
					m.notice.Set("已统一时间轴字幕的字体、颜色和样式")
				}
			}).Style(st.Background(cutTile), st.Grow(1))
		})
	} else {
		ui.Text(filepath.Base(x.Value)).Style(st.SingleLine(true), st.TextColor(cutDim)).Tooltip(x.Value)
	}
	cutRule()
	moving := !x.To.Empty()
	cutOptions("动效", []string{"固定", "起点", "终点"}, widget.Pick(moving, widget.Pick(m.canvas.endKey.Get(), 2, 1), 0), func(i int) {
		if m.busy.Peek() != "" {
			return
		}
		m.pause()
		next := x
		if i == 0 {
			next.To = image.Rectangle{}
		} else if !moving {
			next.To = x.Rect
		}
		m.canvas.endKey.Set(i == 2)
		m.updateItem(k, next)
		if i > 0 {
			m.seek(widget.Pick(i == 1, x.Start, x.End-1))
		}
	})
	ui.Text(widget.Pick(moving, "分别选起点和终点，拖动预览里的位置或右下角，播放时自动移动或缩放。", "拖动画面移动，拖右下角缩放。选择「终点」再拖动即可制作动效。")).Style(st.FontSize(12), st.TextColor(cutDim))
}

func fadeOptions(label string, d time.Duration, change func(time.Duration)) {
	times := []time.Duration{0, 250 * time.Millisecond, 500 * time.Millisecond, time.Second}
	cutOptions(label, []string{"关", "0.25s", "0.5s", "1s"}, slices.Index(times, d), func(i int) { change(times[i]) })
}

func (m *movieEditor) clipFades(i int) {
	t := &m.project
	c := t.Clips[i]
	ui.Text("画面和原声同步淡入、淡出。").Style(st.FontSize(12), st.TextColor(cutDim))
	change := func(in, out time.Duration) {
		if m.busy.Peek() != "" {
			return
		}
		m.pause()
		if t.SetFades(in, out) {
			m.changed()
		}
	}
	cutRule()
	fadeOptions("淡入", c.FadeIn, func(d time.Duration) { change(d, c.FadeOut) })
	fadeOptions("淡出", c.FadeOut, func(d time.Duration) { change(c.FadeIn, d) })
	if len(t.Clips) > 1 {
		after := min(i, len(t.Clips)-2)
		active := t.Clips[after].FadeOut > 0 && t.Clips[after+1].FadeIn > 0
		cutRule()
		ui.Text(fmt.Sprintf("片段 %02d  →  片段 %02d", after+1, after+2)).Style(st.TextColor(cutInk))
		text := widget.Pick(active, "移除", "添加") + "淡黑转场"
		cutButton("film", text, "相邻两段各淡出、淡入 0.5 秒，时长不变", func() {
			if m.busy.Peek() != "" {
				return
			}
			m.pause()
			if t.Transition(after, widget.Pick(active, 0, 500*time.Millisecond)) {
				m.changed()
			}
		}).Style(st.Background(cutTile))
		cutPrimary("play", "预览转场", "从剪切点前一秒开始播放", func() {
			if m.busy.Peek() != "" || after+1 >= len(t.Clips) {
				return
			}
			m.seek(t.Clips[:after+1].Duration() - min(time.Second, t.Clips[after].Len()))
			m.toggle()
		})
		ui.Text("字幕、图片和配乐保持连续。").Style(st.FontSize(12), st.TextColor(cutDim))
	} else {
		ui.Text("添加或分割视频后，可在相邻片段间设置淡黑转场。").Style(st.FontSize(12), st.TextColor(cutDim))
	}
}

func (m *movieEditor) musicFades(bg edit.Music) {
	cutTimeSpan(bg.Start, m.musicEnd())
	change := func(next edit.Music) {
		if m.busy.Peek() != "" {
			return
		}
		m.pause()
		if m.project.SetMusic(next) {
			m.changed()
		}
	}
	fadeOptions("淡入", bg.FadeIn, func(d time.Duration) { next := bg; next.FadeIn = d; change(next) })
	fadeOptions("淡出", bg.FadeOut, func(d time.Duration) { next := bg; next.FadeOut = d; change(next) })
	cutButton("undo", "还原配乐范围", "从视频开头播放整首音乐", func() {
		next := bg
		next.Start, next.In, next.Length = 0, 0, 0
		change(next)
	}).Style(st.Background(cutTile))
	ui.Text("拖动绿色音轨可平移，拖两端可裁剪。音轨末尾超出视频的部分会截掉。").Style(st.FontSize(12), st.TextColor(cutDim))
}
