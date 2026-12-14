"use strict";

const $ = selector => document.querySelector(selector);
const $$ = selector => document.querySelectorAll(selector);
const call = (name, ...args) => window.mygo.call("Studio." + name, ...args);
const mediaURL = name => "http://captures.localhost/" + encodeURIComponent(name);
const symbol = {
  longShot: '<rect x="5" y="2" width="14" height="20" rx="3"/><path d="M12 6v12m-3-3 3 3 3-3M9 9l3-3 3 3"/>',
  pen: '<path d="m16 4 1.3-1.3a2.4 2.4 0 0 1 3.4 0l.6.6a2.4 2.4 0 0 1 0 3.4L7.4 20.6l-5 1 1-5L16 4Zm-2 2 4 4M4 16l4 4"/>',
  box: '<rect x="3" y="4.5" width="18" height="15" rx="1.7"/>',
  ellipse: '<ellipse cx="12" cy="12" rx="9.5" ry="8"/>',
  arrow: '<path d="M3 21 20 4M9.5 5.5 20.5 3.5l-2 11" stroke-width="2.4"/>',
  highlighter: '<path d="m14 3-8 9 6 6 9-9M6 12l-2 4 4 4 4-2M2 21h6M11.5 6l6 6"/>',
  text: '<path d="M4 8V4h16v4m-8-4v16m-4 0h8" stroke-width="2.2"/>',
  mosaic: '<rect x="3" y="3" width="18" height="18" rx="2"/><path stroke="none" fill="currentColor" d="M3 3h6v6H3zm12 0h6v6h-6zM9 9h6v6H9zm-6 6h6v6H3zm12 0h6v6h-6z"/>',
  number: '<circle cx="12" cy="12" r="9.4"/><path d="m10 10 2.4-2.3V17M10 17h5"/>',
  undo: '<path d="M9 5 3 11l6 6M3 11h10q8 0 8 8"/>',
  redo: '<path d="m15 5 6 6-6 6m6-6h-10q-8 0-8 8"/>',
  save: '<path d="M12 3v12m-5-5 5 5 5-5M3 15v4a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-4"/>',
  trash: '<path d="M3 6h18M9 3h6M5 6l1 13q0 2 2 2h8q2 0 2-2l1-13M10 10v7m4-7v7"/>',
  camera: '<path d="m4 6.8 3.1-.1L9 4.1h6l1.9 2.6 3.1.1a2.1 2.1 0 0 1 2 2.1V18a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V8.9a2.1 2.1 0 0 1 2-2.1Z"/><circle cx="12" cy="13" r="3.9"/>',
  video: '<rect x="2" y="5" width="14" height="14" rx="3"/><path d="m16 10 5-3q1-.5 1 .5v9q0 1-1 .5l-5-3"/>',
  region: '<path d="M8 3H5a2 2 0 0 0-2 2v3m13-5h3a2 2 0 0 1 2 2v3M3 16v3a2 2 0 0 0 2 2h3m13-5v3a2 2 0 0 1-2 2h-3"/><rect x="7" y="7.5" width="10" height="9" rx="1.5"/>',
  timer: '<circle cx="12" cy="13.5" r="8.2"/><path d="M10 2h4m-2 11.5 3-3.6m3.2-2.8 1.6-1.8"/>',
  down: '<path d="m6 9 6 6 6-6"/>',
  right: '<path d="m9 6 6 6-6 6"/>',
  image: '<rect x="3" y="3" width="18" height="18" rx="3"/><circle cx="8.5" cy="8.5" r="1.55"/><path d="m3 17 4-4 4 4 5.8-6L21 15"/>',
  copy: '<rect x="8" y="8" width="13" height="13" rx="2.5"/><path d="M15.5 5v-.2A1.8 1.8 0 0 0 13.7 3H5.5A2.5 2.5 0 0 0 3 5.5v8.2a1.8 1.8 0 0 0 1.8 1.8H5"/>',
  folder: '<path d="M2 17.5v-12a2 2 0 0 1 2-2h5l2.5 3H19a2 2 0 0 1 2 2v1.6M2 18l2.5-7.5a1 1 0 0 1 1-.7h15.6a1 1 0 0 1 1 1.3l-2.5 7.4a2.3 2.3 0 0 1-2.2 1.6H4A2 2 0 0 1 2 18Z"/>',
  settings: '<path d="m9.5 4 .7-2h3.6l.7 2 2.1 1.1 2.2-.4 1.9 3.1-1.4 1.8v2.5l1.4 1.8-1.9 3.2-2.2-.4-2.1 1.2-.7 2.1h-3.6l-.7-2.1-2.1-1.2-2.2.4-1.9-3.2 1.4-1.8V9.6L3.3 7.8l1.9-3.1 2.2.4Z" transform="translate(0 1)"/><circle cx="12" cy="12" r="3.25"/>',
  minimize: '<path d="M5 12h14"/>',
  maximize: '<rect x="5" y="5" width="14" height="14" rx="1.5"/>',
  restore: '<path d="M8 5V3.5h12.5V16H19"/><rect x="4" y="8" width="12" height="12" rx="1"/>',
  close: '<path d="m5 5 14 14M19 5 5 19"/>',
  film: '<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M7.5 4v16m9-16v16M3 9h4.5M3 15h4.5m9-6H21m-4.5 6H21"/>',
  sound: '<path d="M3 9v6h4l5 4V5L7 9H3Zm13 0q3 3 0 6m3-9q5 6 0 12"/>',
  play: '<path d="M6 4.8q0-1.6 1.4-.8l12 7.2q1.4.8 0 1.6L7.4 20q-1.4.8-1.4-.8Z" stroke="none" fill="currentColor"/>',
  pause: '<path d="M8.5 5v14m7-14v14" stroke-width="4"/>',
  stop: '<rect x="5" y="5" width="14" height="14" rx="3" fill="currentColor" stroke="none"/>',
  cursor: '<path d="M4 3.5 20 11l-7 2.1-2.1 7Z"/><path d="m13 13 6 6"/>',
  check: '<path d="m5 13 4 4 10-10" stroke-width="2.4"/>',
  external: '<path d="M14 3h7v7M21 3 10 14m0-10H6a3 3 0 0 0-3 3v11a3 3 0 0 0 3 3h11a3 3 0 0 0 3-3v-4"/>',
  drag: '<path d="M8.5 5h.1m7 0h.1M8.5 12h.1m7 0h.1m-7.2 7h.1m7 0h.1" stroke-width="3.1"/>',
  info: '<circle cx="12" cy="12" r="9"/><path d="M12 11v5m0-9v.3"/>',
};
function icon(name) {
  return '<svg class="icon" width="20" height="20" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" viewBox="0 0 24 24">' + symbol[name] + '</svg>';
}
$$("[data-icon]").forEach(el => el.innerHTML = icon(el.dataset.icon));
document.addEventListener("contextmenu", e => e.preventDefault());
document.addEventListener("dragstart", e => e.preventDefault());
document.addEventListener("keydown", e => {
  if (e.key === "F5" || (e.ctrlKey && ["r","+","-","=","0"].includes(e.key.toLowerCase()))) e.preventDefault();
});
document.addEventListener("wheel", e => { if (e.ctrlKey) e.preventDefault(); }, { passive:false });
