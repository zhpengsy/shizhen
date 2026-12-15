package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"runtime"
	"slices"
	"testing"
	"time"
	"weak"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestPinSelection(t *testing.T) {
	src := pattern(900, 600)
	for _, keyboard := range []bool{false, true} {
		r := image.Rect(81, 36, 739, 414)
		j := &job{ctx: t.Context(), kind: "shot", selection: make(chan selection, 1), picker: 12, size: src.Rect.Size()}
		j.layout.bounds = src.Rect.Add(image.Pt(-1250, -100))
		j.screen.work = j.layout.bounds
		s := &Studio{job: j}
		e := newEditor(ToolState{Kind: "shot", Picker: j.picker, Copy: true}, src, s.Submit, nil)
		v := ui.NewTester(e.view, 900, 600)
		v.Key(0, ui.KeyF3)
		if len(j.selection) != 0 {
			t.Fatal("pinned before selection")
		}
		v.Drag(pointF(81, 36), pointF(739, 414))
		if keyboard {
			v.Key(0, ui.KeyF3)
		} else {
			v.Key(0, ui.KeyP)
			v.Drag(pointF(140, 86), pointF(330, 86))
			v.Key(0, ui.KeyV)
			for _, h := range e.targets {
				if h.key == "pin" {
					v.MoveTo(pointF(h.rect.X+h.rect.W/2, h.rect.Y+h.rect.H/2))
					snapshotTest(t, "pin-button", v.Image())
					break
				}
			}
			button(t, v, e, "pin")
		}
		v.Close()
		if len(j.selection) != 1 {
			t.Fatal("pin not submitted", e.notice)
		}
		p := <-j.selection
		if p.action != "pin" || p.rect != r {
			t.Fatal("incorrect pin selection", p)
		}
		out := j.pinSelection(src, p, false)
		data := out.Pin
		if out.Name != "" || data == nil || data.Frame != r.Add(j.layout.bounds.Min) || data.Size != r.Size() {
			t.Fatal("incorrect desktop frame", data)
		}
		img := data.pixels
		if img.Rect.Min != (image.Point{}) || len(img.Pix) != r.Dx()*r.Dy()*4 || img.At(0, 0) != src.At(81, 36) {
			t.Fatal("incorrect crop or still retaining the full desktop")
		}
		if keyboard {
			before := img.At(0, 0)
			src.Set(81, 36, color.Black)
			if img.At(0, 0) != before {
				t.Fatal("pin references the source desktop")
			}
		} else if img != p.edited || img.At(140-81, 86-36) == src.At(140, 86) {
			t.Fatal("annotation missing")
		}
	}
	if _, err := (Choice{W: 100, H: 100, Action: "pin"}).validate("video", src.Rect.Size()); err == nil {
		t.Fatal("recording accepted a pin")
	}
}

func TestPinViewport(t *testing.T) {
	work := image.Rect(-1920, -230, 0, 810)
	r := image.Rect(-1100, 40, -700, 240)
	v := pinViewport{frame: r, content: r.Size()}
	at := image.Pt(-1000, 80)
	in := v.zoom(r.Size(), at, work, 2)
	if in.frame != image.Rect(-1200, 0, -400, 400) || in.offset != (image.Point{}) {
		t.Fatal("zoom did not stay under cursor", in)
	}
	if out := in.zoom(r.Size(), at, work, .5); out != v {
		t.Fatal("zoom round trip", out)
	}
	size := image.Pt(680, 12000)
	f := initialPinFrame(size, image.Rectangle{}, work)
	if !f.In(work) || f.Empty() || f.Dy() >= work.Dy() {
		t.Fatal("long pin is not visible", f)
	}
	long := pinViewport{frame: f, content: f.Size()}
	zoom := long.zoom(size, f.Min.Add(f.Size().Div(2)), work, 3)
	if zoom.offset.Y <= 0 || zoom.content.Y <= work.Dy() || !zoom.windowRect().In(work) {
		t.Fatal("large zoom not clipped to work area", zoom)
	}
	zoom.pan(image.Pt(0, 1<<20))
	if zoom.offset.Y != zoom.content.Y-zoom.frame.Dy() {
		t.Fatal("cannot pan to last row", zoom)
	}
	zoom.pan(image.Pt(0, -1<<20))
	if zoom.offset.Y != 0 {
		t.Fatal("cannot return to top", zoom)
	}
	edge := r.Add(work.Max.Sub(r.Max))
	if f := initialPinFrame(edge.Size(), edge, work); f.Size() != edge.Size() || !f.Inset(-pinBorder).In(work) {
		t.Fatal("pin clipped near taskbar", f)
	}
}

