const CACHE = "ufiweb-v3";
const CORE = ["/", "/index.html", "/manifest.webmanifest", "/portal", "/offline.html"];
const QUEUE_DB = "ufiweb-queue";
const QUEUE_STORE = "requests";
const QUEUEABLE = ["/api/ducky/auto", "/api/clients", "/api/wifi/isolation", "/api/performance", "/api/alerts-config"];

function idb() {
  return new Promise((resolve, reject) => {
    const r = indexedDB.open(QUEUE_DB, 1);
    r.onupgradeneeded = () => r.result.createObjectStore(QUEUE_STORE, { autoIncrement: true });
    r.onsuccess = () => resolve(r.result);
    r.onerror = () => reject(r.error);
  });
}

async function enqueue(item) {
  const db = await idb();
  await new Promise((resolve, reject) => {
    const tx = db.transaction(QUEUE_STORE, "readwrite");
    tx.objectStore(QUEUE_STORE).add(item);
    tx.oncomplete = resolve;
    tx.onerror = () => reject(tx.error);
  });
}

async function flush() {
  const db = await idb();
  const items = await new Promise((resolve) => {
    const tx = db.transaction(QUEUE_STORE, "readonly");
    const q = tx.objectStore(QUEUE_STORE).getAll();
    q.onsuccess = () => resolve(q.result || []);
  });
  for (const it of items) {
    try {
      const res = await fetch(it.url, { method: it.method, headers: it.headers, body: it.body });
      if (res.ok) {
        await new Promise((resolve) => {
          const tx = db.transaction(QUEUE_STORE, "readwrite");
          tx.objectStore(QUEUE_STORE).delete(it.id);
          tx.oncomplete = resolve;
        });
      }
    } catch {
      /* keep for later */
    }
  }
  const clients = await self.clients.matchAll();
  clients.forEach((c) => c.postMessage({ type: "queue-flushed" }));
}

self.addEventListener("install", (e) => {
  e.waitUntil(caches.open(CACHE).then((c) => c.addAll(CORE)).then(() => self.skipWaiting()));
});

self.addEventListener("activate", (e) => {
  e.waitUntil(
    caches.keys().then((keys) => Promise.all(keys.filter((k) => k !== CACHE).map((k) => caches.delete(k)))).then(() => self.clients.claim()),
  );
});

self.addEventListener("sync", (e) => {
  if (e.tag === "ufi-flush") e.waitUntil(flush());
});

self.addEventListener("message", (e) => {
  if (e.data === "flush") e.waitUntil ? e.waitUntil(flush()) : flush();
});

self.addEventListener("fetch", (e) => {
  const url = new URL(e.request.url);
  if (url.origin !== location.origin) return;

  if (e.request.method !== "GET" || url.pathname.startsWith("/api/")) return;

  if (e.request.mode === "navigate") {
    e.respondWith(
      fetch(e.request)
        .then((res) => {
          const copy = res.clone();
          caches.open(CACHE).then((c) => c.put(e.request, copy));
          return res;
        })
        .catch(async () => (await caches.match(e.request)) || (await caches.match("/offline.html"))),
    );
    return;
  }

  e.respondWith(
    caches.open(CACHE).then(async (c) => {
      const hit = await c.match(e.request);
      if (hit) return hit;
      const res = await fetch(e.request);
      if (res.ok) c.put(e.request, res.clone());
      return res;
    }),
  );
});
