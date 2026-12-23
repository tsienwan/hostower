// 会话右上“更多”里打开的几个对话框：资料库（它在各个话题里交出来的文件，智能体还有它自己记住的东西）、
// 智能体的定时工作（底下是定时任务，所有者当场验证后保存就是批准）、新建群聊。
import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { useNavigate } from "react-router-dom";
import { Brain, CalendarClock, Check, FolderOpen, Pencil, Play, Plus, Trash2, TriangleAlert } from "lucide-react";
import { api, type BotCard, type BotTask, type ChatMade } from "../api";
import { Select } from "../controls";
import { TimeField } from "../datefield";
import { askConfirm } from "../dialogs";
import { lang, t as tr, timeZone, ts, useT } from "../i18n";
import { afterSubmit } from "../quick";
import { fail, toast } from "../store";
import { Modal, stamp } from "../ui";
import { VerifyCancelled, withVerify } from "../verify";
import { SlotFace, slotKey } from "./AgentCrew";
import { FileCards } from "./ChatFiles";
import { isGroup, nthOf, dayTime, slotName, type Person } from "./ChatPeople";

// ---------- 资料库 ----------

const noteName: Record<string, string> = { "MEMORY.md": "它记住的事", "USER.md": "它对你的了解" };

export function LibraryDialog({ p, onClose }: { p: Person; onClose: () => void }) {
  const t = useT();
  const one = p.peers.length === 1 ? p.peers[0] : null;
  const [files, setFiles] = useState<ChatMade[] | null>(null);
  const [notes, setNotes] = useState<{ name: string; text: string }[] | null>(null);
  const [error, setError] = useState("");
  const keys = p.peers.map(slotKey).join("|");
  useEffect(() => {
    let on = true;
    api.chatLibrary(keys.split("|")).then((r) => { if (on) setFiles(r.files); }).catch((e) => { if (on) setFiles([]); fail(e); });
    if (one?.profile && !p.gone) api.botMemory(one.host, one.profile).then((r) => { if (on) setNotes(r.notes); }).catch((e: Error) => { if (on) setError(e.message); });
    return () => { on = false; };
  }, [keys]); // eslint-disable-line react-hooks/exhaustive-deps
  return (
    <Modal wide="xl" title={t("{name} 的资料库", { name: p.name })} onClose={onClose} footer={<button className="btn primary" onClick={onClose}>{t("关闭")}</button>}>
      <div className="col lib">
        <section>
          <h3><FolderOpen size={15} />{t("聊天里的文件")}{!!files?.length && <span className="muted num">{files.length}</span>}</h3>
          {!files ? <span className="muted">{t("加载中…")}</span> : files.length ? <FileCards files={files.map((f) => ({ path: f.path, url: api.chatFileURL(f.chat, f.turn, f, f.path), note: dayTime(f.at) }))} />
            : <span className="muted">{t("还没有。它做出来的图片、文档会收在这里。")}</span>}
        </section>
        {one?.profile && !p.gone && (
          <section>
            <h3><Brain size={15} />{t("它记住的")}</h3>
            {error ? <span className="muted">{ts(error)}</span> : !notes ? <span className="muted">{t("加载中…")}</span> : !notes.length ? <span className="muted">{t("还没有。聊的时候告诉它要记住什么，它会记在这里。")}</span>
              : notes.map((n) => (
                <div key={n.name} className="lib-note">
                  <b>{t(noteName[n.name] ?? n.name)}</b>
                  <ul>{n.text.split(/\n\s*§\s*\n|^§\s*/m).map((x) => x.trim()).filter(Boolean).map((x, i) => <li key={i}>{x}</li>)}</ul>
                </div>
              ))}
          </section>
        )}
      </div>
    </Modal>
  );
}

// ---------- 定时工作 ----------

type Freq = "daily" | "workdays" | "weekly" | "monthly" | "custom";
interface When { freq: Freq; time: string; day: string; cron: string }

