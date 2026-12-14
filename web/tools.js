"use strict";

const picker=$("#picker"), bar=$("#bar"), frame=$("#region"), frozen=$("#frozen");
const hint=$("#hint");
const toolCursor=$("#toolCursor");
const roundTips=new Set(["pen","highlighter","mosaic","number"]);
const toolbar=$("#toolbar"), palette=$("#palette"), writing=$("#writing"), caption=$("#caption");
const shades=$$("#shade>div");
const ink=new Markup($("#ink"),frozen,$("#draft"));
const clamp=(n,lo,hi)=>Math.max(lo,Math.min(hi,n));
const isVideo=()=>state.kind==="video";
const areaOnly=()=>isVideo() || state.scrollPick;
const confirmAction=()=>isVideo() ? "record" : state.scrollPick ? "scroll" : "finish";
const inspectLong=()=>state.long || (state.existing && state.height>state.width*1.6 && state.height>innerHeight-170);
const longRange=$("#longRange");
let fitLong=false, longOffset=0;
const colors=["#ff384c","#ff862c","#ffce32","#51e7bc","#2477ff","#ad55ff","#ffffff","#152038"];
const keys={v:"move",r:"box",o:"ellipse",a:"arrow",p:"pen",h:"highlighter",m:"mosaic",t:"text",n:"number"};
const hints={box:"拖动画框",ellipse:"拖动画椭圆",arrow:"拖动画箭头",text:"点击输入文字",number:"点击添加序号",pen:"自由绘制",highlighter:"拖动高亮",mosaic:"遮挡隐私"};
let state={}, viewport, cursorScreen, area, gesture, manualPosition, typing, noticeTimer;
let hoverWindow=null,hoverPoint=null;
let cursorPoint=null;
let pendingPaint=0;
let ready=false, submitting=false, tool="move", color=colors[0], weight=1, mask="area", selected=-1;

function notice(message) {
  positionMessage($("#notice"),controlBounds());
  $("#notice").textContent=message;
  $("#notice").hidden=false;
  clearTimeout(noticeTimer);
  noticeTimer=setTimeout(()=>$("#notice").hidden=true,2400);
}
function place(el,x,y,w,h) {
  el.style.left=x+"px";
  el.style.top=y+"px";
  if (w!=null) {
    el.style.width=w+"px";
    el.style.height=h+"px";
  }
}
function layout() {
  if (!ready) return;
  let width=innerWidth,height=innerHeight,top=0;
  if (inspectLong()) {
    const available=innerHeight-164;
    const scale=Math.min((innerWidth-88)/state.width,fitLong ? available/state.height : 1,1.5);
    width=state.width*scale;
    height=state.height*scale;
    const max=Math.max(0,Math.ceil(height-available));
    if (!fitLong) longOffset=clamp(longOffset,0,max);
    longRange.max=max;
    longRange.value=fitLong ? 0 : longOffset;
    longRange.hidden=max===0;
    top=70+(max ? -longOffset : (available-height)/2);
    $("#toggleFit").textContent=fitLong ? "放大浏览" : "查看全图";
    $("#longHelp").hidden=!max;
  } else if (state.existing) {
    const scale=Math.min((innerWidth-48)/state.width,(innerHeight-174)/state.height,2);
    width=state.width*scale;
    height=state.height*scale;
    top=(innerHeight-height)/2;
  } else {
    // innerWidth/Height round to whole CSS pixels. At 150% that can stretch
    // a 2560px screenshot to 2561px and soften every text edge.
    const w=state.width/devicePixelRatio,h=state.height/devicePixelRatio;
    if (Math.abs(width-w)<1 && Math.abs(height-h)<1) {
      width=w;
      height=h;
    }
  }
  const left=state.existing || state.long ? (innerWidth-width)/2 : 0;
  viewport={x:left,y:top,sx:width/state.width,sy:height/state.height};
  place($("#picture"),viewport.x,viewport.y,width,height);
  paintArea();
  if (typing) fitWriting();
}
$("#toggleFit").onclick=()=>{
  if (gesture || !ready) return;
  fitLong=!fitLong;
  layout();
};
longRange.oninput=()=>{
  longOffset=longRange.valueAsNumber;
  layout();
};
picker.addEventListener("wheel",e=>{
  if (!ready || !inspectLong() || typing || gesture || submitting || fitLong) return;
  e.preventDefault();
  longOffset+=e.deltaY*(e.deltaMode===1 ? 32 : e.deltaMode===2 ? innerHeight*.8 : 1);
  layout();
},{passive:false});
function toScreen(r) {
  return {x:viewport.x+r.x*viewport.sx,y:viewport.y+r.y*viewport.sy,w:r.w*viewport.sx,h:r.h*viewport.sy};
}
function point(e,inside=false) {
  const limit=inside ? area : {x:0,y:0,w:state.width,h:state.height};
  return {
    x:clamp(Math.round((e.clientX-viewport.x)/viewport.sx),limit.x,limit.x+limit.w),
    y:clamp(Math.round((e.clientY-viewport.y)/viewport.sy),limit.y,limit.y+limit.h)
  };
}
function contains(r,p) {
  return r && p.x>=r.x && p.y>=r.y && p.x<=r.x+r.w && p.y<=r.y+r.h;
}

