// 应用自动更新的实例授权和批量审批。授权始终按「主机、应用、实例」核对，不从请求说明解析权限范围。
import { useEffect, useState } from "react";
import { Check, Fingerprint, Server, ShieldCheck, TriangleAlert } from "lucide-react";
import { api, type AppAutoStatus, type AppAutoTarget, type AppInstalled, type AppItem, type Req } from "../api";
import { askConfirm } from "../dialogs";
import { ts, useT } from "../i18n";
import { fail, refreshRequests, toast, upsertRequest, useStore } from "../store";
import { LevelBadge, Modal, stamp } from "../ui";
import { verify, withVerify } from "../verify";
import { AppIcon } from "./AppShared";

type AccessProps = {
  st: AppAutoStatus; setSt: (s: AppAutoStatus) => void; disabled: boolean;
  rows: (AppInstalled & { host: string })[]; fresh: boolean; byName: Map<string, AppItem>;
};

function key(x: AppAutoTarget) {
  return JSON.stringify([x.host, x.app, x.instance]);
}

export function AppAutoAccess({ st, setSt, disabled, rows, fresh, byName }: AccessProps) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [query, setQuery] = useState("");
  const active = st.enabled && st.exec.on;
  const grants = new Map((st.l2 ?? []).map((x) => [key(x), x]));
  // 总开关关闭、主机掉线或卸载后，也要保留撤销入口。
  if (!open && !st.enabled && !grants.size) return null;
  const targets = new Map<string, AppAutoTarget>();
  for (const x of rows) if (x.known && !x.movedTo) targets.set(key(x), x);
  for (const [id, item] of grants) targets.set(id, item);
  const visible = [...targets.values()].filter((x) =>
    [x.host, x.instance, x.app, ts(byName.get(x.app)?.title)].join(" ").toLowerCase().includes(query.trim().toLowerCase()));
  const change = async (target: AppAutoTarget, on: boolean) => {
    setBusy(true);
    try {
      const name = [target.host, target.app, target.instance].join(" / ");
      if (on && !await askConfirm(t("允许 {name} 今后自动执行 L2 更新？这类更新可能影响主机上的其他服务。已提交的请求仍需审核。", { name }),
        { title: t("L2 自动更新"), confirmLabel: t("允许自动更新") })) return;
      setSt(await withVerify(() => api.setAppAutoL2(target, on)));
      toast(on ? ts("已允许此实例自动执行 L2 应用更新") : ts("已撤销此实例自动执行 L2 应用更新"));
    } catch (e) { fail(e); } finally { setBusy(false); }
  };
  const close = () => { if (!busy) { setOpen(false); setQuery(""); } };
  return (
    <div className="setting-row flip app-auto-access">
      <div>
        <div className="setting-name">{t("L2 自动更新")}</div>
        <div className="setting-desc">
          {active ? t("仅允许指定主机上的指定实例。已授权 {n} 个。", { n: (st.l2 ?? []).filter((g) => !g.stale).length }) :
            grants.size ? t("自动执行已停用。已保存的 {n} 项授权可以撤销。", { n: grants.size }) : ts("请先开启应用更新自动执行")}
        </div>
      </div>
      <button className="btn sm" disabled={disabled} onClick={() => setOpen(true)}>{t("管理实例")}</button>
      {open && (
        <Modal title={t("L2 自动更新")} onClose={close} footer={<button className="btn" disabled={busy} onClick={close}>{t("关闭")}</button>}>
          <div className="app-auto-sheet">
            <div className="note warn"><TriangleAlert /><span>{active
              ? t("开启后，系统发起的 L2 更新无需逐次批准。L3 仍需逐项审核。")
              : ts("请先开启应用更新自动执行")}</span></div>
            <input className="input" type="search" aria-label={t("搜索主机、应用或实例")} placeholder={t("搜索主机、应用或实例")} value={query} onChange={(e) => setQuery(e.target.value)} />
            <div className="app-auto-list">
              {visible.map((x) => {
                const app = byName.get(x.app);
                const grant = grants.get(key(x));
                const label = t("L2 自动更新") + " · " + [x.host, x.app, x.instance].join(" / ");
                return (
                  <div className="app-auto-instance" key={key(x)}>
                    <AppIcon app={app} size={32} />
                    <div>
                      <strong>{ts(app?.title) || x.app}</strong>
                      <span className="mono">{x.host} / {x.instance}</span>
                      {grant && <span>{t("{by} 于 {at} 打开", { by: grant.by, at: stamp(grant.at) })}</span>}
                      {grant?.stale && <span className="crit-text">{t("主机身份已变化，请撤销后重新授权。")}</span>}
                    </div>
                    {grant?.stale ? (
                      <button className="btn sm danger" aria-label={t("移除 {name}", { name: label })} disabled={busy || disabled} onClick={() => change(x, false)}>{t("撤销授权")}</button>
                    ) : (
                      <button role="switch" className={"switch" + (grant ? " on" : "")} aria-checked={!!grant} aria-label={label}
                        disabled={busy || disabled || (!grant && (!active || !fresh))} onClick={() => change(x, !grant)}><span /></button>
                    )}
                  </div>
                );
              })}
              {!visible.length && <div className="empty">{t("没有匹配的应用")}</div>}
            </div>
          </div>
        </Modal>
      )}
    </div>
  );
}

const batchMax = 50;

function pendingUpdate(r: Req) {
  return r.actor.kind === "system" && r.actor.id === "system:app-updates" && r.actor.entry === "schedule" &&
    r.kind === "command" && r.snippet?.startsWith("app-auto:") && !r.oneTime && !r.schedule && !r.input &&
    r.state === "pending" && (r.level === "L1" || r.level === "L2");
}

