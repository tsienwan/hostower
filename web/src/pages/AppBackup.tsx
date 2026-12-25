import { useCallback, useEffect, useMemo, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { ArchiveRestore, CalendarClock, Check, ChevronLeft, CopyPlus, DatabaseBackup, Download, RefreshCw, Trash2, TriangleAlert } from "lucide-react";
import { api, type AppBackupBody, type AppBackupCheck, type AppBackupItem, type Level, type PlanStepView } from "../api";
import { askConfirm } from "../dialogs";
import { fail, toast, useStore } from "../store";
import { Select, Stepper } from "../controls";
import { TimeField } from "../datefield";
import { Modal, bytes, stamp } from "../ui";
import { VerifyCancelled, withVerify } from "../verify";
import { afterSubmit } from "../quick";
import { ts, useT } from "../i18n";
import { BackupCopyDialog, PlanPreview } from "./AppBackupCopy";

// 应用备份的确认单：看有哪些数据、哪些备份，马上备份、设定时备份、恢复。
// 命令都由服务端渲染；定时备份存成一个普通的定时任务，保存时照常验证身份。

type Freq = "daily" | "weekly" | "monthly" | "custom";

/** 把定时备份的时间表拆成“多久一次 + 几点”；不是这几种写法的算自定义。 */
export function readCron(cron: string): { freq: Freq; time: string } {
  const m = /^(\d{1,2}) (\d{1,2}) (\*|1) \* (\*|0)$/.exec(cron);
  if (!m || (m[3] === "1" && m[4] === "0")) return { freq: "custom", time: "03:30" };
  return { freq: m[4] === "0" ? "weekly" : m[3] === "1" ? "monthly" : "daily", time: m[2].padStart(2, "0") + ":" + m[1].padStart(2, "0") };
}
export function writeCron(freq: Freq, time: string): string {
  const [h, m] = time.split(":").map(Number);
  return `${m || 0} ${h || 0} ${freq === "monthly" ? "1" : "*"} * ${freq === "weekly" ? "0" : "*"}`;
}

const MAX_DOWNLOAD = 100 << 20;
const MAX_KEEP = 60;

/** copies：这个应用的哪些备份已经复制到了哪些主机（备份名 → 主机）。 */
export function AppBackupDialog({ host, instance, title, copies, memory, onClose }: { host: string; instance: string; title: string; copies: Map<string, string[]>; /** 长期记忆服务：恢复时多说明一句。 */ memory?: boolean; onClose: () => void }) {
  const t = useT();
  const nav = useNavigate();
  const owner = useStore((s) => s.boot?.user?.role === "owner");
  const [check, setCheck] = useState<AppBackupCheck | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [items, setItems] = useState<string[] | null>(null); // null：还没动过，按定时备份的来，没有就全选
  const [freq, setFreq] = useState<Freq>("daily");
  const [time, setTime] = useState("03:30");
  const [keep, setKeep] = useState(7);
  const [pause, setPause] = useState(true);
  const [restoring, setRestoring] = useState<AppBackupItem | null>(null);
  const [pruning, setPruning] = useState(false);
  const [copying, setCopying] = useState<AppBackupItem | null>(null);
  const others = useStore((s) => s.hosts).map((h) => h.name).filter((n) => n !== host);
  const ref = useMemo(() => ({ host, instance }), [host, instance]);

  const load = useCallback(async () => {
    setError("");
    try {
      const c = (await api.appBackup({ ...ref, mode: "check" })).check!;
      setCheck(c);
      if (c.schedule) {
        const r = readCron(c.schedule.cron);
        setFreq(r.freq); setTime(r.time); setKeep(c.schedule.spec.keep); setPause(c.schedule.spec.pause);
      }
    } catch (e) { setError(e instanceof Error ? e.message : String(e)); }
  }, [ref]);
  useEffect(() => { load(); }, [load]);

  const all = (check?.items ?? []).map((it) => it.kind + ":" + it.name);
  const sched = check?.schedule;
  const chosen = items ?? (sched ? all.filter((k) => sched.spec.items.includes(k)) : all);
  const toggle = (k: string) => setItems(chosen.includes(k) ? chosen.filter((x) => x !== k) : all.filter((x) => x === k || chosen.includes(x)));
  const what = (): Partial<AppBackupBody> => ({ items: chosen, keep, pause });

  const submit = async (body: Partial<AppBackupBody> & Pick<AppBackupBody, "mode">) => {
    setBusy(true);
    try {
      const r = await api.appBackup({ ...ref, ...body });
      onClose();
      if (r.request) await afterSubmit(nav, [r.request], { watch: true });
    } catch (e) { fail(e); } finally { setBusy(false); }
  };
  const saveSchedule = async () => {
    setBusy(true);
    try {
      const c = await api.appBackup({ ...ref, ...what(), mode: "command" });
      const body = {
        name: sched?.name ?? t("备份 {name}", { name: `${title}（${host}）` }).slice(0, 80), cron: freq === "custom" && sched ? sched.cron : writeCron(freq, time),
        tz: sched?.tz ?? (Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC"), hosts: [host], command: c.command!, timeoutSec: c.timeoutSec, enabled: true,
      };
      await withVerify(() => api.scheduleSave(sched?.id ?? "", body));
      toast(t("定时备份已保存"));
      setItems(null);
      await load();
    } catch (e) { if (!(e instanceof VerifyCancelled)) fail(e); } finally { setBusy(false); }
  };
  const dropSchedule = async () => {
    if (!sched || !(await askConfirm(t("不再定时备份 {name}？已有的备份会留着。", { name: title }), { danger: true, confirmLabel: t("停止定时备份") }))) return;
    setBusy(true);
    try { await api.scheduleDelete(sched.id); await load(); } catch (e) { fail(e); } finally { setBusy(false); }
  };
  const remove = async (b: AppBackupItem) => {
    if (!(await askConfirm(t("删除 {at} 的备份？删掉就找不回来了。", { at: stamp(b.at) }), { danger: true, confirmLabel: t("删除") }))) return;
    await submit({ mode: "delete", backup: b.name });
  };

  if (restoring && check) return <Restore refs={ref} b={restoring} check={check} title={title} memory={memory} busy={busy} onBack={() => setRestoring(null)} onClose={onClose} onSubmit={(withVersion) => submit({ mode: "restore", backup: restoring.name, withVersion })} />;

  if (pruning && check) return <Prune title={title} backups={check.backups} keep={sched?.enabled ? sched.spec.keep : 3} busy={busy} onBack={() => setPruning(false)} onClose={onClose} onSubmit={(n) => submit({ mode: "prune", keep: n })} />;

  if (copying) return <BackupCopyDialog b={{ ...copying, host, instance }} title={title} targets={others} onBack={() => setCopying(null)} onClose={onClose} />;

  const freqs = [{ value: "daily", label: t("每天") }, { value: "weekly", label: t("每周日") }, { value: "monthly", label: t("每月 1 日") }, ...(freq === "custom" ? [{ value: "custom", label: sched?.cron ?? "" }] : [])];
  const nothing = !!check && check.items.length === 0;
  return (
    <Modal wide="xl" title={t("备份 {name}", { name: title })} onClose={onClose}
      footer={<>
        <button className="btn" onClick={onClose}>{t("关闭")}</button>
        <button className="btn primary" onClick={() => submit({ ...what(), mode: "run" })} disabled={busy || !check || chosen.length === 0}><DatabaseBackup />{t("马上备份")}</button>
      </>}>
      <div className="hint">{t("把应用的数据打包，存在 {host} 自己的磁盘上（{dir}）。它防的是误删、升级出错；要防主机本身坏掉，再把备份复制到另一台主机或下载下来。应用的密钥（.env）不进备份。", { host, dir: `~/.hostower/app-backups/${instance}` })}</div>
      {error && <div className="note crit"><TriangleAlert /><span>{ts(error)}</span></div>}
      {!check && !error && <div className="note"><RefreshCw className="spin" /><span>{t("正在查看这个应用有哪些数据和备份（只读）…")}</span></div>}
      {check && (
        <>
          <div className="bak-head"><span className="section-title">{t("已有的备份")}</span>
            {check.backups.filter((b) => !b.before).length > 1 && <button className="btn ghost sm" disabled={busy} onClick={() => setPruning(true)}><Trash2 />{t("清理旧的")}</button>}</div>
          {check.backups.length === 0 ? <div className="muted">{t("还没有备份。")}</div> : (
            <div className="mig-list bak-list">
              {check.backups.map((b) => (
                <div key={b.name}>
                  <span className="bak-when"><b className="num">{stamp(b.at)}</b>
                    <span className="muted num">{[bytes(b.bytes), b.version].filter(Boolean).join(" · ")}</span></span>
                  {b.before && <span className="badge neutral" title={t("恢复之前自动另存的数据，只留最近两份")}>{t("恢复前另存")}</span>}
                  {copies.has(b.name) && <span className="badge neutral" title={t("已经复制到 {hosts}", { hosts: copies.get(b.name)!.join(t("、")) })}><CopyPlus />{copies.get(b.name)!.join(t("、"))}</span>}
                  <span className="grow" />
                  <span className="row" style={{ gap: 4 }}>
                    <button className="btn sm" disabled={busy || b.items.length === 0} title={b.items.length === 0 ? ts("这份备份旁边的说明文件读不出来，没法自动恢复") : undefined} onClick={() => setRestoring(b)}><ArchiveRestore />{t("恢复")}</button>
                    {others.length > 0 && b.items.length > 0 && <button className="btn ghost icon sm" title={t("复制到另一台主机")} aria-label={t("复制到另一台主机")} disabled={busy} onClick={() => setCopying(b)}><CopyPlus /></button>}
                    {b.bytes <= MAX_DOWNLOAD && <a className="btn ghost icon sm" title={t("下载")} aria-label={t("下载")} href={`/api/v1/files/download?host=${encodeURIComponent(host)}&path=${encodeURIComponent(b.path)}`} download><Download /></a>}
                    <button className="btn ghost icon sm" title={t("删除")} aria-label={t("删除")} disabled={busy} onClick={() => remove(b)}><Trash2 /></button>
                  </span>
                </div>
              ))}
            </div>
          )}
          {check.backups.some((b) => b.bytes > MAX_DOWNLOAD) && <span className="hint">{t("超过 100 MB 的备份页面上下载不了，用 scp 之类的工具从上面的目录拷走。")}</span>}

          <div className="section-title">{t("要备份的数据")}</div>
          {nothing ? <div className="muted">{t("这个应用没有数据卷，应用目录里也没有别的文件，没有要备份的东西。")}</div> : (
            <div className="mig-list">
              {check.items.map((it) => {
                const k = it.kind + ":" + it.name;
                return (
                  <label key={k} className="check">
                    <input type="checkbox" checked={chosen.includes(k)} onChange={() => toggle(k)} />
                    <span className="mono path grow">{it.name}</span>
                    <span className="muted" style={{ fontSize: 12 }}>{it.kind === "volume" ? t("数据卷") : t("应用目录里的文件")}</span>
                    <span className="muted num" style={{ fontSize: 12, minWidth: 64, textAlign: "right" }}>{it.size || "—"}</span>
                  </label>
                );
              })}
            </div>
          )}
          {(check.hostMounts.length > 0 || check.shared.length > 0 || check.anon > 0 || check.skipped.length > 0) && (
            <div className="note warn"><TriangleAlert /><div>
              <b>{t("这些不会备份：")}</b>
              <ul style={{ margin: "4px 0 0", paddingLeft: 18 }}>
                {check.hostMounts.map((p) => <li key={p}><span className="mono" style={{ overflowWrap: "anywhere" }}>{p}</span>{" "}{t("（挂进容器的主机目录）")}</li>)}
                {check.shared.map((p) => <li key={p}><span className="mono" style={{ overflowWrap: "anywhere" }}>{p}</span>{" "}{t("（别的应用的数据卷，到那个应用里备份）")}</li>)}
                {check.anon > 0 && <li>{t("{n} 个匿名数据卷", { n: check.anon })}</li>}
                {check.skipped.map((p) => <li key={p}><span className="mono" style={{ overflowWrap: "anywhere" }}>{p}</span>{" "}{t("（名字里有特殊字符）")}</li>)}
              </ul>
            </div></div>
          )}
          {!nothing && (
            <>
              <div className="bak-opts">
                <label className="check"><input type="checkbox" checked={pause} onChange={(e) => setPause(e.target.checked)} /><span>{t("打包时暂停应用")}</span></label>
                <span className="hint">{t("暂停的几秒到几分钟里应用没有响应，打完自动继续。不暂停的话，正在写的数据库文件可能前后对不上。")}</span>
              </div>

              <div className="section-title">{t("定时备份")}</div>
              <div className="bak-sched">
                <div className="field"><label htmlFor="bak-freq">{t("多久一次")}</label><Select id="bak-freq" value={freq} onChange={(v) => setFreq(v as Freq)} options={freqs} /></div>
                <div className="field"><label htmlFor="bak-time">{t("几点")}</label><TimeField id="bak-time" value={time} disabled={freq === "custom"} onChange={setTime} /></div>
                <div className="field"><label htmlFor="bak-keep">{t("保留最近")}</label><Stepper id="bak-keep" value={keep} onChange={setKeep} min={1} max={MAX_KEEP} /></div>
              </div>
              {sched && (
                <div className={"note " + (sched.prior === "ok" && sched.enabled && !sched.problem ? "ok" : "warn")}>{sched.prior === "ok" && sched.enabled && !sched.problem ? <Check /> : <TriangleAlert />}
                  <span className="grow">
                    {sched.problem ? ts(sched.problem) : !sched.enabled ? t("定时备份已停用。") : sched.prior !== "ok" ? t("定时备份没有对得上的批准，到点会生成等待批准的请求。重新保存一次就好。")
                      : t("定时备份开着，下一次 {at}。", { at: sched.next ? stamp(sched.next) : "—" })}
                    {sched.lastRun && <>{" "}{t("上一次 {at}", { at: stamp(sched.lastRun) })}{sched.lastRequest && <> · <Link to={"/requests/" + sched.lastRequest}>{t("查看请求")}</Link></>}</>}
                  </span></div>
              )}
              {owner ? (
                <div className="row wrap" style={{ gap: 8 }}>
                  <button className="btn" disabled={busy || chosen.length === 0} onClick={saveSchedule}><CalendarClock />{sched ? t("保存定时备份") : t("开启定时备份")}</button>
                  {sched && <button className="btn" disabled={busy} onClick={dropSchedule}>{t("停止定时备份")}</button>}
                </div>
              ) : <span className="hint">{t("只有所有者能设置定时备份。")}</span>}
            </>
          )}
        </>
      )}
    </Modal>
  );
}

/** 只留最近几份：改份数时列表上直接标出哪些会删掉，看清楚再提交。恢复前自动另存的不算。 */
function Prune({ title, backups, keep: initial, busy, onBack, onClose, onSubmit }: {
  title: string; backups: AppBackupItem[]; keep: number; busy: boolean; onBack: () => void; onClose: () => void; onSubmit: (keep: number) => void;
}) {
  const t = useT();
  const rows = backups.filter((b) => !b.before);
  const [keep, setKeep] = useState(Math.min(initial, rows.length));
  const gone = rows.slice(keep);
  return (
    <Modal title={t("清理 {name} 的旧备份", { name: title })} onClose={onClose}
      footer={<>
        <button className="btn" onClick={onBack}><ChevronLeft />{t("返回")}</button>
        <button className="btn danger" disabled={busy || gone.length === 0} onClick={() => onSubmit(keep)}><Trash2 />{t("删除 {n} 份", { n: gone.length })}</button>
      </>}>
      <div className="bak-keep"><label htmlFor="bak-prune">{t("保留最近")}</label><Stepper small id="bak-prune" value={keep} onChange={setKeep} min={1} max={rows.length} /><span className="muted num">{t("共 {n} 份", { n: rows.length })}</span></div>
      <div className="mig-list bak-list upd-list">
        {rows.map((b, i) => (
          <div key={b.name} className={i < keep ? undefined : "gone"}>
            <span className="bak-when"><b className="num">{stamp(b.at)}</b><span className="muted num">{[bytes(b.bytes), b.version].filter(Boolean).join(" · ")}</span></span>
            <span className="grow" />
            {i >= keep && <span className="badge crit">{t("会删掉")}</span>}
          </div>
        ))}
      </div>
      <div className="hint">{gone.length > 0 ? t("腾出 {size}，删掉就找不回来了。复制到别的主机的不受影响。", { size: bytes(gone.reduce((n, b) => n + b.bytes, 0)) }) : t("现在没有要删的，减少份数再看。")}</div>
    </Modal>
  );
}

/** 恢复一份备份：选要不要连版本一起换回，看完步骤再提交。 */
function Restore({ refs, b, check, title, memory, busy, onBack, onClose, onSubmit }: {
  refs: { host: string; instance: string }; b: AppBackupItem; check: AppBackupCheck; title: string; memory?: boolean; busy: boolean;
  onBack: () => void; onClose: () => void; onSubmit: (withVersion: boolean) => void;
}) {
  const t = useT();
  const [withVersion, setWithVersion] = useState(false);
  const [plan, setPlan] = useState<{ steps: PlanStepView[]; level: Level } | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    let on = true;
    setPlan(null); setError("");
    api.appBackup({ ...refs, mode: "preview", backup: b.name, withVersion })
      .then((r) => { if (on) setPlan({ steps: r.steps!, level: r.level! }); })
      .catch((e) => { if (on) setError(e instanceof Error ? e.message : String(e)); });
    return () => { on = false; };
  }, [refs, b.name, withVersion]);
  const other = !!b.version && b.version !== check.version;
  return (
    <Modal wide="xl" title={t("恢复 {name}", { name: title })} onClose={onClose}
      footer={<>
        <button className="btn" onClick={onBack}><ChevronLeft />{t("返回")}</button>
        <button className="btn primary" disabled={busy || !plan} onClick={() => onSubmit(withVersion)}><ArchiveRestore />{t("提交恢复")}</button>
      </>}>
      <div className="hint">{t("应用会停下来，数据换成 {at} 的备份，然后重新启动。换之前先把现在的数据另存一份；哪一步没成功，就换回现在的样子。", { at: stamp(b.at) })}</div>
      {memory && <div className="note warn"><TriangleAlert /><span>{t("所有人的记忆会一起回到那时候，之后新记下的就没有了。换完到“记忆”里看一眼：提示密钥对不上时，点“修好”。")}</span></div>}
      <div className="section-title">{t("会被换掉的数据")}</div>
      <div className="mig-list">
        {b.items.map((k) => {
          const [kind, name] = [k.slice(0, k.indexOf(":")), k.slice(k.indexOf(":") + 1)];
          return <div key={k}><span className="mono path grow">{name}</span><span className="muted" style={{ fontSize: 12 }}>{kind === "volume" ? t("数据卷") : t("应用目录里的文件")}</span></div>;
        })}
      </div>
      {b.version && (
        <div className="bak-opts">
          <label className="check"><input type="checkbox" checked={withVersion} onChange={(e) => setWithVersion(e.target.checked)} /><span>{t("连当时的版本（{v}）和设置一起换回", { v: b.version })}</span></label>
          <span className="hint">{other ? t("现在装的是 {v}。只换数据时，应用启动后一般会自己把旧数据升级好；更新之后出了问题、想整个退回去，才需要勾。", { v: check.version }) : t("版本没有变过。改过端口之类的设置、想一起改回去，才需要勾。")}</span>
        </div>
      )}
      {error && <div className="note crit"><TriangleAlert /><span>{ts(error)}</span></div>}
      <div className="section-title">{t("步骤预览")}</div>
      {!plan ? !error && <div className="muted"><RefreshCw size={13} className="spin" /> {t("正在准备…")}</div> : <PlanPreview steps={plan.steps} level={plan.level} />}
    </Modal>
  );
}
