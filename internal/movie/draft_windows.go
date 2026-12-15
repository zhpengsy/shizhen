package movie

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo"

	edit "jietuluping/internal/editor"
)

const draftExt = ".sze"

const maxDraftBytes = 8 << 20

type movieDraft struct {
	Version  int
	Project  edit.Project
	Sources  []string `json:",omitempty"`
	Unlinked bool     `json:",omitempty"`
}

func writeDraft(path string, p edit.Project) error {
	return writeMovieDraft(path, movieDraft{Version: 2, Project: p})
}

func writeMovieDraft(path string, d movieDraft) error {
	p := d.Project
	if !strings.EqualFold(filepath.Ext(path), draftExt) {
		return errors.New("草稿文件名应以 .sze 结尾")
	}
	if !p.Valid() {
		return errors.New("部分轨道或导出设置无效，无法保存")
	}
	data, err := json.Marshal(d)
	if err != nil {
		return err
	}
	if len(data) > maxDraftBytes {
		return errors.New("草稿过大，未覆盖之前的文件")
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".shizhen-draft-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

func localAsset(path string, extensions ...string) error {
	if !filepath.IsAbs(path) || len(filepath.VolumeName(path)) != 2 || strings.Contains(path[2:], ":") ||
		!slices.Contains(extensions, strings.ToLower(filepath.Ext(path))) {
		return errors.New("草稿包含不支持的素材路径")
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("草稿素材缺失，请恢复到原位置  %s", path)
	}
	return nil
}

func readDraft(path string) (edit.Project, error) {
	d, err := readMovieDraft(path)
	return d.Project, err
}

func readMovieDraft(path string) (movieDraft, error) {
	var empty movieDraft
	f, err := os.Open(path)
	if err != nil {
		return empty, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxDraftBytes+1))
	if err != nil {
		return empty, err
	}
	var d movieDraft
	if len(data) > maxDraftBytes || json.Unmarshal(data, &d) != nil || (d.Version != 1 && d.Version != 2) || !d.Project.Valid() {
		return empty, errors.New("草稿损坏或版本不受支持")
	}
	p := d.Project
	meta := map[string]edit.Clip{}
	for _, c := range p.Clips {
		if _, ok := meta[c.Path]; !ok {
			if err := localAsset(c.Path, ".mp4"); err != nil {
				return empty, err
			}
			original, err := readClip(c.Path)
			if err != nil {
				return empty, err
			}
			meta[c.Path] = original
		}
		src := meta[c.Path]
		if src.Width != c.Width || src.Height != c.Height || src.Duration != c.Duration || math.Abs(src.FPS-c.FPS) > .001 {
			return empty, fmt.Errorf("原视频已变化，无法恢复片段  %s", c.Path)
		}
		for _, l := range c.Layers() {
			if l.Kind == "image" {
				if err := localAsset(l.Value, ".png", ".jpg", ".jpeg"); err != nil {
					return empty, err
				}
			}
		}
	}
	if p.Music.Path != "" {
		if err := localAsset(p.Music.Path, ".mp3", ".wav", ".m4a"); err != nil {
			return empty, err
		}
	}
	for _, i := range p.Items {
		if i.Kind == "image" {
			if err := localAsset(i.Value, ".png", ".jpg", ".jpeg"); err != nil {
				return empty, err
			}
		}
	}
	d.Sources = validLibrary(d.Sources)
	return d, nil
}

func (m *movieEditor) saveDraft() { m.storeDraft(false) }

func (m *movieEditor) storeDraft(saveAs bool) bool {
	if m.busy.Peek() != "" || len(m.project.Clips) == 0 || m.strip.drag != "" || m.canvas.drag != "" {
		return false
	}
	m.pause()
	m.commitCaption(true)
	path := m.draft
	if path == "" || saveAs {
		if path == "" {
			base := filepath.Base(m.project.Clips[0].Path)
			path = filepath.Join(m.folder, strings.TrimSuffix(base, filepath.Ext(base))+draftExt)
		}
		var err error
		path, err = mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: m.win, Title: "保存拾帧剪辑草稿", DefaultPath: path,
			Filters: []mygo.FileFilter{{Name: "拾帧剪辑草稿", Extensions: []string{"sze"}}}})
		if err != nil {
			m.notice.Set(err.Error())
			return false
		}
		if path == "" {
			return false
		}
		if filepath.Ext(path) == "" {
			path += draftExt
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				m.notice.Set("同名草稿已存在，请在保存窗口选择它或换一个名称")
				return false
			}
		}
	}
	if err := writeMovieDraft(path, m.sessionDraft()); err != nil {
		m.notice.Set(err.Error())
		return false
	}
	m.markSaved(m.project.Snapshot())
	m.draft = path
	if m.recovery != nil {
		m.recovery.clear(false, true)
	}
	m.output.Set(path)
	m.textRevision.Set(m.textRevision.Peek() + 1)
	m.notice.Set("")
	return true
}

func (m *movieEditor) loadDraft(path string) { m.restoreDraft(path, false) }

func (m *movieEditor) restoreDraft(path string, recovered bool) {
	m.busy.Set("正在检查草稿素材…")
	go func() {
		d, err := readMovieDraft(path)
		m.win.Update(func() {
			if m.closed {
				return
			}
			m.busy.Set("")
			if err == nil && m.applyDraft(d, path, recovered) {
				return
			}
			if recovered && m.recovery != nil {
				m.recovery.release(false)
				m.recovery, _ = freshRecovery(filepath.Dir(path))
				m.noRecovery.Set(m.recovery == nil)
			}
			if err != nil {
				m.notice.Set(err.Error())
			} else {
				m.notice.Set("无法读取草稿")
			}
		})
	}()
}
