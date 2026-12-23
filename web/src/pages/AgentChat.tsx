// 和助手的会话：派任务像聊天一样，说一句、看回复、接着说，不用离开这一页。
// 它占满顶栏下面的整块地方：会话列表、标题和输入框都不动，只有对话自己滚。
// 每条消息在服务端是一个（或几个）普通请求，判级、审批、审计照常：要批准时气泡里就有按钮，它是怎么想的、用了哪些工具，点回复上面那一行展开看。
// 新会话先挑交给谁：默认交给主 Agent（它自己做，或者用 MCP 工具再分给合适的助手）；点了具体的助手就只交给它们（可以多选，各自去做）。
// 还没指定主 Agent 时先指定：面板按“接没接入 MCP、助手种类、主机负载”推荐一个，所有者点一下、当场验证后生效。
// 智能体（bots.go）和别的助手一样能选、能多选；从它的卡片点进来（?bot=）就只和它聊。
// 工作目录默认用助手卡片上的；没登记的助手要手填；容器版在容器里运行，不用工作目录。
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type CSSProperties, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { ArrowDown, ArrowUp, Box, Check, ChevronDown, ChevronRight, CircleSlash, Copy, Crown, ExternalLink, FolderOpen, History, Lock, Pencil, Plus, Settings2, Sigma, Sparkles, Square, Trash2, TriangleAlert, Users, X } from "lucide-react";
import { api, type AgentChat, type BotCard, type ChatBrief, type ChatPeer, type ChatReply, type ChatSend, type ChatTune, type ChatTurn, type CrewInfo, type Level, type Req } from "../api";
import { backAfterApproval, fail, toast, useStore } from "../store";
import { cached, remember } from "../cache";
import { VerifyCancelled, withVerify } from "../verify";
import { askConfirm } from "../dialogs";
import { Select } from "../controls";
import { Markdown } from "../markdown";
import { LevelBadge, ago } from "../ui";
import { usePopUp } from "../popup";
import { afterSubmit, approveHere, canApproveHere } from "../quick";
import { useKeyboardFit } from "../keyboard";
import { ts, useT } from "../i18n";
import { AgentFace, agents } from "./agentmeta";
import { MainDialog, SlotFace, botSlots, leadSlot, readOnlyRole, roleName, slotColor, slotKey as key, slotsOf, title, tokenNameOf, type Slot } from "./AgentCrew";
import { BotFace } from "./BotFace";
import { botID } from "./BotEditor";
import { botChatURL, botEditURL } from "./BotTeam";
import { ReplyFiles } from "./ChatFiles";
import { AgentSteps, Dots, took } from "./AgentSteps";
import { TunePicker, effortName, recallTune, rememberTune } from "./ChatTune";
import type { HostCrew } from "./Agents";

const isOpen = (r: ChatReply) => r.state === "pending" || r.state === "running";
const unconfined = (kind: string) => !!agents.find((a) => a.id === kind)?.unconfined;
// 当主 Agent 的合适程度：会拆任务、会调用工具的排前面。
const leadFit: Record<string, number> = { claude: 40, codex: 34, hermes: 26, openclaw: 22 };

/** 推荐谁当主 Agent：只看能接入 MCP 的那几种助手，主机要在线。
 * 已经接入 MCP 的优先（马上能用），其次看助手种类，再看主机的 CPU 和内存余量；容器版常驻、和面板同一台的各加一点。 */
function recommendLead(slots: Slot[], tokens: string[], hosts: { name: string; status: { online: boolean; latest?: { cpu: number; mem: number } } }[]) {
  const list = slots.flatMap((s) => {
    const h = hosts.find((x) => x.name === s.host);
    if (!s.seen || !(s.kind in leadFit) || !h?.status.online) return [];
    // 应用市场装的才知道它的令牌叫什么；自己装的要所有者在主 Agent 对话框里手动对上。
    const token = s.instance ? tokenNameOf(s.host, s.instance) : "";
    const connected = !!token && tokens.includes(token);
    const cpu = h.status.latest?.cpu ?? 50, mem = h.status.latest?.mem ?? 50;
    const idle = cpu < 50 && mem < 75;
    const score = leadFit[s.kind] + (connected ? 30 : 0) + (100 - cpu) * 0.15 + (100 - mem) * 0.1 + (s.container ? 4 : 0) + (s.host === "local" ? 4 : 0);
    return [{ slot: s, token, connected, idle, score }];
  });
  return list.sort((a, b) => b.score - a.score);
}

/** 每个助手现在的状态：主机在不在线、它是不是正在干活（有正在执行的 Agent 请求）。 */
function useWorking() {
  const requests = useStore((s) => s.requests);
  return useMemo(() => {
    const set = new Set<string>();
    for (const r of requests) {
      const m = /^agent(?:-summary)?:(\w+(?:\/[a-z0-9-]+)?)$/.exec(r.snippet ?? "");
      if (!m || r.state !== "running") continue;
      for (const tg of r.targets) if (tg.state === "running") set.add(tg.host + "/" + m[1]);
    }
    return set;
  }, [requests]);
}

// ---------- 会话页 ----------

