// 会话里选模型和思考强度：输入框下面的一个小按钮，点开是一张小面板。选的只对这个会话里接下来的消息生效，
// 不改助手自己的设置；不选就跟随它自己的设置。上次给这种助手选的会记在这个浏览器里，下次新会话直接带上。
//
// 能选什么由助手自己说了算：第一次打开时去它那里读一次（一条普通的只读请求，照常审批和审计），之后用记下来的，
// 隔半天、改过配置、登录有变化时再读。清单里没有的模型和档位选不了；以前选过、现在不支持的自动退回跟随它的设置。
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { Link, useNavigate } from "react-router-dom";
import { Brain, Check, ChevronDown, LoaderCircle, RefreshCw, TriangleAlert } from "lucide-react";
import { api, type AgentCaps, type AgentModels, type ChatPeer, type ChatTune } from "../api";
import { cached, remember } from "../cache";
import { t as tr, ts, useT } from "../i18n";
import { afterSubmit, autoL1 } from "../quick";
import { fail, useStore } from "../store";
import { ago } from "../ui";
import { title } from "./AgentCrew";

export const effortName: Record<string, string> = {
  none: "不思考", minimal: "极低@@思考", low: "低@@思考", medium: "中@@思考", high: "高@@思考", xhigh: "很高@@思考", max: "最高@@思考", ultra: "极致@@思考",
};
const order = Object.keys(effortName);

const KEY = "hostower.chat.tune";
const readAll = (): Record<string, ChatTune> => { try { return JSON.parse(localStorage.getItem(KEY) || "{}") ?? {}; } catch { return {}; } };
export const recallTune = (kinds: string): ChatTune => readAll()[kinds] ?? {};
export function rememberTune(kinds: string, v: ChatTune) {
  const all = readAll();
  if (v.model || v.effort) all[kinds] = v; else delete all[kinds];
  try { localStorage.setItem(KEY, JSON.stringify(all)); } catch { /* 存不下就算了 */ }
}

// 模型名和字符范围跟服务端一致（apps.ValidModel）。
const validModel = (m: string) => /^[A-Za-z0-9._:/@~[\]][A-Za-z0-9._:/@~[\]-]{0,119}$/.test(m);

const STALE = 12 * 3600_000;
const both = (a: string[], b: string[]) => a.filter((x) => b.includes(x));
type Model = AgentCaps["providers"][number]["models"][number];

/** 几个同种助手一起问时，只留每一个都有的供应商、模型和档位。 */
function merge(list: AgentCaps[]): AgentCaps | null {
  return list.reduce<AgentCaps | null>((acc, c) => acc === null ? c : {
    ...acc,
    open: acc.open && c.open, login: acc.login === "out" || c.login === "out" ? "out" : acc.login, account: acc.account === c.account ? acc.account : undefined,
    model: acc.model === c.model ? acc.model : undefined, follow: both(acc.follow, c.follow),
    providers: acc.providers.flatMap((p) => {
      const o = c.providers.find((x) => x.id === p.id);
      if (!o) return [];
      return [{ ...p, expired: p.expired || o.expired, models: p.models.flatMap((m) => {
        const n = o.models.find((x) => x.id === m.id);
        return n ? [{ ...m, efforts: m.efforts && n.efforts && both(m.efforts, n.efforts) }] : [];
      }) }];
    }),
  }, null);
}

const find = (caps: AgentCaps | null, v: ChatTune) => caps?.providers.find((p) => !p.expired && (!v.provider || p.id === v.provider) && p.models.some((m) => m.id === v.model))?.models.find((m) => m.id === v.model);

/** 一个模型能调到哪里，写在它那一行的右边。 */
function range(m: Model): string {
  const lv = (m.efforts ?? []).filter((e) => e !== "none");
  if (m.efforts === null) return "";
  if (!lv.length) return tr(m.efforts.length ? "只能开关思考" : "不能调思考");
  const [a, b] = [tr(effortName[lv[0]]), tr(effortName[lv.at(-1)!])];
  return lv.length === 1 ? a : a + " – " + b;
}

