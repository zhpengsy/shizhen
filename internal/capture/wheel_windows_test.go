package capture

import (
	"context"
	"os"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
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

// Only direct a wheel event at a child of our own test WebView. Keep this
// transparent non-activating test window away from the pointer.
func TestWheelWebView(t *testing.T) {
	if os.Getenv("SHIZHEN_PAGE_TEST") != "1" || os.Getenv("SHIZHEN_WHEEL_TEST") != "1" {
		t.Skip("set SHIZHEN_PAGE_TEST and SHIZHEN_WHEEL_TEST to 1 to check wheel delivery")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	w := mygo.NewWindow(mygo.WindowOptions{Width: 160, Height: 120, AlwaysOnTop: true, DisableShadow: true, DisableResize: true, Frameless: true, Hidden: true, SkipTaskbar: true, DisableFocus: true, Transparent: true})
	page := w.Page()
	loaded := make(chan struct{}, 1)
	page.OnDidFinishLoad(func() {
		select {
		case loaded <- struct{}{}:
		default:
		}
	})
	page.LoadHTML(`<style>html,body{margin:0;background:transparent;scrollbar-width:none}body{height:5000px}</style><body></body>`, "")
	select {
	case <-loaded:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	b := mygo.Screen.PrimaryDisplay().WorkArea
	x := b.X + 25
	if mygo.Screen.CursorScreenPoint().X-x < 250 {
		x = b.X + b.Width - 190
	}
	w.SetBounds(mygo.Rectangle{X: x, Y: b.Y + b.Height/2 - 60, Width: 160, Height: 120})
	w.ShowInactive()
	w.SetAlwaysOnTop(true)
	defer w.Hide()
	var r windows.Rect
	h := w.NativeHandle()
	if ok, _, err := user32.NewProc("GetWindowRect").Call(h, uintptr(unsafe.Pointer(&r))); ok == 0 {
		t.Fatal(err)
	}
	mx, my := int((r.Left+r.Right)/2), int((r.Top+r.Bottom)/2)
	// A new host may be hit-testable before its page has rendered.
	var hit, root uintptr
	for i := 0; i < 30; i++ {
		time.Sleep(60 * time.Millisecond)
		hit, _, _ = windowFromPoint.Call(uintptr(uint32(mx)) | uintptr(uint32(my))<<32)
		root, _, _ = getAncestor.Call(hit, 2)
		if root == h && hit != h {
			break
		}
	}
	if root != h {
		t.Skip("the test WebView is not the window under the test point; no input sent")
	}
	if hit == h {
		t.Fatal("the WebView did not expose a scrollable child")
	}
	if !wheelDown(hit, mx, my) {
		t.Fatal("wheel delivery failed")
	}
	for tick := 0; tick < 20; tick++ {
		time.Sleep(55 * time.Millisecond)
		pos, err := page.EvalContext(ctx, "return window.scrollY")
		if err != nil {
			t.Fatal(err)
		}
		if pos.(float64) > 0 {
			return
		}
	}
	t.Fatal("test page did not advance")
}