export function AgentChats({ crews, loading, info, setInfo }: { crews: Record<string, HostCrew>; loading: boolean; info: CrewInfo | null; setInfo: (r: CrewInfo) => void }) {
  const t = useT();
  const nav = useNavigate();
  const [params, setParams] = useSearchParams();
  const id = params.get("chat") ?? "";
  const requests = useStore((s) => s.requests);
  const [chats, setChats] = useState<ChatBrief[] | null>(() => cached<ChatBrief[]>("agents:chats") ?? null);
  const [raw, setChat] = useState<AgentChat | null>(() => cached<AgentChat>("agents:chat:" + id) ?? null);
  const [listing, setListing] = useState(false); // 手机上展开会话列表
  const slots = useMemo(() => slotsOf(crews, info?.cards), [crews, info]);
  const bots = useMemo(() => botSlots(info?.bots), [info]);
  // 智能体的名字和头像按现在的显示；已经删掉的用会话里记下的。
  const chat = useMemo(() => {
    if (!raw) return null;
    const dress = <T extends ChatPeer | ChatReply>(p: T): T => {
      if (!p.profile) return p;
      const b = bots.find((x) => key(x) === key(p)), old = raw.peers.find((x) => key(x) === key(p));
      return { ...p, name: b?.card!.name ?? old?.name, face: b?.face ?? old?.face };
    };
    return { ...raw, peers: raw.peers.map(dress), turns: raw.turns.map((x) => ({ ...x, replies: x.replies.map(dress) })) };
  }, [raw, bots]);
  const gone = !!info && !!chat?.peers.some((p) => p.profile && !bots.some((b) => key(b) === key(p)));
  const solo = bots.find((b) => !id && botID(b.card as BotCard) === params.get("bot"));
  // 主 Agent 是哪台主机上的哪个助手。对不上（手动签发的令牌、不在面板管理的主机上）时面板没法直接把任务交给它。
  const lead = useMemo(() => { const s = leadSlot(slots, info?.main); return s?.seen ? s : undefined; }, [slots, info]);

  const show = useCallback((c: AgentChat) => setChat(remember("agents:chat:" + c.id, c)), []);
  const loadList = useCallback(() => api.agentChats().then((r) => setChats(remember("agents:chats", r.chats))).catch(() => {}), []);
  const go = useCallback((to: string, replace = false) => { setListing(false); setParams(to ? { chat: to } : {}, { replace }); }, [setParams]);
  useKeyboardFit(matchMedia("(pointer: coarse)").matches);
  const now = useRef(id);
  now.current = id;
  const loadChat = useCallback((cid: string) => api.agentChat(cid).then((c) => { if (now.current === cid) show(c); })
    .catch((e) => { if (now.current === cid) { fail(e); go("", true); } }), [show, go]);
  useEffect(() => { loadList(); }, [loadList]);
  useEffect(() => {
    if (!id) { setChat(null); return; }
    setChat((c) => (c?.id === id ? c : cached<AgentChat>("agents:chat:" + id) ?? null));
    loadChat(id);
  }, [id, loadChat]);

  // 还没回复完的请求有变化时刷新；实时推送断了的话，每 15 秒也会刷一次。
  const waiting = [...new Set([...(chats ?? []).flatMap((c) => c.open), ...(chat?.turns.at(-1)?.replies.filter(isOpen).map((r) => r.request) ?? [])])];
  const sig = waiting.map((q) => { const r = requests.find((x) => x.id === q); return q + ":" + (r ? r.state + r.targets.map((x) => x.state).join() : ""); }).join("|");
  const refresh = useCallback(() => { loadList(); if (now.current) loadChat(now.current); }, [loadList, loadChat]);
  const seen = useRef("");
  useEffect(() => {
    if (sig === seen.current) return;
    seen.current = sig;
    if (sig) refresh();
  }, [sig, refresh]);
  useEffect(() => {
    if (!waiting.length) return;
    const timer = setInterval(refresh, 15_000);
    return () => clearInterval(timer);
  }, [waiting.length > 0, refresh]); // eslint-disable-line react-hooks/exhaustive-deps

  const send = async (body: ChatSend) => {
    try {
      const res = await api.sendChat(body);
      now.current = res.chat.id;
      show(res.chat);
      if (res.chat.id !== id) go(res.chat.id, true);
      if (res.error) toast(ts(res.error), "err");
      loadList();
      await afterSubmit(nav, res.requests, { stay: true });
      return true;
    } catch (e) { fail(e); return false; }
  };
  const stop = async () => {
    try {
      const open = [...new Set(chat!.turns.at(-1)!.replies.filter(isOpen).map((r) => r.request))];
      await Promise.all(open.map((q) => api.cancel(q)));
      refresh();
    } catch (e) { fail(e); }
  };
  const remove = async () => {
    if (!chat || !(await askConfirm(t("删除会话“{name}”？只删这份聊天记录，请求和审计都还在。", { name: chat.title }), { confirmLabel: t("删除"), danger: true }))) return;
    try { await api.deleteChat(chat.id); go("", true); loadList(); } catch (e) { fail(e); }
  };

  const cards = info?.cards;
  const nameOf = (p: Named) => (p.profile ? p.name || t("智能体") : cards?.find((c) => c.host === p.host && c.kind === p.kind)?.name ?? title(p.kind));
  const mate = chat?.peers.length === 1 && chat.peers[0].profile && !gone ? { host: chat.peers[0].host, profile: chat.peers[0].profile } : undefined;
  const busy = !!chat?.turns.at(-1)?.replies.some(isOpen);
  const some = !!chats?.length;
  const lastTune = chat?.turns.filter((x) => !x.summary).at(-1);
  return (
    <div className={"chat-page" + (listing ? " listing" : "") + (some ? "" : " solo")}>
      {some && (
        <aside className="chat-side">
          <div className="chat-side-top">
            <button className="btn chat-new" onClick={() => go("")}><Plus />{t("新会话")}</button>
            <button className="btn ghost icon chat-back" onClick={() => setListing(false)} title={t("关闭")} aria-label={t("关闭")}><X /></button>
          </div>
          <div className="chat-list">
            {chats!.map((c) => (
              <button key={c.id} className={"chat-item" + (c.id === id ? " on" : "")} aria-current={c.id === id || undefined} title={c.title} onClick={() => go(c.id)}>
                <span className="chat-item-title">{c.title}</span>
                <span className="chat-item-sub">
                  {c.lead && <Crown size={11} className="chat-crown" aria-label={t("主 Agent")} />}
                  <Faces peers={c.peers} />
                  {c.open.length > 0 ? <span className="chat-live">{c.open.some((q) => requests.find((r) => r.id === q)?.state === "pending") ? t("等你批准@@会话") : <>{t("正在思考")}<Dots /></>}</span> : <span>{ago(c.at)}</span>}
                  {c.bad && c.open.length === 0 && <TriangleAlert size={11} className="chat-bad" aria-label={t("没有成功")} />}
                </span>
              </button>
            ))}
          </div>
        </aside>
      )}
      <section className={"chat-main" + (id ? "" : " fresh") + ((chat?.peers.length ?? 0) > 1 ? " multi" : "")}>
        {/* 标题写在和谁聊；这个会话说的什么写在下面一行，太长就截短，列表里和提示里有全文。 */}
        <header className={"chat-head" + (chat ? "" : " bare")}>
          {some && <button className="btn ghost icon sm chat-menu" onClick={() => setListing(true)} title={t("会话列表")} aria-label={t("会话列表")}><History /></button>}
          {chat ? <>
            <Faces peers={chat.peers} size="sm" />
            <div className="chat-title">
              <b>{chat.lead && <Crown size={12} className="chat-crown" aria-label={t("主 Agent")} />}<span title={chat.peers.map((p) => nameOf(p) + " · " + p.host).join("\n")}>{chat.peers.length > 2 ? t("{n} 个助手", { n: chat.peers.length }) : chat.peers.map(nameOf).join(t("、"))}</span>{chat.peers.length === 1 && <i className="mono">{chat.peers[0].host}</i>}</b>
              <span title={chat.title}>{chat.title}</span>
            </div>
            {mate && <Link className="btn ghost icon sm hide-sm" to={botEditURL(mate)} title={t("设定 {name}", { name: nameOf(chat.peers[0]) })} aria-label={t("设定 {name}", { name: nameOf(chat.peers[0]) })}><Settings2 /></Link>}
            <button className="btn ghost icon sm chat-menu" onClick={() => go("")} title={t("新会话")} aria-label={t("新会话")}><Plus /></button>
            <button className="btn ghost icon sm" onClick={remove} title={t("删除会话")} aria-label={t("删除会话")}><Trash2 /></button>
          </> : <b className="chat-head-new">{t("新会话")}</b>}
        </header>
        {id
          ? chat ? <Thread chat={chat} nameOf={nameOf} requests={requests} onSummary={(who) => send({ chat: chat.id, text: t("下面是同一个任务在几台主机上分别执行的结果，按主机分段。请对比各台的结论：哪些一致、哪些不一致、需要人注意什么，最后给出简短的建议。"), summary: who })} />
            : <div className="chat-view" />
          : solo ? <BotStart key={key(solo)} s={solo} send={send} other={() => go("")} />
          : info && !info.main ? <div className="chat-view"><div className="chat-scroll"><div className="chat-col mid"><LeadSetup slots={slots} info={info} setInfo={setInfo} />{bots.length > 0 && <BotChips bots={bots} />}</div></div></div>
          : <NewChat slots={slots} bots={bots} lead={lead} loading={loading} info={info} send={send} />}
        {id && chat && gone && <div className="chat-compose"><div className="chat-col"><div className="chat-gone">{t("里面有智能体已经删掉了，这个会话只能看，不能接着聊。")}</div></div></div>}
        {id && chat && !gone && <Composer key={chat.id} who={chat.peers.map((p) => p.profile ? bots.find((b) => key(b) === key(p)) ?? p : ({ ...p, ...slots.find((s) => s.host === p.host && s.kind === p.kind), card: cards?.find((c) => c.host === p.host && c.kind === p.kind) }))} busy={busy} onStop={stop}
          start={{ model: lastTune?.model, effort: lastTune?.effort, provider: lastTune?.provider }} placeholder={t("接着说…")} make={(text, write, tune) => ({ chat: chat.id, text, write, ...tune })} send={send} />}
      </section>
    </div>
  );
}


