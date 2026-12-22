// 只做一件事：收到推送时显示通知，点通知时回到面板里对应的页面。
// 不拦截请求、不缓存页面，所以不会有“更新了却还看到旧页面”的问题。
// 内容由面板加密后发来（internal/notify/webpush.go），一律当纯文本显示。

self.addEventListener("install", () => self.skipWaiting());
self.addEventListener("activate", (e) => e.waitUntil(self.clients.claim()));

self.addEventListener("push", (e) => {
  let m = {};
  try { m = e.data ? e.data.json() : {}; } catch { /* 内容坏了也要显示一条，不然浏览器会收回推送权限 */ }
  e.waitUntil(self.registration.showNotification(m.title || "Hostower", {
    body: m.body || "",
    icon: "/favicon-192.png",
    badge: "/push-badge.png",
    tag: m.tag || undefined,
    renotify: !!m.tag,
    requireInteraction: !!m.keep,
    data: { link: m.link || "/" },
  }));
});

self.addEventListener("notificationclick", (e) => {
  e.notification.close();
  // 只在面板自己的页面里打开，别的地址一律回首页。
  let url = new URL("/", self.location.origin);
  try {
    const u = new URL(e.notification.data?.link || "/", self.location.origin);
    if (u.origin === self.location.origin) url = u;
  } catch { /* 地址不对就回首页 */ }
  e.waitUntil((async () => {
    const open = await self.clients.matchAll({ type: "window", includeUncontrolled: true });
    // 单独给别的应用用的那一页（/link/agent）不动它。
    const c = open.find((x) => !new URL(x.url).pathname.startsWith("/link/"));
    if (c) {
      try {
        await c.focus();
        c.postMessage({ type: "open", link: url.pathname + url.search });
        return;
      } catch { /* 有的浏览器不让切过去，就另开一个 */ }
    }
    await self.clients.openWindow(url.href);
  })());
});
