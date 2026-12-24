// 助手团队：给每台主机上的 AI 编程助手登记一张卡片（名字、职责、角色、工作目录、长期指示），再指定一个主 Agent。
// 主 Agent（一个 MCP 令牌，可以在任何能访问面板的主机上）多几样工具：看有哪些助手、看主机概况、把任务交给助手、收结果。
// 交出去的任务照常判级、审批、审计；这一页只管设定和展示，改动都要所有者当场验证。各助手的记忆留在它自己那里，这里只读显示。
import { useEffect, useMemo, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { BookOpen, Crown, Pencil, Plus, Trash2, Users } from "lucide-react";
import { cached, remember } from "../cache";
import { api, type AgentCard, type BotCard, type CrewDispatch, type CrewInfo, type CrewRole } from "../api";
import { fail, toast, useStore } from "../store";
import { Modal, StateBadge, ago, stamp } from "../ui";
import { Select } from "../controls";
import { askConfirm } from "../dialogs";
import { VerifyCancelled, withVerify } from "../verify";
import { useT } from "../i18n";
import { AgentFace, agents, type AgentID } from "./agentmeta";
import { botID } from "./BotEditor";
import { BotFace, faceColor, type Mood } from "./BotFace";
import { botEditURL, BotNew, BotTile } from "./BotTeam";
import { CrewCard } from "./CrewCard";
import type { HostCrew } from "./Agents";

const roles: { id: CrewRole; name: string; hint: string }[] = [
  { id: "general", name: "通用", hint: "按主 Agent 交代的权限做事" },
  { id: "dev", name: "开发", hint: "可以改工作目录里的文件" },
  { id: "review", name: "审查", hint: "只读：看改动、指出问题" },
  { id: "qa", name: "答疑", hint: "只读：回答问题、查原因" },
];
export const roleName = (r: CrewRole) => roles.find((x) => x.id === r)?.name ?? r;
export const title = (kind: string) => agents.find((a) => a.id === kind)?.title ?? kind;

/** 一个能交任务的助手：主机上检测到的，加上登记过、现在没检测到的。
 * instance 是应用市场装的实例名（主 Agent 的令牌按它命名）；container 非空表示容器版，任务在这个容器里运行；
 * provider、model 是在面板上给它配的模型供应商和模型（自己登录的不知道）；profile、face 只有智能体才有。 */
export interface Slot { host: string; kind: AgentID; card?: AgentCard; seen: boolean; instance?: string; container?: string; provider?: string; model?: string; profile?: string; face?: string }

/** 一个助手的编号：主机/种类，智能体再加上它的编号。和服务端的 peerKey 一致。 */
export const slotKey = (s: { host: string; kind: string; profile?: string }) => s.host + "/" + s.kind + (s.profile ? "/" + s.profile : "");

/** 能聊天的智能体，按名字排。 */
export const botSlots = (bots: BotCard[] | undefined): Slot[] => (bots ?? []).filter((b) => b.ready).sort((a, b) => a.name.localeCompare(b.name))
  .map((b) => ({ host: b.host, kind: "hermes", profile: b.profile, face: b.face, container: b.container, card: b, seen: true, provider: b.provider, model: b.model }));

/** 头像：智能体用它自己的，其他助手用官方标志。px 直接给边长（像素）；给了 mood 才会动，给了 follow 会看向指针。 */
export function SlotFace({ s, size = "sm", px, mood, follow }: { s: { kind: string; profile?: string; face?: string }; size?: "sm" | "xs"; px?: number; mood?: Mood; follow?: boolean }) {
  return s.profile ? <BotFace face={s.face} size={px ?? (size === "sm" ? 28 : 18)} live={!!mood} follow={follow} mood={mood} className="agent-face-bot" /> : <AgentFace id={s.kind as AgentID} size={size} px={px} busy={mood === "busy"} />;
}
export const slotColor = (s: { kind: string; profile?: string; face?: string }) => (s.profile ? faceColor(s.face) : agents.find((a) => a.id === s.kind)?.color ?? "var(--primary)");

/** 列出所有能交任务的助手：登记过的排前面，再按主机、种类。 */
export function slotsOf(crews: Record<string, HostCrew>, cards: AgentCard[] | undefined): Slot[] {
  const m = new Map<string, Slot>();
  for (const [host, c] of Object.entries(crews)) {
    for (const a of c.agents) {
      const meta = agents.find((x) => x.id === a.id);
      if (!meta?.task) continue;
      m.set(host + "/" + a.id, { host, kind: a.id, seen: true, instance: a.instance, container: a.docker ? a.instance : undefined, provider: a.provider, model: a.model });
    }
  }
  for (const card of cards ?? []) {
    const k = card.host + "/" + card.kind;
    const seen = m.get(k);
    m.set(k, { host: card.host, kind: card.kind as AgentID, card, seen: !!seen, instance: seen?.instance, container: seen ? seen.container : card.container || undefined, provider: seen?.provider, model: seen?.model });
  }
  return [...m.values()].sort((a, b) => Number(!!b.card) - Number(!!a.card) || a.host.localeCompare(b.host) || a.kind.localeCompare(b.kind));
}

/** 一键接入时给实例签发的 MCP 令牌名（和网关的 mcpTokenNameFor 一致）：主机名.实例名，不合规的字符换成短横线，最长 40 个字符。 */
export const tokenNameOf = (host: string, instance: string) => (host + "." + instance).replace(/[^A-Za-z0-9._-]/g, "-").slice(0, 40);

export const readOnlyRole = (r?: CrewRole) => r === "review" || r === "qa";

export function CrewTeam({ crews, checking, info, lost, setInfo }: { crews: Record<string, HostCrew>; checking: boolean; info: CrewInfo | null; lost: boolean; setInfo: (r: CrewInfo) => void }) {
  const t = useT();
  const owner = useStore((s) => s.boot?.user?.role === "owner");
  const [editing, setEditing] = useState<Slot | null>(null);
  const [memory, setMemory] = useState<Slot | null>(null);
  const [picking, setPicking] = useState(false);
  const slots = useMemo(() => slotsOf(crews, info?.cards), [crews, info]);

  const busy = useMemo(() => {
    const n: Record<string, number> = {};
    for (const d of info?.dispatches ?? []) if (d.state === "pending" || d.state === "running") n[slotKey(d)] = (n[slotKey(d)] ?? 0) + 1;
    return n;
  }, [info]);

  const whole = !checking;
  useEffect(() => { if (whole) remember("crew:whole", true); }, [whole]);
  const listed = whole || !!cached("crew:whole"); // 各台主机都查过一遍了，能列“还没登记的助手”

  if (!info) return <div className="card"><div className="empty">{lost ? t("读取失败") : t("加载中…")}</div></div>;
  const bots = info.bots;
  const cards = slots.filter((s) => s.card);
  const lead = leadSlot(slots, info.main);
  const isLead = (s: Slot) => !!lead && slotKey(s) === slotKey(lead);
  const tile = (s: Slot) => (
    <CrewTile key={slotKey(s)} slot={s} owner={owner} lead={isLead(s)} checking={checking} active={busy[slotKey(s)] ?? 0} onEdit={() => setEditing(s)} onMemory={() => setMemory(s)} />
  );

  return (
    <div className="card crew">
      <div className="card-head crew-head">
        <Users size={16} />
        <h2>{t("团队")}</h2>
        <span className="muted num">{bots.length + cards.length || ""}</span>
        <div className="grow" />
        <button className={"crew-main" + (info.main ? " on" : "")} onClick={() => owner && setPicking(true)} disabled={!owner}
          title={owner ? t("指定或更换主 Agent") : t("只有所有者能指定主 Agent")}>
          <Crown size={14} />
          <span className="crew-main-label">{t("主 Agent")}</span>
          <span className="mono crew-main-name">{info.main ? info.main.name : t("未指定")}</span>
        </button>
        {owner && bots.length > 0 && <Link className="btn sm primary crew-new" to={botEditURL()}><Plus />{t("新建智能体")}</Link>}
      </div>
      <div className="card-body col" style={{ gap: 14 }}>
        <span className="dim crew-lede">{t("你建的智能体和装在主机上的助手都在这里，都能单独聊。主 Agent 按各自的职责把事情交给它们，没有合适的就自己做；交出去的任务照常判级，要不要等你批准看主 Agent 的档位。")}</span>
        {/* 主 Agent 排最前，然后是智能体，再是主机上的助手 */}
        {bots.length + cards.length > 0 && (
          <div className="crew-grid">
            {cards.filter(isLead).map(tile)}
            {bots.map((b) => <BotTile key={botID(b)} b={b} owner={owner} active={busy[b.host + "/hermes/" + b.profile] ?? 0} setInfo={setInfo} />)}
            {cards.filter((s) => !isLead(s)).map(tile)}
          </div>
        )}
        {owner && !bots.length && <BotNew />}
        {/* 各台主机逐台查：头一次等查完再一起列出来，免得按钮一个个往外冒 */}
        {(!slots.length || (!listed && cards.length < slots.length)) && <span className="hint">{checking ? t("正在查看各台主机上的助手…") : t("还没检测到能交任务的助手。先在“应用”里给主机装上 Claude Code、Codex 这类命令行助手。")}</span>}
        {cards.length < slots.length && listed && (
          <div className="crew-spare">
            <span className="crew-spare-title">{cards.length ? t("还没登记的助手") : t("检测到这些助手，登记后主 Agent 才能把任务交给它们")}</span>
            <div className="crew-chips">
              {slots.filter((s) => !s.card).map((s) => (
                <button key={slotKey(s)} className="crew-chip" disabled={!owner} onClick={() => setEditing(s)}
                  title={owner ? t("登记 {host} 上的 {agent}", { host: s.host, agent: title(s.kind) }) : title(s.kind)}>
                  <AgentFace id={s.kind} size="xs" /><span className="mono">{s.host}</span>{owner && <Plus size={12} />}
                </button>
              ))}
            </div>
          </div>
        )}
        {info.dispatches.length > 0 && <DispatchList list={info.dispatches} bots={info.bots} />}
      </div>
      {editing && <CardDialog slot={editing} lead={isLead(editing)} onClose={() => setEditing(null)} onSaved={(r) => { setInfo(r); setEditing(null); }} />}
      {memory && <MemoryDialog slot={memory} onClose={() => setMemory(null)} />}
      {picking && <MainDialog info={info} slots={slots} onClose={() => setPicking(false)} onSaved={(r) => { setInfo(r); setPicking(false); }} />}
    </div>
  );
}

function CrewTile({ slot, owner, lead, checking, active, onEdit, onMemory }: { slot: Slot; owner: boolean; lead: boolean; checking: boolean; active: number; onEdit: () => void; onMemory: () => void }) {
  const t = useT();
  const nav = useNavigate();
  const c = slot.card!;
  return (
    <CrewCard name={c.name} title={t("和 {name} 聊", { name: c.name })} onOpen={() => nav("/agents?with=" + encodeURIComponent(slotKey(slot)))}
      face={<span className="p-face"><AgentFace id={slot.kind} px={48} />{lead && <LeadMark />}</span>}
      badge={<span className="badge neutral">{t(roleName(c.role))}</span>}
      text={c.duty || <span className="muted">{t("没写职责")}</span>}
      meta={active > 0 ? <span className="crew-busy"><span className="dot pulse" />{t("{n} 件进行中", { n: active })}</span>
        : <span>{slot.host} · {slot.seen || checking ? title(slot.kind) : t("这台主机上没检测到")}{c.dir && <span className="mono crew-card-dir">{c.dir}</span>}</span>}
      menu={[owner && { icon: Pencil, label: t("设定"), act: onEdit }, { icon: BookOpen, label: t("它的记忆"), act: onMemory }]} />
  );
}

function DispatchList({ list, bots }: { list: CrewDispatch[]; bots: BotCard[] }) {
  const t = useT();
  const [all, setAll] = useState(false);
  const shown = all ? list : list.slice(0, 5);
  return (
    <div className="crew-log">
      <div className="section-title">{t("主 Agent 交出去的任务")}</div>
      {shown.map((d) => (
        <Link key={d.id} to={"/requests/" + d.requestId} className="crew-log-row">
          <SlotFace s={{ ...d, face: bots.find((b) => b.host === d.host && b.profile === d.profile)?.face }} size="xs" />
          <span className="crew-log-who">{d.card}</span>
          <span className="crew-log-task">{d.task}</span>
          {d.state && <StateBadge state={d.state} />}
          <span className="muted crew-log-at">{ago(d.at)}</span>
        </Link>
      ))}
      {list.length > 5 && <button className="btn ghost sm" onClick={() => setAll((v) => !v)}>{all ? t("收起") : t("显示全部 {n} 个", { n: list.length })}</button>}
    </div>
  );
}

function CardDialog({ slot, lead, onClose, onSaved }: { slot: Slot; lead: boolean; onClose: () => void; onSaved: (r: CrewInfo) => void }) {
  const t = useT();
  const c = slot.card;
  const [name, setName] = useState(c?.name ?? title(slot.kind));
  const [role, setRole] = useState<CrewRole>(c?.role ?? "general");
  const [duty, setDuty] = useState(c?.duty ?? "");
  const [dir, setDir] = useState(c?.dir ?? "");
  const [notes, setNotes] = useState(c?.notes ?? "");
  const [busy, setBusy] = useState(false);
  const run = async (go: () => Promise<CrewInfo>, done: string) => {
    setBusy(true);
    try { onSaved(await withVerify(go)); toast(done); } catch (e) { if (!(e instanceof VerifyCancelled)) fail(e); } finally { setBusy(false); }
  };
  const save = () => run(() => api.saveCrewCard({ host: slot.host, kind: slot.kind, name: name.trim(), role, duty: duty.trim(), dir: slot.container ? "" : dir.trim(), container: slot.container, notes: notes.trim() }), t("已保存"));
  const remove = async () => {
    if (!(await askConfirm(t("删除 {name} 的卡片？主 Agent 之后不能再把任务交给它；它自己的记忆和文件不受影响。", { name: c!.name })))) return;
    run(() => api.deleteCrewCard(slot.host, slot.kind), t("已删除"));
  };
  return (
    <Modal title={c ? t("设定 {name}", { name: c.name }) : t("登记助手")} onClose={onClose} footer={<>
      {c && !lead && <button className="btn danger" disabled={busy} onClick={remove} style={{ marginRight: "auto" }}><Trash2 />{t("删除")}</button>}
      <button className="btn" onClick={onClose}>{t("取消")}</button>
      <button className="btn primary" disabled={busy || !name.trim() || !slot.container && !dir.trim().startsWith("/")} onClick={save}>{t("保存")}</button>
    </>}>
      <div className="row crew-dlg-head" style={{ gap: 12 }}>
        <AgentFace id={slot.kind} />
        <div className="grow" style={{ minWidth: 0 }}>
          <div style={{ fontWeight: 600 }}>{title(slot.kind)}</div>
          <div className="muted mono" style={{ fontSize: 12.5 }}>{slot.host}</div>
        </div>
      </div>
      <div className="field">
        <label htmlFor="crew-name">{t("名字")}</label>
        <input id="crew-name" className="input" value={name} maxLength={40} onChange={(e) => setName(e.target.value)} />
      </div>
      <div className="field">
        <label>{t("角色")}</label>
        <div className="seg crew-roles" role="radiogroup" aria-label={t("角色")}>
          {roles.map((r) => <button key={r.id} role="radio" aria-checked={role === r.id} className={role === r.id ? "on" : ""} onClick={() => setRole(r.id)}>{t(r.name)}</button>)}
        </div>
        <span className="hint">{t(roles.find((r) => r.id === role)!.hint)}</span>
      </div>
      <div className="field">
        <label htmlFor="crew-duty">{t("职责")}</label>
        <textarea id="crew-duty" className="textarea" rows={2} maxLength={300} value={duty} onChange={(e) => setDuty(e.target.value)}
          placeholder={t("一两句话，主 Agent 靠它挑人。比如：面板的前端和样式")} />
      </div>
      {slot.container ? (
        <div className="field">
          <label>{t("工作目录")}</label>
          <span className="hint">{t("容器版在容器 {name} 里运行，碰不到主机上的文件，不用工作目录。", { name: slot.container })}</span>
        </div>
      ) : (
        <div className="field">
          <label htmlFor="crew-dir">{t("工作目录")}</label>
          <input id="crew-dir" className="input mono" value={dir} onChange={(e) => setDir(e.target.value)} placeholder="/srv/app" />
          <span className="hint">{t("这台主机上的绝对路径。主 Agent 交任务时可以另指定。")}</span>
        </div>
      )}
      <div className="field">
        <label htmlFor="crew-notes">{t("长期指示")}</label>
        <textarea id="crew-notes" className="textarea" rows={3} maxLength={1000} value={notes} onChange={(e) => setNotes(e.target.value)}
          placeholder={t("每次交任务都会带上。比如：改动前先说明计划；不要碰生产数据库")} />
      </div>
    </Modal>
  );
}

/** 主 Agent 的标记：一顶斜戴在头像框上的小皇冠，三个尖上各悬一颗圆点，底边顺着头像的弧度。Aleph 里是同一顶，要改两边一起改。 */
export function LeadMark() {
  const t = useT();
  return (
    <svg className="lead-mark" viewBox="0 0 32 28" role="img" aria-label={t("主 Agent")} data-tip={t("主 Agent")}>
      <path d="M6 23.6 4.4 12.4Q8.4 16.6 11.4 15.8 14.6 14.8 16 9 17.4 14.8 20.6 15.8 23.6 16.6 27.6 12.4L26 23.6Q16 19 6 23.6z" />
      <circle cx="3.6" cy="7.2" r="1.9" /><circle cx="16" cy="3.4" r="2.2" /><circle cx="28.4" cy="7.2" r="1.9" />
    </svg>
  );
}

/** 主 Agent 是哪台主机上的哪个助手：所有者指定时填的优先；没填时按一键接入的令牌名（主机.实例）去对。 */
export function leadSlot(slots: Slot[], main: CrewInfo["main"] | undefined): Slot | undefined {
  if (!main) return undefined;
  if (main.host && main.kind) return slots.find((s) => s.host === main.host && s.kind === main.kind);
  return slots.find((s) => s.instance && tokenNameOf(s.host, s.instance) === main.name);
}
/** 会话里用的主 Agent：还在查主机上装了什么、或者那台主机离线时，先按指定的那个显示，免得一会儿说“没对上”一会儿又有了。 */
export function leadNow(slots: Slot[], main: CrewInfo["main"] | undefined, checking: boolean, offline: (host: string) => boolean): Slot | undefined {
  const s = leadSlot(slots, main);
  if (s?.seen) return s;
  if (!main?.host || !main.kind || !(checking || offline(main.host))) return undefined;
  return s ?? { host: main.host, kind: main.kind as AgentID, seen: false };
}

export function MainDialog({ info, slots, onClose, onSaved }: { info: CrewInfo; slots: Slot[]; onClose: () => void; onSaved: (r: CrewInfo) => void }) {
  const t = useT();
  const sk = (s: Slot) => s.host + "/" + s.kind;
  const guess = (n: string) => { const s = slots.find((x) => x.instance && tokenNameOf(x.host, x.instance) === n); return s ? sk(s) : ""; };
  const [name, setName] = useState(info.main?.name ?? info.tokens[0] ?? "");
  const [where, setWhere] = useState(info.main?.host ? info.main.host + "/" + info.main.kind : guess(info.main?.name ?? info.tokens[0] ?? ""));
  const [busy, setBusy] = useState(false);
  const pick = (n: string) => { setName(n); setWhere(guess(n)); };
  const before = (info.main?.name ?? "") + "|" + (info.main?.host ? info.main.host + "/" + info.main.kind : "");
  const save = async () => {
    setBusy(true);
    const [host, kind] = where ? where.split("/") : ["", ""];
    try { onSaved(await withVerify(() => api.setCrewMain(name, host, kind))); toast(t("主 Agent 已设为 {name}", { name })); }
    catch (e) { if (!(e instanceof VerifyCancelled)) fail(e); } finally { setBusy(false); }
  };
  return (
    <Modal title={info.main ? t("替换主 Agent") : t("指定主 Agent")} onClose={onClose} footer={<>
      <button className="btn" onClick={onClose}>{t("取消")}</button>
      <button className="btn primary" disabled={busy || !name || name + "|" + where === before} onClick={save}>{info.main && name !== info.main.name ? t("替换") : t("保存")}</button>
    </>}>
      <span className="dim">{t("主 Agent 是一个接入了 Hostower MCP 的助手，可以在任何一台能打开面板的机器上。它能看到助手团队和主机概况，把任务交给合适的助手、收结果；同时最多 {a} 件、每小时最多 {b} 件。换人以后旧的马上失去这些工具，交出去的任务和结果新的主 Agent 都看得到。主 Agent 只能替换，不能删除。", { a: info.limits.active, b: info.limits.perHour })}</span>
      <div className="field">
        <label>{t("用哪个令牌")}</label>
        <Select value={name} onChange={pick} mono options={info.tokens.map((n) => ({ value: n, label: n }))} />
        {info.tokens.length === 0 && <span className="hint">{t("还没有 MCP 令牌。在“应用 → 已安装”里把助手连接到 Hostower，或者在“设置 → 安全 → MCP 接入”签发一个。")}</span>}
      </div>
      {name && (
        <div className="field">
          <label>{t("它是哪个助手")}</label>
          <Select value={where} onChange={setWhere} options={[{ value: "", label: t("不在面板管理的主机上") }, ...slots.filter((s) => s.seen).map((s) => ({ value: sk(s), label: s.host + " · " + title(s.kind) + (s.container ? " · " + t("容器版") : "") }))]} />
          <span className="hint">{t("选了以后，在网页上派的任务默认交给它；不在面板管理的主机上的主 Agent，只能在它那边直接跟它说。")}</span>
        </div>
      )}
      {info.main && <span className="hint">{t("现在是 {name}，{by} 于 {at} 指定", { name: info.main.name, by: info.main.by, at: stamp(info.main.at) })}</span>}
    </Modal>
  );
}

function MemoryDialog({ slot, onClose }: { slot: Slot; onClose: () => void }) {
  const t = useT();
  const [files, setFiles] = useState<string[] | null>(null);
  const [err, setErr] = useState("");
  const [cur, setCur] = useState("");
  const [text, setText] = useState<string | null>(null);
  useEffect(() => {
    api.crewMemory(slot.host, slot.kind).then((r) => { setFiles(r.files); if (r.files[0]) setCur(r.files[0]); }).catch((e) => setErr(String(e?.message ?? e)));
  }, [slot]);
  useEffect(() => {
    if (!cur) return;
    setText(null);
    api.readFile(slot.host, cur).then((r) => setText(r.binary ? t("（不是文本文件）") : (r.content ?? "") + (r.truncated ? "\n…" : ""))).catch((e) => setText(String(e?.message ?? e)));
  }, [cur, slot, t]);
  const short = (f: string) => f.replace(/^\/(home\/[^/]+|root)\//, "~/");
  return (
    <Modal wide title={t("{name} 的记忆", { name: slot.card?.name ?? title(slot.kind) })} onClose={onClose} footer={<button className="btn" onClick={onClose}>{t("关闭")}</button>}>
      <span className="hint">{t("这是助手自己的记忆功能写下的文件，面板只读显示，不复制、不合并。要改就让它自己改，或者在“文件”里编辑。")}</span>
      {err ? <div className="note warn"><span>{err}</span></div>
        : files === null ? <span className="muted">{t("加载中…")}</span>
        : files.length === 0 ? <span className="muted">{t("{host} 上没找到 {agent} 的记忆文件。", { host: slot.host, agent: title(slot.kind) })}</span>
        : (
          <div className="crew-mem">
            <div className="crew-mem-list" role="listbox" aria-label={t("记忆文件")}>
              {files.map((f) => <button key={f} role="option" aria-selected={f === cur} className={"mono" + (f === cur ? " on" : "")} title={f} onClick={() => setCur(f)}>{short(f)}</button>)}
            </div>
            <pre className="code crew-mem-text">{text ?? t("加载中…")}</pre>
          </div>
        )}
    </Modal>
  );
}