type Named = { host: string; kind: string; profile?: string; name?: string };

function Faces({ peers, size = "xs" }: { peers: ChatPeer[]; size?: "sm" | "xs" }) {
  const list = peers.filter((p, i) => agents.some((a) => a.id === p.kind) && peers.findIndex((x) => (x.profile || p.profile ? key(x) === key(p) : x.kind === p.kind)) === i);
  return <span className={"chat-faces " + size}>{list.slice(0, 3).map((p) => <SlotFace key={key(p)} s={p} size={size} />)}</span>;
}

// ---------- 对话 ----------

function Thread({ chat, nameOf, requests, onSummary }: { chat: AgentChat; nameOf: (p: Named) => string; requests: Req[]; onSummary: (who: string) => Promise<boolean> }) {
  const t = useT();
  const box = useRef<HTMLDivElement>(null);
  const col = useRef<HTMLDivElement>(null);
  const [away, setAway] = useState(false); // 离最下面有一段距离：给一个回到最新的按钮
  const last = chat.turns.at(-1)!;
  // 打开会话、发出新的一条、回复到了的时候，把最后一条对到上面来，从头看；自己往回翻着看时不打断。
  const at = useRef("");
  const near = useRef(true);
  const mark = chat.id + ":" + chat.turns.length;
  const done = last.replies.filter((r) => !isOpen(r)).length;
  const lastTop = () => (col.current?.querySelector<HTMLElement>(".chat-turn:last-of-type")?.offsetTop ?? 0) - 20;
  const look = () => {
    const el = box.current;
    if (!el) return;
    const left = el.scrollHeight - el.scrollTop - el.clientHeight;
    near.current = left < 160;
    setAway(left > 320);
  };
  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return;
    const fresh = at.current !== mark;
    at.current = mark;
    if (fresh || near.current) el.scrollTop = lastTop();
    look();
  }, [mark, done]);
  // 图片取回来、输入框变高时内容会往下长：本来就在最下面的话跟着往下，不往回跳。
  useEffect(() => {
    const el = box.current;
    if (!el || !col.current) return;
    const ro = new ResizeObserver(() => {
      if (near.current) el.scrollTop = Math.max(el.scrollTop, Math.min(lastTop(), el.scrollHeight - el.clientHeight));
      look();
    });
    ro.observe(col.current);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);
  const good = last.replies.filter((r) => r.state === "ok" && r.text);
  const canSum = !last.summary && !last.replies.some(isOpen) && good.length > 1;
  const [who, setWho] = useState("");
  const [busy, setBusy] = useState(false);
  const by = good.find((r) => key(r) === who) ?? good.find((r) => r.kind === "claude") ?? good[0];
  return (
    <div className="chat-view">
    <div className="chat-scroll" ref={box} onScroll={look}><div className="chat-col" ref={col}>
      {chat.turns.map((turn, i) => <Turn key={i} chat={chat.id} n={i} turn={turn} nameOf={nameOf} requests={requests} />)}
      {canSum && (
        <div className="chat-sum">
          <span>{t("把这几份回复汇总成一份，交给")}</span>
          <div className="chat-sum-who"><Select value={key(by)} onChange={setWho} options={good.map((r) => ({ value: key(r), label: nameOf(r) + " · " + r.host }))} /></div>
          <button className="btn" disabled={busy} onClick={async () => { setBusy(true); await onSummary(key(by)); setBusy(false); }}><Sigma />{t("汇总")}</button>
        </div>
      )}
    </div></div>
    <button className={"chat-down" + (away ? " on" : "")} tabIndex={away ? 0 : -1} aria-hidden={!away} onClick={() => box.current?.scrollTo({ top: box.current.scrollHeight, behavior: "smooth" })} title={t("回到最新")} aria-label={t("回到最新")}><ArrowDown /></button>
    </div>
  );
}