// The desktop and window stack were frozen together. Hit-test in the same
// pixel space as the bitmap, with exclusive right and bottom edges.
function hasPixel(r,x,y) {
  return x>=r.x && x<r.x+r.w && y>=r.y && y<r.y+r.h;
}
function windowAt(p) {
  if (!p || !state.windows) return null;
  return state.windows.find(r=>hasPixel(r,p.x,p.y) &&
    (!state.scrollPick || (r.w>=64 && r.h>=96))) || null;
}
function previewWindow(disabled,screenChanged=false) {
  if (!ready || area || gesture || submitting || !state.windows) return;
  const next=disabled ? null : windowAt(hoverPoint);
  if (next===hoverWindow && !screenChanged) return;
  hoverWindow=next;
  paintArea();
}

// Use the full display to choose the screen containing most of the selection.
function controlBounds() {
  if (!cursorScreen) return {x:0,y:0,w:innerWidth,h:innerHeight};
  let screen=cursorScreen,best=0;
  if (area) {
    for (const s of state.screens) {
      const b=s.bounds;
      const w=Math.min(area.x+area.w,b.x+b.w)-Math.max(area.x,b.x);
      const h=Math.min(area.y+area.h,b.y+b.h)-Math.max(area.y,b.y);
      if (w>0 && h>0 && w*h>best) {
        best=w*h;
        screen=s;
      }
    }
  }
  // The taskbar may cover the picker, including on a secondary display.
  // Only constrain the controls. Selection and export keep the full bitmap.
  return toScreen(screen.workArea);
}
function positionMessage(el,screen) {
  place(el,screen.x+screen.w/2,screen.y+24);
  el.style.maxWidth=Math.max(0,screen.w-24)+"px";
}
function trackScreen(e) {
  if (!ready || (!cursorScreen && !state.windows)) return;
  const x=e.clientX/viewport.sx,y=e.clientY/viewport.sy;
  const next=state.screens?.find(s=>hasPixel(s.bounds,x,y));
  const changed=next && next!==cursorScreen;
  if (changed) {
    cursorScreen=next;
    if (!hint.hidden) positionMessage(hint,controlBounds());
  }
  if (state.windows && !gesture && !area) {
    hoverPoint={x,y};
    previewWindow(e.altKey,changed);
  }
}
function positionToolbar(r,screen=controlBounds()) {
  const right=screen.x+screen.w,bottom=screen.y+screen.h;
  toolbar.style.maxWidth=palette.style.maxWidth=Math.max(0,screen.w-16)+"px";
  const w=toolbar.offsetWidth,h=toolbar.offsetHeight;
  const extra=palette.hidden ? 0 : palette.offsetHeight+6;
  const below=bottom-r.y-r.h;
  const above=below<h+extra+18 && r.y-screen.y>h+extra+18;
  let x=manualPosition?.x ?? r.x+r.w-w;
  let y=manualPosition?.y ?? (above ? r.y-h-10 : r.y+r.h+10);
  if (inspectLong() && !manualPosition) {
    x=(innerWidth-w)/2;
    y=innerHeight-h-20;
  } else if (!manualPosition && !above && below<h+extra+18) {
    x=r.x+(r.w-w)/2;
    y=bottom-h-20;
  }
  x=clamp(x,screen.x+8,right-w-8);
  y=clamp(y,screen.y+8,bottom-h-8);
  place(toolbar,x,y);
  palette.classList.toggle("above",y+h+extra+9>bottom || (above && y>=screen.y+extra+8));
  palette.style.left=Math.min(0,right-8-x-palette.offsetWidth)+"px";
  // Near the bottom edge the toolbar and size label share the same row.
  if (above && !manualPosition && !caption.hidden) {
    const cw=caption.offsetWidth,ch=caption.offsetHeight;
    const lastX=x-cw-6,beside=lastX>=screen.x+6;
    const cx=clamp(r.x,screen.x+6,beside ? lastX : right-cw-6);
    let cy=beside ? y+(h-ch)/2 : y-extra-ch-6;
    if (cy<screen.y+6) cy=r.y+8;
    const pixel=n=>Math.round(n*devicePixelRatio)/devicePixelRatio;
    caption.style.transform="translate3d("+pixel(cx)+"px,"+pixel(cy)+"px,0)";
  }
}

