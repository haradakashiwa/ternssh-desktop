// The web app of ternssh desktop: the window's tabs, servers, quick
// commands and terminals, over one WebSocket. The terminals are the
// window's own sessions: this page shows what they show, at their size,
// and types into them; it never resizes them, which the window does.
//
// Each browser tab shows a terminal of its own: the address names it
// (#tab=…&s=…), so that several browser tabs show several terminals, and
// a terminal or server opens in a new browser tab as a link does.
"use strict";

const T = {
  en: {
    search: "Search", refresh: "Refresh", loading: "Loading…", noItems: "Nothing here yet", sidebar: "Show or Hide Sidebar",
    noTerminals: "No terminals open", noTerminalsHint: "Choose a server or terminal on the left: it opens here and in the app.",
    close: "Close", reconnect: "Reconnect", offline: "Disconnected from the app, reconnecting…",
    online: "Connected to the app", shownInApp: "shown in the app", notReady: "The terminal is not connected",
    sent: "Sent: ",
    keysCtrl: "Ctrl: applies to the next key. Tap twice to keep it on.", keysAlt: "Alt: applies to the next key. Tap twice to keep it on.",
    pick: "Paste files or images into the terminal (or paste or drop them on it)",
    uploading: "Pasting into the terminal", uploadingOf: "{i} of {n}", cancel: "Cancel",
    tooLarge: "{name} is larger than {max}, the most a paste takes", uploadFailed: "Could not paste: ",
    pasted: "Pasted {n} into the terminal", pastedOne: "Pasted {name} into the terminal",
    newTab: "⌘ or Ctrl-click, or middle-click, to open in a new browser tab",
  },
  zh: {
    search: "搜索", refresh: "刷新", loading: "正在加载…", noItems: "这里还没有内容", sidebar: "显示或隐藏侧边栏",
    noTerminals: "没有打开的终端", noTerminalsHint: "在左侧选择服务器或终端：它会在这里和应用中同时打开。",
    close: "关闭", reconnect: "重新连接", offline: "与应用的连接已断开，正在重连…",
    online: "已连接到应用", shownInApp: "应用中正在显示", notReady: "终端未连接",
    sent: "已发送：",
    keysCtrl: "Ctrl：作用于下一个按键，连按两次保持按下", keysAlt: "Alt：作用于下一个按键，连按两次保持按下",
    pick: "把文件或图片粘贴到终端（也可直接粘贴或拖到终端上）",
    uploading: "正在粘贴到终端", uploadingOf: "第 {i} 个，共 {n} 个", cancel: "取消",
    tooLarge: "{name} 超过 {max}，无法粘贴", uploadFailed: "粘贴失败：",
    pasted: "已将 {n} 个文件粘贴到终端", pastedOne: "已将 {name} 粘贴到终端",
    newTab: "按住 ⌘ 或 Ctrl 点击，或用中键点击，在新的浏览器标签中打开",
  },
};
let lang = navigator.language.toLowerCase().startsWith("zh") ? "zh" : "en";
const t = (k, args) => T[lang][k].replace(/\{(\w+)\}/g, (_, a) => (args && a in args ? args[a] : ""));

const $ = (id) => document.getElementById(id);
const el = (tag, cls, text) => {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text != null) e.textContent = text;
  return e;
};

// The window's icons (gui/style.go), drawn the same way: 16×16 strokes in
// the text's color.
const ICONS = {
  close: '<path d="M4.5 4.5l7 7M11.5 4.5l-7 7"/>',
  refresh: '<path d="M13 8a5 5 0 1 1-1.5-3.6"/><path d="M13 2.5v3h-3"/>',
  server: '<rect x="2.5" y="2.5" width="11" height="4.5" rx="1.2"/><rect x="2.5" y="9" width="11" height="4.5" rx="1.2"/><path d="M5 4.75h.01M5 11.25h.01"/>',
  folder: '<path d="M2 4.5A1.5 1.5 0 0 1 3.5 3h2.6l1.4 1.5h5A1.5 1.5 0 0 1 14 6v5.5a1.5 1.5 0 0 1-1.5 1.5h-9A1.5 1.5 0 0 1 2 11.5z"/>',
  laptop: '<rect x="3" y="3.5" width="10" height="7" rx="1"/><path d="M1.5 12.5h13"/>',
  terminal: '<rect x="1.5" y="2.5" width="13" height="11" rx="2"/><path d="M4.5 6.5l2 1.5-2 1.5M8 10h3"/>',
  search: '<circle cx="7" cy="7" r="4.5"/><path d="M10.5 10.5L14 14"/>',
  chevron: '<path d="M6 4l4 4-4 4"/>',
  zap: '<path d="M9 1.5L3.5 9h4l-1 5.5L12.5 7h-4z"/>',
  menu: '<path d="M2.5 4h11M2.5 8h11M2.5 12h11"/>',
};
const svgNS = "http://www.w3.org/2000/svg";
function icon(name, size = 16, cls = "") {
  const s = document.createElementNS(svgNS, "svg");
  s.setAttribute("viewBox", "0 0 16 16");
  s.setAttribute("width", size);
  s.setAttribute("height", size);
  s.setAttribute("fill", "none");
  s.setAttribute("stroke", "currentColor");
  s.setAttribute("stroke-width", "1.3");
  s.setAttribute("stroke-linecap", "round");
  s.setAttribute("stroke-linejoin", "round");
  s.setAttribute("aria-hidden", "true");
  s.setAttribute("class", "icon " + cls);
  s.innerHTML = ICONS[name]; // constants of this file, not data
  return s;
}

