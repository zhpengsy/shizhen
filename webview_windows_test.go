package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
)

// Optional end-to-end test of the embedded WebView2 page, canvas export,
// and real MyGo IPC. It never shows a window or reads the desktop.
var testStudio *Studio

func TestMain(m *testing.M) {
	if os.Getenv("SHIZHEN_WEB_TEST") != "1" {
		os.Exit(m.Run())
	}
	web, err := fs.Sub(files, "web")
	if err != nil {
		panic(err)
	}
	mygo.App.SetName("拾帧界面测试")
	mygo.SetFrontend(web)
	testStudio = &Studio{ready: make(chan struct{})}
	mygo.Protocol.HandleFunc("captures", testStudio.serve)
	mygo.Bind(testStudio)
	exit := make(chan int, 1)
	mygo.App.WhenReady(func() {
		go func() {
			exit <- m.Run()
			mygo.App.Quit()
		}()
	})
	if err := mygo.App.Run(); err != nil {
		panic(err)
	}
	os.Exit(<-exit)
}

func TestWebViewShortcuts(t *testing.T) {
	s := testStudio
	if s == nil {
		t.Skip("set SHIZHEN_WEB_TEST=1 to exercise native hotkeys and WebView2")
	}
	dir := t.TempDir()
	s.settings = filepath.Join(dir, "settings.json")
	s.cfg = config{Folder: dir, Options: Options{ShotArea: "region", VideoArea: "region", Format: "png", FPS: 24, Audio: "off"},
		Shortcuts: map[string]string{"shot": "Ctrl+Alt+Shift+F21", "video": "Ctrl+Alt+Shift+F22", "pause": "off"}}
	mygo.RunOnMain(func() { s.bindShortcuts(mygo.GlobalShortcut) })
	t.Cleanup(mygo.GlobalShortcut.UnregisterAll)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	s.main = mygo.NewWindow(mygo.WindowOptions{Width: 824, Height: 578, Hidden: true, DisableFocus: true, SkipTaskbar: true})
	page := s.main.Page()
	loaded := make(chan struct{}, 1)
	page.OnDidFinishLoad(func() {
		select {
		case loaded <- struct{}{}:
		default:
		}
	})
	page.LoadURL("/")
	select {
	case <-loaded:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	check := func(js string) {
		t.Helper()
		v, err := page.EvalContext(ctx, js)
		if err != nil || v != "ok" {
			t.Fatalf("shortcut editor result %v, error %v", v, err)
		}
	}
	check(`
		await refresh();
		if ($("#display") || $("#resolution") || "display" in state.options || $("#start").disabled) return "monitor selector";
		$('[data-area="scroll"]').click();
		await saving;
		if (state.options.shotArea!=="scroll" || $("#start strong").textContent!=="选择长截图区域") return "scroll option";
		$("#video").click();
		if (!$('[data-area="scroll"]').hidden) return "scroll option shown in video";
		if (!$("#audio").offsetHeight || $("#gifFPS").offsetHeight || $("#fps").value!=="24") return "MP4 defaults";
		setOption("audio","mic");
		$('[data-video-format="gif"]').click();
		if ($("#audio").offsetHeight || $("#fps").offsetHeight || !$("#gifFPS").offsetHeight ||
			$("#gifFPSValue").textContent!=="10 FPS") return "GIF controls";
		$("#gifFPS").value="15";
		$("#gifFPS").dispatchEvent(new Event("change"));
		await saving;
		await refresh();
		if (state.options.videoFormat!=="gif" || state.options.gifFPS!==15) return "GIF settings lost";
		$('[data-video-format="mp4"]').click();
		await saving;
		if ($("#audio").value!=="mic" || $("#fps").value!=="24" || !$("#audio").offsetHeight) return "MP4 options lost";
		$("#shot").click();
		$('[data-area="region"]').click();
		await saving;
		$("#settings").click();
		await $('[data-key="shot"]').onclick();
		if(!keyEditor.open || document.activeElement!==$("#keyPreview")) return "missing focus";
		if(keyEditor.scrollWidth>keyEditor.clientWidth) return "editor overflow";
		const send=(code,opts={})=>keyEditor.dispatchEvent(new KeyboardEvent("keydown",{code,key:code,...opts}));
		send("KeyA");
		if(!$("#keySave").disabled) return "accepted bare letter";
		send("F12");
		if(!$("#keySave").disabled) return "accepted reserved key";
		receiveShortcut("Ctrl+Alt+Shift+F22");
		if(!$("#keySave").disabled || !$("#keyHint").textContent.includes("录屏")) return "accepted duplicate";
		send("F23",{shiftKey:true,ctrlKey:true,altKey:true});
		if(keyDraft!=="Ctrl+Alt+Shift+F23" || $("#keySave").disabled) return "invalid keydown";
		await $("#keySave").onclick();
		if (keyEditor.open) return $("#keyHint").textContent;
		return $("#start kbd").textContent==="Ctrl + Alt + Shift + F23" ? "ok" : "stale start label";
	`)
	if mygo.GlobalShortcut.IsRegistered("Ctrl+Alt+Shift+F21") || !mygo.GlobalShortcut.IsRegistered("Ctrl+Alt+Shift+F23") {
		t.Fatal("native key was not replaced")
	}
	saveTestGIF(t, dir)
	check(`
		await recent();
		const thumb=$("#recent .tile img");
		if (!thumb || !thumb.src.endsWith(".gif?poster=1")) return "missing GIF poster";
		await thumb.decode();
		view(items[0]);
		const gif=$("#preview img");
		if (!gif || !gif.src.endsWith(".gif") || !$("#editFile").hidden || !$("#copyFile").hidden) return "GIF preview actions";
		await gif.decode();
		$("#viewer").close();
		return gif.naturalWidth===120 && gif.naturalHeight===80 ? "ok" : "GIF preview size";
	`)
	check(`
		await $('[data-key="pause"]').onclick();
		$("#keyDefault").click();
		if (keyDraft!=="" || keyBase.value!=="P") return "default button";
		$('[data-mod="Shift"]').click();
		keyBase.value="F24";
		keyBase.dispatchEvent(new Event("change"));
		await $("#keySave").onclick();
		if(state.keys.pause!=="Ctrl+Alt+Shift+F24") return $("#keyHint").textContent;
		await $('[data-key="pause"]').onclick();
		$("#keyOff").click();
		await $("#keySave").onclick();
		if (state.keys.pause || $('[data-key="pause"] kbd').textContent!=="已停用") return "disable";
		await $('[data-key="shot"]').onclick();
		$("#keyOff").click();
		$("#keyCancel").click();
		return state.keys.shot==="Ctrl+Alt+Shift+F23" && !keyEditor.open ? "ok" : "cancel";
	`)
	if mygo.GlobalShortcut.IsRegistered("Ctrl+Alt+Shift+F24") {
		t.Fatal("disabled key remains registered")
	}
	if _, err := os.Stat(s.settings); err != nil {
		t.Fatal(err)
	}
}

func TestWebViewEditorAndPicker(t *testing.T) {
	s := testStudio
	if s == nil {
		t.Skip("set SHIZHEN_WEB_TEST=1 to exercise WebView2")
	}
	t.Cleanup(func() {
		s.mu.Lock()
		s.job, s.frozen = nil, nil
		s.mu.Unlock()
	})
	ctx, cancel := context.WithTimeout(t.Context(), 35*time.Second)
	defer cancel()
	s.tools = mygo.NewWindow(mygo.WindowOptions{Width: 960, Height: 700, Hidden: true, Frameless: true,
		DisableResize: true, DisableShadow: true, DisableMaximize: true, DisableMinimize: true,
		DisableFocus: true, SkipTaskbar: true, Transparent: true})
	page := s.tools.Page()
	// The same transparent host must still support exclusion of the status bar.
	s.tools.SetContentProtection(true)
	var affinity uint32
	if ok, _, e := borderUser.NewProc("GetWindowDisplayAffinity").Call(s.tools.NativeHandle(), uintptr(unsafe.Pointer(&affinity))); ok == 0 || affinity != 0x11 {
		t.Fatalf("cannot exclude transparent control window: %x, %v", affinity, e)
	}
	s.tools.SetContentProtection(false)
	page.LoadURL("/tools.html")
	select {
	case <-s.ready:
	case <-ctx.Done():
		t.Fatal("WebView2 did not initialize")
	}

	source := image.NewRGBA(image.Rect(0, 0, 800, 600))
	for y := range 600 {
		for x := range 800 {
			source.SetRGBA(x, y, color.RGBA{R: byte(x), G: byte(y), B: 60, A: 255})
		}
	}
	check := func(js string) {
		t.Helper()
		value, err := page.EvalContext(ctx, js)
		if err != nil || value != "ok" {
			t.Fatalf("page result %v, error %v", value, err)
		}
	}
	var screens []PickerScreen
	var targets []PickerRect
	var cursor *PickerPoint
	capturePicker := func() image.Image {
		t.Helper()
		raw, err := s.tools.CapturePage()
		if err != nil {
			t.Fatal(err)
		}
		view, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		return view
	}
	const checkMark = `
		const box=$("#confirm").getBoundingClientRect(), mark=$("#confirm path").getBoundingClientRect();
		const dx=mark.x+mark.width/2-box.x-box.width/2, dy=mark.y+mark.height/2-box.y-box.height/2;
		if (!mark.width || Math.abs(dx)>.5 || Math.abs(dy)>.5) return "off-center checkmark: "+dx+", "+dy;
		return "ok";
	`
	exercise := func(id int, kind, js string) selection {
		t.Helper()
		long, scrollPick := kind == "long", kind == "scroll"
		if long || scrollPick {
			kind = "shot"
		}
		j := &job{kind: kind, ctx: ctx, picker: id, selection: make(chan selection, 1), size: source.Bounds().Size(), allowScroll: kind == "shot" && !long}
		j.prepared = make(chan bool, 1)
		data, err := pickerImage(source, !long)
		if err != nil {
			t.Fatal(err)
		}
		s.mu.Lock()
		s.job, s.frozen = j, data
		s.mu.Unlock()
		s.PickerReady(id-1, false)
		state := ToolState{Stage: "select", Kind: kind, Width: j.size.X, Height: j.size.Y, Screens: screens, Picker: id, Copy: true, ScrollPick: scrollPick, Long: long, Full: long}
		state.Windows, state.Cursor = targets, cursor
		if err := toolsChanged.Emit(s.tools, state); err != nil {
			t.Fatal(err)
		}
		select {
		case ok := <-j.prepared:
			if !ok || s.tools.IsVisible() {
				t.Fatalf("picker %d failed to prepare off screen", id)
			}
		case <-ctx.Done():
			t.Fatal("image ready callback missing")
		}
		check(fmt.Sprintf(`
			return ready && state.picker===%d && frozen.complete && !picker.classList.contains("preparing") ? "ok" : "premature reveal";
		`, id))
		if kind == "shot" {
			check(`return $("#hint").getClientRects().length ? "screenshot hint still visible" : "ok"`)
		}
		if id == 1 {
			// Inspect a rendered frame from the test WebView itself. No desktop
			// pixels or user input are involved. Every source pixel has B=60.
			check(`area={x:180,y:120,w:440,h:330};renderControls();return "ok"`)
			view := capturePicker()
			w, h := view.Bounds().Dx(), view.Bounds().Dy()
			for _, p := range []image.Point{image.Pt(w/2, h/2), image.Pt(w/12, h/2), image.Pt(11*w/12, h/2), image.Pt(w/2, h/12), image.Pt(w/2, 11*h/12)} {
				_, _, b, a := view.At(p.X, p.Y).RGBA()
				want := 56
				if p.X == w/2 && p.Y == h/2 {
					want = 60
				}
				if got := int(b >> 8); a == 0 || got < want-1 || got > want+1 {
					t.Fatalf("unexpected picker pixel at %v, B=%d A=%d", p, got, a>>8)
				}
			}
		}
		check(js + `
            return submitting ? "ok" : $("#notice").textContent;
        `)
		if kind == "shot" && !scrollPick {
			check(checkMark)
		} else {
			check(`
				const icon=$("#confirm i").getBoundingClientRect(), label=$("#confirm span");
				if (label.textContent!==(state.scrollPick ? "开始长截图" : "开始录制")) return "missing label";
				return icon.right<label.getBoundingClientRect().left ? "ok" : "overlapping confirm label";
			`)
		}
		select {
		case p := <-j.selection:
			return p
		case <-ctx.Done():
			t.Fatal(ctx.Err())
			return selection{}
		}
	}
	const pointer = `
		const pos=(x,y)=>({clientX:x*viewport.sx,clientY:y*viewport.sy,pointerId:9,target:picker,button:0,isPrimary:true,preventDefault(){}});
		picker.setPointerCapture=()=>{};
	`
	strokes := exercise(100, "shot", pointer+checkLiveStrokes+`
		delete picker.setPointerCapture;
		await submit("save");
	`)
	if strokes.ink == nil || strokes.rect != image.Rect(40, 30, 720, 545) {
		t.Fatal("missing brush strokes")
	}
	if _, _, _, alpha := strokes.ink.At(440, 150).RGBA(); alpha == 0 {
		t.Fatal("missing release coordinates in exported pen stroke")
	}
	shot := exercise(1, "shot", `
        area={x:20,y:10,w:600,h:400};
        renderControls();
        for (const kind of ["box","arrow","ellipse","pen","highlighter","mosaic","number"]){
            changeTool(kind);
            const a=createMark(kind==="box"?{x:50,y:35}:{x:160,y:130});
            extendMark(a,{x:360,y:240},false);
            ink.commit([...ink.entries,a]);
        }
        changeTool("text");
        beginText({x:190,y:300});
        if (document.activeElement!==writing) return "text field did not receive focus";
        writing.value="图片标注";
        endText(true);
        historyStep(false);
        if(ink.entries.length!==7) return "undo";
        historyStep(true);
        if(ink.entries.length!==8) return "redo";
        await submit("save");
    `)
	if shot.action != "save" || shot.ink == nil || shot.rect != image.Rect(20, 10, 620, 410) {
		t.Fatalf("bad image selection %v", shot.rect)
	}
	out := shot.flatten(source)
	if out.At(30, 25) != (color.RGBA{255, 56, 76, 255}) || out.At(1, 1) != source.At(21, 11) {
		t.Fatalf("wrong pixels after export %v %v", out.At(30, 25), out.At(1, 1))
	}
	video := exercise(2, "video", `
        selectAll();
        $("#width").value=641;
        $("#height").value=361;
        resizeArea();
        document.dispatchEvent(new KeyboardEvent("keydown",{key:"ArrowRight",shiftKey:true}));
        await submit("record");
    `)
	if video.rect != image.Rect(10, 0, 650, 360) || video.action != "record" || video.ink != nil {
		t.Fatalf("bad movie selection %v", video.rect)
	}
	for i, mode := range []string{"shot", "scroll"} {
		region := exercise(3+i, mode, `
			area={x:50,y:25,w:475,h:530};
			renderControls();
			if(state.scrollPick) {
				if(!$("#drawing").hidden || confirmAction()!=="scroll") return "scroll picker";
				await $("#confirm").onclick();
			} else {
				if($("#scrollStart").hidden) return "no long shot button";
				for (const button of [$("#scrollStart"),$("#confirm")]) {
					if (button.textContent.trim() || !button.querySelector("svg") || !button.title || !button.getAttribute("aria-label")) return "missing icon-only button";
					if (button.offsetWidth!==$("#undo").offsetWidth) return "unexpected button width";
				}
				await $("#scrollStart").onclick();
			}
		`)
		if region.action != "scroll" || region.rect != image.Rect(50, 25, 525, 555) || region.ink != nil {
			t.Fatalf("bad scroll selection %+v", region)
		}
	}
	check(`
		update({stage:"scroll",kind:"shot",width:475,height:3020,hint:"继续滚动"});
		if($("#scrollBar").hidden || !picker.hidden || !bar.hidden || !$("#scrollSize").textContent.includes("3020")) return "scroll controls";
		if($("#scrollAuto").disabled || $("#scrollAuto").textContent!=="自动滚动") return "missing auto scroll";
		update({...state,autoScroll:true});
		if($("#scrollAuto").getAttribute("aria-pressed")!=="true" || $("#scrollAuto").textContent!=="暂停滚动") return "auto scroll toggle";
		update({...state,autoScroll:false,scrollFull:true});
		if(!$("#scrollAuto").disabled || $("#scrollFinish").disabled) return "scroll limit controls";
		update({stage:"hidden"});
		return $("#scrollBar").hidden ? "ok" : "controls remained visible";
	`)
	source = image.NewRGBA(image.Rect(0, 0, 475, 3020))
	long := exercise(5, "long", `
		if (!$("#scrollStart").hidden || $("#longView").hidden || longRange.hidden || area.h!==3020) return "bad long view";
		const y=viewport.y;
		picker.dispatchEvent(new WheelEvent("wheel",{deltaY:2000}));
		if (viewport.y!==y-2000) return "cannot scroll";
		$("#toggleFit").click();
		if (!longRange.hidden || toScreen(area).h>innerHeight) return "fit failed";
		$("#toggleFit").click();
		if(viewport.y!==y-2000) return "position not restored";
		changeTool("pen");
		const mouse={target:picker,clientX:viewport.x+95*viewport.sx,clientY:viewport.y+2180*viewport.sy};
		picker.onpointermove(mouse);
		const tip=toolCursor.getBoundingClientRect();
		if (!tip.width || Math.abs(tip.left+tip.width/2-mouse.clientX)>.1 ||
			Math.abs(tip.top+tip.height/2-mouse.clientY)>.1) return "offset tip after scrolling";
		picker.setPointerCapture=()=>{};
		picker.onpointerdown({...mouse,button:0,isPrimary:true,pointerId:7,preventDefault(){}});
		const layer=ink.draft.getBoundingClientRect();
		const x=Math.floor((mouse.clientX-layer.left)*ink.draft.width/layer.width);
		const row=Math.floor((mouse.clientY-layer.top)*ink.draft.height/layer.height);
		if (layer.height>innerHeight+2 || !ink.preview.getImageData(x,row,1,1).data[3]) return "long stroke offset";
		picker.onpointercancel();
		delete picker.setPointerCapture;
		picker.onpointermove(mouse);
		changeTool("box");
		const a=createMark({x:40,y:2120});
		extendMark(a,{x:190,y:2340},false);
		ink.commit([a]);
		changeTool("pen");
		if (toolCursor.hidden) return "lost hovering tip on tool switch";
		await submit("save");
	`)
	if long.rect != source.Bounds() || long.ink == nil || long.flatten(source).At(40, 2120) != (color.RGBA{255, 56, 76, 255}) {
		t.Fatal("long image export changed size or mark location")
	}
	if _, _, _, alpha := long.ink.At(95, 2180).RGBA(); alpha != 0 {
		t.Fatal("hovering pen tip included in exported annotations")
	}
	// Check the real Windows desktop geometry without reading its pixels.
	layout, err := desktopLayout(true)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("hidden picker on %d monitor(s): %v", len(layout.screens), layout.bounds)
	windows := windowTargets(layout)
	t.Logf("detected %d window rectangles", len(windows))
	for _, r := range windows {
		if r.X < 0 || r.Y < 0 || r.X+r.W > layout.bounds.Dx() || r.Y+r.H > layout.bounds.Dy() {
			t.Fatalf("candidate outside the frozen desktop: %+v", r)
		}
	}
	checkBounds := func(r image.Rectangle) {
		t.Helper()
		if err := placePicker(s.tools, r); err != nil {
			t.Fatal(err)
		}
		check(fmt.Sprintf(`
			for (let i=0;i<30;i++) {
				if (Math.abs(innerWidth*devicePixelRatio-%d)<2 && Math.abs(innerHeight*devicePixelRatio-%d)<2) return "ok";
				await new Promise(resolve=>setTimeout(resolve,40));
			}
			return [innerWidth,innerHeight,devicePixelRatio].join(" ");
		`, r.Dx(), r.Dy()))
	}
	for _, m := range layout.screens {
		t.Logf("display %v, work area %v, scale %.2f", m.bounds, m.work, m.display.ScaleFactor)
		checkBounds(layout.bounds)
		s.mini(&job{screen: m, videoRect: m.bounds})
		if got := s.tools.Bounds(); got != controllerBounds(m.display, m.bounds, m.bounds) {
			t.Errorf("controller placed at %+v on %v", got, m.bounds)
		}
		checkBounds(m.bounds)
		check(checkMark)
	}

	// Use an offset secondary display and synthetic pixels to test selection,
	// toolbar placement, physical crop and annotation export together.
	checkBounds(image.Rect(-1200, -120, 1200, 880))
	screens = []PickerScreen{
		{PickerRect{1200, 120, 1200, 880}, PickerRect{1200, 120, 1200, 832}},
		{PickerRect{0, 0, 1200, 1000}, PickerRect{0, 0, 1200, 928}},
	}
	source = image.NewRGBA(image.Rect(0, 0, 2400, 1000))
	source.SetRGBA(125, 165, color.RGBA{R: 80, A: 255})
	secondary := exercise(6, "shot", `
		const pos=(x,y)=>({clientX:x*viewport.sx,clientY:y*viewport.sy,pointerId:9,target:picker,button:0,isPrimary:true,preventDefault(){}});
		picker.onpointermove(pos(1500,200));
		if (cursorScreen!==state.screens[0]) return "wrong primary display";
		picker.onpointermove(pos(500,500));
		if (cursorScreen!==state.screens[1]) return "wrong secondary display";
		document.dispatchEvent(new KeyboardEvent("keydown",{key:"a",ctrlKey:true}));
		if(area.x!==0 || area.w!==1200 || area.h!==1000) return "wrong full screen";
		$('[data-action="reset"]').click();
		picker.setPointerCapture=()=>{}; // synthetic pointers do not have a native ID
		const top=pos(600,48);
		top.target=document.elementFromPoint(top.clientX,top.clientY);
		picker.onpointerdown(top);
		picker.onpointerup(pos(810,180));
		if (!area || area.x!==600 || area.y!==48 || area.w!==210 || area.h!==132) return "top of display blocked";
		$('[data-action="reset"]').click();
		picker.onpointerdown(pos(120,160));
		picker.onpointermove(pos(620,560));
		picker.onpointerup(pos(620,560));
		picker.onpointerdown(pos(300,300));
		for (let i=1;i<=500;i++) picker.onpointermove(pos(300+i,300+i/4));
		if (!pendingPaint || area.x!==620 || area.y!==285) return "lost drag samples";
		picker.onpointerup(pos(820,430));
		if (pendingPaint || area.x!==640 || area.y!==290) return "stale release";
		const rect=frame.getBoundingClientRect(), band=shades[2].getBoundingClientRect();
		if (Math.abs(rect.left-640*viewport.sx)>.1 || Math.abs(rect.top-290*viewport.sy)>.1 ||
			Math.abs(rect.left-band.right)>.1 || Math.abs(rect.bottom-band.bottom)>.1) return "frame and mask detached";
		picker.onpointerdown(pos(820,430));
		picker.onpointermove(pos(1400,340));
		cancelGesture();
		if (pendingPaint || area.x!==640) return "cancelled frame still scheduled";
		picker.onpointerdown(pos(820,430));
		picker.onpointerup(pos(300,300));
		delete picker.setPointerCapture;
		changeTool("box");
		const a=createMark({x:145,y:185});
		extendMark(a,{x:270,y:270},false);
		ink.commit([a]);
		for(const el of [toolbar,palette,caption]) {
			const b=el.getBoundingClientRect();
			if(b.left<0 || b.right>innerWidth/2 || b.top<0 || b.bottom>innerHeight) return el.id+" off display";
		}
		await submit("save");
	`)
	if secondary.rect != image.Rect(120, 160, 620, 560) || secondary.ink == nil {
		t.Fatalf("bad second screen crop %v", secondary.rect)
	}
	crop := secondary.flatten(source)
	if crop.At(5, 5) != source.At(125, 165) || crop.At(25, 25) != (color.RGBA{255, 56, 76, 255}) {
		t.Fatal("second screen pixels or annotations shifted")
	}
	primary := exercise(7, "video", `
		picker.onpointermove({clientX:innerWidth*.25,clientY:innerHeight*.5});
		if ($("#hint").hidden || $("#hint").getBoundingClientRect().right>innerWidth/2) return "missing secondary video hint";
		picker.onpointermove({clientX:innerWidth*.75,clientY:innerHeight*.5});
		if ($("#hint").getBoundingClientRect().left<innerWidth/2) return "video hint did not follow pointer";
		$("#whole").click();
		const b=toolbar.getBoundingClientRect();
		if(b.left<innerWidth/2 || b.right>innerWidth || b.top<innerHeight*.12) return "movie controls on wrong display";
		const work=toScreen(state.screens[0].workArea);
		if (b.bottom>work.y+work.h) return "movie controls overlap taskbar";
		await submit("record");
	`)
	if primary.rect != image.Rect(1200, 120, 2400, 1000) {
		t.Fatalf("wrong full screen video %v", primary.rect)
	}
	scroll := exercise(8, "scroll", `
		area={x:1020,y:200,w:640,h:400};
		renderControls();
		if (toolbar.getBoundingClientRect().left<innerWidth/2) return "cross-screen toolbar";
		area={x:160,y:250,w:390,h:680};
		renderControls();
		if (toolbar.getBoundingClientRect().right>innerWidth/2) return "wrong scroll display";
		await $("#confirm").onclick();
	`)
	if scroll.action != "scroll" || scroll.rect != image.Rect(160, 250, 550, 930) {
		t.Fatalf("wrong scroll crop %v", scroll.rect)
	}
	targets = []PickerRect{{300, 200, 600, 380}, {100, 100, 950, 820}, {1320, 180, 710, 620}}
	cursor = &PickerPoint{360, 345}
	snapped := exercise(9, "shot", pointer+`
		if (area || hoverWindow!==state.windows[0] || !frame.classList.contains("preview") ||
			frame.hidden || !toolbar.hidden || getComputedStyle(frame.querySelector("b")).display!=="none") return "initial window preview";
		picker.onpointermove(pos(900,260));
		if (hoverWindow!==state.windows[1]) return "edge of front window";
		picker.onpointermove(pos(1500,360));
		if (hoverWindow!==state.windows[2] || caption.getBoundingClientRect().left<innerWidth/2) return "other monitor";
		document.dispatchEvent(new KeyboardEvent("keydown",{key:"Alt",altKey:true}));
		if (!frame.hidden || hoverWindow) return "Alt bypass";
		document.dispatchEvent(new KeyboardEvent("keyup",{key:"Alt"}));
		if (hoverWindow!==state.windows[2]) return "Alt release";
		picker.onpointermove(pos(40,40));
		if (!frame.hidden || hoverWindow) return "desktop should not snap";
		picker.onpointerdown(pos(380,310));
		picker.onpointermove(pos(480,400));
		picker.onpointerup(pos(610,490));
		if(area.x!==380 || area.y!==310 || area.w!==230 || area.h!==180) return "drag should override snap";
		$('[data-action="reset"]').click();
		if (!$("#hint").hidden) return "hint returned after reset";
		picker.onpointerdown(pos(400,320));
		picker.onpointerup(pos(401,321));
		picker.onpointermove(pos(1600,440));
		if (hoverWindow || frame.classList.contains("preview") || toolbar.hidden || area.w!==600 || area.h!==380) return "snap not locked";
		delete picker.setPointerCapture;
		await submit("save");
	`)
	if snapped.rect != image.Rect(300, 200, 900, 580) || snapped.action != "save" {
		t.Fatalf("window selection %+v", snapped)
	}
	selectedScroll := exercise(10, "scroll", pointer+`
		picker.onpointerdown(pos(1430,310));
		picker.onpointerup(pos(1430,310));
		delete picker.setPointerCapture;
		await $("#confirm").onclick();
	`)
	if selectedScroll.rect != image.Rect(1320, 180, 2030, 800) || selectedScroll.action != "scroll" {
		t.Fatalf("scroll window selection %+v", selectedScroll)
	}
	// At fractional DPI a scaled 1px layer can rasterize wider than its DOM
	// bounds. Check the actual light and dark pixels, including on a spanned desktop.
	layouts := []captureLayout{layout}
	if len(layout.screens) > 1 {
		for _, m := range layout.screens {
			layouts = append(layouts, captureLayout{screens: []monitor{m}, bounds: m.bounds})
		}
	}
	for i, desk := range layouts {
		display := desk.bounds
		checkBounds(display)
		screens = desk.pickerScreens()
		source = image.NewRGBA(image.Rectangle{Max: display.Size()})
		draw.Draw(source, source.Bounds(), image.White, image.Point{}, draw.Src)
		if i == 0 && len(windows) > 0 {
			// Use the real window stack over a synthetic background. Dispatch
			// pointer movements through the DOM before the first mouse press.
			targets, cursor = windows, pickerCursor(layout.bounds)
			picked := exercise(11, "shot", pointer+`
				let last;
				for (const r of state.windows) {
					const x=r.x+Math.floor(r.w/2),y=r.y+Math.floor(r.h/2);
					if (state.windows.find(w=>hasPixel(w,x,y))!==r) continue;
					last=pos(x,y);
					const el=document.elementFromPoint(last.clientX,last.clientY);
					el.dispatchEvent(new PointerEvent("pointermove",{...last,bubbles:true}));
					const b=frame.getBoundingClientRect();
					if (area || frame.hidden || !toolbar.hidden || hoverWindow!==r ||
						Math.abs(b.left-r.x*viewport.sx)>.1 || Math.abs(b.top-r.y*viewport.sy)>.1 ||
						Math.abs(b.width-r.w*viewport.sx)>.1 || Math.abs(b.height-r.h*viewport.sy)>.1)
						return "native window not highlighted on hover";
				}
				picker.onpointerdown(last);
				picker.onpointerup(last);
				delete picker.setPointerCapture;
				await submit("save");
			`)
			if !slices.Contains(windows, pickerRect(picked.rect)) {
				t.Fatalf("hovered window crop %v not found on desktop", picked.rect)
			}
		}
		r := image.Rect(588, 243, 1074, 543)
		if i == 0 {
			r = r.Sub(display.Min)
		}
		if !r.In(source.Bounds().Inset(96)) {
			r = source.Bounds().Inset(min(display.Dx(), display.Dy()) / 4)
		}
		// One-pixel stripes reveal any interpolation of the desktop preview.
		// Keep red constant for the independent mask test below.
		center := r.Min.Add(r.Size().Div(2))
		lines := image.Rectangle{Min: center, Max: center}.Inset(-32)
		for y := lines.Min.Y; y < lines.Max.Y; y++ {
			for x := lines.Min.X; x < lines.Max.X; x++ {
				source.SetRGBA(x, y, color.RGBA{255, byte(x % 2 * 255), byte(y % 2 * 255), 255})
			}
		}
		targets = []PickerRect{pickerRect(r)}
		cursor = &PickerPoint{r.Min.X + 40, r.Min.Y + 40}
		shot := exercise(12+i, "shot", pointer+`
			const b=frozen.getBoundingClientRect();
			if (b.left || b.top || Math.abs(b.width*devicePixelRatio-state.width)>.1 ||
				Math.abs(b.height*devicePixelRatio-state.height)>.1) return "desktop pixels stretched";
			const e=pos(state.cursor.x,state.cursor.y);
			picker.onpointerdown(e);
			picker.onpointerup(e);
		`+checkToolCursors+`
			delete picker.setPointerCapture;
			await submit("save");
			if (!toolCursor.hidden || picker.style.cursor) return "cursor left after submit";
		`)
		if shot.rect != r || shot.ink != nil {
			t.Fatalf("unexpected snap %v, want %v without cursor ink", shot.rect, r)
		}
		// Keep the toolbar and dimension label shadows out of the samples.
		check(`toolbar.hidden=caption.hidden=true; return "ok"`)
		view := capturePicker()
		scale, err := page.EvalContext(ctx, "return devicePixelRatio")
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("mask on %v at scale %v, frame %v, selection %v", display, scale, view.Bounds(), r)
		misses := 0
		for y := lines.Min.Y; y < lines.Max.Y; y++ {
			for x := lines.Min.X; x < lines.Max.X; x++ {
				if got, want := color.RGBAModel.Convert(view.At(x, y)), source.RGBAAt(x, y); got != want {
					if misses == 0 {
						t.Logf("first preview mismatch at %d,%d: %v, want %v", x, y, got, want)
					}
					misses++
				}
			}
		}
		if misses > 0 {
			t.Errorf("%d preview pixels resampled at scale %v", misses, scale)
		}
		// A maximized window ends at the taskbar. Ctrl+A includes the taskbar,
		// but the editor controls must still fit inside the same work area.
		check(`
			for (const screen of state.screens) {
				const work=toScreen(screen.workArea);
				const fits=el=>{
					const b=el.getBoundingClientRect();
					return b.width>0 && b.height>0 && b.left>=work.x && b.top>=work.y &&
						b.right<=work.x+work.w && b.bottom<=work.y+work.h;
				};
				area={...screen.workArea};
				changeTool("box");
				if (!fits(toolbar) || !fits(palette)) return "maximized controls overlap taskbar: "+JSON.stringify({
					work,toolbar:toolbar.getBoundingClientRect()
				});
				cursorScreen=screen;
				selectAll();
				if (area.w!==screen.bounds.w || area.h!==screen.bounds.h || !fits(toolbar)) return "full display";
				changeTool("pen");
				manualPosition={x:innerWidth,y:innerHeight};
				paintArea();
				if (!fits(toolbar) || !fits(palette)) return "dragged controls overlap taskbar";
				manualPosition=null;
			}
			return "ok";
		`)
		// A short selection at the bottom puts the toolbar above the frame.
		// Leave room for the size label even with the color palette open.
		check(`
			const s=state.screens[0].bounds;
			if (s.w<1110 || s.h<570 || s.w*viewport.sx<530) return "ok";
			const bounds=toScreen(s);
			for (const [x,w] of [[275,772],[10,180]]) {
				area={x:s.x+x,y:s.y+s.h-150,w,h:121};
				for (const toolName of ["move","arrow"]) {
					changeTool(toolName);
					const b=toolbar.getBoundingClientRect(),c=caption.getBoundingClientRect();
					const p=palette.hidden ? b : palette.getBoundingClientRect();
					if (b.width>505 || b.height>35 || b.bottom>=frame.getBoundingClientRect().top ||
						b.left<bounds.x || b.right>bounds.x+bounds.w) return "oversized or misplaced toolbar";
					if (c.left<bounds.x || c.top<bounds.y || (c.right>b.left && c.bottom>p.top))
						return "size label clipped or obscured";
					for (const button of toolbar.querySelectorAll("button:not(#grip)")) {
						if (button.offsetWidth && (button.offsetWidth<24 || button.offsetHeight<24)) return "small target";
					}
				}
			}
			return "ok";
		`)
		for _, x := range []int{r.Min.X - 48, r.Min.X + 24, r.Min.X + r.Dx()/2, r.Max.X - 24, r.Max.X + 48} {
			for y := r.Min.Y - 48; y < r.Max.Y+48; y++ {
				p := image.Pt(x, y)
				if p.In(r.Inset(-18)) && !p.In(r.Inset(18)) {
					continue // Blue frame and handles.
				}
				want := 153 // #07173369 over white, once.
				if p.In(r) {
					want = 255
				}
				red, _, _, _ := view.At(x, y).RGBA()
				if got := int(red >> 8); got < want-2 || got > want+2 {
					t.Fatalf("mask at %v: red=%d, want %d at scale %v", p, got, want, scale)
				}
			}
		}
	}

	check(`
        update({stage:"recording",kind:"video",seconds:90,paused:true});
        if (!bar.classList.contains("paused") || $("#status").textContent!=="00:01:30" || !picker.hidden) return "paused";
        update({stage:"recording",kind:"video",seconds:91,paused:false});
        if (bar.classList.contains("paused") || $("#status").textContent!=="00:01:31") return "resume";
        update({stage:"recording",kind:"video",gif:true,seconds:92,paused:false});
        if (!$("#status").textContent.includes("GIF") || $("#pause").hidden || $("#stop").disabled) return "GIF controls";
        update({stage:"hidden"});
        return bar.hidden && picker.hidden ? "ok" : "cleanup";
    `)
}

// Simulate bursts of input between frames, including a turn coalesced by
// WebView2. Count canvas operations instead of asserting hardware timings.
const checkLiveStrokes = `
	area={x:40,y:30,w:680,h:515};
	const pixel=(x,y)=>ink.ctx.getImageData(x,y,1,1).data;
	const flush=()=>{cancelAnimationFrame(gesture.frame);paintDraft()};
	changeTool("pen");
	picker.onpointerdown(pos(100,100));
	picker.onpointerup(pos(100,100));
	if (!pixel(100,100)[3] || $("#undo").disabled) return "pen tap: "+[pixel(100,100)[3],$("#undo").disabled,ink.entries.length];
	const paint=ink.paint,draw=ink.draw;
	let replays=0,redraws=0,segments=[];
	ink.draw=function(...args){redraws++;return draw.apply(this,args)};
	ink.paint=function(mark,ctx,from) {
		if (mark===ink.entries[0]) replays++;
		if (ctx===ink.preview) segments.push([from,mark.points.length]);
		return paint.call(this,mark,ctx,from);
	};
	picker.onpointerdown(pos(100,180));
	picker.onpointermove({...pos(200,180),getCoalescedEvents:()=>[pos(150,120),pos(200,180)]});
	const pending=gesture.frame;
	for (let x=201;x<=300;x++) picker.onpointermove(pos(x,180));
	if (!pending || pending!==gesture.frame || segments.length!==1) return "multiple paints per frame";
	flush();
	if (!ink.preview.getImageData(110,90,1,1).data[3] || pixel(150,120)[3]) return "lost turn or modified base";
	picker.onpointermove(pos(350,180));
	flush();
	if (segments.length!==3 || segments[2][0]!==segments[1][1]-1) return "repainted old stroke points";
	picker.onpointermove(pos(400,180));
	picker.onpointerup(pos(480,180));
	ink.paint=paint;ink.draw=draw;
	if (replays || redraws || !ink.draft.hidden || !pixel(480,180)[3] || !pixel(150,120)[3]) return "stroke commit";
	changeTool("highlighter");
	picker.onpointerdown(pos(100,260));
	picker.onpointermove(pos(400,260));
	flush();
	picker.onpointerup(pos(100,260));
	if (Math.abs(pixel(250,260)[3]-255*.41)>1) return "highlighter overlap";
	changeTool("mosaic");
	$('[data-mask="brush"]').click();
	const size=mosaicBlock(),texture=ink.pixels.get(size);
	picker.onpointerdown(pos(100,400));
	for (let x=111;x<=650;x+=11) {
		picker.onpointermove(pos(x,400));
		flush();
	}
	const expected=ink.preview.getImageData(310,370,1,1).data;
	picker.onpointerup(pos(675,400));
	if (!texture || ink.pixels.get(size)!==texture) return "mosaic texture rebuilt during drag";
	const block=pixel(350,400);
	if (block[3]!==255 || block.some((v,i)=>v!==expected[i]) || pixel(350,340)[3]) return "mosaic alignment";
	// The red channel of the test source varies with x. A continuous stroke
	// should have one color per source block, including across frame boundaries.
	const strip=ink.ctx.getImageData(135,400,475,1).data;
	let edges=0;
	for (let i=0;i<strip.length;i+=4) {
		if (strip[i+3]!==255) return "gap in continuous mosaic";
		if (i && strip[i]!==strip[i-4]) edges++;
	}
	if (Math.abs(edges-475*Math.ceil(state.width/size)/state.width)>2) return "mosaic block spacing: "+edges;
	historyStep(false);
	if (pixel(350,400)[3] || !pixel(150,120)[3]) return "undo stroke";
	historyStep(true);
	if (pixel(350,400).some((v,i)=>v!==block[i])) return "redo stroke";
	picker.onpointerdown(pos(100,480));
	picker.onpointermove(pos(640,480));
	picker.onpointercancel();
	if (!ink.draft.hidden || gesture || ink.entries.length!==4 || pixel(100,480)[3]) return "cancelled stroke";
	$('[data-mask="area"]').click();
	changeTool("move");
`

// Check each tip against real canvas pixels at the current monitor scale.
// Cancel the strokes so the caller can test export with only a hovering tip.
const checkToolCursors = `
	const cx=area.x+Math.floor(area.w/2),cy=area.y+Math.floor(area.h/2);
	const mouse=pos(cx,cy);
	mouse.target=document.elementFromPoint(mouse.clientX,mouse.clientY);
	picker.onpointermove(mouse);
	for (const kind of ["pen","highlighter","mosaic"]) {
		changeTool(kind);
		if (kind==="mosaic") $('[data-mask="brush"]').click();
		for (const n of [0,1,2]) {
			$('[data-weight="'+n+'"]').click();
			const tip=toolCursor.getBoundingClientRect();
			if (!tip.width || getComputedStyle(picker).cursor!=="none" ||
				Math.abs(tip.left+tip.width/2-mouse.clientX)>.1 || Math.abs(tip.top+tip.height/2-mouse.clientY)>.1)
				return "misplaced "+kind+" tip "+n;
			picker.onpointerdown(mouse);
			const end=pos(cx+40,cy);
			picker.onpointermove(end);
			const moved=toolCursor.getBoundingClientRect();
			if (Math.abs(moved.left+moved.width/2-end.clientX)>.1 || moved.width!==tip.width) return "tip while drawing";
			const line=gesture.mark.line;
			const radius=Math.ceil(line/2)+3;
			// An offscreen WebView can defer animation frames indefinitely.
			cancelAnimationFrame(gesture.frame);
			paintDraft();
			const column=ink.preview.getImageData(cx-area.x+20,cy-area.y-radius,1,2*radius).data;
			// Sum partial coverage at antialiased edges relative to the stroke center.
			const alpha=column[4*radius+3];
			if (!alpha) return "missing "+kind+" stroke";
			let painted=0;
			for (let i=3;i<column.length;i+=4) painted+=column[i]/alpha;
			if (Math.abs(tip.width-line*viewport.sx)>.1 || Math.abs(tip.height-line*viewport.sy)>.1 ||
				Math.abs(tip.height/viewport.sy-painted)>1.1)
				return kind+" tip "+n+" vs stroke: "+tip.height/viewport.sy+" vs "+painted;
			picker.onpointerup(end);
			const final=ink.ctx.getImageData(cx+20,cy-radius,1,2*radius).data;
			const opacity=kind==="highlighter" ? .41 : 1;
			if (!ink.draft.hidden || final.some((v,i)=>i%4===3 && Math.abs(v-column[i]*opacity)>2))
				return "preview differs from "+kind+" stroke";
			historyStep(false);
			picker.onpointermove(mouse);
		}
	}
	$('[data-mask="area"]').click();
	if (!toolCursor.hidden || getComputedStyle(picker).cursor!=="crosshair") return "round tip on rectangle";
	picker.onpointerdown(mouse);
	const corner=pos(cx-70,cy-50);
	picker.onpointermove(corner);
	const rect=toolCursor.getBoundingClientRect();
	if (getComputedStyle(toolCursor).outlineStyle!=="dashed" || Math.abs(rect.left-corner.clientX)>.1 ||
		Math.abs(rect.top-corner.clientY)>.1 || Math.abs(rect.right-mouse.clientX)>.1 ||
		Math.abs(rect.bottom-mouse.clientY)>.1) return "rectangle mosaic bounds";
	picker.onpointercancel();
	if (!toolCursor.hidden || picker.style.cursor || !ink.draft.hidden) return "preview after cancel";
	$('[data-weight="1"]').click();
	picker.onpointermove(mouse);
	changeTool("text");
	if (getComputedStyle(picker).cursor!=="text") return "text cursor";
	changeTool("number");
	if (toolCursor.hidden || toolCursor.textContent!=="1") return "number cursor";
	picker.onpointerdown(mouse);
	if (!toolCursor.hidden) return "next number covers stamp";
	historyStep(false);
	changeTool("pen");
	for (const p of [pos(area.x-5,cy),{...mouse,target:toolbar},{...mouse,pointerType:"touch"}]) {
		picker.onpointermove(mouse);
		picker.onpointermove(p);
		if (!toolCursor.hidden || picker.style.cursor) return "tip outside drawing surface";
	}
	picker.onpointermove(mouse);
	if (toolCursor.hidden) return "missing preview before export";
`