// Size the bands directly. At fractional DPI WebView2 can round a
// 1px layer before scaling it, letting the shade spill into the selection.
function paintShade(r) {
  const w=innerWidth,h=innerHeight;
  const x=clamp(r.x,0,w),y=clamp(r.y,0,h);
  const right=clamp(r.x+r.w,0,w),bottom=clamp(r.y+r.h,0,h);
  place(shades[0],0,0,w,y);
  place(shades[1],0,bottom,w,h-bottom);
  place(shades[2],0,y,x,bottom-y);
  place(shades[3],right,y,w-right,bottom-y);
}
function cancelPaint() {
  if (pendingPaint) cancelAnimationFrame(pendingPaint);
  pendingPaint=0;
}
function paintArea() {
  cancelPaint();
  const rect=area || hoverWindow;
  const visible=rect && rect.w>0 && rect.h>0;
  const chosen=!!(visible && area);
  configureCursor();
  picker.classList.toggle("moving",chosen && tool==="move");
  hint.hidden=!!area || (!isVideo() && !state.existing);
  frame.classList.toggle("preview",!!visible && !area);
  frame.hidden=caption.hidden=!visible;
  ink.canvas.hidden=!chosen;
  $("#longView").hidden=!chosen || !inspectLong();
  toolbar.hidden=!chosen || !!(gesture && ["create","resize","move"].includes(gesture.type));
  $("#object").hidden=true;
  const screen=controlBounds();
  if (!hint.hidden) positionMessage(hint,screen);
  if (!visible) {
    paintShade({x:0,y:0,w:0,h:0});
    return;
  }
  const r=toScreen(rect);
  paintShade(r);
  frame.style.transform="translate3d("+r.x+"px,"+r.y+"px,0)";
  if (gesture?.type!=="move") {
    frame.style.width=r.w+"px";
    frame.style.height=r.h+"px";
  }
  if (chosen && (!gesture || ink.entries.length)) ink.canvas.style.clipPath="inset(" + [
    area.y*viewport.sy,(state.width-area.x-area.w)*viewport.sx,
    (state.height-area.y-area.h)*viewport.sy,area.x*viewport.sx
  ].map(v=>v+"px").join(" ")+")";
  const label=rect.w+" × "+rect.h;
  if (caption.textContent!==label) caption.textContent=label;
  if (inspectLong()) {
    caption.hidden=true;
    $("#longSize").textContent="长图  "+caption.textContent;
  }
  const labelX="clamp("+(screen.x+6)+"px, "+r.x+"px, calc("+(screen.x+screen.w-8)+"px - 100%))";
  const labelY=r.y-screen.y>=36 ? r.y-32 : Math.max(screen.y,r.y)+8;
  caption.style.transform="translate3d("+labelX+","+Math.min(screen.y+screen.h-28,labelY)+"px,0)";
  if (!toolbar.hidden) positionToolbar(r,screen);
  if (selected>=0 && ink.entries[selected] && !gesture && !typing) {
    const b=toScreen(boundsOf(ink.entries[selected]));
    place($("#object"),b.x-5,b.y-5,b.w+10,b.h+10);
    $("#object").hidden=false;
  }
}

function updateHistoryButtons() {
  $("#undo").disabled=!ink.undoStack.length;
  $("#redo").disabled=!ink.redoStack.length;
}

function renderControls() {
  updateHistoryButtons();
  $("#remove").hidden=selected<0;
  $("#drawing").hidden=!!areaOnly();
  $("#scrollStart").hidden=!!(areaOnly() || state.existing || state.long);
  $("#dimensions").hidden=!isVideo();
  if (isVideo() && area) {
    $("#width").value=area.w;
    $("#height").value=area.h;
  }
  for (const [attr,value] of [["tool",tool],["mask",mask],["weight",String(weight)],["color",color]]) {
    $$("[data-"+attr+"]").forEach(b=>b.setAttribute("aria-pressed",b.dataset[attr]===value));
  }
  palette.hidden=tool==="move" || !!areaOnly();
  $("#mosaicModes").hidden=tool!=="mosaic";
  $("#swatches").hidden=tool==="mosaic";
  $("#toolHint").textContent=hints[tool] || "";
  paintArea();
  // Prepare the pixelated source on tool/weight selection, before pen-down.
  if (tool==="mosaic" && ready && area && !areaOnly()) ink.mosaicPattern(mosaicBlock());
}

function changeTool(next) {
  if (areaOnly() && next!=="move") return;
  selected=-1;
  if (next==="highlighter" && tool!=="highlighter") color=colors[2];
  if (next!=="highlighter" && tool==="highlighter" && color===colors[2]) color=colors[0];
  tool=next;
  renderControls();
}

function selectAll() {
  if (!ready) return;
  hoverWindow=null;
  area=cursorScreen ? {...cursorScreen.bounds} : {x:0,y:0,w:state.width,h:state.height};
  if (isVideo()) {
    area.w-=area.w%2;
    area.h-=area.h%2;
  }
  manualPosition=null;
  changeTool("move");
}

