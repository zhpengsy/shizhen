package capture

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"jietuluping/internal/editor"
)

// Windows.Media.Editing and Windows.Media.MediaProperties, WinRT ABI.
// The editor process owns the composition and its asynchronous writer.
const (
	activateInstance  = 6
	storageFromPath   = 6
	clipFromFile      = 7
	clipTrimStart     = 7
	clipTrimEnd       = 9
	clipDuration      = 10
	clipVolume        = 19
	compositionClips  = 7
	vectorAppend      = 13
	renderWithProfile = 16
	trimmingPrecise   = 1
	renderResults     = 10 // IAsyncOperationWithProgress<TranscodeFailureReason,double>
	profileMP4        = 9
	quality720p       = 2
	profileVideo      = 9
	videoBitrate      = 6
	videoWidth        = 8
	videoHeight       = 10
	videoFrameRate    = 12
	ratioNumerator    = 6
	ratioDenominator  = 8
)

func mediaFile(ctx context.Context, path string) (rtObject, error) {
	f, err := rtFactory("Windows.Storage.StorageFile", "{5984C710-DAF2-43C8-8BB4-A4D3EACFD03F}")
	if err != nil {
		return 0, err
	}
	defer f.release()
	h, err := rtString(path)
	if err != nil {
		return 0, err
	}
	defer deleteString.Call(h)
	op, err := f.get(storageFromPath, h)
	if err != nil {
		return 0, err
	}
	defer op.release()
	return awaitObject(ctx, op)
}

func newComposition() (rtObject, error) {
	f, err := rtFactory("Windows.Media.Editing.MediaComposition", "{00000035-0000-0000-C000-000000000046}")
	if err != nil {
		return 0, err
	}
	defer f.release()
	obj, err := f.get(activateInstance)
	if err != nil {
		return 0, err
	}
	defer obj.release()
	id, err := windows.GUIDFromString("{2E06E605-DC71-41D6-B837-2D2BC14A2947}")
	if err != nil {
		return 0, err
	}
	return obj.get(0, uintptr(unsafe.Pointer(&id)))
}

func appendMedia(ctx context.Context, clips, factory rtObject, c editor.Clip) error {
	file, err := mediaFile(ctx, c.Path)
	if err != nil {
		return err
	}
	defer file.release()
	op, err := factory.get(clipFromFile, uintptr(file))
	if err != nil {
		return err
	}
	defer op.release()
	clip, err := awaitObject(ctx, op)
	if err != nil {
		return err
	}
	defer clip.release()
	// The file duration may include a few extra AAC samples beyond the
	// picture track. Use the composition's duration for a true out point.
	var duration int64
	if err = rtError(call(uintptr(clip), clipDuration, uintptr(unsafe.Pointer(&duration)))); err != nil {
		return err
	}
	const tick = 100 * time.Nanosecond
	first, last := int64(c.In/tick), int64(c.Out/tick)
	if first >= min(last, duration) {
		return errors.New("片段超出原视频时长")
	}
	if err = rtError(call(uintptr(clip), clipTrimStart, uintptr(first))); err != nil {
		return err
	}
	if err = rtError(call(uintptr(clip), clipTrimEnd, uintptr(max(0, duration-last)))); err != nil {
		return err
	}
	// On Windows amd64 SyscallN also passes the double in XMM1.
	if err = rtError(call(uintptr(clip), clipVolume, uintptr(math.Float64bits(float64(c.Volume)/100)))); err != nil {
		return err
	}
	return rtError(call(uintptr(clips), vectorAppend, uintptr(clip)))
}

// Start with an H.264/AAC preset, then size the project to its first clip.
// This also keeps sound from later clips if the first clip is silent.
func exportProfile(first editor.Clip) (rtObject, error) {
	f, err := rtFactory("Windows.Media.MediaProperties.MediaEncodingProfile", "{197F352C-2EDE-4A45-A896-817A4854F8FE}")
	if err != nil {
		return 0, err
	}
	defer f.release()
	profile, err := f.get(profileMP4, quality720p)
	if err != nil {
		return 0, err
	}
	if err = configureVideo(profile, first); err != nil {
		profile.release()
		return 0, err
	}
	return profile, nil
}

func configureVideo(profile rtObject, first editor.Clip) error {
	v, err := profile.get(profileVideo)
	if err != nil {
		return err
	}
	defer v.release()
	rate, err := v.get(videoFrameRate)
	if err != nil {
		return err
	}
	defer rate.release()
	w, h := (first.Width+1)&^1, (first.Height+1)&^1
	fps := max(1, min(60, first.FPS))
	bitrate := min(48_000_000, max(1_000_000, int(float64(w*h)*fps/5)))
	for _, p := range []struct {
		obj         rtObject
		slot, value int
	}{
		{v, videoWidth, w}, {v, videoHeight, h}, {v, videoBitrate, bitrate},
		{rate, ratioDenominator, 1000}, {rate, ratioNumerator, int(math.Round(fps * 1000))},
	} {
		if err := rtError(call(uintptr(p.obj), p.slot, uintptr(p.value))); err != nil {
			return err
		}
	}
	return nil
}

// RenderMP4 writes to the caller's empty staging file. The caller publishes
// it only after all COM references have been released.
func RenderMP4(ctx context.Context, track editor.Track, temp string) error {
	if len(track) == 0 {
		return errors.New("请先添加视频")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := roInitialize.Call(1)
	if err := rtError(hr); err != nil {
		return err
	}
	defer roUninitialize.Call()
	comp, err := newComposition()
	if err != nil {
		return err
	}
	defer comp.release()
	clips, err := comp.get(compositionClips)
	if err != nil {
		return err
	}
	defer clips.release()
	f, err := rtFactory("Windows.Media.Editing.MediaClip", "{FA402B68-928F-43C4-BC6E-783A1A359656}")
	if err != nil {
		return err
	}
	defer f.release()
	for _, c := range track {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !c.Valid() || !filepath.IsAbs(c.Path) {
			return errors.New("剪辑片段无效")
		}
		if err := appendMedia(ctx, clips, f, c); err != nil {
			return fmt.Errorf("添加 %s 失败，%w", filepath.Base(c.Path), err)
		}
	}
	dst, err := mediaFile(ctx, temp)
	if err != nil {
		return err
	}
	defer dst.release()
	profile, err := exportProfile(track[0])
	if err != nil {
		return err
	}
	defer profile.release()
	op, err := comp.get(renderWithProfile, uintptr(dst), trimmingPrecise, uintptr(profile))
	if err != nil {
		return err
	}
	defer op.release()
	if err = awaitOperation(ctx, op); err != nil {
		return err
	}
	var reason uint32
	if err = rtError(call(uintptr(op), renderResults, uintptr(unsafe.Pointer(&reason)))); err != nil {
		return err
	}
	switch reason {
	case 0:
		return nil
	case 2:
		return errors.New("Windows 缺少所需的音视频编解码器")
	case 3:
		return errors.New("系统编码器不支持此尺寸或帧率")
	default:
		return fmt.Errorf("Windows 无法导出视频，错误码 %d", reason)
	}
}
