package capture

import (
	"context"
	"os"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/windows"
)

func TestNativeWheelPacket(t *testing.T) {
	// The message-only window never appears on the desktop. Verify that
	// the real wheel packet preserves signed coordinates on a second screen.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	class, _ := windows.UTF16PtrFromString("STATIC")
	h, _, err := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, 0, ^uintptr(2), 0, 0, 0)
	if h == 0 {
		t.Fatal(err)
	}
	defer user32.NewProc("DestroyWindow").Call(h)
	if !wheelDown(h, -350, -49) {
		t.Fatal("wheel post failed")
	}
	var msg struct {
		window         uintptr
		id             uint32
		wParam, lParam uintptr
		time           uint32
		x, y           int32
		private        uint32
	}
	ok, _, _ := user32.NewProc("PeekMessageW").Call(uintptr(unsafe.Pointer(&msg)), h, 0x020a, 0x020a, 1)
	if ok == 0 || msg.window != h || int16(msg.wParam>>16) != -120 || int16(msg.lParam) != -350 || int16(msg.lParam>>16) != -49 {
		t.Fatalf("incorrect native wheel event %+v", msg)
	}
}

// Send the wheel packet directly to an input-disabled, hidden native test
// surface. No desktop hit-testing or global input is involved.
func TestWheelDelivery(t *testing.T) {
	if os.Getenv("SHIZHEN_WHEEL_TEST") != "1" {
		t.Skip("set SHIZHEN_WHEEL_TEST=1 to test wheel delivery")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	received := make(chan float32, 1)
	w := mygo.NewWindow(mygo.WindowOptions{Width: 160, Height: 120, Frameless: true, Hidden: true, SkipTaskbar: true, DisableFocus: true, Content: ui.View(func() {
		ui.Box().Style(st.Size(st.Fill)).OnScroll(func(ev ui.ScrollEvent) bool {
			select {
			case received <- ev.DY:
			default:
			}
			return true
		})
	})})
	defer w.Destroy()
	if _, err := w.CapturePage(); err != nil {
		t.Fatal(err)
	}
	var r windows.Rect
	class, _ := windows.UTF16PtrFromString("MyGoSurface")
	h, _, _ := user32.NewProc("FindWindowExW").Call(w.NativeHandle(), 0, uintptr(unsafe.Pointer(class)), 0)
	if h == 0 {
		t.Fatal("missing native surface")
	}
	if ok, _, err := user32.NewProc("GetWindowRect").Call(h, uintptr(unsafe.Pointer(&r))); ok == 0 {
		t.Fatal(err)
	}

	if !wheelDown(h, int((r.Left+r.Right)/2), int((r.Top+r.Bottom)/2)) {
		t.Fatal("could not post wheel")
	}
	select {
	case dy := <-received:
		if dy <= 0 {
			t.Errorf("unexpected distance %v", dy)
		}
	case <-ctx.Done():
		t.Fatal("wheel not handled")
	}
}