function beginSelection(next) {
  ready=submitting=false;
  longOffset=0;
  fitLong=false;
  longRange.hidden=$("#longView").hidden=true;
  gesture=area=typing=manualPosition=null;
  hoverPoint=next.cursor;
  hoverWindow=next.full ? null : windowAt(hoverPoint);
  cursorScreen=next.screens?.find(s=>hoverPoint && hasPixel(s.bounds,hoverPoint.x,hoverPoint.y)) || next.screens?.[0];
  viewport={x:0,y:0,sx:innerWidth/next.width,sy:innerHeight/next.height};
  tool="move";
  selected=-1;
  hint.hidden=true;
  $("#notice").hidden=$("#object").hidden=writing.hidden=toolbar.hidden=frame.hidden=caption.hidden=true;
  picker.classList.remove("moving");
  picker.classList.add("preparing");
  picker.classList.toggle("editor",!!(next.long || next.existing));
  if (isVideo() || next.existing) {
    $("#whole").textContent=next.existing ? "整张图" : "全屏";
    $("#help").textContent=next.existing ? "拖动裁剪图片，或选择整张图" : "拖动框选录制区域，调整后确认　Esc 取消";
  }
  frame.classList.toggle("video",isVideo());
  $("#confirm").classList.toggle("record",isVideo());
  $("#confirm").disabled=false;
  $("#confirm i").innerHTML=icon(isVideo() ? "video" : next.scrollPick ? "longShot" : "check");
  $("#confirm span").textContent=isVideo() ? (next.gif ? "录制 GIF" : "开始录制") : next.scrollPick ? "开始长截图" : next.existing ? "保存副本" : "";
  const confirmLabel=isVideo() ? (next.gif ? "确认范围并录制 GIF" : "确认范围并开始录制") : next.scrollPick ? "确认滚动区域" :
    next.existing ? (next.copy ? "保存副本并复制" : "保存副本") : (next.copy ? "完成，保存并复制" : "完成并保存");
  $("#confirm").title=confirmLabel+" (Enter)";
  $("#confirm").setAttribute("aria-label",confirmLabel);
  $('[data-action="save"]').hidden=!next.copy;
  $("#width").max=next.width;
  $("#height").max=next.height;
  const failed=()=>{
    if (state!==next) return;
    call("PickerReady",next.picker,false);
  };
  frozen.onload=async ()=>{
    try {await frozen.decode();} catch {failed();return;}
    if (state!==next) return;
    if (frozen.naturalWidth!==next.width || frozen.naturalHeight!==next.height) {
      failed();
      return;
    }
    ready=true;
    if (!areaOnly()) ink.reset(next.width,next.height);
    layout();
    if (next.full) selectAll();
    if (next.hint) notice(next.hint);
    picker.classList.remove("preparing");
    call("PickerReady",next.picker,true);
  };
  frozen.onerror=failed;
  frozen.src=mediaURL("selection")+"?id="+next.picker;
}

function closeSelection() {
  cancelPaint();
  if (gesture?.frame) cancelAnimationFrame(gesture.frame);
  clearCursor();
  ready=false;
  gesture=typing=area=null;
  hoverWindow=hoverPoint=null;
  frozen.onload=frozen.onerror=null;
  frozen.removeAttribute("src");
  writing.value="";
  writing.hidden=true;
  ink.reset(0,0);
}

function mosaicBlock() {
  return Math.max(3,Math.round([8,15,26][weight]/viewport.sx));
}

function createMark(p,kind=tool) {
  const scale=1/viewport.sx;
  const a={...p,kind,color,line:Math.max(1,[2,4,7][weight]*scale),font:[17,24,34][weight]*scale};
  if (kind==="number") a.value=ink.entries.reduce((n,m)=>m.kind==="number" ? Math.max(n,m.value) : n,0)+1;
  if (kind==="highlighter") a.line=[10,18,28][weight]*scale;
  if (kind==="mosaic") {
    a.block=mosaicBlock();
    a.line=a.block*3;
  }
  if (kind==="pen" || kind==="highlighter" || (kind==="mosaic" && mask==="brush")) a.points=[p];
  else a.end=p;
  return a;
}

// The cursor is a clipped overlay inside the selection, never part of the
// exported canvas. Compute its size from the same mark as the drawing tool.
function configureCursor() {
  const kind=ready && area && !areaOnly() && !typing && !submitting ? tool : "";
  const tip=kind==="mosaic" && mask==="area" ? "mask" : kind;
  if (toolCursor.dataset.kind!==tip) {
    toolCursor.dataset.kind=tip;
    toolCursor.textContent="";
  }
  if (roundTips.has(tip)) {
    const mark=createMark({x:0,y:0});
    const diameter=mark.points ? mark.line : boundsOf(mark).w;
    toolCursor.style.width=diameter*viewport.sx+"px";
    toolCursor.style.height=diameter*viewport.sy+"px";
    toolCursor.style.setProperty("--ink",mark.color);
    if (tip==="number") {
      const label=numberLabel(mark);
      toolCursor.textContent=mark.value;
      toolCursor.style.color=label.color;
      toolCursor.style.setProperty("--number-size",label.size*viewport.sx+"px");
    }
  }
  moveCursor();
}

