"use strict";

let mode = "shot";
let state;
let items = [];
let current;
let saving = Promise.resolve();
let toastTimeout;

function toast(text, issue = false) {
  if (!text) return;
  const tip = $("#toast");
  const dialogs = [...$$("dialog[open]")];
  const host = dialogs.at(-1) || document.body;
  host.append(tip);
  tip.classList.toggle("issue", issue);
  tip.querySelector("i").innerHTML = icon(issue ? "info" : "check");
  tip.querySelector("span").textContent = text;
  tip.hidden = false;
  clearTimeout(toastTimeout);
  toastTimeout = setTimeout(() => tip.hidden = true, issue ? 5500 : 2300);
}
function failure(error) {
  toast(error?.message || String(error), true);
}
function click(id, action) {
  $(id).addEventListener("click", async () => {
    try { await action(); } catch (error) { failure(error); }
  });
}
function keyboard(key) {
  return key ? key.split("+").join(" + ") : "快捷键被占用";
}

function render() {
  const video = mode === "video";
  const o = state.options;
  const gif = video && o.videoFormat === "gif";
  $("#shot").setAttribute("aria-pressed", !video);
  $("#video").setAttribute("aria-pressed", video);
  $$(".shot-only").forEach(el => el.hidden = video);
  $$(".video-only").forEach(el => el.hidden = !video);
  $$(".mp4-only").forEach(el => el.hidden = !video || gif);
  $$(".gif-only").forEach(el => el.hidden = !gif);
  $(".dashboard").classList.toggle("mp4", video && !gif);
  $$("[data-video-format]").forEach(button => button.setAttribute("aria-pressed", o.videoFormat === button.dataset.videoFormat));
  $("#scene").classList.toggle("is-full", o[mode + "Area"] === "full");
  $(".rec-dot").hidden = !video;
  $(".rec-dot").textContent = gif ? "GIF · 无声" : "REC";
  $("#areaLabel").textContent = video ? "录屏范围" : "截图范围";
  const area = o[mode + "Area"];
  $$("[data-area]").forEach(button => button.setAttribute("aria-pressed", area === button.dataset.area));
  $("#delayLabel").textContent = video ? "录制倒计时" : "延时截图";
  for (const id of ["format", "delay", "audio", "fps", "gifFPS"]) {
    const select = $("#" + id);
    select.value = o[optionName(id)];
    $("#" + id + "Value").textContent = select.selectedOptions[0]?.textContent || "";
  }
  for (const id of ["copy", "shotCursor", "videoCursor"]) $("#" + id).checked = o[id];
  $("#closeToTray").checked = o.closeToTray && state.trayAvailable;
  $("#closeToTray").disabled = !state.trayAvailable;
  $("#trayHint").hidden = state.trayAvailable;
  $("#openAtLogin").checked = state.openAtLogin;
  $("#openAtLogin").disabled = !state.trayAvailable && !state.openAtLogin;
  const close = $("#closeToTray").checked ? "隐藏到系统托盘" : "退出拾帧";
  $("#close").title = close;
  $("#close").setAttribute("aria-label", close);
  $("#start i").innerHTML = icon(video ? "video" : area==="scroll" ? "longShot" : "camera");
  $("#start strong").textContent = video ? (area === "region" ? "选择录制区域" : gif ? "录制全屏 GIF" : "开始全屏录制") :
    area==="scroll" ? "选择长截图区域" : "开始截图";
  $("#start kbd").hidden = !state.keys[mode];
  $("#start kbd").textContent = $("#start kbd").title = keyboard(state.keys[mode]);
  $("#directory").textContent = $("#directory").title = state.folder;
  renderShortcuts();
}
function optionName(id) {
  return id === "delay" ? mode + "Delay" : id;
}

async function refresh() {
  state = await call("State");
  state.options.videoFormat ||= "mp4";
  state.options.gifFPS ||= 10;
  render();
}

function setOption(key, value) {
  state.options[key] = value;
  render();
  const next = {...state.options};
  saving = saving.then(() => call("Configure", next)).catch(async error => {
    failure(error);
    await refresh();
  });
}
$$("select:not(#keyBase), input.switch:not(#openAtLogin)").forEach(el => el.onchange = () => {
  const key = optionName(el.id);
  const value = el.type === "checkbox" ? el.checked : typeof state.options[key] === "number" ? Number(el.value) : el.value;
  setOption(key, value);
});
$("#openAtLogin").onchange = () => {
  const enabled = $("#openAtLogin").checked;
  $("#openAtLogin").disabled = true;
  saving = saving.then(async () => {
    await call("SetOpenAtLogin",enabled);
    state.openAtLogin = enabled;
  }).catch(failure).finally(render);
};