function Turn({ chat, n, turn, nameOf, requests }: { chat: string; n: number; turn: ChatTurn; nameOf: (p: Named) => string; requests: Req[] }) {
  const t = useT();
  // 还没批准的按请求合成一个气泡（同一个请求批一次就行），其余每个助手一个。
  const wait = [...new Set(turn.replies.filter((r) => r.state === "pending").map((r) => r.request))];
  const rest = turn.replies.filter((r) => r.state !== "pending");
  return (
    <div className="chat-turn">
      <div className="chat-me">
        <div className="chat-mine">{turn.summary ? t("把上面的回复汇总成一份。") : turn.text}</div>
        <span className="chat-meta">{turn.via && <span className="chat-used">{t("从 {name} 发的", { name: turn.via })}</span>}{turn.write && <span className="chat-write"><Pencil size={10} />{t("可改文件")}</span>}{(turn.model || turn.effort) && <span className="chat-used">{[turn.model, turn.effort && t("思考：{level}", { level: t(effortName[turn.effort] ?? turn.effort) })].filter(Boolean).join(" · ")}</span>}{ago(turn.at)}</span>
      </div>
      {wait.map((q) => <Pending key={q} id={q} req={requests.find((r) => r.id === q)} replies={turn.replies.filter((r) => r.request === q)} nameOf={nameOf} />)}
      {rest.length > 0 && <div className={"chat-replies" + (rest.length > 1 ? " many" : "")}>{rest.map((r) => <Reply key={key(r)} chat={chat} turn={n} r={r} name={nameOf(r)} />)}</div>}
    </div>
  );
}

function Pending({ id, req, replies, nameOf }: { id: string; req?: Req; replies: ChatReply[]; nameOf: (p: Named) => string }) {
  const t = useT();
  return (
    <div className="chat-wait">
      <Faces peers={replies} size="sm" />
      <div className="chat-wait-text">
        <span className="chat-wait-head"><b>{t("等你批准@@会话")}</b>{req && <LevelBadge level={req.level} />}</span>
        <span className="muted">{replies.map((r) => nameOf(r) + " · " + r.host).join(t("、"))}</span>
      </div>
      <div className="chat-wait-act">
        <Link className="btn ghost sm" to={"/requests/" + id} state={backAfterApproval}>{t("详情")}</Link>
        {req && canApproveHere(req)
          ? <button className="btn primary sm" onClick={() => approveHere(req, { quiet: true })}><Check />{t("批准@@按钮")}</button>
          : <Link className="btn primary sm" to={"/requests/" + id} state={backAfterApproval}>{t("去批准")}</Link>}
      </div>
    </div>
  );
}

// 自己不让它跑的（停止、拒绝、过期）不算出错。
const calm = new Set(["skipped", "denied", "expired", "cancelled"]);
// 没有回复内容时说明这次怎么结束的。
const endText: Record<string, string> = {
  failed: "没有成功", error: "没有成功", skipped: "跳过", denied: "已拒绝", rejected: "内核拒绝", expired: "已过期",
  cancelled: "已停止", interrupted: "已中断", lost: "找不到这次执行的记录了",
};