function clearCursor() {
  cursorPoint=null;
  toolCursor.hidden=true;
  picker.style.cursor="";
}

function moveCursor(e) {
  if (e) {
    cursorPoint=e.target===picker && e.pointerType!=="touch" ? {clientX:e.clientX,clientY:e.clientY} : null;
  }
  const drawing=gesture?.type==="draw";
  const kind=toolCursor.dataset.kind;
  const inside=ready && area && cursorPoint && !typing && !submitting && (!gesture || drawing) &&
    hasPixel(toScreen(area),cursorPoint.clientX,cursorPoint.clientY);
  const round=inside && roundTips.has(kind);
  const box=drawing && kind==="mask";
  const cursor=round ? "none" : inside && kind==="text" ? "text" : "";
  if (picker.style.cursor!==cursor) picker.style.cursor=cursor;
  const hidden=!round && !box;
  if (toolCursor.hidden!==hidden) toolCursor.hidden=hidden;
  if (hidden) return;
  const p=box ? boundsOf(gesture.mark) : point(cursorPoint,true);
  if (box) {
    toolCursor.style.width=p.w*viewport.sx+"px";
    toolCursor.style.height=p.h*viewport.sy+"px";
  }
  toolCursor.classList.toggle("drawing",drawing);
  const x=(p.x-area.x)*viewport.sx,y=(p.y-area.y)*viewport.sy;
  toolCursor.style.transform="translate3d("+x+"px,"+y+"px,0)"+(box ? "" : " translate(-50%,-50%)");
}

function fitWriting() {
  const a=typing.draft;
  const left=viewport.x+a.x*viewport.sx,top=viewport.y+a.y*viewport.sy;
  const r=toScreen(area);
  const font=a.font*viewport.sx;
  place(writing,left,top);
  writing.style.font="600 "+font+"px/1.35 "+fontFamily;
  writing.style.color=a.color;
  writing.style.width="1px";
  writing.style.height="1px";
  writing.style.width=Math.min(r.x+r.w-left,Math.max(105,writing.scrollWidth+font+4))+"px";
  writing.style.height=Math.min(r.y+r.h-top,Math.ceil(writing.scrollHeight+2))+"px";
}

function beginText(p,index=-1) {
  clearCursor();
  const draft=index<0 ? createMark(p,"text") : {...ink.entries[index]};
  if (index<0) {
    draft.x=Math.max(area.x,Math.min(draft.x,area.x+area.w-4*draft.font));
    draft.y=Math.max(area.y,Math.min(draft.y,area.y+area.h-1.4*draft.font));
  }
  typing={draft,index};
  if (index>=0) ink.draw(ink.entries.filter((_,i)=>i!==index));
  writing.hidden=false;
  writing.value=draft.value || "";
  fitWriting();
  writing.focus({preventScroll:true});
  writing.select();
}
function endText(apply) {
  if (!typing) return;
  const {draft,index}=typing;
  typing=null;
  draft.value=writing.value.trimEnd();
  writing.hidden=true;
  writing.value="";
  if (apply && draft.value) {
    ink.commit(index<0 ? [...ink.entries,draft] : ink.entries.with(index,draft));
  } else ink.draw();
  renderControls();
}
writing.oninput=fitWriting;
writing.onblur=()=>endText(true);

function changeArea(type,edge,p) {
  const orig=gesture.area,start=gesture.start;
  if (type==="move") {
    return {...orig,x:clamp(orig.x+p.x-start.x,0,state.width-orig.w),
      y:clamp(orig.y+p.y-start.y,0,state.height-orig.h)};
  }
  let x=start.x,y=start.y,x2=p.x,y2=p.y;
  if (type==="resize") {
    x=edge.includes("w") ? p.x : orig.x;
    x2=edge.includes("e") ? p.x : orig.x+orig.w;
    y=edge.includes("n") ? p.y : orig.y;
    y2=edge.includes("s") ? p.y : orig.y+orig.h;
  }
  const step=isVideo() ? 2 : 1;
  return {x:Math.min(x,x2),y:Math.min(y,y2),w:Math.floor(Math.abs(x2-x)/step)*step,h:Math.floor(Math.abs(y2-y)/step)*step};
}

function extendMark(a,p,straight) {
  if (a.points) {
    const prev=a.points.at(-1);
    if (prev.x!==p.x || prev.y!==p.y) a.points.push(p);
  } else {
    a.end=p;
    if (straight && a.kind==="arrow") {
      if (Math.abs(a.x-p.x)>Math.abs(a.y-p.y)) a.end={x:p.x,y:a.y};
      else a.end={x:a.x,y:p.y};
    }
  }
}

