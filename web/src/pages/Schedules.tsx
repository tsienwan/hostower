// 定时任务：到了时间，把一条创建时就定死的命令照常提交（判级、审批、留痕都和手动提交一样）。
// L1 的任务可以由所有者预先批准内容，之后到点自动执行；改了内容批准就作废。命令、主机名都是纯文本显示。
// 智能体的定时工作也列在这里：显示让它做的事而不是命令，要改就到和它的会话里改。
import { useCallback, useEffect, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { CalendarClock, Check, ChevronDown, MessageCircle, Pencil, Play, Plus, ShieldCheck, Trash2, TriangleAlert } from "lucide-react";
import { api, type ScheduleItem, type ScheduleRun, type ScheduleView, type Target } from "../api";
import { askConfirm } from "../dialogs";
import { fail, toast, useStore } from "../store";
import { LevelBadge, Modal, StateBadge, TargetIcon, duration, stamp } from "../ui";
import { afterSubmit } from "../quick";
import { VerifyCancelled, withVerify } from "../verify";
import { ts, useT } from "../i18n";
import { botChatURL } from "./BotTeam";
import { whenLabel } from "./ChatExtras";
import { HostPicker } from "./FileSync";

const PRESETS: [string, string][] = [
  ["0 * * * *", "每小时整点"],
  ["30 3 * * *", "每天 03:30"],
  ["0 4 * * 0", "每周日 04:00"],
  ["0 5 1 * *", "每月 1 日 05:00"],
  ["*/15 * * * *", "每 15 分钟"],
];

function EditDialog({ init, onClose, onSaved }: { init: ScheduleView | null; onClose: () => void; onSaved: () => void }) {
  const t = useT();
  const [name, setName] = useState(init?.name ?? "");
  const [cron, setCron] = useState(init?.cron ?? "30 3 * * *");
  const [tz, setTz] = useState(init?.tz ?? (Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC"));
  const [hosts, setHosts] = useState<string[]>(init?.hosts ?? []);
  const [command, setCommand] = useState(init?.command ?? "");
  const [enabled, setEnabled] = useState(init?.enabled ?? true);
  const [busy, setBusy] = useState(false);
  const changed = !!init && (cron.trim().split(/\s+/).join(" ") !== init.cron || tz.trim() !== init.tz || command.trim() !== init.command || [...hosts].sort().join(",") !== init.hosts.join(","));
  const save = async () => {
    setBusy(true);
    try {
      // 保存就是批准：内容需要批准时服务端会要求先验证身份。
      await withVerify(() => api.scheduleSave(init?.id ?? "", { name, cron, tz, hosts, command, enabled, timeoutSec: init?.timeoutSec }));
      toast(t("已保存"));
      onSaved();
    } catch (e) { if (!(e instanceof VerifyCancelled)) fail(e); } finally { setBusy(false); }
  };
  return (
    <Modal wide title={init ? t("修改定时任务") : t("新建定时任务")} onClose={onClose}
      footer={<><button className="btn" onClick={onClose}>{t("取消")}</button><button className="btn primary" disabled={busy || !name.trim() || !command.trim() || hosts.length === 0} onClick={save}>{t("保存")}</button></>}>
      <div className="col" style={{ gap: 14 }}>
        <div className="field"><label htmlFor="sc-name">{t("名称")}</label>
          <input id="sc-name" className="input" maxLength={80} value={name} onChange={(e) => setName(e.target.value)} placeholder={t("比如：每晚清理旧镜像")} /></div>
        <div className="form-grid">
          <div className="field"><label htmlFor="sc-cron">{t("什么时候运行")}</label>
            <input id="sc-cron" className="input mono" value={cron} onChange={(e) => setCron(e.target.value)} spellCheck={false} />
            <span className="hint">{t("五段式 cron：分 时 日 月 周。")}</span>
            <div className="row wrap" style={{ gap: 6 }}>
              {PRESETS.map(([v, label]) => <button key={v} className="btn sm" aria-pressed={cron.trim() === v} onClick={() => setCron(v)}>{t(label)}</button>)}
            </div>
          </div>
          <div className="field"><label htmlFor="sc-tz">{t("时区")}</label>
            <input id="sc-tz" className="input mono" value={tz} onChange={(e) => setTz(e.target.value)} spellCheck={false} placeholder="Asia/Shanghai" />
            <span className="hint">{t("时间按这个时区算，写 IANA 时区名，比如 Asia/Shanghai、UTC。")}</span>
          </div>
        </div>
        <HostPicker picked={hosts} onChange={setHosts} />
        <div className="field"><label htmlFor="sc-cmd">{t("命令")}</label>
          <textarea id="sc-cmd" className="textarea mono" rows={4} maxLength={16000} spellCheck={false} value={command} onChange={(e) => setCommand(e.target.value)} placeholder="docker image prune -af" />
          <span className="hint">{t("每次触发都在选中的每台主机上运行这一条命令，内容在这里定死。保存就是批准：会改动主机的命令（L1、L2）保存时验证一次身份，之后到点自动运行；只读的（L0）不用验证；禁止的（L3）不能保存。")}</span>
        </div>
        <label className="check"><input type="checkbox" checked={enabled} onChange={(e) => setEnabled(e.target.checked)} /><span>{t("启用@@开关")}</span></label>
        {changed && init?.approved && <div className="note"><ShieldCheck /><span>{t("改了时间、时区、主机或命令：保存时要再验证一次身份，批准的是改过之后的内容。")}</span></div>}
      </div>
    </Modal>
  );
}

/** 一次执行用哪个图标：成功、失败、进行中、没有执行（跳过、取消、拒绝）。 */
const runIcon: Record<ScheduleRun["state"], Target["state"]> = {
  done: "ok", failed: "failed", rejected: "failed", error: "error", expired: "error", interrupted: "error",
  running: "running", pending: "waiting", skipped: "skipped", cancelled: "skipped", denied: "skipped",
};

/** 最近的执行：一排状态图标（旧的在左），点开是逐次的时间、用时、原因和请求。右边是“马上跑一次”。 */
function Runs({ runs, failing = 0, onRun, busy }: { runs: ScheduleRun[]; failing?: number; onRun?: () => void; busy: boolean }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  return (
    <div className="sched-runs">
      <div className="head">
        {runs.length === 0 ? <span className="muted">{t("还没有执行过")}</span> : <button className="sched-dots" aria-expanded={open} onClick={() => setOpen(!open)}>
          <span className="muted">{t("最近的执行")}</span>
          <span className="dots">{runs.slice(0, 10).reverse().map((r) => <span key={r.request ?? r.at} title={stamp(r.at) + (r.reason ? "\n" + ts(r.reason) : "")}><TargetIcon state={runIcon[r.state]} /></span>)}</span>
          <ChevronDown className="caret" />
        </button>}
        {failing > 1 && <span className="badge crit"><TriangleAlert />{t("连续失败 {n} 次", { n: failing })}</span>}
        <span className="grow" />
        {onRun && <button className="btn sm" disabled={busy} onClick={onRun}><Play />{t("马上跑一次")}</button>}
      </div>
      {open && (
        <ul>
          {runs.map((r) => (
            <li key={r.request ?? r.at}>
              {r.state === "skipped" ? <span className="badge neutral">{t("已跳过")}</span> : r.state === "error" ? <span className="badge crit">{t("没提交成")}</span> : <StateBadge state={r.state} />}
              <span className="num">{stamp(r.at)}</span>
              <span className="muted num">{r.ms ? duration(r.at, new Date(new Date(r.at).getTime() + r.ms).toISOString()) : ""}</span>
              {r.manual && <span className="muted">{t("手动")}</span>}
              {r.request && <Link to={"/requests/" + r.request}>{t("查看请求")}</Link>}
              {r.reason && <span className="why">{ts(r.reason)}</span>}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

export function Schedules() {
  const t = useT();
  const nav = useNavigate();
  const owner = useStore((s) => s.boot?.user?.role === "owner");
  const [list, setList] = useState<ScheduleItem[] | null>(null);
  const [edit, setEdit] = useState<ScheduleView | "new" | null>(null);
  const [busy, setBusy] = useState("");
  const load = useCallback(() => { api.schedules().then((r) => setList(r.schedules ?? [])).catch(fail); }, []);
  // 定时任务的请求一有变化（到点触发、批准、做完）就重新取一次。
  const beat = useStore((st) => st.requests.filter((r) => r.schedule).slice(0, 50).map((r) => r.id + r.state).join());
  useEffect(() => { load(); const id = setInterval(load, 20000); return () => clearInterval(id); }, [load, beat]);

  const approve = async (s: ScheduleView) => {
    if (!(await askConfirm(t("预先批准后，这个任务到点会自动在 {n} 台主机上运行下面这条命令，不再逐次等人批准。改动时间、主机或命令后批准作废。", { n: s.hosts.length }) + "\n\n" + s.command, { title: t("预先批准“{name}”", { name: s.name }), confirmLabel: t("验证并批准") }))) return;
    setBusy(s.id);
    try { await withVerify(() => api.scheduleApprove(s.id, s.digest)); toast(t("已预先批准")); load(); } catch (e) { if (!(e instanceof VerifyCancelled)) fail(e); load(); } finally { setBusy(""); }
  };
  const revoke = async (s: ScheduleView) => {
    setBusy(s.id);
    try { await api.scheduleRevoke(s.id); load(); } catch (e) { fail(e); } finally { setBusy(""); }
  };
  const remove = async (s: ScheduleView) => {
    if (!(await askConfirm(t("删除定时任务“{name}”？已经触发过的请求和审计记录都会保留。", { name: s.name }), { danger: true, confirmLabel: t("删除") }))) return;
    setBusy(s.id);
    try { await api.scheduleDelete(s.id); load(); } catch (e) { fail(e); } finally { setBusy(""); }
  };
  const run = async (s: ScheduleView) => {
    setBusy(s.id);
    try { await afterSubmit(nav, [(await api.scheduleRun(s.id)).request]); load(); } catch (e) { fail(e); } finally { setBusy(""); }
  };
  const toggle = async (s: ScheduleView) => {
    setBusy(s.id);
    try { await withVerify(() => api.scheduleSave(s.id, { name: s.name, cron: s.cron, tz: s.tz, hosts: s.hosts, command: s.command, timeoutSec: s.timeoutSec, enabled: !s.enabled })); load(); } catch (e) { if (!(e instanceof VerifyCancelled)) fail(e); } finally { setBusy(""); }
  };
  const prior = (s: ScheduleView) => s.prior === "ok" ? <span className="badge ok"><Check />{t("已预先批准")}</span>
    : s.prior === "needed" ? <span className="badge warn">{t("每次等人批准")}</span>
    : <span className="badge neutral">{t("到点直接运行")}</span>;

  return (
    <>
      <div className="topbar">
        <h1>{t("定时")}</h1><span className="muted hide-sm">{t("到点把定好的命令照常提交")}</span>
        <span className="grow" />
        {owner && <button className="btn primary" onClick={() => setEdit("new")}><Plus />{t("新建")}</button>}
      </div>
      <div className="content">
        <div className="page narrow">
          {list && list.length === 0 && (
            <div className="card"><div className="empty"><CalendarClock /><b>{t("还没有定时任务")}</b>
              <span>{t("定时任务到点提交一条定好的命令，和手动提交一样判级、留痕。备份、清理、巡检这类重复的事适合放在这里。")}{!owner && " " + t("只有所有者能新建。")}</span></div></div>
          )}
          {list?.map((s) => (
            <div key={s.id} className={"card sched" + (s.enabled ? "" : " off")}>
              <div className="card-head wrap">
                <h2>{s.bot?.name || s.name}</h2>
                <LevelBadge level={s.level} label />
                {prior(s)}
                {!s.enabled && <span className="badge neutral">{t("已停用")}</span>}
                <span className="grow" />
                {owner && <span className="sched-acts">
                  <button className="btn sm" disabled={busy === s.id} onClick={() => toggle(s)}>{s.enabled ? t("停用") : t("启用")}</button>
                  {s.bot ? !s.bot.gone && <Link className="btn ghost icon sm" title={t("到会话里修改")} aria-label={t("到会话里修改")} to={botChatURL(s.bot) + "&tasks=1"}><MessageCircle /></Link>
                    : <button className="btn ghost icon sm" title={t("修改")} aria-label={t("修改")} onClick={() => setEdit(s)}><Pencil /></button>}
                  <button className="btn ghost icon sm" title={t("删除")} aria-label={t("删除")} disabled={busy === s.id} onClick={() => remove(s)}><Trash2 /></button>
                </span>}
              </div>
              <div className="card-body">
                {s.bot ? <p className="sched-task">{s.bot.task}</p> : <pre className="code">{s.command}</pre>}
                {s.bot?.gone && <div className="note warn" style={{ marginBottom: 10 }}><TriangleAlert /><span>{t("这个智能体已经删掉了，到点不再运行。")}</span></div>}
                <div className="sched-facts">
                  <span><i>{t("时间")}</i>{s.bot ? <b>{whenLabel(s.cron)}</b> : <b className="mono">{s.cron}</b>} <span className="muted">{s.tz}</span></span>
                  <span><i>{t("主机")}</i><span className="mono">{s.hosts.join("、")}</span></span>
                  <span><i>{t("下一次")}</i>{s.next ? stamp(s.next) : "—"}</span>
                  <span><i>{t("上一次")}</i>{s.lastRun ? <>{stamp(s.lastRun)}{s.lastRequest && <> · <Link to={"/requests/" + s.lastRequest}>{t("查看请求")}</Link></>}{s.lastNote && <> · <span className="warn-text">{ts(s.lastNote)}</span></>}</> : "—"}</span>
                </div>
                <Runs runs={s.runs} failing={s.failing} busy={busy === s.id} onRun={owner && !s.problem && !s.bot?.gone ? () => run(s) : undefined} />
                {s.problem && <div className="note warn" style={{ marginTop: 10 }}><TriangleAlert /><span>{ts(s.problem)}</span></div>}
                {s.prior === "ok" && s.approved && (
                  <div className="hint" style={{ marginTop: 10 }}>
                    {t("{by} 于 {at} 预先批准了现在这份内容，到点自动运行。", { by: s.approved.by, at: stamp(s.approved.at) })}
                    {owner && <> <button className="link-btn" disabled={busy === s.id} onClick={() => revoke(s)}>{t("撤销批准")}</button></>}
                  </div>
                )}
                {s.prior === "needed" && (
                  <div className="note" style={{ marginTop: 10 }}>
                    <ShieldCheck />
                    <div className="col" style={{ gap: 8 }}>
                      <span>{t("这条命令会改动主机，现在没有对得上的批准（批准被撤销过，或者判出来的等级变了）。没有批准时，每次到点都生成一个等待批准的请求。")}</span>
                      {owner && <div><button className="btn sm primary" disabled={busy === s.id || !!s.problem} onClick={() => approve(s)}><ShieldCheck />{t("预先批准")}</button></div>}
                    </div>
                  </div>
                )}
              </div>
            </div>
          ))}
        </div>
      </div>
      {edit && <EditDialog init={edit === "new" ? null : edit} onClose={() => setEdit(null)} onSaved={() => { setEdit(null); load(); }} />}
    </>
  );
}