// What the page shows, which the window does not: the tab and terminal
// chosen here, and the groups folded. The address's tab and terminal come
// before the ones the browser's other tabs chose last.
const view = {
  tab: localStorage.getItem("tab") || "home",
  session: JSON.parse(localStorage.getItem("sessions") || "{}"), // by tab
  folded: new Set(JSON.parse(localStorage.getItem("folded") || "[]")),
  query: "",
  open: null, // { tab, key }: the row the address asks to open a terminal of
};
readHash();

// readHash takes the tab and terminal the address names: #tab=…&s=… shows
// a terminal, #tab=…&open=… opens a new one of a sidebar's row.
function readHash() {
  const h = new URLSearchParams(location.hash.slice(1));
  const tab = h.get("tab");
  if (!tab) return;
  view.tab = tab;
  if (h.get("s")) view.session[tab] = h.get("s");
  if (h.get("open")) view.open = { tab, key: h.get("open") };
}

// hashOf is the address of a terminal, or, with open, of a new terminal
// of a sidebar's row.
function hashOf(tab, session, open) {
  const h = new URLSearchParams({ tab });
  if (session) h.set("s", session);
  if (open) h.set("open", open);
  return "#" + h;
}

// apart reports whether a click asks for a new browser tab.
const apart = (e) => e.metaKey || e.ctrlKey || e.shiftKey || e.button === 1;
let state = null;
let ws = null;
let watching = ""; // the session whose frames come
let size = { cols: 80, rows: 24 };
const asked = new Set(); // tabs asked to load

function save() {
  localStorage.setItem("tab", view.tab);
  localStorage.setItem("sessions", JSON.stringify(view.session));
  localStorage.setItem("folded", JSON.stringify([...view.folded]));
}

// --- The terminal

const dark = matchMedia("(prefers-color-scheme: dark)");
const themes = {
  dark: { background: "#121416", foreground: "#e8eaec", cursor: "#e8eaec", selectionBackground: "#2fb98555" },
  light: { background: "#fbfbfc", foreground: "#1d2125", cursor: "#1d2125", selectionBackground: "#00815433" },
};
const term = new Terminal({
  fontFamily: 'ui-monospace, "SF Mono", Menlo, Consolas, "Cascadia Mono", monospace',
  fontSize: 13,
  scrollback: 10000,
  cursorBlink: true,
  allowProposedApi: true,
  theme: dark.matches ? themes.dark : themes.light,
});
dark.addEventListener("change", () => { term.options.theme = dark.matches ? themes.dark : themes.light; });
term.open($("term"));