function Reply({ chat, turn, r, name }: { chat: string; turn: number; r: ChatReply; name: string }) {
  const t = useT();
  const ok = r.state === "ok";
  return (
    <div className={"chat-reply" + (r.state === "running" ? " live" : ok ? "" : " bad")}>
      <div className="chat-who">
        <SlotFace s={r} mood={r.state === "running" ? "busy" : undefined} />
        <b>{name}</b><span className="mono">{r.host}</span>
        {r.start && r.end && <span className="chat-took mono">{took(Date.parse(r.end) - Date.parse(r.start))}</span>}
        <span className="grow" />
        {r.text && <button className="btn ghost icon sm" title={t("复制")} aria-label={t("复制")} onClick={() => navigator.clipboard?.writeText(r.text!).then(() => toast(t("已复制"))).catch(fail)}><Copy /></button>}
        <Link className="btn ghost icon sm" to={"/requests/" + r.request} title={t("详情")} aria-label={t("详情")}><ExternalLink /></Link>
      </div>
      <AgentSteps request={r.request} host={r.host} live={r.state === "running"} since={r.start} think={r.think} tools={r.tools} />
      {r.state === "running" ? null
        : ok ? (r.text ? <Markdown showTags text={r.text} className="pv-markdown chat-md" loading={<div className="chat-plain">{r.text}</div>} /> : <span className="muted">{t("做完了，没有回复内容。")}</span>)
        : <>
          <span className={"chat-end" + (calm.has(r.state) ? "" : " bad")}>{calm.has(r.state) ? <CircleSlash size={13} /> : <TriangleAlert size={13} />}{t(endText[r.state] ?? r.state)}</span>
          {r.text && <pre className="chat-err">{ts(r.text)}</pre>}
        </>}
      <ReplyFiles chat={chat} turn={turn} r={r} />
    </div>
  );
}

// ---------- 输入框 ----------

type Who = { host: string; kind: string; container?: string; profile?: string; card?: Slot["card"]; provider?: string; model?: string };

/** 工作目录：在主机上直接运行的助手才有；need 是还没有目录可用、必须填。 */
interface Dir { value: string; set: (v: string) => void; hint: string; need: boolean }

/** 权限和目录：输入框左下的一个小按钮，写着现在的选择，点开是一张小面板。 */
function OptPicker({ choice, locked, write, setWrite, dir }: { choice: boolean; locked: boolean; write: boolean; setWrite: (v: boolean) => void; dir?: Dir }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const { btn, pop } = usePopUp(open, () => setOpen(false), "left");
  const path = useRef<HTMLInputElement>(null);
  useEffect(() => { if (open && dir?.need && matchMedia("(pointer: fine)").matches) path.current?.focus(); }, [open]); // eslint-disable-line react-hooks/exhaustive-deps
  const [Icon, label] = dir?.need ? [FolderOpen, t("填工作目录")] : write ? [Pencil, t("可改文件")] : choice || locked ? [Lock, t("只读")] : [FolderOpen, t("工作目录")];
  const row = (on: boolean, name: string, desc: string, act: () => void) => (
    <button type="button" role="radio" aria-checked={on} className={"tune-row opt" + (on ? " on" : "")} onClick={act}><Check size={14} className="tune-tick" /><span>{name}<small>{desc}</small></span></button>
  );
  return (
    <>
      <button ref={btn} type="button" className={"chat-tune chat-opt" + (open ? " open" : "") + (dir?.need ? " need" : "")} aria-haspopup="dialog" aria-expanded={open} onClick={() => setOpen(!open)}>
        <Icon size={13} /><span>{label}{dir?.value.trim() && <i className="mono">{dir.value.trim()}</i>}</span><ChevronDown size={13} />
      </button>
      {open && createPortal(
        <div ref={pop} className="tune-pop" role="dialog" aria-label={label}>
          {choice && (
            <div className="tune-sec opts" role="radiogroup" aria-label={t("权限")}>
              <div className="tune-head"><span className="tune-title">{t("权限")}</span></div>
              <div className="tune-list">
                {row(!write, t("只读"), t("助手只能看、不能改，要它执行命令时会被拒绝。"), () => setWrite(false))}
                {row(write, t("可改文件"), t("只放开工作目录里的修改；执行别的命令、改别处的文件仍会被拒绝。"), () => setWrite(true))}
              </div>
            </div>
          )}
          {dir && (
            <div className="tune-sec">
              <div className="tune-head"><span className="tune-title">{t("工作目录")}</span></div>
              <label className="tune-find"><FolderOpen size={14} />
                <input ref={path} className="mono" value={dir.value} onChange={(e) => dir.set(e.target.value)} onKeyDown={(e) => { if (e.key === "Enter") setOpen(false); }} aria-label={t("工作目录")} placeholder={dir.hint} spellCheck={false} autoCapitalize="off" enterKeyHint="done" />
              </label>
            </div>
          )}
        </div>, document.body)}
    </>
  );
}

/** 输入框：文字、权限（助手分只读和可改文件时才有）、模型和思考强度、要填工作目录时的目录、预计等级、发送或停止。
 * extra 放在输入框上面；start 是这个会话上一条用的模型和思考强度，新会话没有，用上次给这种助手选的。 */
