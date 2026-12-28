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
  // The glyphs of the app tiles: white outlines, as the tiles of Windows
  // Phone 7. The names are config.Icons.
  const ICON_APPS = {
    moon: '<path d="M20 14.5A8.5 8.5 0 1 1 9.5 4a7 7 0 0 0 10.5 10.5z"/>',
    play: '<circle cx="12" cy="12" r="9"/><path d="M10 8.5v7l6-3.5z"/>',
    film: '<path d="M3 10h18v10H3zM3 10l1.6-5.6 16-.4L21 10M8.5 4.3 7 10M13.5 4.2 12 10M18.5 4.1 17 10"/>',
    network: '<circle cx="12" cy="5.5" r="2.5"/><circle cx="5.5" cy="18" r="2.5"/><circle cx="18.5" cy="18" r="2.5"/><path d="M10.9 7.7 6.6 15.8M13.1 7.7l4.3 8.1M8 18h8"/>',
    tv: '<path d="M3 7h18v12H3zM8 3l4 4 4-4M7 22h10"/>',
    music: '<path d="M9 18V5l11-2v13"/><circle cx="6" cy="18" r="3"/><circle cx="17" cy="16" r="3"/>',
    globe: '<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c3.5 3.5 3.5 14.5 0 18M12 3c-3.5 3.5-3.5 14.5 0 18"/>',
    star: '<path d="m12 3 2.7 5.6 6.1.9-4.4 4.3 1 6.1L12 17l-5.4 2.9 1-6.1-4.4-4.3 6.1-.9z"/>',
    game: '<path d="M6 8h12a4 4 0 0 1 3.9 4.8l-1 4.4a2.5 2.5 0 0 1-4.4 1L15 16H9l-1.5 2.2a2.5 2.5 0 0 1-4.4-1l-1-4.4A4 4 0 0 1 6 8zM7 11v3M5.5 12.5h3M15.5 12h.01M18 13.5h.01"/>',
    bulb: '<path d="M9 18h6M10 21h4M12 3a6 6 0 0 0-3.5 10.9c.6.5 1 1.2 1 2V16h5v-.1c0-.8.4-1.5 1-2A6 6 0 0 0 12 3z"/>',
    blinds: '<path d="M3 3h18M5 3v12M19 3v12M5 7h14M5 11h14M5 15h14M12 15v4"/><circle cx="12" cy="20.5" r="1.5"/>',
    book: '<path d="M4 5a2 2 0 0 1 2-2h14v16H6a2 2 0 0 0-2 2zM4 21a2 2 0 0 1 2-2h14v2"/>',
  };
  // The icons of apps, as white glyphs: traces of the real icons. YouTube,
  // Crunchyroll and Tailscale are from Simple Icons (CC0); Moonfin is from
  // Moonfin-Core (GPL-3.0); Movie Night is from its repository. Each is
  // [viewBox, paths]. The names are in config.Icons.
  const ICON_BRANDS = {
    youtube: ["0 0 24 24", '<path d="M23.498 6.186a3.016 3.016 0 0 0-2.122-2.136C19.505 3.545 12 3.545 12 3.545s-7.505 0-9.377.505A3.017 3.017 0 0 0 .502 6.186C0 8.07 0 12 0 12s0 3.93.502 5.814a3.016 3.016 0 0 0 2.122 2.136c1.871.505 9.376.505 9.376.505s7.505 0 9.377-.505a3.015 3.015 0 0 0 2.122-2.136C24 15.93 24 12 24 12s0-3.93-.502-5.814zM9.545 15.568V8.432L15.818 12l-6.273 3.568z"/>'],
    crunchyroll: ["0 0 24 24", '<path d="M2.909 13.436C2.914 7.61 7.642 2.893 13.468 2.898c5.576.005 10.137 4.339 10.51 9.819q.021-.351.022-.706C24.007 5.385 18.64.006 12.012 0S.007 5.36 0 11.988 5.36 23.994 11.988 24q.412 0 .815-.027c-5.526-.338-9.9-4.928-9.894-10.538Zm16.284.155a4.1 4.1 0 0 1-4.095-4.103 4.1 4.1 0 0 1 2.712-3.855 8.95 8.95 0 0 0-4.187-1.037 9.007 9.007 0 1 0 8.997 9.016q-.001-.847-.15-1.651a4.1 4.1 0 0 1-3.278 1.63Z"/>'],
    tailscale: ["0 0 24 24", '<path d="M24 12a3 3 0 1 1-6 0 3 3 0 0 1 6 0zm-9 9a3 3 0 1 1-6 0 3 3 0 0 1 6 0zm0-9a3 3 0 1 1-6 0 3 3 0 0 1 6 0zm6-6a3 3 0 1 1 0-6 3 3 0 0 1 0 6zm0-.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5zM3 24a3 3 0 1 1 0-6 3 3 0 0 1 0 6zm0-.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5zm18 .5a3 3 0 1 1 0-6 3 3 0 0 1 0 6zm0-.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5zM6 12a3 3 0 1 1-6 0 3 3 0 0 1 6 0zm9-9a3 3 0 1 1-6 0 3 3 0 0 1 6 0zm-3 2.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5zM6 3a3 3 0 1 1-6 0 3 3 0 0 1 6 0zM3 5.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5z"/>'],
    moonfin: ["206 129 612 612", '<path d="M580.593,137.312c0.236,1.437-1.764,1.397-2.792,1.682 c-9.692,2.687-20.11,4.17-29.967,7.043c-121.791,35.504-202.149,150.49-179.921,278.449 c12.427,71.54,55.048,119.207,132.449,97.079c88.146-25.199,99.429-101.063,147.839-164.161 c20.295-26.453,44.824-49.573,71.482-69.518c4.092-3.062,44.959-31.555,46.91-29.58 c-4.974,18.877-12.625,36.926-17.711,55.778c-17.376,64.396-23.167,162.393,67.715,164.225l-10.013,39.99 c-16.446-7.617-33.575-13.262-51.63-15.857c-31.725-4.561-68.255-0.546-99.549,6.166 c-81.083,17.391-149.924,71.416-231.798,89.202c-65.253,14.176-171.515,7.963-199.029-64.993 c-32.857-87.123-17.129-196.894,34.796-273.239C329.708,156.173,458.551,108.174,580.593,137.312z"/><path d="M796.599,546.311c-8.783,22.644-20.315,44.297-34.604,63.909 c-16.913-7.035-35.708-8.954-53.939-7.959c-101.271,5.523-183.793,95.852-288.454,89.052l14.808,4.677 c94.845,28.604,181.214-45.296,270.697-49.677c3.07-0.15,25.483-0.402,25.47,2.49 c-42.221,42.774-97.662,73.834-156.791,86.189c-120.75,25.23-242.358-26.603-312.177-126.206l0.484-1.478 c25.284,19.74,57.578,33.429,89.297,38.703c134.365,22.345,209.318-77.749,329.022-102.394 C719.682,535.531,757.934,534.758,796.599,546.311z"/>'],
    "movie-night": ["25 25 58 58", '<path fill-rule="evenodd" d="M28.5,32h51.0a3.5,3.5 0 0 1 3.5,3.5v37.0a3.5,3.5 0 0 1 -3.5,3.5h-51.0a3.5,3.5 0 0 1 -3.5,-3.5v-37.0a3.5,3.5 0 0 1 3.5,-3.5zM30.5,43h47.0a1.5,1.5 0 0 1 1.5,1.5v19.0a1.5,1.5 0 0 1 -1.5,1.5h-47.0a1.5,1.5 0 0 1 -1.5,-1.5v-19.0a1.5,1.5 0 0 1 1.5,-1.5zM30,35.5h3a1,1 0 0 1 1,1v2a1,1 0 0 1 -1,1h-3a1,1 0 0 1 -1,-1v-2a1,1 0 0 1 1,-1zM30,68.5h3a1,1 0 0 1 1,1v2a1,1 0 0 1 -1,1h-3a1,1 0 0 1 -1,-1v-2a1,1 0 0 1 1,-1zM39,35.5h3a1,1 0 0 1 1,1v2a1,1 0 0 1 -1,1h-3a1,1 0 0 1 -1,-1v-2a1,1 0 0 1 1,-1zM39,68.5h3a1,1 0 0 1 1,1v2a1,1 0 0 1 -1,1h-3a1,1 0 0 1 -1,-1v-2a1,1 0 0 1 1,-1zM48,35.5h3a1,1 0 0 1 1,1v2a1,1 0 0 1 -1,1h-3a1,1 0 0 1 -1,-1v-2a1,1 0 0 1 1,-1zM48,68.5h3a1,1 0 0 1 1,1v2a1,1 0 0 1 -1,1h-3a1,1 0 0 1 -1,-1v-2a1,1 0 0 1 1,-1zM57,35.5h3a1,1 0 0 1 1,1v2a1,1 0 0 1 -1,1h-3a1,1 0 0 1 -1,-1v-2a1,1 0 0 1 1,-1zM57,68.5h3a1,1 0 0 1 1,1v2a1,1 0 0 1 -1,1h-3a1,1 0 0 1 -1,-1v-2a1,1 0 0 1 1,-1zM66,35.5h3a1,1 0 0 1 1,1v2a1,1 0 0 1 -1,1h-3a1,1 0 0 1 -1,-1v-2a1,1 0 0 1 1,-1zM66,68.5h3a1,1 0 0 1 1,1v2a1,1 0 0 1 -1,1h-3a1,1 0 0 1 -1,-1v-2a1,1 0 0 1 1,-1zM75,35.5h3a1,1 0 0 1 1,1v2a1,1 0 0 1 -1,1h-3a1,1 0 0 1 -1,-1v-2a1,1 0 0 1 1,-1zM75,68.5h3a1,1 0 0 1 1,1v2a1,1 0 0 1 -1,1h-3a1,1 0 0 1 -1,-1v-2a1,1 0 0 1 1,-1z"/><path d="M48,47.5L61,54L48,60.5z"/>'],
  };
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
    return s.kind === "listen" ? "now" : "pad";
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
  const NOSTART = "#surface, #textrow, #vol, #bar, .ib";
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
  surface.addEventListener("pointerdown", (e) => {
    touched = true;
    if (g && e.pointerId !== g.id) {
      // A second finger: a tap of two fingers, unless a swipe moves.
      if (!g.key) g.two = true;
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
    if (!g || e.pointerId !== g.id || g.two || g.dbl) return;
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
    if (!g || e.pointerId !== g.id) return;
    clearInterval(g.hb);
    const still = Math.hypot(e.clientX - g.x0, e.clientY - g.y0) < STEP;
    if (g.key) send({ t: "k", k: g.key, p: "up" });
    else if (g.dbl) { /* sent at the second finger down */ }
    else if (g.two) { if (e.type === "pointerup" && still) { send({ t: "k", k: "back", p: "tap" }); flash(); vibrate(8); } }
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
    if (page !== "pad") go("pad");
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
    if (e.target === text) return;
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
    // A round button acts on finger down, and inverts. A tile or a row of
    // watch tilts, and acts on the tap: when the finger lifts on it with
    // no pull, so a pull that starts on a tile does not open it.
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
      act(el);
      keepPressed();
    });
    root.addEventListener("pointerup", (e) => {
      const tp = tap; tap = null;
      untilt();
      if (!tp || dragging() || Math.hypot(e.clientX - tp.x, e.clientY - tp.y) > 14) return;
      if (e.target.closest("[data-a]") !== tp.el) return;
      act(tp.el);
    });
    root.addEventListener("pointercancel", () => { tap = null; untilt(); });
    function act(el) {
      vibrate(8);
      const [t, id] = el.dataset.a.split(":");
      if (t === "act") {
        send({ t: "act", id }, el);
        const a = state && state.activities.find((x) => x.id === id);
        if (id !== "off") go(a && a.kind === "listen" ? "now" : "pad");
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
      else if (t === "go") go(id);
      else if (t === "app") {
        const [d, a] = id.split("/");
        send({ t: "app", d, id: a }, el);
        go("pad");
      }
    }
  }
  [$("#p-watch"), $("#p-apps"), $("#p-now"), $("#p-room"), prog].forEach(delegate);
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
    const pages = ALL_PAGES.filter((q) => q !== "apps" || apps.length);
    if (pages.join() !== PAGES.join()) {
      PAGES = pages;
      go(PAGES.includes(page) ? page : "watch", true);
    }
    $("#p-apps").innerHTML = apps.length ? `<div class="tiles">${apps.map((a) =>
      `<button class="tile app t" data-a="app:${esc(a.device)}/${esc(a.id)}"${a.color ? ` style="background:${esc(a.color)}"` : ""}>${glyph(a.icon) || `<span class="ic">${esc((a.label[0] || "").toLowerCase())}</span>`}${esc(a.label)}</button>`
    ).join("")}</div>` : "";

    // room
    // Controls first: a lit tile is on or open, a dark one off or closed.
    // The word under the name is the state Home Assistant reports.
    const ctls = (s.controls || []).map((x) => {
      const lit = x.state === "on" || x.state === "open" || x.state === "opening";
      return `<button class="tile ctl t${lit ? " lit" : ""}${x.state ? "" : " unk"}${x.assumed ? " as" : ""}" data-a="ctl:${esc(x.id)}">` +
        `${ICON_APPS[x.icon] ? `<svg class="gl" viewBox="0 0 24 24">${ICON_APPS[x.icon]}</svg>` : ""}` +
        `<span>${esc(x.label)}<small>${esc(x.state || "unknown")}</small></span></button>`;
    }).join("");
    const tiles = ctls + (s.scenes || []).map((x) => `<button class="tile t" data-a="scene:${x.id}">${esc(x.label)}</button>`).join("");
    $("#p-room").innerHTML = (tiles ? `<div class="tiles">${tiles}</div>` : "") + "<h2>devices</h2>" + s.devices.map((d) => {
      const st = d.state;
      let v = !st.online ? '<span class="bad">offline</span>' : !st.observed ? `<span class="as">${esc(st.power || "unknown")}, assumed</span>` :
        `<span class="${st.power === "off" ? "off" : ""}">${esc(word(st))}</span>`;
      return `<div class="dev"><span>${esc(d.label)}</span>${v}</div>`;
    }).join("");

    if (!keepGuess(s.volume)) volGuess = null;
    drawVolume();
    keepPressed();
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

  if ("serviceWorker" in navigator && (location.protocol === "https:" || location.hostname === "localhost")) {
    navigator.serviceWorker.register("/sw.js");
  }
})();
