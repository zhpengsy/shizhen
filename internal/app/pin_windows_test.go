package app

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

	"jietuluping/internal/desktop"
	"jietuluping/internal/media"
	"jietuluping/internal/picker"
	"jietuluping/internal/pin"
	"jietuluping/internal/testkit"
	"jietuluping/internal/widget"
)

func TestPinSelection(t *testing.T) {
	src := testkit.Pattern(900, 600)
	for _, keyboard := range []bool{false, true} {
		r := image.Rect(81, 36, 739, 414)
		j := &job{ctx: t.Context(), kind: "shot", selection: make(chan picker.Selection, 1), picker: 12, size: src.Rect.Size()}
		j.layout.Bounds = src.Rect.Add(image.Pt(-1250, -100))
		j.screen.Work = j.layout.Bounds
		s := &Studio{job: j}
		e := picker.New(picker.State{Kind: "shot", Picker: j.picker, Copy: true}, src, s.Submit, nil)
		v := ui.NewTester(e.View, 900, 600)
		v.Key(0, ui.KeyF3)
		if len(j.selection) != 0 {
			t.Fatal("pinned before selection")
		}
		v.Drag(widget.Point(81, 36), widget.Point(739, 414))
		if keyboard {
			v.Key(0, ui.KeyF3)
		} else {
			v.Key(0, ui.KeyP)
			v.Drag(widget.Point(140, 86), widget.Point(330, 86))
			v.Key(0, ui.KeyV)
			clickPicker(t, v, e, "pin", "pin-button")
		}
		v.Close()
		if len(j.selection) != 1 {
			t.Fatal("pin not submitted", e.Notice())
		}
		p := <-j.selection
		if p.Action != "pin" || p.Rect != r {
			t.Fatal("incorrect pin selection", p)
		}
		out := j.pinSelection(src, p, false)
		data := out.Pin
		if out.Name != "" || data == nil || data.Frame != r.Add(j.layout.Bounds.Min) || data.Size != r.Size() {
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
		} else if img != p.Edited || img.At(140-81, 86-36) == src.At(140, 86) {
			t.Fatal("annotation missing")
		}
	}
	if _, err := (picker.Choice{W: 100, H: 100, Action: "pin"}).Validate("video", src.Rect.Size()); err == nil {
		t.Fatal("recording accepted a pin")
	}
}

