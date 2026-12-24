// 快速跳转：Ctrl+K（Mac 上是 ⌘K）打开，输入几个字就到那台主机、那个应用、那一页或那个请求。
// 搜的都是页面上已经有的数据；已安装的应用、Snippet、定时任务第一次打开时取一次。
import { useEffect, useMemo, useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { useNavigate, useLocation } from "react-router-dom";
import { CalendarClock, CornerDownLeft, FileCode2, History, Search, Server, SquareTerminal, type LucideIcon } from "lucide-react";
import { api, type AppItem, type HostApps, type ScheduleItem, type Snippet } from "./api";
import { useStore } from "./store";
import { cached, remember } from "./cache";
import { ago } from "./ui";
import { OsIcon, osIcon } from "./osicon";
import { AppIcon } from "./pages/AppShared";
import { useT } from "./i18n";

export interface PalettePage { to: string; label: string; icon: LucideIcon }

interface Item {
  id: string; group: string; label: string; sub?: string; to: string; state?: unknown; icon: ReactNode;
  words: string; // 除了名称以外还能搜到它的字
  base: number;  // 同样匹配时谁在前面
  wait?: boolean; // “最近去过”里还没读到的那一条：先占住一行，点了、按回车都不响应
  part?: { host: string; alias?: string; names: string }; // 主机的一个分页：要打了分页名、或者主机名打全了才列出来，不然搜 web 会刷出一屏
}

const RECENT = "hostower.recent";
const MAX_SHOWN = 40;

function readRecent(): string[] {
  try { const v = JSON.parse(localStorage.getItem(RECENT) || "[]"); return Array.isArray(v) ? v.filter((x) => typeof x === "string").slice(0, 6) : []; } catch { return []; }
}

// 每个词都要对得上；名称开头对上的排最前，其次是名称里一个词的开头，再次是名称里任意位置，最后是别的字段。
function score(words: string[], it: Item): number {
  if (it.part) { const p = it.part; if (!words.some((w) => w === p.host || w === p.alias || (p.names.includes(w) && !p.host.includes(w)))) return -1; }
  const label = it.label.toLowerCase(), rest = it.words.toLowerCase();
  let sum = it.base;
  for (const w of words) {
    const at = label.indexOf(w);
    if (at === 0) sum += label.length === w.length ? 130 : 100;
    else if (at > 0) sum += /[\s\-_./·:]/.test(label[at - 1]) ? 70 : 45;
    else if (rest.includes(w)) sum += 15;
    else return -1;
  }
  return sum;
}

export default function Palette({ pages, onClose }: { pages: PalettePage[]; onClose: () => void }) {
  const t = useT();
  const nav = useNavigate();
  const loc = useLocation();
  const hosts = useStore((s) => s.hosts);
  const requests = useStore((s) => s.requests);
  const [q, setQ] = useState("");
  const [active, setActive] = useState(""); // 选中的那一条的 id，空是第一条：数据到了行会换位置，不能记行号
  const [apps, setApps] = useState<HostApps[] | undefined>(() => cached("apps:installed"));
  const [catalog, setCatalog] = useState<AppItem[] | undefined>(() => cached("apps:catalog"));
  const [snippets, setSnippets] = useState<Snippet[] | undefined>(() => cached("snippets"));
  const [schedules, setSchedules] = useState<ScheduleItem[] | undefined>(() => cached("schedules"));
  // 哪几类已经有结果了（读到或失败）。应用要连目录一起到，不然先显示代号、再换成正式的名称和图标。
  const [done, setDone] = useState(() => ({ app: !!cached("apps:installed") && !!cached("apps:catalog"), snippet: !!cached("snippets"), schedule: !!cached("schedules") }));
  const list = useRef<HTMLDivElement>(null);
  const recent = useMemo(readRecent, []);

  // 取不到就少几类结果，不打扰：主机、页面、请求总是搜得到。
  useEffect(() => {
    const names = hosts.filter((h) => h.status.online).map((h) => h.name);
    const end = (k: "app" | "snippet" | "schedule") => setDone((d) => ({ ...d, [k]: true }));
    Promise.allSettled([
      !cached("apps:installed") && names.length > 0 && api.appsInstalledAll(names).then((r) => setApps(remember("apps:installed", r))),
      !cached("apps:catalog") && api.apps().then((r) => setCatalog(remember("apps:catalog", r.apps))),
    ]).then(() => end("app"));
    if (!cached("snippets")) api.snippets().then((r) => setSnippets(remember("snippets", r.snippets))).catch(() => {}).finally(() => end("snippet"));
    api.schedules().then((r) => setSchedules(remember("schedules", r.schedules ?? []))).catch(() => {}).finally(() => end("schedule"));
    // 只在打开的那一下取。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const items = useMemo(() => {
    const out: Item[] = [];
    const parts: [string, string, number][] = [["/terminal", "终端", 4], ["?tab=services", "服务@@页签", 3], ["?tab=disk", "磁盘", 3], ["?tab=files", "文件", 3], ["?tab=network", "网络", 3], ["?tab=security", "安全", 3], ["?tab=env", "环境", 2]];
    for (const h of hosts) {
      const to = "/hosts/" + encodeURIComponent(h.name), icon = osIcon(h.status.os) ? <OsIcon os={h.status.os} /> : <Server />, words = `${h.alias ?? ""} ${h.addr} ${h.tags.join(" ")} ${h.status.os ?? ""}`;
      out.push({ id: "host:" + h.name, group: "主机", label: h.name, sub: (h.alias ? h.alias + " · " : "") + (h.status.known && !h.status.online ? t("离线") : h.status.os ?? h.addr), to, icon, words, base: 9 });
      for (const [suffix, name, base] of parts) out.push({ id: `host:${h.name}:${name}`, group: "主机", label: `${h.name} · ${t(name)}`, to: to + suffix, icon, words: `${name.split("@@")[0]} ${h.alias ?? ""}`, base, part: { host: h.name.toLowerCase(), alias: h.alias?.toLowerCase(), names: `${name.split("@@")[0]} ${t(name)}`.toLowerCase() } });
      out.push({ id: `host:${h.name}:容器`, group: "主机", label: `${h.name} · ${t("容器")}`, to: "/containers?host=" + encodeURIComponent(h.name), icon, words: `容器 docker ${h.alias ?? ""}`, base: 2, part: { host: h.name.toLowerCase(), alias: h.alias?.toLowerCase(), names: `容器 docker ${t("容器")}`.toLowerCase() } });
    }
    for (const p of pages) out.push({ id: "page:" + p.to, group: "页面", label: t(p.label), to: p.to, icon: <p.icon />, words: p.label + " " + p.to, base: 6 });
    for (const h of (done.app && apps) || []) for (const x of h.installed) {
      const app = catalog?.find((a) => a.name === x.app);
      out.push({ id: `app:${h.host}/${x.instance}`, group: "应用", label: app?.title ?? x.app, sub: x.instance === x.app ? h.host : `${x.instance} · ${h.host}`, icon: <AppIcon app={app} size={20} />,
        to: `/apps?tab=installed&at=${encodeURIComponent(h.host + "/" + x.instance)}`, words: `${x.app} ${x.instance} ${h.host}`, base: 7 });
    }
    for (const x of snippets ?? []) out.push({ id: "snippet:" + x.name, group: "Snippet", label: x.title || x.name, sub: x.name, to: "/snippets/" + encodeURIComponent(x.name), icon: <FileCode2 />, words: `${x.name} ${x.description ?? ""}`, base: 5 });
    for (const x of schedules ?? []) out.push({ id: "schedule:" + x.id, group: "定时", label: x.name, to: "/schedules", icon: <CalendarClock />, words: `${x.command} ${x.hosts.join(" ")}`, base: 4 });
    for (const r of requests.slice(0, 60)) {
      const cmd = r.targets[0]?.command ?? r.file?.path ?? "";
      out.push({ id: "req:" + r.id, group: "最近的请求", label: r.intent || cmd || r.id, sub: `${[...new Set(r.targets.map((x) => x.host))].slice(0, 3).join(", ")} · ${ago(r.createdAt)}`, to: "/requests/" + r.id, icon: <History />, words: `${cmd.slice(0, 400)} ${r.id} ${r.targets.map((x) => x.host).join(" ")}`, base: 0 });
    }
    return out;
  }, [hosts, pages, apps, catalog, snippets, schedules, done, requests, t]);

  const shown = useMemo(() => {
    const words = q.trim().toLowerCase().split(/\s+/).filter(Boolean);
    if (!words.length) {
      const byId = new Map(items.map((x) => [x.id, x]));
      // 还没读到的那几类先按原来的次序占住一行，读到了换成正式的；确实没有了（或读取失败）才去掉。
      const hold = (id: string): Item | undefined => {
        const kind = id.slice(0, id.indexOf(":")), rest = encodeURIComponent(id.slice(kind.length + 1));
        if (!(kind in done) || done[kind as keyof typeof done]) return undefined;
        const to = kind === "app" ? "/apps?tab=installed&at=" + rest : kind === "snippet" ? "/snippets/" + rest : "/schedules";
        return { id, group: "", label: t("加载中…"), to, icon: <History />, words: "", base: 0, wait: true };
      };
      const last = recent.map((id) => byId.get(id) ?? hold(id)).filter((x): x is Item => !!x && x.to !== loc.pathname + loc.search).map((x) => ({ ...x, group: "最近去过" }));
      const seen = new Set(last.map((x) => x.id));
      return [...last, ...items.filter((x) => !seen.has(x.id) && ((x.group === "主机" && x.base === 9) || x.group === "页面")).slice(0, MAX_SHOWN)];
    }
    // 先按分数挑出最像的，再按组排：组的先后由组里最高分的那一条决定，这样最像的总在第一行。
    const found = items.map((it) => ({ it, s: score(words, it) })).filter((x) => x.s >= 0).sort((a, b) => b.s - a.s);
    let reqs = 0; // 请求最多列五条，别把别的结果挤下去
    const hits = found.filter((x) => x.it.group !== "最近的请求" || ++reqs <= 5).slice(0, MAX_SHOWN);
    const groups = [...new Set(hits.map((x) => x.it.group))];
    const out = groups.flatMap((g) => hits.filter((x) => x.it.group === g).map((x) => x.it));
    out.push({ id: "run", group: "执行", label: q.trim(), sub: t("带到执行页，先看判级再提交"), to: "/run", state: { command: q.trim() }, icon: <SquareTerminal />, words: "", base: 0 });
    return out;
  }, [items, done, q, recent, loc, t]);
  const at = Math.max(0, shown.findIndex((x) => x.id === active)); // 选中的是第几行

  useEffect(() => { setActive(""); list.current?.scrollTo({ top: 0 }); }, [q]);
  useEffect(() => { list.current?.querySelector<HTMLElement>(`[data-i="${at}"]`)?.scrollIntoView({ block: "nearest" }); }, [at]);

  const go = (it: Item | undefined) => {
    if (!it || it.wait) return;
    onClose();
    // 请求过期很快，不记进“最近去过”。
    if (!it.id.startsWith("req:") && it.id !== "run") localStorage.setItem(RECENT, JSON.stringify([it.id, ...recent.filter((x) => x !== it.id)].slice(0, 6)));
    nav(it.to, it.state ? { state: it.state } : undefined);
  };

  const onKey = (e: KeyboardEvent) => {
    if (e.nativeEvent.isComposing) return; // 输入法选字时的回车和方向键
    if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); onClose(); }
    else if (e.key === "ArrowDown") { e.preventDefault(); setActive(shown[(at + 1) % shown.length]?.id ?? ""); }
    else if (e.key === "ArrowUp") { e.preventDefault(); setActive(shown[(at - 1 + shown.length) % shown.length]?.id ?? ""); }
    else if (e.key === "Enter") { e.preventDefault(); go(shown[at]); }
    else if (e.key === "Tab") e.preventDefault();
  };

  let group = "";
  return createPortal(
    <div className="overlay pal-overlay" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div className="pal" role="dialog" aria-modal="true" aria-label={t("快速跳转")} onKeyDown={onKey}>
        <div className="pal-input">
          <Search />
          <input autoFocus value={q} onChange={(e) => setQ(e.target.value)} placeholder={t("去哪台主机、哪个应用、哪一页")} aria-label={t("快速跳转")} role="combobox" aria-expanded="true" aria-controls="pal-list" aria-activedescendant={"pal-" + at} autoComplete="off" autoCorrect="off" autoCapitalize="off" spellCheck={false} enterKeyHint="go" />
          <button type="button" className="btn ghost sm pal-close" onClick={onClose}>{t("取消")}</button>
        </div>
        <div className="pal-list" id="pal-list" role="listbox" ref={list}>
          {shown.map((it, i) => {
            const head = it.group !== group ? (group = it.group) : "";
            return (
              <div key={it.group + it.id} role="presentation">
                {head && <div className="pal-group" role="presentation">{t(head)}</div>}
                <div id={"pal-" + i} data-i={i} role="option" aria-selected={i === at} aria-disabled={it.wait} className={"pal-item" + (i === at ? " on" : "")} onPointerMove={() => i !== at && setActive(it.id)} onClick={() => go(it)}>
                  <span className="pal-icon">{it.icon}</span>
                  <span className={"pal-label ellipsis" + (it.id === "run" ? " mono" : it.wait ? " muted" : "")}>{it.label}</span>
                  {it.sub && <span className="pal-sub ellipsis">{it.sub}</span>}
                  <CornerDownLeft className="pal-enter" aria-hidden="true" />
                </div>
              </div>
            );
          })}
        </div>
      </div>
    </div>,
    document.body,
  );
}