export function parseWhen(cron: string): When {
  const m = /^(\d{1,2}) (\d{1,2}) (\*|\d{1,2}) \* (\*|1-5|[0-6])$/.exec(cron);
  if (!m || (m[3] !== "*" && m[4] !== "*")) return { freq: "custom", time: "09:00", day: "1", cron };
  return { freq: m[4] === "1-5" ? "workdays" : m[4] !== "*" ? "weekly" : m[3] !== "*" ? "monthly" : "daily", time: m[2].padStart(2, "0") + ":" + m[1].padStart(2, "0"), day: m[4] !== "*" && m[4] !== "1-5" ? m[4] : m[3] !== "*" ? m[3] : "1", cron };
}
function cronOf(w: When): string {
  if (w.freq === "custom") return w.cron.trim().split(/\s+/).join(" ");
  const [h, m] = w.time.split(":").map(Number);
  return `${m || 0} ${h || 0} ${w.freq === "monthly" ? w.day : "*"} * ${w.freq === "workdays" ? "1-5" : w.freq === "weekly" ? w.day : "*"}`;
}
/** 星期几，0 是周日。2023-01-01 是周日。 */
const weekday = (d: number) => new Intl.DateTimeFormat(lang(), { weekday: "long", timeZone: "UTC" }).format(Date.UTC(2023, 0, 1 + d));
/** 把 cron 写成人话；认不出的照原样。 */
export function whenLabel(cron: string): string {
  const w = parseWhen(cron);
  if (w.freq === "custom") return cron;
  const time = w.time;
  return w.freq === "daily" ? tr("每天 {time}", { time }) : w.freq === "workdays" ? tr("工作日 {time}", { time }) : w.freq === "weekly" ? tr("每{day} {time}", { day: weekday(Number(w.day)), time }) : tr("每月 {day} 日 {time}", { day: w.day, time });
}

export function TasksDialog({ b, onClose, onRan }: { b: BotCard; onClose: () => void; onRan: () => void }) {
  const t = useT();
  const nav = useNavigate();
  const [list, setList] = useState<BotTask[] | null>(null);
  const [edit, setEdit] = useState<BotTask | "new" | null>(null);
  const [busy, setBusy] = useState("");
  const load = useCallback(() => api.botTasks(b.host, b.profile).then((r) => { setList(r.tasks); return r.tasks; }).catch((e) => { fail(e); return null; }), [b.host, b.profile]);
  useEffect(() => { load().then((r) => { if (r && !r.length) setEdit("new"); }); }, [load]);
  const act = async (id: string, f: () => Promise<unknown>) => {
    setBusy(id);
    try { await withVerify(f); await load(); return true; } catch (e) { if (!(e instanceof VerifyCancelled)) fail(e); return false; } finally { setBusy(""); }
  };
  const remove = async (x: BotTask) => {
    if (await askConfirm(t("删除这件定时工作？已经做过的留在聊天里。") + "\n\n" + x.task, { confirmLabel: t("删除"), danger: true })) act(x.id, () => api.deleteBotTask(b.host, b.profile, x.id));
  };
  const run = async (x: BotTask) => {
    setBusy(x.id);
    try { const r = await api.scheduleRun(x.id); onRan(); onClose(); await afterSubmit(nav, [r.request], { stay: true }); } catch (e) { fail(e); setBusy(""); }
  };
  if (edit) return <TaskForm b={b} x={edit === "new" ? null : edit} first={!list?.length} onBack={() => (list?.length ? setEdit(null) : onClose())} onClose={onClose} onSaved={() => { setEdit(null); load(); }} />;
  return (
    <Modal wide title={t("{name} 的定时工作", { name: b.name })} onClose={onClose} footer={<><button className="btn" onClick={onClose}>{t("关闭")}</button><button className="btn primary" onClick={() => setEdit("new")}><Plus />{t("加一件")}</button></>}>
      {!list ? <span className="muted">{t("加载中…")}</span> : (
        <div className="bt-list">
          {list.map((x) => (
            <div key={x.id} className={"bt-item" + (x.enabled ? "" : " off")}>
              <div className="bt-text">
                <b><CalendarClock size={14} />{whenLabel(x.cron)}</b>
                <p>{x.task}</p>
                <span className="muted">{!x.enabled ? t("已停用") : x.problem ? ts(x.problem) : x.next ? t("下次 {at}", { at: stamp(x.next) }) : ""}{x.tz !== timeZone() && <> · {x.tz}</>}</span>
                {!!x.failing && x.failing > 0 && <span className="bt-bad"><TriangleAlert size={13} />{x.failing > 1 ? t("连续失败 {n} 次", { n: x.failing }) : t("上次没有成功")}</span>}
              </div>
              <button role="switch" aria-checked={x.enabled} aria-label={t("启用@@开关")} className={"switch" + (x.enabled ? " on" : "")} disabled={!!busy} onClick={() => act(x.id, () => api.saveBotTask(b.host, b.profile, x.id, { task: x.task, cron: x.cron, tz: x.tz, enabled: !x.enabled }))}><span /></button>
              <div className="bt-act">
                <button className="btn ghost sm" disabled={!!busy || !x.enabled} onClick={() => run(x)}><Play />{t("马上做一次")}</button>
                <button className="btn ghost sm" disabled={!!busy} onClick={() => setEdit(x)}><Pencil />{t("修改")}</button>
                <button className="btn ghost sm" disabled={!!busy} onClick={() => remove(x)}><Trash2 />{t("删除")}</button>
              </div>
            </div>
          ))}
        </div>
      )}
    </Modal>
  );
}