function Composer({ who, busy, onStop, placeholder, make, send, start, ready = true, dir, extra, note }: {
  who: Who[]; busy?: boolean; onStop?: () => void; placeholder: string; make: (text: string, write: boolean, tune: ChatTune) => ChatSend; start?: ChatTune; send: (body: ChatSend) => Promise<boolean>;
  ready?: boolean; dir?: Dir; extra?: (set: (text: string) => void, empty: boolean) => ReactNode; note?: ReactNode;
}) {
  const t = useT();
  const [text, setText] = useState("");
  const [write, setWrite] = useState(false);
  const [sending, setSending] = useState(false);
  const [level, setLevel] = useState<Level | null>(null);
  // 上次选的按助手的种类记；智能体各记各的（它们自己就有选好的模型）。
  const kinds = [...new Set(who.map((w) => (w.profile ? w.kind + "/" + w.profile : w.kind)))].sort().join("+");
  const [tune, setTune] = useState<ChatTune>(() => start ?? recallTune(kinds));
  useEffect(() => { if (!start) setTune(recallTune(kinds)); }, [kinds]); // eslint-disable-line react-hooks/exhaustive-deps
  const input = useRef<HTMLTextAreaElement>(null);
  useLayoutEffect(() => {
    const el = input.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = Math.min(el.scrollHeight + 2, 220) + "px";
  }, [text]);
  const locked = who.some((s) => readOnlyRole(s.card?.role));
  // 没有只读模式的助手（Hermes）选了也不起作用：全是这种时不显示权限。
  const choice = !locked && who.some((s) => !unconfined(s.kind));
  const canWrite = write && choice;
  const ok = ready && text.trim() !== "" && who.length > 0 && !busy && !sending;
  // 停下来一会儿以后在后台估一次等级，显示在发送按钮旁边。发出去以后照常判级，就地批准框里有完整的命令。
  const body = make(text.trim(), canWrite, tune);
  const sig = JSON.stringify(body);
  useEffect(() => {
    setLevel(null);
    if (!ok) return;
    let on = true;
    const timer = setTimeout(() => { api.previewChat(body).then((p) => { if (on) setLevel(p.level); }).catch(() => {}); }, 600);
    return () => { on = false; clearTimeout(timer); };
  }, [sig, ok]); // eslint-disable-line react-hooks/exhaustive-deps
  const submit = async () => {
    if (!ok) return;
    setSending(true);
    if (await send(body)) setText("");
    setSending(false);
  };
  return (
    <div className="chat-compose"><div className="chat-col">
      {extra?.((x) => { setText(x); input.current?.focus(); }, !text)}
      <div className="chat-box">
        <textarea ref={input} rows={1} maxLength={4000} value={text} placeholder={placeholder} aria-label={t("要做什么")} onChange={(e) => setText(e.target.value)}
          onKeyDown={(e) => {
            // 电脑上回车发送、Shift 加回车换行；手机键盘上的回车是换行。输入法选字时的回车不算。
            if (e.key !== "Enter" || e.shiftKey || e.nativeEvent.isComposing) return;
            if (!e.ctrlKey && !e.metaKey && matchMedia("(pointer: coarse)").matches) return;
            e.preventDefault();
            submit();
          }} />
        <div className="chat-bar">
          {choice || dir ? <OptPicker choice={choice} locked={locked} write={canWrite} setWrite={setWrite} dir={dir} />
            : locked && <span className="chat-lock"><Lock size={13} />{t("只读")}</span>}
          {level && <span className="task-level" title={t("按现在的内容估的等级；提交后照常判级")}><span className="hide-sm">{t("预计")}</span> <LevelBadge level={level} /></span>}
          <div className="chat-go">
            <TunePicker who={who} value={tune} onChange={(v) => { setTune(v); rememberTune(kinds, v); }} />
            {busy
              ? <button className="chat-send stop" onClick={onStop} title={t("停止")} aria-label={t("停止")}><Square /></button>
              : <button className="chat-send" disabled={!ok} onClick={submit} title={t("发送（Enter），换行用 Shift + Enter")} aria-label={t("发送")}><ArrowUp /></button>}
          </div>
        </div>
      </div>
      {note && <div className="chat-note">{note}</div>}
    </div></div>
  );
}

// ---------- 新会话 ----------

