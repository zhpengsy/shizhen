package movie

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	edit "jietuluping/internal/editor"
)

func TestMovieAutoSave(t *testing.T) {
	dir := t.TempDir()
	r, err := freshRecovery(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer r.release(true)
	m := newMovieEditor(dir)
	defer m.close()
	m.project.Append(edit.Clip{Path: filepath.Join(dir, "source.mp4"), Width: 640, Height: 360, Duration: 10 * time.Second, Out: 10 * time.Second, Volume: 100, FPS: 25})
	done := make(chan error, 2)
	notify := func(err error) { done <- err }
	r.schedule(m.sessionDraft(), notify)
	m.project.Seek(5 * time.Second)
	m.project.Split()
	r.schedule(m.sessionDraft(), notify)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(6 * time.Second):
		t.Fatal("autosave not written")
	}
	if _, err := os.Stat(r.path); err != nil {
		t.Fatal(err)
	}
	if _, err := claimRecovery(r.path); err == nil {
		t.Fatal("two sessions acquired same file")
	}
	if active, _ := previousRecovery(dir); active != nil {
		active.release(false)
		t.Fatal("offered an open editor")
	}
	r.schedule(m.sessionDraft(), notify)
	r.clear(false, true)
	if _, err := os.Stat(r.path); !os.IsNotExist(err) {
		t.Fatal("stale backup remained", err)
	}
}

func TestMovieAutoCrash(t *testing.T) {
	// A disposable child exits with neither Close nor a deferred unlock.
	// Use only the synthetic MP4 fixture and a new temporary directory.
	if dir := os.Getenv("SHIZHEN_CRASH_FIXTURE"); dir != "" {
		c, err := readClip(testMovie(t))
		if err != nil {
			t.Fatal(err)
		}
		r, err := freshRecovery(dir)
		if err != nil {
			t.Fatal(err)
		}
		m := newMovieEditor(dir)
		m.project.Append(c, c)
		m.project.Unlinked = true
		m.rememberMedia()
		m.library.add(filepath.Join(dir, "备用.png"))
		done := make(chan error, 1)
		for i := 1; i <= 3; i++ {
			m.project.Seek(time.Duration(i) * time.Millisecond)
			r.schedule(m.sessionDraft(), func(err error) { done <- err })
		}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		os.Exit(27)
	}
	src := testMovie(t)
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestMovieAutoCrash$", "-test.timeout=12s")
	cmd.Env = append(os.Environ(), "SHIZHEN_CRASH_FIXTURE="+dir)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	data, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 27 {
		t.Fatalf("child %v %s", err, data)
	}
	r, _ := previousRecovery(dir)
	if r == nil {
		t.Fatal("snapshot missing after crash")
	}
	defer r.release(true)
	d, err := readMovieDraft(r.path)
	if err != nil {
		t.Fatal(err)
	}
	m := newMovieEditor(dir)
	defer m.close()
	if !m.applyDraft(d, r.path, true) || !m.dirty() || len(m.project.Clips) != 2 || m.project.Clips[0].Path != src || m.project.At != 3*time.Millisecond || m.draft != "" || m.link.Peek() || len(m.library.paths.Peek()) != 2 {
		t.Fatal("lost edits or overwrite target", d)
	}
	m.draft = filepath.Join(dir, "手动保存.sze")
	m.recovery = r
	if !m.storeDraft(false) {
		t.Fatal(m.notice.Peek())
	}
	if _, err := os.Stat(r.path); !os.IsNotExist(err) {
		t.Fatal("autosave not cleared")
	}
	saved, err := readMovieDraft(m.draft)
	if err != nil || len(saved.Sources) != 2 || !saved.Unlinked {
		t.Fatal("manual draft missing media", saved, err)
	}
	m.recovery = nil
}
