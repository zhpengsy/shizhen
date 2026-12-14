"use strict";

const keyEditor = $("#shortcutEditor");
const keyBase = $("#keyBase");
const keyModifiers = [...$$("#keyPicker [data-mod]")];
const keyRows = [...$$("#keys [data-key]")];
const actionLabel = action => keyRows.find(row => row.dataset.key === action).querySelector("span").textContent;
const keyNames = {
  PrintScreen:"PrtSc", Space:"空格", Enter:"回车", Up:"↑", Down:"↓", Left:"←", Right:"→"
};
const baseGroups = {
  "功能键": [...Array.from({length:24}, (_,i) => "F"+(i+1)).filter(k => k!=="F12"), "PrintScreen"],
  "字母": [..."ABCDEFGHIJKLMNOPQRSTUVWXYZ"],
  "数字": [..."0123456789"],
  "其他按键": ["Space","Enter","Insert","Delete","Home","End","PageUp","PageDown","Up","Down","Left","Right"],
  "数字小键盘": Array.from({length:10}, (_,i) => "Num"+i)
};
for (const [label,keys] of Object.entries(baseGroups)) {
  const group = document.createElement("optgroup");
  group.label = label;
  for (const key of keys) group.append(new Option(keyNames[key] || key,key));
  keyBase.append(group);
}
const availableKeys = new Set(Object.values(baseGroups).flat());
let keyAction, keyDraft, keySaving = false;

function renderShortcuts() {
  for (const row of keyRows) {
    const id = row.dataset.key;
    const active = state.keys[id];
    const pref = state.shortcuts?.[id];
    const busy = !active && pref !== "off";
    const label = active ? keyboard(active) : busy ?
      (pref ? keyboard(pref)+" · 已占用" : "快捷键被占用") : "已停用";
    row.classList.toggle("busy",busy);
    row.querySelector("kbd").textContent = label;
    row.title = "修改"+actionLabel(id)+"快捷键";
  }
}

function keyMessage(message, issue=false) {
  $("#keyHint").textContent = message;
  $("#keyHint").classList.toggle("issue",issue);
}

function showDraft(pref, combo = pref) {
  keyDraft = pref;
  const parts = combo.split("+");
  const base = parts.pop();
  const off = pref === "off";
  const preview = $("#keyPreview");
  preview.replaceChildren();
  if (off) preview.textContent = "停用此快捷键";
  else {
    for (const name of [...parts,base]) {
      const cap = document.createElement("kbd");
      cap.textContent = keyNames[name] || name || "…";
      if (preview.childElementCount) preview.append("+");
      preview.append(cap);
    }
  }
  for (const button of keyModifiers) {
    button.setAttribute("aria-pressed",parts.includes(button.dataset.mod));
  }
  keyBase.value = off ? "" : base;
  $("#baseName").textContent = keyBase.selectedOptions[0]?.textContent || "选择按键";

  const conflict = !off && Object.keys(state.keys).find(id => id !== keyAction &&
    (state.keys[id] === pref || state.shortcuts?.[id] === pref));
  let error = "";
  if (!off && !availableKeys.has(base)) error = "请选择一个主按键";
  else if (pref && conflict) error = "这个快捷键已用于“"+actionLabel(conflict)+"”，请换一个";
  else if (!off && !baseGroups["功能键"].includes(base) && !parts.includes("Ctrl") && !parts.includes("Alt"))
    error = "请同时按下 Ctrl 或 Alt，以免影响正常输入";
  $("#keySave").disabled = !!error;
  if (error) keyMessage(error,true);
  else if (off) keyMessage("保存后仍可以使用窗口按钮操作。");
  else if (!pref) keyMessage("默认组合被占用时，自动尝试备用快捷键。");
  else keyMessage("按 Enter 保存，按 Esc 取消。");
}

function receiveShortcut(combo) {
  if (keyEditor.open && !keySaving) showDraft(combo);
}

function fromControls() {
  const parts = keyModifiers.filter(b => b.getAttribute("aria-pressed")==="true").map(b => b.dataset.mod);
  showDraft([...parts,keyBase.value].join("+"));
}

for (const row of keyRows) {
  row.onclick = async () => {
    if (keyEditor.open) return;
    keyAction = row.dataset.key;
    $("#shortcutTitle").textContent = actionLabel(keyAction)+"快捷键";
    const pref = state.shortcuts?.[keyAction] || "";
    showDraft(pref, state.keys[keyAction] || pref || state.defaults[keyAction]);
    if (pref && pref!=="off" && !state.keys[keyAction]) keyMessage("当前快捷键不可用，可重新保存以重试或更换组合。",true);
    keyEditor.showModal();
    try { await call("ShortcutEditor",true); }
    catch (error) { keyEditor.close(); failure(error); }
  };
}
keyEditor.addEventListener("close", () => call("ShortcutEditor",false).catch(failure));
keyEditor.addEventListener("cancel", e => { if (keySaving) e.preventDefault(); });
$("#keyCancel").onclick = () => keyEditor.close();
$("#keyDefault").onclick = () => {
  showDraft("",state.defaults[keyAction]);
  $("#keyPreview").focus();
};
$("#keyOff").onclick = () => {
  showDraft("off");
  $("#keyPreview").focus();
};
keyBase.onchange = () => {
  fromControls();
  $("#keyPreview").focus();
};
for (const button of keyModifiers) {
  button.onclick = () => {
    button.setAttribute("aria-pressed",button.getAttribute("aria-pressed")!=="true");
    fromControls();
    $("#keyPreview").focus();
  };
}

// Physical codes avoid IME layout changes, Shift+digit symbols and the
// lowercase/uppercase distinction. Ordinary typing outside this dialog is untouched.
keyEditor.addEventListener("keydown", e => {
  if (keySaving) { e.preventDefault(); return; }
  if (e.key==="Tab" || e.key==="Escape") return;
  if (!e.ctrlKey && !e.altKey && !e.metaKey && !e.shiftKey) {
    if (e.target===keyBase) return;
    if (e.target.tagName==="BUTTON" && (e.key==="Enter" || e.key===" ")) return;
    if (e.key==="Enter") { e.preventDefault(); $("#keySave").click(); return; }
  }
  e.preventDefault();
  if (e.repeat || /^(Control|Alt|Shift|Meta)(Left|Right)$/.test(e.code)) return;
  let base = e.code.replace(/^(Key|Digit|Arrow)/,"").replace(/^Numpad(\d)$/,"Num$1");
  if (base==="NumpadEnter") base = "Enter";
  if (e.metaKey || !availableKeys.has(base)) {
    $("#keySave").disabled = true;
    keyMessage(base==="F12" ? "F12 是系统保留键，请换一个按键" : "不支持这个按键，请从列表中选择",true);
    return;
  }
  const parts = [];
  if (e.ctrlKey) parts.push("Ctrl");
  if (e.altKey) parts.push("Alt");
  if (e.shiftKey) parts.push("Shift");
  receiveShortcut([...parts,base].join("+"));
});

$("#keySave").onclick = async () => {
  if (keySaving) return;
  keySaving = true;
  const controls = $$("#shortcutEditor button, #shortcutEditor select");
  for (const control of controls) control.disabled = true;
  try {
    await saving;
    await call("SetShortcut",keyAction,keyDraft);
    await refresh();
    keyEditor.close();
    const actual = state.keys[keyAction];
    toast(actionLabel(keyAction)+(actual ? "已设为 "+keyboard(actual) : "快捷键已停用"));
  } catch (error) {
    keyMessage(error.message || String(error),true);
  } finally {
    keySaving = false;
    for (const control of controls) control.disabled = false;
  }
};
