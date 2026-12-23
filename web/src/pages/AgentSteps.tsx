// 助手这一次是怎么做的：思考、中途说的话、用过的工具。平时收成一行（“思考过程 · 用了 3 次工具”），点开才取、才显示；
// 正在运行时这一行写着它在做什么，点开能看到一步一步长出来。每个工具还能再点开，看参数和结果。
// 过程是助手在主机上产生的内容：一律按纯文本或 Markdown 渲染，不当网页显示。
import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { ChevronDown, Eye, FileText, Folder, Globe, Lightbulb, ListChecks, MessageSquareText, MessagesSquare, Pencil, Search, SquareTerminal, Users, Wrench, type LucideIcon } from "lucide-react";
import { api, type AgentRun, type AgentStep, type Target } from "../api";
import { useOutput } from "../store";
import { Markdown } from "../markdown";
import { useT } from "../i18n";
import { BotFace } from "./BotFace";

/** 这个请求是不是在运行助手（agent:claude 这样的来源标记）。 */
export const isAgentRun = (snippet?: string) => /^agent:(claude|codex|agy|openclaw|hermes)(\/[a-z0-9-]+)?$/.test(snippet ?? "");

const acts: Record<string, [LucideIcon, string]> = {
  run: [SquareTerminal, "运行命令"], read: [FileText, "读取文件"], list: [Folder, "查看目录"], edit: [Pencil, "修改文件"],
  search: [Search, "搜索内容"], web: [Globe, "上网查"], task: [Users, "交给子助手"], plan: [ListChecks, "列计划"], ask: [MessagesSquare, "问了 {name}"],
};

export const took = (ms: number) => { const s = Math.max(0, Math.round(ms / 1000)); return s < 60 ? s + "s" : Math.floor(s / 60) + "m " + String(s % 60).padStart(2, "0") + "s"; };
const quick = (ms: number) => (ms < 1000 ? ms + "ms" : ms < 10_000 ? (ms / 1000).toFixed(1) + "s" : took(ms));

/** 认不出类别的工具显示它自己的名字；MCP 的写成“服务 · 工具”。 */
const toolName = (s: AgentStep) => (s.tool ?? "").replace(/^mcp__(.+?)__/, "$1 · ");

// 看过的过程留着，来回点开不用再取。
const seen = new Map<string, AgentRun>();

/** 取一次运行的过程。live 时跟着输出更新，最快一秒多一次；不 live 时 want 了才取。 */
function useRun(request: string, host: string, live: boolean, want: boolean) {
  const id = request + "/" + host;
  const [run, setRun] = useState<AgentRun | null>(() => seen.get(id) ?? null);
  const [failed, setFailed] = useState(false);
  const size = useOutput(request, host)?.length ?? 0;
  const state = useRef({ busy: false, again: false, gone: false, live });
  state.current.live = live;
  const load = useCallback(async () => {
    const s = state.current;
    if (s.busy) { s.again = true; return; }
    s.busy = true;
    const final = !s.live;
    try {
      const r = await api.agentSteps(request, host);
      if (s.gone) return;
      setRun(r);
      setFailed(false);
      if (final) {
        if (seen.size > 40) seen.delete(seen.keys().next().value!);
        seen.set(id, r);
      }
    } catch { if (!s.gone) setFailed(true); }
    setTimeout(() => { s.busy = false; if (s.again && !s.gone) { s.again = false; load(); } }, s.live ? 1200 : 0);
  }, [request, host, id]);
  useEffect(() => { state.current.gone = false; return () => { state.current.gone = true; }; }, []);
  useEffect(() => { if (live) load(); }, [live, size, load]);
  useEffect(() => { if (!live && want && !seen.has(id)) load(); }, [live, want, id, load]);
  return { run, failed, retry: load };
}

export const Dots = () => <span className="think-dots" aria-hidden><i /><i /><i /></span>;

function Clock({ since }: { since?: string }) {
  const [, tick] = useState(0);
  useEffect(() => { const timer = setInterval(() => tick((n) => n + 1), 1000); return () => clearInterval(timer); }, []);
  return since ? <span className="mono steps-clock">{took(Date.now() - Date.parse(since))}</span> : null;
}

/** 一行摘要和点开后的过程。think、tools 是会话里记下的；不给就从过程里数。asked 是找过哪些队友（名字）；face 是运行时放在最前面的头像。 */
export function AgentSteps({ request, host, live = false, since, think, tools, asked, eager = false, face }: { request: string; host: string; live?: boolean; since?: string; think?: boolean; tools?: number; asked?: string[]; eager?: boolean; face?: ReactNode }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const { run, failed, retry } = useRun(request, host, live, open || eager);
  const has = live || eager ? !!run?.steps.length : !!think || !!tools;
  const last = run?.steps.at(-1);
  const now = live && last?.kind === "tool" && last.state === "running" ? last : undefined;
  const n = tools ?? run?.tools ?? 0;
  // 找队友也是一次工具，单独写出来，不重复数。
  const mates = asked ?? [...new Set((run?.steps ?? []).flatMap((s) => (s.act === "ask" ? [s.who ?? s.tool ?? ""] : [])))];
  const used = n - (run?.steps.filter((s) => s.act === "ask").length ?? mates.length);
  const label = [(think ?? run?.think) && t("思考过程"), mates.length > 0 && t("问了 {name}", { name: mates.join(t("、")) }), used > 0 && t("用了 {n} 次工具", { n: used })].filter(Boolean).join(" · ") || t("过程");
  if (!has && !live) return null;
  const Icon = mates.length ? MessagesSquare : (think ?? run?.think) ? Lightbulb : Wrench;
  const line = live
    ? <>{face ?? <Dots />}<span className="steps-now">{now?.act === "ask" ? t("正在问 {name}", { name: now.who ?? now.tool ?? "" }) : now ? <>{now.act ? t(acts[now.act][1]) : toolName(now)}{now.title && <span className="mono">{now.title.split("\n")[0]}</span>}</> : t("正在思考")}</span><Clock since={since} /></>
    : <><Icon size={14} /><span>{label}</span></>;
  return (
    <div className={"steps-box" + (open && has ? " open" : "")}>
      {has
        ? <button type="button" className={"steps-line" + (live ? " live" : "")} aria-expanded={open} onClick={() => setOpen(!open)}>{line}<ChevronDown size={14} className="steps-chev" /></button>
        : <span className="steps-line live">{line}</span>}
      {open && has && (run
        ? <Timeline run={run} />
        : failed
          ? <div className="steps-note">{t("没有取到过程。")}<button type="button" className="btn ghost sm" onClick={retry}>{t("重试")}</button></div>
          : <div className="steps-note"><Dots /></div>)}
    </div>
  );
}

