// Armrest lite: the remote for old browsers, such as Internet Explorer 11
// on Windows Phone 8.1. Plain ES5, with no service worker: the main page
// (app.js) sends a browser here when it cannot run. It talks the same
// protocol ([[protocol]]) and shows the same states, with less motion.
(function () {
  "use strict";
  var doc = document;
  function $(id) { return doc.getElementById(id); }
  function esc(s) {
    return String(s == null ? "" : s).replace(/[&<>"]/g, function (c) {
      return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c];
    });
  }
  function closest(el, sel) {
    for (; el && el.nodeType === 1; el = el.parentNode) {
      if (sel === "[data-a]" ? el.getAttribute("data-a") !== null : el.id === sel) return el;
    }
    return null;
  }
  function hasClass(el, c) { return (" " + (el.getAttribute("class") || "") + " ").indexOf(" " + c + " ") >= 0; }
  function setClass(el, c, on) {
    var cls = (el.getAttribute("class") || "").replace(new RegExp("(^|\\s)" + c + "(?=\\s|$)", "g"), "").replace(/^\s+|\s+$/g, "");
    el.setAttribute("class", on ? (cls ? cls + " " : "") + c : cls);
  }
  function now() { return new Date().getTime(); }

  // ---- Input: Pointer Events (IE11, Edge), MSPointer (IE10), or touch. ----
  var EV = window.PointerEvent ? ["pointerdown", "pointermove", "pointerup", "pointercancel"]
    : window.MSPointerEvent ? ["MSPointerDown", "MSPointerMove", "MSPointerUp", "MSPointerCancel"]
    : ("ontouchstart" in window) ? ["touchstart", "touchmove", "touchend", "touchcancel"]
    : ["mousedown", "mousemove", "mouseup", "mouseleave"];
  function pt(e) { var t = e.changedTouches ? e.changedTouches[0] : e; return { x: t.clientX, y: t.clientY }; }
  function on(el, i, fn) { el.addEventListener(EV[i], fn, false); }

  // ---- The connection. ----
  var ws = null, open = false, n = 0, retry = 250, lastRx = 0, serverV = null, dialN = 0;
  var queue = [], unsure = [], probe = null;
  function dial() {
    var my = ++dialN;
    try { if (ws) ws.close(); } catch (e) {}
    ws = new WebSocket((location.protocol === "https:" ? "wss://" : "ws://") + location.host + "/ws");
    ws.onopen = function () {
      if (my !== dialN) return;
      open = true; retry = 250; lastRx = now();
      var q = unsure.concat(queue); unsure = []; queue = [];
      for (var i = 0; i < q.length; i++) ws.send(q[i]);
      drawConn();
    };
    ws.onmessage = function (e) { if (my === dialN) recv(e.data); };
    ws.onclose = function () {
      if (my !== dialN) return;
      open = false; drawConn();
      setTimeout(dial, retry); retry = Math.min(retry * 2, 4000);
    };
    ws.onerror = function () {};
  }
  function send(o) {
    o.n = ++n;
    var m = JSON.stringify(o);
    if (!open) { queue.push(m); if (queue.length > 20) queue.shift(); return; }
    ws.send(m);
    // After a silence the socket can be dead (the phone slept): ask the
    // server, and dial again when it does not answer.
    if (now() - lastRx > 1500) { unsure.push(m); check(); }
  }
  function check() {
    if (!open || probe) return;
    try { ws.send('{"t":"ping"}'); } catch (e) {}
    probe = setTimeout(function () { probe = null; if (now() - lastRx > 600) { open = false; dial(); } }, 600);
  }
  function recv(data) {
    lastRx = now(); unsure = [];
    var m;
    try { m = JSON.parse(data); } catch (e) { return; }
    if (m.t === "hello") {
      if (serverV && serverV !== m.v) { location.reload(); return; }
      serverV = m.v;
    } else if (m.t === "state") {
      state = m.s;
      setClass($("app"), "stale", false);
      render();
    } else if (m.t === "err") toast(m.m);
  }
  doc.addEventListener("visibilitychange", function () { if (!doc.hidden) { lastRx = 0; check(); } }, false);

  // ---- The hardware Back key of the phone sends back to the device. ----
  // The page keeps one history entry above itself: Back leaves it, and the
  // page puts it back.
  if (window.history && history.pushState) {
    history.replaceState({ ar: 0 }, "");
    history.pushState({ ar: 1 }, "");
    window.addEventListener("popstate", function () {
      if (state && state.pad) send({ t: "k", k: "back", p: "tap" });
      history.pushState({ ar: 1 }, "");
    }, false);
  }

  // ---- State and pages. ----
  var state = null, page = null;
  var ALL = ["watch", "pad", "now", "apps", "room"];
  function pages() {
    var s = state || {}, out = [];
    for (var i = 0; i < ALL.length; i++) {
      var p = ALL[i];
      if (p === "apps" && !(s.apps && s.apps.length)) continue;
      if (p === "room" && !((s.controls && s.controls.length) || (s.scenes && s.scenes.length))) continue;
      out.push(p);
    }
    return out;
  }
  function go(p) {
    page = p;
    try { localStorage.setItem("ar.lite.page", JSON.stringify({ p: p, t: now() })); } catch (e) {}
    render();
  }
  function opening(s) {
    try {
      var v = JSON.parse(localStorage.getItem("ar.lite.page"));
      if (v && now() - v.t < 120000) return v.p;
    } catch (e) {}
    if (!s.activity || s.activity === "off") return "watch";
    return s.kind === "listen" ? "now" : "pad";
  }

  // The accent: the color of the app on the screen, else of the room.
  var accentNow = null;
  function accent(s) {
    var c = s.accent || "#ff0097";
    if (s.activity && s.activity !== "off") {
      var id = (s.now && s.now.device) || (s.pad && s.pad.device), d = null, i;
      for (i = 0; s.devices && i < s.devices.length; i++) if (s.devices[i].id === id) d = s.devices[i];
      if (d && d.state.online && d.state.power !== "off") {
        var app = (s.now && s.now.device === id && s.now.app) || d.state.app;
        for (i = 0; s.apps && i < s.apps.length; i++) {
          var a = s.apps[i];
          if (a.device === id && a.label === app && a.color) c = a.color;
        }
      }
    }
    if (c === accentNow) return;
    accentNow = c;
    var el = $("accent");
    if (!el) { el = doc.createElement("style"); el.id = "accent"; doc.getElementsByTagName("head")[0].appendChild(el); }
    var css = ".ac{color:" + c + "}.acb,#bar i{background-color:" + c + "}";
    if (el.styleSheet) el.styleSheet.cssText = css; else el.innerHTML = css;
  }

  // ---- Draw. ----
  var ICON = {
    play: '<svg viewBox="0 0 24 24"><path d="M7 4v16l13-8z"/></svg>',
    pause: '<svg viewBox="0 0 24 24"><path d="M7 4v16M17 4v16"/></svg>',
    prev: '<svg viewBox="0 0 24 24"><path d="M19 5v14l-9-7zM6 5v14"/></svg>',
    next: '<svg viewBox="0 0 24 24"><path d="M5 5v14l9-7zM18 5v14"/></svg>',
    cc: '<svg viewBox="0 0 24 24"><rect x="2.5" y="5" width="19" height="14" rx="2"/><path d="M10.5 10a2.5 2.5 0 1 0 0 4M17.5 10a2.5 2.5 0 1 0 0 4"/></svg>',
    back10: '<svg viewBox="0 0 24 24"><path d="M4 12a8 8 0 1 0 2.3-5.7M4 4v4h4"/><text x="12.5" y="15.5" text-anchor="middle">10</text></svg>',
    fwd30: '<svg viewBox="0 0 24 24"><path d="M20 12a8 8 0 1 1-2.3-5.7M20 4v4h-4"/><text x="11.5" y="15.5" text-anchor="middle">30</text></svg>'
  };
  function ib(a, icon, label) { return '<button class="ib" data-a="' + a + '"><i>' + icon + "</i>" + label + "</button>"; }
  function glyph(name) {
    var b = ICON_BRANDS[name];
    if (b) return '<svg class="br" viewBox="' + b[0] + '">' + b[1] + "</svg>";
    return ICON_APPS[name] ? '<svg viewBox="0 0 24 24">' + ICON_APPS[name] + "</svg>" : "";
  }
  function dev(id) {
    for (var i = 0; state.devices && i < state.devices.length; i++) if (state.devices[i].id === id) return state.devices[i];
    return null;
  }
  function label(id) {
    for (var i = 0; state.activities && i < state.activities.length; i++) if (state.activities[i].id === id) return state.activities[i].label;
    return id;
  }

  function render() {
    var s = state;
    if (!s) return;
    var ps = pages();
    if (!page) page = opening(s);
    if (ps.indexOf(page) < 0) page = ps[0];
    accent(s);

    // The pivots: the page on screen first, as a ring.
    var at = ps.indexOf(page), pv = "";
    for (var i = 0; i < ps.length; i++) {
      var p = ps[(at + i) % ps.length];
      pv += '<b data-go="' + p + '"' + (i === 0 ? ' class="on"' : "") + ">" + p + "</b>";
    }
    $("pv").innerHTML = pv;
    for (i = 0; i < ALL.length; i++) {
      var el = $("p-" + ALL[i]);
      if (el) setClass(el, "on", ALL[i] === page);
    }

    // The progress of an activity that starts.
    var prog = "", st = s.progress || [];
    if (s.running || hasFail(st)) {
      for (i = 0; i < st.length; i++) {
        var x = st[i], mark = { done: "✓ ", fail: "✗ ", sent: "", wait: "… " }[x.status] || "";
        prog += '<span class="' + esc(x.status) + '">' + mark + esc(x.label) + (x.detail ? " · " + esc(x.detail) : "") + "</span>";
      }
    }
    $("prog").innerHTML = prog;

    drawWatch(s); drawPad(s); drawNow(s); drawApps(s); drawRoom(s); drawVol();
  }
  function hasFail(st) { for (var i = 0; i < st.length; i++) if (st[i].status === "fail") return true; return false; }

  function drawWatch(s) {
    var h = "", acts = s.activities || [];
    for (var i = 0; i < acts.length; i++) {
      var a = acts[i], cur = a.id === s.activity;
      h += '<button class="act' + (a.id === "off" ? " off" : "") + '" data-a="act:' + esc(a.id) + '"><span class="l' + (cur ? " ac" : "") + '">' +
        esc(a.label) + "</span>" + (a.hint ? '<span class="h">' + esc(a.hint) + "</span>" : "") + "</button>";
    }
    h += '<button class="act off" data-a="act:off"><span class="l' + (s.activity === "off" ? " ac" : "") + '">off</span><span class="h">everything</span></button>';
    if (s.activity && s.activity !== "off" && !s.match && !s.running) {
      h += '<div><button class="fix" data-a="fix:">fix: start ' + esc(label(s.activity)) + " again</button></div>";
    }
    $("p-watch").innerHTML = h;
  }

  function drawPad(s) {
    var p = s.pad, nw = s.now;
    var t = p ? "<b>" + esc(p.label) + "</b>" + (p.online ? "" : " · offline") : "nothing to control";
    if (p && nw && nw.title && nw.device === p.device) t += " · " + esc(nw.title);
    $("target").innerHTML = t;
    setClass($("surface"), "no", !(p && p.online));
    $("typebtn").style.visibility = p && p.text ? "visible" : "hidden";
    // The device asks for text: open the field and the keyboard.
    var asks = (p && p.text && p.asks) || 0;
    if (lastAsks !== null && asks > lastAsks && page === "pad") openText();
    lastAsks = asks;
  }

  var ccOpen = 0;
  function nowPos(nw) {
    var pos = nw.position || 0;
    if (nw.playing) {
      var since = parseTime(nw.since);
      if (since) pos += (now() - since) / 1000;
    }
    if (nw.duration) pos = Math.min(pos, nw.duration);
    return Math.max(0, pos);
  }
  // parseTime reads an RFC 3339 time, as Go writes it; IE cannot parse
  // more than three digits of a second.
  function parseTime(v) {
    var m = /^(\d{4})-(\d\d)-(\d\d)T(\d\d):(\d\d):(\d\d)(\.\d+)?(Z|([+-])(\d\d):(\d\d))$/.exec(v || "");
    if (!m || +m[1] < 2000) return 0;
    var t = Date.UTC(+m[1], +m[2] - 1, +m[3], +m[4], +m[5], +m[6]) + (m[7] ? Math.round(parseFloat(m[7]) * 1000) : 0);
    if (m[9]) t -= (m[9] === "+" ? 1 : -1) * (+m[10] * 60 + +m[11]) * 60000;
    return t;
  }
  function clock(x) {
    x = Math.floor(x);
    var h = Math.floor(x / 3600), m = Math.floor(x / 60) % 60, sec = x % 60;
    return (h ? h + ":" + (m < 10 ? "0" : "") : "") + m + ":" + (sec < 10 ? "0" : "") + sec;
  }
  function drawNow(s) {
    var nw = s.now, el = $("p-now");
    if (!nw || !nw.title) {
      el.innerHTML = '<p class="empty">nothing plays.<br>start music or a film on watch.</p>';
      return;
    }
    var listen = s.kind === "listen", play = nw.playing ? ICON.pause : ICON.play, h = "";
    h += '<div id="art" class="' + (listen ? "sq" : "") + '"' + (nw.art ? ' style="background-image:url(&quot;' + esc(nw.art) + '&quot;)"' : "") + "></div>";
    h += '<div id="ntitle">' + esc(nw.title) + "</div>";
    if (nw.subtitle) h += '<div id="nsub">' + esc(nw.subtitle) + "</div>";
    h += '<div id="napp">' + esc(nw.app || nw.label) + "</div>";
    if (nw.duration) h += '<div id="bar"><i></i></div><div id="times"><span id="tdur">' + clock(nw.duration) + '</span><b id="tpos"></b></div>';
    h += '<div class="np-row">' + (listen
      ? ib("media:previous", ICON.prev, "previous") + ib("media:play-pause", play, nw.playing ? "pause" : "play") + ib("media:next", ICON.next, "next")
      : ib("skip:-10", ICON.back10, "back") + ib("media:play-pause", play, nw.playing ? "pause" : "play") + ib("skip:30", ICON.fwd30, "ahead") +
        (s.pad ? ib("cc:", ICON.cc, "subtitles") : "")) + "</div>";
    el.innerHTML = h;
    tick();
  }
  function tick() {
    var nw = state && state.now, bar = $("bar");
    if (!nw || !bar || !nw.duration) return;
    var pos = nowPos(nw);
    bar.firstChild.style.width = (100 * pos / nw.duration) + "%";
    $("tpos").innerHTML = clock(pos);
  }
  setInterval(function () { if (page === "now") tick(); }, 1000);

  function drawApps(s) {
    var h = "", apps = s.apps || [];
    for (var i = 0; i < apps.length; i++) {
      var a = apps[i];
      h += '<button class="tile" data-a="app:' + esc(a.device) + "/" + esc(a.id) + '"><span class="bg' + (a.color ? "" : " acb") + '"' +
        (a.color ? ' style="background-color:' + esc(a.color) + '"' : "") + "></span>" +
        (glyph(a.icon) || '<span class="ic">' + esc((a.label.charAt(0) || "").toLowerCase()) + "</span>") +
        '<span class="lb">' + esc(a.label) + "</span></button>";
    }
    $("p-apps").innerHTML = apps.length ? '<div class="tiles">' + h + "</div>" : "";
  }

  // ctlGlyph draws the state in the glyph, as the web app does, without
  // the motion: a lit bulb has rays and a full glass; open blinds are
  // rolled up to the rail.
  function ctlGlyph(icon, lit) {
    if (icon === "bulb") {
      return '<svg viewBox="-3 -3 30 30">' + (lit ? '<path d="M12 1v-2.5M17.7 3.3l1.8-1.8M6.3 3.3 4.5 1.5M20 9h2.5M4 9H1.5"/>' : "") +
        '<path d="M12 3a6 6 0 0 0-3.5 10.9c.6.5 1 1.2 1 2V16h5v-.1c0-.8.4-1.5 1-2A6 6 0 0 0 12 3z"' + (lit ? ' fill="#fff"' : "") + '/><path d="M9 18h6M10 21h4"/></svg>';
    }
    if (icon === "blinds") {
      var ys = lit ? [4.6, 5.7, 6.8, 7.9] : [6, 9, 12, 15], bar = lit ? -8.7 : 0, h = '<svg viewBox="0 0 24 24"><path d="M3 3h18" stroke-width="2"/>';
      for (var i = 0; i < ys.length; i++) h += '<path d="M5 ' + ys[i] + 'h14"/>';
      return h + '<g transform="translate(0 ' + bar + ')"><path d="M4 18h16M12 18v2"/><circle cx="12" cy="21.5" r="1.3"/></g></svg>';
    }
    return ICON_APPS[icon] ? '<svg viewBox="0 0 24 24">' + ICON_APPS[icon] + "</svg>" : "";
  }

  function drawRoom(s) {
    var h = "", c = s.controls || [], sc = s.scenes || [], i;
    for (i = 0; i < c.length; i++) {
      var x = c[i], lit = x.state === "on" || x.state === "open" || x.state === "opening";
      h += '<button class="tile' + (lit ? "" : " dark") + '" data-a="ctl:' + esc(x.id) + '"><span class="bg' + (lit ? " acb" : "") + '"></span>' +
        ctlGlyph(x.icon, lit) +
        '<span class="lb">' + esc(x.label) + "<small>" + esc(x.state || "unknown") + "</small></span></button>";
    }
    for (i = 0; i < sc.length; i++) {
      h += '<button class="tile" data-a="scene:' + esc(sc[i].id) + '"><span class="bg acb"></span><span class="lb">' + esc(sc[i].label) + "</span></button>";
    }
    $("p-room").innerHTML = h ? '<div class="tiles">' + h + "</div>" : "";
  }

  // ---- Volume: the phone keeps the level it asks for, so fast presses
  // add up, and shows it as assumed until the device reports it. ----
  var volWant = null, volAt = 0;
  function volLevel() {
    var v = state && state.volume;
    if (!v) return null;
    if (volWant !== null && (volWant === v.level || now() - volAt > 2500)) volWant = null;
    return volWant !== null ? volWant : v.level;
  }
  function drawVol() {
    var v = state && state.volume, el = $("vlevel");
    setClass($("vol"), "no", !v);
    if (!v) { el.innerHTML = "&nbsp;"; return; }
    var lv = volLevel();
    el.innerHTML = (v.muted ? "mute" : lv) + "<small>" + esc(v.label) + "</small>";
    setClass(el, "as", volWant !== null || !v.observed);
  }
  function volPress(a) {
    var v = state && state.volume;
    if (!v) return;
    if (a === "mute") { send({ t: "vol", a: "mute" }); return; }
    if (!v.settable) { send({ t: "vol", a: a }); return; }
    var want = Math.max(0, Math.min(v.max || 100, volLevel() + (a === "up" ? 1 : -1)));
    volWant = want; volAt = now();
    send({ t: "vol", a: "set", pos: want });
    drawVol();
  }

  // ---- Text: the phone sends only the change ([[protocol]]). ----
  var text = $("text"), typed = "", lastAsks = null;
  function openText() {
    setClass($("textrow"), "on", true);
    text.value = ""; typed = "";
    text.focus();
  }
  function closeText() { setClass($("textrow"), "on", false); text.blur(); }
  text.addEventListener("input", function () {
    var v = text.value, p = 0;
    while (p < typed.length && p < v.length && typed.charAt(p) === v.charAt(p)) p++;
    send({ t: "txt", v: v, del: typed.length - p, ins: v.slice(p) });
    typed = v;
  }, false);
  text.addEventListener("keydown", function (e) {
    if (e.keyCode === 13) { e.preventDefault(); send({ t: "k", k: "enter", p: "tap" }); closeText(); }
  }, false);
  $("typebtn").addEventListener("click", function () {
    if (hasClass($("textrow"), "on")) closeText(); else openText();
  }, false);
  $("clear").addEventListener("click", function () {
    if (typed.length) send({ t: "txt", v: "", del: typed.length, ins: "" });
    text.value = ""; typed = ""; text.focus();
  }, false);

  // ---- The pad: a swipe moves and holds, a tap selects. ----
  var surface = $("surface"), dot = $("dot"), g = null, SWIPE = 18;
  on(surface, 0, function (e) {
    if (!(state && state.pad && state.pad.online)) return;
    e.preventDefault();
    var p = pt(e), r = surface.getBoundingClientRect();
    g = { x: p.x, y: p.y, key: null, hb: null };
    dot.style.left = (p.x - r.left) + "px"; dot.style.top = (p.y - r.top) + "px";
    setClass(dot, "on", true);
  });
  function padMove(e) {
    if (!g) return;
    e.preventDefault();
    var p = pt(e), dx = p.x - g.x, dy = p.y - g.y;
    if (Math.max(Math.abs(dx), Math.abs(dy)) < SWIPE) return;
    var k = Math.abs(dx) > Math.abs(dy) ? (dx > 0 ? "right" : "left") : (dy > 0 ? "down" : "up");
    if (k === g.key) return;
    if (g.key) send({ t: "k", k: g.key, p: "up" });
    clearInterval(g.hb);
    g.key = k;
    send({ t: "k", k: k, p: "down" });
    g.hb = setInterval(function () { send({ t: "k", k: k, p: "hold" }); }, 250);
  }
  function padUp(e) {
    if (!g) return;
    clearInterval(g.hb);
    if (g.key) send({ t: "k", k: g.key, p: "up" });
    else if (e.type !== EV[3]) send({ t: "k", k: "select", p: "tap" });
    g = null;
    setClass(dot, "on", false);
  }
  on(doc, 1, padMove); on(doc, 2, padUp); on(doc, 3, padUp);

  // ---- Presses. Round buttons and the volume act at finger down, and
  // invert while the finger is down. Tiles and activities act when the
  // finger lifts without a move, so a scroll does not start them. ----
  var press = null, held = null, holdT = null;
  function act(a) {
    var i = a.indexOf(":"), t = a.slice(0, i), id = a.slice(i + 1);
    if (t === "act") {
      send({ t: "act", id: id });
      if (id !== "off") {
        var kind = "watch";
        for (var k = 0; state.activities && k < state.activities.length; k++) if (state.activities[k].id === id) kind = state.activities[k].kind;
        go(kind === "listen" ? "now" : "pad");
      }
    }
    else if (t === "fix") send({ t: "fix" });
    else if (t === "scene") send({ t: "scene", id: id });
    else if (t === "ctl") send({ t: "ctl", id: id });
    else if (t === "media") send({ t: "media", a: id });
    else if (t === "key") send({ t: "k", k: id, p: "tap" });
    else if (t === "skip") {
      var nw = state && state.now;
      if (!nw) return;
      var pos = Math.max(0, nowPos(nw) + (+id));
      if (nw.duration) pos = Math.min(pos, nw.duration - 1);
      send({ t: "seek", pos: pos });
      nw.position = pos; nw.since = new Date().toISOString();
      tick();
    } else if (t === "cc") {
      if (now() < ccOpen) { send({ t: "k", k: "back", p: "tap" }); ccOpen = 0; }
      else { send({ t: "k", k: "captions", p: "tap" }); ccOpen = now() + 8000; }
    } else if (t === "app") {
      var j = id.indexOf("/");
      send({ t: "app", d: id.slice(0, j), id: id.slice(j + 1) });
      go("pad");
    }
  }
  function isTile(el) { return hasClass(el, "tile") || hasClass(el, "act"); }

  on(doc, 0, function (e) {
    var t = e.target, p = pt(e);
    var k = closestAttr(t, "data-k"), v = closestAttr(t, "data-v"), a = closest(t, "[data-a]"), nav = closestAttr(t, "data-go");
    swipe = closest(t, "surface") || k || v ? null : { x: p.x, y: p.y };
    // A page name acts when the finger lifts without a move: a swipe
    // that starts on it changes the page.
    if (nav) { e.preventDefault(); press = { el: nav, x: p.x, y: p.y }; return; }
    if (k) { e.preventDefault(); send({ t: "k", k: k.getAttribute("data-k"), p: "tap" }); down(k); return; }
    if (v) {
      e.preventDefault(); down(v);
      var dir = v.getAttribute("data-v");
      volPress(dir);
      if (dir !== "mute") holdT = setTimeout(function () { held = setInterval(function () { volPress(dir); }, 150); }, 400);
      return;
    }
    if (!a) return;
    if (isTile(a)) { press = { el: a, x: p.x, y: p.y }; down(a); return; }
    e.preventDefault(); down(a); act(a.getAttribute("data-a"));
  });
  var swipe = null, downEl = null;
  function down(el) { downEl = el; setClass(el, "down", true); }
  function up(e) {
    clearTimeout(holdT); clearInterval(held); held = null;
    if (downEl) { setClass(downEl, "down", false); downEl = null; }
    var p = pt(e);
    if (press) {
      var el = press.el, still = Math.abs(p.x - press.x) < 14 && Math.abs(p.y - press.y) < 14;
      press = null;
      if (still && e.type !== EV[3]) {
        if (el.getAttribute("data-go")) go(el.getAttribute("data-go")); else act(el.getAttribute("data-a"));
        swipe = null;
        return;
      }
    }
    // A sideways swipe outside the pad changes the page.
    if (swipe && e.type !== EV[3]) {
      var dx = p.x - swipe.x, dy = p.y - swipe.y;
      if (Math.abs(dx) > 60 && Math.abs(dx) > 1.5 * Math.abs(dy)) {
        var ps = pages(), i = ps.indexOf(page);
        go(ps[(i + (dx < 0 ? 1 : ps.length - 1)) % ps.length]);
      }
    }
    swipe = null;
  }
  on(doc, 2, up); on(doc, 3, up);
  function closestAttr(el, name) {
    for (; el && el.nodeType === 1; el = el.parentNode) if (el.getAttribute(name) !== null) return el;
    return null;
  }

  var toastT = null;
  function toast(m) {
    var el = $("toast");
    el.innerHTML = esc(m); setClass(el, "on", true);
    clearTimeout(toastT); toastT = setTimeout(function () { setClass(el, "on", false); }, 3000);
  }
  function drawConn() {
    var el = $("conn");
    el.innerHTML = open ? "" : "connecting";
    setClass(el, "ok", open);
    if (!open) setClass($("app"), "stale", true);
  }

  dial();
})();
