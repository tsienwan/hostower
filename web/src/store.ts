// 全局状态：主机、请求和实时事件。一条 WebSocket 多路复用所有实时数据。
import { useEffect, useRef, useSyncExternalStore } from "react";
import { api, targetKey, type Bootstrap, type Group, type Host, type HostStatus, type Req } from "./api";
import { clearCache, remember } from "./cache";

export interface Toast { id: number; kind: "ok" | "err"; text: string }

interface State {
  boot: Bootstrap | null;
  hosts: Host[];
  groups: Group[];
  hostsLoaded: boolean;
  requests: Req[];
  /** 请求列表读到过没有：没读到时不能说“没有请求”。 */
  requestsLoaded: boolean;
  /** 第一次要用的数据到齐了没有（见 loadFirst）：页面等它，一次画对。 */
  first: Promise<void>;
  paused: boolean;
  /** 实时通道：null 是刚打开、还没连上过，不是断了。 */
  live: boolean | null;
  toasts: Toast[];
  /** 会话在别处有了变化（智能体的定时工作到点自己开始了）：会话页看到它变了就重新取。 */
  chatsAt: number;
  /** 档位、助手的令牌有变化：设置页上的档位要重新读。 */
  tiersAt: number;
}

let opened = () => {};
const gate = () => new Promise<void>((done) => { opened = done; });

let state: State = { boot: null, hosts: [], groups: [], hostsLoaded: false, requests: [], requestsLoaded: false, first: gate(), paused: false, live: null, toasts: [], chatsAt: 0, tiersAt: 0 };
const listeners = new Set<() => void>();

function set(patch: Partial<State>) {
  state = { ...state, ...patch };
  listeners.forEach((l) => l());
}

export function useStore<T>(selector: (s: State) => T): T {
  return useSyncExternalStore(
    (l) => { listeners.add(l); return () => listeners.delete(l); },
    () => selector(state),
  );
}

export const getState = () => state;

// ---- 流式输出：按 请求/主机 累积，单独订阅，避免每个分片都重渲染整页 ----
// 每个 请求/主机 一组订阅：一个分片只叫醒看着那一份输出的组件，不是页面上所有的输出框。
const outputs = new Map<string, string>();
const outputListeners = new Map<string, Set<() => void>>();
const key = (id: string, host: string) => id + "\u0000" + host;
const notifyOutput = (k: string) => outputListeners.get(k)?.forEach((l) => l());

export function useOutput(id: string, host: string): string | undefined {
  const k = key(id, host);
  return useSyncExternalStore((l) => {
    let set = outputListeners.get(k);
    if (!set) outputListeners.set(k, (set = new Set()));
    set.add(l);
    return () => { set!.delete(l); if (set!.size === 0) outputListeners.delete(k); };
  }, () => outputs.get(k));
}

// 页面开着很久时，请求列表和输出不能无限增长：只留最近这些。
const maxRequests = 200;

export function seedOutput(req: Req) {
  for (const t of req.targets) {
    const k = key(req.id, targetKey(t));
    // 太长的输出执行完才接上结尾：这时以取回来的为准，不管长短。
    if ((outputs.get(k)?.length ?? 0) < t.output.length || (t.truncated && t.endedAt && t.output)) outputs.set(k, t.output);
    // 分步请求里回滚命令的输出单独存一份。
    if (t.undoOutput && (outputs.get(k + "!undo")?.length ?? 0) < t.undoOutput.length) outputs.set(k + "!undo", t.undoOutput);
  }
  for (const t of req.targets) { notifyOutput(key(req.id, targetKey(t))); notifyOutput(key(req.id, targetKey(t)) + "!undo"); }
}

let toastId = 0;
export function toast(text: string, kind: "ok" | "err" = "ok") {
  // 同一条提示已经在显示：不再叠一条（断网时每个请求都会报“无法连接塔台”）。
  if (state.toasts.some((t) => t.text === text && t.kind === kind)) return;
  const id = ++toastId;
  set({ toasts: [...state.toasts, { id, kind, text }] });
  setTimeout(() => set({ toasts: state.toasts.filter((t) => t.id !== id) }), kind === "err" ? 6000 : 3500);
}

// 用户自己关掉了验证框：不算出错，不弹提示。
export const fail = (e: unknown) => { if (e instanceof Error && e.name === "VerifyCancelled") return; toast(e instanceof Error ? e.message : String(e), "err"); };

export async function loadBoot() {
  const boot = await api.bootstrap();
  set({ boot, paused: !!boot.paused });
  return boot;
}