func TestPinWire(t *testing.T) {
	img := testkit.Pattern(50, 40)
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
	src := media.CopyCrop(page.Image(), image.Rect(440, 74, 796, 280))
	page.Close()
	p := pin.New(src, src.Rect, pin.Actions{})
	size := p.Bounds().Size()
	border := color.RGBA{R: widget.Blue.R, G: widget.Blue.G, B: widget.Blue.B, A: 255}
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		v := ui.NewTester(p.View, float32(size.X)/scale, float32(size.Y)/scale)
		v.SetScale(scale)
		got := v.Image()
		v.Close()
		if scale == 1 {
			testkit.Snapshot(t, "pin-border", got)
		}
		if got.Rect.Size() != size {
			t.Fatalf("scale %.2f rendered %v, want %v", scale, got.Rect.Size(), size)
		}
		for y := range size.Y {
			for x := range size.X {
				want := border
				if image.Pt(x, y).In(got.Rect.Inset(pin.Border)) {
					want = src.RGBAAt(x-pin.Border, y-pin.Border)
				}
				if c := got.RGBAAt(x, y); c != want {
					t.Fatalf("scale %.2f at %d,%d got %v, want %v", scale, x, y, c, want)
				}
			}
		}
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
	want := media.CopyCrop(testkit.Pattern(480, 320), image.Rect(65, 42, 426, 270))
	if !ok || out.Error != "" || out.Pin == nil || !bytes.Equal(out.Pin.pixels.Pix, want.Pix) {
		t.Fatal("pin transfer failed", ok, out.Error)
	}
	files, err := os.ReadDir(cfg.Folder)
	if err != nil || len(files) != 0 {
		t.Fatal("implicit pin save", err, files)
	}
	var a, b *pin.Window
	open := func() *pin.Window {
		pin, err := s.newPin(out.Pin)
		if err != nil {
			t.Error(err)
			return nil
		}
		pin.Native().SetOpacity(0)
		pin.Native().SetIgnoreMouseEvents(true)
		pin.Native().ShowInactive()
		return pin
	}
	defer mygo.RunOnMain(func() {
		for _, p := range slices.Clone(s.pins) {
			p.Native().Destroy()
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
		if len(s.pins) != 2 || !a.Native().IsAlwaysOnTop() || a.Native().Page() != nil || a.Native().IsFocused() || b.Native().IsFocused() {
			t.Error("incorrect native window state")
		}
		if f, err := desktop.WindowPixels(a.Native()); err != nil || f != out.Pin.Frame.Inset(-pin.Border) {
			t.Error("actual pin frame", f, err)
		}
		raw, err := a.Native().CapturePage()
		if err != nil {
			t.Error(err)
		} else if img, err := png.Decode(bytes.NewReader(raw)); err != nil {
			t.Error(err)
		} else if img.Bounds().Size() != a.Bounds().Size() ||
			color.RGBAModel.Convert(img.At(0, 0)) != (color.RGBA{R: widget.Blue.R, G: widget.Blue.G, B: widget.Blue.B, A: 255}) ||
			!bytes.Equal(media.CopyCrop(img, img.Bounds().Inset(pin.Border)).Pix, want.Pix) {
			t.Error("native border clipped or resampled the image")
		}
		for _, wantVisible := range []bool{false, true} {
			item := s.trayMenu().ItemByID("pins")
			if item == nil {
				t.Error("missing tray toggle")
				return
			}
			item.Click(item, nil)
			if a.Native().IsVisible() != wantVisible || b.Native().IsVisible() != wantVisible {
				t.Error("toggle pins", wantVisible)
			}
		}
		// Drive the same wheel and keyboard handlers with synthetic events.
		// The two actual Windows surfaces stay transparent and non-interactive.
		size := b.Bounds().Size()
		v := ui.NewTester(b.View, float32(size.X), float32(size.Y))
		v.Scroll(widget.Point(130, 115), 0, -120)
		if f, err := desktop.WindowPixels(b.Native()); err != nil || f.Dx() <= size.X || f != b.Bounds() {
			t.Error("native zoom did not resize", f, err)
		}
		v.Key(ui.Ctrl, ui.Key0)
		if b.Bounds().Inset(pin.Border).Size() != want.Rect.Size() {
			t.Error("reset scale", b.Bounds())
		}
		v.Key(0, ui.KeyEscape)
		v.Close()
		zoom := ui.NewTester(a.View, float32(size.X), float32(size.Y))
		zoom.Scroll(widget.Point(130, 115), 0, 120)
		if a.Bounds().Dx() >= size.X {
			t.Error("pin not scaled down")
		}
		zoom.Close()
		a.Save()
	})
	if a == nil || b == nil {
		return
	}
	for range 200 {
		busy := false
		mygo.RunOnMain(func() { busy = a.Busy() })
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
		a.CopyTo(func(img image.Image) error {
			var data bytes.Buffer
			err := media.EncodeImage(&data, img, "png")
			copied <- data.Bytes()
			return err
		})
	})
	select {
	case data := <-copied:
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil || img.Bounds() != want.Bounds() || !bytes.Equal(media.RGBAView(img, img.Bounds()).Pix, want.Pix) {
			t.Fatal("resized or decorated clipboard pixels", err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("pin copy timed out")
	}
	mygo.RunOnMain(func() {
		if len(s.pins) != 1 || s.pins[0] != a || !b.Native().IsDestroyed() {
			t.Error("closing one pin affected another")
		}
	})
	var pixels weak.Pointer[byte]
	mygo.RunOnMain(func() {
		img := testkit.Pattern(1920, 1080)
		pixels = weak.Make(&img.Pix[0])
		p, err := s.newPin(&pinImage{Size: img.Rect.Size(), Frame: image.Rect(40, 40, 520, 310), pixels: img})
		if err != nil {
			t.Error(err)
			return
		}
		p.Native().SetOpacity(0)
		p.Native().SetIgnoreMouseEvents(true)
		p.Native().ShowInactive()
		if _, err := p.Native().CapturePage(); err != nil {
			t.Error(err)
		}
		p.Close()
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
		a.Close()
		if len(s.pins) != 0 || s.trayMenu().ItemByID("pins") != nil || s.main != nil {
			t.Error("pin not released")
		}
	})
}
