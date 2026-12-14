package capture

import (
	"image"

	"golang.org/x/sys/windows"
)

var (
	windowFromPoint = user32.NewProc("WindowFromPoint")
	getAncestor     = user32.NewProc("GetAncestor")
	postMessage     = user32.NewProc("PostMessageW")
)

func windowPID(w uintptr) uint32 {
	var pid uint32
	_, _ = windows.GetWindowThreadProcessId(windows.HWND(w), &pid)
	return pid
}

// Bind to the content under the middle of the selection before showing the
// control bar. No global mouse input or cursor movement is needed.
func scrollTarget(r image.Rectangle) func() bool {
	x, y := r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2
	point := uintptr(uint32(x)) | uintptr(uint32(y))<<32
	hit := func() uintptr { h, _, _ := windowFromPoint.Call(point); return h }
	target := hit()
	root, _, _ := getAncestor.Call(target, 2) // GA_ROOT
	pid, self := windowPID(target), windows.GetCurrentProcessId()
	return func() bool {
		// A different window may have covered the paused selection.
		if target == 0 || root == 0 || pid == 0 || pid == self || hit() != target || windowPID(target) != pid {
			return false
		}
		front := uintptr(windows.GetForegroundWindow())
		if front != root && windowPID(front) != self {
			return false
		}
		return wheelDown(target, x, y)
	}
}

func wheelDown(target uintptr, x, y int) bool {
	const wmMouseWheel = 0x020a
	position := uintptr(uint16(x)) | uintptr(uint16(y))<<16
	delta := int16(-120)
	ok, _, _ := postMessage.Call(target, wmMouseWheel, uintptr(uint16(delta))<<16, position)
	return ok != 0
}
