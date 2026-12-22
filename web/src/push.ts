// 这台设备上的推送：注册后台脚本（public/sw.js），向浏览器要一个推送地址和密钥，交给面板存成一个通知渠道。
import { api, type NotifyChannel, type NotifySecret } from "./api";

const b64 = (buf: ArrayBuffer | null) => btoa(String.fromCharCode(...new Uint8Array(buf ?? new ArrayBuffer(0)))).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
const unb64 = (s: string) => Uint8Array.from(atob(s.replace(/-/g, "+").replace(/_/g, "/")), (c) => c.charCodeAt(0));

const isIOS = () => /iPhone|iPad|iPod/.test(navigator.userAgent) || (navigator.platform === "MacIntel" && navigator.maxTouchPoints > 1);

// 这台设备现在能不能开推送。返回的是中文原文，显示时翻译；能开就是空字符串。
export function pushProblem(): string {
  if (!window.isSecureContext) return "推送只能在 HTTPS 地址上用。";
  if (!("serviceWorker" in navigator) || !("PushManager" in window) || !("Notification" in window)) {
    return isIOS()
      ? "iPhone 和 iPad 要先把 Hostower 加到主屏幕：在 Safari 里点“分享 → 添加到主屏幕”，再从主屏幕打开它，回到这里添加。需要 iOS 16.4 或更新的版本。"
      : "这个浏览器不支持推送，换 Chrome、Edge、Firefox 或 Safari 试试。";
  }
  if (Notification.permission === "denied") return "浏览器里已经禁止了 Hostower 发通知。到浏览器的网站设置里把“通知”改成允许，再回来添加。";
  return "";
}

// 给渠道起个默认名字：看得出是哪台设备、哪个浏览器。
export function deviceName(): string {
  const ua = navigator.userAgent;
  const os = /iPhone/.test(ua) ? "iPhone" : isIOS() ? "iPad" : /Android/.test(ua) ? "Android" : /Windows/.test(ua) ? "Windows" : /Mac/.test(ua) ? "Mac" : /CrOS/.test(ua) ? "ChromeOS" : /Linux/.test(ua) ? "Linux" : "";
  if (os === "iPhone" || os === "iPad") return os;
  const br = /Edg/.test(ua) ? "Edge" : /OPR\//.test(ua) ? "Opera" : /SamsungBrowser/.test(ua) ? "Samsung" : /Firefox/.test(ua) ? "Firefox" : /Chrome/.test(ua) ? "Chrome" : /Safari/.test(ua) ? "Safari" : "";
  return [os, br].filter(Boolean).join(" · ") || "Web";
}

async function current(): Promise<PushSubscription | null> {
  if (!("serviceWorker" in navigator)) return null;
  const reg = await navigator.serviceWorker.getRegistration("/").catch(() => undefined);
  return (await reg?.pushManager?.getSubscription().catch(() => null)) ?? null;
}

// 这台设备的推送地址的指纹，和列表里的 webpush.sub 对得上的就是这台设备。
export async function thisDevice(): Promise<string> {
  const sub = await current();
  if (!sub || !crypto.subtle) return "";
  const sum = new Uint8Array(await crypto.subtle.digest("SHA-256", new TextEncoder().encode(sub.endpoint)));
  return [...sum.slice(0, 8)].map((b) => b.toString(16).padStart(2, "0")).join("");
}

// 打开这台设备的推送。要在点击里调用：浏览器只在这时弹出授权。
export async function subscribe(key: Promise<string>): Promise<NotifySecret> {
  const bad = pushProblem();
  if (bad) throw new Error(bad);
  if (await Notification.requestPermission() !== "granted") throw new Error("没有允许通知，推送没有打开。");
  await navigator.serviceWorker.register("/sw.js");
  const reg = await navigator.serviceWorker.ready;
  const want = unb64(await key);
  let sub = await reg.pushManager.getSubscription();
  // 换过面板的签名密钥（比如重装过）：旧的订阅收不到了，重新来。
  if (sub && b64(sub.options.applicationServerKey) !== b64(want.buffer)) { await sub.unsubscribe(); sub = null; }
  try {
    sub ??= await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: want });
  } catch {
    throw new Error("浏览器连不上它的推送服务。检查这台设备能不能访问（Chrome 用的是谷歌的服务），或者换个浏览器。");
  }
  return { endpoint: sub.endpoint, p256dh: b64(sub.getKey("p256dh")), auth: b64(sub.getKey("auth")) };
}

// 删掉的正好是这台设备的渠道：浏览器这边也退订，不留一个没用的地址。
export async function forget(c: NotifyChannel): Promise<void> {
  if (c.webpush && c.webpush.sub === await thisDevice()) await (await current())?.unsubscribe().catch(() => false);
}

// 点了通知：后台脚本把已经打开的面板切到前面，再告诉它去哪一页。
export function onNotificationClick(go: (link: string) => void): () => void {
  if (!("serviceWorker" in navigator)) return () => {};
  const f = (e: MessageEvent) => { if (e.data?.type === "open" && typeof e.data.link === "string" && /^\/(?!\/)/.test(e.data.link)) go(e.data.link); };
  navigator.serviceWorker.addEventListener("message", f);
  return () => navigator.serviceWorker.removeEventListener("message", f);
}

export const pushKey = () => api.notifyPushKey().then((r) => r.key);