export async function refreshHosts() {
  const { hosts, groups } = await api.hosts();
  set({ hosts, groups, hostsLoaded: true });
}

export async function refreshRequests() {
  const { requests } = await api.requests();
  set({ requests, requestsLoaded: true });
}

// 打开面板时各页都要用主机和请求，总览还要这台机器的状态和体检结果：先一起读到再画内容，
// 免得先按“还没有主机”“0 个等待中”画一遍、再推翻。读不到或太慢（1.5 秒）就不等了，照样画。
const firstWait = 1500;
export async function loadFirst(home: boolean) {
  const done = opened;
  await Promise.race([
    Promise.allSettled([
      refreshHosts(), refreshRequests(),
      home && api.self().then((r) => remember("self", r)),
      home && api.checkups().then((r) => remember("checkups", r)),
    ]).then((r) => { const bad = r.slice(0, 2).find((x) => x.status === "rejected"); if (bad) fail((bad as PromiseRejectedResult).reason); }),
    new Promise((r) => setTimeout(r, firstWait)),
  ]);
  done();
}

/**
 * 跳到请求页时带上它：批准或拒绝之后自动回到提交它的那一页，不用再从头找回来。
 * 用法：nav(`/requests/${id}`, { state: backAfterApproval })。
 */
export const backAfterApproval = { back: true } as const;

/** 涉及这台主机的请求。给 useRequestFinished 用。 */
export const onHost = (host: string) => (r: Req) => r.targets.some((tg) => tg.host === host);

/**
 * 有请求执行结束（成功或失败）时调用 reload：批准后回到原来的页面，结果出来时页面自己刷新。
 * match 给了就只看符合它的请求。
 */
export function useRequestFinished(reload: () => void, match?: (r: Req) => boolean) {
  const reqs = useStore((s) => s.requests);
  const seen = useRef<Map<string, string> | null>(null);
  const cb = useRef({ reload, match });
  cb.current = { reload, match };
  useEffect(() => {
    const prev = seen.current;
    seen.current = new Map(reqs.map((r) => [r.id, r.state]));
    if (!prev) return;
    const { reload, match } = cb.current;
    if (reqs.some((r) => (r.state === "done" || r.state === "failed") && prev.get(r.id) !== r.state && (!match || match(r)))) reload();
  }, [reqs]);
}

export function upsertRequest(r: Req) {
  const i = state.requests.findIndex((x) => x.id === r.id);
  // 不让旧的快照盖掉新的状态：命令执行得很快时，实时推送的“已结束”会比“批准”这次调用的返回值（还是“执行中”）先到。
  if (i >= 0 && ((state.requests[i].finishedAt && !r.finishedAt) || (state.requests[i].decidedAt && !r.decidedAt))) return;
  const next = [...state.requests];
  if (i >= 0) next[i] = { ...r, targets: r.targets.map((t, j) => ({ ...t, output: next[i].targets[j]?.output ?? "" })) };
  else next.unshift(r);
  if (next.length > maxRequests) {
    // 掉出列表的请求，它的输出也不再留着。
    const keep = new Set(next.slice(0, maxRequests).map((x) => x.id));
    for (const k of outputs.keys()) if (!keep.has(k.split("\u0000")[0])) outputs.delete(k);
    next.length = maxRequests;
  }
  set({ requests: next });
}

export const setPaused = (paused: boolean) => set({ paused });

let ws: WebSocket | null = null;
let retry = 0;
let stopped = true;
let timer: ReturnType<typeof setTimeout> | undefined;
// 服务端每 15 秒发一次心跳（internal/gateway 的 streamBeat）。隔这么久什么都没收到，就当连接已经断了：
// 网络悄悄断掉（换了网络、代理重启、电脑睡过一觉）时，浏览器自己可能要过很久才发现，这期间页面会一直显示“实时连接”。
const streamSilence = 45_000;
let lastHeard = 0;
let watchdog: ReturnType<typeof setInterval> | undefined;

/** 放弃这条连接并安排重连。不等浏览器的 close 事件：连接已经断了的话，它可能很久都不来。 */
function drop(sock: WebSocket) {
  if (ws !== sock) return;
  ws = null;
  sock.onopen = sock.onmessage = sock.onclose = null;
  try { sock.close(); } catch { /* 已经关了 */ }
  if (state.live || retry > 0) set({ live: false }); // 打开面板后头一次没连上还算“连接中”，再连不上才说在重连
  if (stopped) return;
  // WebSocket 被拒时浏览器不给状态码：会话过期（默认 12 小时）的话这里只会一直“正在重连”。
  // 发一个普通请求问一下；返回 401 时 api() 会通知页面回到登录界面，也就不用再重连了。
  refreshHosts().catch(() => {});
  retry = Math.min(retry + 1, 6);
  clearTimeout(timer);
  timer = setTimeout(connect, 500 * 2 ** retry);
}

