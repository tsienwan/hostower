// 自己发起的操作少走一步：在页面上点了“提交”之后，不再跳到请求页去批准。
//   - L1（变更）：这台设备上开着“提交后直接执行”时（默认开），提交的人当场批准，不再另点一次；
//   - L2（高危）：就地弹出批准框，照常输入主机名、用 Passkey 或动态码验证身份，批完留在原来的页面；
//   - L3、交互终端、一次提交好几个高危请求：照旧去请求页。
// 内核的规则一条没变：批准人还是这个人、从网页来、绑定内容摘要；L2 照样当场验证、手动输入确认，审计里照常记“批准”。
// 只对这个人自己刚提交的请求生效，AI 提交的请求不受影响（它们看主机的档位）。
import { useState, useSyncExternalStore } from "react";
import type { NavigateFunction } from "react-router-dom";
import { Link } from "react-router-dom";
import { ExternalLink, Fingerprint } from "lucide-react";
import { api, type Req } from "./api";
import { backAfterApproval, fail, getState, toast, upsertRequest } from "./store";
import { verify } from "./verify";
import { LevelBadge, Modal } from "./ui";
import { t, ts, useT } from "./i18n";

const PREF = "hostower.autoL1";

/** 这台设备上，自己提交的 L1 操作要不要直接执行（默认要）。 */
export function autoL1(): boolean {
  try { return localStorage.getItem(PREF) !== "0"; } catch { return true; }
}
export function setAutoL1(on: boolean) {
  try { localStorage.setItem(PREF, on ? "1" : "0"); } catch { /* 存不下就只在这次生效 */ }
}

let current: Req | null = null;
let watchAfter: NavigateFunction | null = null;
let quiet = false;
const listeners = new Set<() => void>();
const emit = () => listeners.forEach((f) => f());

const mine = (r: Req) => r.state === "pending" && r.actor.kind === "human" && r.actor.id === getState().boot?.user?.id;

/**
 * 提交之后调用：自己的 L1 直接批准，单个 L2 就地弹批准框，其余的照旧去请求页。
 * 已经在执行的（L0，或按档位放行的）只给个提示。
 * watch：执行起来以后要看输出的（例如装应用），批准后跳到请求页看进度。
 * stay：页面自己会显示进度和“批准”按钮（和助手的会话）：不跳走，也不弹“已开始执行”的提示。
 */
export async function afterSubmit(nav: NavigateFunction, reqs: Req[], opts: { watch?: boolean; stay?: boolean } = {}) {
  if (reqs.length === 0) return;
  reqs.forEach(upsertRequest);
  const pending = reqs.filter((r) => r.state === "pending");
  if (opts.stay) {
    const run = !getState().paused;
    const auto = run && autoL1() ? pending.filter((r) => mine(r) && r.level === "L1") : [];
    try { for (const r of auto) upsertRequest(await api.approve(r.id, r.digest, "")); } catch (e) { fail(e); }
    const rest = pending.filter((r) => !auto.includes(r));
    if (run && rest.length === 1 && canApproveHere(rest[0])) approveHere(rest[0], { quiet: true });
    return;
  }
  const started = () => {
    if (opts.watch && reqs.length === 1) nav(`/requests/${reqs[0].id}`);
    else toast(t("已开始执行。进度和结果在“活动”里也能看到"));
  };
  if (pending.length === 0) return started();
  const goPage = () => {
    if (pending.length === 1) nav(`/requests/${pending[0].id}`, opts.watch ? undefined : { state: backAfterApproval });
    else { toast(t("已提交 {n} 个请求", { n: pending.length })); nav("/approvals", { state: backAfterApproval }); }
  };
  if (!pending.every(mine) || getState().paused) return goPage();
  if (pending.every((r) => r.level === "L1") && autoL1()) {
    try {
      for (const r of pending) upsertRequest(await api.approve(r.id, r.digest, ""));
      started();
    } catch (e) { fail(e); goPage(); }
    return;
  }
  if (pending.length === 1 && canApproveHere(pending[0])) {
    approveHere(pending[0], { nav: opts.watch ? nav : null });
    return;
  }
  goPage();
}

