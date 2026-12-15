package movie

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"

	edit "jietuluping/internal/editor"
)

// Each editor holds an exclusive, delete-on-close handle next to its file.
// A crash releases the handle without removing the last complete snapshot.
// Another editor may only offer snapshots it can acquire exclusively.
type recoveryFile struct {
	path    string
	lease   windows.Handle
	mu      sync.Mutex
	timer   *time.Timer
	pending movieDraft
	notify  func(error)
	serial  sync.Mutex
	closed  bool
}

func claimRecovery(path string) (*recoveryFile, error) {
	name, err := windows.UTF16PtrFromString(path + ".lock")
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE|windows.DELETE, 0, nil, windows.OPEN_ALWAYS, windows.FILE_FLAG_DELETE_ON_CLOSE, 0)
	if err != nil {
		return nil, err
	}
	return &recoveryFile{path: path, lease: h}, nil
}

func freshRecovery(dir string) (*recoveryFile, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return claimRecovery(filepath.Join(dir, "edit-"+rand.Text()+draftExt))
}

func previousRecovery(dir string) (*recoveryFile, string) {
	entries, _ := os.ReadDir(dir)
	var newest *recoveryFile
	var when time.Time
	for _, e := range entries {
		if !e.Type().IsRegular() || !strings.HasPrefix(e.Name(), "edit-") || filepath.Ext(e.Name()) != draftExt {
			continue
		}
		path := filepath.Join(dir, e.Name())
		r, err := claimRecovery(path)
		if err != nil {
			continue
		}
		info, err := os.Stat(path)
		if err != nil || !info.ModTime().After(when) {
			r.release(false)
			continue
		}
		if newest != nil {
			newest.release(false)
		}
		newest, when = r, info.ModTime()
	}
	return newest, when.Format("2006-01-02 15:04:05")
}

// Coalesce bursts, but write even if the user keeps editing. Only immutable
// data crosses to the writer. Closing waits for any in-flight atomic rename.
func (r *recoveryFile) schedule(d movieDraft, notify func(error)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	r.pending, r.notify = d, notify
	if r.timer == nil {
		r.timer = time.AfterFunc(1500*time.Millisecond, func() {
			r.serial.Lock()
			r.mu.Lock()
			d, notify := r.pending, r.notify
			r.pending, r.notify = movieDraft{}, nil
			r.timer = nil
			r.mu.Unlock()
			var err error
			if d.Version != 0 {
				err = writeMovieDraft(r.path, d)
			}
			r.serial.Unlock()
			if d.Version != 0 && notify != nil {
				notify(err)
			}
		})
	}
}

func (r *recoveryFile) clear(closeFile, remove bool) {
	r.mu.Lock()
	r.closed = closeFile
	if r.timer != nil {
		r.timer.Stop()
		r.timer = nil
	}
	r.pending, r.notify = movieDraft{}, nil
	r.mu.Unlock()
	r.serial.Lock()
	defer r.serial.Unlock()
	if remove {
		_ = os.Remove(r.path)
	}
	if closeFile && r.lease != 0 {
		windows.CloseHandle(r.lease)
		r.lease = 0
	}
}

func (r *recoveryFile) release(remove bool) { r.clear(true, remove) }

func (m *movieEditor) sessionDraft() movieDraft {
	return movieDraft{Version: 2, Project: m.project.Snapshot(), Sources: m.library.paths.Peek(), Unlinked: m.project.Unlinked}
}

func (m *movieEditor) markSaved(p edit.Project) {
	m.saved = p
	m.savedUnlinked = m.project.Unlinked
	m.library.saved = len(m.library.paths.Peek())
}

func (m *movieEditor) dirty() bool {
	return m.savedUnlinked != m.project.Unlinked || len(m.library.paths.Peek()) != m.library.saved || !m.saved.SameContent(m.project.Snapshot())
}

func (m *movieEditor) scheduleRecovery() {
	if m.recovery == nil || m.closed || len(m.project.Clips) == 0 {
		return
	}
	m.backedUp.Set(false)
	if !m.dirty() {
		m.recovery.clear(false, true)
		return
	}
	d := m.sessionDraft()
	m.recovery.schedule(d, func(err error) {
		m.win.Update(func() {
			if m.closed || !m.dirty() || m.project.Unlinked != d.Unlinked || len(m.library.paths.Peek()) != len(d.Sources) || !d.Project.SameContent(m.project.Snapshot()) {
				return
			}
			if err != nil {
				m.notice.Set("自动恢复副本写入失败，请按 Ctrl + S 手动保存")
				return
			}
			m.backedUp.Set(true)
		})
	})
}

func (m *movieEditor) openInitial(path string) {
	m.busy.Set("正在检查恢复副本…")
	go func() {
		dir, err := os.UserCacheDir()
		var session *recoveryFile
		var when string
		if err == nil {
			dir = filepath.Join(dir, "拾帧", "Recovery")
			session, when = previousRecovery(dir)
		}
		resume := false
		if session != nil {
			answer, e := mygo.Dialog.Message(mygo.MessageOptions{Parent: m.win, Type: mygo.MessageQuestion, Title: "恢复未完成的剪辑",
				Message: "发现上次异常退出时的剪辑，是否恢复？", Detail: fmt.Sprintf("自动备份时间 %s。恢复后可另存为草稿。选择稍后恢复会继续打开 %s。", when, filepath.Base(path)),
				Buttons: []string{"恢复剪辑", "稍后恢复", "丢弃此副本"}, CancelButton: 1, DefaultButton: 0})
			resume = e == nil && answer.Button == 0
			if !resume {
				session.release(e == nil && answer.Button == 2)
				session = nil
			}
		}
		if session == nil && err == nil {
			session, _ = freshRecovery(dir)
		}
		m.win.Update(func() {
			if m.closed {
				if session != nil {
					session.release(false)
				}
				return
			}
			m.busy.Set("")
			m.recovery = session
			m.noRecovery.Set(session == nil)
			if resume {
				m.restoreDraft(session.path, true)
				return
			}
			if strings.EqualFold(filepath.Ext(path), draftExt) {
				m.loadDraft(path)
			} else {
				m.load([]string{path})
			}
		})
	}()
}

// Restore metadata separately from project content: recovering must never
// turn the private snapshot into the user's next Ctrl+S destination.
func (m *movieEditor) applyDraft(d movieDraft, path string, recovered bool) bool {
	if !m.project.Restore(d.Project) {
		return false
	}
	m.library.add(d.Sources...)
	m.rememberMedia()
	m.project.Unlinked = d.Unlinked
	m.link.Set(!d.Unlinked)
	m.markSaved(d.Project)
	if recovered {
		m.draft = ""
		m.saved = edit.Project{}
		m.projectTitle = "已恢复 · " + filepath.Base(d.Project.Clips[0].Path)
	} else {
		m.draft = path
	}
	m.changed()
	if recovered {
		m.notice.Set("已恢复上一次剪辑，按 Ctrl + S 另存草稿")
	}
	return true
}

func validLibrary(paths []string) []string {
	return slices.DeleteFunc(paths, func(path string) bool {
		return mediaKind(path) == "" || !filepath.IsAbs(path) || len(filepath.VolumeName(path)) != 2 || strings.Contains(path[2:], ":")
	})
}
