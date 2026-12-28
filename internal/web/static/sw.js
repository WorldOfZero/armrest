// Armrest service worker {{VERSION}}. The app loads from the cache and never
// waits for the network; a new version loads in the background
// (design/clients.md, Boot in milliseconds).
const CACHE = "armrest-{{VERSION}}";
const SHELL = ["/", "/manifest.webmanifest", "/icon.svg", "/fonts/selawik-light.woff2", "/fonts/selawik-regular.woff2", "/fonts/selawik-semibold.woff2"];
self.addEventListener("install", (e) => {
  e.waitUntil(caches.open(CACHE).then((c) => c.addAll(SHELL)).then(() => self.skipWaiting()));
});
self.addEventListener("activate", (e) => {
  e.waitUntil(caches.keys().then((ks) => Promise.all(ks.filter((k) => k !== CACHE).map((k) => caches.delete(k)))).then(() => self.clients.claim()));
});
self.addEventListener("fetch", (e) => {
  const u = new URL(e.request.url);
  if (e.request.method !== "GET" || u.origin !== location.origin) return;
  const key = e.request.mode === "navigate" ? "/" : u.pathname;
  if (!SHELL.includes(key)) return;
  e.respondWith(caches.open(CACHE).then(async (c) => {
    const hit = await c.match(key);
    const fresh = fetch(key).then((r) => { if (r.ok) c.put(key, r.clone()); return r; }).catch(() => hit);
    return hit || fresh;
  }));
});
