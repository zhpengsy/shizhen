package desktop

import (
	"bytes"
	"image"
	"os"
	"runtime"
	"testing"
	"unsafe"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"

	"jietuluping/internal/capture"
)

func TestBorderRects(t *testing.T) {
	screen := image.Rect(-1920, -230, 0, 850)
	center := image.Rect(-1800, -100, -520, 620)
	for _, tc := range []struct {
		region    image.Rectangle
		scale     float64
		thickness int
	}{
		{center, 1, 2},
		{center, 1.25, 3},
		{center, 2, 4},
		{screen, 1.5, 3},
		{image.Rect(-1920, -230, -1856, -166), 1, 2},
		{image.Rect(-641, 369, -1, 849), 1.75, 4},
	} {
		edges := borderRects(tc.region, screen, tc.scale)
		for i, edge := range edges {
			if !edge.In(screen) || min(edge.Dx(), edge.Dy()) != tc.thickness {
				t.Errorf("edge outside screen or wrong thickness %v", edge)
			}
			for _, other := range edges[i+1:] {
				if edge.Overlaps(other) {
					t.Errorf("overlapping strips %v, %v", edge, other)
				}
			}
			if tc.region == center && edge.Overlaps(center) {
				t.Errorf("edge intruded into recording %v", edge)
			}
		}
		if outer := edges[0].Union(edges[1]); outer != tc.region.Inset(-tc.thickness).Intersect(screen) {
			t.Errorf("misaligned outline %v for %v", outer, tc.region)
		}
		if edges[2].Min.Y != edges[0].Max.Y || edges[3].Max.Y != edges[1].Min.Y {
			t.Errorf("gap at corner %v", edges)
		}
	}
}

func TestControllerBounds(t *testing.T) {
	// A monitor to the left of the primary, scaled to 150%.
	d := mygo.Display{
		Bounds:   mygo.Rectangle{X: -1280, Width: 1280, Height: 720},
		WorkArea: mygo.Rectangle{X: -1280, Width: 1280, Height: 680},
	}
	screen := image.Rect(-1920, 0, 0, 1080)
	for _, tc := range []struct {
		video image.Rectangle
		x, y  int
	}{
		{image.Rectangle{}, -769, 22},
		{image.Rect(-1920, 0, 0, 500), -769, 604},
		{image.Rect(-1220, 0, -600, 1080), -1268, 22},
		// Only a narrow gap above the taskbar is available.
		{image.Rect(-1920, 0, 0, 924), -769, 622},
		// No complete fit. Keep as much of the recording visible as possible.
		{image.Rect(-1920, 0, 0, 970), -769, 622},
		{image.Rect(-1920, 0, -402, 1080), -262, 4},
		{screen, -769, 22},
	} {
		pos := ControllerBounds(d, screen, tc.video)
		if pos.X != tc.x || pos.Y != tc.y {
			t.Errorf("bad controller position for %v: %+v", tc.video, pos)
		}
	}
	scroll := FloatingBounds(d, screen, image.Rect(-1920, 0, 0, 910), 454, 60)
	if scroll.X != -867 || scroll.Y != 616 {
		t.Fatal("scroll bar should fit below the rectangle", scroll)
	}
}

