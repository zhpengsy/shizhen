"use strict";

// Coordinates and line weights are always in source pixels. Only the DOM
// controls use CSS pixels. Undo retains commands, not full-size bitmaps.
const fontFamily = '"Segoe UI", "Microsoft YaHei UI", sans-serif';
const highlightOpacity=.41;

function numberLabel(a) {
  return {
    size:a.font*(a.value>99 ? .62 : .9),
    color:["#ffffff","#ffce32","#51e7bc"].includes(a.color) ? "#172039" : "#ffffff"
  };
}

function boundsOf(a) {
  if (a.kind === "text") return {x:a.x,y:a.y,w:a.tw,h:a.th};
  if (a.kind === "number") {
    const r = a.font * .76;
    return {x:a.x-r, y:a.y-r, w:2*r,h:2*r};
  }
  if (a.points) {
    let minX=a.x, minY=a.y, maxX=a.x, maxY=a.y;
    for (const p of a.points) {
      minX=Math.min(minX,p.x);
      minY=Math.min(minY,p.y);
      maxX=Math.max(maxX,p.x);
      maxY=Math.max(maxY,p.y);
    }
    return {x:minX,y:minY,w:maxX-minX,h:maxY-minY};
  }
  return {x:Math.min(a.x,a.end.x),y:Math.min(a.y,a.end.y),w:Math.abs(a.end.x-a.x),h:Math.abs(a.end.y-a.y)};
}

function shifted(a,dx,dy) {
  const translate = p => ({x:p.x+dx,y:p.y+dy});
  const next = {...a,...translate(a)};
  if (a.end) next.end = translate(a.end);
  if (a.points) next.points = a.points.map(translate);
  return next;
}

function distanceToSegment(p, a, b) {
  const dx=b.x-a.x,dy=b.y-a.y;
  const t = Math.max(0,Math.min(1,((p.x-a.x)*dx+(p.y-a.y)*dy)/(dx*dx+dy*dy || 1)));
  return Math.hypot(p.x-a.x-t*dx,p.y-a.y-t*dy);
}

function touches(a,p,tolerance) {
  const b = boundsOf(a);
  const d = tolerance+a.line/2;
  if (p.x<b.x-d || p.x>b.x+b.w+d || p.y<b.y-d || p.y>b.y+b.h+d) return false;
  if (a.points) return a.points.some((v,i) => distanceToSegment(p,a.points[i-1] || v,v) <= d);
  if (a.kind === "arrow") return distanceToSegment(p,a,a.end) < 2*d;
  if (a.kind === "box") return Math.min(p.x-b.x,b.x+b.w-p.x,p.y-b.y,b.y+b.h-p.y) <= d;
  if (a.kind === "ellipse") {
    const ratio=Math.hypot((p.x-b.x)*2/b.w-1,(p.y-b.y)*2/b.h-1);
    return Math.abs(ratio-1)*Math.min(b.w,b.h)/2 <= d;
  }
  return true;
}

