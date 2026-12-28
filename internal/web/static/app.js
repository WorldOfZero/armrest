// Armrest web app. Plain JavaScript, no framework: it must draw in the
// first frame and send a press at finger down (design/ui.md, design/clients.md).
"use strict";
(() => {
  const $ = (s) => document.querySelector(s);
  const app = $("#app"), pagesEl = $("#pages"), nav = $("#pivots"), prog = $("#progress");
  // The pages, in the order of the ring. "apps" shows only when a device
  // has apps.
  const ALL_PAGES = ["watch", "pad", "now", "apps", "room"];
  let PAGES = ALL_PAGES.slice();
  const ICON = {
    prev: '<svg viewBox="0 0 24 24"><path d="M19 5v14l-9-7zM6 5v14"/></svg>',
    next: '<svg viewBox="0 0 24 24"><path d="M5 5v14l9-7zM18 5v14"/></svg>',
    close: '<svg viewBox="0 0 24 24"><path d="M6 6l12 12M18 6 6 18"/></svg>',
    cc: '<svg viewBox="0 0 24 24"><rect x="2.5" y="5" width="19" height="14" rx="2"/><path d="M10.5 10a2.5 2.5 0 1 0 0 4M17.5 10a2.5 2.5 0 1 0 0 4"/></svg>',
    play: '<svg viewBox="0 0 24 24"><path d="M7 4v16l13-8z"/></svg>',
    back10: '<svg viewBox="0 0 24 24"><path d="M4 12a8 8 0 1 0 2.3-5.7M4 4v4h4"/><text x="12.5" y="15.5" text-anchor="middle">10</text></svg>',
    fwd30: '<svg viewBox="0 0 24 24"><path d="M20 12a8 8 0 1 1-2.3-5.7M20 4v4h-4"/><text x="11.5" y="15.5" text-anchor="middle">30</text></svg>',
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
    return s.pad ? "pad" : "now";
  }

  // ---- The connection. ----
  let ws = window.AR_WS, n = 0, open = false, retry = 100;
  const queue = []; // commands sent before the WebSocket opened
  const pending = new Map(); // n -> element to flash on ack
  // A phone that slept can keep a WebSocket that looks open but is dead:
  // a press on it waits for TCP to give up, seconds later. lastRx is the
  // time of the last message from the server; a send after a silence asks
  // the server at once, and with no answer in PROBE ms the app dials again
  // and sends the presses that got no answer on the new connection.
  const PROBE = 300;
  let lastRx = Date.now(), probe = null;
  const unsure = [];
  function heard() { lastRx = Date.now(); unsure.length = 0; clearTimeout(probe); probe = null; }
  function check() {
    if (!open || probe) return;
    try { ws.send('{"t":"ping"}'); } catch (e) {}
    probe = setTimeout(() => { probe = null; if (Date.now() - lastRx > PROBE) redial(); }, PROBE);
  }
  function redial() {
    const old = ws;
    old.onopen = old.onclose = old.onmessage = null;
    try { old.close(); } catch (e) {}
    open = false; app.classList.add("stale"); conn();
    const now = Date.now();
    for (const m of unsure.splice(0)) queue.push({ m, at: now });
    ws = new WebSocket(old.url); connect();
  }

  function connect() {
    ws.onopen = () => {
      open = true; retry = 100; heard();
      const now = Date.now();
      for (const q of queue.splice(0)) {
        if (now - q.at < 1000) ws.send(q.m); else toast("not sent: no connection");
      }
      conn();
    };
    ws.onmessage = (ev) => {
      heard();
      const m = JSON.parse(ev.data);
      if (m.t === "hello") {
        update(m.app);
        sources = m.search || [];
        $("#sbtn").style.display = sources.length ? "" : "none";
      } else if (m.t === "found") {
        if (m.n === sN) { sGroups[m.g.source] = m.g; drawSearch(); }
      } else if (m.t === "state") {
        state = m.s;
        watchAsks(state);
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
  // update reloads the page when the server has a newer one. The page
  // opens from the cache and a new one loads in the background, but an app
  // on the home screen is often resumed, not started again, so it kept an
  // old page. Once for each version, so a failed load cannot loop.
  function update(v) {
    const mine = document.querySelector('meta[name="armrest-version"]').content;
    if (!v || v === mine) return;
    try { if (sessionStorage.getItem("ar.reload") === v) return; sessionStorage.setItem("ar.reload", v); } catch (e) { return; }
    const clear = window.caches ? caches.keys().then((ks) => Promise.all(ks.map((k) => caches.delete(k)))) : Promise.resolve();
    clear.catch(() => {}).then(() => location.reload());
  }
  function conn() { $("#conn").textContent = open ? "" : "connecting"; }

  function send(o, el) {
    o.n = ++n;
    const m = JSON.stringify(o);
    if (el) pending.set(o.n, el);
    if (open) {
      ws.send(m);
      if (Date.now() - lastRx > 1000) { unsure.push(m); check(); }
    } else { queue.push({ m, at: Date.now() }); if (queue.length > 20) queue.shift(); }
  }

  // Keep the Wi-Fi radio awake while the app is visible, so the first
  // press after a pause does not wait for it ([[clients#Instant presses]]).
  // A ping that gets no answer for 2.5 s means a dead connection.
  setInterval(() => {
    if (!open || document.hidden) return;
    if (Date.now() - lastRx > 2500) { redial(); return; }
    ws.send('{"t":"ping"}');
  }, 400);
  // On a return to the app, test the connection at once, before a press.
  const wake = () => { if (document.hidden) return; retry = 100; if (ws.readyState <= 1) check(); else reconnect(); };
  document.addEventListener("visibilitychange", wake);
  window.addEventListener("pageshow", wake);
  window.addEventListener("online", wake);

  // ---- Press: a round button inverts in the same frame as the finger,
  // and acts when the finger lifts on it without a pull, so a swipe across
  // the buttons moves the page and presses nothing. A button that repeats
  // while held (volume) acts on finger down. ----
  function press(el, fn, opts = {}) {
    let timer = null, iv = null, at = null;
    el.addEventListener("pointerdown", (e) => {
      touched = true;
      el.classList.add("down");
      if (!opts.repeat) { at = { x: e.clientX, y: e.clientY }; return; }
      vibrate(8);
      fn(e);
      timer = setTimeout(() => { iv = setInterval(() => fn(e), opts.repeat); }, 400);
    });
    const end = (e) => {
      el.classList.remove("down"); clearTimeout(timer); clearInterval(iv); timer = iv = null;
      const a = at; at = null;
      if (a && e.type === "pointerup" && !dragging() && Math.hypot(e.clientX - a.x, e.clientY - a.y) < 14) { vibrate(8); fn(e); }
    };
    el.addEventListener("pointerup", end);
    el.addEventListener("pointercancel", end);
    el.addEventListener("pointerleave", (e) => { if (!at) end(e); });
  }

  // ---- Pages: apps only when a device has apps; pad only when the
  // activity has a pad device (not for music), or while one starts. ----
  let padSoon = 0;
  function syncPages(s) {
    const pad = !!(s && s.pad) || Date.now() < padSoon;
    const pages = ALL_PAGES.filter((q) => (q !== "apps" || (s && s.apps && s.apps.length)) && (q !== "pad" || pad));
    if (pages.join() === PAGES.join()) return;
    PAGES = pages;
    if (!PAGES.includes(page)) go(page === "pad" && s && s.now ? "now" : "watch", true);
    else go(page, true);
  }
  // toPad shows pad at once, before the state says the activity has it.
  function toPad() {
    padSoon = Date.now() + 8000;
    setTimeout(() => state && syncPages(state), 8100);
    syncPages(state);
    go("pad");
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
    panoAt(0);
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

  // A horizontal pull moves the page with the finger: past a quarter of
  // the width, or a flick, it goes to the next page, else it springs back.
  // A pull starts anywhere but the pad area, the text field, the volume,
  // the seek bar, and the round buttons, which act on finger down; on the
  // pad page that leaves the headers and the line of what plays.
  let drag = null, dragEnd = 0;
  const NOSTART = "#surface, #textrow, #vol, #bar";
  function dragEls() { return [$("#p-" + page), nav]; }
  app.addEventListener("pointerdown", (e) => {
    drag = e.target.closest(NOSTART) ? null : { x: e.clientX, y: e.clientY, t: Date.now(), on: false, dx: 0 };
  });
  app.addEventListener("pointermove", (e) => {
    if (!drag) return;
    const dx = e.clientX - drag.x, dy = e.clientY - drag.y;
    if (!drag.on) {
      if (Math.abs(dy) > 12 && Math.abs(dy) > Math.abs(dx)) { drag = null; return; }
      if (Math.abs(dx) < 12 || Math.abs(dx) < 1.5 * Math.abs(dy)) return;
      drag.on = true;
      untilt();
      document.querySelectorAll(".down").forEach((el) => el.classList.remove("down"));
      pressedA = null;
      dragEls().forEach((el) => { el.classList.remove("fwd", "back"); el.style.transition = "none"; });
    }
    drag.dx = dx;
    const w = app.clientWidth, fade = 1 - Math.min(.6, Math.abs(dx) / w);
    // Panorama: the headers move at half the speed of the page, and the
    // background less.
    const [cur, hdr] = dragEls();
    cur.style.transform = `translateX(${dx}px)`; cur.style.opacity = fade;
    hdr.style.transform = `translateX(${dx * .5}px)`; hdr.style.opacity = fade;
    panoAt(dx * .12, true);
  });
  function endDrag(commit) {
    const d = drag; drag = null;
    if (!d || !d.on) return;
    dragEnd = Date.now();
    const w = app.clientWidth, v = Math.abs(d.dx) / Math.max(1, Date.now() - d.t);
    const next = commit && (Math.abs(d.dx) > w / 4 || (v > .5 && Math.abs(d.dx) > 40));
    dragEls().forEach((el) => { el.style.transition = next ? "none" : "transform .15s, opacity .15s"; el.style.transform = ""; el.style.opacity = ""; });
    if (!next) panoAt(0);
    setTimeout(() => dragEls().forEach((el) => { el.style.transition = ""; }), 160);
    if (next) {
      const i = PAGES.indexOf(page);
      go(PAGES[(i + (d.dx < 0 ? 1 : PAGES.length - 1)) % PAGES.length], false, d.dx < 0 ? "fwd" : "back");
    }
  }
  app.addEventListener("pointerup", () => endDrag(true));
  app.addEventListener("pointercancel", () => endDrag(false));
  const dragging = () => (drag && drag.on) || Date.now() - dragEnd < 300;

  // The tilt of Metro: a pressed tile leans toward the finger, in the same
  // frame, and comes back when the finger lifts.
  let tilted = null;
  function tilt(el, e) {
    const r = el.getBoundingClientRect();
    const px = (e.clientX - r.left) / r.width - .5, py = (e.clientY - r.top) / r.height - .5;
    const k = Math.min(1, 160 / r.width); // a wide row leans less
    el.style.transition = "none";
    el.style.transform = `perspective(700px) rotateX(${(-py * 14 * k).toFixed(1)}deg) rotateY(${(px * 14 * k).toFixed(1)}deg) scale(.97)`;
    tilted = el;
  }
  function untilt() {
    if (!tilted) return;
    const el = tilted; tilted = null;
    el.style.transition = "transform .12s"; el.style.transform = "";
  }

  // ---- The pad: tap selects, a swipe moves at once and holds. ----
  const surface = $("#surface"), dot = $("#dot");
  let g = null; // the gesture
  const STEP = 18;
  // Gestures: a double tap is play-pause, and a tap of two fingers is back.
  // A double tap needs the select of the first tap to wait for a second
  // one, so it works only while something is loaded on the pad device (in
  // playback); in menus a tap selects at once.
  const DOUBLE = 250;
  let selWait = null, tapAt = 0;
  const loaded = () => !!(state && state.pad && state.now && state.now.title && state.now.device === state.pad.device);
  // A way off the pad, without reaching for the headers: a swipe of two
  // fingers moves the page. Both fingers must stay down and move the same
  // way, so a thumb or a palm that brushes the glass during a swipe does
  // not turn the swipe into a page change. (A pull from the edge of the pad
  // also moved the page, but a swipe to the right starts at the left edge,
  // so it moved the page when a key was meant.)
  // padAt is the last touch of the pad: Android takes a swipe from the edge
  // of the screen as its back gesture, so a back just after a touch of the
  // pad is a swipe, not back.
  let padAt = 0;
  surface.addEventListener("pointerdown", (e) => {
    touched = true;
    padAt = Date.now();
    if (g && e.pointerId !== g.id) {
      // A second finger: a tap of two fingers, or a swipe of two fingers
      // that changes the page.
      // The second finger often lands a little after the first has
      // moved: within 250 ms the key that the first finger began is let go.
      if (!g.p2 && g.key && Date.now() - g.t < 250) { send({ t: "k", k: g.key, p: "up" }); clearInterval(g.hb); g.key = null; }
      if (!g.key && !g.p2) { g.two = true; g.p2 = { id: e.pointerId, x0: e.clientX, y0: e.clientY, x: e.clientX, y: e.clientY }; surface.setPointerCapture(e.pointerId); }
      return;
    }
    surface.setPointerCapture(e.pointerId);
    const r = surface.getBoundingClientRect();
    g = { id: e.pointerId, x: e.clientX, y: e.clientY, x0: e.clientX, y0: e.clientY, r, key: null, hb: null, t: Date.now() };
    dot.style.left = e.clientX - r.left + "px"; dot.style.top = e.clientY - r.top + "px";
    dot.classList.add("on");
    if (selWait && Date.now() - tapAt < DOUBLE) {
      clearTimeout(selWait); selWait = null;
      g.dbl = true;
      send({ t: "k", k: "play-pause", p: "tap" }); guessPlay();
      flash(); vibrate([8, 40, 8]);
    }
  });
  surface.addEventListener("pointermove", (e) => {
    padAt = Date.now();
    if (g && g.p2 && e.pointerId === g.p2.id) { g.p2.x = e.clientX; g.p2.y = e.clientY; return; }
    if (!g || e.pointerId !== g.id || g.dbl) return;
    if (g.two && !g.paged && g.p2.up && Date.now() - g.p2.up > 150) { g.two = false; g.x = e.clientX; g.y = e.clientY; }
    if (g.two) {
      const dx = e.clientX - g.x0, dy = e.clientY - g.y0, dx2 = g.p2.x - g.p2.x0;
      if (!g.paged && Math.abs(dx) > 50 && Math.abs(dx) > 1.5 * Math.abs(dy) && Math.sign(dx2) === Math.sign(dx) && Math.abs(dx2) > 30) {
        g.paged = true;
        const i = PAGES.indexOf(page);
        go(PAGES[(i + (dx < 0 ? 1 : PAGES.length - 1)) % PAGES.length], false, dx < 0 ? "fwd" : "back");
        vibrate(8);
      }
      return;
    }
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
    padAt = Date.now();
    if (g && g.p2 && e.pointerId === g.p2.id) {
      // The second finger lifted. A tap of two fingers lifts both at once;
      // when it lifts alone and the first finger goes on, it was a brush:
      // the swipe goes on as one finger, from where the finger is now.
      g.p2.up = Date.now();
      return;
    }
    if (!g || e.pointerId !== g.id) return;
    if (g.two && !g.paged && g.p2.up && Date.now() - g.p2.up > 150) g.two = false;
    clearInterval(g.hb);
    const still = Math.hypot(e.clientX - g.x0, e.clientY - g.y0) < STEP;
    if (g.key) send({ t: "k", k: g.key, p: "up" });
    else if (g.dbl) { /* sent at the second finger down */ }
    else if (g.two) { if (e.type === "pointerup" && still && !g.paged) { send({ t: "k", k: "back", p: "tap" }); flash(); vibrate(8); } }
    else if (e.type === "pointerup") {
      if (loaded()) {
        tapAt = Date.now();
        selWait = setTimeout(() => { selWait = null; send({ t: "k", k: "select", p: "tap" }); }, DOUBLE);
      } else send({ t: "k", k: "select", p: "tap" });
      flash(); vibrate(8);
    }
    g = null;
    dot.classList.remove("on");
  };
  surface.addEventListener("pointerup", endGesture);
  surface.addEventListener("pointercancel", endGesture);
  function flash() { dot.classList.add("step"); setTimeout(() => dot.classList.remove("step"), 90); }

  document.querySelectorAll("[data-k]").forEach((b) => press(b, () => {
    send({ t: "k", k: b.dataset.k, p: "tap" }, b);
    if (b.dataset.k === "play-pause") guessPlay();
  }));

  // ---- Type: the phone keyboard types on the screen. ----
  const text = $("#text"), textRow = $("#textrow");
  $("#typebtn").addEventListener("click", () => {
    textRow.classList.add("on"); text.value = ""; typed = ""; text.focus();
  });
  // The device inserts what it gets, so the phone sends the change from
  // what it sent before: letters deleted at the end, then letters added.
  // An edit in the middle deletes back to it and types the rest again.
  let typed = "";
  text.addEventListener("input", () => {
    const now = [...text.value], was = [...typed];
    let p = 0;
    while (p < now.length && p < was.length && now[p] === was[p]) p++;
    typed = text.value;
    send({ t: "txt", v: text.value, del: was.length - p, ins: now.slice(p).join("") });
  });
  // Go on the phone keyboard is enter on the screen: it sends the search.
  text.addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); send({ t: "k", k: "enter", p: "tap" }); text.blur(); } });
  text.addEventListener("blur", hideText);
  function hideText() { textRow.classList.remove("on"); text.classList.remove("ask"); }
  // Clear deletes all that was typed, on the screen too. The button keeps
  // the focus in the field, so the keyboard stays open.
  const clearBtn = $("#clear");
  clearBtn.addEventListener("pointerdown", (e) => { e.preventDefault(); e.stopPropagation(); });
  clearBtn.addEventListener("click", (e) => {
    e.preventDefault();
    const n = [...typed].length;
    if (n) send({ t: "txt", v: "", del: n, ins: "" });
    text.value = ""; typed = ""; vibrate(8); text.focus();
  });

  // When the pad device shows its keyboard (a search field on the Shield),
  // the phone opens its own: the field shows on the pad, and it gets the
  // focus. A phone shows its keyboard for a focus soon after a tap (Chrome
  // on Android: the tap on select that opened the field); else, as on an
  // iPhone, the field shows and one tap on it opens the keyboard.
  let asks = null; // the asks of the last state; null before the first
  function watchAsks(s) {
    const p = s.pad, a = p ? p.asks || 0 : 0;
    if (asks !== null && a > asks && p.text) askText();
    asks = a;
    if (p && !p.field && document.activeElement !== text) hideText();
  }
  function askText() {
    if (page !== "pad") toPad();
    text.value = ""; typed = "";
    textRow.classList.add("on"); text.classList.add("ask");
    text.focus();
    setTimeout(() => text.classList.remove("ask"), 1500);
  }

  // ---- Volume, on every page. A hold repeats. ----
  // Physical keys: a D-pad, a keyboard or a remote on the phone. Arrows
  // hold as a swipe does, Enter selects, Escape goes back.
  const ARROWS = { ArrowUp: "up", ArrowDown: "down", ArrowLeft: "left", ArrowRight: "right" };
  const held = {};
  document.addEventListener("keydown", (e) => {
    if (e.target === text || e.target === sq) return;
    const k = ARROWS[e.key];
    if (k) {
      e.preventDefault();
      if (held[k]) return;
      touched = true;
      send({ t: "k", k, p: "down" });
      held[k] = setInterval(() => send({ t: "k", k, p: "hold" }), 250);
      flash(); vibrate(8);
      return;
    }
    if (e.repeat) return;
    const tap = { Enter: "select", " ": "select", Escape: "back", Backspace: "back", BrowserBack: "back", GoBack: "back", ContextMenu: "menu", Home: "home" }[e.key];
    if (tap) { e.preventDefault(); touched = true; send({ t: "k", k: tap, p: "tap" }); flash(); return; }
    const vol = { AudioVolumeUp: "up", AudioVolumeDown: "down", AudioVolumeMute: "mute" }[e.key];
    if (vol) { e.preventDefault(); send({ t: "vol", a: vol }); return; }
    if (e.key === "MediaPlayPause") { e.preventDefault(); send({ t: "media", a: "play-pause" }); guessPlay(); }
  });
  document.addEventListener("keyup", (e) => {
    const k = ARROWS[e.key];
    if (!k || !held[k]) return;
    clearInterval(held[k]); delete held[k];
    send({ t: "k", k, p: "up" });
  });
  window.addEventListener("blur", () => {
    for (const k in held) { clearInterval(held[k]); delete held[k]; send({ t: "k", k, p: "up" }); }
  });

  // The volume the phone asks for. It stays until the device reports it,
  // or 2 s after the last press: a report of an older level does not move
  // the number back. A device that sets a level gets the level ("set"),
  // and the server sends only the last one; a hold goes faster after 1 s.
  let volGuess = null, volAt = 0, volHeld = 0;
  document.querySelectorAll("[data-v]:not(#vlevel)").forEach((b) => press(b, (e) => {
    const a = b.dataset.v, v = state && state.volume;
    if (!v) { send({ t: "vol", a }, b); return; }
    const now = Date.now();
    volHeld = now - volAt < 300 ? volHeld + 1 : 0;
    const step = volHeld > 6 ? 2 : 1;
    volGuess = Math.max(0, Math.min(v.max || 100, (volGuess ?? v.level) + (a === "up" ? step : -step)));
    volAt = now;
    drawVolume();
    if (v.settable) send({ t: "vol", a: "set", pos: volGuess }, b);
    else send({ t: "vol", a }, b);
  }, { repeat: 150 }));

  // The number: a tap mutes, and a drag sets the level, one step for each
  // 6 px left or right. It inverts while the finger is on it.
  const vl = $("#vlevel");
  let vd = null;
  vl.addEventListener("pointerdown", (e) => {
    touched = true;
    vl.setPointerCapture(e.pointerId);
    vl.classList.add("down");
    vd = { x: e.clientX, on: false, from: null };
  });
  vl.addEventListener("pointermove", (e) => {
    const v = state && state.volume;
    if (!vd || !v || v.muted) return;
    const dx = e.clientX - vd.x;
    if (!vd.on) {
      if (Math.abs(dx) < 10) return;
      vd.on = true; vd.from = volGuess ?? v.level; vd.x = e.clientX;
      return;
    }
    const want = Math.max(0, Math.min(v.max || 100, vd.from + Math.round(dx / 6)));
    const was = volGuess ?? v.level;
    if (want === was) return;
    volGuess = want; volAt = Date.now();
    drawVolume();
    if (v.settable) send({ t: "vol", a: "set", pos: want });
    else for (let i = 0; i < Math.abs(want - was); i++) send({ t: "vol", a: want > was ? "up" : "down" });
  });
  const vEnd = (cancel) => {
    vl.classList.remove("down");
    const d = vd; vd = null;
    if (!d || cancel) return;
    if (!d.on) { vibrate(8); send({ t: "vol", a: "mute" }, vl); }
  };
  vl.addEventListener("pointerup", () => vEnd(false));
  vl.addEventListener("pointercancel", () => vEnd(true));
  // keepGuess tells whether the guess stays after a new state.
  function keepGuess(v) {
    if (volGuess === null || !v) return false;
    if (Date.now() - volAt > 2000) return false;
    return !(v.level === volGuess && Date.now() - volAt > 400);
  }

  // ---- Delegated presses of the drawn pages. ----
  // pressedA is the data-a of the button under the finger; keepPressed puts
  // the pressed look on it after each drawing, until the finger lifts.
  let pressedA = null;
  function keepPressed() {
    document.querySelectorAll("[data-a].down").forEach((e) => { if (e.dataset.a !== pressedA) e.classList.remove("down"); });
    if (pressedA) document.querySelectorAll(`[data-a="${CSS.escape(pressedA)}"]`).forEach((e) => { if (!e.matches(".tile, .act")) e.classList.add("down"); });
  }
  for (const ev of ["pointerup", "pointercancel"]) document.addEventListener(ev, () => { if (pressedA) { pressedA = null; keepPressed(); } }, true);
  setInterval(() => { if (pressedA && Date.now() - lastTouch > 3000) { pressedA = null; keepPressed(); } }, 1000);
  function delegate(root) {
    // A round button inverts, and a tile or a row of watch tilts. Both act
    // on the tap: when the finger lifts on them with no pull, so a pull
    // that starts on them moves the page and does not press them.
    let tap = null;
    root.addEventListener("pointerdown", (e) => {
      const el = e.target.closest("[data-a]");
      if (!el) return;
      touched = true;
      if (el.matches(".tile, .act")) { tilt(el, e); tap = { el, x: e.clientX, y: e.clientY }; return; }
      // The page can draw again at once (play-pause changes the state), so
      // the pressed look follows the data-a of the button, not the element.
      pressedA = el.dataset.a;
      el.classList.add("down");
      keepPressed();
      tap = { a: el.dataset.a, x: e.clientX, y: e.clientY };
    });
    root.addEventListener("pointerup", (e) => {
      const tp = tap; tap = null;
      untilt();
      if (tp && tp.a) {
        // A round button acts on release, on the same button, with no pull.
        // The page can draw again while the finger is down, so the button
        // is found again by its data-a.
        const el = e.target.closest("[data-a]") || document.elementFromPoint(e.clientX, e.clientY)?.closest("[data-a]");
        if (el && el.dataset.a === tp.a && !dragging() && Math.hypot(e.clientX - tp.x, e.clientY - tp.y) <= 14) act(el);
        return;
      }
      if (!tp || dragging() || Math.hypot(e.clientX - tp.x, e.clientY - tp.y) > 14) return;
      if (e.target.closest("[data-a]") !== tp.el) return;
      act(tp.el);
    });
    root.addEventListener("pointercancel", () => { tap = null; untilt(); });
    function act(el) {
      vibrate(8);
      const a = el.dataset.a, c = a.indexOf(":"), t = a.slice(0, c), id = a.slice(c + 1);
      if (t === "act") {
        send({ t: "act", id }, el);
        const a = state && state.activities.find((x) => x.id === id);
        if (id !== "off") { if (a && a.pad) toPad(); else go("now"); }
        if (state) { state.activity = id; starting = a ? a.label : id; render(); }
      } else if (t === "media") { send({ t: "media", a: id }, el); if (id === "play-pause") guessPlay(); }
      else if (t === "scene") send({ t: "scene", id }, el);
      else if (t === "skip") skip(+id);
      else if (t === "key") send({ t: "k", k: id, p: "tap" }, el);
      else if (t === "cc") {
        // The captions key opens a subtitles panel in apps such as YouTube,
        // and a second captions key does not close it: back does. So for
        // a while after a tap the button closes the panel. The panel is a
        // guess (the device does not report it), so the button looks assumed.
        if (Date.now() < ccOpen) { send({ t: "k", k: "back", p: "tap" }, el); ccOpen = 0; }
        else { send({ t: "k", k: "captions", p: "tap" }, el); ccOpen = Date.now() + CC_OPEN; setTimeout(render, CC_OPEN + 50); }
        render();
      }
      else if (t === "ctl") { send({ t: "ctl", id }, el); guessCtl(id); }
      else if (t === "fix") send({ t: "fix" }, el);
      else if (t === "mv") {
        musView = id;
        render();
        if (id === "queue") { const c = $("#mv-queue .cur"); if (c) $("#mv-queue").scrollTop = c.offsetTop - 8; }
        if (id === "lyrics") lyricsTick(true);
      }
      else if (t === "q") { send({ t: "queue", id }, el); musView = "playing"; render(); }
      else if (t === "play") { send({ t: "play", id }, el); remember(sq.value.trim()); closeSearch(); go("now"); }
      else if (t === "sf") { sFilter = id; drawSearch(); }
      else if (t === "rq") { sq.value = id; runSearch(); }
      else if (t === "go") go(id);
      else if (t === "app") {
        const [d, a] = id.split("/");
        send({ t: "app", d, id: a }, el);
        toPad();
      }
    }
  }
  [$("#p-watch"), $("#p-apps"), $("#p-now"), $("#p-room"), prog, $("#srch")].forEach(delegate);
  // A click, not a pointerdown: a swipe that starts on the strip changes the page.
  // Only a tap that starts on the line: the click that follows a tap on
  // another page (an app tile, which opens pad) must not open now.
  let npDown = 0;
  $("#target").addEventListener("pointerdown", () => { npDown = Date.now(); });
  $("#target").addEventListener("click", (e) => {
    const ok = Date.now() - npDown < 800; npDown = 0;
    if (ok && !dragging() && e.target.closest(".np")) go("now");
  });

  // ---- Draw. ----
  // Guesses show a press on the screen at once, before the device reports
  // it: play-pause flips the icon, a control tile flips. A guess looks
  // assumed (faded) until the observed state agrees, or for 3 s at most.
  const guess = { play: null, ctl: {} };
  // ccOpen is the time until which the subtitles panel is likely open.
  const CC_OPEN = 8000;
  let ccOpen = 0;
  function applyGuesses(s) {
    const now = Date.now();
    const nw = s.now;
    if (nw && guess.play) {
      const obs = "_obs" in nw ? nw._obs : (nw._obs = nw.playing);
      if (obs === guess.play.v || now > guess.play.until) { guess.play = null; nw.playing = obs; nw.assumed = false; }
      else { nw.playing = guess.play.v; nw.assumed = true; }
    }
    for (const c of s.controls || []) {
      const g = guess.ctl[c.id];
      if (!g) continue;
      const obs = "_obs" in c ? c._obs : (c._obs = c.state);
      if (obs === g.v || (g.v === "closing" && obs === "closed") || (g.v === "opening" && obs === "open") || now > g.until) { delete guess.ctl[c.id]; c.state = obs; c.assumed = false; }
      else { c.state = g.v; c.assumed = true; }
    }
  }
  function guessPlay() {
    const nw = state && state.now;
    if (!nw || !(nw.title || nw.app)) return;
    let pos = nw.position || 0;
    if (nw.playing && nw.since) pos += (Date.now() - Date.parse(nw.since)) / 1000;
    if (!("_obs" in nw)) nw._obs = nw.playing;
    guess.play = { v: !nw.playing, until: Date.now() + 3000 };
    nw.position = pos; nw.since = new Date().toISOString();
    render();
  }
  function guessCtl(id) {
    const c = ((state && state.controls) || []).find((x) => x.id === id);
    if (!c) return;
    const lit = c.state === "on" || c.state === "open" || c.state === "opening";
    const v = c.kind === "cover" ? (lit ? "closing" : "opening") : (c.state === "on" ? "off" : "on");
    if (!("_obs" in c)) c._obs = c.state;
    guess.ctl[id] = { v, until: Date.now() + 3000 };
    render();
  }
  setInterval(() => { if (guess.play || Object.keys(guess.ctl).length) render(); }, 500);

  // ---- Panorama: the art of what plays behind the pages. ----
  const pano = $("#pano");
  let panoArt = "";
  function panoAt(px, live) {
    const i = Math.max(0, PAGES.indexOf(page)), w = app.clientWidth || 390;
    pano.style.transition = live ? "opacity .6s" : "";
    pano.style.transform = `translateX(${-i * w * .08 + (px || 0)}px)`;
  }
  function drawPano(nw) {
    const art = nw && nw.art || "";
    if (art === panoArt) return;
    panoArt = art;
    if (art) pano.style.backgroundImage = `url('${art.replace(/'/g, "%27")}')`;
    pano.classList.toggle("on", !!art);
  }

  // ---- Ambient now playing: after AMB_IDLE with no touch on now, the art,
  // the title drifting in large thin type, and the position. A tap wakes
  // the page and does nothing else. ?ambient=<seconds> changes the wait.
  const amb = $("#amb");
  const AMB_IDLE = (Number(new URLSearchParams(location.search).get("ambient")) || 30) * 1000;
  let lastTouch = Date.now();
  for (const ev of ["pointerdown", "keydown"]) document.addEventListener(ev, () => { lastTouch = Date.now(); }, true);
  amb.addEventListener("pointerdown", (e) => { e.preventDefault(); e.stopPropagation(); });
  amb.addEventListener("pointerup", (e) => { e.stopPropagation(); amb.classList.remove("on"); lastTouch = Date.now(); });
  function drawAmb() {
    const nw = state && state.now;
    if (!nw || !nw.title) { amb.classList.remove("on"); return; }
    const k = nw.title + "|" + (nw.art || "");
    if (amb.dataset.k !== k) {
      amb.dataset.k = k;
      const url = nw.art ? `url('${nw.art.replace(/'/g, "%27")}')` : "";
      amb.querySelector(".bg").style.backgroundImage = url;
      const a = amb.querySelector(".art");
      a.style.backgroundImage = url; a.style.display = nw.art ? "" : "none";
      a.classList.toggle("wide", state.kind === "watch");
      amb.querySelector(".hd").textContent = "now playing · " + (nw.app || nw.label || "").toLowerCase();
      const tt = amb.querySelector(".tt");
      tt.textContent = nw.title.toLowerCase();
      amb.querySelector(".sub").textContent = nw.subtitle || "";
      requestAnimationFrame(() => {
        const over = tt.scrollWidth - innerWidth + 24;
        tt.style.setProperty("--d", (over > 0 ? -over : -40) + "px");
      });
    }
    let pos = nw.position;
    if (nw.playing && nw.since) pos += (Date.now() - Date.parse(nw.since)) / 1000;
    amb.querySelector(".bar").style.display = nw.duration ? "" : "none";
    if (nw.duration) amb.querySelector(".bar i").style.width = Math.min(100, 100 * pos / nw.duration) + "%";
  }
  setInterval(() => {
    if (document.hidden) return;
    const on = amb.classList.contains("on");
    if (!on && page === "now" && state && state.now && state.now.title && Date.now() - lastTouch > AMB_IDLE) {
      amb.dataset.k = ""; drawAmb(); if (state.now) amb.classList.add("on");
    } else if (on) drawAmb();
  }, 1000);

  // appAccent is the color of the tile of the app that the device of the
  // activity shows now, or null: the room is off, or the app has no tile
  // or no color. The device reports the app by the label of its tile.
  function appAccent(s) {
    if (!s.activity || s.activity === "off") return null;
    const id = (s.now && s.now.device) || (s.pad && s.pad.device);
    const d = (s.devices || []).find((x) => x.id === id);
    if (!d || !d.state.online || d.state.power === "off") return null;
    const app = (s.now && s.now.device === id && s.now.app) || d.state.app;
    const a = (s.apps || []).find((x) => x.device === id && x.label === app && x.color);
    return a ? a.color : null;
  }
  function render() {
    const s = state;
    if (!s) { $("#p-watch").innerHTML = '<p class="empty">connecting to the room</p>'; return; }
    applyGuesses(s);
    $("#title").textContent = "armrest · " + s.label;
    // The accent is the color of the app on the screen (its tile), or else
    // the accent of the room.
    const ac = appAccent(s) || s.accent;
    if (ac) document.documentElement.style.setProperty("--accent", ac);
    else document.documentElement.style.removeProperty("--accent");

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
    drawPano(nw);
    if (amb.classList.contains("on")) drawAmb();
    $("#p-watch").innerHTML = s.activities.map((a) => {
      const on = a.id === s.activity, l = on && live;
      const hint = l ? [nw.app, nw.title].filter(Boolean).join(" · ").toLowerCase() : a.hint || "";
      const th = l ? thumbOf(nw) : "";
      return `<button class="act t${on ? " on" : ""}${th ? " has" : ""}" data-a="act:${a.id}">${th}<span class="l">${esc(a.label)}</span><span class="h">${esc(hint)}</span></button>`;
    }).join("") + `<button class="act t off${s.activity === "off" ? " on" : ""}" data-a="act:off"><span class="l">off</span><span class="h">everything</span></button>`;

    // pad
    const pad = s.pad;
    // What plays now on the device of the pad: a tap opens the now page.
    if (pad && nw && nw.title && nw.device === pad.device) {
      $("#target").innerHTML = `<div class="np">${thumbOf(nw)}<span><b>${esc(nw.title)}</b>${esc([nw.app, nw.subtitle].filter(Boolean).join(" · ").toLowerCase())}</span></div>`;
    } else {
      $("#target").innerHTML = pad ? `controls <b>${esc(pad.label)}</b>${pad.online ? (nw && nw.app && nw.device === pad.device ? " · " + esc(nw.app.toLowerCase()) : "") : " · offline"}` : "nothing is on · start an activity on <b>watch</b>";
    }
    $("#typebtn").classList.toggle("dis", !(pad && pad.text));

    // now. While a finger seeks on the bar, the page stays as it is.
    if (seekPos !== null) {
      // nothing
    } else if (nw && nw.title && (s.kind === "listen" || (s.queue && s.queue.device === nw.device))) {
      drawMusic(s, nw);
    } else if (nw && nw.title) {
      const tile = appTile(nw);
      const art = nw.art ? ` img" style="background-image:url('${esc(nw.art)}')` :
        tile && tile.color ? `" style="background:${esc(tile.color)}` : "";
      const face = !nw.art && tile && glyph(tile.icon) ? glyph(tile.icon) : esc((nw.title[0] || "").toLowerCase());
      $("#p-now").innerHTML =
        `<div id="art" class="${s.kind === "watch" ? "wide" : ""}${art}">${face}</div>` +
        `<div id="napp">${esc(nw.app ? nw.label + " · " + nw.app : nw.label)}</div>` +
        `<div id="ntitle">${esc(nw.title)}</div><div id="nsub">${esc(nw.subtitle || "")}</div>` +
        `<div id="bar"><i></i></div><div id="times"><span id="tpos"></span><span>${fmt(nw.duration)}</span></div>` +
        // A film or a video skips back 10 s and on 30 s around play; music
        // goes to the previous and the next track.
        (s.kind === "watch" ? playRow(nw, "skip:-10", ICON.back10, "skip:30", ICON.fwd30) : playRow(nw, "media:previous", ICON.prev, "media:next", ICON.next)) +
        // Subtitles: the captions key of Android TV, in the apps that know it.
        (s.kind === "watch" ? `<div class="row sub"><button class="ib t" data-a="media:previous"><i>${ICON.prev}</i></button>` +
          (s.pad ? `<button class="ib t${Date.now() < ccOpen ? " as" : ""}" data-a="cc"><i>${Date.now() < ccOpen ? ICON.close : ICON.cc}</i>${Date.now() < ccOpen ? "close subtitles" : "subtitles"}</button>` : "") +
          `<button class="ib t" data-a="media:next"><i>${ICON.next}</i></button></div>` : "");
      tick();
    } else if (nw && nw.app) {
      $("#p-now").innerHTML = `<p class="empty">${esc(nw.label)} shows <b>${esc(nw.app)}</b></p>`;
    } else {
      $("#p-now").innerHTML = '<p class="empty">nothing plays<br>start <b data-a="go:watch">music or a film</b></p>';
    }

    // apps: the tiles of Windows Phone 7, one color each, the name at the
    // bottom left. One tap opens the app, and turns the room on first.
    const apps = s.apps || [];
    syncPages(s);
    $("#p-apps").innerHTML = apps.length ? `<div class="tiles">${apps.map((a) =>
      `<button class="tile app t" data-a="app:${esc(a.device)}/${esc(a.id)}"${a.color ? ` style="--c:${esc(a.color)}"` : ""}>${glyph(a.icon) || `<span class="ic">${esc((a.label[0] || "").toLowerCase())}</span>`}${esc(a.label)}</button>`
    ).join("")}</div>` : "";

    // room
    // Controls first: a lit tile is on or open, a dark one off or closed.
    // The word under the name is the state Home Assistant reports. The
    // tiles stay in the page and change in place, so the glyph of a light
    // or a blind animates the change once ([[ui]], the room page).
    const items = (s.controls || []).map((x) => {
      const lit = x.state === "on" || x.state === "open" || x.state === "opening";
      return { a: `ctl:${x.id}`, icon: x.icon, cls: `tile ctl t${lit ? " lit" : ""}${x.state ? "" : " unk"}${x.assumed ? " as" : ""}${x.state === "opening" || x.state === "closing" ? " moving" : ""}`,
        html: `${esc(x.label)}<small>${esc(x.state || "unknown")}</small>` };
    }).concat((s.scenes || []).map((x) => ({ a: `scene:${x.id}`, cls: "tile t", html: esc(x.label) })));
    syncTiles(roomTiles, items);
    roomDevs.innerHTML = "<h2>devices</h2>" + s.devices.map((d) => {
      const st = d.state;
      let v = !st.online ? '<span class="bad">offline</span>' : !st.observed ? `<span class="as">${esc(st.power || "unknown")}, assumed</span>` :
        `<span class="${st.power === "off" ? "off" : ""}">${esc(word(st))}</span>`;
      return `<div class="dev"><span>${esc(d.label)}</span>${v}</div>`;
    }).join("");

    if (!keepGuess(s.volume)) volGuess = null;
    drawVolume();
    keepPressed();
  }

  // The room page keeps its tiles: syncTiles adds, moves and changes them
  // in place, so a change of state animates (a redraw would restart it).
  const roomTiles = document.createElement("div"), roomDevs = document.createElement("div");
  roomTiles.className = "tiles";
  $("#p-room").append(roomTiles, roomDevs);
  function syncTiles(box, items) {
    box.style.display = items.length ? "" : "none";
    const old = new Map([...box.children].map((el) => [el.dataset.a, el]));
    items.forEach((it, i) => {
      let el = old.get(it.a);
      if (!el || el.dataset.icon !== (it.icon || "")) {
        const fresh = document.createElement("button");
        fresh.dataset.a = it.a; fresh.dataset.icon = it.icon || "";
        fresh.innerHTML = ctlGlyph(it.icon) + "<span></span>";
        if (el) el.replaceWith(fresh);
        el = fresh;
      }
      old.delete(it.a);
      // Keep a press (down) and a tilt on the tile across the change.
      const cls = it.cls + (el.classList.contains("down") ? " down" : "");
      if (el.className !== cls) el.className = cls;
      const label = el.lastElementChild;
      if (label.innerHTML !== it.html) label.innerHTML = it.html;
      if (box.children[i] !== el) box.insertBefore(el, box.children[i] || null);
    });
    old.forEach((el) => el.remove());
  }
  // ctlGlyph is the glyph of a control tile. The bulb and the blinds
  // animate: the rays of the bulb draw out and its glass fills when the
  // light goes on; the slats roll up to the rail when the blinds open.
  function ctlGlyph(name) {
    if (name === "bulb") return '<svg class="gl bulb" viewBox="-3 -3 30 30">' +
      '<g class="rays"><path d="M12 1v-2.5"/><path d="M17.7 3.3l1.8-1.8"/><path d="M6.3 3.3 4.5 1.5"/><path d="M20 9h2.5"/><path d="M4 9H1.5"/></g>' +
      '<path class="glass" d="M12 3a6 6 0 0 0-3.5 10.9c.6.5 1 1.2 1 2V16h5v-.1c0-.8.4-1.5 1-2A6 6 0 0 0 12 3z"/><path d="M9 18h6M10 21h4"/></svg>';
    if (name === "blinds") return '<svg class="gl blind" viewBox="0 0 24 24"><path class="rail" d="M3 3h18"/>' +
      [6, 9, 12, 15].map((y, i) => `<path class="s s${i}" d="M5 ${y}h14"/>`).join("") +
      '<g class="s bar"><path d="M4 18h16M12 18v2"/><circle cx="12" cy="21.5" r="1.3"/></g></svg>';
    return ICON_APPS[name] ? `<svg class="gl" viewBox="0 0 24 24">${ICON_APPS[name]}</svg>` : "";
  }

  // glyph is the white icon of an app tile: a trace of the real icon, or a
  // generic outline glyph, or "".
  function glyph(name) {
    const b = ICON_BRANDS[name];
    if (b) return `<svg class="gl br" viewBox="${b[0]}">${b[1]}</svg>`;
    return ICON_APPS[name] ? `<svg class="gl" viewBox="0 0 24 24">${ICON_APPS[name]}</svg>` : "";
  }
  function thumb(u) { return `<i class="th" style="background-image:url('${esc(u)}')"></i>`; }
  // appTile is the app tile of what plays now, by its label: the room
  // gives the label of the tile in place of a package name, and Cast gives
  // names such as "YouTube".
  function appTile(nw) {
    const app = (nw && nw.app || "").toLowerCase();
    return app && (state.apps || []).find((a) => a.device === nw.device && a.label.toLowerCase() === app);
  }
  // thumbOf is the thumbnail of what plays now: its picture, or else the
  // color and the glyph of its app tile, or nothing.
  function thumbOf(nw) {
    if (nw.art) return thumb(nw.art);
    const t = appTile(nw);
    if (!t) return "";
    return `<i class="th tile-th"${t.color ? ` style="background:${esc(t.color)}"` : ""}>${glyph(t.icon)}</i>`;
  }

  function word(st) {
    if (st.power === "warming") return "warming up";
    if (st.power === "off") return "off";
    return [st.power, st.input && "input " + st.input, st.app].filter(Boolean).join(" · ");
  }

  function drawVolume() {
    const v = state && state.volume, el = $("#vlevel");
    if (!v) { el.innerHTML = "&nbsp;<small>no volume</small>"; el.classList.remove("muted"); return; }
    el.classList.toggle("muted", v.muted);
    el.classList.toggle("as", volGuess !== null && !v.muted);
    el.innerHTML = (v.muted ? "mute" : (volGuess ?? v.level)) + `<small>${esc(v.label)}${v.observed ? "" : " · assumed"}</small>`;
    if (volGuess !== null) { clearTimeout(drawVolume.t); drawVolume.t = setTimeout(() => { if (!keepGuess(state && state.volume)) { volGuess = null; drawVolume(); } }, 2100); }
  }

  // The position moves forward on the phone; the server sends only changes.
  // ---- Search ([[search]]): the field, the filters, and a group for each
  // source as soon as it answers. A tap on a result plays it, and shows
  // now. ----
  const srch = $("#srch"), sq = $("#sq");
  let sources = [], sN = 0, sGroups = {}, sFilter = "all", sTimer = 0;
  function openSearch() { srch.classList.add("on"); sq.value = ""; sGroups = {}; sN = 0; drawSearch(); sq.focus(); }
  function closeSearch() { srch.classList.remove("on"); sq.blur(); }
  $("#sbtn").addEventListener("click", () => { touched = true; openSearch(); });
  $("#sx").addEventListener("click", closeSearch);
  sq.addEventListener("input", () => {
    clearTimeout(sTimer);
    sTimer = setTimeout(runSearch, 300);
    if (!sN) drawSearch(); // the groups say "searching" at the first letter
  });
  sq.addEventListener("keydown", (e) => {
    if (e.key === "Enter") { e.preventDefault(); clearTimeout(sTimer); runSearch(); sq.blur(); }
    else if (e.key === "Escape") closeSearch();
  });
  function runSearch() {
    const q = sq.value.trim();
    sGroups = {};
    if (q) { const o = { t: "search", v: q }; send(o); sN = o.n; } else sN = 0;
    drawSearch();
  }
  function recent() { try { return JSON.parse(localStorage.getItem("ar.recent")) || []; } catch (e) { return []; } }
  function remember(q) {
    if (!q) return;
    try { localStorage.setItem("ar.recent", JSON.stringify([q].concat(recent().filter((r) => r !== q)).slice(0, 6))); } catch (e) {}
  }
  function drawSearch() {
    $("#sf").innerHTML = [{ id: "all", label: "all" }].concat(sources).map((s) =>
      `<b data-a="sf:${esc(s.id)}"${s.id === sFilter ? ' class="on"' : ""}>${esc(s.label)}</b>`).join("");
    const q = sq.value.trim();
    let h = "";
    if (!q) {
      const rec = recent();
      h = rec.length ? "<h3>recent</h3>" + rec.map((r) => `<button class="qrow act" data-a="rq:${esc(r)}"><span><b>${esc(r)}</b></span></button>`).join("") :
        '<p class="empty">find a film, a show, music or a video</p>';
    } else for (const s of sources) {
      if (sFilter !== "all" && sFilter !== s.id) continue;
      const g = sGroups[s.id];
      h += `<h3>${esc(s.label)}</h3>`;
      if (!g) h += '<p class="sl">searching</p>';
      else if (g.error) h += `<p class="sl">${esc(g.error)}</p>`;
      else if (!g.items.length) h += '<p class="sl">nothing found</p>';
      else h += g.items.map((it) => `<button class="qrow act ${esc(it.kind || "")}" data-a="play:${esc(it.id)}">` +
        `<i${it.art ? ` style="background-image:url(&quot;${esc(it.art)}&quot;)"` : ""}></i>` +
        `<span><b>${esc(it.title)}</b><small>${esc(it.subtitle || "")}</small></span></button>`).join("");
    }
    $("#sr").innerHTML = h;
  }

  // ---- Music on the now page: the covers of the track and of the next
  // three, which move when the track changes; the queue; live lyrics. The
  // elements stay in the page (a redraw would restart the motion and lose
  // the scroll), and only their contents change. ----
  let mus = null, musView = "playing", queueHTML = "";
  const SLOTS = 4; // the cover that plays and the next three
  function musicRoot() {
    if (mus && mus.isConnected) return mus;
    const page = $("#p-now");
    page.innerHTML = "";
    mus = document.createElement("div");
    mus.id = "mus";
    mus.innerHTML = '<div id="strip"></div><div id="mhead"></div><div id="mtabs"></div>' +
      '<div id="mv-playing" class="mv"></div><div id="mv-queue" class="mv"></div><div id="mv-lyrics" class="mv"></div>';
    page.append(mus);
    queueHTML = ""; lyr.key = "";
    return mus;
  }
  // nowIndex is the place in the queue of the track that plays.
  function nowIndex(items, nw) { return Math.max(0, items.findIndex((it) => it.title === nw.title)); }
  function drawMusic(s, nw) {
    const root = musicRoot();
    root.className = "v-" + musView;
    const items = (s.queue && s.queue.items) || [];
    drawCovers(nw, items);
    $("#mhead").innerHTML = `<div id="ntitle">${esc(nw.title)}</div><div id="nsub">${esc(nw.subtitle || "")}</div>`;
    $("#mtabs").innerHTML = ["playing", "queue", "lyrics"].map((v) =>
      `<b data-a="mv:${v}"${v === musView ? ' class="on"' : ""}>${v}</b>`).join("");
    $("#mv-playing").innerHTML =
      `<div id="bar"><i></i></div><div id="times"><span id="tpos"></span><span>${fmt(nw.duration)}</span></div>` +
      playRow(nw, "media:previous", ICON.prev, "media:next", ICON.next);
    // The queue: who added a track is not in the Roon API, so a row has
    // the track, the artist and the length. A tap plays from the row.
    const at = nowIndex(items, nw);
    const q = items.length ? items.map((it, i) =>
      `<button class="qrow act${i === at ? " cur" : ""}${i < at ? " past" : ""}" data-a="q:${esc(it.id)}">` +
      `<i${it.art ? ` style="background-image:url(&quot;${esc(it.art)}&quot;)"` : ""}></i>` +
      `<span><b>${esc(it.title)}</b><small>${esc(it.subtitle || "")}</small></span><em>${fmt(it.length)}</em></button>`).join("") :
      '<p class="empty">the queue is empty</p>';
    if (q !== queueHTML) {
      $("#mv-queue").innerHTML = q;
      queueHTML = q;
      const cur = $("#mv-queue .cur");
      if (cur && musView === "queue") $("#mv-queue").scrollTop = cur.offsetTop - 8;
    }
    if (musView === "lyrics") loadLyrics(nw);
    tick();
  }
  // drawCovers: the cover that plays in slot 0, the next three in slots
  // 1 to 3 (smaller). A cover of a new track comes in from the right, and
  // the cover of the track that ended goes out to the left.
  function drawCovers(nw, items) {
    const strip = $("#strip");
    const at = items.findIndex((it) => it.title === nw.title);
    // The queue and the track can change in two messages: when the track
    // is not (yet, or no longer) in the queue, all the queue comes next.
    const want = [{ art: nw.art, title: nw.title }].concat((at >= 0 ? items.slice(at + 1) : items).slice(0, SLOTS - 1));
    const live = new Map([...strip.children].filter((el) => !el.classList.contains("gone")).map((el) => [el.dataset.k, el]));
    const seen = {}, keep = new Set();
    want.forEach((it, i) => {
      // By the title, not the art: the cover of the track and of its queue
      // item can have different keys, and the hint must be the element
      // that comes forward.
      let k = it.title;
      seen[k] = (seen[k] || 0) + 1;
      if (seen[k] > 1) k += "#" + seen[k];
      let el = live.get(k);
      if (!el) {
        el = document.createElement("i");
        el.className = "cov";
        el.dataset.k = k;
        el.dataset.slot = String(SLOTS);
        strip.append(el);
        el.getBoundingClientRect(); // start from slot 4, so it moves in
      }
      if (el.dataset.art !== (it.art || "")) {
        el.dataset.art = it.art || "";
        el.style.backgroundImage = it.art ? `url(${JSON.stringify(it.art)})` : "";
        el.textContent = it.art ? "" : (it.title[0] || "").toLowerCase();
      }
      keep.add(k);
      el.dataset.slot = String(i);
    });
    live.forEach((el, k) => {
      if (keep.has(k)) return;
      el.classList.add("gone");
      el.dataset.slot = el.dataset.slot === "0" ? "-1" : String(SLOTS);
      setTimeout(() => el.remove(), 600);
    });
  }
  // Lyrics: from the server (LRCLIB), when the lyrics view opens or the
  // track changes in it. The line that sings now is lit, and stays in view.
  const lyr = { key: "", data: null, at: -1 };
  function loadLyrics(nw) {
    const k = nw.title + "\0" + (nw.artist || "") + "\0" + Math.round(nw.duration || 0);
    if (lyr.key === k) return;
    lyr.key = k; lyr.data = null; lyr.at = -1;
    const q = new URLSearchParams({ track: nw.title, artist: nw.artist || (nw.subtitle || "").split(" · ")[0],
      album: nw.album || "", duration: String(Math.round(nw.duration || 0)) });
    fetch("/lyrics?" + q).then((r) => r.ok ? r.json() : { found: false, error: true }, () => ({ found: false, error: true }))
      .then((d) => { if (lyr.key === k) { lyr.data = d; drawLyrics(); } });
    drawLyrics();
  }
  function drawLyrics() {
    const box = $("#mv-lyrics"), d = lyr.data;
    if (!box) return;
    let h;
    if (!d) h = '<p class="empty">finding the lyrics</p>';
    else if (d.instrumental) h = '<p class="empty">instrumental</p>';
    else if (d.synced && d.synced.length) h = d.synced.map((l, i) => `<p data-i="${i}">${esc(l.text) || "&#9834;"}</p>`).join("");
    else if (d.plain) h = `<div class="plain">${esc(d.plain).replace(/\n/g, "<br>")}</div>`;
    else h = `<p class="empty">${d.error ? "the lyrics did not load" : "no lyrics for this song"}</p>`;
    box.innerHTML = `<div class="ly">${h}</div><p class="credit">lyrics from lrclib.net</p>`;
    lyr.at = -1;
    lyricsTick(true);
  }
  function lyricsTick(jump) {
    const d = lyr.data, nw = state && state.now, box = $("#mv-lyrics");
    if (!d || !d.synced || !d.synced.length || !nw || !box || musView !== "lyrics") return;
    const pos = nowPos(nw) + 0.25;
    let i = -1;
    while (i + 1 < d.synced.length && d.synced[i + 1].t <= pos) i++;
    if (i === lyr.at) return;
    lyr.at = i;
    box.querySelectorAll("p.on").forEach((p) => p.classList.remove("on"));
    const p = i >= 0 && box.querySelector(`p[data-i="${i}"]`);
    if (p) {
      p.classList.add("on");
      box.scrollTo({ top: p.offsetTop - box.clientHeight * 0.35, behavior: jump ? "auto" : "smooth" });
    } else if (jump) box.scrollTop = 0;
  }
  setInterval(() => { if (page === "now" && !document.hidden) lyricsTick(false); }, 250);

  function playRow(nw, a1, i1, a2, i2) {
    return `<div class="row"><button class="ib t" data-a="${a1}"><i>${i1}</i></button>` +
      `<button class="ib big t${nw.assumed ? " as" : ""}" data-a="media:play-pause"><i>${nw.playing ? ICON.pause : ICON.play}</i></button>` +
      `<button class="ib t" data-a="${a2}"><i>${i2}</i></button></div>`;
  }
  // nowPos is the position of what plays now, in seconds.
  function nowPos(nw) {
    let pos = nw.position || 0;
    if (nw.playing && nw.since) pos += (Date.now() - Date.parse(nw.since)) / 1000;
    return nw.duration ? Math.min(pos, nw.duration) : pos;
  }
  // skip seeks by n seconds from the shown position. The new position
  // shows at once, so quick taps add up; the device confirms it.
  function skip(n) {
    const nw = state && state.now;
    if (!nw) return;
    let pos = Math.max(0, nowPos(nw) + n);
    if (nw.duration) pos = Math.min(pos, nw.duration - 1);
    pos = Math.round(pos);
    send({ t: "seek", pos });
    nw.position = pos; nw.since = new Date().toISOString();
    tick();
  }
  function tick() {
    const nw = state && state.now, bar = $("#bar i"), tp = $("#tpos");
    if (!nw || !bar) return;
    let pos = nowPos(nw);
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

  // ---- The back button of the phone stays in the remote. On Android, an
  // app on the home screen that the back button closed can open again as
  // a blank screen (the page comes back from the back-forward cache with
  // nothing drawn). So back does what it means in the remote: it closes
  // search, the ambient view or the text field; on pad it is back on the
  // device; on another page it goes to pad (or watch). Chrome skips a
  // history entry made without a touch, so the entry that catches back is
  // made again at the next touch. ----
  let trap = false;
  document.addEventListener("pointerdown", () => {
    if (trap) return;
    trap = true;
    history.pushState({ ar: 1 }, "");
  }, true);
  window.addEventListener("popstate", () => {
    // Catch the next back too, where Chrome lets an entry without a touch
    // count; the next touch makes one that counts.
    history.pushState({ ar: 1 }, "");
    trap = false;
    if (srch.classList.contains("on")) closeSearch();
    else if (amb.classList.contains("on")) amb.classList.remove("on");
    else if (textRow.classList.contains("on")) hideText();
    else if (page === "pad") {
      // A swipe from the edge of the screen is the back gesture of
      // Android: on the pad it was meant as a swipe.
      if (Date.now() - padAt < 800) return;
      send({ t: "k", k: "back", p: "tap" }); flash(); vibrate(8);
    }
    else go(PAGES.includes("pad") ? "pad" : "watch", false, "back");
  });
  // A page that comes back from the back-forward cache loads again: its
  // connection is closed, and on Android its screen can stay blank. The
  // page is in the cache of the service worker, so this is fast.
  window.addEventListener("pageshow", (e) => { if (e.persisted) location.reload(); });

  if ("serviceWorker" in navigator && (location.protocol === "https:" || location.hostname === "localhost")) {
    navigator.serviceWorker.register("/sw.js");
  }
})();