function sizeString(n) {
  return n < 1048576 ? Math.max(1,Math.round(n/1024)) + " KB" : (n/1048576).toFixed(1) + " MB";
}
function fileTime(time) {
  const date = new Date(time);
  const pad = n => String(n).padStart(2,"0");
  const day = date.toDateString() === new Date().toDateString() ? "今天" : pad(date.getMonth()+1) + "/" + pad(date.getDate());
  return day + " " + pad(date.getHours()) + ":" + pad(date.getMinutes());
}
function mediaElement(item, preview = false) {
  const isVideo = item.name.endsWith(".mp4");
  const el = document.createElement(isVideo ? "video" : "img");
  if (isVideo) {
    el.controls = preview;
    el.preload = preview ? "auto" : "metadata";
    el.muted = !preview;
  } else {
    el.alt = item.name;
    el.loading = preview ? "eager" : "lazy";
  }
  const poster = isVideo ? "#t=0.001" : item.name.endsWith(".gif") ? "?poster=1" : "";
  el.src = mediaURL(item.name) + (preview ? "" : poster);
  el.onerror = () => {
    if (preview) el.replaceWith(document.createTextNode("预览失败，请点击“打开”使用系统应用查看"));
    else el.remove();
  };
  return el;
}
function tile(item) {
  const button = document.createElement("button");
  button.className = "tile";
  button.title = item.name;
  const ext = item.name.split(".").pop().toUpperCase();
  button.innerHTML = '<span class="thumb"><span class="type"></span></span><span class="meta"><span></span><span></span></span>';
  const thumb = button.querySelector(".thumb");
  thumb.prepend(mediaElement(item));
  thumb.querySelector(".type").textContent = ext;
  if (ext === "MP4") thumb.insertAdjacentHTML("beforeend", '<i class="play">' + icon("play") + '</i>');
  button.querySelector(".meta span").textContent = fileTime(item.created);
  button.querySelector(".meta span:last-child").textContent = sizeString(item.size);
  button.onclick = () => view(item);
  return button;
}
async function recent() {
  try { items = await call("Recent"); }
  catch(error) { items = []; failure(error); }
  $("#recent").hidden = !items.length;
  $("#history").hidden = items.length <= 4;
  $("#empty").hidden = !!items.length;
  $("#recent").replaceChildren(...items.slice(0,4).map(tile));
}
function view(item) {
  current = item;
  $("#viewer h2").textContent = item.name;
  $("#editFile").hidden = $("#copyFile").hidden = !/\.(png|jpg)$/.test(item.name);
  const media = mediaElement(item, true);
  $("#preview").classList.remove("tall");
  $("#preview").replaceChildren(media);
  const details = () => {
    const w = media.videoWidth || media.naturalWidth;
    const h = media.videoHeight || media.naturalHeight;
    if (media.parentElement && media.tagName==="IMG" && !item.name.endsWith(".gif") && h>1.6*w) {
      $("#preview").classList.add("tall");
      $("#preview").scrollTop=0;
    }
    $("#details").textContent = (w ? w + " × " + h + "　" : "") + sizeString(item.size);
  };
  media.onload = media.onloadedmetadata = details;
  details();
  $("#viewer").showModal();
}
$("#viewer").addEventListener("close", () => $("#preview").replaceChildren());
$("#files").addEventListener("close", () => $("#all").replaceChildren());
$$("dialog").forEach(dialog => {
  dialog.querySelector(".dismiss").onclick = () => dialog.close();
  dialog.addEventListener("click", event => {
    if (event.target !== dialog) return;
    const r = dialog.getBoundingClientRect();
    if (event.clientX < r.left || event.clientX > r.right || event.clientY < r.top || event.clientY > r.bottom) dialog.close();
  });
});

click("#shot", () => { mode = "shot"; render(); });
click("#video", () => { mode = "video"; render(); });
$$("[data-area]").forEach(button => button.onclick = () => setOption(mode + "Area",button.dataset.area));
$$("[data-video-format]").forEach(button => button.onclick = () => setOption("videoFormat",button.dataset.videoFormat));
click("#scene", () => {
  const key = mode + "Area";
  setOption(key, state.options[key] === "region" ? "full" : "region");
});
click("#start", async () => {
  $("#start").disabled = true;
  $("#toast").hidden = true;
  try { await saving; await call("Start", mode); }
  catch (error) { $("#start").disabled = false; throw error; }
});
click("#openFolder", () => call("OpenFolder"));
click("#settings", () => $("#preferences").showModal());
click("#choose", async () => {
  state.folder = await call("ChooseFolder");
  render();
  await recent();
});
click("#notices", async () => {
  $("#licenses pre").textContent = await call("Notices");
  $("#licenses").showModal();
});
click("#history", () => {
  $("#all").replaceChildren(...items.map(tile));
  $("#files").showModal();
});
click("#copyFile", async () => {
  await call("CopyImage", current.name);
  toast("图片已复制");
});
click("#editFile", async () => {
  await saving;
  await call("Edit", current.name);
});
click("#reveal", () => call("Reveal", current.name));
click("#openFile", () => call("OpenFile", current.name));
click("#minimize", () => mygo.window.minimize());
click("#maximize", () => mygo.window.toggleMaximize());
click("#close", async () => { await saving; await mygo.window.close(); });
click("#exit", async () => { await saving; await call("Quit"); });

document.addEventListener("visibilitychange", () => {
  if (document.hidden) $("#preview video")?.pause();
});

async function handleTray(action) {
  if (action === "hide" || action === "settings") {
    $("#preview video")?.pause();
    $$("dialog[open]").forEach(d => d.close());
    $("#toast").hidden = true;
  }
  if (action === "hide") return;
  // A screenshot can finish while this page is suspended in the tray.
  $("#start").disabled = false;
  if (action === "settings") $("#preferences").showModal();
  await saving;
  await refresh();
  await recent();
}

async function boot() {
  if (!window.mygo) throw new Error("请在拾帧桌面应用中打开此界面");
  window.onresize = async () => {
    const max = await mygo.window.isMaximized();
    $("#maximize").innerHTML = icon(max ? "restore" : "maximize");
    $("#maximize").title = max ? "还原" : "最大化";
  };
  mygo.on("completed", async result => {
    $("#start").disabled = false;
    if (result.name) {
      $$("dialog[open]").forEach(d => d.close());
      await recent();
    }
    toast(result.error || result.warning || result.message, !!(result.error || result.warning));
  });
  mygo.on("trayAction", action => handleTray(action).catch(failure));
  mygo.on("shortcutPressed", receiveShortcut);
  await refresh();
  $("#start").disabled = false;
  await recent();
}
boot().catch(failure);