function TaskForm({ b, x, first, onBack, onClose, onSaved }: { b: BotCard; x: BotTask | null; first: boolean; onBack: () => void; onClose: () => void; onSaved: () => void }) {
  const t = useT();
  const [task, setTask] = useState(x?.task ?? "");
  const [w, setW] = useState<When>(() => parseWhen(x?.cron ?? "0 9 * * *"));
  const [busy, setBusy] = useState(false);
  const save = async () => {
    setBusy(true);
    try {
      await withVerify(() => api.saveBotTask(b.host, b.profile, x?.id ?? "", { task: task.trim(), cron: cronOf(w), tz: x?.tz ?? timeZone(), enabled: x?.enabled ?? true }));
      toast(t("已保存"));
      onSaved();
    } catch (e) { if (!(e instanceof VerifyCancelled)) fail(e); } finally { setBusy(false); }
  };
  const freqs: [Freq, string][] = [["daily", t("每天")], ["workdays", t("工作日")], ["weekly", t("每周")], ["monthly", t("每月")], ["custom", t("自己写")]];
  const ideas = [t("整理今天和你负责的事有关的新消息，挑 5 条最要紧的，每条一句话。"), t("看看昨天聊到的事还有哪些没做完，列一张今天的清单。")];
  return (
    <Modal wide title={x ? t("修改定时工作") : t("{name} 的定时工作", { name: b.name })} onClose={onClose}
      footer={<><button className="btn" onClick={onBack}>{first ? t("取消") : t("返回")}</button><button className="btn primary" disabled={busy || !task.trim()} onClick={save}><Check />{t("保存")}</button></>}>
      <div className="col" style={{ gap: 16 }}>
        <div className="field"><label htmlFor="bt-task">{t("到点让它做什么")}</label>
          <textarea id="bt-task" className="textarea" rows={4} maxLength={4000} value={task} onChange={(e) => setTask(e.target.value)} placeholder={t("写清楚要做什么、从哪里看、结果要什么样")} />
          {!task && !x && <div className="bt-ideas">{ideas.map((s) => <button key={s} type="button" onClick={() => setTask(s)}>{s}</button>)}</div>}
        </div>
        <div className="field"><span className="label">{t("什么时候")}</span>
          <div className="bt-when">
            <div className="tune-levels bt-freq" role="radiogroup" aria-label={t("什么时候")}>
              {freqs.map(([v, label]) => <button key={v} type="button" role="radio" aria-checked={w.freq === v} className={w.freq === v ? "on" : ""} onClick={() => setW({ ...w, freq: v, day: "1", cron: v === "custom" && w.freq !== "custom" ? cronOf(w) : w.cron })}>{label}</button>)}
            </div>
            {w.freq === "custom" ? <input className="input mono" value={w.cron} onChange={(e) => setW({ ...w, cron: e.target.value })} spellCheck={false} aria-label="cron" />
              : <div className="bt-time">
                {w.freq === "weekly" && <Select value={w.day} onChange={(day) => setW({ ...w, day })} options={[1, 2, 3, 4, 5, 6, 0].map((d) => ({ value: String(d), label: weekday(d) }))} />}
                {w.freq === "monthly" && <Select value={w.day} onChange={(day) => setW({ ...w, day })} options={Array.from({ length: 28 }, (_, i) => ({ value: String(i + 1), label: t("{n} 日", { n: i + 1 }) }))} />}
                <TimeField value={w.time} onChange={(time) => setW({ ...w, time })} label={t("时间")} />
              </div>}
            {w.freq === "custom" && <span className="hint">{t("五段式 cron：分 时 日 月 周。")}</span>}
          </div>
        </div>
        <span className="hint">{t("时间按 {tz} 算。保存时要验证一次身份，保存就是批准，以后到点它自己做，结果发在聊天里。", { tz: x?.tz ?? timeZone() })}</span>
      </div>
    </Modal>
  );
}

// ---------- 群 ----------

const MAX_GROUP = 40;