// Replies to a program's questions (where the cursor is, what the
// terminal is, its colors, focus) come from the window's terminal: this
// one's would reach the program twice.
const reply = /^(\x1b\[[?>]?[\d;]*(\$y|[cRnt])|\x1b\[\?[\d;]*u|\x1b\[[IO]|\x1b\][\d;]+;rgb:[^\x07\x1b]*(\x07|\x1b\\)|\x1bP[\s\S]*\x1b\\)$/;
term.onData((d) => {
  if (!watching || reply.test(d)) return;
  send({ type: "input", id: watching, text: modify(d) });
});
term.onBinary((d) => {
  if (!watching) return;
  send({ type: "input", id: watching, data: btoa(d) });
});

// fit sets the font size for the terminal's columns to fit the page's
// width, between 9 and 14 pixels; narrower pages scroll.
let charRatio = 0;
function fit() {
  if (!charRatio) {
    const c = document.createElement("canvas").getContext("2d");
    c.font = `100px ${term.options.fontFamily}`;
    charRatio = c.measureText("W").width / 100 || 0.6;
  }
  const w = $("screen").clientWidth - 22;
  const fs = Math.max(9, Math.min(14, Math.floor((w / size.cols / charRatio) * 10) / 10));
  if (term.options.fontSize !== fs) term.options.fontSize = fs;
}
addEventListener("resize", fit);

// The key bar: the keys a phone's keyboard lacks. Ctrl and Alt apply to
// the next key, from the bar or the keyboard; tapped twice, they stay on
// until tapped again.
const mods = { ctrl: 0, alt: 0 }; // 0 off, 1 the next key, 2 locked
const KEYS = [
  { label: "📎", pick: true },
  { label: "Esc", seq: "\x1b" },
  { label: "Tab", seq: "\t" },
  { label: "Ctrl", mod: "ctrl" },
  { label: "Alt", mod: "alt" },
  { sep: true },
  { label: "↑", csi: "A" }, { label: "↓", csi: "B" }, { label: "←", csi: "D" }, { label: "→", csi: "C" },
  { label: "Home", csi: "H" }, { label: "End", csi: "F" },
  { label: "PgUp", tilde: 5 }, { label: "PgDn", tilde: 6 },
  { sep: true },
  { label: "^C", seq: "\x03" }, { label: "^D", seq: "\x04" }, { label: "^Z", seq: "\x1a" }, { label: "^L", seq: "\x0c" }, { label: "^R", seq: "\x12" },
  { sep: true },
  ...["~", "/", "|", "-", "_", "*", "&", "$", "'", '"', "`", "\\", "[", "]", "{", "}", "<", ">"].map((c) => ({ label: c, seq: c })),
];

// modify applies Ctrl and Alt to typed text, as a terminal does to a key:
// Ctrl turns a letter or one of @[\]^_ into its control character.
function modify(d) {
  if (!mods.ctrl && !mods.alt) return d;
  if (mods.ctrl && d.length === 1) {
    const c = d.toUpperCase().charCodeAt(0);
    if (c >= 64 && c <= 95) d = String.fromCharCode(c & 0x1f);
    else if (d === " " || d === "2") d = "\x00";
    else if (d === "?" || d === "8") d = "\x7f";
  }
  if (mods.alt) d = "\x1b" + d;
  used();
  return d;
}

// keySeq is what a key of the bar sends, with Ctrl and Alt, as xterm's
// keys are: ESC [ 1 ; m A, where m is 1 + 2 for Alt + 4 for Ctrl.
function keySeq(k) {
  const m = 1 + (mods.alt ? 2 : 0) + (mods.ctrl ? 4 : 0);
  let seq;
  if (k.csi) {
    if (m > 1) seq = `\x1b[1;${m}${k.csi}`;
    else seq = (term.modes.applicationCursorKeysMode ? "\x1bO" : "\x1b[") + k.csi;
  } else if (k.tilde) {
    seq = m > 1 ? `\x1b[${k.tilde};${m}~` : `\x1b[${k.tilde}~`;
  } else {
    return modify(k.seq);
  }
  used();
  return seq;
}

// used turns off a modifier that was for one key.
function used() {
  for (const k in mods) if (mods[k] === 1) mods[k] = 0;
  paintKeys();
}

function paintKeys() {
  for (const b of $("keys").querySelectorAll("[data-mod]")) {
    const v = mods[b.dataset.mod];
    b.classList.toggle("on", v > 0);
    b.classList.toggle("lock", v === 2);
    b.title = t(b.dataset.mod === "ctrl" ? "keysCtrl" : "keysAlt");
  }
  const pick = $("keys").querySelector("[data-pick]");
  if (pick) pick.title = t("pick");
}

{
  const bar = $("keys");
  let repeat = 0;
  for (const k of KEYS) {
    if (k.sep) {
      bar.append(el("span", "sep"));
      continue;
    }
    const b = el("button", "key", k.label);
    b.tabIndex = -1;
    if (k.mod) b.dataset.mod = k.mod;
    if (k.pick) {
      b.classList.add("pick");
      b.dataset.pick = "1";
      b.addEventListener("click", () => $("pick").click());
      bar.append(b);
      continue;
    }
    const press = () => {
      if (k.mod) {
        mods[k.mod] = (mods[k.mod] + 1) % 3;
        return paintKeys();
      }
      if (watching) send({ type: "input", id: watching, text: keySeq(k) });
    };
    // Pressing keeps the focus in the terminal, and the phone's keyboard
    // up; held, the arrows and the like repeat.
    b.addEventListener("pointerdown", (e) => {
      e.preventDefault();
      press();
      if (!k.csi && !k.tilde) return;
      clearTimeout(repeat);
      const again = () => { press(); repeat = setTimeout(again, 60); };
      repeat = setTimeout(again, 450);
    });
    for (const ev of ["pointerup", "pointerleave", "pointercancel"]) b.addEventListener(ev, () => clearTimeout(repeat));
    bar.append(b);
  }
}

// Touch scrolling, which xterm.js 6 does not do: a vertical drag on the
// terminal scrolls its scrollback, or, in a full-screen program, sends it
// what the wheel would: mouse wheel reports when it asked for the mouse,
// else arrow keys. A sideways drag still scrolls a page too narrow for the
// terminal. A flick keeps going, slowing down.
{
  const screen = $("screen");
  let last = null, axis = null, speed = 0, fling = 0, rest = 0;
  // scroll scrolls dy pixels, up for negative, where the finger is (x, y).
  const scroll = (x, y, dy) => {
    const box = document.querySelector("#term .xterm-screen").getBoundingClientRect();
    const lineH = box.height / term.rows || 16;
    rest += dy;
    const n = Math.trunc(rest / lineH);
    if (!n) return;
    rest -= n * lineH;
    if (term.buffer.active.type === "normal") return term.scrollLines(n);
    if (!watching) return;
    let seq;
    if (term.modes.mouseTrackingMode !== "none") {
      const col = Math.max(1, Math.min(term.cols, Math.floor((x - box.left) / (box.width / term.cols)) + 1));
      const row = Math.max(1, Math.min(term.rows, Math.floor((y - box.top) / lineH) + 1));
      seq = `\x1b[<${n < 0 ? 64 : 65};${col};${row}M`;
    } else {
      seq = (term.modes.applicationCursorKeysMode ? "\x1bO" : "\x1b[") + (n < 0 ? "A" : "B");
    }
    send({ type: "input", id: watching, text: seq.repeat(Math.abs(n)) });
  };
  screen.addEventListener("touchstart", (e) => {
    cancelAnimationFrame(fling);
    if (e.touches.length !== 1) return (last = null);
    const p = e.touches[0];
    last = { x: p.clientX, y: p.clientY, t: e.timeStamp, x0: p.clientX, y0: p.clientY };
    axis = null;
    speed = rest = 0;
  }, { passive: true });
  screen.addEventListener("touchmove", (e) => {
    if (!last || e.touches.length !== 1) return;
    const p = e.touches[0];
    if (!axis) {
      const dx = Math.abs(p.clientX - last.x0), dy = Math.abs(p.clientY - last.y0);
      if (dx < 6 && dy < 6) return;
      axis = dy >= dx ? "y" : "x";
    }
    if (axis !== "y") return;
    e.preventDefault();
    const dy = last.y - p.clientY, dt = Math.max(1, e.timeStamp - last.t);
    speed = 0.8 * (dy / dt) + 0.2 * speed;
    scroll(p.clientX, p.clientY, dy);
    last = { ...last, x: p.clientX, y: p.clientY, t: e.timeStamp };
  }, { passive: false });
  screen.addEventListener("touchend", () => {
    // Full-screen programs get no flick: it would type keys on and on.
    if (!last || axis !== "y" || Math.abs(speed) < 0.3 || term.buffer.active.type !== "normal") return (last = null);
    const { x, y } = last;
    let v = speed * 16, prev = performance.now();
    last = null;
    const step = (now) => {
      const frames = (now - prev) / 16;
      prev = now;
      v *= Math.pow(0.95, frames);
      if (Math.abs(v) < 0.5) return;
      scroll(x, y, v * frames);
      fling = requestAnimationFrame(step);
    };
    fling = requestAnimationFrame(step);
  });
}

function b64(s) {
  const bin = atob(s || "");
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}

function frame(m) {
  if (m.id !== watching) return;
  if (m.reset) {
    size = { cols: m.cols, rows: m.rows };
    term.reset();
    term.resize(m.cols, m.rows);
    fit();
  }
  if (m.data) term.write(b64(m.data));
}

function watch(id) {
  if (id === watching) return;
  watching = id;
  term.reset();
  send({ type: "watch", id });
  if (id) setTimeout(() => term.focus(), 0);
}

// --- The connection

function connect() {
  ws = new WebSocket(`${location.protocol === "https:" ? "wss" : "ws"}://${location.host}/ws`);
  ws.onopen = () => {
    $("link").classList.add("on");
    $("link").title = t("online");
    asked.clear();
    if (watching) send({ type: "watch", id: watching });
  };
  ws.onmessage = (e) => {
    const m = JSON.parse(e.data);
    if (m.type === "hello") {
      if (m.maxUpload) maxUpload = m.maxUpload;
    } else if (m.type === "state") {
      state = m.state;
      render();
    } else if (m.type === "term") {
      frame(m);
    }
  };
  ws.onclose = () => {
    $("link").classList.remove("on");
    $("link").title = t("offline");
    // Sign in again first: the session cookie the WebSocket goes in with
    // lapses, or the app restarted. The browser sends the username and
    // password it keeps, and asks for them only when they are wrong.
    setTimeout(() => fetch("/", { method: "HEAD", cache: "no-store" }).catch(() => {}).finally(connect), 1500);
  };
}

function send(m) {
  if (ws && ws.readyState === WebSocket.OPEN) ws.send(JSON.stringify(m));
}

function act(op, args) {
  send({ type: "action", action: { op, ...args } });
}

let toastTimer;
function toast(text) {
  const e = $("toast");
  e.textContent = text;
  e.classList.add("on");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => e.classList.remove("on"), 1800);
}

// --- Drawing what the window has

function render() {
  if (state.language) lang = state.language.startsWith("zh") ? "zh" : "en";
  document.documentElement.lang = lang === "zh" ? "zh-Hans" : "en";
  $("search").placeholder = t("search");
  $("refresh").title = t("refresh");

  let tab = state.tabs.find((x) => x.id === view.tab);
  if (!tab) {
    tab = state.tabs[0];
    view.tab = tab.id;
  }
  if ((!tab.loaded || !tab.commandsLoaded) && !tab.loading && !asked.has(tab.id)) {
    asked.add(tab.id);
    act("load", { tab: tab.id });
  }
  // A new terminal the address asked for, once its tab has its rows.
  if (view.open && (view.open.tab !== tab.id || tab.err)) view.open = null;
  if (view.open && tab.loaded) {
    pendingOpen = { tab: tab.id, before: new Set((tab.sessions || []).map((s) => s.id)) };
    act("open", { tab: tab.id, key: view.open.key });
    view.open = null;
  }
  renderTabs(tab);
  renderTree(tab);
  const sess = pickSession(tab);
  renderSessions(tab, sess);
  renderCommands(tab, sess);
  renderStatus(sess);
  $("empty").classList.toggle("hidden", !!sess);
  $("screen").classList.toggle("hidden", !sess);
  $("keys").classList.toggle("hidden", !sess);
  paintKeys();
  if (!sess) {
    $("empty").replaceChildren(icon("terminal", 40, "big"), el("b", "", t("noTerminals")), el("span", "", t("noTerminalsHint")));
  }
  watch(sess ? sess.id : "");
  save();
  // The address names what this browser tab shows, unless it still waits
  // for the terminal it opens; the title tells the browser's tabs apart.
  if (!pendingOpen && !view.open) {
    const h = hashOf(tab.id, sess && sess.id);
    if (location.hash !== h) history.replaceState(null, "", h);
  }
  document.title = sess ? `${sess.title} · ternssh` : "ternssh";
}

function renderTabs(cur) {
  const nav = $("tabs");
  nav.replaceChildren();
  for (const tab of state.tabs) {
    const b = el("button", "tab" + (tab.id === cur.id ? " on" : ""));
    b.setAttribute("role", "tab");
    if (tab.home) b.append(icon("laptop", 14, "muted"));
    b.append(el("span", "", tab.name));
    if (tab.sessions && tab.sessions.length) b.append(el("span", "count", String(tab.sessions.length)));
    b.onclick = () => {
      view.tab = tab.id;
      document.body.classList.remove("side-open");
      render();
    };
    nav.append(b);
  }
}

function matches(item, q) {
  if (!q) return true;
  if ((item.name + " " + (item.detail || "")).toLowerCase().includes(q)) return true;
  return (item.children || []).some((c) => matches(c, q));
}

function renderTree(tab) {
  const tree = $("tree");
  const msg = $("sideMsg");
  msg.className = "side-msg" + (tab.err ? " err" : "");
  msg.textContent = tab.err || (tab.loading ? t("loading") : "");
  $("refresh").style.visibility = tab.home ? "hidden" : "visible";
  const open = new Set((tab.sessions || []).map((s) => s.key));
  const q = view.query.trim().toLowerCase();
  const list = (items) => {
    const box = document.createDocumentFragment();
    for (const it of items || []) {
      if (!matches(it, q)) continue;
      if (it.kind === "group") {
        const g = el("div", "group" + (view.folded.has(tab.id + "/" + it.key) && !q ? " closed" : ""));
        const r = el("div", "row");
        r.append(icon("chevron", 10, "chev"), icon("folder", 14, "muted"));
        const txt = el("div", "txt");
        txt.append(el("div", "name", it.name));
        r.append(txt);
        r.onclick = () => {
          const k = tab.id + "/" + it.key;
          view.folded.has(k) ? view.folded.delete(k) : view.folded.add(k);
          render();
        };
        const kids = el("div", "kids");
        kids.append(list(it.children));
        g.append(r, kids);
        box.append(g);
        continue;
      }
      const r = el("div", "row");
      r.title = [it.detail, t("newTab")].filter(Boolean).join("\n");
      r.append(icon(it.kind === "terminal" ? "terminal" : "server", 16, "muted"));
      const txt = el("div", "txt");
      txt.append(el("div", "name", it.name));
      if (it.detail) txt.append(el("div", "detail", it.detail));
      r.append(txt);
      if (open.has(it.key)) r.append(el("span", "open-dot"));
      const there = () => {
        const sess = (tab.sessions || []).find((s) => s.key === it.key);
        return sess ? hashOf(tab.id, sess.id) : hashOf(tab.id, "", it.key);
      };
      r.onauxclick = (e) => {
        if (e.button === 1) window.open(there(), "_blank");
      };
      r.onclick = (e) => {
        if (apart(e)) return window.open(there(), "_blank");
        // Its terminal, when one is open; another one otherwise.
        const sess = (tab.sessions || []).find((s) => s.key === it.key);
        document.body.classList.remove("side-open");
        if (sess) {
          view.session[tab.id] = sess.id;
          render();
          return;
        }
        pendingOpen = { tab: tab.id, before: new Set((tab.sessions || []).map((s) => s.id)) };
        act("open", { tab: tab.id, key: it.key });
      };
      box.append(r);
    }
    return box;
  };
  tree.replaceChildren(list(tab.items));
  if (!tree.children.length && !tab.loading && !tab.err) tree.append(el("div", "side-msg", t("noItems")));
}

// pendingOpen is a terminal this page opened, to show once it comes.
let pendingOpen = null;

function pickSession(tab) {
  const list = tab.sessions || [];
  if (pendingOpen && pendingOpen.tab === tab.id) {
    const fresh = list.find((s) => !pendingOpen.before.has(s.id));
    if (fresh) {
      view.session[tab.id] = fresh.id;
      pendingOpen = null;
    }
  }
  let sess = list.find((s) => s.id === view.session[tab.id]);
  if (!sess) sess = list.find((s) => s.shown) || list[list.length - 1];
  if (sess) view.session[tab.id] = sess.id;
  return sess;
}

function renderSessions(tab, cur) {
  const bar = $("sessions");
  bar.replaceChildren();
  for (const s of tab.sessions || []) {
    // A link, so that the browser opens it in a tab of its own as it
    // opens a link: middle-click, ⌘ or Ctrl-click, its menu, a long press.
    const b = el("a", "stab" + (cur && s.id === cur.id ? " on" : ""));
    b.href = hashOf(tab.id, s.id);
    b.draggable = false;
    b.setAttribute("role", "tab");
    b.title = [s.subtitle, s.agent, s.shown ? t("shownInApp") : "", t("newTab")].filter(Boolean).join("\n");
    b.append(el("span", "dot " + s.status), el("span", "t", s.title));
    if (s.agent) b.append(el("span", "agent", "✳"));
    const x = el("span", "x");
    x.setAttribute("role", "button");
    x.append(icon("close", 10));
    x.title = t("close");
    x.onclick = (e) => {
      e.preventDefault();
      e.stopPropagation();
      act("close", { session: s.id });
    };
    x.onauxclick = (e) => e.preventDefault();
    b.append(x);
    b.onclick = (e) => {
      if (apart(e)) return; // the browser opens it in a new tab
      e.preventDefault();
      view.session[tab.id] = s.id;
      render();
    };
    bar.append(b);
  }
}

function renderCommands(tab, sess) {
  const box = $("cmds");
  box.replaceChildren();
  if (!sess) return;
  for (const q of tab.commands || []) {
    if (q.builtin && sess.shell) continue;
    const b = el("button", "chip" + (q.builtin ? " builtin" : ""));
    b.append(icon("zap", 12, "zap"), el("span", "", q.label));
    b.title = q.command;
    b.onclick = () => {
      if (sess.status !== "ready") return toast(t("notReady"));
      act("run", { session: sess.id, command: q.command });
      toast(t("sent") + q.label);
      term.focus();
    };
    box.append(b);
  }
}

function renderStatus(sess) {
  const bar = $("status");
  bar.replaceChildren();
  if (!sess) return;
  bar.append(el("span", "dot " + sess.status));
  bar.append(el("span", "", sess.statusText));
  const info = el("span", "grow", sess.subtitle);
  bar.append(info);
  if (sess.err) bar.append(el("span", "err", sess.err));
  if (sess.status === "closed" || sess.status === "error") {
    const b = el("button", "", t("reconnect"));
    b.onclick = () => {
      // Its terminal is replaced by a new one, which this page then shows.
      const tab = state.tabs.find((x) => x.id === view.tab);
      pendingOpen = { tab: view.tab, before: new Set(tab.sessions.map((s) => s.id)) };
      act("reconnect", { session: sess.id });
    };
    bar.append(b);
  }
}

// --- Pasting files and images
//
// What the browser pastes or drops on the terminal that holds files or
// images (and the 📎 key picks) goes to the app, one file after the other,
// while the page waits, showing how far it got; then the terminal pastes
// them as the window pastes the clipboard: an image as the image, for a
// program that reads it (as a coding agent), a file as a file.

let maxUpload = 100 * 1024 * 1024;
let uploading = null; // { xhr, cancelled } while files go up

function fmtSize(n) {
  const u = ["B", "KB", "MB", "GB"];
  let i = 0;
  while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
  return (i && n < 10 ? n.toFixed(1) : Math.round(n)) + " " + u[i];
}

function currentSession() {
  if (!state || !watching) return null;
  for (const tab of state.tabs) for (const s of tab.sessions || []) if (s.id === watching) return s;
  return null;
}

// sendFile posts a file to the app, telling progress the bytes it sent,
// and resolves to its upload name. Signed out, as the session cookie
// lapsed, it signs in again and sends it once more.
function sendFile(f, progress, again = true) {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    uploading.xhr = xhr;
    xhr.open("POST", `/upload?name=${encodeURIComponent(f.name || "pasted")}&type=${encodeURIComponent(f.type || "")}`);
    xhr.upload.onprogress = (e) => progress(e.loaded);
    xhr.onload = () => {
      if (xhr.status === 200) return resolve(JSON.parse(xhr.responseText).id);
      if (xhr.status === 401 && again) {
        return fetch("/", { method: "HEAD", cache: "no-store" }).catch(() => {})
          .then(() => sendFile(f, progress, false)).then(resolve, reject);
      }
      if (xhr.status === 413) return reject(new Error(t("tooLarge", { name: f.name, max: fmtSize(maxUpload) })));
      reject(new Error((xhr.responseText || xhr.statusText || String(xhr.status)).trim()));
    };
    xhr.onerror = () => reject(new Error(t("offline")));
    xhr.onabort = () => reject(new Error(t("cancel")));
    xhr.send(f);
  });
}

