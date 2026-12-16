// Package speech installs verified local recognition components and transcribes
// video clips on demand. Neither starting the tray nor opening a project loads a model.
package speech

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

type Component int

const (
	Base Component = iota
	Small
	Engine
)

type artifact struct {
	name, file, url, hash string
	size                  int64
}

const (
	modelURL  = "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/"
	engineURL = "https://github.com/ggml-org/whisper.cpp/releases/download/v1.8.4/"
	engineDir = "whisper-1.8.4"
	cliName   = "whisper-cli.exe"
)

var catalog = [...]artifact{
	Base:   {"轻量版 Base", "ggml-base-q5_1.bin", modelURL, "422f1ae452ade6f30a004d7e5c6a43195e4433bc370bf23fac9cc591f01a8898", 59707625},
	Small:  {"标准版 Small", "ggml-small-q5_1.bin", modelURL, "ae85e4a935d7a567bd102fe55afc16bb595bdb618e11b2fc7591bc08120411bb", 190085487},
	Engine: {"识别引擎", "whisper-bin-x64.zip", engineURL, "74f973345cb52ef5ba3ec9e7e7af8e48cc8c71722d1528603b80588a11f82e3e", 4078768},
}

// Extract only the CPU CLI and the libraries it uses. The ZIP's paths never
// become filesystem paths. Verify installed files again before running them.
var runtimeFiles = [...]artifact{
	{file: cliName, hash: "d4c598cf97de103f888d1a53b8abddc85bf27ab752f785ca69318cedc8a2cf64", size: 485888},
	{file: "whisper.dll", hash: "ce1958796ebd9d03aafc56cdc2f04c21f214a9c7623889a0a23bc6c162976e87", size: 483840},
	{file: "ggml.dll", hash: "9f2b124cbe1d002dc25de9a5ff9813c4fec7ef9f3bb9f41035fc6b46fb77bfa0", size: 67072},
	{file: "ggml-base.dll", hash: "138a2b1a03b7dd757d764f60b39a8b32a08137e21fce4d3d78fbac6c5e716f9d", size: 549376},
	{file: "ggml-cpu.dll", hash: "9a74d977527dbac38d96900fd7ce422aebbf96001aff5be6a05d7c547dcb9bcb", size: 774144},
}

func (c Component) Name() string     { return catalog[c].name }
func (c Component) Filename() string { return catalog[c].file }
func (c Component) URL() string      { return catalog[c].url + c.Filename() }
func (c Component) Size() string     { return fmt.Sprintf("%.1f MB", float64(catalog[c].size)/1e6) }

type Store struct{ Root string }

func Local() Store {
	root, err := os.UserCacheDir()
	if err != nil || !filepath.IsAbs(root) {
		return Store{}
	}
	return Store{filepath.Join(root, "拾帧", "Speech")}
}

func (s Store) path(c Component, file string) string {
	if c == Engine {
		return filepath.Join(s.Root, engineDir, file)
	}
	return filepath.Join(s.Root, file)
}
func (c Component) files() []artifact {
	if c == Engine {
		return runtimeFiles[:]
	}
	return catalog[c : c+1]
}

func (s Store) Installed(c Component) bool {
	if !filepath.IsAbs(s.Root) {
		return false
	}
	for _, a := range c.files() {
		fi, err := os.Lstat(s.path(c, a.file))
		if err != nil || !fi.Mode().IsRegular() || fi.Size() != a.size {
			return false
		}
	}
	return true
}