function Timeline({ run }: { run: AgentRun }) {
  const t = useT();
  const bare = run.steps.every((s) => s.kind === "tool" && !s.title && !s.args && !s.output && !s.state);
  return (
    <ol className="steps">
      {run.steps.map((s, i) => <Step key={i} s={s} />)}
      {bare && <li className="steps-tip">{t("这种助手只说用过哪些工具，不给更细的过程。")}</li>}
      {run.cut && <li className="steps-tip">{t("过程太长，中间省略了一部分。")}</li>}
    </ol>
  );
}

function Step({ s }: { s: AgentStep }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  if (s.kind !== "tool") {
    const Icon = s.kind === "think" ? Lightbulb : MessageSquareText;
    return (
      <li className={"step " + s.kind}>
        <span className="step-icon" title={s.kind === "think" ? t("思考") : undefined}><Icon /></span>
        <Markdown showTags text={s.text ?? ""} className="pv-markdown step-text" loading={<div className="step-text plain">{s.text}</div>} />
      </li>
    );
  }
  if (s.act === "ask") return <Asked s={s} />;
  const [Icon, name] = acts[s.act ?? ""] ?? [Wrench, ""];
  const more = !!(s.args || s.output || (s.title && (s.title.length > 90 || s.title.includes("\n"))));
  const head = (
    <>
      <span className="step-name">{name ? t(name) : toolName(s)}</span>
      {s.title && <span className="mono step-title">{s.title}</span>}
      {s.state === "failed" && <span className="step-bad">{t("没有成功")}</span>}
      {s.state === "running" && <Dots />}
      {!!s.ms && <span className="mono step-ms">{quick(s.ms)}</span>}
      {more && <ChevronDown size={13} className="steps-chev" />}
    </>
  );
  return (
    <li className={"step tool" + (s.state === "failed" ? " bad" : "")}>
      <span className="step-icon"><Icon /></span>
      <div className="step-tool">
        {more ? <button type="button" className="step-head" aria-expanded={open} onClick={() => setOpen(!open)}>{head}</button> : <div className="step-head">{head}</div>}
        {open && (
          <div className="step-more">
            {s.args && <><span className="step-cap">{t("参数")}</span><pre tabIndex={0}>{s.args}</pre></>}
            {s.output && <><span className="step-cap">{t("结果")}</span><pre tabIndex={0}>{s.output}</pre></>}
          </div>
        )}
      </div>
    </li>
  );
}

/** 去问了队友：写出问了谁、问的什么，它的回答点开看。 */
function Asked({ s }: { s: AgentStep }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const head = <><span className="step-name">{t(s.state === "running" ? "正在问 {name}" : "问了 {name}", { name: s.who ?? s.tool ?? "" })}</span>{s.state === "failed" && <span className="step-bad">{t("没有成功")}</span>}{s.state === "running" && <Dots />}{!!s.ms && <span className="mono step-ms">{quick(s.ms)}</span>}{s.output && <ChevronDown size={13} className="steps-chev" />}</>;
  return (
    <li className={"step ask" + (s.state === "failed" ? " bad" : "")}>
      <span className="step-icon"><BotFace face={s.face} size={22} live={s.state === "running"} mood="busy" /></span>
      <div className="step-tool">
        {s.output ? <button type="button" className="step-head" aria-expanded={open} onClick={() => setOpen(!open)}>{head}</button> : <div className="step-head">{head}</div>}
        {s.title && <p className="step-said">{s.title}</p>}
        {open && s.output && <Markdown showTags text={s.output} className="pv-markdown step-text step-answer" loading={<div className="step-text plain">{s.output}</div>} />}
      </div>
    </li>
  );
}

/** 请求页上显示助手任务的结果：过程收成一行，下面是回复；原始输出另外点开看。 */
export function AgentOutput({ request, target, raw }: { request: string; target: Target; raw: React.ReactNode }) {
  const t = useT();
  const live = target.state === "running";
  const { run } = useRun(request, target.host, live, true);
  const [show, setShow] = useState(false);
  return (
    <div className="agent-out">
      <AgentSteps request={request} host={target.host} live={live} since={target.startedAt} eager />
      {!live && run?.answer && <Markdown showTags text={run.answer} className="pv-markdown chat-md" loading={<div className="chat-plain">{run.answer}</div>} />}
      <button type="button" className="btn ghost sm agent-raw" aria-expanded={show} onClick={() => setShow(!show)}><Eye />{show ? t("收起原始输出") : t("看原始输出")}</button>
      {show && raw}
    </div>
  );
}