class Markup {
  constructor(canvas,source,draft) {
    this.canvas=canvas;
    this.ctx=canvas.getContext("2d");
    this.draft=draft;
    this.preview=draft.getContext("2d");
    this.source=source;
    this.pixels=new Map();
    this.reset(0,0);
  }
  reset(w,h) {
    this.draft.hidden=true;
    this.draft.width=this.draft.height=0;
    this.canvas.width=w;
    this.canvas.height=h;
    this.entries=[];
    this.undoStack=[];
    this.redoStack=[];
    this.pixels.clear();
  }
  hit(p,tolerance) {
    return this.entries.findLastIndex(a => touches(a,p,tolerance));
  }
  remember(next) {
    this.undoStack.push(this.entries);
    if (this.undoStack.length>100) this.undoStack.shift();
    this.redoStack=[];
    this.entries=next;
  }
  commit(next) {
    this.remember(next);
    this.draw();
  }
  // Keep the committed canvas untouched while dragging. Limit the temporary
  // surface to the visible selection even for a 30,000-pixel scrolling shot.
  beginDraft(a,r,sx,sy) {
    const el=this.draft,c=this.preview;
    const w=Math.min(r.w,Math.max(1,Math.ceil(r.w*sx*devicePixelRatio)));
    const h=Math.min(r.h,Math.max(1,Math.ceil(r.h*sy*devicePixelRatio)));
    if (el.width!==w) el.width=w;
    if (el.height!==h) el.height=h;
    el.style.left=r.x*sx+"px";
    el.style.top=r.y*sy+"px";
    el.style.width=r.w*sx+"px";
    el.style.height=r.h*sy+"px";
    // Composite the entire highlighter stroke once. Overlapping segments
    // within one stroke must never build up additional opacity.
    el.style.opacity=a.kind==="highlighter" ? highlightOpacity : 1;
    c.resetTransform();
    c.clearRect(0,0,w,h);
    c.setTransform(w/r.w,0,0,h/r.h,-r.x*w/r.w,-r.y*h/r.h);
    this.painted=0;
    el.hidden=false;
    if (a.points) this.drawDraft(a);
  }
  drawDraft(a) {
    if (a.points) {
      if (a.points.length===this.painted) return;
      this.paint(a,this.preview,Math.max(0,this.painted-1));
      this.painted=a.points.length;
    } else {
      const c=this.preview;
      c.save();
      c.resetTransform();
      c.clearRect(0,0,this.draft.width,this.draft.height);
      c.restore();
      this.paint(a,c);
    }
  }
  finishDraft(a) {
    this.draft.hidden=true;
    if (!a) return;
    // Rasterize just the new mark in source pixels, exactly as undo/redo do.
    this.remember([...this.entries,a]);
    this.paint(a);
  }
  history(redo) {
    const [from,to] = redo ? [this.redoStack,this.undoStack] : [this.undoStack,this.redoStack];
    if (!from.length) return;
    to.push(this.entries);
    this.entries=from.pop();
    this.draw();
  }
  draw(entries=this.entries) {
    this.ctx.clearRect(0,0,this.canvas.width,this.canvas.height);
    for (const mark of entries) this.paint(mark);
  }
  paint(a,c=this.ctx,from=0) {
    c.save();
    c.lineCap=c.lineJoin="round";
    c.strokeStyle=c.fillStyle=a.color;
    c.lineWidth=a.line;
    c.beginPath();
    switch (a.kind) {
      case "box":
        c.strokeRect(a.x,a.y,a.end.x-a.x,a.end.y-a.y);
        break;
      case "ellipse": {
        const r=boundsOf(a);
        c.ellipse(r.x+r.w/2,r.y+r.h/2,r.w/2,r.h/2,0,0,2*Math.PI);
        c.stroke();
        break;
      }
      case "arrow": {
        const dx=a.end.x-a.x,dy=a.end.y-a.y;
        const len=Math.hypot(dx,dy);
        const head=Math.min(len*.48,Math.max(a.line*4.5,a.font*.7));
        const half=Math.min(a.line*.62,head/4);
        c.translate(a.x,a.y);
        c.rotate(Math.atan2(dy,dx));
        c.moveTo(0,-half*.42);
        c.lineTo(len-head*.82,-half);
        c.lineTo(len-head,-head*.43);
        c.lineTo(len,0);
        c.lineTo(len-head,head*.43);
        c.lineTo(len-head*.82,half);
        c.lineTo(0,half*.42);
        c.closePath();
        c.fill();
        break;
      }
      case "mosaic":
      case "highlighter":
      case "pen": {
        if (a.kind==="mosaic") {
          c.imageSmoothingEnabled=false;
          c.strokeStyle=c.fillStyle=this.mosaicPattern(a.block);
          if (!a.points) {
            c.fillRect(a.x,a.y,a.end.x-a.x,a.end.y-a.y);
            break;
          }
        }
        if (a.kind==="highlighter" && c===this.ctx) c.globalAlpha=highlightOpacity;
        const first=a.points[from];
        if (a.points.length===1) {
          c.arc(first.x,first.y,a.line/2,0,2*Math.PI);
          c.fill();
        } else {
          c.moveTo(first.x,first.y);
          for (let i=from+1;i<a.points.length;i++) c.lineTo(a.points[i].x,a.points[i].y);
          c.stroke();
        }
        break;
      }
      case "number": {
        const label=numberLabel(a);
        c.arc(a.x,a.y,a.font*.76,0,2*Math.PI);
        c.fill();
        c.strokeStyle="#ffffff";
        c.lineWidth=a.font*.085;
        c.stroke();
        c.font="bold "+label.size+"px Segoe UI";
        c.fillStyle=label.color;
        c.textAlign="center";
        c.textBaseline="middle";
        c.fillText(String(a.value),a.x,a.y);
        break;
      }
      case "text": {
        c.font="600 "+a.font+"px "+fontFamily;
        c.textBaseline="middle";
        c.shadowColor="#0004";
        c.shadowBlur=a.font*.065;
        const lines=a.value.split("\n");
        a.th=lines.length*a.font*1.35;
        a.tw=0;
        lines.forEach((line,i)=>{
          a.tw=Math.max(a.tw,c.measureText(line).width);
          c.fillText(line,a.x,a.y+(i+.5)*a.font*1.35);
        });
        break;
      }
    }
    c.restore();
  }
  mosaicPattern(block) {
    const {width:w,height:h}=this.canvas;
    // A source-aligned pattern lets the same round stroke paint only the
    // affected pixels, without building a clip from hundreds of circles.
    if (!this.pixels.has(block)) {
      // WebView2 can read a GPU-backed pattern back on every stroke segment.
      // Keep only the small, reusable texture in CPU memory. The visible
      // drawing surfaces retain their default acceleration.
      const small=new OffscreenCanvas(Math.ceil(w/block),Math.ceil(h/block));
      const ctx=small.getContext("2d",{willReadFrequently:true});
      ctx.imageSmoothingQuality="high";
      ctx.drawImage(this.source,0,0,small.width,small.height);
      const pattern=this.ctx.createPattern(small,"no-repeat");
      pattern.setTransform(new DOMMatrix().scale(w/small.width,h/small.height));
      this.pixels.set(block,pattern);
    }
    return this.pixels.get(block);
  }
  export(rect) {
    if (!this.entries.length) return "";
    const out=document.createElement("canvas");
    out.width=rect.w;
    out.height=rect.h;
    out.getContext("2d").drawImage(this.canvas, -rect.x, -rect.y);
    const data=out.toDataURL("image/png");
    out.width=out.height=0;
    if (!data.startsWith("data:image/png;base64,")) throw new Error("选区过大，请缩小后重试");
    return data.slice(data.indexOf(",")+1);
  }
}