// The settings page and multiple editors are separate processes.
func (s Store) lock() (*os.File, error) {
	if !filepath.IsAbs(s.Root) {
		return nil, errors.New("无法定位本机语音模型目录")
	}
	if err := os.MkdirAll(s.Root, 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(s.Root, ".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{}); err != nil {
		f.Close()
		return nil, errors.New("其他窗口正在使用语音模型，请稍后重试")
	}
	return f, nil
}

func (s Store) Remove(c Component) error {
	lock, err := s.lock()
	if err != nil {
		return err
	}
	defer lock.Close()
	for _, a := range c.files() {
		if err = os.Remove(s.path(c, a.file)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if c == Engine {
		_ = os.Remove(filepath.Join(s.Root, engineDir))
	}
	return nil
}

type Progress func(string)

type checkedWriter struct {
	ctx      context.Context
	w        io.Writer
	limit, n int64
	progress func(int)
}

func (w *checkedWriter) Write(p []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	if int64(len(p)) > w.limit-w.n {
		return 0, errors.New("文件超过预期大小")
	}
	n, err := w.w.Write(p)
	old := w.n * 100 / w.limit
	w.n += int64(n)
	if pc := w.n * 100 / w.limit; w.progress != nil && old != pc {
		w.progress(int(pc))
	}
	return n, err
}

func verify(ctx context.Context, path string, a artifact) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	w := &checkedWriter{ctx: ctx, w: h, limit: a.size}
	if _, err = io.Copy(w, f); err != nil {
		return err
	}
	if w.n != a.size || fmt.Sprintf("%x", h.Sum(nil)) != a.hash {
		return fmt.Errorf("%s 校验失败，请在设置中重新安装", a.file)
	}
	return nil
}

func (s Store) verify(ctx context.Context, c Component) error {
	if !s.Installed(c) {
		return fmt.Errorf("请先安装%s", c.Name())
	}
	for _, a := range c.files() {
		if err := verify(ctx, s.path(c, a.file), a); err != nil {
			return err
		}
	}
	return nil
}

func hiddenCommand(ctx context.Context, path string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW, HideWindow: true}
	return cmd
}

// Windows 11 includes curl. Use its absolute system path, no shell or user
// config, and permit HTTPS only (including the model host's CDN redirects).
func download(ctx context.Context, c Component, dst io.Writer) error {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	cmd := hiddenCommand(ctx, filepath.Join(system, "curl.exe"), "--disable", "--fail", "--silent", "--location", "--proto", "=https", "--proto-redir", "=https", "--connect-timeout", "20", "--speed-time", "60", "--speed-limit", "512", "--max-time", "3600", c.URL())
	cmd.Stdout = dst
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%s下载失败，请检查网络或在设置中导入离线文件（%v）", c.Name(), err)
	}
	return nil
}

// Install downloads the selected component or imports it from an explicit
// offline file. Until verification finishes the installed copy is untouched.
func (s Store) Install(ctx context.Context, c Component, local string, progress Progress) error {
	lock, err := s.lock()
	if err != nil {
		return err
	}
	defer lock.Close()
	return s.install(ctx, c, local, progress)
}
func (s Store) install(ctx context.Context, c Component, local string, progress Progress) error {
	if progress == nil {
		progress = func(string) {}
	}
	a := catalog[c]
	verb := "下载"
	if local != "" {
		verb = "导入"
	}
	progress(verb + c.Name() + "…")
	f, err := os.CreateTemp(s.Root, ".part-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	w := &checkedWriter{ctx: ctx, w: f, limit: a.size, progress: func(pc int) { progress(fmt.Sprintf("%s%s  %d%%", verb, c.Name(), pc)) }}
	if local == "" {
		err = download(ctx, c, w)
	} else {
		var in *os.File
		in, err = os.Open(local)
		if err == nil {
			_, err = io.Copy(w, in)
			in.Close()
		}
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	progress("校验" + c.Name() + "…")
	if err = verify(ctx, f.Name(), a); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if c != Engine {
		return os.Rename(f.Name(), s.path(c, a.file))
	}
	return s.unpack(ctx, f.Name())
}

func (s Store) unpack(ctx context.Context, path string) error {
	z, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer z.Close()
	dir, err := os.MkdirTemp(s.Root, ".engine-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	for _, a := range runtimeFiles {
		f, err := z.Open("Release/" + a.file)
		if err != nil {
			return err
		}
		name := filepath.Join(dir, a.file)
		out, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			f.Close()
			return err
		}
		_, err = io.Copy(&checkedWriter{ctx: ctx, w: out, limit: a.size}, f)
		f.Close()
		closeErr := out.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		if err = verify(ctx, name, a); err != nil {
			return err
		}
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Join(s.Root, engineDir), 0700); err != nil {
		return err
	}
	for _, a := range runtimeFiles {
		if err = os.Rename(filepath.Join(dir, a.file), s.path(Engine, a.file)); err != nil {
			return err
		}
	}
	return nil
}