export function AppAutoReviews({ requests }: { requests: Req[] }) {
  const t = useT();
  const [batch, setBatch] = useState<Req[] | null>(null);
  const pending = requests.filter(pendingUpdate);
  if (!pending.length && !batch) return null;
  return (
    <>
      {pending.length > 0 && (
        <div className="note app-update-notice">
          <ShieldCheck />
          <span>{t("{n} 个自动更新请求待批准", { n: pending.length })}</span>
          <button className="btn sm" onClick={() => setBatch(pending)}>{t("批量审核")}</button>
        </div>
      )}
      {batch && <ReviewBatch batch={batch} pending={pending} close={() => setBatch(null)} />}
    </>
  );
}

// 打开时固定列表。新到的请求不自动纳入，已选请求变动时也不替用户重选或改用新摘要。
function ReviewBatch({ batch, pending, close }: { batch: Req[]; pending: Req[]; close: () => void }) {
  const t = useT();
  const dev = useStore((s) => s.boot?.devSession);
  const paused = useStore((s) => s.paused);
  const [ids, setIds] = useState<string[]>([]);
  const [typed, setTyped] = useState("");
  const [busy, setBusy] = useState(false);
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 10000);
    return () => clearInterval(timer);
  }, []);
  const current = new Map(pending.map((r) => [r.id, r.digest]));
  const valid = (r: Req) => current.get(r.id) === r.digest && (!r.expiresAt || Date.parse(r.expiresAt) > now);
  const selectable = batch.filter(valid);
  const selected = batch.filter((r) => ids.includes(r.id));
  const stale = selected.some((r) => !valid(r));
  const hosts = [...new Set(selected.flatMap((r) => r.targets.map((x) => x.host)))];
  const confirm = hosts.length === 1 ? hosts[0] : String(hosts.length);
  const l2 = selected.some((r) => r.level === "L2");
  const disabled = busy || paused || stale || !selected.length || (l2 && typed.trim() !== confirm);
  const change = (next: string[]) => { setIds(next); setTyped(""); };
  const approve = async () => {
    if (disabled) return;
    setBusy(true);
    try {
      if (l2 && !dev) await verify({ l2: true });
      const { requests } = await api.approveAppUpdates(selected.map(({ id, digest }) => ({ id, digest })), typed.trim());
      requests.forEach(upsertRequest);
      toast(t("已批准，开始执行。进度和结果在“活动”里也能看到"));
      close();
    } catch (e) {
      fail(e);
      refreshRequests().catch(() => {});
    } finally { setBusy(false); }
  };
  const cancel = () => { if (!busy) close(); };
  return (
    <Modal wide title={t("批量审核")} onClose={cancel} footer={<>
      <button className="btn" disabled={busy} onClick={cancel}>{t("取消")}</button>
      <button className={"btn " + (l2 ? "danger-solid" : "primary")} disabled={disabled} onClick={approve}>
        {l2 ? <Fingerprint /> : <Check />}{l2 ? t("验证身份并批准") : t("批准并执行")}
      </button>
    </>}>
      <div className="app-auto-sheet">
        <div className="app-auto-pick">
          <span>{t("已选 {n} 项，涉及 {h} 台主机", { n: selected.length, h: hosts.length })}</span>
          <button className="btn sm" disabled={busy || (!ids.length && !selectable.length)}
            onClick={() => change(ids.length ? [] : selectable.slice(0, batchMax).map((r) => r.id))}>
            {ids.length ? t("清空选择") : selectable.length > batchMax ? t("选择前 {n} 项", { n: batchMax }) : t("全选")}
          </button>
        </div>
        <div className="app-auto-list">
          {batch.map((r) => {
            const on = ids.includes(r.id);
            const live = valid(r);
            return (
              <div className={"app-auto-request" + (on ? " picked" : "")} key={r.id}>
                <label>
                  <input type="checkbox" checked={on} disabled={busy || (!on && (!live || ids.length >= batchMax))}
                    onChange={() => change(on ? ids.filter((id) => id !== r.id) : [...ids, r.id])} />
                  <strong>{ts(r.intent)}</strong>
                  <LevelBadge level={r.level} />
                </label>
                <div className="app-auto-host"><Server /><span>{r.targets.map((x) => x.host).join(t("、"))}</span></div>
                {!live && !on && <div className="crit-text">{t("请求已变化或过期，请重新选择。")}</div>}
                <details>
                  <summary>{t("命令和判定理由")}</summary>
                  {r.targets.map((x) => (
                    <div key={x.host}>
                      <strong>{x.host}</strong>
                      {x.findings?.map((v, i) => <div key={i}>{ts(v.reason)}</div>)}
                      <pre className="code">{x.command}</pre>
                    </div>
                  ))}
                </details>
              </div>
            );
          })}
        </div>
        {stale ? <div className="crit-text">{t("请求已变化或过期，请重新选择。")}</div> : l2 && (
          <div className="field">
            <label htmlFor="batch-confirm">{hosts.length === 1 ? t("输入主机名") : t("输入主机数量")} <b className="mono">{confirm}</b>{t(" 确认")}</label>
            <input id="batch-confirm" className="input mono" autoComplete="off" spellCheck={false} disabled={busy}
              value={typed} onChange={(e) => setTyped(e.target.value)} inputMode={hosts.length === 1 ? "text" : "numeric"} />
            <span className="hint">{dev ? t("开发模式会话：跳过身份验证。") : t("批准时要用 Passkey 或动态码验证身份。")}</span>
          </div>
        )}
        {paused && <div className="muted">{t("执行已暂停，暂时不能批准。")}</div>}
      </div>
    </Modal>
  );
}