function showUpload(on) {
  $("uploading").hidden = !on;
  term.options.disableStdin = on;
  if (on) {
    term.blur();
    $("upCancel").textContent = t("cancel");
    $("upCancel").focus();
  }
}

async function pasteFiles(list) {
  if (uploading) return;
  const sess = currentSession();
  if (!sess || sess.status !== "ready" || !ws || ws.readyState !== WebSocket.OPEN) return toast(t("notReady"));
  let files = [...list];
  const big = files.find((f) => f.size > maxUpload);
  if (big) toast(t("tooLarge", { name: big.name || "", max: fmtSize(maxUpload) }));
  files = files.filter((f) => f.size <= maxUpload);
  if (!files.length) return;

  const id = sess.id;
  const total = files.reduce((n, f) => n + f.size, 0);
  const started = performance.now();
  let before = 0;
  const paint = (sent) => {
    const done = before + sent;
    const pct = total ? Math.min(100, (done / total) * 100) : 100;
    $("upBar").style.width = pct.toFixed(1) + "%";
    const secs = (performance.now() - started) / 1000;
    const rate = secs > 0.3 ? ` · ${fmtSize(done / secs)}/s` : "";
    $("upInfo").textContent = `${fmtSize(done)} / ${fmtSize(total)} · ${Math.floor(pct)}%${rate}`;
  };
  uploading = { xhr: null, cancelled: false };
  $("upTitle").textContent = t("uploading");
  showUpload(true);
  const ids = [];
  try {
    for (let i = 0; i < files.length; i++) {
      const f = files[i];
      $("upName").textContent = (files.length > 1 ? t("uploadingOf", { i: i + 1, n: files.length }) + " · " : "") + (f.name || f.type);
      paint(0);
      ids.push(await sendFile(f, paint));
      before += f.size;
    }
    paint(0);
    send({ type: "paste", id, uploads: ids });
    toast(files.length > 1 ? t("pasted", { n: files.length }) : t("pastedOne", { name: files[0].name || files[0].type }));
  } catch (e) {
    if (!uploading.cancelled) toast(t("uploadFailed") + e.message);
  } finally {
    uploading = null;
    showUpload(false);
    term.focus();
  }
}

