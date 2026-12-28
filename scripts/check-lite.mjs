// Drives the lite page (lite.html) in headless Chromium against the demo,
// with window.CSS taken away so the main page sends it to /lite, and
// prints PASS or FAIL for each check. Chromium is not Internet Explorer:
// test changes on the phone too.
//
//   node scripts/check-lite.mjs <base URL> <output dir>
//
// Start the demo first: bin/armrest -demo -listen :8090
import { spawn } from "node:child_process";
import { writeFileSync, mkdtempSync } from "node:fs";
import { join } from "node:path";
import { tmpdir } from "node:os";

const [base = "http://localhost:8090", out = "docs/renders"] = process.argv.slice(2);
const port = 9333;
const profile = mkdtempSync(join(process.env.RENDER_TMP || tmpdir(), "armrest-render-"));
const chrome = spawn(process.env.CHROMIUM || "chromium", [
  "--headless=new", `--remote-debugging-port=${port}`, `--user-data-dir=${profile}`,
  "--no-first-run", "--hide-scrollbars", "--force-dark-mode", "about:blank",
], { stdio: "ignore", detached: true });
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

let target;
for (let i = 0; i < 50 && !target; i++) {
  try {
    const list = await (await fetch(`http://127.0.0.1:${port}/json/list`)).json();
    target = list.find((t) => t.type === "page");
  } catch { await sleep(100); }
}
const ws = new WebSocket(target.webSocketDebuggerUrl);
await new Promise((r) => ws.addEventListener("open", r));
let id = 0;
const waiting = new Map();
ws.addEventListener("message", (ev) => {
  const m = JSON.parse(ev.data);
  if (m.id && waiting.has(m.id)) { waiting.get(m.id)(m); waiting.delete(m.id); }
});
const cdp = (method, params = {}) => new Promise((r) => { const i = ++id; waiting.set(i, r); ws.send(JSON.stringify({ id: i, method, params })); });
const js = (expression) => cdp("Runtime.evaluate", { expression, awaitPromise: true, returnByValue: true });
await cdp("Emulation.setDeviceMetricsOverride", { width: 360, height: 640, deviceScaleFactor: 2, mobile: true });
await cdp("Emulation.setTouchEmulationEnabled", { enabled: true });
await cdp("Page.enable");
await cdp("Page.addScriptToEvaluateOnNewDocument", { source: `
  Object.defineProperty(window, "CSS", { value: undefined, configurable: true });
  window.SENT = []; const o = WebSocket.prototype.send;
  WebSocket.prototype.send = function (m) { if (m.indexOf('"ping"') < 0) SENT.push(JSON.parse(m)); return o.call(this, m); };
  window.ERRS = []; addEventListener("error", (e) => ERRS.push(e.message));` });
const val = async (e) => (await js(e)).result.result.value;
const shot = async (name) => { const r = await cdp("Page.captureScreenshot", { format: "png" }); writeFileSync(join(out, name + ".png"), Buffer.from(r.result.data, "base64")); };
const touch = async (type, x, y) => cdp("Input.dispatchTouchEvent", { type, touchPoints: type === "touchEnd" ? [] : [{ x, y }] });
const tap = async (x, y) => { await touch("touchStart", x, y); await sleep(40); await touch("touchEnd"); await sleep(150); };
const center = async (sel) => val(`(() => { const r = document.querySelector(${JSON.stringify(sel)}).getBoundingClientRect(); return [r.left + r.width / 2, r.top + r.height / 2]; })()`);
const sent = async () => val(`JSON.stringify(SENT.splice(0).map(m => { delete m.n; return m; }))`);
const res = [];
const check = (name, ok, extra = "") => res.push((ok ? "PASS " : "FAIL ") + name + (extra ? "  " + extra : ""));

await cdp("Page.navigate", { url: `${base}/?x=1` });
await sleep(1500);
check("main page redirects to /lite", (await val("location.pathname + location.search")) === "/lite?x=1", await val("location.href"));
check("connected", (await val(`document.getElementById("conn").className`)).includes("ok"));
check("not stale", !(await val(`document.getElementById("app").className`)).includes("stale"));
const pv = async () => val(`[...document.querySelectorAll("#pv b")].map(b => b.textContent).join(",")`);
check("pivots", true, await pv());
await sleep(200);

