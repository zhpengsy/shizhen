package movie

import (
	"context"
	"strings"
	"time"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"jietuluping/internal/speech"
	"jietuluping/internal/widget"
)

type captionSession struct {
	open     *ui.Signal[bool]
	model    *ui.Signal[speech.Component]
	language *ui.Signal[int]
	problem  *ui.Signal[string]
	store    speech.Store
	cancel   context.CancelFunc
}

func (s *captionSession) init() {
	s.open = ui.NewSignal(false)
	s.model = ui.NewSignal(speech.Base)
	s.language = ui.NewSignal(0)
	s.problem = ui.NewSignal("")
	s.store = speech.Local()
}

func (s *captionSession) stop() {
	if s.cancel != nil {
		s.cancel()
	}
}

func (m *movieEditor) openSpeech() {
	if !m.canEdit() {
		return
	}
	m.pause()
	m.commitCaption(true)
	s := &m.asr
	if !s.store.Installed(s.model.Peek()) {
		if s.store.Installed(speech.Small) {
			s.model.Set(speech.Small)
		} else if s.store.Installed(speech.Base) {
			s.model.Set(speech.Base)
		}
	}
	s.problem.Set("")
	s.open.Set(true)
}

func (m *movieEditor) speechDialog() {
	s := &m.asr
	ui.Watch(s.open.Get, func(on, _ bool) {
		if !on {
			s.stop()
		}
	})
	movieDialog(s.open, "识别字幕", 490, func() {
		span := m.strip.activeRange()
		total := m.project.Clips.Duration()
		ranged := span.hi > span.lo && span.hi-span.lo < total
		part := ui.NewSignal(ranged)
		replace := ui.NewSignal(false)
		hasText := len(m.orderedItems("text")) > 0
		ui.DynamicOn(func() bool { return m.busy.Get() != "" }, func(running bool) {
			if running {
				ui.Column().Style(st.Background(cutTile), st.Radius(9), st.Align(st.Center), st.Padding(26), st.Gap(14)).Children(func() {
					ui.Spinner().Style(st.Size(26), st.TextColor(cutAccent))
					ui.Text(m.busy.Get).Style(st.FontWeight(st.Semibold))
					ui.Text("关闭窗口或取消后，已有字幕会保留。").Style(st.FontSize(12), st.TextColor(cutDim))
				})
				cutButton("close", "取消任务", "停止下载或识别", s.stop).Style(st.Background(cutTile))
				return
			}
			ui.Text("在本机识别视频原声，跳过静音片段和后加的配乐。").Style(st.TextColor(cutDim))
			ui.Row().Style(st.Gap(10)).Children(func() {
				for _, model := range []speech.Component{speech.Base, speech.Small} {
					on := func() bool { return s.model.Get() == model }
					exists := s.store.Installed(model)
					widget.ClickRow(model.Name(), func() { s.model.Set(model) }).Checked(on).Style(
						st.Width(0), st.Grow(1), st.Height(76), st.Radius(9), st.Background(cutTile), st.BorderWidth(1), st.BorderColor(cutLine),
						st.Hover(st.Background(cutHover)), st.Checked(st.Background(cutSelected), st.BorderColor(cutAccent)),
					).Children(func() {
						ui.Column().Style(st.Gap(7)).Children(func() {
							ui.Row().Style(st.Align(st.Center), st.Gap(9)).Children(func() {
								ui.Text(model.Name()).Style(st.FontWeight(st.Semibold), st.TextColor(func() st.Color { return widget.Pick(on(), cutStrong, cutInk) }))
								ui.Text(widget.Pick(exists, "已安装", model.Size())).Style(st.TextColor(widget.Pick(exists, cutTeal, cutDim)), st.FontSize(12))
							})
							ui.Text(widget.Pick(model == speech.Base, "速度优先 · 日常讲解", "准确度优先 · 复杂语音")).Style(st.FontSize(12), st.TextColor(cutDim))
						})
					})
				}
			})
			ui.Dynamic(func() {
				cutOptions("语言", []string{"中文", "自动检测", "英语"}, s.language.Get(), s.language.Set)
			})
			if ranged {
				ui.Dynamic(func() {
					cutOptions("范围", []string{"整段视频", "选中区间"}, widget.Pick(part.Get(), 1, 0), func(k int) { part.Set(k == 1) })
				})
			}
			if hasText {
				ui.Dynamic(func() {
					cutOptions("字幕", []string{"保留已有字幕", "替换识别范围内的字幕"}, widget.Pick(replace.Get(), 1, 0), func(k int) { replace.Set(k == 1) })
				})
			}
			cutRule()
			ui.Dynamic(func() {
				// Recheck after a partial install, cancellation or offline import.
				problem := s.problem.Get()
				model := s.model.Get()
				var missing []string
				for _, c := range []speech.Component{speech.Engine, model} {
					if !s.store.Installed(c) {
						missing = append(missing, c.Name()+" "+c.Size())
					}
				}
				download := len(missing) != 0
				if problem != "" {
					ui.Text(problem).Style(st.FontSize(12), st.TextColor(cutDanger))
				}
				if download {
					ui.Text("将下载"+strings.Join(missing, " 和 ")+"。\n也可在主界面「设置 → 语音模型」中离线导入。").Style(st.FontSize(12), st.TextColor(cutDim))
				} else {
					ui.Text("已安装识别引擎和所选模型，可离线识别。").Style(st.FontSize(12), st.TextColor(cutTeal))
				}
				ui.Row().Style(st.Align(st.Center), st.Gap(6)).Children(func() {
					cutButton("import", "导入 SRT", "按原时间追加字幕，无需模型", m.importSRT)
					if hasText {
						cutButton("captions", "字幕列表", "查看、校对或导出 SRT", m.showCaptions)
					}
					widget.Spacer()
					cutPrimary("captions", widget.Pick(download, "下载并识别", "开始识别"), "按所选范围识别字幕", func() {
						start, end := time.Duration(0), total
						if part.Peek() {
							start, end = span.lo, span.hi
						}
						m.recognize(start, end, replace.Peek(), download)
					}).Style(st.Height(36), st.Width(132))
				})
			})
		})
	})
}

func (m *movieEditor) recognize(start, end time.Duration, replace, download bool) {
	s := &m.asr
	if !s.open.Peek() || !m.canEdit() || s.cancel != nil {
		return
	}
	project := m.project.Snapshot()
	q := speech.Request{Clips: project.Clips, Start: start, End: end, Model: s.model.Peek(),
		Language: []string{"zh", "auto", "en"}[s.language.Peek()], Download: download}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.problem.Set("")
	m.notice.Set("")
	m.busy.Set("准备识别…")
	go func() {
		cues, err := s.store.Recognize(ctx, q, func(msg string) {
			m.win.Update(func() {
				if ctx.Err() == nil && !m.closed {
					m.busy.Set(msg)
				}
			})
		})
		m.win.Update(func() {
			defer cancel()
			s.cancel = nil
			if m.closed {
				return
			}
			m.busy.Set("")
			switch {
			case ctx.Err() != nil || !s.open.Peek():
				s.open.Set(false)
				m.notice.Set("已取消识别，字幕未修改")
			case err != nil:
				s.problem.Set(err.Error())
			case !project.SameContent(m.project.Snapshot()):
				s.problem.Set("项目已更改，请重新识别")
			default:
				if err := m.applySubtitles(cues, start, end, replace); err != nil {
					s.problem.Set(err.Error())
				}
			}
		})
	}()
}
