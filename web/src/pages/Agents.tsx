// Agent 协作：把同一个任务派给多台主机上的 AI 编程助手，并排看结果，再让其中一个汇总；
// 上面的协作图实时画出塔台和各台主机之间正在发生的事（下发命令、分发文件、助手在思考、助手经由哪台网关调模型）。
// 这一页没有自己的执行通道：派发和汇总都是请求，判级、审批、审计照常；图上的东西全部来自已有的数据。
import { createContext, useContext, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { Bot, Box, Check, ChevronDown, ChevronUp, Columns3, Eye, Network, Play, Sigma, TriangleAlert } from "lucide-react";
import { api, type AppInstalled, type AppItem, type EnvTool, type HostApps, type HostEnv, type HostTools, type Preview, type Req } from "../api";
import { backAfterApproval, fail, useOutput, useStore } from "../store";
import { Empty, LevelBadge, Modal, ago } from "../ui";
import { PreviewPanel } from "../shared";
import { cached, remember } from "../cache";
import { ts, useT } from "../i18n";
import { HostPicker } from "./FileSync";
import { afterSubmit } from "../quick";

type AgentID = "claude" | "codex" | "agy" | "dsh" | "openclaw" | "hermes";
// unconfined：没有只读模式的助手（文件工具读写不分、限制不到工作目录里），派给它的任务固定按高危审批。
// docker：同一个助手的容器版应用。它在容器里常驻、碰不到主机上的文件，所以图上画出来，但派不了任务。
const agents: { id: AgentID; title: string; app?: string; docker?: string; letter: string; color: string; summary: boolean; task: boolean; unconfined?: boolean }[] = [
  { id: "claude", title: "Claude Code", app: "claude-code", letter: "C", color: "#D97757", summary: true, task: true },
  { id: "codex", title: "Codex CLI", app: "codex", letter: "X", color: "#10A37F", summary: false, task: true },
  { id: "agy", title: "Antigravity CLI", app: "antigravity-cli", letter: "A", color: "#4E87F6", summary: false, task: true },
  { id: "openclaw", title: "OpenClaw", app: "openclaw", docker: "openclaw-docker", letter: "O", color: "#E5484D", summary: false, task: true },
  { id: "hermes", title: "Hermes Agent", app: "hermes-agent", docker: "hermes-docker", letter: "H", color: "#8E6FD8", summary: false, task: true, unconfined: true },
  { id: "dsh", title: "DeepSeek Harness", app: "deepseek-harness", letter: "D", color: "#5786FE", summary: false, task: false },
];
/** 应用名 → 目录里的官方图标（data: 地址）。目录还没取到时是空的，头像先显示字母。 */
const Logos = createContext<Record<string, string>>({});

/** 助手的头像：白底上放官方图标；目录里没有图标的退回彩色底加字母。 */
function AgentFace({ id, size }: { id: AgentID; size?: "sm" | "xs" }) {
  const logos = useContext(Logos);
  const a = agents.find((g) => g.id === id)!;
  const cls = "agent-face" + (size ? " " + size : "");
  const logo = a.app ? logos[a.app] : undefined;
  if (logo) return <span className={cls + " logo"} aria-hidden="true"><img src={logo} alt="" /></span>;
  return <span className={cls} style={{ background: a.color }} aria-hidden="true">{a.letter}</span>;
}

const gateways: Record<string, { short: string; title: string }> = {
  litellm: { short: "LL", title: "LiteLLM" }, "new-api": { short: "NA", title: "New API" }, ollama: { short: "OL", title: "Ollama" },
};

/** 一台主机上的助手和网关（来自“已安装”的只读查询，再补上环境检测里看到的其他安装方式）。 */
interface HostCrew {
  agents: { id: AgentID; version?: string; provider?: string; model?: string; baseUrl?: string; docker?: boolean }[];
  gateways: { app: string; instance: string; port?: string; running: boolean }[];
}

function crewOf(installed: AppInstalled[] | undefined, tools: EnvTool[] | undefined): HostCrew {
  const crew: HostCrew = { agents: [], gateways: [] };
  for (const x of installed ?? []) {
    const a = agents.find((g) => g.app === x.app || g.docker === x.app);
    if (a) {
      const docker = a.docker === x.app;
      const entry = { id: a.id, version: x.version, provider: x.config?.provider, model: x.config?.model, baseUrl: x.config?.base_url, docker };
      const i = crew.agents.findIndex((c) => c.id === a.id);
      // 同一台主机上脚本版和容器版都装了时，记脚本版（派任务用的是它）。
      if (i < 0) crew.agents.push(entry);
      else if (crew.agents[i].docker && !docker) crew.agents[i] = entry;
    }
    if (gateways[x.app]) crew.gateways.push({ app: x.app, instance: x.instance, port: x.params?.port, running: x.containers.some((c) => c.state === "running") });
  }
  for (const tool of tools ?? []) {
    const a = agents.find((g) => g.id === tool.name);
    if (!a || !tool.installed) continue;
    const i = crew.agents.findIndex((c) => c.id === a.id);
    if (i < 0) crew.agents.push({ id: a.id, version: tool.version });
    else if (crew.agents[i].docker) crew.agents[i] = { id: a.id, version: tool.version }; // 主机上另有能直接运行的一份
  }
  return crew;
}

/** 从地址里取主机名（去掉账号、端口和方括号）。 */
function bareHost(addr: string) {
  let a = addr.trim().replace(/^[^@]*@/, "");
  if (a.startsWith("[")) return a.slice(1, a.indexOf("]"));
  if ((a.match(/:/g) ?? []).length === 1) a = a.replace(/:\d+$/, "");
  return a;
}

// Agent 任务和汇总请求的来源标记（agent:claude、agent-summary:claude）。用户自己的 Snippet 也可能叫 agent-xxx，所以要整段匹配。
const agentRe = /^agent(-summary)?:(\w+)$/;
const isAgentReq = (r: Req) => agentRe.test(r.snippet ?? "");

/** 一次请求属于哪一类流动：给图上的小包裹上色。 */
function flowKind(r: Req): "agent" | "file" | "app" | "cmd" {
  if (isAgentReq(r)) return "agent";
  if (r.input?.kind === "upload" || r.kind === "file.write") return "file";
  if (/^app(-config|-sso)?:/.test(r.snippet ?? "")) return "app";
  return "cmd";
}

// ---------- 协作看板 ----------
// 上面一块总览：多少个助手、分布在几台主机、每种助手各几台、正在进行什么；
// 下面每台主机一张卡片，卡片里直接是它的助手（官方图标、名字、版本、正在干什么、经由哪台网关）。
// 宽屏多列、手机一列；状态都写成字，不只靠颜色；动效在“减少动态效果”时全部停下。

/** 主机上的助手经由哪台网关调用模型：配置里的接口地址指向另一台（或同一台）主机上的 LiteLLM / New API / Ollama。 */
function modelRoute(h: { name: string }, a: HostCrew["agents"][number], hosts: { name: string; addr: string }[], crews: Record<string, HostCrew>) {
  if (!a.baseUrl) return null;
  let u: URL;
  try { u = new URL(a.baseUrl); } catch { return null; }
  const target = /^(127\.0\.0\.1|localhost|\[::1\])$/.test(u.hostname) ? h : hosts.find((x) => bareHost(x.addr) === u.hostname.replace(/^\[|\]$/g, ""));
  if (!target) return null;
  // 端口对得上的网关优先；对不上（比如前面套了反向代理，走 443）就算这台主机上的第一个网关。
  const gws = crews[target.name]?.gateways ?? [];
  const gw = gws.find((g) => g.port === (u.port || (u.protocol === "https:" ? "443" : "80"))) ?? gws[0];
  return gw ? { host: target.name, gateway: gateways[gw.app]?.title ?? gw.app } : null;
}

type CSSVars = React.CSSProperties & Record<`--${string}`, string | number>;

/** 调度流向图：左边是塔台（这个面板），中间是各家助手，右边是主机。
 *  曲线从塔台流向助手、再从助手流向装了它的每台主机；线的颜色是助手的品牌色，粗细跟着它装在几台主机上。
 *  有操作在进行时，光点沿着曲线流向正在干活的主机；鼠标停在（手机上点一下）助手或主机上，只亮出和它有关的线。
 *  节点是普通的 HTML，曲线按节点的实际位置画在下面一层 SVG 里，窄屏一样对得上。 */
type Route = { key: string; d: string; from: string; to: string; color: string; width: number; state: string; docker?: boolean; x1: number; x2: number };
function CrewFlow({ crews }: { crews: Record<string, HostCrew> }) {
  const t = useT();
  const hosts = useStore((s) => s.hosts);
  const requests = useStore((s) => s.requests);
  const running = requests.filter((r) => r.state === "running");
  const pending = new Set(requests.filter((r) => r.state === "pending").flatMap((r) => r.targets.map((tg) => tg.host)));
  const flows = new Map<string, { kind: ReturnType<typeof flowKind>; label: string; id: string }[]>(); // 主机 → 正在下发的东西
  const busyAgents = new Map<string, Set<string>>(); // 主机 → 正在干活的助手
  for (const r of running) {
    for (const tg of r.targets) {
      if (tg.state !== "running") continue;
      flows.set(tg.host, [...(flows.get(tg.host) ?? []), { kind: flowKind(r), label: ts(r.intent), id: r.id }]);
      const m = agentRe.exec(r.snippet ?? "");
      if (m) busyAgents.set(tg.host, new Set([...(busyAgents.get(tg.host) ?? []), m[2]]));
    }
  }
  const busy = running.length > 0;
  const stateOf = (h: (typeof hosts)[number]) => (h.status.known && !h.status.online ? "off" : flows.has(h.name) ? "active" : pending.has(h.name) ? "waiting" : h.status.online ? "ok" : "off");
  const counts = agents.map((a) => ({ a, n: hosts.filter((h) => crews[h.name]?.agents.some((x) => x.id === a.id)).length })).filter((x) => x.n > 0);
  const ghost = counts.length === 0;
  const column = ghost ? agents.filter((a) => a.task).map((a) => ({ a, n: 0 })) : counts;
  const working = new Set([...busyAgents.values()].flatMap((x) => [...x]));
  // 主机排序：正在干活的、等批准的、有助手的、没助手的、离线的。
  const rank = { active: 0, waiting: 1, ok: 2, off: 4 } as Record<string, number>;
  const rows = hosts.map((h) => ({ h, state: stateOf(h), crew: crews[h.name] }))
    .sort((x, y) => (rank[x.state] + (x.crew?.agents.length ? 0 : 1)) - (rank[y.state] + (y.crew?.agents.length ? 0 : 1)) || x.h.name.localeCompare(y.h.name));
  const total = counts.reduce((n, c) => n + c.n, 0);
  const crewed = hosts.filter((h) => crews[h.name]?.agents.length).length;

  const wrap = useRef<HTMLDivElement>(null);
  const [routes, setRoutes] = useState<Route[]>([]);
  const [focus, setFocus] = useState<string | null>(null); // "a:claude" 或 "h:api-1"
  // 拓扑一变（主机、助手、状态）就重新量一次节点位置；尺寸变了也重新量。
  const shape = rows.map((r) => r.h.name + ":" + r.state + ":" + (r.crew?.agents.map((a) => a.id).join("+") ?? "")).join("|") + "#" + column.map((c) => c.a.id + c.n).join(",");
  useLayoutEffect(() => {
    const el = wrap.current;
    if (!el) return;
    const calc = () => {
      const box = el.getBoundingClientRect();
      const at = new Map<string, DOMRect>();
      el.querySelectorAll<HTMLElement>("[data-node]").forEach((n) => at.set(n.dataset.node!, n.getBoundingClientRect()));
      const right = (k: string) => { const r = at.get(k)!; return [r.right - box.left, r.top + r.height / 2 - box.top]; };
      const left = (k: string) => { const r = at.get(k)!; return [r.left - box.left, r.top + r.height / 2 - box.top]; };
      const xs = (a: number[], b: number[]) => ({ x1: a[0], x2: b[0] });
      // 两端正好同高时把终点挪半个像素：有的浏览器（iPhone 上的 Safari）不画外框高度为 0 的渐变线。
      const curve = ([x1, y1]: number[], [x2, y2]: number[]) => { if (Math.abs(y2 - y1) < 0.5) y2 = y1 + 0.5; const m = (x2 - x1) * 0.55; return `M${x1.toFixed(1)},${y1.toFixed(1)} C${(x1 + m).toFixed(1)},${y1.toFixed(1)} ${(x2 - m).toFixed(1)},${y2.toFixed(1)} ${x2.toFixed(1)},${y2.toFixed(1)}`; };
      const out: Route[] = [];
      if (!at.has("tower")) return;
      for (const { a, n } of column) {
        const k = "a:" + a.id;
        if (!at.has(k)) continue;
        const hot = rows.some((r) => r.state === "active" && busyAgents.get(r.h.name)?.has(a.id));
        out.push({ key: "t-" + a.id, d: curve(right("tower"), left(k)), ...xs(right("tower"), left(k)), from: "tower", to: k, color: a.color, width: ghost ? 1 : Math.min(7, 1.5 + n * 0.6), state: hot ? "active" : ghost ? "off" : "ok" });
      }
      for (const { h, state, crew } of rows) {
        const hk = "h:" + h.name;
        if (!at.has(hk)) continue;
        for (const x of crew?.agents ?? []) {
          const meta = agents.find((g) => g.id === x.id);
          const ak = "a:" + x.id;
          if (!meta || !at.has(ak)) continue;
          const st = state === "active" && !busyAgents.get(h.name)?.has(x.id) && busyAgents.has(h.name) ? "ok" : state;
          out.push({ key: h.name + "-" + x.id, d: curve(right(ak), left(hk)), ...xs(right(ak), left(hk)), from: ak, to: hk, color: meta.color, width: 1.6, state: st, docker: x.docker });
        }
      }
      setRoutes(out);
    };
    calc();
    // 节点换了位置（比如窄屏样式让塔台和助手靠上）但外框大小没变时也要重画，所以每一列都盯着。
    const ro = new ResizeObserver(calc);
    ro.observe(el);
    el.querySelectorAll(".flow-col").forEach((c) => ro.observe(c));
    window.addEventListener("resize", calc);
    return () => { ro.disconnect(); window.removeEventListener("resize", calc); };
  }, [shape]); // eslint-disable-line react-hooks/exhaustive-deps

  if (hosts.length === 0) return <Empty icon={<Bot />} title={t("还没有主机")} />;
  // 聚焦时和它有关的节点：助手 → 它所在的主机；主机 → 它上面的助手。
  const lit = (k: string) => {
    if (!focus) return true;
    if (k === focus || k === "tower") return true;
    return routes.some((r) => (r.from === focus && r.to === k) || (r.to === focus && r.from === k));
  };
  const routeLit = (r: Route) => !focus || r.from === focus || r.to === focus || (focus.startsWith("a:") && r.to === focus) || (focus.startsWith("h:") && r.from === "tower" && routes.some((x) => x.to === focus && x.from === r.to));
  // 鼠标停上去就聚焦；触屏上点一下切换（触屏不看悬停，免得“停上去”和“点一下”互相抵消）。
  const hover = (k: string) => ({
    onPointerEnter: (e: React.PointerEvent) => { if (e.pointerType === "mouse") setFocus(k); },
    onPointerLeave: (e: React.PointerEvent) => { if (e.pointerType === "mouse") setFocus(null); },
    onPointerDown: (e: React.PointerEvent) => { if (e.pointerType !== "mouse") setFocus((f) => (f === k ? null : k)); },
  });
  return (
    <div className={"flow" + (busy ? " busy" : "") + (focus ? " focusing" : "")}>
      <div className="flow-head">
        <div className="flow-stat"><b className="num">{total}</b><span>{t("个助手")}</span></div>
        <div className="flow-stat"><b className="num">{crewed}<i>/{hosts.length}</i></b><span>{t("台主机上有助手")}</span></div>
        <div className={"flow-live" + (busy ? " on" : "")}><i />{busy ? t("{n} 个操作进行中", { n: running.length }) : t("没有进行中的操作")}</div>
        <span className="grow" />
        {running.slice(0, 2).map((r) => (
          <Link key={r.id} className="flow-op" to={`/requests/${r.id}`}><i className={"lg-packet " + flowKind(r)} /><span>{ts(r.intent)}</span></Link>
        ))}
      </div>
      <div className="flow-stage" ref={wrap}>
        <svg className="flow-wires" aria-hidden="true">
          <defs>
            {routes.filter((r) => r.from === "tower").map((r) => (
              // 按实际坐标算渐变：按线的外框算时，正好水平的线外框高度为 0，浏览器会整条不画。
              <linearGradient key={r.key} id={"fg-" + r.key} gradientUnits="userSpaceOnUse" x1={r.x1} x2={r.x2} y1="0" y2="0">
                <stop offset="0%" stopColor="var(--primary)" /><stop offset="100%" stopColor={r.color} />
              </linearGradient>
            ))}
          </defs>
          {routes.map((r, i) => (
            <g key={r.key} className={"wire " + r.state + (r.docker ? " docker" : "") + (routeLit(r) ? "" : " dim")}>
              <path d={r.d} className="wire-glow" style={{ stroke: r.from === "tower" ? `url(#fg-${r.key})` : r.color, strokeWidth: r.width + 6 }} />
              <path d={r.d} className="wire-line" style={{ stroke: r.from === "tower" ? `url(#fg-${r.key})` : r.color, strokeWidth: r.width }} />
              {r.state !== "off" && (r.state === "active" ? [0, 1, 2] : [0]).map((k) => (
                <circle key={k} r={r.state === "active" ? 3.2 : 2} className="wire-spark" style={{ fill: r.color, color: r.color }}>
                  <animateMotion path={r.d} dur={r.state === "active" ? "1.4s" : `${4 + (i % 5) * 0.7}s`} begin={`${k * 0.47 + (r.state === "active" ? 0 : (i % 9) * 0.6)}s`} repeatCount="indefinite" />
                </circle>
              ))}
            </g>
          ))}
        </svg>
        <div className="flow-col tower-col">
          <div className={"flow-tower" + (busy ? " on" : "")} data-node="tower">
            <span className="tower-ring" /><span className="tower-ring r2" />
            {/* 塔身和海浪的中心在 (30, 29.5)，灯光往右伸出去；画布挪一下，让塔身落在正中 */}
            <svg viewBox="-2 -2.5 64 64" className="tower-icon" aria-hidden="true">
              <path d="M39 21 62 11v20z" fill="var(--warn)" opacity=".85" className="tower-lamp" />
              <path d="M24 17 32 9l8 8z M26 19h12l3 24H23z" fill="var(--text)" />
              <path d="M9 47.5c5-4 9-4 14 0s9 4 14 0 9-4 14 0" fill="none" stroke="var(--accent)" strokeWidth="4" strokeLinecap="round" />
            </svg>
          </div>
          <span className="flow-cap">{t("塔台")}</span>
        </div>
        <div className="flow-col agent-col">
          {column.map(({ a, n }) => (
            <button key={a.id} type="button" data-node={"a:" + a.id} className={"flow-agent" + (working.has(a.id) ? " working" : "") + (ghost ? " ghost" : "") + (lit("a:" + a.id) ? "" : " dim") + (focus === "a:" + a.id ? " focus" : "")}
              style={{ "--c": a.color } as CSSVars} {...hover("a:" + a.id)} title={a.title}>
              <span className="flow-agent-icon"><AgentFace id={a.id} /></span>
              <span className="flow-agent-text"><b>{a.title}</b><small>{ghost ? t("还没装") : working.has(a.id) ? <span className="shimmer">{t("正在思考")}</span> : t("{n} 台主机", { n })}</small></span>
              {!ghost && <span className="flow-agent-n num">{n}</span>}
            </button>
          ))}
        </div>
        <div className="flow-col host-col">
          {rows.map(({ h, state, crew }) => {
            const k = "h:" + h.name;
            const cpu = state === "off" ? undefined : h.status.latest?.cpu;
            const label = { off: t("离线"), active: t("执行中"), waiting: t("等待批准"), ok: t("在线") }[state];
            const doing = busyAgents.get(h.name);
            const gws = crew?.gateways ?? [];
            return (
              <div key={h.name} data-node={k} className={"flow-host " + state + (crew?.agents.length ? "" : " bare") + (lit(k) ? "" : " dim") + (focus === k ? " focus" : "")} {...hover(k)}>
                <span className="fh-dot" aria-hidden="true" />
                <Link className="fh-name mono" to={`/hosts/${encodeURIComponent(h.name)}`} onClick={(e) => e.stopPropagation()}>{h.name}</Link>
                <span className="fh-crew">
                  {crew?.agents.map((x) => {
                    const meta = agents.find((g) => g.id === x.id);
                    if (!meta) return null;
                    const route = modelRoute(h, x, hosts, crews);
                    const tip = [meta.title, x.docker && t("容器版：在容器里常驻，派不了任务"), x.version, x.model, route && t("经由 {host} 的 {gateway}", { host: route.host, gateway: route.gateway })].filter(Boolean).join(" · ");
                    return (
                      <span key={x.id} className={"fh-face" + (doing?.has(x.id) ? " working" : "") + (x.docker ? " docker" : "")} style={{ "--c": meta.color } as CSSVars} title={tip}>
                        <AgentFace id={x.id} size="xs" />{x.docker && <Box className="fh-box" aria-label={t("容器版")} />}
                      </span>
                    );
                  })}
                  {!crew?.agents.length && <span className="fh-none">{state === "off" || !crew ? t("查不到") : t("没有助手")}</span>}
                </span>
                {gws.map((g) => <span key={g.instance} className={"fh-gw hide-sm" + (g.running ? "" : " off")} title={(gateways[g.app]?.title ?? g.app) + " · " + g.instance}><Network />{gateways[g.app]?.title ?? g.app}</span>)}
                <span className="grow" />
                {cpu !== undefined && <span className="fh-cpu mono hide-sm" title="CPU"><i style={{ width: `${Math.min(100, Math.max(3, cpu))}%` }} className={cpu >= 90 ? "crit" : cpu >= 70 ? "warn" : ""} />{Math.round(cpu)}%</span>}
                <span className={"fh-state " + state}>{label}</span>
              </div>
            );
          })}
        </div>
      </div>
      <div className="crew-legend">
        <span><i className="lg-packet agent" />{t("Agent 任务")}</span>
        <span><i className="lg-packet file" />{t("分发文件")}</span>
        <span><i className="lg-packet app" />{t("安装应用")}</span>
        <span><i className="lg-packet cmd" />{t("其他命令")}</span>
        <span><Network className="lg-gw" />{t("网关")}</span>
        <span><Box className="lg-box" />{t("容器版助手（派不了任务）")}</span>
        <span className="hide-sm">{t("鼠标停在助手或主机上，只看和它有关的连线")}</span>
      </div>
      <div className="hint">{t("token 用量和花费在网关自己的管理界面里看：让各台主机上的助手都经由同一台 LiteLLM 或 New API，就能按密钥、按模型统计。")}</div>
    </div>
  );
}

// ---------- 派任务 ----------

function TaskForm({ crews }: { crews: Record<string, HostCrew> }) {
  const t = useT();
  const nav = useNavigate();
  const [agent, setAgent] = useState<AgentID>("claude");
  const [hosts, setHosts] = useState<string[]>([]);
  const [dir, setDir] = useState("");
  const [prompt, setPrompt] = useState("");
  const [write, setWrite] = useState(false);
  const [preview, setPreview] = useState<Preview | null>(null);
  const [busy, setBusy] = useState(false);
  const missing = hosts.filter((h) => crews[h] && !crews[h].agents.some((a) => a.id === agent && !a.docker));
  const ready = hosts.length > 0 && dir.trim().startsWith("/") && prompt.trim() !== "" && !busy;
  const unconfined = !!agents.find((x) => x.id === agent)?.unconfined;
  const body = { agent, hosts, dir: dir.trim(), prompt: prompt.trim(), write: write && !unconfined };
  useEffect(() => { setPreview(null); }, [agent, hosts.join(","), dir, prompt, write]); // eslint-disable-line react-hooks/exhaustive-deps

  const check = () => { setBusy(true); api.agentTask({ ...body, preview: true }).then((r) => setPreview(r as unknown as Preview)).catch(fail).finally(() => setBusy(false)); };
  const submit = async () => {
    setBusy(true);
    try {
      const r = await api.agentTask(body);
      const reqs = (r as { requests?: Req[] }).requests ?? [];
      await afterSubmit(nav, reqs.slice(0, 1), { watch: true });
    } catch (e) { fail(e); } finally { setBusy(false); }
  };
  return (
    <div className="card composer">
      <div className="card-head"><h2>{t("派任务")}</h2><span className="muted" style={{ fontSize: 12.5 }}>{t("同一个任务交给多台主机上的助手各自去做；它们只在自己那台主机上看、自己那台主机上改")}</span></div>
      <div className="card-body col" style={{ gap: 16 }}>
        <div className="agent-picks" role="radiogroup" aria-label={t("AI 编程助手")}>
          {agents.filter((a) => a.task).map((a) => (
            <button key={a.id} role="radio" aria-checked={agent === a.id} className={"agent-pick" + (agent === a.id ? " on" : "")} onClick={() => setAgent(a.id)}>
              <AgentFace id={a.id} />{a.title}
            </button>
          ))}
        </div>
        <div className="field">
          <label htmlFor="ag-prompt">{t("任务")}</label>
          <textarea id="ag-prompt" className="textarea" rows={4} maxLength={4000} placeholder={t("例如：检查这台主机上 nginx 的配置和最近的错误日志，有问题就说明原因和改法，不要改动任何文件。")} value={prompt} onChange={(e) => setPrompt(e.target.value)} />
        </div>
        <div className="form-grid">
          <div className="field">
            <label htmlFor="ag-dir">{t("工作目录")}</label>
            <input id="ag-dir" className="input mono" placeholder="/srv/app" value={dir} onChange={(e) => setDir(e.target.value)} />
            <span className="hint">{t("助手在这个目录里干活；它能读到的东西以登录账号的权限为准。")}</span>
          </div>
          <div className="field">
            <label>{t("权限")}</label>
            {unconfined ? (
              <span className="hint warn-text">{t("{name} 没有只读模式：它拿到的是读写文件和联网查询的工具（不给终端），能改登录账号够得着的任何文件。这类任务固定按 L2 审批。", { name: agents.find((x) => x.id === agent)?.title ?? "" })}</span>
            ) : (
              <>
                <label className="row" style={{ gap: 8, fontWeight: 400 }}><input type="checkbox" checked={write} onChange={(e) => setWrite(e.target.checked)} />{t("允许修改工作目录里的文件")}</label>
                <span className="hint">{write ? t("只放开工作目录里的修改；执行别的命令、改别处的文件仍会被拒绝。") : t("只读：助手只能看、不能改，要它执行命令时会被拒绝。")}</span>
              </>
            )}
          </div>
        </div>
        <HostPicker picked={hosts} onChange={setHosts} />
        {missing.length > 0 && (
          <div className="note warn"><TriangleAlert /><span>
            {t("这几台主机上没看到 {agent}：{hosts}。可以先在应用目录里装上并配置好，否则那几台会执行失败。", { agent: agents.find((a) => a.id === agent)!.title, hosts: missing.join("、") })}
            {agents.find((a) => a.id === agent)!.app && <>{" "}<Link to={`/apps?install=${agents.find((a) => a.id === agent)!.app}`}>{t("去安装")}</Link></>}
          </span></div>
        )}
        {preview && <PreviewPanel preview={preview} />}
        <div className="row wrap" style={{ gap: "8px 10px" }}>
          <span className="muted" style={{ fontSize: 12.5, flex: "1 1 240px" }}>{t("提交后变成一个请求，批准后才会运行；每台主机的输出实时显示在请求页上。")}</span>
          <span className="grow" />
          <button className="btn" disabled={!ready} onClick={check}><Eye />{t("预览判级")}</button>
          <button className="btn primary" disabled={!ready} onClick={submit}><Play />{t("提交任务")}</button>
        </div>
      </div>
    </div>
  );
}

// ---------- 最近的任务 ----------

function TargetTail({ id, host, fallback }: { id: string; host: string; fallback: string }) {
  const streamed = useOutput(id, host);
  const text = streamed ?? fallback;
  return <pre className="term agent-out">{text.split("\n").slice(-40).join("\n")}</pre>;
}

function TaskCard({ r }: { r: Req }) {
  const t = useT();
  const nav = useNavigate();
  const [open, setOpen] = useState(r.state === "running");
  const [full, setFull] = useState<Req | null>(null);
  const [summing, setSumming] = useState(false);
  const m = agentRe.exec(r.snippet ?? "");
  const meta = agents.find((a) => a.id === m?.[2]);
  useEffect(() => { if (open && r.state !== "running" && r.state !== "pending") api.request(r.id).then(setFull).catch(() => {}); }, [open, r.id, r.state]);
  const targets = full?.targets ?? r.targets;
  return (
    <div className={"agent-task" + (r.state === "running" ? " running" : "")}>
      <div className="row wrap" style={{ gap: 8 }}>
        {meta && <span className="crew-icon sm" style={{ "--c": meta.color } as CSSVars}><AgentFace id={meta.id} /></span>}
        <Link to={`/requests/${r.id}`} className="ellipsis grow" style={{ fontWeight: 560, minWidth: 0 }}>{ts(r.intent)}</Link>
        <LevelBadge level={r.level} />
        <span className="muted" style={{ fontSize: 12 }}>{ago(r.createdAt)}</span>
        {m && !m[1] && (r.state === "done" || r.state === "failed") && <button className="btn sm" onClick={() => setSumming(true)}><Sigma />{t("汇总")}</button>}
        <button className="btn ghost icon sm" onClick={() => setOpen((v) => !v)} title={open ? t("收起") : t("并排看结果")} aria-label={open ? t("收起") : t("并排看结果")}>{open ? <ChevronUp /> : <Columns3 />}</button>
      </div>
      <div className="agent-chips">
        {r.targets.map((tg) => (
          <span key={tg.host} className={"agent-chip " + tg.state} title={t(stateText[tg.state] ?? tg.state)}>
            {tg.state === "running" ? <span className="think-dots" aria-hidden><i /><i /><i /></span> : tg.state === "ok" ? <Check /> : tg.state === "failed" || tg.state === "error" ? <TriangleAlert /> : null}
            <span className="mono">{tg.host}</span>
          </span>
        ))}
        {r.state === "pending" && <button className="btn sm" onClick={() => nav(`/requests/${r.id}`, { state: backAfterApproval })}>{t("去批准")}</button>}
      </div>
      {open && (
        <div className="agent-compare">
          {targets.map((tg) => (
            <div key={tg.host} className="agent-col">
              <div className="row" style={{ gap: 6 }}><b className="mono">{tg.host}</b><span className="muted" style={{ fontSize: 12 }}>{t(stateText[tg.state] ?? tg.state)}</span></div>
              <TargetTail id={r.id} host={tg.host} fallback={tg.output ?? ""} />
            </div>
          ))}
        </div>
      )}
      {summing && <SummaryDialog r={r} onClose={() => setSumming(false)} />}
    </div>
  );
}

const stateText: Record<string, string> = { waiting: "排队中", running: "思考中", ok: "完成", failed: "失败", error: "出错", skipped: "跳过" };

function SummaryDialog({ r, onClose }: { r: Req; onClose: () => void }) {
  const t = useT();
  const nav = useNavigate();
  const [host, setHost] = useState(r.targets[0]?.host ?? "");
  const [agent, setAgent] = useState<AgentID>("claude");
  const [prompt, setPrompt] = useState(() => t("下面是同一个任务在几台主机上分别执行的结果，按主机分段。请对比各台的结论：哪些一致、哪些不一致、需要人注意什么，最后给出简短的建议。"));
  const [busy, setBusy] = useState(false);
  const submit = async () => {
    setBusy(true);
    try {
      const res = await api.agentSummary({ from: r.id, host, agent, prompt: prompt.trim() });
      const reqs = (res as { requests?: Req[] }).requests ?? [];
      await afterSubmit(nav, reqs.slice(0, 1), { watch: true });
    } catch (e) { fail(e); } finally { setBusy(false); }
  };
  return (
    <Modal title={t("汇总各台主机的结果")} onClose={onClose}
      footer={<><button className="btn" onClick={onClose}>{t("取消")}</button><button className="btn primary" disabled={busy || !prompt.trim() || !host} onClick={submit}><Sigma />{t("提交汇总")}</button></>}>
      <div className="col" style={{ gap: 14 }}>
        <div className="hint">{t("各台主机的输出会拼成一份材料，从标准输入交给选中的助手；这也是一个请求，批准后才运行。")}</div>
        <div className="form-grid">
          <div className="field">
            <label htmlFor="sum-host">{t("在哪台主机上汇总")}</label>
            <select id="sum-host" className="input" value={host} onChange={(e) => setHost(e.target.value)}>{r.targets.map((tg) => <option key={tg.host} value={tg.host}>{tg.host}</option>)}</select>
          </div>
          <div className="field">
            <label htmlFor="sum-agent">{t("用哪个助手")}</label>
            <select id="sum-agent" className="input" value={agent} onChange={(e) => setAgent(e.target.value as AgentID)}>{agents.filter((a) => a.summary).map((a) => <option key={a.id} value={a.id}>{a.title}</option>)}</select>
          </div>
        </div>
        <div className="field">
          <label htmlFor="sum-prompt">{t("要它做什么")}</label>
          <textarea id="sum-prompt" className="textarea" rows={4} maxLength={4000} value={prompt} onChange={(e) => setPrompt(e.target.value)} />
        </div>
      </div>
    </Modal>
  );
}

// ---------- 各主机的助手 ----------

export function AgentsPage() {
  const t = useT();
  const hosts = useStore((s) => s.hosts);
  const requests = useStore((s) => s.requests);
  const names = hosts.map((h) => h.name).join(",");
  const [installed, setInstalled] = useState<HostApps[] | null>(() => cached<HostApps[]>("apps:installed") ?? null);
  useEffect(() => {
    if (!names) return;
    let on = true;
    api.appsInstalledAll(names.split(",")).then((r) => { if (on) setInstalled(remember("apps:installed", r)); }).catch(() => {});
    return () => { on = false; };
  }, [names]);
  // 助手的官方图标跟着应用目录来（和“应用”页共用一份缓存）；取不到就显示字母。
  const [catalog, setCatalog] = useState<AppItem[] | null>(() => cached<AppItem[]>("apps:catalog") ?? null);
  useEffect(() => {
    if (catalog) return;
    let on = true;
    api.apps().then((r) => { if (on) setCatalog(remember("apps:catalog", r.apps)); }).catch(() => {});
    return () => { on = false; };
  }, [catalog]);
  const logos = useMemo(() => Object.fromEntries((catalog ?? []).filter((a) => a.logo).map((a) => [a.name, a.logo!])), [catalog]);
  // 不是从应用市场装的助手（自己用 npm 装的 Claude Code 之类）只能在主机上查命令才知道：
  // 打开这一页时查一遍在线的主机（只查命令、不测网络），十分钟内查过的不再查。
  const online = hosts.filter((h) => h.status.online).map((h) => h.name).join(",");
  const [toolsAt, setToolsAt] = useState(0);
  useEffect(() => {
    if (!online) return;
    let on = true;
    const queue = online.split(",").filter((n) => {
      const c = cached<HostTools>("tools:" + n);
      return !c || Date.now() - c.checkedAt > 10 * 60_000;
    });
    // 一次查三台，别一下子把所有主机都连一遍。
    Promise.all([0, 1, 2].map(async () => {
      for (let n = queue.shift(); n && on; n = queue.shift()) {
        const name = n;
        await api.hostTools(name).then((r) => { remember("tools:" + name, r); if (on) setToolsAt(Date.now()); }).catch(() => {});
      }
    }));
    return () => { on = false; };
  }, [online]);
  // 只跟着主机名单和“已安装”变：主机的指标每隔几秒推一次，不必每次都重算。
  const crews = useMemo(() => {
    const m: Record<string, HostCrew> = {};
    for (const name of names ? names.split(",") : []) {
      const inst = installed?.find((x) => x.host === name);
      // 刚查过的命令列表优先；没有就用“环境”页查过的结果。
      const tools = cached<HostTools>("tools:" + name)?.tools ?? cached<HostEnv>("env:" + name)?.tools;
      if (inst || tools) m[name] = crewOf(inst?.installed, tools);
    }
    return m;
  }, [names, installed, toolsAt]); // eslint-disable-line react-hooks/exhaustive-deps
  const tasks = requests.filter(isAgentReq).slice(0, 12);
  const [showAll, setShowAll] = useState(false);
  return (
    <Logos.Provider value={logos}>
      <div className="topbar"><h1>{t("Agent 协作")}</h1></div>
      <div className="content">
        <div className="page">
          <p className="lede">{t("把同一个任务交给多台主机上的 AI 编程助手，并排比较它们的结论，再让其中一个汇总。上面的协作图实时显示塔台在给哪台主机下发什么、哪个助手正在思考、助手经由哪台网关调用模型。")}</p>
          <CrewFlow crews={crews} />
          <TaskForm crews={crews} />
          <div className="card timeline">
            <div className="card-head"><h2>{t("最近的 Agent 任务")}</h2><span className="muted num">{tasks.length || ""}</span></div>
            {tasks.length === 0 ? <Empty icon={<Bot />} title={t("还没有 Agent 任务")}>{t("在上面派一个任务试试：先只读，看看各台主机上的助手怎么说。")}</Empty> : (
              <div className="card-body col" style={{ gap: 10 }}>
                {(showAll ? tasks : tasks.slice(0, 5)).map((r) => <TaskCard key={r.id} r={r} />)}
                {tasks.length > 5 && <button className="btn ghost sm" onClick={() => setShowAll((v) => !v)}>{showAll ? <><ChevronUp />{t("收起")}</> : <><ChevronDown />{t("显示全部 {n} 个", { n: tasks.length })}</>}</button>}
              </div>
            )}
          </div>
        </div>
      </div>
    </Logos.Provider>
  );
}
