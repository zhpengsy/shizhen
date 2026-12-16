// Package capture reads physical desktop pixels and records MP4 or animated GIF.
package capture

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"math/bits"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32         = windows.NewLazySystemDLL("user32.dll")
	getMonitorInfo = user32.NewProc("GetMonitorInfoW")
	getDC          = user32.NewProc("GetDC")
	releaseDC      = user32.NewProc("ReleaseDC")
	getCursorInfo  = user32.NewProc("GetCursorInfo")
	getIconInfo    = user32.NewProc("GetIconInfo")
	drawIcon       = user32.NewProc("DrawIconEx")
	gdi32          = windows.NewLazySystemDLL("gdi32.dll")
	createDC       = gdi32.NewProc("CreateCompatibleDC")
	deleteDC       = gdi32.NewProc("DeleteDC")
	deleteObject   = gdi32.NewProc("DeleteObject")
	selectObject   = gdi32.NewProc("SelectObject")
	createDIB      = gdi32.NewProc("CreateDIBSection")
	bitBlt         = gdi32.NewProc("BitBlt")
	flush          = gdi32.NewProc("GdiFlush")
)

// MonitorBounds returns the full screen and the work area reserved for apps
// in the same physical coordinates as the desktop capture.
func MonitorBounds(id int64) (bounds, work image.Rectangle, err error) {
	var info struct {
		Size          uint32
		Monitor, Work windows.Rect
		Flags         uint32
	}
	info.Size = uint32(unsafe.Sizeof(info))
	if ok, _, _ := getMonitorInfo.Call(uintptr(id), uintptr(unsafe.Pointer(&info))); ok == 0 {
		return bounds, work, errors.New("屏幕连接已变更，请重新开始捕获")
	}
	rect := func(r windows.Rect) image.Rectangle {
		return image.Rect(int(r.Left), int(r.Top), int(r.Right), int(r.Bottom))
	}
	bounds = rect(info.Monitor)
	work = rect(info.Work).Intersect(bounds)
	if work.Empty() {
		work = bounds
	}
	return bounds, work, nil
}

type bitmapInfo struct {
	Size                     uint32
	Width, Height            int32
	Planes, Bits             uint16
	Compression, ImageSize   uint32
	XResolution, YResolution int32
	Colors, Important        uint32
}

// A reusable top-down 32-bit DIB avoids allocating a new full-screen bitmap
// per frame. Creation, capture and cleanup must run on the same OS thread.
type surface struct {
	rect                         image.Rectangle
	screen, dc, bitmap, previous uintptr
	pixels                       []byte
}

func newSurface(r image.Rectangle) (*surface, error) {
	if r.Empty() || r.Dx() > 32768 || r.Dy() > 32768 || r.Dx()*r.Dy() > 100_000_000 {
		return nil, errors.New("选区尺寸无效，请重新选择")
	}
	s := &surface{rect: r}
	s.screen, _, _ = getDC.Call(0)
	if s.screen == 0 {
		return nil, errors.New("无法访问当前桌面")
	}
	s.dc, _, _ = createDC.Call(s.screen)
	if s.dc == 0 {
		s.close()
		return nil, errors.New("无法创建屏幕缓冲区")
	}
	info := bitmapInfo{Width: int32(r.Dx()), Height: -int32(r.Dy()), Planes: 1, Bits: 32}
	info.Size = uint32(unsafe.Sizeof(info))
	var p *byte
	s.bitmap, _, _ = createDIB.Call(s.screen, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&p)), 0, 0)
	if s.bitmap == 0 || p == nil {
		s.close()
		return nil, errors.New("无法分配位图内存，请缩小选区")
	}
	s.previous, _, _ = selectObject.Call(s.dc, s.bitmap)
	if s.previous == 0 {
		s.close()
		return nil, errors.New("无法绑定屏幕位图")
	}
	s.pixels = unsafe.Slice(p, r.Dx()*r.Dy()*4)
	return s, nil
}
func (s *surface) close() {
	if s.previous != 0 {
		selectObject.Call(s.dc, s.previous)
	}
	if s.bitmap != 0 {
		deleteObject.Call(s.bitmap)
	}
	if s.dc != 0 {
		deleteDC.Call(s.dc)
	}
	if s.screen != 0 {
		releaseDC.Call(0, s.screen)
	}
}

func (s *surface) grab(cursor bool) error {
	const srcCopyWithLayered = 0x00CC0020 | 0x40000000
	r := s.rect
	ok, _, err := bitBlt.Call(s.dc, 0, 0, uintptr(r.Dx()), uintptr(r.Dy()), s.screen, uintptr(r.Min.X), uintptr(r.Min.Y), srcCopyWithLayered)
	if ok == 0 {
		return fmt.Errorf("无法读取桌面画面，请检查显示器或锁屏状态 (%w)", err)
	}
	if cursor {
		s.drawCursor()
	}
	flush.Call()
	return nil
}

func (s *surface) drawCursor() {
	var c struct {
		Size, Flags uint32
		Handle      uintptr
		X, Y        int32
	}
	c.Size = uint32(unsafe.Sizeof(c))
	if ok, _, _ := getCursorInfo.Call(uintptr(unsafe.Pointer(&c))); ok == 0 || c.Flags != 1 {
		return
	}
	var icon struct {
		IsIcon, X, Y uint32
		Mask, Color  uintptr
	}
	if ok, _, _ := getIconInfo.Call(c.Handle, uintptr(unsafe.Pointer(&icon))); ok == 0 {
		return
	}
	x, y := int(c.X)-int(icon.X)-s.rect.Min.X, int(c.Y)-int(icon.Y)-s.rect.Min.Y
	drawIcon.Call(s.dc, uintptr(x), uintptr(y), c.Handle, 0, 0, 0, 0, 3)
	if icon.Mask != 0 {
		deleteObject.Call(icon.Mask)
	}
	if icon.Color != 0 {
		deleteObject.Call(icon.Color)
	}
}

// Snapshot returns an opaque RGBA image whose top left pixel is (0,0).
func Snapshot(rect image.Rectangle, cursor bool) (*image.RGBA, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	s, err := newSurface(rect)
	if err != nil {
		return nil, err
	}
	defer s.close()
	if err = s.grab(cursor); err != nil {
		return nil, err
	}
	img := image.NewRGBA(image.Rectangle{Max: rect.Size()})
	bgraToRGBA(img.Pix, s.pixels)
	return img, nil
}

func bgraToRGBA(dst, src []byte) {
	// GDI has finished writing. Split large desktops into disjoint ranges
	// and join before releasing the DIB on the capture thread.
	n := len(src) / 4
	workers := min(4, runtime.GOMAXPROCS(0), max(1, n/(1<<20)))
	if workers == 1 {
		convertColors(dst, src)
		return
	}
	var group sync.WaitGroup
	for k := 1; k < workers; k++ {
		a, b := n*k/workers*4, n*(k+1)/workers*4
		group.Go(func() { convertColors(dst[a:b], src[a:b]) })
	}
	end := n / workers * 4
	convertColors(dst[:end], src[:end])
	group.Wait()
}

func convertColors(dst, src []byte) {
	for len(src) >= 4 {
		v := binary.LittleEndian.Uint32(src)
		// Rotate only red and blue. A desktop DIB has no meaningful alpha.
		rgba := bits.RotateLeft32(v&0x00ff00ff, 16) | v&0x0000ff00 | 0xff000000
		binary.LittleEndian.PutUint32(dst, rgba)
		src, dst = src[4:], dst[4:]
	}
}