function NewChat({ slots: helpers, bots, lead, loading, info, send }: { slots: Slot[]; bots: Slot[]; lead?: Slot; loading: boolean; info: CrewInfo | null; send: (body: ChatSend) => Promise<boolean> }) {
  const t = useT();
  const hosts = useStore((s) => s.hosts);
  const working = useWorking();
  const owner = useStore((s) => s.boot?.user?.role === "owner");
  const slots = useMemo(() => [...bots, ...helpers], [bots, helpers]);
  const offline = (host: string) => { const h = hosts.find((x) => x.name === host); return !!h && h.status.known && !h.status.online; };
  // 一格助手：头像带状态点，名字旁边是角色，下面一行是在哪台主机、是什么助手；正在干活时换成跳动的小点。
  const face = (s: Slot) => (
    <span className="tp-ava">
      <SlotFace s={s} />
      <i className={"tp-dot " + (offline(s.host) ? "off" : working.has(key(s)) ? "busy" : "ok")} />
    </span>
  );
  const where = (s: Slot, named: boolean) => offline(s.host) ? <><span className="mono">{s.host}</span> · {t("离线")}</>
    : working.has(key(s)) ? <span className="tp-working">{t("正在干活")}<Dots /></span>
    : named ? <><span className="mono">{s.host}</span> · {s.profile ? t("智能体") : title(s.kind)}</> : title(s.kind);
  const [picked, setPicked] = useState<string[]>([]);
  const [dir, setDir] = useState("");
  const [all, setAll] = useState(false);
  // 没点具体的助手、主 Agent 又对得上时，交给主 Agent。
  const toLead = picked.length === 0 && !!lead;
  const chosen = toLead ? [lead!] : slots.filter((s) => picked.includes(key(s)));
  const onHost = chosen.filter((s) => !s.container);
  const loose = onHost.find((s) => unconfined(s.kind));
  const needDir = onHost.some((s) => !s.card?.dir) && !dir.trim();
  const peers: ChatPeer[] = chosen.map((s) => ({ host: s.host, kind: s.kind, container: s.container, profile: s.profile, dir: s.container ? undefined : dir.trim() || s.card?.dir }));
  const ready = chosen.length > 0 && peers.every((p) => p.container || p.dir?.startsWith("/"));
  // 助手多的时候先显示登记过的、选中的和前几个，其余收起来。
  const FOLD = 6;
  const rest = lead ? slots.filter((s) => key(s) !== key(lead)) : slots;
  const shown = all ? rest : rest.filter((s, i) => i < FOLD + bots.length || !!s.card || picked.includes(key(s)));
  const hidden = rest.length - shown.length;
  // 只剩主 Agent 时等于没点别人，回到默认：交给它，由它分派。
  const toggle = (k: string) => setPicked((p) => {
    const next = p.includes(k) ? p.filter((x) => x !== k) : [...p, k];
    return lead && next.length === 1 && next[0] === key(lead) ? [] : next;
  });
  const leadOn = toLead || (!!lead && picked.includes(key(lead)));
  // 常用任务：点一下填进输入框，再按需要改。
  const starters = [
    [t("检查磁盘、内存和错误日志"), t("检查磁盘、内存和最近的错误日志，有异常就说明原因和建议的处理办法，不要改动任何文件。")],
    [t("审查最近的改动"), t("审查工作目录里最近的改动（git diff），指出可能的问题和风险。")],
    [t("摸清这个项目"), t("看看这个项目是做什么的、怎么构建和运行，整理成一份简短的说明。")],
  ];
  return <>
    <div className="chat-view"><div className="chat-scroll"><div className="chat-col mid">
      <h2 className="chat-hello">{t("想让助手做什么？")}</h2>
      <div className="field">
        <label>{t("交给谁")}<span className="muted" style={{ fontWeight: 400 }}>{picked.length ? " · " + t("已选 {n} 个", { n: picked.length }) : !toLead ? " · " + t("可以多选，同一件事各自去做") : rest.length > 0 ? " · " + t("默认交给主 Agent；点具体的助手就只交给它们") : ""}</span></label>
        {slots.length === 0 ? (
          <span className="hint">{loading ? t("正在查看各台主机上的助手…") : <>{t("还没检测到能交任务的助手。")} <Link to="/apps">{t("去应用里安装")}</Link></>}</span>
        ) : (
          <div className="task-picks" role="group" aria-label={t("交给谁")}>
            {lead && (
              <button className={"task-pick lead" + (leadOn ? " on" : "") + (working.has(key(lead)) ? " busy" : "") + (offline(lead.host) ? " off" : "")} style={{ "--c": slotColor(lead), "--i": 0 } as CSSProperties} aria-pressed={leadOn} onClick={() => { if (!toLead) toggle(key(lead)); }} title={t("主 Agent 自己做，或者再分给合适的助手，最后汇总成一份回复")}>
                {face(lead)}
                <span className="task-pick-text">
                  <span className="task-pick-name"><span className="tp-name"><Crown size={13} className="task-pick-crown" />{t("主 Agent")}</span>{lead.container && <span className="tp-role box" title={t("容器版")}><Box size={9} aria-label={t("容器版")} /></span>}</span>
                  <span className="task-pick-where">{lead.card && !offline(lead.host) && !working.has(key(lead)) ? <>{lead.card.name} · <span className="mono">{lead.host}</span></> : where(lead, true)}</span>
                </span>
                <span className="task-pick-check" aria-hidden><Check size={11} strokeWidth={3} /></span>
              </button>
            )}
            {shown.map((s, i) => {
              const on = picked.includes(key(s));
              return (
                <button key={key(s)} className={"task-pick" + (on ? " on" : "") + (working.has(key(s)) ? " busy" : "") + (offline(s.host) ? " off" : "")} style={{ "--c": slotColor(s), "--i": i + 1 } as CSSProperties} aria-pressed={on} onClick={() => toggle(key(s))} title={s.card?.duty || title(s.kind)}>
                  {face(s)}
                  <span className="task-pick-text">
                    <span className="task-pick-name">
                      <span className="tp-name">{s.card ? s.card.name : s.host}</span>
                      {s.card && !s.profile && <span className={"tp-role " + s.card.role}>{readOnlyRole(s.card.role) && <Lock size={9} aria-hidden />}{t(roleName(s.card.role))}</span>}
                      {s.container && !s.profile && <span className="tp-role box" title={t("容器版")}><Box size={9} aria-label={t("容器版")} /></span>}
                    </span>
                    <span className="task-pick-where">{where(s, !!s.card)}</span>
                  </span>
                  <span className="task-pick-check" aria-hidden><Check size={11} strokeWidth={3} /></span>
                </button>
              );
            })}
            {hidden > 0 && <button className="task-pick more" onClick={() => setAll(true)}><ChevronDown size={15} />{t("还有 {n} 个", { n: hidden })}</button>}
            {owner && <Link className="task-pick more" to={botEditURL()}><Plus size={15} />{t("新建智能体")}</Link>}
          </div>
        )}
        {loose && <div className="note warn"><TriangleAlert /><span>{t("{name} 没有只读模式：它拿到的是读写文件和联网查询的工具（不给终端），能改登录账号够得着的任何文件。这类任务固定按 L2 审批。", { name: title(loose.kind) })}</span></div>}
        {info?.main && !lead && !loading && <span className="hint">{t("主 Agent {name} 还没对上是哪台主机上的哪个助手，面板没法把任务直接交给它：在“助手团队”的主 Agent 里选一下，或者在这里点具体的助手。", { name: info.main.name })}</span>}
      </div>
    </div></div></div>
    <Composer who={chosen} ready={ready} placeholder={t("要做什么？写清楚目标、范围和要交回什么。")} send={send}
      make={(text, write, tune) => ({ peers, lead: toLead || undefined, text, write, ...tune })}
      extra={(set, empty) => empty && slots.length > 0 && (
        <div className="task-starters">
          <Sparkles size={13} />
          {starters.map(([label, text]) => <button key={label} className="task-starter" title={text} onClick={() => set(text)}>{label}</button>)}
        </div>
      )}
      dir={onHost.length ? { value: dir, set: setDir, need: needDir, hint: onHost.some((s) => !s.card?.dir) ? "/srv/app" : t("用各助手卡片上的目录") } : undefined}
      note={needDir ? t("有没登记的助手，要填一个工作目录。")
        : toLead ? t("主 Agent 自己做，或者分给合适的助手；每个任务照常判级、审批。")
        : t("每条消息照常判级、审批；接着聊会带上前面的对话。")} />
  </>;
}

