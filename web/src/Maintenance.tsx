// 维护中：自己在重启、搬迁一台主机时，期间不发它的离线、资源、应用、证书、站点通知。到时间自动恢复（服务端管，见 internal/notify/maintenance.go）。
import { useState } from "react";
import { Wrench } from "lucide-react";
import { api, type Host, type Maintenance } from "./api";
import { fail, refreshHosts, toast, useStore } from "./store";
import { formatStamp, t as tr, useT, wallTime } from "./i18n";
import { Modal } from "./ui";

const HOUR = 3600_000;

/** 这台主机正在进行的维护；到了时间就是没有。 */
export const maintenanceOf = (h?: Host): Maintenance | null => (h?.maintenance && h.maintenance.until > Date.now() ? h.maintenance : null);

/** “12-23 08:00”，今天的只写几点。 */
function shortTime(ms: number): string {
  const s = formatStamp(ms), today = formatStamp(Date.now()).slice(0, 10);
  return s.startsWith(today) ? s.slice(11, 16) : s.slice(5, 16);
}

export function MaintenanceBadge({ host }: { host?: Host }) {
  const t = useT();
  const m = maintenanceOf(host);
  if (!m) return null;
  return <span className="badge neutral" title={t("到 {time} 为止，期间不发这台主机的离线、资源、应用、证书、站点通知", { time: shortTime(m.until) })}><Wrench />{t("维护中")}</span>;
}

/** “系统维护”卡片里的一行：现在发不发通知，和进入、结束维护的按钮。 */
export function MaintenanceRow({ host }: { host: string }) {
  const t = useT();
  const m = useStore((s) => maintenanceOf(s.hosts.find((h) => h.name === host)));
  const can = useStore((s) => s.boot?.user?.role === "owner" || s.boot?.user?.role === "ops");
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const end = async () => {
    setBusy(true);
    try { await api.endMaintenance(host); await refreshHosts(); toast(t("维护已结束，通知照常发")); } catch (e) { fail(e); } finally { setBusy(false); }
  };
  return (
    <div className="maint-row">
      <span className="maint-label">{t("通知")}</span>
      <div className="maint-body">
        {m ? <>
          <span className="badge neutral"><Wrench />{t("维护中")}</span>
          <span>{t("到 {time} 为止", { time: shortTime(m.until) })}</span>
          <span className="hint">{m.auto ? t("经面板重启，自动设的") : m.by}</span>
        </> : <span className="muted">{t("照常发；要重启、搬迁时可以先设为维护中")}</span>}
      </div>
      {can && (
        <div className="maint-act" style={{ gap: 6 }}>
          {m && <button className="btn sm" disabled={busy} onClick={() => setOpen(true)}>{t("改时间")}</button>}
          {m ? <button className="btn sm" disabled={busy} onClick={end}>{t("结束维护")}</button>
            : <button className="btn sm" onClick={() => setOpen(true)}><Wrench />{t("设为维护中")}</button>}
        </div>
      )}
      {open && <MaintenanceDialog host={host} onClose={() => setOpen(false)} />}
    </div>
  );
}

type Pick = "1h" | "4h" | "morning" | "custom";

/** 下一个早上 8 点（按界面的时区）。离现在不到 4 小时的跳过：那种情况选“4 小时”就行。 */
function nextMorning(now: number): number {
  for (let d = 0; d < 3; d++) {
    const at = wallTime(formatStamp(now + d * 24 * HOUR).slice(0, 10) + "T08:00");
    if (at - now >= 4 * HOUR) return at;
  }
  return now + 12 * HOUR;
}

function MaintenanceDialog({ host, onClose }: { host: string; onClose: () => void }) {
  const t = useT();
  const [pick, setPick] = useState<Pick>("1h");
  const [custom, setCustom] = useState(() => formatStamp(Date.now() + 2 * HOUR).slice(0, 16).replace(" ", "T"));
  const [busy, setBusy] = useState(false);
  const now = Date.now();
  const until = pick === "1h" ? now + HOUR : pick === "4h" ? now + 4 * HOUR : pick === "morning" ? nextMorning(now) : custom ? wallTime(custom) : NaN;
  const bad = !(until > now) ? tr("结束时间要在现在之后") : until > now + 30 * 24 * HOUR ? tr("最长 30 天") : "";
  const save = async () => {
    setBusy(true);
    try {
      await api.setMaintenance(host, Math.round(until));
      await refreshHosts();
      toast(t("{host} 进入维护，到 {time} 为止", { host, time: shortTime(until) }));
      onClose();
    } catch (e) { fail(e); } finally { setBusy(false); }
  };
  const opts: [Pick, string][] = [["1h", t("1 小时")], ["4h", t("{n} 小时", { n: 4 })], ["morning", t("到明天早上")], ["custom", t("自己选时间")]];
  return (
    <Modal title={t("把 {host} 设为维护中", { host })} onClose={onClose}
      footer={<><button className="btn" onClick={onClose}>{t("取消")}</button><button className="btn primary" disabled={busy || !!bad} onClick={save}>{t("设为维护中")}</button></>}>
      <div className="field">
        <div className="row wrap" role="radiogroup" aria-label={t("维护多久")} style={{ gap: 6 }}>
          {opts.map(([k, label]) => <button key={k} role="radio" aria-checked={pick === k} className={"tag" + (pick === k ? " on" : "")} onClick={() => setPick(k)}>{label}</button>)}
        </div>
      </div>
      {pick === "custom" && (
        <div className="field"><label htmlFor="mt-until">{t("维护到")}</label>
          <input id="mt-until" className="input num" type="datetime-local" style={{ maxWidth: 240 }} value={custom} onChange={(e) => setCustom(e.target.value)} />
        </div>
      )}
      <div className="col" style={{ gap: 6, paddingBottom: 12 }}>
        {bad ? <span className="crit-text">{bad}</span> : <b>{t("到 {time} 自动恢复", { time: shortTime(until) })}</b>}
        <span className="hint">{t("期间不发这台主机的离线、资源、应用、证书、站点通知；恢复时如果还有问题，照常通知。等待批准、执行结果和安全类通知不受影响。")}</span>
      </div>
    </Modal>
  );
}