func TestPinWire(t *testing.T) {
	img := pattern(50, 40)
	copy(img.Pix, []byte{10, 13, 32, 255, 9, 32, 10, 255})
	data := &pinImage{Size: img.Rect.Size(), Frame: img.Rect, pixels: img}
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(workerEvent{Result: &Result{Pin: data}}); err != nil {
		t.Fatal(err)
	}
	if buf.Len() >= 1024 {
		t.Fatal("raw pixels were JSON encoded")
	}
	buf.Write(img.Pix)
	for _, count := range []int{buf.Len(), buf.Len() - 1} {
		r := bytes.NewReader(buf.Bytes()[:count])
		in := json.NewDecoder(r)
		var event workerEvent
		if err := in.Decode(&event); err != nil {
			t.Fatal(err)
		}
		p := event.Result.Pin
		err := readPinPixels(p, in, r)
		if count == buf.Len() {
			if err != nil || !bytes.Equal(img.Pix, p.pixels.Pix) {
				t.Fatal("lossy pin", err)
			}
		} else if err == nil || p.pixels != nil {
			t.Fatal("accepted partial pin")
		}
	}
	bad := &pinImage{Size: image.Pt(32768, 32768), Frame: img.Rect}
	if readPinPixels(bad, nil, nil) == nil {
		t.Fatal("accepted oversized pin")
	}
}

func TestPinBorder(t *testing.T) {
	// A light screenshot with text close to the edges, on a white surface.
	page := ui.NewTester(testStudioView(t).view, 824, 578)
	src := copyCrop(page.Image(), image.Rect(440, 74, 796, 280))
	page.Close()
	p := &desktopPin{img: src, tiles: make(map[image.Point]*ui.Bitmap), hover: ui.NewSignal(false),
		viewbox: pinViewport{frame: src.Rect, content: src.Rect.Size()}}
	size := p.viewbox.windowRect().Size()
	border := color.RGBA{R: blue.R, G: blue.G, B: blue.B, A: 255}
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		v := ui.NewTester(p.view, float32(size.X)/scale, float32(size.Y)/scale)
		v.SetScale(scale)
		got := v.Image()
		v.Close()
		if scale == 1 {
			snapshotTest(t, "pin-border", got)
		}
		if got.Rect.Size() != size {
			t.Fatalf("scale %.2f rendered %v, want %v", scale, got.Rect.Size(), size)
		}
		for y := range size.Y {
			for x := range size.X {
				want := border
				if image.Pt(x, y).In(got.Rect.Inset(pinBorder)) {
					want = src.RGBAAt(x-pinBorder, y-pinBorder)
				}
				if c := got.RGBAAt(x, y); c != want {
					t.Fatalf("scale %.2f at %d,%d got %v, want %v", scale, x, y, c, want)
				}
			}
		}
	}
}

func TestPinView(t *testing.T) {
	src := pattern(370, 214)
	p := &desktopPin{img: src, tiles: make(map[image.Point]*ui.Bitmap), hover: ui.NewSignal(false),
		viewbox: pinViewport{frame: src.Rect, content: src.Rect.Size()}}
	size := p.viewbox.windowRect().Size()
	v := ui.NewTester(p.view, float32(size.X), float32(size.Y))
	defer v.Close()
	v.SetSystemMenus(true)
	img := v.Image()
	if !bytes.Equal(copyCrop(img, img.Rect.Inset(pinBorder)).Pix, src.Pix) {
		t.Fatal("pinned pixels modified at native size")
	}
	at := pointF(128, 105)
	v.MoveTo(at)
	if !v.DragRegionAt(at) {
		t.Fatal("desktop image is not draggable")
	}
	v.Drag(at, pointF(140, 120))
	if v.WindowDrags() != 1 {
		t.Fatal("native drag not initiated")
	}
	snapshotTest(t, "pin-hover", v.Image())
	v.PressButton(at, 1, 1)
	v.ReleaseButton(at, 1)
	for _, title := range []string{"复制图片", "识别文字", "保存到截图目录", "恢复大小", "关闭贴图"} {
		if !slices.Contains(v.Menu(), title) {
			t.Fatal("missing context action", title, v.Menu())
		}
	}
	v.CloseMenu()
	p.viewbox.content = src.Rect.Size().Mul(2)
	v.Key(0, ui.KeyRight)
	v.Key(0, ui.KeyDown)
	if p.viewbox.offset != image.Pt(48, 48) {
		t.Fatal("cannot pan a zoomed pin in both directions", p.viewbox)
	}
}

