// Renders the main screens of the demo room to PNG files with headless
// Chromium, over the DevTools protocol (no packages needed).
//
//   node scripts/render.mjs <base URL> <output dir>
//
// Start the demo first: bin/armrest -demo -listen :8090
// For real art, start it with -demo-art <folder>: <name>.jpg for each art
// name of internal/demo (pitfalls.jpg, i-saw-the-tv-glow.jpg, line-goes-up.jpg,
// ...), and below.lrc for the lyrics of the first track. The folder stays
// out of the repo; the renders show the art and the lyrics.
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
], { stdio: "ignore" });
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
const js = (expression) => cdp("Runtime.evaluate", { expression, awaitPromise: true });

// A phone: 390 x 844 CSS pixels at 3x.
await cdp("Emulation.setDeviceMetricsOverride", { width: 390, height: 844, deviceScaleFactor: 3, mobile: true });
await cdp("Emulation.setTouchEmulationEnabled", { enabled: true });
await cdp("Page.enable");

async function shot(name, url, before, wait = 700) {
  await cdp("Page.navigate", { url });
  await sleep(300);
  // Wait for the first state of the room, at most 5 s: the first load also
  // installs the service worker.
  await js(`new Promise((r) => { const t0 = Date.now(); (function w() {
    if (document.querySelector("#p-watch .act") || Date.now() - t0 > 5000) r(); else setTimeout(w, 50); })(); })`);
  await sleep(400);
  if (before) { await js(before); await sleep(wait); }
  const { result } = await cdp("Page.captureScreenshot", { format: "png" });
  writeFileSync(join(out, name + ".png"), Buffer.from(result.data, "base64"));
  console.log("wrote", join(out, name + ".png"));
}

const tap = (sel) => `(() => { const el = document.querySelector(${JSON.stringify(sel)});
  const o = { bubbles: true, pointerId: 1, isPrimary: true };
  el.dispatchEvent(new PointerEvent("pointerdown", o)); el.dispatchEvent(new PointerEvent("pointerup", o)); })()`;

await shot("watch", `${base}/?page=watch`);
await shot("pad", `${base}/?page=pad`, `(() => { const d = document.querySelector("#dot");
  d.style.left = "62%"; d.style.top = "40%"; d.classList.add("on"); })()`);
await shot("apps", `${base}/?page=apps`);
await shot("now", `${base}/?page=now`);
await shot("room", `${base}/?page=room`);
// A finger seeks on the bar of the now page, at 70%, before it lets go.
await shot("seek", `${base}/?page=now`, `(() => { const b = document.querySelector("#bar"), r = b.getBoundingClientRect();
  const o = (x) => ({ bubbles: true, pointerId: 1, isPrimary: true, clientX: x, clientY: r.top + 2 });
  b.dispatchEvent(new PointerEvent("pointerdown", o(r.left + r.width * 0.3)));
  b.dispatchEvent(new PointerEvent("pointermove", o(r.left + r.width * 0.7))); })()`, 200);
await shot("type", `${base}/?page=pad`, `(() => { const t = document.querySelector("#text"); document.querySelector("#textrow").classList.add("on"); t.value = "i saw the tv"; })()`);
// Start the Xbox activity: the progress line shows each device.
await shot("starting", `${base}/?page=watch`, tap('[data-a="act:xbox"]'), 200);
// Back to the Shield, so the demo ends as it began.
await js(tap('[data-a="act:shield"]'));
await sleep(500);

ws.close();
chrome.kill();
