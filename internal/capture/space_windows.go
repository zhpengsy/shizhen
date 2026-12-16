package capture

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

func availableSpace(folder string) (uint64, error) {
	// GetDiskFreeSpaceEx requires a trailing separator for UNC shares.
	if strings.HasPrefix(folder, `\\`) && !strings.HasSuffix(folder, `\`) {
		folder += `\`
	}
	path, err := windows.UTF16PtrFromString(folder)
	if err != nil {
		return 0, err
	}
	var available uint64
	err = windows.GetDiskFreeSpaceEx(path, &available, nil, nil)
	return available, err
}

var errSpace = errors.New("保存位置剩余空间不足")

// Leave room for queued samples, MP4 metadata and the final buffered GIF
// frame. Check in a separate goroutine so a slow volume can't stall video.
// Unknown capacity (e.g. a network share) still allows normal writes.
func guardRecording(ctx context.Context, opts Options, interval time.Duration, space func(string) (uint64, error),
	record func(context.Context) (string, error)) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	reserve := uint64(32 << 20)
	if opts.Format == "gif" {
		reserve = max(reserve, 2*uint64(opts.Rect.Dx())*uint64(opts.Rect.Dy()))
	}
	dir := filepath.Dir(opts.Path)
	low := func() bool {
		free, err := space(dir)
		return err == nil && free < reserve
	}
	if low() {
		return "", fmt.Errorf("%w，请至少留出 %d MiB 或更换目录", errSpace, (reserve+(1<<20)-1)>>20)
	}
	run, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	go func() {
		tick := time.NewTicker(interval)
		defer tick.Stop()
		for {
			select {
			case <-run.Done():
				return
			case <-tick.C:
				if low() {
					cancel(errSpace)
					return
				}
			}
		}
	}()
	warning, err := record(run)
	if errors.Is(context.Cause(run), errSpace) {
		if errors.Is(err, context.Canceled) {
			return "", errSpace
		}
		if err == nil && warning == "" {
			warning = "保存位置剩余空间不足，已提前停止并保存录制内容"
		}
	}
	return warning, err
}
