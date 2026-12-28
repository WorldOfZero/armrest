// Renders the states of a draft page (docs/drafts) to PNG files with
// headless Chromium, as render.mjs does for the app.
//
//   node scripts/render-draft.mjs <draft html> <name> <output dir> <state>...
import { spawn } from "node:child_process";
import { writeFileSync, mkdtempSync } from "node:fs";
import { join } from "node:path";
import { tmpdir } from "node:os";

const [draft, name, out, ...states] = process.argv.slice(2);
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
const { pathToFileURL } = await import("node:url");
const { resolve } = await import("node:path");
for (const st of states) {
  await cdp("Page.navigate", { url: `${pathToFileURL(resolve(draft))}?state=${st}` });
  await sleep(700);
  const shot = await cdp("Page.captureScreenshot", { format: "png" });
  writeFileSync(join(out, `${name}-${st}.png`), Buffer.from(shot.result.data, "base64"));
  console.log(`wrote ${join(out, `${name}-${st}.png`)}`);
}
chrome.kill();
process.exit(0);
