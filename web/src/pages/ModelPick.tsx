// 助手能用哪些模型：读清单（useCaps）、读的过程里的提示（CapsHead、CapsNotes）和分组列出来给人选（ModelList）。
// 会话里选模型（ChatTune）和设备用模型（Fallback）共用。
//
// 能选什么由助手自己说了算：第一次打开时去它那里读一次（一条普通的只读请求，照常审批和审计），之后用记下来的，
// 隔半天、改过配置、登录有变化时再读。
import { useCallback, useEffect, useMemo, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { Check, LoaderCircle, RefreshCw, Search, TriangleAlert } from "lucide-react";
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

// 模型名和字符范围跟服务端一致（apps.ValidModel）。
const validModel = (m: string) => /^[A-Za-z0-9._:/@~[\]][A-Za-z0-9._:/@~[\]-]{0,119}$/.test(m);

const STALE = 12 * 3600_000;
export const both = (a: string[], b: string[]) => a.filter((x) => b.includes(x));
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

export const findModel = (caps: AgentCaps | null, v: ChatTune) => caps?.providers.find((p) => !p.expired && (!v.provider || p.id === v.provider) && p.models.some((m) => m.id === v.model))?.models.find((m) => m.id === v.model);

/** 一个模型能调到哪里，写在它那一行的右边。 */
function range(m: Model): string {
  const lv = (m.efforts ?? []).filter((e) => e !== "none");
  if (m.efforts === null) return "";
  if (!lv.length) return tr(m.efforts.length ? "只能开关思考" : "不能调思考");
  const [a, b] = [tr(effortName[lv[0]]), tr(effortName[lv.at(-1)!])];
  return lv.length === 1 ? a : a + " – " + b;
}

export type CapsState = ReturnType<typeof useCaps>;

/** 没读过的、过了半天的、上次看到没登录或登录过期的，要去助手那里读。 */
function stale(r: AgentModels | null): boolean {
  if (!r || r.request || (r.error && !r.caps)) return false;
  const age = r.at ? Date.now() - Date.parse(r.at) : Infinity;
  return !r.caps || age > STALE || (age > 60_000 && (r.caps.login === "out" || r.caps.providers.some((p) => p.expired)));
}

/** 几个助手能用的模型：先用记下来的，再去服务端取最新的一份；正在读的读完了自动更新。
 * auto：一打开就要用（备用模型那一栏），取完接着看要不要去读；不给就等 refresh。 */
export function useCaps(who: ChatPeer[], auto = false) {
  const nav = useNavigate();
  const requests = useStore((s) => s.requests);
  const paused = useStore((s) => s.paused);
  const kinds = [...new Set(who.map((w) => w.kind))];
  const kind = kinds.length === 1 ? kinds[0] : "";
  const keyOf = (p: ChatPeer) => [p.host, p.kind, p.container ?? "", p.profile ?? ""].join("|");
  const sig = who.map(keyOf).join();
  const [infos, setInfos] = useState<Record<string, AgentModels>>({});
  const [got, setGot] = useState(""); // 这一次打开已经问过服务端的是哪几个
  const [asking, setAsking] = useState(false);
  const peers = useMemo<ChatPeer[]>(() => who.map((w) => ({ host: w.host, kind: w.kind, container: w.container || undefined, profile: w.profile || undefined })), [sig]); // eslint-disable-line react-hooks/exhaustive-deps

  const load = useCallback(async (p: ChatPeer) => {
    const k = keyOf(p);
    const r = remember("agents:models:" + k, await api.agentModels(p));
    setInfos((m) => ({ ...m, [k]: r }));
    return r;
  }, []);
  // 去读一次：提交请求，读完（请求结束）再取清单。
  const ask = useCallback(async (list: ChatPeer[]) => {
    if (!list.length) return;
    setAsking(true);
    try {
      const { requests: got } = await api.readAgentModels(list);
      await Promise.all(list.map(load));
      await afterSubmit(nav, got, { stay: true });
    } catch (e) { fail(e); } finally { setAsking(false); }
  }, [load, nav]);
  // 关了“提交后直接执行”的由人点一下再读。
  const askStale = (list: (AgentModels | null)[]) => { if (autoL1() && !paused) ask(peers.filter((_, i) => stale(list[i]))); };
  const fetchAll = () => Promise.all(peers.map((p) => load(p).catch(() => null)));
  useEffect(() => {
    let on = true;
    setInfos(Object.fromEntries(peers.flatMap((p) => { const hit = cached<AgentModels>("agents:models:" + keyOf(p)); return hit ? [[keyOf(p), hit]] : []; })));
    // 取完和“接着去读”在同一拍里定下来，页面不会先画一套再改掉。
    fetchAll().then((list) => { if (on) { setGot(sig); if (auto) askStale(list); } });
    return () => { on = false; };
  }, [peers, load, auto]); // eslint-disable-line react-hooks/exhaustive-deps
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

  const refresh = async () => askStale(await fetchAll());

  const all = now.length > 0 && now.every((i) => i?.caps);
  const caps = useMemo(() => all && kind ? merge(now.map((i) => i!.caps!)) : null, [all, kind, infos, sig]); // eslint-disable-line react-hooks/exhaustive-deps
  return {
    kind, now, all, caps, refresh, waiting, host: who[0]?.host ?? "",
    /** 已经问过服务端，要不要接着去读也定了（要读的话 busy 为真）。 */
    settled: got === sig,
    read: () => ask(peers),
    busy: asking || waiting.length > 0,
    pending: !asking && now.some((i) => !!i?.request && (requests.find((r) => r.id === i.request)?.state ?? i.state) === "pending"),
    error: now.find((i) => i?.error)?.error,
    at: now.map((i) => i?.at).filter(Boolean).sort()[0],
  };
}

/** 面板最上面一行：标题、什么时候读的、重新读取。 */
export function CapsHead({ s, title }: { s: CapsState; title: string }) {
  const t = useT();
  return (
    <div className="tune-head">
      <span className="tune-title">{title}</span>
      <span className="tune-at">{s.busy ? t("正在读取…") : s.at ? t("{ago}读取", { ago: ago(s.at) }) : ""}</span>
      <button type="button" className="btn ghost icon sm" disabled={s.busy} onClick={s.read} title={t("重新读取可用的模型")} aria-label={t("重新读取可用的模型")}>{s.busy ? <LoaderCircle className="spin" /> : <RefreshCw />}</button>
    </div>
  );
}

export function ReadAgain({ s }: { s: CapsState }) {
  const t = useT();
  return <button type="button" className="btn sm" disabled={s.busy} onClick={s.read}>{t("重新读取")}</button>;
}

/** 没读过、正在读、等批准、没读到、没登录时的说明；都正常时什么也没有。上面没有 CapsHead 的地方给 again，出错时带“重新读取”。 */
export function CapsNotes({ s, again }: { s: CapsState; again?: boolean }) {
  const t = useT();
  return (
    <>
      {s.error && !s.busy && <div className="tune-note bad"><TriangleAlert size={14} /><span>{t("没读到能用的模型：")}{ts(s.error)}</span>{again && <ReadAgain s={s} />}</div>}
      {!s.all && !s.busy && !s.error && <div className="tune-note"><span>{t("还没读过这个助手能用哪些模型。读取是一条只读的查询，照常审批。")}</span><button type="button" className="btn sm" onClick={s.read}>{t("读取@@模型")}</button></div>}
      {s.pending && <div className="tune-note"><span>{t("读取的请求在等批准。")}</span><Link to={"/requests/" + s.waiting[0]}>{t("去批准")}</Link></div>}
      {!s.all && s.busy && !s.pending && <div className="tune-note"><span>{t("正在问助手能用哪些模型，一般几秒钟。")}</span></div>}
      {s.caps?.login === "out" && <div className="tune-note bad"><TriangleAlert size={14} /><span>{t("{agent} 还没登录，也没填 API Key。登录好再重新读取。", { agent: s.kind ? title(s.kind) : "" })} <Link to={"/apps?tab=installed&host=" + encodeURIComponent(s.host)}>{t("去配置")}</Link></span>{again && <ReadAgain s={s} />}</div>}
    </>
  );
}

/** 搜索框和按供应商分组的模型。follow 是最上面“跟随助手的设置”那一行，不给就没有；taken 返回一行不能选的原因。 */
export function ModelList({ s, value = {}, follow, taken, onPick }: {
  s: CapsState; value?: ChatTune; follow?: () => void; taken?: (model: string, provider: string) => string | undefined; onPick: (model: string, provider?: string, efforts?: string[] | null) => void;
}) {
  const t = useT();
  const [q, setQ] = useState("");
  const { caps, kind } = s;
  const typed = q.trim();
  const hit = (m: Model) => !typed || (m.id + " " + (m.name ?? "")).toLowerCase().includes(typed.toLowerCase());
  const groups = (caps?.providers ?? []).map((p) => ({ ...p, models: p.expired ? [] : p.models.filter(hit) })).filter((p) => p.models.length || (p.expired && !typed));
  const count = groups.reduce((n, p) => n + p.models.length, 0);
  const total = caps?.providers.reduce((n, p) => n + p.models.length, 0) ?? 0;
  const canType = !s.all || !!caps?.open; // 清单不是助手自己报的时，模型名可以直接输入
  const pick = (model: string, provider?: string, efforts?: string[] | null) => { if (taken?.(model, provider ?? "")) return; onPick(model, provider, efforts); setQ(""); };
  // OpenClaw 的模型名带着供应商，已经写在分组上了，行里不重复。
  const short = (id: string, provider: string) => (kind === "openclaw" && id.startsWith(provider + "/") ? id.slice(provider.length + 1) : id);
  const row = (key: string, on: boolean, name: string, mono: boolean, side: string, act: () => void, tip?: string, off?: boolean) => (
    <button key={key} type="button" role="option" aria-selected={on} disabled={off} className={"tune-row" + (on ? " on" : "")} title={tip} onClick={act}>
      <Check size={14} className="tune-tick" /><span className={mono ? "id" : ""}>{name}</span>{side && <i>{side}</i>}
    </button>
  );
  if (!kind) return null;
  return (
    <>
      {(canType || total > 8) && (
        <label className="tune-find"><Search size={14} /><input value={q} onChange={(e) => setQ(e.target.value)} placeholder={canType ? t("搜索，或直接输入模型名") : t("搜索模型")} aria-label={t("模型")} spellCheck={false} autoComplete="off"
          onKeyDown={(e) => {
            if (e.key !== "Enter") return;
            e.preventDefault();
            const only = count === 1 ? groups.find((g) => g.models.length)! : null;
            if (only) pick(only.models[0].id, only.id, only.models[0].efforts); else if (canType && validModel(typed)) pick(typed);
          }} /></label>
      )}
      <div className={"tune-list" + (total > 8 ? " fixed" : "")} role="listbox" aria-label={t("模型")}>
        {follow && !typed && row("", !value.model, t("跟随助手的设置"), false, caps?.model ? short(caps.model, caps.provider ?? "") : "", follow)}
        {value.model && !typed && !findModel(caps, value) && row("=" + value.model, true, value.model, true, "", () => {})}
        {groups.map((p) => (
          <div key={p.id} className="tune-group" role="group" aria-label={p.name}>
            <div className="tune-from">
              <b>{ts(p.name)}</b>
              {p.expired ? <span className="warn">{t("登录过期")}</span>
                : p.auth ? <span>{p.auth === "key" ? "API Key" : p.auth === "own" ? t("自己加的接口") : p.auth === "free" ? t("不用登录的试用") : t("订阅登录")}</span>
                : caps?.login === "in" && <span>{caps.account ? t("已登录 · {how}", { how: caps.account }) : t("已登录@@供应商")}</span>}
            </div>
            {p.expired && <span className="tune-hint">{t("重新登录这一家以后才能用它的模型。")}</span>}
            {p.models.map((m) => {
              const off = taken?.(m.id, p.id);
              return row(p.id + "/" + m.id, value.model === m.id && (!value.provider || value.provider === p.id), short(m.id, p.id), true, off ?? (taken ? "" : range(m)), () => pick(m.id, p.id, m.efforts), m.name, !!off);
            })}
          </div>
        ))}
        {typed && canType && validModel(typed) && !findModel(caps, { model: typed }) && row("+" + typed, false, t("用“{model}”", { model: typed }), false, "", () => pick(typed))}
        {typed && !count && !canType && <span className="tune-hint">{t("没有这个模型。")}</span>}
      </div>
    </>
  );
}