function beginDraft(mark) {
  const r={...area};
  if (inspectLong()) {
    r.y=Math.max(area.y,Math.floor(-viewport.y/viewport.sy));
    r.h=Math.min(area.y+area.h,Math.ceil((innerHeight-viewport.y)/viewport.sy))-r.y;
  }
  ink.beginDraft(mark,r,viewport.sx,viewport.sy);
}

function sampleMark(mark,e) {
  // Preserve bends between screen refreshes, including high-rate mouse and
  // pen samples that WebView2 delivered in one pointer event.
  if (mark.points && e.getCoalescedEvents) {
    for (const sample of e.getCoalescedEvents()) extendMark(mark,point(sample,true));
  }
  extendMark(mark,point(e,true),e.shiftKey);
}

function paintDraft() {
  const g=gesture;
  if (g?.type!=="draw") return;
  g.frame=0;
  ink.drawDraft(g.mark);
}

function updateDrag(e,immediate=false) {
  const g=gesture;
  if (!g || g.id!==e.pointerId) return;
  if (g.type==="snap") {
    // Tolerate a little hand movement without shifting the selected window.
    if (!e.altKey && Math.hypot(e.clientX-g.x,e.clientY-g.y)<4) return;
    g.type="create";
    hoverWindow=null;
  }
  if (g.type==="toolbar") {
    manualPosition={x:e.clientX-g.dx,y:e.clientY-g.dy};
    positionToolbar(toScreen(area));
  } else if (g.type==="draw") {
    if (immediate) {
      beginDraft(g.mark);
    } else {
      sampleMark(g.mark,e);
      if (!g.frame) g.frame=requestAnimationFrame(paintDraft);
    }
  } else if (g.type==="object") {
    const p=point(e,true);
    g.mark=shifted(ink.entries[g.index],p.x-g.start.x,p.y-g.start.y);
    ink.draw(ink.entries.with(g.index,g.mark));
  } else {
    area=changeArea(g.type,g.edge,point(e));
    if (immediate) paintArea();
    else if (!pendingPaint) pendingPaint=requestAnimationFrame(paintArea);
  }
}

picker.onpointerdown=e=>{
  if (submitting || gesture || !e.isPrimary) return;
  if (e.target!==picker) clearCursor();
  trackScreen(e);
  if (e.button===2) {stop();return;}
  if (!ready || e.button!==0 || e.target===writing || e.target.closest("#hint,#longView,#longRange")) return;
  if (e.target.closest("#toolbar") && e.target.id!=="grip") return;
  e.preventDefault();
  if (typing) {endText(true);return;}
  document.activeElement?.blur();
  const start=point(e);
  const edge=e.target.dataset.edge;
  const g={start,area,id:e.pointerId};
  if (e.target.id==="grip") {
    gesture={...g,type:"toolbar",dx:e.clientX-toolbar.offsetLeft,dy:e.clientY-toolbar.offsetTop};
  } else if (edge) {
    selected=-1;
    gesture={...g,type:"resize",edge};
  } else if (!area && hoverWindow) {
    gesture={...g,type:"snap",target:hoverWindow,x:e.clientX,y:e.clientY};
  } else if (!contains(area,start)) {
    selected=-1;
    gesture={...g,type:"create"};
    manualPosition=null;
  } else if (tool==="move") {
    selected=areaOnly() ? -1 : ink.hit(start,5/viewport.sx);
    gesture=selected>=0 ? {...g,type:"object",index:selected} : {...g,type:"move"};
  } else if (tool==="text") {
    beginText(start);
    return;
  } else if (tool==="number") {
    // Leave the new number visible until the pointer moves again.
    clearCursor();
    ink.commit([...ink.entries,createMark(start)]);
    renderControls();
    return;
  } else {
    gesture={...g,type:"draw",mark:createMark(start)};
  }
  picker.setPointerCapture(e.pointerId);
  updateDrag(e,true);
  moveCursor(e);
};