// go to watch, start the shield activity
await touch("touchStart", 60, 60); for (let i = 1; i <= 8; i++) { await touch("touchMove", 60 + i * 25, 62); await sleep(15); } await touch("touchEnd"); await sleep(300);
check("swipe right reaches watch", (await val(`document.querySelector("#pv b.on").textContent`)) === "watch");
let x, y;
await shot("lite-watch");
[x, y] = await center('[data-a="act:shield"]'); await tap(x, y); await sleep(300);
check("act sent", (await sent()).includes('"t":"act","id":"shield"'));
await sleep(1500);

[x, y] = await center('#pv b[data-go="pad"]'); await tap(x, y); await sleep(200);
await shot("lite-pad");
// tap → select
[x, y] = await center("#surface"); await tap(x, y);
let s = await sent(); check("tap selects", s.includes('"k":"select","p":"tap"'), s);
// swipe right and hold
await touch("touchStart", x, y); for (let i = 1; i <= 6; i++) { await touch("touchMove", x + i * 8, y); await sleep(20); }
await sleep(600); await touch("touchEnd"); await sleep(150);
s = await sent(); check("swipe holds right", s.includes('"k":"right","p":"down"') && s.includes('"p":"hold"') && s.includes('"k":"right","p":"up"'), s);
// back button
[x, y] = await center('[data-k="back"]'); await tap(x, y);
s = await sent(); check("back button", s.includes('"k":"back"'), s);
// volume +
[x, y] = await center('[data-v="up"]'); await tap(x, y); await tap(x, y);
s = await sent(); check("volume up x2", (s.match(/"t":"vol"/g) || []).length === 2, s);
// hardware back (history)
await js("history.back()"); await sleep(300);
s = await sent(); check("hardware back sends back", s.includes('"k":"back"'), s);
check("still on /lite", (await val("location.pathname")) === "/lite");

[x, y] = await center('#pv b[data-go="now"]'); await tap(x, y); await sleep(300);
await shot("lite-now");
if (await val(`!!document.querySelector('[data-a="media:play-pause"]')`)) {
  [x, y] = await center('[data-a="media:play-pause"]'); await tap(x, y);
  s = await sent(); check("play-pause", s.includes('"t":"media","a":"play-pause"'), s);
} else check("now has controls", false, await val(`document.getElementById("p-now").innerText`));

if ((await pv()).includes("apps")) {
  [x, y] = await center('#pv b[data-go="apps"]'); await tap(x, y); await sleep(300);
  await shot("lite-apps");
  [x, y] = await center('#p-apps .tile'); await tap(x, y); await sleep(200);
  s = await sent(); check("app tile launches", s.includes('"t":"app"'), s);
  check("app goes to pad", (await val(`document.querySelector("#pv b.on").textContent`)) === "pad");
}
if ((await pv()).includes("room")) {
  // The page names are a ring that starts at the page on screen: room can
  // be past the edge, so swipe to it.
  for (let i = 0; i < 6 && (await val(`document.querySelector("#pv b.on").textContent`)) !== "room"; i++) {
    await touch("touchStart", 300, 60); for (let j = 1; j <= 8; j++) { await touch("touchMove", 300 - j * 25, 62); await sleep(15); } await touch("touchEnd"); await sleep(250);
  }
  check("swipe reaches room", (await val(`document.querySelector("#pv b.on").textContent`)) === "room");
  await shot("lite-room");
  check("room draws the state in the glyph", (await val(`document.querySelectorAll("#p-room .tile svg").length`)) >= 2);
}
// swipe pages from the header area
const before = await val(`document.querySelector("#pv b.on").textContent`);
await touch("touchStart", 300, 60); for (let i = 1; i <= 8; i++) { await touch("touchMove", 300 - i * 25, 62); await sleep(15); } await touch("touchEnd"); await sleep(200);
check("swipe changes page", (await val(`document.querySelector("#pv b.on").textContent`)) !== before);
check("no script errors", (await val("ERRS.length")) === 0, await val("JSON.stringify(ERRS)"));
console.log(res.join("\n"));
// Chromium starts helper processes: end the whole group.
try { process.kill(-chrome.pid, "SIGKILL"); } catch { chrome.kill("SIGKILL"); }
process.exit(res.some((r) => r.startsWith("FAIL")) ? 1 : 0);