/** 能不能就地批准：自己刚从网页提交的 L1、L2（L3 和终端只能去请求页）。 */
export const canApproveHere = (r: Req) => mine(r) && r.kind !== "terminal" && (r.level === "L1" || r.level === "L2");

/** 弹出就地批准框。nav 给了就在批准后跳到请求页；quiet 表示页面自己会显示进度，不弹提示。 */
export function approveHere(r: Req, opts: { nav?: NavigateFunction | null; quiet?: boolean } = {}) {
  current = r;
  watchAfter = opts.nav ?? null;
  quiet = !!opts.quiet;
  emit();
}

/** 挂在应用根上：就地批准自己刚提交的 L1 / L2 请求。 */
export function QuickApproveHost() {
  const t = useT();
  const r = useSyncExternalStore((f) => { listeners.add(f); return () => listeners.delete(f); }, () => current);
  const boot = getState().boot;
  const [typed, setTyped] = useState("");
  const [busy, setBusy] = useState(false);
  if (!r) return null;
  const l2 = r.level === "L2";
  const close = () => { current = null; watchAfter = null; setTyped(""); emit(); };
  const ok = !l2 || typed.trim() === r.confirm;
  const approve = async () => {
    setBusy(true);
    try {
      if (l2 && !boot?.devSession) await verify({ l2: true });
      upsertRequest(await api.approve(r.id, r.digest, typed.trim()));
      const go = watchAfter, hush = quiet;
      close();
      if (go) go(`/requests/${r.id}`);
      else if (!hush) toast(t("已批准，开始执行。进度和结果在“活动”里也能看到"));
    } catch (e) { fail(e); } finally { setBusy(false); }
  };
  const later = () => { const hush = quiet; close(); if (!hush) toast(t("请求留在“审批”里，过期之前都可以去批准")); };
  return (
    <Modal title={l2 ? t("确认高危操作") : t("确认执行")} onClose={later}
      footer={<>
        <button className="btn" onClick={later} disabled={busy}>{t("稍后再批")}</button>
        <button className={"btn " + (l2 ? "danger-solid" : "primary")} onClick={approve} disabled={busy || !ok}>
          {l2 && !boot?.devSession && <Fingerprint />}{l2 && !boot?.devSession ? t("验证身份并执行") : t("执行")}
        </button>
      </>}>
      <div className="row" style={{ gap: 8, alignItems: "center" }}>
        <LevelBadge level={r.level} label />
        <b>{ts(r.intent)}</b>
      </div>
      <div className="dim">{l2
        ? t("这是高危操作：输入主机名确认，再用 Passkey 或动态码验证身份，就会开始执行。实际命令和判定理由可以在详情里核对。")
        : t("确认后开始执行。实际命令和判定理由可以在详情里核对。")}</div>
      {l2 && (
        <div className="field">
          <label htmlFor="quick-confirm">
            {new Set(r.targets.map((x) => x.host)).size === 1 ? <>{t("输入主机名")} <b className="mono">{r.confirm}</b>{t(" 确认")}</> : <>{t("输入主机数量")} <b className="mono">{r.confirm}</b>{t(" 确认")}</>}
          </label>
          <input id="quick-confirm" className="input mono" value={typed} autoFocus autoComplete="off" spellCheck={false}
            onChange={(e) => setTyped(e.target.value)} onKeyDown={(e) => { if (e.key === "Enter" && ok && !busy) approve(); }} />
          {boot?.devSession && <span className="hint">{t("开发模式会话：跳过身份验证。")}</span>}
        </div>
      )}
      <Link to={`/requests/${r.id}`} state={backAfterApproval} onClick={close} className="row" style={{ gap: 6, color: "var(--accent)", fontSize: 13 }}>
        <ExternalLink size={14} />{t("查看实际命令和判定理由")}
      </Link>
    </Modal>
  );
}