picker.onpointermove=e=>{
  trackScreen(e);
  updateDrag(e);
  moveCursor(e);
};
picker.onpointerleave=clearCursor;
window.addEventListener("blur",clearCursor);
picker.onpointerup=e=>{
  if (!gesture || gesture.id!==e.pointerId) return;
  // Commit the release coordinates even if the next animation frame is pending.
  const g=gesture;
  if (g.type==="draw") {
    if (g.frame) cancelAnimationFrame(g.frame);
    const a=g.mark;
    sampleMark(a,e);
    gesture=null;
    if (a.points || Math.abs(a.x-a.end.x)>1 || Math.abs(a.y-a.end.y)>1) ink.finishDraft(a);
    else ink.finishDraft();
    updateHistoryButtons();
    moveCursor(e);
    return;
  }
  updateDrag(e);
  gesture=null;
  if (g.type==="snap") {
    area={...g.target};
    hoverWindow=manualPosition=null;
    selected=-1;
  } else if (g.type==="object") {
    const old=ink.entries[g.index];
    if (old.x!==g.mark.x || old.y!==g.mark.y) ink.commit(ink.entries.with(g.index,g.mark));
    else if (e.detail>=2 && old.kind==="text") beginText(g.start,g.index);
  } else if (g.type!=="toolbar") {
    const min=isVideo() ? 64 : 2;
    if (!area || area.w<min || area.h<min) {
      area=g.area;
      notice(isVideo() ? "录制区域至少需要 64 × 64 像素" : "请按住鼠标拖动框选");
    }
  }
  renderControls();
  moveCursor(e);
};
function cancelGesture() {
  if (!gesture) return;
  area=gesture.area;
  if (gesture.frame) cancelAnimationFrame(gesture.frame);
  if (gesture.type==="draw") ink.finishDraft();
  else ink.draw();
  gesture=null;
  renderControls();
}
picker.onpointercancel=()=>{clearCursor();cancelGesture();};
picker.ondblclick=e=>{
  if (!area || e.target.closest("#toolbar,#hint,#longView,#longRange,textarea") || tool!=="move" || typing) return;
  if (selected>=0 && ink.entries[selected].kind==="text") beginText(point(e),selected);
  else if (selected<0 && contains(area,point(e))) submit(confirmAction());
};

function resizeArea() {
  if (!area || !isVideo()) return;
  // Keep the controls under the pointer when a field loses focus because
  // the user clicked the other dimension or the record button.
  manualPosition={x:toolbar.offsetLeft,y:toolbar.offsetTop};
  const read=(id,old,max)=> {
    const n=$(id).valueAsNumber;
    return Number.isFinite(n) ? Math.floor(clamp(n,64,max)/2)*2 : old;
  };
  area.w=read("#width",area.w,state.width);
  area.h=read("#height",area.h,state.height);
  area.x=Math.min(area.x,state.width-area.w);
  area.y=Math.min(area.y,state.height-area.h);
  renderControls();
}
$("#width").onchange=$("#height").onchange=resizeArea;

function historyStep(redo) {
  if (gesture || submitting) return;
  selected=-1;
  ink.history(redo);
  renderControls();
}
function removeObject() {
  if (selected<0) return;
  ink.commit(ink.entries.filter((_,i)=>i!==selected));
  selected=-1;
  renderControls();
}
async function submit(action) {
  if (!ready || !area || gesture || submitting) return;
  endText(true);
  if (action==="scroll") {
    if (state.long || state.existing || isVideo()) return;
    if (ink.entries.length) {notice("请先撤销标注，长图拼接后可重新标注");return;}
  }
  if (isVideo()) resizeArea();
  submitting=true;
  clearCursor();
  $("#confirm").disabled=true;
  const id=state.picker;
  try {
    const overlay=areaOnly() || action==="scroll" ? "" : ink.export(area);
    await call("Submit",{picker:id,action,...area,ink:overlay});
  } catch(error) {
    if (id!==state.picker) return;
    notice(error.message || String(error));
    submitting=false;
    $("#confirm").disabled=false;
  }
}

const names=["红色","橙色","黄色","绿色","蓝色","紫色","白色","黑色"];
colors.forEach((value,i)=>{
  const b=document.createElement("button");
  b.title=names[i];
  b.dataset.color=value;
  b.style.setProperty("--paint",value);
  $("#swatches").append(b);
});
$$("button[title]").forEach(b=>b.setAttribute("aria-label",b.title));
$$("[data-tool]").forEach(b=>b.onclick=()=>changeTool(b.dataset.tool));
$$("[data-weight]").forEach(b=>b.onclick=()=>{weight=Number(b.dataset.weight);renderControls();});
$$("[data-color]").forEach(b=>b.onclick=()=>{color=b.dataset.color;renderControls();});
$$("[data-mask]").forEach(b=>b.onclick=()=>{mask=b.dataset.mask;renderControls();});
$("#undo").onclick=()=>historyStep(false);
$("#redo").onclick=()=>historyStep(true);
$("#remove").onclick=removeObject;
$("#whole").onclick=selectAll;
$("#confirm").onclick=()=>submit(confirmAction());
$("#scrollStart").onclick=()=>submit("scroll");
$$("[data-action]").forEach(b=>b.onclick=()=>{
  const a=b.dataset.action;
  if (a==="cancel") stop();
  else if (a==="reset") {
    area=manualPosition=hoverWindow=hoverPoint=null;
    changeTool("move");
  } else submit(a);
});
window.addEventListener("resize",layout);
document.addEventListener("keyup",e=>{
  if (e.key==="Alt") previewWindow(false);
});

