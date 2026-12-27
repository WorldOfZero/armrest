// Armrest web app. Plain JavaScript, no framework: it must draw in the
// first frame and send a press at finger down (design/ui.md, design/clients.md).
"use strict";
(() => {
  const $ = (s) => document.querySelector(s);
  const app = $("#app"), pagesEl = $("#pages"), nav = $("#pivots"), prog = $("#progress");
  // The pages, in the order of the ring. "apps" shows only when a device
  // has apps.
  const ALL_PAGES = ["watch", "pad", "apps", "now", "room"];
  let PAGES = ALL_PAGES.slice();
  const ICON = {
    prev: '<svg viewBox="0 0 24 24"><path d="M19 5v14l-9-7zM6 5v14"/></svg>',
    next: '<svg viewBox="0 0 24 24"><path d="M5 5v14l9-7zM18 5v14"/></svg>',
    play: '<svg viewBox="0 0 24 24"><path d="M7 4v16l13-8z"/></svg>',
    pause: '<svg viewBox="0 0 24 24"><path d="M8 5v14M16 5v14"/></svg>',
  };
  const esc = (s) => String(s ?? "").replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c]);
  const vibrate = (ms) => navigator.vibrate && navigator.vibrate(ms);

  // ---- State: the last state draws in the first frame, marked as old. ----
  let state = null, page = null, touched = false, seekPos = null, seekBar = null;
  let wasRunning = false, runEnd = 0, starting = null;
  try { state = JSON.parse(localStorage.getItem("ar.state")); } catch (e) {}
  const saved = (() => { try { return JSON.parse(localStorage.getItem("ar.page")); } catch (e) { return null; } })();

  // The page where the app opens ([[ui#Where the app opens]]).
  function openingPage(s) {
    if (saved && Date.now() - saved.t < 120000) return saved.p;
    if (!s || !s.activity || s.activity === "off") return "watch";
    return s.kind === "listen" ? "now" : "pad";
  }

  // ---- The connection. ----
  let ws = window.AR_WS, n = 0, open = false, retry = 100;
  const queue = []; // commands sent before the WebSocket opened
  const pending = new Map(); // n -> element to flash on ack

  function connect() {
    ws.onopen = () => {
      open = true; retry = 100;
      const now = Date.now();
      for (const q of queue.splice(0)) {
        if (now - q.at < 1000) ws.send(q.m); else toast("not sent: no connection");
      }
      conn();
    };
    ws.onmessage = (ev) => {
      const m = JSON.parse(ev.data);
      if (m.t === "state") {
        state = m.s;
        app.classList.remove("stale");
        if (!touched && !saved) go(openingPage(state), true);
        render();
        try { localStorage.setItem("ar.state", ev.data.slice(ev.data.indexOf('"s":') + 4, -1)); } catch (e) {}
      } else if (m.t === "ack") {
        const el = pending.get(m.n); pending.delete(m.n);
      } else if (m.t === "err") {
        pending.delete(m.n); toast(m.m); vibrate([20, 40, 20]);
      }
    };
    ws.onclose = () => {
      open = false; app.classList.add("stale"); conn();
      setTimeout(reconnect, retry);
      retry = Math.min(retry * 2, 3000);
    };
  }
  // reconnect opens a new WebSocket only when the current one is closed,
  // so a timer and a return to the app never open two.
  function reconnect() {
    if (ws.readyState <= 1) return;
    ws = new WebSocket(ws.url); connect();
  }
  function conn() { $("#conn").textContent = open ? "" : "connecting"; }

  function send(o, el) {
    o.n = ++n;
    const m = JSON.stringify(o);
    if (el) pending.set(o.n, el);
    if (open) ws.send(m); else { queue.push({ m, at: Date.now() }); if (queue.length > 20) queue.shift(); }
  }

  // Keep the Wi-Fi radio awake while the app is visible, so the first
  // press after a pause does not wait for it ([[clients#Instant presses]]).
  setInterval(() => { if (open && !document.hidden) ws.send('{"t":"ping"}'); }, 400);
  document.addEventListener("visibilitychange", () => {
    if (!document.hidden) { retry = 100; reconnect(); }
  });

  // ---- Press: act on pointerdown, tilt in the same frame. ----
  function press(el, fn, opts = {}) {
    let timer = null, iv = null;
    el.addEventListener("pointerdown", (e) => {
      touched = true;
      el.classList.add("down");
      vibrate(8);
      fn(e);
      if (opts.repeat) timer = setTimeout(() => { iv = setInterval(() => fn(e), opts.repeat); }, 400);
    });
    const end = () => { el.classList.remove("down"); clearTimeout(timer); clearInterval(iv); timer = iv = null; };
    el.addEventListener("pointerup", end);
    el.addEventListener("pointercancel", end);
    el.addEventListener("pointerleave", end);
  }

  // ---- Pivots. ----
  // go shows page p. dir is "fwd" (the next page of the ring: a swipe to
  // the left, or a tap on a header, which is always to the right) or
  // "back"; without dir, the shorter way around the ring.
  function go(p, instant, dir) {
    const from = PAGES.indexOf(page), i = PAGES.indexOf(p), n = PAGES.length;
    if (!dir) dir = (i - from + n) % n <= n / 2 ? "fwd" : "back";
    const moved = p !== page;
    page = p;
    for (const sec of pagesEl.children) {
      sec.classList.remove("fwd", "back");
      sec.classList.toggle("cur", sec.id === "p-" + p);
    }
    if (moved && !instant) {
      const cur = $("#p-" + p);
      [cur, nav].forEach((el) => { el.classList.remove("fwd", "back"); el.offsetWidth; el.classList.add(dir); });
    }
    // The current header first, then the next ones: the last shows cut off.
    nav.innerHTML = PAGES.slice(i).concat(PAGES.slice(0, i)).map((q) => `<b data-p="${q}" class="${q === p ? "on" : ""}">${q}</b>`).join("");
    try { localStorage.setItem("ar.page", JSON.stringify({ p, t: Date.now() })); } catch (e) {}
    if (p !== "pad") hideText();
  }
  // A header tap acts on release, so a swipe that starts on a header does
  // not also select it.
  let nx = 0;
  nav.addEventListener("pointerdown", (e) => { nx = e.clientX; });
  nav.addEventListener("pointerup", (e) => {
    const b = e.target.closest("b");
    if (b && Math.abs(e.clientX - nx) < 10) { touched = true; go(b.dataset.p, false, "fwd"); }
  });

  // A horizontal swipe anywhere but the pad area, the text field, and the
  // volume changes the page. On the pad page, the headers take the swipe.
  let sx = null, sy = 0;
  app.addEventListener("pointerdown", (e) => {
    sx = e.target.closest("#surface, #text, #vol, #bar") ? null : e.clientX; sy = e.clientY;
  });
  app.addEventListener("pointerup", (e) => {
    if (sx === null) return;
    const dx = e.clientX - sx, dy = e.clientY - sy; sx = null;
    if (Math.abs(dx) > 60 && Math.abs(dx) > 2 * Math.abs(dy)) {
      const i = PAGES.indexOf(page);
      go(PAGES[(i + (dx < 0 ? 1 : PAGES.length - 1)) % PAGES.length], false, dx < 0 ? "fwd" : "back");
    }
  });

  // ---- The pad: tap selects, a swipe moves at once and holds. ----
  const surface = $("#surface"), dot = $("#dot");
  let g = null; // the gesture
  const STEP = 28;
  surface.addEventListener("pointerdown", (e) => {
    touched = true;
    surface.setPointerCapture(e.pointerId);
    const r = surface.getBoundingClientRect();
    g = { x: e.clientX, y: e.clientY, r, key: null, hb: null, t: Date.now() };
    dot.style.left = e.clientX - r.left + "px"; dot.style.top = e.clientY - r.top + "px";
    dot.classList.add("on");
  });
  surface.addEventListener("pointermove", (e) => {
    if (!g) return;
    dot.style.left = e.clientX - g.r.left + "px"; dot.style.top = e.clientY - g.r.top + "px";
    const dx = e.clientX - g.x, dy = e.clientY - g.y;
    if (Math.max(Math.abs(dx), Math.abs(dy)) < STEP) return;
    const key = Math.abs(dx) > Math.abs(dy) ? (dx > 0 ? "right" : "left") : (dy > 0 ? "down" : "up");
    if (key === g.key) return;
    if (g.key) send({ t: "k", k: g.key, p: "up" });
    g.key = key;
    send({ t: "k", k: key, p: "down" });
    clearInterval(g.hb);
    g.hb = setInterval(() => send({ t: "k", k: key, p: "hold" }), 250);
    // A new origin, so the finger can turn without lifting.
    g.x = e.clientX; g.y = e.clientY;
    flash(); vibrate(8);
  });
  const endGesture = (e) => {
    if (!g) return;
    clearInterval(g.hb);
    if (g.key) send({ t: "k", k: g.key, p: "up" });
    else if (e.type === "pointerup") { send({ t: "k", k: "select", p: "tap" }); flash(); vibrate(8); }
    g = null;
    dot.classList.remove("on");
  };
  surface.addEventListener("pointerup", endGesture);
  surface.addEventListener("pointercancel", endGesture);
  function flash() { dot.classList.add("step"); setTimeout(() => dot.classList.remove("step"), 90); }

  document.querySelectorAll("[data-k]").forEach((b) => press(b, () => send({ t: "k", k: b.dataset.k, p: "tap" }, b)));

  // ---- Type: the phone keyboard types on the screen. ----
  const text = $("#text");
  $("#typebtn").addEventListener("click", () => {
    text.classList.add("on"); text.value = ""; text.focus();
  });
  text.addEventListener("input", () => send({ t: "txt", v: text.value }));
  text.addEventListener("keydown", (e) => { if (e.key === "Enter") { send({ t: "k", k: "select", p: "tap" }); text.blur(); } });
  text.addEventListener("blur", hideText);
  function hideText() { text.classList.remove("on"); }

  // ---- Volume, on every page. A hold repeats. ----
  let volGuess = null;
  document.querySelectorAll("[data-v]").forEach((b) => press(b, () => {
    const a = b.dataset.v;
    if (state && state.volume && a !== "mute") {
      volGuess = Math.max(0, Math.min(100, (volGuess ?? state.volume.level) + (a === "up" ? 1 : -1)));
      drawVolume();
    }
    send({ t: "vol", a }, b);
  }, { repeat: b.dataset.v === "mute" ? 0 : 150 }));

  // ---- Delegated presses of the drawn pages. ----
  function delegate(root) {
    root.addEventListener("pointerdown", (e) => {
      const el = e.target.closest("[data-a]");
      if (!el) return;
      touched = true;
      el.classList.add("down");
      setTimeout(() => el.classList.remove("down"), 120);
      vibrate(8);
      const [t, id] = el.dataset.a.split(":");
      if (t === "act") {
        send({ t: "act", id }, el);
        const a = state && state.activities.find((x) => x.id === id);
        if (id !== "off") go(a && a.kind === "listen" ? "now" : "pad");
        if (state) { state.activity = id; starting = a ? a.label : id; render(); }
      } else if (t === "media") send({ t: "media", a: id }, el);
      else if (t === "scene") send({ t: "scene", id }, el);
      else if (t === "fix") send({ t: "fix" }, el);
      else if (t === "go") go(id);
      else if (t === "app") {
        const [d, a] = id.split("/");
        send({ t: "app", d, id: a }, el);
        go("pad");
      }
    });
  }
  [$("#p-watch"), $("#p-apps"), $("#p-now"), $("#p-room"), prog].forEach(delegate);
  // A click, not a pointerdown: a swipe that starts on the strip changes the page.
  $("#target").addEventListener("click", (e) => { if (e.target.closest(".np")) go("now"); });

  // ---- Draw. ----
  function render() {
    const s = state;
    if (!s) { $("#p-watch").innerHTML = '<p class="empty">connecting to the room</p>'; return; }
    $("#title").textContent = "armrest · " + s.label;
    if (s.accent) document.documentElement.style.setProperty("--accent", s.accent);

    // Progress, or the fix line.
    let p = "";
    const steps = s.progress || [];
    // Keep the result on screen for a moment, so the person sees the ✓.
    if (wasRunning && !s.running) { runEnd = Date.now(); setTimeout(render, 2600); }
    wasRunning = s.running;
    if (s.running) starting = null;
    const showSteps = s.running || steps.some((x) => x.status === "fail") || Date.now() - runEnd < 2500;
    if (showSteps) {
      p = steps.map((x) => `<span class="${x.status}">${esc(x.label)} ${x.status === "done" ? "✓" : x.status === "fail" ? "✕ " + esc(x.detail) : esc(x.detail || "…")}</span>`).join("");
      if (!s.running) p += '<button data-a="fix">fix</button>';
    } else if (starting) {
      p = `<span class="wait">starting ${esc(starting)}…</span>`;
    } else if (s.activity && !s.match) {
      p = '<span>the room changed</span><button data-a="fix">fix</button>';
    }
    prog.innerHTML = p;

    // watch
    // The active activity shows what plays now in place of its hint.
    const nw = s.now, live = nw && (nw.title || nw.app);
    $("#p-watch").innerHTML = s.activities.map((a) => {
      const on = a.id === s.activity, l = on && live;
      const hint = l ? [nw.app, nw.title].filter(Boolean).join(" · ").toLowerCase() : a.hint || "";
      return `<button class="act t${on ? " on" : ""}${l && nw.art ? " has" : ""}" data-a="act:${a.id}">${l && nw.art ? thumb(nw.art) : ""}<span class="l">${esc(a.label)}</span><span class="h">${esc(hint)}</span></button>`;
    }).join("") + `<button class="act t off${s.activity === "off" ? " on" : ""}" data-a="act:off"><span class="l">off</span><span class="h">everything</span></button>`;

    // pad
    const pad = s.pad;
    // What plays now on the device of the pad: a tap opens the now page.
    if (pad && nw && nw.title && nw.device === pad.device) {
      $("#target").innerHTML = `<div class="np">${nw.art ? thumb(nw.art) : ""}<span><b>${esc(nw.title)}</b>${esc([nw.app, nw.subtitle].filter(Boolean).join(" · ").toLowerCase())}</span></div>`;
    } else {
      $("#target").innerHTML = pad ? `controls <b>${esc(pad.label)}</b>${pad.online ? (nw && nw.app && nw.device === pad.device ? " · " + esc(nw.app.toLowerCase()) : "") : " · offline"}` : "nothing is on · start an activity on <b>watch</b>";
    }
    $("#typebtn").classList.toggle("dis", !(pad && pad.text));

    // now. While a finger seeks on the bar, the page stays as it is.
    if (seekPos !== null) {
      // nothing
    } else if (nw && nw.title) {
      const art = nw.art ? ` img" style="background-image:url('${esc(nw.art)}')` : "";
      $("#p-now").innerHTML =
        `<div id="art" class="${s.kind === "watch" ? "wide" : ""}${art}">${esc((nw.title[0] || "").toLowerCase())}</div>` +
        `<div id="napp">${esc(nw.app ? nw.label + " · " + nw.app : nw.label)}</div>` +
        `<div id="ntitle">${esc(nw.title)}</div><div id="nsub">${esc(nw.subtitle || "")}</div>` +
        `<div id="bar"><i></i></div><div id="times"><span id="tpos"></span><span>${fmt(nw.duration)}</span></div>` +
        `<div class="row"><button class="ib t" data-a="media:previous"><i>${ICON.prev}</i></button>` +
        `<button class="ib big t" data-a="media:play-pause"><i>${nw.playing ? ICON.pause : ICON.play}</i></button>` +
        `<button class="ib t" data-a="media:next"><i>${ICON.next}</i></button></div>`;
      tick();
    } else if (nw && nw.app) {
      $("#p-now").innerHTML = `<p class="empty">${esc(nw.label)} shows <b>${esc(nw.app)}</b></p>`;
    } else {
      $("#p-now").innerHTML = '<p class="empty">nothing plays<br>start <b data-a="go:watch">music or a film</b></p>';
    }

    // apps: the tiles of Windows Phone 7, one color each, the name at the
    // bottom left. One tap opens the app, and turns the room on first.
    const apps = s.apps || [];
    const pages = ALL_PAGES.filter((q) => q !== "apps" || apps.length);
    if (pages.join() !== PAGES.join()) {
      PAGES = pages;
      go(PAGES.includes(page) ? page : "watch", true);
    }
    $("#p-apps").innerHTML = apps.length ? `<div class="tiles">${apps.map((a) =>
      `<button class="tile app t" data-a="app:${esc(a.device)}/${esc(a.id)}"${a.color ? ` style="background:${esc(a.color)}"` : ""}><span class="ic">${esc((a.label[0] || "").toLowerCase())}</span>${esc(a.label)}</button>`
    ).join("")}</div>` : "";

    // room
    const tiles = (s.scenes || []).map((x) => `<button class="tile t" data-a="scene:${x.id}">${esc(x.label)}</button>`).join("");
    $("#p-room").innerHTML = (tiles ? `<div class="tiles">${tiles}</div>` : "") + "<h2>devices</h2>" + s.devices.map((d) => {
      const st = d.state;
      let v = !st.online ? '<span class="bad">offline</span>' : !st.observed ? `<span class="as">${esc(st.power || "unknown")}, assumed</span>` :
        `<span class="${st.power === "off" ? "off" : ""}">${esc(word(st))}</span>`;
      return `<div class="dev"><span>${esc(d.label)}</span>${v}</div>`;
    }).join("");

    volGuess = null;
    drawVolume();
  }

  function thumb(u) { return `<i class="th" style="background-image:url('${esc(u)}')"></i>`; }

  function word(st) {
    if (st.power === "warming") return "warming up";
    if (st.power === "off") return "off";
    return [st.power, st.input && "input " + st.input, st.app].filter(Boolean).join(" · ");
  }

  function drawVolume() {
    const v = state && state.volume, el = $("#vlevel");
    if (!v) { el.innerHTML = "&nbsp;<small>no volume</small>"; el.classList.remove("muted"); return; }
    el.classList.toggle("muted", v.muted);
    el.innerHTML = (v.muted ? "mute" : (volGuess ?? v.level)) + `<small>${esc(v.label)}${v.observed ? "" : " · assumed"}</small>`;
  }

  // The position moves forward on the phone; the server sends only changes.
  function tick() {
    const nw = state && state.now, bar = $("#bar i"), tp = $("#tpos");
    if (!nw || !bar) return;
    let pos = nw.position;
    if (nw.playing && nw.since) pos += (Date.now() - Date.parse(nw.since)) / 1000;
    if (seekPos !== null) pos = seekPos;
    if (nw.duration) { pos = Math.min(pos, nw.duration); bar.style.width = (100 * pos / nw.duration) + "%"; }
    tp.textContent = fmt(pos);
  }
  setInterval(() => { if (page === "now" && !document.hidden) tick(); }, 1000);

  // ---- Seek: a drag on the bar of the now page. ----
  // The bar shows the new time under the finger; the seek goes on release,
  // and the bar keeps the new position until the device reports it.
  // seekPos and seekBar are declared at the top: render reads seekPos.
  function seekAt(e) {
    const nw = state && state.now, r = seekBar.getBoundingClientRect();
    const f = Math.max(0, Math.min(1, (e.clientX - r.left) / r.width));
    seekPos = f * nw.duration;
    tick();
  }
  $("#p-now").addEventListener("pointerdown", (e) => {
    const bar = e.target.closest("#bar");
    if (!bar || !state || !state.now || !state.now.duration) return;
    touched = true;
    seekBar = bar;
    bar.classList.add("seek");
    bar.setPointerCapture(e.pointerId);
    vibrate(8);
    seekAt(e);
  });
  $("#p-now").addEventListener("pointermove", (e) => { if (seekBar && seekPos !== null) seekAt(e); });
  $("#p-now").addEventListener("pointerup", () => {
    if (!seekBar || seekPos === null) return;
    const pos = Math.round(seekPos);
    send({ t: "seek", pos });
    // Show the new position at once; the state of the device confirms it.
    state.now.position = pos;
    state.now.since = new Date().toISOString();
    seekBar.classList.remove("seek");
    seekBar = null; seekPos = null;
    render();
  });
  $("#p-now").addEventListener("pointercancel", () => {
    if (!seekBar) return;
    seekBar.classList.remove("seek");
    seekBar = null; seekPos = null;
    render();
  });
  function fmt(t) {
    if (!t) return "";
    t = Math.floor(t);
    const h = Math.floor(t / 3600), m = Math.floor(t / 60) % 60, s = String(t % 60).padStart(2, "0");
    return h ? `${h}:${String(m).padStart(2, "0")}:${s}` : `${m}:${s}`;
  }

  let toastTimer;
  function toast(m) {
    const t = $("#toast");
    t.textContent = m; t.classList.add("on");
    clearTimeout(toastTimer); toastTimer = setTimeout(() => t.classList.remove("on"), 2500);
  }

  // First frame: the cached state and the opening page. A page in the URL
  // (for example from the NFC tag) wins over the guess.
  const asked = new URLSearchParams(location.search).get("page");
  if (asked) touched = true;
  go(PAGES.includes(asked) ? asked : openingPage(state), true);
  render();
  if (ws.readyState === 1) ws.onopen = null, open = true;
  connect();
  if (ws.readyState === 1) ws.onopen();
  conn();

  if ("serviceWorker" in navigator && (location.protocol === "https:" || location.hostname === "localhost")) {
    navigator.serviceWorker.register("/sw.js");
  }
})();