export function TunePicker({ who, value, onChange }: { who: ChatPeer[]; value: ChatTune; onChange: (v: ChatTune) => void }) {
  const t = useT();
  const nav = useNavigate();
  const requests = useStore((s) => s.requests);
  const paused = useStore((s) => s.paused);
  const kinds = [...new Set(who.map((w) => w.kind))];
  const kind = kinds.length === 1 ? kinds[0] : "";
  const keyOf = (p: ChatPeer) => [p.host, p.kind, p.container ?? ""].join("|");
  const sig = who.map(keyOf).join();
  const [infos, setInfos] = useState<Record<string, AgentModels>>({});
  const [open, setOpen] = useState(false);
  const [asking, setAsking] = useState(false);
  const [q, setQ] = useState("");
  const btn = useRef<HTMLButtonElement>(null);
  const pop = useRef<HTMLDivElement>(null);
  const peers = useMemo<ChatPeer[]>(() => who.map((w) => ({ host: w.host, kind: w.kind, container: w.container || undefined })), [sig]); // eslint-disable-line react-hooks/exhaustive-deps

  const load = useCallback(async (p: ChatPeer) => {
    const k = keyOf(p);
    const r = remember("agents:models:" + k, await api.agentModels(p));
    setInfos((m) => ({ ...m, [k]: r }));
    return r;
  }, []);
  useEffect(() => {
    setInfos(Object.fromEntries(peers.flatMap((p) => { const hit = cached<AgentModels>("agents:models:" + keyOf(p)); return hit ? [[keyOf(p), hit]] : []; })));
    peers.forEach((p) => load(p).catch(() => {}));
  }, [peers, load]);

  // 去读一次：提交请求，读完（请求结束）再取清单。
  const read = useCallback(async (list: ChatPeer[]) => {
    if (!list.length) return;
    setAsking(true);
    try {
      const { requests: got } = await api.readAgentModels(list);
      await Promise.all(list.map(load));
      await afterSubmit(nav, got, { stay: true });
    } catch (e) { fail(e); } finally { setAsking(false); }
  }, [load, nav]);
  const now = peers.map((p) => infos[keyOf(p)]);
  const waiting = [...new Set(now.flatMap((i) => (i?.request ? [i.request] : [])))];
  const beat = waiting.map((id) => requests.find((r) => r.id === id)?.state ?? "").join();
  useEffect(() => {
    if (!waiting.length) return;
    const again = () => peers.forEach((p) => { if (cached<AgentModels>("agents:models:" + keyOf(p))?.request) load(p).catch(() => {}); });
    again();
    const timer = setInterval(again, 4000);
    return () => clearInterval(timer);
  }, [waiting.join(), beat, peers, load]); // eslint-disable-line react-hooks/exhaustive-deps

  // 打开时，没读过的、过了半天的、上次看到没登录或登录过期的，先去读。关了“提交后直接执行”的由人点一下再读。
  const show = async () => {
    setOpen(true);
    if (!autoL1() || paused) return;
    const got = await Promise.all(peers.map((p) => load(p).catch(() => null)));
    read(peers.filter((_, i) => {
      const r = got[i];
      if (!r || r.request || (r.error && !r.caps)) return false;
      const age = r.at ? Date.now() - Date.parse(r.at) : Infinity;
      return !r.caps || age > STALE || (age > 60_000 && (r.caps.login === "out" || r.caps.providers.some((p) => p.expired)));
    }));
  };

  const all = now.length > 0 && now.every((i) => i?.caps);
  const caps = useMemo(() => all && kind ? merge(now.map((i) => i!.caps!)) : null, [all, kind, infos, sig]); // eslint-disable-line react-hooks/exhaustive-deps
  const chosen = find(caps, value);
  // 思考强度：选了模型按那个模型的；没选按它自己设置的模型；还没读到清单时，只能给这种助手认的全部档位。
  const cli = now.reduce<string[] | null>((acc, i) => { const e = i?.caps ? i.caps.follow : i?.efforts ?? []; return acc ? both(acc, e) : e; }, null) ?? [];
  const levels: string[] | null = value.model ? (chosen ? chosen.efforts : now[0]?.efforts ?? []) : caps ? caps.follow : cli;

  // 以前选过、这个助手现在不支持的：退回跟随它的设置。
  useEffect(() => {
    if (!all) return;
    if (value.model && kind && !chosen && !caps?.open) onChange({ effort: caps?.follow.includes(value.effort ?? "") ? value.effort : undefined });
    else if (value.effort && !(levels ?? []).includes(value.effort)) onChange({ ...value, effort: undefined });
  }, [all, caps, value]); // eslint-disable-line react-hooks/exhaustive-deps

  const place = () => {
    const b = btn.current?.getBoundingClientRect(), el = pop.current;
    if (!b || !el) return;
    const vw = document.documentElement.clientWidth, w = vw < 480 ? vw - 20 : 380;
    el.style.width = w + "px";
    el.style.left = Math.max(10, Math.min(b.left, vw - w - 10)) + "px";
    el.style.bottom = window.innerHeight - b.top + 8 + "px";
    el.style.maxHeight = Math.max(180, b.top - 20) + "px";
  };
  useLayoutEffect(() => { if (open) place(); });
  useEffect(() => {
    if (!open) return;
    const close = () => { setOpen(false); setQ(""); };
    const down = (e: PointerEvent) => { const x = e.target as Element; if (!btn.current?.contains(x) && !pop.current?.contains(x) && !x.closest?.(".overlay")) close(); };
    const key = (e: KeyboardEvent) => { if (e.key === "Escape" && !document.querySelector(".overlay")) { e.stopPropagation(); close(); btn.current?.focus(); } };
    const move = () => requestAnimationFrame(place);
    window.addEventListener("pointerdown", down);
    window.addEventListener("keydown", key, true);
    window.addEventListener("resize", move);
    window.visualViewport?.addEventListener("resize", move);
    return () => {
      window.removeEventListener("pointerdown", down); window.removeEventListener("keydown", key, true);
      window.removeEventListener("resize", move); window.visualViewport?.removeEventListener("resize", move);
    };
  }, [open]);

  if (!kinds.length) return null;
  const typed = q.trim();
  const hit = (m: Model) => !typed || (m.id + " " + (m.name ?? "")).toLowerCase().includes(typed.toLowerCase());
  const groups = (caps?.providers ?? []).map((p) => ({ ...p, models: p.expired ? [] : p.models.filter(hit) })).filter((p) => p.models.length || (p.expired && !typed));
  const count = groups.reduce((n, p) => n + p.models.length, 0);
  const pick = (model?: string, provider?: string, efforts?: string[] | null) => {
    onChange({ model, provider: (kind === "hermes" && provider) || undefined, effort: value.effort && (!efforts || efforts.includes(value.effort)) ? value.effort : undefined });
    setQ("");
  };
  // OpenClaw 的模型名带着供应商，已经写在分组上了，行里不重复。
  const short = (id: string, provider: string) => (kind === "openclaw" && id.startsWith(provider + "/") ? id.slice(provider.length + 1) : id);
  const label = [value.model, value.effort && t("思考：{level}", { level: t(effortName[value.effort] ?? value.effort) })].filter(Boolean).join(" · ");
  const row = (key: string, on: boolean, name: string, mono: boolean, side: string, act: () => void, tip?: string) => (
    <button key={key} type="button" role="option" aria-selected={on} className={"tune-row" + (on ? " on" : "")} title={tip} onClick={act}>
      <span className={mono ? "mono" : ""}>{name}</span>{side && <i>{side}</i>}<Check size={14} className="tune-tick" />
    </button>
  );
  const busy = asking || waiting.length > 0;
  const pending = !asking && now.some((i) => !!i?.request && (requests.find((r) => r.id === i.request)?.state ?? i.state) === "pending");
  const error = now.find((i) => i?.error)?.error;
  const at = now.map((i) => i?.at).filter(Boolean).sort()[0];
  const name = kind ? title(kind) : "";
  const canType = !all || !!caps?.open; // 清单不是助手自己报的时，模型名可以直接输入
  const total = caps?.providers.reduce((n, p) => n + p.models.length, 0) ?? 0;
  const search = !!kind && (canType || total > 8);
  const first = who[0];
  return (
    <>
      <button ref={btn} type="button" className={"chat-tune" + (label ? " set" : "") + (open ? " open" : "")} aria-haspopup="dialog" aria-expanded={open} title={t("模型和思考强度")} onClick={() => (open ? setOpen(false) : show())}>
        <Brain size={13} /><span>{label || t("默认模型")}</span><ChevronDown size={12} />
      </button>
      {open && createPortal(
        <div ref={pop} className="tune-pop" role="dialog" aria-label={t("模型和思考强度")}>
          <div className="tune-sec tune-models">
            <div className="tune-head">
              <span className="tune-title">{t("模型")}</span>
              <span className="tune-at">{busy ? t("正在读取…") : at ? t("{ago}读取", { ago: ago(at) }) : ""}</span>
              <button type="button" className="btn ghost icon sm" disabled={busy} onClick={() => read(peers)} title={t("重新读取可用的模型")} aria-label={t("重新读取可用的模型")}>{busy ? <LoaderCircle className="spin" /> : <RefreshCw />}</button>
            </div>
            {error && !busy && <div className="tune-note bad"><TriangleAlert size={14} /><span>{t("没读到能用的模型：")}{ts(error)}</span></div>}
            {!all && !busy && !error && <div className="tune-note"><span>{t("还没读过这个助手能用哪些模型。读取是一条只读的查询，照常审批。")}</span><button type="button" className="btn sm" onClick={() => read(peers)}>{t("读取@@模型")}</button></div>}
            {pending && <div className="tune-note"><span>{t("读取的请求在等批准。")}</span><Link to={"/requests/" + waiting[0]}>{t("去批准")}</Link></div>}
            {!all && busy && !pending && <div className="tune-note"><span>{t("正在问助手能用哪些模型，一般几秒钟。")}</span></div>}
            {caps?.login === "out" && <div className="tune-note bad"><TriangleAlert size={14} /><span>{t("{agent} 还没登录，也没填 API Key。登录好再重新读取。", { agent: name })} <Link to={"/apps?tab=installed&host=" + encodeURIComponent(first.host)}>{t("去配置")}</Link></span></div>}
            {!kind && <span className="tune-hint">{t("几种助手一起问时，各用各的模型。")}</span>}
            {search && (
              <input className="input mono" value={q} onChange={(e) => setQ(e.target.value)} placeholder={canType ? t("搜索，或直接输入模型名") : t("搜索模型")} aria-label={t("模型")} spellCheck={false} autoComplete="off"
                onKeyDown={(e) => {
                  if (e.key !== "Enter") return;
                  e.preventDefault();
                  const only = count === 1 ? groups.find((g) => g.models.length)! : null;
                  if (only) pick(only.models[0].id, only.id, only.models[0].efforts); else if (canType && validModel(typed)) pick(typed);
                }} />
            )}
            {kind && (
              <div className={"tune-list" + (total > 8 ? " fixed" : "")} role="listbox" aria-label={t("模型")}>
                {!typed && row("", !value.model, caps?.model ? t("跟随助手的设置（{model}）", { model: short(caps.model, caps.provider ?? "") }) : t("跟随助手的设置"), false, "", () => pick(undefined, undefined, caps?.follow))}
                {value.model && !typed && !chosen && row("=" + value.model, true, value.model, true, "", () => {})}
                {groups.map((p) => (
                  <div key={p.id} className="tune-group" role="group" aria-label={p.name}>
                    <div className="tune-from">
                      <b>{ts(p.name)}</b>
                      {p.expired ? <span className="warn"><i />{t("登录过期")}</span>
                        : p.auth ? <span><i />{p.auth === "key" ? "API Key" : p.auth === "own" ? t("自己加的接口") : t("订阅登录")}</span>
                        : caps?.login === "in" && <span><i />{caps.account ? t("已登录 · {how}", { how: caps.account }) : t("已登录@@供应商")}</span>}
                    </div>
                    {p.expired && <span className="tune-hint">{t("重新登录这一家以后才能用它的模型。")}</span>}
                    {p.models.map((m) => row(p.id + "/" + m.id, value.model === m.id && (!value.provider || value.provider === p.id), short(m.id, p.id), true, range(m), () => pick(m.id, p.id, m.efforts), m.name))}
                  </div>
                ))}
                {typed && canType && validModel(typed) && !find(caps, { model: typed }) && row("+" + typed, false, t("用“{model}”", { model: typed }), false, "", () => pick(typed))}
                {typed && !count && !canType && <span className="tune-hint">{t("没有这个模型。")}</span>}
              </div>
            )}
            {caps?.open && <span className="tune-hint">{kind === "claude" && caps.provider === "anthropic" ? t("Claude Code 报不出清单，这里列的是 Anthropic 现在提供的；你的订阅不包含的，发送后它会报错。") : t("{agent} 报不出清单，这里按 {provider} 公开的目录列，以供应商的文档为准。", { agent: name, provider: ts(caps.providers[0]?.name ?? "") })}</span>}
          </div>
          {(caps?.login !== "out" || !!levels?.length) && <div className="tune-sec">
            <div className="tune-head"><span className="tune-title">{t("思考强度")}</span>{value.model && <span className="tune-at mono">{value.model}</span>}</div>
            {levels === null ? <span className="tune-hint">{t("助手没报出这个模型支持哪几档，跟随它自己的设置。")}</span>
              : levels.length === 0 ? <span className="tune-hint">{t(value.model ? "这个模型不能调思考强度。" : "它现在用的模型不能调思考强度。")}</span>
              : <div className="tune-levels" role="radiogroup" aria-label={t("思考强度")}>
                {["", ...order.filter((e) => levels.includes(e))].map((e) => (
                  <button key={e} type="button" role="radio" aria-checked={(value.effort ?? "") === e} className={(value.effort ?? "") === e ? "on" : ""} onClick={() => onChange({ ...value, effort: e || undefined })}>
                    {e ? t(effortName[e]) : t("默认@@思考")}
                  </button>
                ))}
              </div>}
            {kind && !all && !!error && levels !== null && levels.length > 0 && <span className="tune-hint">{t("没读到清单，选了这个模型不支持的档位，发送后会报错。")}</span>}
          </div>}
        </div>,
        document.body,
      )}
    </>
  );
}