// The small static test tile covers all pixels read by this test. Include
// the entire outline in the capture to exercise the screen-edge case.
func TestDesktopBorder(t *testing.T) {
	if os.Getenv("SHIZHEN_BORDER_TEST") != "1" {
		t.Skip("set SHIZHEN_BORDER_TEST=1 to check the native outline")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	setDPI := borderUser.NewProc("SetThreadDpiAwarenessContext")
	old, _, _ := setDPI.Call(^uintptr(3))
	defer setDPI.Call(old)
	flush := windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmFlush")
	getDC := borderUser.NewProc("GetDC")
	releaseDC := borderUser.NewProc("ReleaseDC")
	pixel := borderGDI.NewProc("GetPixel")
	hit := borderUser.NewProc("WindowFromPoint")
	isWindow := borderUser.NewProc("IsWindow")
	getAffinity := borderUser.NewProc("GetWindowDisplayAffinity")
	getStyle := borderUser.NewProc("GetWindowLongPtrW")
	getBounds := borderUser.NewProc("GetWindowRect")
	metrics := borderUser.NewProc("GetSystemMetrics")
	w, _, _ := metrics.Call(0)
	h, _, _ := metrics.Call(1)
	x, y := w-140, h/2
	name, _ := windows.UTF16PtrFromString("BUTTON")
	tile, _, err := createWindow.Call(0x08000088, uintptr(unsafe.Pointer(name)), 0, 0x80000000, x, y, 100, 80, 0, 0, 0, 0)
	if tile == 0 {
		t.Fatal(err)
	}
	defer destroyWindow.Call(tile)
	setWindowPos.Call(tile, ^uintptr(0), 0, 0, 0, 0, 0x53)
	redrawWindow.Call(tile, 0, 0, 0x105)
	flush.Call()
	r := image.Rect(2, 2, 98, 78).Add(image.Pt(int(x), int(y)))
	var original [4]uintptr
	target := func(i int) uintptr {
		p := borderRects(r, r, 1.5)[i].Min.Add(image.Pt(1, 1))
		h, _, _ := hit.Call(uintptr(p.X) | uintptr(p.Y)<<32)
		return h
	}
	for i := range original {
		original[i] = target(i)
	}
	before, err := capture.Snapshot(r, false)
	if err != nil {
		t.Fatal(err)
	}

	var b Border
	if err := b.open(r, r, 1.5, RecordingColor); err != nil {
		b.Close()
		t.Fatal(err)
	}
	defer func() {
		b.Close()
		for _, h := range b.edges {
			if exists, _, _ := isWindow.Call(h); exists != 0 {
				t.Errorf("orphan edge %x", h)
			}
		}
	}()
	for i, h := range b.edges {
		var affinity uint32
		var pos windows.Rect
		getAffinity.Call(h, uintptr(unsafe.Pointer(&affinity)))
		style, _, _ := getStyle.Call(h, ^uintptr(19)) // GWL_EXSTYLE
		getBounds.Call(h, uintptr(unsafe.Pointer(&pos)))
		got := image.Rect(int(pos.Left), int(pos.Top), int(pos.Right), int(pos.Bottom))
		if affinity != 0x11 || style&0x080800a8 != 0x080800a8 || got != borderRects(r, r, 1.5)[i] {
			t.Errorf("strip %d unexpected affinity=%x style=%x pos=%v", i, affinity, style, got)
		}
	}
	for _, paused := range []bool{false, true, false} {
		b.SetPaused(paused)
		flush.Call()
		want := uintptr(RecordingColor)
		if paused {
			want = pausedColor
		}
		for i, h := range b.edges {
			dc, _, _ := getDC.Call(h)
			got, _, _ := pixel.Call(dc, 1, 1)
			releaseDC.Call(h, dc)
			if got != want {
				t.Errorf("strip %d got color %#x want %#x", i, got, want)
			}
			if under := target(i); under != original[i] || under == h {
				t.Errorf("strip %d changed hit testing", i)
			}
		}
		after, err := capture.Snapshot(r, false)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(before.Pix, after.Pix) {
			t.Error("outline changed recorded pixels")
		}
	}
	// Positive control: without the Windows exclusion flag the same capture
	// must see the red line. A covered test tile cannot verify this part.
	if ok, _, err := setAffinity.Call(b.edges[0], 0); ok == 0 {
		t.Fatal(err)
	}
	flush.Call()
	flush.Call()
	sample, err := capture.Snapshot(r, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("exclusion", func(t *testing.T) {
		if original[0] != tile && bytes.Equal(before.Pix, sample.Pix) {
			t.Skip("the test area is covered by a system window")
		}
		p := sample.RGBAAt(r.Dx()/2, 1)
		if p.R < 220 || p.G > 110 || p.B > 120 || bytes.Equal(before.Pix, sample.Pix) {
			t.Error("unprotected red line not visible in control frame")
		}
	})
}