// 电脑睡眠唤醒、网络恢复、切回这个页面时：不等退避的定时器，马上重连一次。
function reconnectNow() {
  if (stopped || ws || (typeof document !== "undefined" && document.hidden)) return;
  clearTimeout(timer);
  retry = 0;
  connect();
}
if (typeof window !== "undefined") {
  window.addEventListener("online", reconnectNow);
  document.addEventListener("visibilitychange", reconnectNow);
}

export function connect() {
  stopped = false;
  if (ws) return;
  const url = (location.protocol === "https:" ? "wss://" : "ws://") + location.host + "/api/v1/stream";
  const sock = new WebSocket(url);
  ws = sock;
  lastHeard = Date.now();
  clearInterval(watchdog);
  watchdog = setInterval(() => { if (ws && Date.now() - lastHeard > streamSilence) drop(ws); }, 5000);
  sock.onopen = () => {
    retry = 0;
    lastHeard = Date.now();
    set({ live: true });
    // 断线期间可能漏了事件，重连后整体刷新一次。
    refreshHosts().catch(() => {});
    refreshRequests().catch(() => {});
    touchTiers();
    // 实时连接通了说明塔台又能连上：让各个定时刷新的卡片立即补一次，清掉断网期间的报错（见 ui.tsx 的 poll）。
    window.dispatchEvent(new Event("hostower:reconnected"));
  };
  sock.onmessage = (m) => {
    lastHeard = Date.now();
    let ev: { type: string; data: unknown };
    try { ev = JSON.parse(m.data); } catch { return; }
    switch (ev.type) {
      case "request":
        upsertRequest(ev.data as Req);
        break;
      case "output": {
        const d = ev.data as { id: string; host: string; chunk: string; step?: number; undo?: boolean };
        const k = key(d.id, targetKey(d)) + (d.undo ? "!undo" : "");
        outputs.set(k, (outputs.get(k) ?? "") + d.chunk);
        notifyOutput(k);
        break;
      }
      case "hosts": {
        const all = ev.data as Record<string, HostStatus>;
        set({
          hosts: state.hosts.map((h) => {
            const st = all[h.name];
            if (!st) return h;
            let history = h.status.history ?? [];
            const last = history[history.length - 1];
            if (st.latest && (!last || last.ts !== st.latest.ts)) history = [...history, st.latest].slice(-90);
            // 推送来的容器占用不带趋势：把新的 CPU 值接到已有的趋势后面，否则小折线图一刷新就没了。
            const before = new Map((h.status.containers ?? []).map((c) => [c.name, c.history ?? []]));
            const fresh = !last || !st.latest || last.ts !== st.latest.ts;
            const containers = st.containers?.map((c) => {
              const old = before.get(c.name) ?? [];
              return { ...c, history: c.history ?? (fresh ? [...old, c.cpu].slice(-30) : old) };
            });
            return { ...h, alias: st.alias, status: { ...st, history, containers } };
          }),
        });
        break;
      }
      case "system": {
        // 系统事件不止“暂停”一种（档位、定时任务变了也会推）：只有带着 paused 的才改暂停状态。
        const d = ev.data as { paused?: boolean; maintenance?: boolean; chats?: boolean; tiers?: boolean };
        if (d.chats) set({ chatsAt: Date.now() });
        if (d.tiers) touchTiers();
        if (d.maintenance) refreshHosts().catch(() => {});
        if (typeof d.paused === "boolean") set({ paused: d.paused });
        break;
      }
    }
  };
  sock.onclose = () => drop(sock);
}

/** 让打开着的档位卡片重新读一次。签发、吊销助手的令牌以后也要叫它。 */
export const touchTiers = () => set({ tiersAt: Date.now() });

export function disconnect() {
  clearCache(); // 退出登录：上一个会话看过的数据不留在内存里
  outputs.clear();
  set({ hosts: [], groups: [], hostsLoaded: false, requests: [], requestsLoaded: false, first: gate(), toasts: [], live: null });
  stopped = true;
  clearTimeout(timer);
  clearInterval(watchdog);
  ws?.close();
  ws = null;
}
