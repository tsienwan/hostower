// 谁当主 Agent：从智能体和主机上的助手里挑一个，挑好当场验证。
// 主机上的助手自己接入过 Hostower，选了马上换；智能体要先由面板接上（一条普通请求），接好才换，原来的在这之前照常用。
// 所以选智能体以后弹窗就地换成进度：等批准、正在接、没接上都在这里说清楚，关掉再打开还是接着看。
import { useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { Check, ChevronDown, ChevronRight, KeyRound, MessageCircle, Plus, RotateCcw, TriangleAlert } from "lucide-react";
import { api, type BotCard, type CrewInfo } from "../api";
import { fail, toast, useStore } from "../store";
import { Modal, stamp } from "../ui";
import { Select } from "../controls";
import { afterSubmit, approveHere, canApproveHere } from "../quick";
import { VerifyCancelled, withVerify } from "../verify";
import { ts, useT } from "../i18n";
import { LeadMark, SlotFace, botSlots, leadSlot, slotKey, title, tokenNameOf, type Slot } from "./AgentCrew";
import { BotFace } from "./BotFace";
import { botChatURL, botEditURL } from "./BotTeam";

/** 能接入 Hostower 的 MCP、当得了主 Agent 的几种助手，数越大越合适：会拆任务、会调用工具的排前面。 */
export const leadFit: Record<string, number> = { claude: 40, codex: 34, hermes: 26, openclaw: 22 };

/** 正在接的那个智能体；接好了、没接过都是空的。 */
export const nextBot = (info: CrewInfo | null | undefined): BotCard | undefined => info?.bots.find((b) => b.host === info.next?.host && b.profile === info.next?.profile);
export const nextOpen = (info: CrewInfo | null | undefined) => info?.next?.state === "pending" || info?.next?.state === "running";

/** first 是打开时就选好的那一个；match 表示现在的主 Agent 还不知道是哪台主机上的，直接打开令牌那一页去对。 */
export function MainDialog({ info, slots, first, match, setInfo, onClose }: { info: CrewInfo; slots: Slot[]; first?: string; match?: boolean; setInfo: (r: CrewInfo) => void; onClose: () => void }) {
  const t = useT();
  const nav = useNavigate();
  const bots = botSlots(info.bots);
  const now = leadSlot([...bots, ...slots], info.main);
  const nowKey = now && slotKey(now);
  const [pick, setPick] = useState(first ?? nowKey ?? "");
  const [byToken, setByToken] = useState<{ where: string } | null>(match ? { where: "" } : null); // 第二页：自己选令牌
  const [busy, setBusy] = useState(false);
  // 正在接（或刚接过）的那个智能体。打开时已经有一个在接的，先看它；从别的智能体点进来的，先挑。
  // 上次给现在的主 Agent 重新接、没批准的，什么都没变，再打开就不提了。
  const next = info.next, going = next && slotKey(next);
  const [goal, setGoal] = useState(going && (!first || first === going) && !(going === nowKey && next.state === "denied") ? going : "");

  // 现在的主 Agent 排最前，然后是智能体，再是主机上的助手。
  const helpers = slots.filter((s) => s.kind in leadFit && (s.seen || slotKey(s) === nowKey));
  const rows = [...bots, ...helpers].sort((a, b) => Number(slotKey(b) === nowKey) - Number(slotKey(a) === nowKey));
  const tokenOf = (s: Slot) => (slotKey(s) === nowKey ? info.main!.name : s.instance ? tokenNameOf(s.host, s.instance) : "");
  const linked = (s: Slot) => !!s.profile || info.tokens.includes(tokenOf(s));
  // 还没接入 Hostower 的选了也当不了，主机多时一长串：收在最后面，要看再展开。
  const ready = rows.filter(linked), rest = rows.filter((s) => !linked(s));
  // 弹窗可能在名单读完之前就打开（从别的应用点过来的）：那时先占一行，不要列几个又收回去。
  const [few] = useState(rest.length > 0 && rest.length < 3);
  const [more, setMore] = useState(false);
  const all = more || few || rest.some((s) => slotKey(s) === (first ?? nowKey));

  const save = async (go: () => Promise<{ requests?: unknown }>) => {
    setBusy(true);
    try { await withVerify(go); return true; } catch (e) { if (!(e instanceof VerifyCancelled)) fail(e); return false; } finally { setBusy(false); }
  };
  const byName = async (name: string, host: string, kind: string) => {
    if (await save(async () => { const { requests: _, ...r } = await api.setCrewMain({ name, host, kind }); setInfo(r); return {}; })) { toast(t("主 Agent 已设为 {name}", { name })); onClose(); }
  };
  const byBot = async (s: { host: string; kind: string; profile?: string }) => {
    let reqs: Awaited<ReturnType<typeof api.setCrewMain>>["requests"];
    if (await save(async () => { const { requests, ...r } = await api.setCrewMain({ host: s.host, kind: s.kind, profile: s.profile }); reqs = requests; setGoal(slotKey(s)); setInfo(r); return {}; })) await afterSubmit(nav, reqs ?? [], { stay: true });
  };
  const dropNext = async () => {
    setBusy(true);
    try { setInfo(await api.dropCrewNext()); setGoal(""); } catch (e) { fail(e); } finally { setBusy(false); }
  };

  const target = goal ? info.bots.find((b) => slotKey(b) === goal) : undefined;
  if (target && going === goal) return <Going b={target} info={info} again={nowKey === goal} busy={busy} onAgain={() => { if (target.ready) byBot(target); else { onClose(); nav(botEditURL(target) + "&main=1"); } }} onDrop={dropNext} onClose={onClose} />;
  if (target && nowKey === goal) {
    return (
      <Modal title={t("主 Agent")} onClose={onClose} footer={<><button className="btn" onClick={onClose}>{t("完成")}</button><button className="btn primary" onClick={() => { onClose(); nav(botChatURL(target)); }}><MessageCircle />{t("和它聊")}</button></>}>
        <div className="bot-none main-job">
          <span className="p-face"><BotFace face={target.face} size={96} live mood="happy" /><LeadMark face={target.face} /></span>
          <b>{t("{name} 现在是主 Agent", { name: target.name })}</b>
          <span className="muted">{t("有事直接跟它说：它自己做，或者分给合适的助手再汇总。每个任务照常判级，要不要等你批准看它的档位。")}</span>
        </div>
      </Modal>
    );
  }
  if (byToken) return <ByToken info={info} slots={slots} where={byToken.where} busy={busy} onSave={byName} onBack={() => (match ? onClose() : setByToken(null))} onClose={onClose} />;

  const chosen = rows.find((s) => slotKey(s) === pick);
  const same = !!chosen && pick === nowKey;
  const go = () => {
    if (!chosen) return;
    if (chosen.profile) byBot(chosen);
    else if (linked(chosen)) byName(tokenOf(chosen), chosen.host, chosen.kind);
    else setByToken({ where: slotKey(chosen) });
  };
  const row = (s: Slot) => {
    const k = slotKey(s), on = k === pick;
    const sub = s.profile ? s.card?.duty || s.host : [s.card && title(s.kind), s.host].filter(Boolean).join(" · ");
    return (
      <button key={k} type="button" role="radio" aria-checked={on} className={"grp-row" + (on ? " on" : "")} onClick={() => setPick(k)}>
        <span className="p-face"><SlotFace s={s} px={34} />{k === nowKey && <LeadMark face={s.face} />}</span>
        <span className="grp-text"><b>{s.card?.name ?? title(s.kind)}</b><span>{[k === nowKey && t("现在的主 Agent"), sub, !linked(s) ? t("还没接入 Hostower") : k !== nowKey && s.kind === "hermes" && !s.profile && t("换好要重启它才能派任务")].filter(Boolean).join(" · ")}</span></span>
        <i className="grp-tick" aria-hidden>{on && <Check size={13} strokeWidth={3} />}</i>
      </button>
    );
  };
  return (
    <Modal title={info.main ? t("替换主 Agent") : t("指定主 Agent@@弹窗")} onClose={onClose} footer={<>
      <button className="btn" onClick={onClose}>{t("取消")}</button>
      {chosen && !linked(chosen) && chosen.instance ? <Link className="btn primary" to="/apps">{t("先去接入 MCP")}</Link>
        : <button className="btn primary" disabled={busy || !chosen || (same && !chosen.profile)} onClick={go}>{same && chosen.profile ? t("重新接入") : same ? t("现在就是它") : t("设为主 Agent")}</button>}
    </>}>
      <span className="dim">{t("有事就跟主 Agent 说：它自己做，或者分给合适的助手再汇总。同时只有一个；换了以后，原来的马上不能再派任务，交出去的任务和结果新的都看得到。")}</span>
      <div className="grp-list" role="radiogroup" aria-label={t("主 Agent")}>
        {ready.map(row)}
        <button type="button" className="grp-row" onClick={() => { onClose(); nav(botEditURL() + "&main=1"); }}>
          <span className="grp-icon"><Plus size={17} /></span>
          <span className="grp-text"><b>{t("新建一个智能体来当")}</b><span>{t("名字、介绍和设定都由你定")}</span></span><ChevronRight size={16} className="grp-go" />
        </button>
        <button type="button" className="grp-row" onClick={() => setByToken({ where: "" })}>
          <span className="grp-icon"><KeyRound size={16} /></span>
          <span className="grp-text"><b>{t("用 MCP 令牌指定")}</b><span>{t("不在面板管理的主机上，或者自己接入的助手")}</span></span><ChevronRight size={16} className="grp-go" />
        </button>
        {all ? rest.map(row) : !!rest.length && <button type="button" className="chat-more" onClick={() => setMore(true)}>{t("还有 {n} 个没接入 Hostower 的助手", { n: rest.length })}<ChevronDown size={14} /></button>}
      </div>
      {bots.length > 0 && <span className="hint">{t("智能体当主 Agent 时，面板给它一个专用令牌，换走时收回。住在同一个 Hermes 里的智能体读得到这个令牌，要隔开就另装一个 Hermes。")}</span>}
      {info.main && <span className="hint">{t("现在的由 {by} 于 {at} 指定", { by: info.main.by, at: stamp(info.main.at) })}</span>}
    </Modal>
  );
}

/**
 * 正在接、没接上。新建时就选了当主 Agent 的（b 还没建好），新建和接入是同一个请求：这时不能只撤掉一半，没建成的要回去接着建。
 * again 是给现在的主 Agent 重新接一次：用的还是它原来的令牌，没接上也不影响它。
 */
function Going({ b, info, again, busy, onAgain, onDrop, onClose }: { b: BotCard; info: CrewInfo; again: boolean; busy: boolean; onAgain: () => void; onDrop: () => void; onClose: () => void }) {
  const t = useT();
  const n = info.next!;
  const req = useStore((s) => s.requests.find((r) => r.id === n.request));
  const open = nextOpen(info), wait = n.state === "pending" && (!req || req.state === "pending");
  const kept = again ? t("主 Agent 还是它，原来的令牌没有动。") : info.main ? t("主 Agent 没有变，原来的照常用。") : t("现在还没有主 Agent。");
  return (
    <Modal title={t("主 Agent")} onClose={onClose} footer={open ? <>
      {b.ready && <button className="btn" disabled={busy} onClick={onDrop} style={{ marginRight: "auto" }}>{again ? t("不接了") : t("不换了")}</button>}
      <button className={"btn" + (wait ? "" : " primary")} onClick={onClose}>{t("关闭")}</button>
      {wait && (req && canApproveHere(req) ? <button className="btn primary" onClick={() => approveHere(req, { quiet: true })}><Check />{t("批准@@按钮")}</button> : <Link className="btn primary" to={"/requests/" + n.request}>{t("去批准")}</Link>)}
    </> : <>
      <button className="btn" disabled={busy} onClick={onDrop} style={{ marginRight: "auto" }}>{t("选别的")}</button>
      {n.state === "failed" && n.request && <Link className="btn" to={"/requests/" + n.request}>{t("看这次请求")}</Link>}
      <button className="btn primary" disabled={busy} onClick={onAgain}><RotateCcw />{b.ready ? t("再试一次") : t("接着建")}</button>
    </>}>
      <div className="bot-none main-job">
        <BotFace face={b.face} size={96} live mood={open && !wait ? "busy" : "idle"} />
        <b>{!open && <TriangleAlert size={18} />}{wait ? t("等你批准@@会话") : open ? t(b.ready ? "正在让 {name} 接上 Hostower" : "正在建 {name}", { name: b.name }) : n.state === "denied" ? t("没有批准") : t(b.ready ? "{name} 没接上" : "{name} 没建成", { name: b.name })}</b>
        <span className="muted">{wait ? t(b.ready ? "把 {name} 接到 Hostower 是一条普通请求，批准以后开始。" : "新建 {name} 并设为主 Agent 是一条普通请求，批准以后开始。", { name: b.name })
          : open ? (!b.ready ? t("大约一分钟。建好并接上以后，它就是主 Agent。") : again ? t("大约半分钟，这期间它照常用。") : info.main ? t("大约半分钟。接好才换，这期间原来的主 Agent 照常用。") : t("大约半分钟，接好就能用。")) : kept}</span>
        {!open && n.error && <span className="bot-err">{ts(n.error)}</span>}
        {open && !wait && <span className="bot-bar"><i /></span>}
      </div>
    </Modal>
  );
}

/** 别处的助手：按 MCP 令牌指定，再说明它是哪台主机上的哪个（不在面板管理的主机上就不选）。 */
function ByToken({ info, slots, where: at, busy, onSave, onBack, onClose }: { info: CrewInfo; slots: Slot[]; where: string; busy: boolean; onSave: (name: string, host: string, kind: string) => void; onBack: () => void; onClose: () => void }) {
  const t = useT();
  const guess = (n: string) => { const s = slots.find((x) => x.instance && tokenNameOf(x.host, x.instance) === n); return s ? slotKey(s) : ""; };
  // 智能体的令牌由面板管着，不在这里选。
  const tokens = info.tokens.filter((n) => !info.botTokens?.[n]);
  const [name, setName] = useState(() => (at ? "" : tokens.find((n) => n === info.main?.name) ?? tokens[0] ?? ""));
  const [where, setWhere] = useState(at || (info.main && name === info.main.name && info.main.host ? info.main.host + "/" + info.main.kind : guess(name)));
  const [host, kind] = where ? where.split("/") : ["", ""];
  const same = !!info.main && !info.main.profile && name === info.main.name && host === (info.main.host ?? "") && kind === (info.main.kind ?? "");
  return (
    <Modal title={t("用 MCP 令牌指定")} onClose={onClose} footer={<>
      <button className="btn" onClick={onBack} style={{ marginRight: "auto" }}>{t("返回")}</button>
      <button className="btn primary" disabled={busy || !name || same} onClick={() => onSave(name, host, kind)}>{t("设为主 Agent")}</button>
    </>}>
      <div className="field">
        <label>{t("用哪个令牌")}</label>
        <Select value={name} placeholder={t("选它在用的那个")} onChange={(n) => { setName(n); if (!at) setWhere(guess(n)); }} mono options={tokens.map((n) => ({ value: n, label: n }))} />
        {tokens.length === 0 && <span className="hint">{t("还没有 MCP 令牌。在“应用 → 已安装”里把助手连接到 Hostower，或者在“设置 → 安全 → MCP 接入”签发一个。")}</span>}
      </div>
      <div className="field">
        <label>{t("它是哪个助手")}</label>
        <Select value={where} onChange={setWhere} options={[{ value: "", label: t("不在面板管理的主机上") }, ...slots.filter((s) => s.seen || slotKey(s) === where).map((s) => ({ value: slotKey(s), label: s.host + " · " + title(s.kind) + (s.container ? " · " + t("容器版") : "") }))]} />
        <span className="hint">{t("选了以后，在网页上派的任务默认交给它；不在面板管理的主机上的主 Agent，只能在它那边直接跟它说。")}</span>
      </div>
    </Modal>
  );
}