document.addEventListener("keydown", e=>{
  if (e.isComposing) return;
  if (e.key==="Alt") previewWindow(true);
  if (e.key==="Escape" && state.stage!=="recording") {
    e.preventDefault();
    if (typing) endText(false);
    else if (gesture) cancelGesture();
    else stop();
    return;
  }
  if (!ready || submitting || gesture || e.altKey) return;
  const key=e.key.toLowerCase();
  if (typing) {
    if (key==="enter" && !e.shiftKey) {e.preventDefault();endText(true);}
    return;
  }
  if (e.target.tagName==="INPUT" && e.target!==longRange) {
    if (key==="enter") {e.preventDefault();e.target.blur();}
    return;
  }
  if (e.ctrlKey && key==="a") {e.preventDefault();selectAll();return;}
  if (!area) return;
  if (key==="enter") {
    e.preventDefault();
    submit(confirmAction());
    return;
  }
  const delta={arrowup:[0,-1],arrowdown:[0,1],arrowleft:[-1,0],arrowright:[1,0]}[key];
  if (delta) {
    e.preventDefault();
    const n=e.shiftKey?10:1;
    area.x=clamp(area.x+delta[0]*n,0,state.width-area.w);
    area.y=clamp(area.y+delta[1]*n,0,state.height-area.h);
    paintArea();
    return;
  }
  if (areaOnly()) return;
  if (e.ctrlKey) {
    if (!["c","s","z","y"].includes(key)) return;
    e.preventDefault();
    if (key==="c" || key==="s") submit(key==="c"?"copy":"save");
    else historyStep(key==="y" || e.shiftKey);
  } else if (key==="l") submit("scroll");
  else if (key==="delete" || key==="backspace") removeObject();
  else if (keys[key]) changeTool(keys[key]);
});

// The same auxiliary window becomes a small movable bar while recording.
function update(next) {
  if (state.stage==="select") closeSelection();
  state=next;
  picker.hidden=next.stage!=="select";
  $("#scrollBar").hidden=next.stage!=="scroll";
  bar.hidden=!picker.hidden || next.stage==="hidden" || next.stage==="scroll";
  if (next.stage==="scroll") {
    $("#scrollSize").textContent="长截图  "+next.width+" × "+next.height;
    $("#scrollHint").textContent=$("#scrollHint").title=next.hint;
    $("#scrollBar").classList.toggle("warning",next.warning);
    $("#scrollAuto").textContent=next.autoScroll ? "暂停滚动" : "自动滚动";
    $("#scrollAuto").setAttribute("aria-pressed",!!next.autoScroll);
    $("#scrollAuto").title=next.autoScroll ? "暂停自动滚动，仍可手动滚动" : "向蓝框中心的窗口逐步向下滚动";
    $("#scrollAuto").disabled=!!next.scrollFull;
    $("#scrollFinish").disabled=false;
    $("#scrollFinish").title="完成并编辑"+(next.stopKey ? " ("+next.stopKey+")" : "");
    return;
  }
  if (!picker.hidden) {beginSelection(next);return;}
  if (bar.hidden) return;
  const paused=next.paused;
  const record=next.stage==="recording";
  bar.classList.toggle("paused",paused);
  bar.classList.toggle("count",!record);
  bar.classList.toggle("gif",!!next.gif);
  $("#pause").hidden=!record;
  $("#stop").disabled=false;
  $("#stop").innerHTML=icon(record ? "stop" : "close");
  const label=record ? "停止并保存"+(next.stopKey?" ("+next.stopKey+")":""):"取消";
  $("#stop").title=label;
  $("#stop").setAttribute("aria-label",label);
  if (record) {
    $("#pause").innerHTML=icon(paused?"play":"pause");
    const pause=(paused?"继续":"暂停")+(next.pauseKey?" ("+next.pauseKey+")":"");
    $("#pause").title=pause;
    $("#pause").setAttribute("aria-label",pause);
    const s=next.seconds;
    $("#status").textContent=(next.gif?"GIF  ":"")+[Math.floor(s/3600),Math.floor(s/60)%60,s%60].map(v=>String(v).padStart(2,"0")).join(":");
  } else {
    $("#status").textContent=next.stage==="starting" ? (next.gif ? "正在准备 GIF…" : "正在准备录屏…") :
      next.seconds+(next.kind==="shot" ? " 秒后截图" : next.gif ? " 秒后录制 GIF" : " 秒后开始录屏");
  }
}
function stop() {
  if (state.stage==="recording") {
    $("#status").textContent="保存中…";
    $("#stop").disabled=true;
  }
  call("Stop");
}
$("#stop").onclick=stop;
$("#pause").onclick=()=>call("Pause");
$("#scrollAuto").onclick=()=>call("ToggleScroll");
$("#scrollFinish").onclick=()=>{
  $("#scrollAuto").disabled=true;
  $("#scrollFinish").disabled=true;
  $("#scrollHint").textContent="正在准备长图…";
  call("FinishScroll");
};
$("#scrollCancel").onclick=stop;
mygo.on("tools",update);
call("ToolsReady");