function cancelUpload() {
  if (!uploading) return;
  uploading.cancelled = true;
  if (uploading.xhr) uploading.xhr.abort();
}

// filesOf are the files a paste or drop holds, none for text.
function filesOf(dt) {
  if (!dt) return [];
  if (dt.files && dt.files.length) return [...dt.files];
  return [...(dt.items || [])].filter((i) => i.kind === "file").map((i) => i.getAsFile()).filter(Boolean);
}

{
  const screen = $("screen");
  // Before the terminal's own paste, which takes text only.
  screen.addEventListener("paste", (e) => {
    if (uploading) return e.preventDefault();
    const files = filesOf(e.clipboardData);
    if (!files.length) return;
    e.preventDefault();
    e.stopPropagation();
    pasteFiles(files);
  }, true);
  const dragging = (e) => e.dataTransfer && [...e.dataTransfer.types].includes("Files");
  screen.addEventListener("dragover", (e) => {
    if (!dragging(e)) return;
    e.preventDefault();
    e.dataTransfer.dropEffect = "copy";
    screen.classList.add("drop");
  });
  screen.addEventListener("dragleave", (e) => {
    if (!screen.contains(e.relatedTarget)) screen.classList.remove("drop");
  });
  screen.addEventListener("drop", (e) => {
    screen.classList.remove("drop");
    if (!dragging(e)) return;
    e.preventDefault();
    pasteFiles(filesOf(e.dataTransfer));
  });
  // A drop elsewhere does not open the file in place of the page.
  addEventListener("dragover", (e) => e.preventDefault());
  addEventListener("drop", (e) => e.preventDefault());
  $("pick").addEventListener("change", (e) => {
    const files = [...e.target.files];
    e.target.value = "";
    if (files.length) pasteFiles(files);
  });
  $("upCancel").onclick = cancelUpload;
  addEventListener("keydown", (e) => {
    if (!uploading || e.target === $("upCancel") && (e.key === "Enter" || e.key === " ")) return;
    e.preventDefault();
    if (e.key === "Escape") cancelUpload();
  }, true);
}

// An address typed or pasted in this tab shows what it names.
addEventListener("hashchange", () => {
  readHash();
  if (state) render();
});

$("search").addEventListener("input", (e) => {
  view.query = e.target.value;
  if (state) render();
});
$("refresh").onclick = () => act("refresh", { tab: view.tab });
// The menu button slides the sidebar over a phone's page, and hides or
// shows it on a wider one, as the page remembers.
const narrow = matchMedia("(max-width: 760px)");
document.body.classList.toggle("side-hidden", localStorage.getItem("sideHidden") === "1");
$("menu").onclick = () => {
  if (narrow.matches) {
    document.body.classList.toggle("side-open");
    return;
  }
  const hidden = document.body.classList.toggle("side-hidden");
  localStorage.setItem("sideHidden", hidden ? "1" : "0");
  fit();
};

$("refresh").append(icon("refresh", 14));
$("menu").append(icon("menu", 16));
$("menu").title = t("sidebar");
$("menu").setAttribute("aria-label", t("sidebar"));
$("searchBox").prepend(icon("search", 13, "muted"));

connect();
