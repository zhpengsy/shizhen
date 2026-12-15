// Package worker launches short-lived tasks using the current executable.
package worker

import (
	"context"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// All helpers use the installed executable. The tray keeps the instance
// lock, settings and global hotkeys. OCR receives only selected grayscale
// pixels and returns text. Only a pin sends image pixels back to the tray.
const (
	Capture   = "--shizhen-capture"
	Posters   = "--shizhen-posters"
	Filmstrip = "--shizhen-filmstrip"
	OCR       = "--shizhen-ocr"
	Editor    = "--shizhen-editor"
)

func Command(ctx context.Context, arg string) (*exec.Cmd, error) {
	path, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, path, arg)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	return cmd, nil
}