func TestNativePins(t *testing.T) {
	if testStudio == nil {
		t.Skip("requires MyGo event loop")
	}
	t.Setenv("SHIZHEN_PROFILE_TOOL", "pin")
	cfg := testConfig(t.TempDir())
	j := newJob("shot", "", cfg, mygo.Point{})
	defer j.stop()
	s := &Studio{cfg: cfg}
	out, ok := s.runCaptureWorker(j, time.Time{})
	want := copyCrop(pattern(480, 320), image.Rect(65, 42, 426, 270))
	if !ok || out.Error != "" || out.Pin == nil || !bytes.Equal(out.Pin.pixels.Pix, want.Pix) {
		t.Fatal("pin transfer failed", ok, out.Error)
	}
	files, err := os.ReadDir(cfg.Folder)
	if err != nil || len(files) != 0 {
		t.Fatal("implicit pin save", err, files)
	}
	var a, b *desktopPin
	open := func() *desktopPin {
		pin, err := s.newPin(out.Pin)
		if err != nil {
			t.Error(err)
			return nil
		}
		pin.window.SetOpacity(0)
		pin.window.SetIgnoreMouseEvents(true)
		pin.window.ShowInactive()
		return pin
	}
	defer mygo.RunOnMain(func() {
		for _, p := range slices.Clone(s.pins) {
			p.window.Destroy()
		}
		if s.idleTimer != nil {
			s.idleTimer.Stop()
		}
	})
	mygo.RunOnMain(func() {
		out.Pin.Frame = image.Rect(50, 50, 411, 278)
		a, b = open(), open()
		if a == nil || b == nil {
			return
		}
		if len(s.pins) != 2 || !a.window.IsAlwaysOnTop() || a.window.Page() != nil || a.window.IsFocused() || b.window.IsFocused() {
			t.Error("incorrect native window state")
		}
		if f, err := windowPixels(a.window); err != nil || f != out.Pin.Frame.Inset(-pinBorder) {
			t.Error("actual pin frame", f, err)
		}
		raw, err := a.window.CapturePage()
		if err != nil {
			t.Error(err)
		} else if img, err := png.Decode(bytes.NewReader(raw)); err != nil {
			t.Error(err)
		} else if img.Bounds().Size() != a.viewbox.windowRect().Size() ||
			color.RGBAModel.Convert(img.At(0, 0)) != (color.RGBA{R: blue.R, G: blue.G, B: blue.B, A: 255}) ||
			!bytes.Equal(copyCrop(img, img.Bounds().Inset(pinBorder)).Pix, want.Pix) {
			t.Error("native border clipped or resampled the image")
		}
		for _, wantVisible := range []bool{false, true} {
			item := s.trayMenu().ItemByID("pins")
			if item == nil {
				t.Error("missing tray toggle")
				return
			}
			item.Click(item, nil)
			if a.window.IsVisible() != wantVisible || b.window.IsVisible() != wantVisible {
				t.Error("toggle pins", wantVisible)
			}
		}
		// Drive the same wheel and keyboard handlers with synthetic events.
		// The two actual Windows surfaces stay transparent and non-interactive.
		size := b.viewbox.windowRect().Size()
		v := ui.NewTester(b.view, float32(size.X), float32(size.Y))
		v.Scroll(pointF(130, 115), 0, -120)
		if f, err := windowPixels(b.window); err != nil || f.Dx() <= size.X || f != b.viewbox.windowRect() {
			t.Error("native zoom did not resize", f, err)
		}
		v.Key(ui.Ctrl, ui.Key0)
		if b.viewbox.content != want.Rect.Size() {
			t.Error("reset scale", b.viewbox)
		}
		v.Key(0, ui.KeyEscape)
		v.Close()
		a.resize(pinViewport{frame: image.Rect(36, 38, 236, 165), content: image.Pt(200, 127)})
		a.save()
	})
	if a == nil || b == nil {
		return
	}
	for range 200 {
		busy := false
		mygo.RunOnMain(func() { busy = a.busy })
		if !busy {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	items, err := s.Recent()
	if err != nil || len(items) != 1 {
		t.Fatal("saved pin", err, items)
	}
	got, err := s.readImage(items[0].Name)
	if err != nil || got.Bounds() != want.Bounds() || got.At(160, 114) != want.At(160, 114) {
		t.Fatal("saved resized pin", err)
	}
	copied := make(chan []byte, 1)
	mygo.RunOnMain(func() {
		a.output(func(img image.Image) error {
			var data bytes.Buffer
			err := encodeImage(&data, img, "png")
			copied <- data.Bytes()
			return err
		})
	})
	select {
	case data := <-copied:
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil || img.Bounds() != want.Bounds() || !bytes.Equal(rgbaView(img, img.Bounds()).Pix, want.Pix) {
			t.Fatal("resized or decorated clipboard pixels", err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("pin copy timed out")
	}
	mygo.RunOnMain(func() {
		if len(s.pins) != 1 || s.pins[0] != a || !b.window.IsDestroyed() {
			t.Error("closing one pin affected another")
		}
	})
	var pixels weak.Pointer[byte]
	mygo.RunOnMain(func() {
		img := pattern(1920, 1080)
		pixels = weak.Make(&img.Pix[0])
		p, err := s.newPin(&pinImage{Size: img.Rect.Size(), Frame: image.Rect(40, 40, 520, 310), pixels: img})
		if err != nil {
			t.Error(err)
			return
		}
		p.window.SetOpacity(0)
		p.window.SetIgnoreMouseEvents(true)
		p.window.ShowInactive()
		if _, err := p.window.CapturePage(); err != nil {
			t.Error(err)
		}
		p.close()
	})
	for range 12 {
		runtime.GC()
		if pixels.Value() == nil {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if pixels.Value() != nil {
		t.Error("closed pin retained the full image buffer")
	}
	mygo.RunOnMain(func() {
		a.close()
		if len(s.pins) != 0 || s.trayMenu().ItemByID("pins") != nil || s.main != nil {
			t.Error("pin not released")
		}
	})
}