export function GroupDialog({ people, onClose, onOpen }: { people: Person[]; onClose: () => void; onOpen: (peers: Person["peers"], name: string, here: () => boolean) => Promise<void> }) {
  const t = useT();
  const [picked, setPicked] = useState<string[]>([]);
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const list = people.filter((p) => !isGroup(p) && !p.gone);
  const chosen = list.filter((p) => picked.includes(p.key));
  const flip = (k: string) => setPicked((o) => (o.includes(k) ? o.filter((x) => x !== k) : o.length < 20 ? [...o, k] : o));
  const here = useRef(true); // 起群名的时候点了取消，就不进那个群
  useEffect(() => { here.current = true; return () => { here.current = false; }; }, []);
  const start = async () => { setBusy(true); await onOpen(chosen.map((p) => p.peers[0]), name.trim(), () => here.current); setBusy(false); };
  // 重名的写上主机和第几个，和左边名单一样
  const whereOf = (p: Person) => (list.some((x) => x !== p && x.name === p.name) ? p.peers[0].host + nthOf(p.key, people) : "");
  return (
    <Modal title={t("新建群聊")} onClose={onClose}
      footer={<><button className="btn" onClick={onClose}>{t("取消")}</button><button className="btn primary" disabled={busy || picked.length < 2} onClick={start}>{t("开始聊")}{picked.length > 1 && <span className="btn-n">{picked.length}</span>}</button></>}>
      <span className="hint">{t("选两个以上。你说一句大家都回答，@ 谁就只有谁回答。")}</span>
      <GroupNameField value={name} onChange={setName} members={chosen.map((p) => p.name).join(t("、"))} />
      <div className="grp-list" role="group" aria-label={t("新建群聊")}>
        {list.map((p) => {
          const on = picked.includes(p.key);
          return (
            <button key={p.key} type="button" role="checkbox" aria-checked={on} className={"grp-row" + (on ? " on" : "")} onClick={() => flip(p.key)}>
              <SlotFace s={p.slots[0] ?? p.peers[0]} px={34} />
              <span className="grp-text"><b>{p.name}</b><span>{[whereOf(p), p.duty].filter(Boolean).join(" · ") || p.peers[0].host}</span></span>
              <i className="grp-tick" aria-hidden>{on && <Check size={13} strokeWidth={3} />}</i>
            </button>
          );
        })}
      </div>
    </Modal>
  );
}

function GroupNameField({ value, onChange, members, focus }: { value: string; onChange: (v: string) => void; members: string; focus?: boolean }) {
  const t = useT();
  return (
    <label className="field grp-name">
      <span>{t("群名")} <span className="muted">{t("可以不填，不填就写成员的名字")}</span></span>
      <input className="input" value={value} maxLength={MAX_GROUP} placeholder={members || t("比如：周末去哪儿玩")} autoComplete="off" autoFocus={focus} onChange={(e) => onChange(e.target.value)} />
    </label>
  );
}

/** 群名和成员：改名字，看里面有谁。里面有智能体已经删掉的群只能看。 */
export function MembersDialog({ p, people, onClose, onSaved }: { p: Person; people: Person[]; onClose: () => void; onSaved: () => void }) {
  const t = useT();
  const was = p.members ? p.name : "";
  const [name, setName] = useState(was);
  const [busy, setBusy] = useState(false);
  const rows = p.peers.map((x) => { const s = p.slots.find((y) => slotKey(y) === slotKey(x)); return { x, s, name: slotName(s ?? x) }; });
  const save = async (e?: FormEvent) => {
    e?.preventDefault();
    if (name.trim() === was) return onClose();
    setBusy(true);
    try { await api.nameGroup(p.peers, name.trim()); onSaved(); } catch (err) { fail(err); setBusy(false); }
  };
  return (
    <Modal title={t("群名和成员")} onClose={onClose}
      footer={p.gone ? <button className="btn primary" onClick={onClose}>{t("关闭")}</button> : <><button className="btn" onClick={onClose}>{t("取消")}</button><button className="btn primary" disabled={busy} onClick={() => save()}>{t("保存")}</button></>}>
      {!p.gone && <form onSubmit={save}><GroupNameField value={name} onChange={setName} members={rows.map((r) => r.name).join(t("、"))} focus /></form>}
      <div className="grp-list">
        {rows.map(({ x, s, name }) => (
          <div key={slotKey(x)} className="grp-row still">
            <SlotFace s={s ?? x} px={34} />
            <span className="grp-text"><b>{name}</b><span>{s ? [s.card?.duty, x.host + (rows.some((r) => r.x !== x && r.name === name) ? nthOf(slotKey(x), people) : "")].filter(Boolean).join(" · ") : t("已删除")}</span></span>
          </div>
        ))}
      </div>
    </Modal>
  );
}