/** 只和一个智能体聊：新建好了、从它的卡片点进来的都到这里。 */
function BotStart({ s, send, other }: { s: Slot; send: (body: ChatSend) => Promise<boolean>; other: () => void }) {
  const t = useT();
  const owner = useStore((x) => x.boot?.user?.role === "owner");
  const offline = useStore((x) => x.hosts.find((h) => h.name === s.host)?.status.online === false);
  const b = s.card as BotCard;
  return <>
    <div className="chat-view"><div className="chat-scroll"><div className="chat-col mid bot-start">
      <BotFace face={b.face} size={92} live follow mood={offline ? "sleep" : "idle"} />
      <h2 className="chat-hello">{b.name}</h2>
      {b.duty && <p>{b.duty}</p>}
      {!b.persona && <span className="muted">{t("还没写设定：先告诉它你想让它做什么、资料从哪里来、哪些事先问你，它会记住。")}</span>}
      <div className="row" style={{ gap: 8 }}>
        {owner && <Link className="btn sm" to={botEditURL(b)}><Settings2 />{t("设定")}</Link>}
        <button className="btn ghost sm" onClick={other}><Users />{t("找别的助手")}</button>
      </div>
    </div></div></div>
    <Composer who={[s]} placeholder={t("和 {name} 说…", { name: b.name })} send={send}
      make={(text, _, tune) => ({ peers: [{ host: s.host, kind: s.kind, container: s.container, profile: s.profile }], text, ...tune })}
      note={t("每条消息照常判级、审批；接着聊会带上前面的对话。")} />
  </>;
}

function BotChips({ bots }: { bots: Slot[] }) {
  const t = useT();
  return (
    <div className="crew-spare">
      <span className="crew-spare-title">{t("也可以直接和智能体聊")}</span>
      <div className="crew-chips">{bots.map((s) => <Link key={key(s)} className="crew-chip solid" to={botChatURL(s.card as BotCard)}><BotFace face={s.face} size={18} />{s.card!.name}</Link>)}</div>
    </div>
  );
}

// ---------- 先指定主 Agent ----------

function LeadSetup({ slots, info, setInfo }: { slots: Slot[]; info: CrewInfo; setInfo: (r: CrewInfo) => void }) {
  const t = useT();
  const owner = useStore((s) => s.boot?.user?.role === "owner");
  const hosts = useStore((s) => s.hosts);
  const picks = useMemo(() => recommendLead(slots, info.tokens ?? [], hosts), [slots, info, hosts.map((h) => h.name + h.status.online).join()]); // eslint-disable-line react-hooks/exhaustive-deps
  const [choosing, setChoosing] = useState(false);
  const [setting, setSetting] = useState(false);
  const makeLead = async (name: string, s: Slot) => {
    setSetting(true);
    try { setInfo(await withVerify(() => api.setCrewMain(name, s.host, s.kind))); toast(t("主 Agent 已设为 {name}", { name })); }
    catch (e) { if (!(e instanceof VerifyCancelled)) fail(e); } finally { setSetting(false); }
  };
  return (
    <div className="col lead-setup" style={{ gap: 14 }}>
      <div className="lead-setup-head"><Crown size={18} /><div><b>{t("先指定一个主 Agent")}</b><span className="muted">{t("任务默认交给主 Agent：它自己做，或者分给合适的助手再汇总。指定以后才能派任务。")}</span></div></div>
      {picks.length > 0 ? (
        <div className="lead-pick">
          <AgentFace id={picks[0].slot.kind} />
          <div className="lead-pick-text">
            <span className="lead-pick-name">{t("推荐")} <b>{title(picks[0].slot.kind)}</b> <span className="mono muted">{picks[0].slot.host}</span></span>
            <span className="lead-why">
              {picks[0].connected ? <i className="ok">{t("已接入 MCP")}</i> : <i className="warn">{t("还没接入 MCP")}</i>}
              {picks[0].idle && <i>{t("主机负载低")}</i>}
              {picks[0].slot.container && <i>{t("容器里常驻")}</i>}
              {picks[0].slot.host === "local" && <i>{t("和面板同一台")}</i>}
            </span>
          </div>
          {!owner ? <span className="muted">{t("只有所有者能指定主 Agent")}</span>
            : picks[0].connected ? <button className="btn primary" disabled={setting} onClick={() => makeLead(picks[0].token, picks[0].slot)}><Crown />{t("设为主 Agent")}</button>
            : <Link className="btn primary" to="/apps">{t("先去接入 MCP")}</Link>}
        </div>
      ) : (
        <span className="hint">{t("还没有能当主 Agent 的助手：在“应用”里装一个 Claude Code、Codex、Hermes 或 OpenClaw，再在“已安装”里把它连接到 Hostower。")} <Link to="/apps">{t("去应用里安装")}</Link></span>
      )}
      {picks.length > 0 && !picks[0].connected && <span className="hint">{t("在“应用 → 已安装”里点它的“连接到 Hostower”，接入后回到这里指定。")}</span>}
      {owner && <button className="btn lead-other" onClick={() => setChoosing(true)}><Users />{t("选别的助手")}<ChevronRight className="lead-other-go" /></button>}
      {choosing && <MainDialog info={info} slots={slots} onClose={() => setChoosing(false)} onSaved={(r) => { setInfo(r); setChoosing(false); }} />}
    </div>
  );
}
