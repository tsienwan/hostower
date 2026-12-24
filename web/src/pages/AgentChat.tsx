// 和助手的会话，照着和人聊天的样子排：左边一人一行，点开就接着聊；和同一个人的几个会话是几个话题，在标题旁边切换。
// 每条消息在服务端是一个（或几个）普通请求，判级、审批、审计照常：要批准时对话里就有按钮。
// 列表和归并在 ChatPeople.tsx，对话在 ChatThread.tsx，输入框在 ChatBox.tsx，资料库、定时工作、建群在 ChatExtras.tsx。
// 主 Agent 也是其中一个人：和它聊的事它自己做，或者用 MCP 工具再分给合适的助手。还没指定时列表最上面有一行，按
// “接没接入 MCP、助手种类、主机负载”推荐一个，所有者点一下、当场验证后生效。
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { ArrowLeftRight, CalendarClock, ChevronDown, ChevronLeft, ChevronRight, Crown, Ellipsis, Library, MessageSquareDashed, MessagesSquare, Pencil, Plus, Search, Settings2, SquarePen, Trash2, TriangleAlert, Users } from "lucide-react";
import { ApiError, api, type AgentChat, type BotCard, type ChatBrief, type ChatPeer, type ChatReply, type ChatSend, type ChatTurn, type CrewInfo } from "../api";
import { cached, remember } from "../cache";
import { askConfirm, askText } from "../dialogs";
import { Drop, type DropItem } from "../drop";
import { ts, useT } from "../i18n";
import { useKeyboardFit } from "../keyboard";
import { afterSubmit } from "../quick";
import { fail, toast, useStore } from "../store";
import { botSlots, leadNow, slotKey as key, slotsOf, title, tokenNameOf, type Slot } from "./AgentCrew";
import { AgentFace } from "./agentmeta";
import { useBotDelete } from "./BotEditor";
import { BotFace } from "./BotFace";
import { botEditURL } from "./BotTeam";
import { Composer, unconfined, type Member, type Who } from "./ChatBox";
import { GroupDialog, LibraryDialog, MembersDialog, TasksDialog } from "./ChatExtras";
import { PeopleList, PersonFace, groupName, isGroup, nthOf, peerOf, peopleOf, personKey, shortTime, slotName, useUnread, type Person } from "./ChatPeople";
import { Thread, isOpen, type FindIn, type Named } from "./ChatThread";
import type { HostCrew } from "./Agents";
import { MainDialog, leadFit, nextBot, nextOpen } from "./MainAgent";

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

const phone = matchMedia("(max-width: 760px)");
function useNarrow(): boolean {
  const [on, setOn] = useState(phone.matches);
  useEffect(() => { const f = () => setOn(phone.matches); phone.addEventListener("change", f); return () => phone.removeEventListener("change", f); }, []);
  return on;
}

const SETUP = "setup";

export function AgentChats({ crews, loading, checking, info, lost: noInfo, setInfo }: { crews: Record<string, HostCrew>; loading: boolean; checking: boolean; info: CrewInfo | null; lost: boolean; setInfo: (r: CrewInfo) => void }) {
  const t = useT();
  const nav = useNavigate();
  const narrow = useNarrow();
  const [params, setParams] = useSearchParams();
  const owner = useStore((s) => s.boot?.user?.role === "owner");
  const requests = useStore((s) => s.requests);
  const chatsAt = useStore((s) => s.chatsAt);
  const [chats, setChats] = useState<ChatBrief[] | null>(() => cached<ChatBrief[]>("agents:chats") ?? null);
  const [groups, setGroups] = useState<Record<string, string>>(() => cached<Record<string, string>>("agents:groups") ?? {});
  const slots = useMemo(() => slotsOf(crews, info?.cards), [crews, info]);
  const bots = useMemo(() => botSlots(info?.bots), [info]);
  // 主 Agent 是哪台主机上的哪个助手。对不上（手动签发的令牌、不在面板管理的主机上）时面板没法直接把任务交给它。
  const offline = useStore((s) => { const h = s.hosts.find((x) => x.name === info?.main?.host); return !!h && h.status.known && !h.status.online; });
  const lead = useMemo(() => leadNow([...bots, ...slots], info?.main, checking, () => offline), [bots, slots, info, checking, offline]);
  // 名单读到了才列人：先按会话列出来，名字、顺序和主 Agent 的皇冠过一会儿再换，看着会跳。名单读不到时照旧按会话列。
  const known = !!info || noInfo;
  // 地址：?with=和谁聊（没写话题就是最近的一个，&new=1 是新话题），?chat=某个话题。电脑上什么都不带时打开最近聊的那个人。
  const withKey = params.get("with") ?? "";
  const people = useMemo(() => (known ? peopleOf(slots, bots, lead, chats ?? [], !!info, groups) : []), [known, slots, bots, lead, chats, info, groups]);
  const setup = !!info && !info.main && slots.length + bots.length > 0;

  const chatId = params.get("chat") ?? "", fresh = params.has("new");
  const home = !withKey && !chatId;
  const [raw, setRaw] = useState<AgentChat | null>(null);
  // 主 Agent 排在最前面，名单和它是谁都知道了才算数：早了会先打开别人，还把没看过的回复标成已读。
  const settled = !!info && (!info.main || !!lead || !loading);
  const person = useMemo((): Person | undefined => {
    if (withKey === SETUP) return undefined;
    if (chatId) return people.find((p) => p.chats.some((c) => c.id === chatId)) ?? (raw?.id === chatId ? people.find((p) => p.key === personKey(raw.peers)) : undefined);
    if (withKey) return people.find((p) => p.key === withKey) ?? groupOf(withKey, people, groups);
    return narrow || !settled || (setup && !chats?.length) ? undefined : people[0];
  }, [withKey, chatId, people, raw, narrow, settled, setup, chats, groups]);
  const setting = withKey === SETUP || (home && !narrow && setup && chats !== null && !chats.length);
  const id = chatId || (fresh || !person ? "" : person.chats[0]?.id ?? "");

  // 智能体的名字和头像按现在的显示；已经删掉的用会话里记下的。
  const chat = useMemo(() => {
    if (raw?.id !== id) return null;
    const dress = <T extends ChatPeer | ChatReply>(p: T): T => {
      if (!p.profile) return p;
      const b = bots.find((x) => key(x) === key(p)), old = raw.peers.find((x) => key(x) === key(p));
      return { ...p, name: b?.card!.name ?? old?.name, face: b?.face ?? old?.face };
    };
    return { ...raw, peers: raw.peers.map(dress), turns: raw.turns.map((x) => ({ ...x, replies: x.replies.map(dress) })) };
  }, [raw, bots, id]);

  const [broken, setBroken] = useState(""); // 没读到的是哪个会话
  const [lost, setLost] = useState(false); // 会话列表没读到
  const gone = useRef(new Set<string>()); // 服务端说已经没有的：列表里再出现也不去打开
  const show = useCallback((c: AgentChat) => { setBroken(""); setRaw(remember("agents:chat:" + c.id, c)); }, []);
  const loadList = useCallback(() => api.agentChats().then((r) => {
    setLost(false);
    setChats(remember("agents:chats", r.chats.filter((c) => !gone.current.has(c.id))));
    setGroups(remember("agents:groups", r.groups));
  }).catch(() => setLost(true)), []);
  const go = useCallback((to: Record<string, string>, replace = false) => setParams(to, { replace }), [setParams]);
  useKeyboardFit(matchMedia("(pointer: coarse)").matches);
  const now = useRef(id);
  now.current = id;
  const loadChat = useCallback((cid: string) => api.agentChat(cid).then((c) => { if (now.current === cid) show(c); })
    .catch((e) => {
      if (now.current !== cid) return;
      // 只有面板自己说没有这个会话了才离开；断网、面板在重启（反向代理也会答 404）时留在原地，已经读到的照旧显示，等下一次刷新。
      if (!(e instanceof ApiError && e.status === 404 && e.raw === "会话不存在")) { setBroken(cid); return; }
      fail(e);
      gone.current.add(cid);
      setChats((l) => (l ? remember("agents:chats", l.filter((c) => c.id !== cid)) : l));
      go({}, true);
      loadList();
    }), [show, go, loadList]);
  useEffect(() => { loadList(); }, [loadList]);
  useEffect(() => {
    if (!id) return;
    setRaw((c) => (c?.id === id ? c : cached<AgentChat>("agents:chat:" + id) ?? null));
    loadChat(id);
  }, [id, loadChat]);

  const tasks = params.has("tasks"); // 从“定时”页点过来的，直接打开定时工作
  // 打开一个人就固定是哪个话题：别处来了新话题（定时工作、另一台设备），也不会把正在看、正在写的换掉。
  useEffect(() => {
    if (!chats || !settled || !person || chatId || fresh) return;
    go(id ? { chat: id, ...(tasks ? { tasks: "1" } : {}) } : { with: person.key, new: "1", ...(tasks ? { tasks: "1" } : {}) }, true);
  }, [chats, settled, person, chatId, fresh, id, tasks, go]);
  // 主 Agent 指定好了就离开那一页。
  useEffect(() => { if (withKey === SETUP && info?.main) go({}, true); }, [withKey, info?.main, go]);

  // 还没回复完的请求有变化时刷新；实时推送断了的话，每 15 秒也会刷一次。智能体的定时工作自己开始时也刷新。
  const waiting = [...new Set([...(chats ?? []).flatMap((c) => c.open), ...(chat?.turns.at(-1)?.replies.filter(isOpen).map((r) => r.request) ?? [])])];
  const sig = waiting.map((q) => { const r = requests.find((x) => x.id === q); return q + ":" + (r ? r.state + r.targets.map((x) => x.state).join() : ""); }).join("|");
  const refresh = useCallback(() => { loadList(); if (now.current) loadChat(now.current); }, [loadList, loadChat]);
  const seen = useRef("");
  useEffect(() => {
    if (sig === seen.current) return;
    seen.current = sig;
    if (sig) refresh();
  }, [sig, refresh]);
  useEffect(() => { if (chatsAt) refresh(); }, [chatsAt, refresh]);
  useEffect(() => { window.addEventListener("hostower:reconnected", refresh); return () => window.removeEventListener("hostower:reconnected", refresh); }, [refresh]);
  useEffect(() => {
    if (!waiting.length) return;
    const timer = setInterval(refresh, 15_000);
    return () => clearInterval(timer);
  }, [waiting.length > 0, refresh]); // eslint-disable-line react-hooks/exhaustive-deps

  const looking = loading || checking || !info || chats === null; // 名单还没齐，先别说找不到
  const viewing = narrow && home ? "" : id;
  const unread = useUnread(chats, viewing);

  // 现在开着的是谁的哪个会话；离开这一页以后是空的。
  const spot = useRef(""), alive = useRef(true);
  spot.current = (person?.key ?? "") + " " + id + (fresh ? " new" : "");
  useEffect(() => { alive.current = true; return () => { alive.current = false; }; }, []);
  // 新话题有了编号以后，输入框还是原来那个（key 不变），光标和正在打的字都不断；下一个新话题再换一个。
  const born = useRef({ id: "", key: "" }), nth = useRef(0);
  useEffect(() => { if (id && id === born.current.id) nth.current++; }, [id]);
  const boxKey = !id ? "new" + nth.current : id === born.current.id ? born.current.key : id;
  /** moved 在新话题有了编号时调用，不管现在还开没开着它。 */
  const send = async (body: ChatSend, moved?: (id: string) => void) => {
    const from = spot.current, here = () => alive.current && spot.current === from;
    try {
      const res = await api.sendChat(body);
      if (here()) { now.current = res.chat.id; show(res.chat); } else remember("agents:chat:" + res.chat.id, res.chat);
      await loadList();
      if (res.chat.id !== id || fresh) {
        moved?.(res.chat.id);
        if (here()) { born.current = { id: res.chat.id, key: "new" + nth.current }; go({ chat: res.chat.id }, true); } // 等的时候已经去别处了就不拉回来
      }
      if (res.error) toast(ts(res.error), "err");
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

  const [find, setFind] = useState<FindIn | null>(null);
  const [box, setBox] = useState<Box | null>(null);
  const [ran, setRan] = useState(0); // 点过几次“马上做一次”
  useEffect(() => { setFind((f) => (f?.turn === undefined ? null : f)); setBox(tasks && person?.slots[0]?.profile ? "tasks" : null); }, [id, person?.key, tasks]); // eslint-disable-line react-hooks/exhaustive-deps
  const open = (k: string) => { setFind(null); go({ with: k }); };
  // 去这个人最近的话题。先取列表：结果可能刚放进一个新话题。
  const latest = (k: string) => loadList().then(() => go({ with: k }, true));
  // 删掉的话题先从列表里去掉再走，免得又去取它。
  const dropped = (cid: string, to: Record<string, string>) => { setChats((l) => remember("agents:chats", (l ?? []).filter((c) => c.id !== cid))); go(to, true); loadList(); };
  const newGroup = async (peers: ChatPeer[], name: string, here: () => boolean) => {
    if (name) { try { await api.nameGroup(peers, name); await loadList(); } catch (e) { fail(e); return; } }
    if (!here()) return;
    setBox(null);
    open(personKey(peers));
  };

  return (
    <div className={"chat-page" + (home ? " home" : " talking")}>
      <PeopleList people={people} now={setting ? SETUP : narrow && home ? "" : person?.key ?? ""} requests={requests} unread={unread} canCreate={owner} setup={setup ? "choose" : owner && info?.main && !lead && !checking && slots.length > 0 ? "match" : ""} loading={loading || chats === null || !info}
        onSetup={() => (setup ? open(SETUP) : setBox("match"))} onOpen={open} onHit={(c, word) => { setFind({ word, turn: Math.max(0, c.turn) }); go({ chat: c.id }); }} onBot={() => nav(botEditURL())} onGroup={() => setBox("group")} />
      <section className="chat-main">
        {setting && info ? <>
          <div className="chat-bare"><button className="chat-round" onClick={() => go({})} title={t("返回")} aria-label={t("返回")}><ChevronLeft /></button></div>
          <div className="chat-view"><div className="chat-scroll"><div className="chat-col mid">{loading ? <span className="muted chat-nobody">{t("正在查看各台主机上的助手…")}</span> : <LeadSetup slots={slots} info={info} home={Object.values(crews).some((c) => c.hermes.length > 0)} setInfo={setInfo} />}</div></div></div>
        </> : person ? (
          <Talk ran={ran} key={person.key} p={person} people={people} chat={chat} id={id} boxKey={boxKey} chats={chats ?? []} narrow={narrow} owner={owner} setInfo={setInfo} bots={bots} others={people.some((x) => x.key !== person.key && x.chats.some(unread))}
            unread={unread} find={find} setFind={setFind} setBox={setBox} go={go} send={send} stop={stop} reload={refresh} onDropped={dropped} broken={broken === id} />
        ) : (<>
          {!home && <div className="chat-bare"><button className="chat-round" onClick={() => go({})} title={t("会话列表")} aria-label={t("会话列表")}><ChevronLeft /></button></div>}
          <div className="chat-view"><div className="chat-scroll"><div className="chat-col mid chat-nobody">
            {!home ? (broken && broken === chatId) || (lost && !chats) ? <Unread onRetry={refresh} />
              : looking || chatId ? <span className="muted">{t("正在读取…")}</span>
              : <><MessageSquareDashed size={34} /><b>{t("找不到这个助手")}</b><span className="muted">{t("它可能已经卸载或删除，也可能是那台主机离线了。")}</span></>
            : !loading && info && chats && !people.length ? <><MessageSquareDashed size={34} /><b>{t("还没有能聊的助手")}</b><span className="muted">{t("在“应用”里给主机装一个 Hermes、Claude Code 或 Codex，装好后会出现在这里。")}</span><Link className="btn primary" to="/apps">{t("去应用里安装")}</Link></> : null}
          </div></div></div>
        </>)}
      </section>
      {box === "group" && <GroupDialog people={people} onClose={() => setBox(null)} onOpen={newGroup} />}
      {(box === "lead" || box === "match") && info && <MainDialog info={info} slots={slots} match={box === "match"} first={box === "lead" && person && !person.lead && !setting ? person.key : undefined} setInfo={setInfo} onClose={() => setBox(null)} />}
      {box === "members" && person && <MembersDialog p={person} people={people} onClose={() => setBox(null)} onSaved={() => { setBox(null); loadList(); }} />}
      {box === "library" && person && <LibraryDialog p={person} onClose={() => setBox(null)} />}
      {box === "tasks" && person?.slots[0]?.profile && <TasksDialog b={person.slots[0].card as BotCard} onClose={() => { setBox(null); if (tasks) go(id ? { chat: id } : { with: person.key, new: "1" }, true); }} onRan={() => { setRan((n) => n + 1); latest(person.key); }} />}
    </div>
  );
}

/** 会话没读到（断网、面板在重启）：留在原地，能再读一次。 */
function Unread({ onRetry }: { onRetry: () => void }) {
  const t = useT();
  return <><MessageSquareDashed size={34} /><b>{t("没读到这段对话")}</b><span className="muted">{t("网络断了，或者面板正在重启。")}</span><button className="btn" onClick={onRetry}>{t("再试一次")}</button></>;
}

type Box = "group" | "members" | "library" | "tasks" | "lead" | "match";

/** 还没聊过的群：按编号里的成员拼出来；有成员不在了就没有这个群。 */
function groupOf(k: string, people: Person[], groups: Record<string, string>): Person | undefined {
  if (!k.startsWith("g:")) return undefined;
  const list = k.slice(2).split("+").map((x) => people.find((p) => p.key === x));
  if (list.length < 2 || list.some((p) => !p)) return undefined;
  const all = list as Person[];
  return { key: k, peers: all.map((p) => p.peers[0]), slots: all.map((p) => p.slots[0]), ...groupName(k, all.map((p) => p.name), groups), chats: [] };
}

/** 和一个人（或一个群）的对话：标题、话题、对话和输入框。 */
function Talk({ p, ran, people, chat, id, boxKey, chats, narrow, owner, setInfo, bots, others, unread, find, setFind, setBox, go, send, stop, reload, onDropped, broken }: {
  p: Person; ran: number; people: Person[]; chat: AgentChat | null; id: string; boxKey: string; chats: ChatBrief[]; narrow: boolean; owner: boolean; setInfo: (r: CrewInfo) => void; bots: Slot[]; others: boolean; unread: (c: ChatBrief) => boolean;
  find: FindIn | null; setFind: (f: FindIn | null) => void; setBox: (b: Box) => void; go: (to: Record<string, string>, replace?: boolean) => void; send: (body: ChatSend, moved?: (id: string) => void) => Promise<boolean>; stop: () => void; reload: () => void; onDropped: (id: string, to: Record<string, string>) => void; broken: boolean;
}) {
  const t = useT();
  const nav = useNavigate();
  const hosts = useStore((s) => s.hosts);
  const requests = useStore((s) => s.requests);
  const working = useWorking();
  const removeBot = useBotDelete(setInfo);
  const group = isGroup(p);
  const bot = !group && p.slots[0]?.profile ? (p.slots[0].card as BotCard) : undefined;
  const off = (host: string) => { const h = hosts.find((x) => x.name === host); return !!h && h.status.known && !h.status.online; };
  const nameOf = (x: Named) => slotName(p.slots.find((s) => key(s) === key(x)) ?? x);
  // 群里重名的写上在哪台主机，同一台上还重名的再写是第几个，和 @ 的写法对得上。
  const whereOf = (x: Named) => (p.peers.some((y) => key(y) !== key(x) && nameOf(y) === nameOf(x)) ? x.host + nthOf(key(x), people) : "");
  const topic = chats.find((c) => c.id === id);
  const busy = !!chat?.turns.at(-1)?.replies.some(isOpen);
  const older = p.chats[p.chats.findIndex((c) => c.id === id) + 1];
  const canFresh = !p.gone && p.chats.length > 0 && !!id;

  // 有资料才有资料库的按钮；智能体有自己的记忆，一直有。
  const [files, setFiles] = useState(false);
  const last = p.chats[0]?.at, keys = p.peers.map(key).join("|");
  useEffect(() => {
    if (bot || !last) return;
    let on = true;
    api.chatLibrary(keys.split("|")).then((r) => { if (on) setFiles(r.files.length > 0); }).catch(() => {});
    return () => { on = false; };
  }, [keys, last, !bot]); // eslint-disable-line react-hooks/exhaustive-deps
  const hasLib = files || !!bot;

  const rename = async () => {
    const name = await askText(t("话题叫什么"), { title: t("重命名话题"), initial: topic?.title, maxLength: 80, confirmLabel: t("保存") });
    if (!name || name === topic?.title) return;
    try { await api.renameChat(id, name); reload(); } catch (e) { fail(e); }
  };
  const drop = async () => {
    if (!topic || !(await askConfirm(t("删除话题“{name}”？只删这份聊天记录，请求和审计都还在。", { name: topic.title }), { confirmLabel: t("删除"), danger: true }))) return;
    try { await api.deleteChat(id); onDropped(id, p.chats.length > 1 || !p.gone ? { with: p.key } : {}); } catch (e) { fail(e); }
  };
  const say = (s: string) => [s, t("话题"), missed && t("别的话题有新回复")].filter(Boolean).join(" · "); // 念给读屏听的：先是看得见的那几个字
  const missed = p.chats.some((c) => c.id !== id && unread(c)) && <i className="chat-dot" title={t("别的话题有新回复")} />; // 没看过的在别的话题里
  const hero = useRef<HTMLDivElement>(null); // 手机上点名字换话题；“更多”里的“话题”打开的是同一个菜单
  const freshTopic = () => { setFind(null); go({ with: p.key, new: "1" }); };
  const topics: DropItem[] = [
    ...(canFresh ? [{ icon: SquarePen, label: t("新话题"), act: freshTopic }] : []),
    ...p.chats.map((c, i) => ({ label: c.title, side: <>{c.id !== id && unread(c) && <i className="chat-dot" title={t("有新回复")} />}<time>{shortTime(c.at)}</time></>, on: c.id === id, line: i === 0 && canFresh, act: () => { setFind(null); go({ chat: c.id }); } })),
  ];
  const more: (DropItem | false)[] = [
    !!bot && owner && { icon: Settings2, label: t("查看资料"), act: () => nav(botEditURL(bot)) },
    !bot && !group && { icon: Settings2, label: t("查看资料"), act: () => nav("/agents?view=team") },
    owner && !group && (p.lead ? { icon: ArrowLeftRight, label: t("替换主 Agent…"), act: () => setBox("lead") }
      : (!!bot || !!p.slots[0]?.seen && p.slots[0].kind in leadFit) && { icon: Crown, label: t("设为主 Agent"), act: () => setBox("lead") }),
    group && { icon: Users, label: t("群名和成员"), act: () => setBox("members") },
    !!topic && { icon: Pencil, label: t("重命名话题"), act: rename },
    narrow && p.chats.length > 1 && { icon: MessagesSquare, label: t("话题"), side: <span className="muted num">{p.chats.length}</span>, act: () => hero.current?.querySelector("button")?.click() },
    !!topic && { icon: Search, label: t("在聊天中查找"), act: () => setFind({ word: "" }) },
    hasLib && { icon: Library, label: t("资料库"), act: () => setBox("library") },
    !!bot && owner && { icon: CalendarClock, label: t("定时工作"), act: () => setBox("tasks") },
    !!topic && { icon: Trash2, label: t("删除话题"), line: true, act: drop },
    !!bot && owner && !p.lead && { icon: Trash2, label: t("删除智能体"), danger: true, line: !topic, act: () => removeBot(bot, () => go({}, true)) },
  ];
  const where = p.peers[0].host;
  const sub = p.gone ? t("已删除") : group ? p.members ?? t("{n} 个成员", { n: p.peers.length }) : off(where) ? t("{host} 离线", { host: where }) : working.has(p.key) && !busy ? t("正在干活") : p.duty || (p.peers[0].profile ? "" : title(p.peers[0].kind) + " · " + where);
  const mood = off(where) ? "sleep" : busy || working.has(p.key) ? "busy" : "idle";
  const moreBtn = more.some(Boolean) && <Drop className="chat-round" label={t("更多")} items={more}><Ellipsis /></Drop>;

  // 目录：在主机上直接运行、没登记过目录的助手，新话题要填一个。
  const [dir, setDir] = useState("");
  const onHost = p.slots.filter((s) => !s.container && !s.profile);
  const unsure = p.slots.some((s) => !s.seen && !s.card && !s.profile); // 还没查到它装在哪里，先不能发
  const needDir = !id && !unsure && onHost.some((s) => !s.card?.dir) && !dir.trim();
  const loose = onHost.find((s) => unconfined(s.kind));
  const peers = p.slots.map((s) => { const { name: _, face: __, ...x } = peerOf(s); return { ...x, dir: s.container || s.profile ? undefined : dir.trim() || s.card?.dir }; });
  const ready = !p.slots.length || (unsure && !id) ? false : !!id || peers.every((x) => x.container || x.profile || x.dir?.startsWith("/"));
  const members = useMemo<Member[] | undefined>(() => {
    if (!group) return undefined;
    const names = p.peers.map((x) => slotName(p.slots.find((s) => key(s) === key(x)) ?? x).replace(/\s+/g, ""));
    // 重名的带上主机名；同一台主机上还重名的再写是第几个，@ 谁才分得清。
    const full = p.peers.map((x, i) => (names.filter((n) => n === names[i]).length > 1 ? names[i] + "·" + x.host + nthOf(key(x), people) : names[i]));
    return p.peers.map((x, i) => ({ key: key(x), label: full[i], s: p.slots.find((s) => key(s) === key(x)) ?? x }));
  }, [group, p, people]);
  const lastTune = chat?.turns.filter((x) => !x.summary && !x.auto).at(-1);
  const who: Who[] = p.slots;
  const again = (turn: ChatTurn, r: ChatReply) => send({ chat: id, text: turn.text, write: turn.write, model: turn.model, effort: turn.effort, provider: turn.provider, ...(turn.summary ? { summary: key(r) } : group ? { to: [key(r)] } : {}) });
  // 常用任务：点一下填进输入框，再按需要改。智能体各有各的事，不给。
  const starters = bot || group ? [] : [
    [t("检查磁盘、内存和错误日志"), t("检查磁盘、内存和最近的错误日志，有异常就说明原因和建议的处理办法，不要改动任何文件。")],
    [t("审查最近的改动"), t("审查工作目录里最近的改动（git diff），指出可能的问题和风险。")],
    [t("摸清这个项目"), t("看看这个项目是做什么的、怎么构建和运行，整理成一份简短的说明。")],
  ];
  return <>
    {narrow ? (
      <header className="chat-head">
        <span className="chat-veil" aria-hidden><i /><i /><i /></span>
        <button className="chat-round" onClick={() => go({})} title={t("会话列表")} aria-label={t("会话列表")}><ChevronLeft />{others && <i className="chat-dot" />}</button>
        <div className="chat-hero" ref={hero}>
          <PersonFace p={p} size={76} mood={mood} />
          {topics.length ? <Drop className="chat-name" label={say(p.name)} side="center" width={300} items={topics}><b>{p.name}</b>{missed}</Drop>
            : <span className="chat-name"><b>{p.name}</b></span>}
        </div>
        {moreBtn || <span className="chat-round ghost" />}
      </header>
    ) : (
      <header className="chat-head">
        <PersonFace p={p} size={40} mood={mood} />
        <div className="chat-title">
          <b><span title={group ? p.peers.map((x) => nameOf(x) + " · " + x.host).join("\n") : undefined}>{p.name}</span></b>
          {sub && <span title={sub}>{sub}</span>}
        </div>
        {topics.length > 0 && (id ? <Drop className="chat-topic" label={say(topic?.title ?? "")} width={300} items={topics}><span>{topic?.title ?? t("话题")}</span>{missed}<ChevronDown size={14} /></Drop>
          : <Drop className="chat-topic" label={say(t("新话题"))} width={300} items={topics}><span>{t("新话题")}</span>{missed}<ChevronDown size={14} /></Drop>)}
        {canFresh && <button className="chat-round" onClick={freshTopic} title={t("新话题")} aria-label={t("新话题")}><SquarePen /></button>}
        {hasLib && <button className="chat-round" onClick={() => setBox("library")} title={t("资料库")} aria-label={t("资料库")}><Library /></button>}
        {moreBtn}
      </header>
    )}
    {id
      ? chat ? <Thread key={"thread:" + chat.id} chat={chat} group={group} nameOf={nameOf} whereOf={whereOf} mate={(host, profile) => bots.find((b) => b.host === host && b.profile === profile)?.card?.name ?? profile} older={older} onOlder={() => { setFind(null); go({ chat: older.id }); }} ran={ran} requests={requests} find={find} setFind={setFind} onRetry={p.gone ? undefined : again}
        onSummary={(by) => send({ chat: id, text: t("下面是同一个任务在几台主机上分别执行的结果，按主机分段。请对比各台的结论：哪些一致、哪些不一致、需要人注意什么，最后给出简短的建议。"), summary: by })} />
        : <div className="chat-view">{broken && <div className="chat-scroll"><div className="chat-col mid chat-nobody"><Unread onRetry={reload} /></div></div>}</div>
      : <div className="chat-view"><div className="chat-scroll"><div className="chat-col mid chat-start">
        {!narrow && <PersonFace p={p} size={92} mood={mood} follow />}
        {!narrow && <h2>{p.name}</h2>}
        {(p.duty || p.members) && <p>{p.duty || p.members}</p>}
        {bot && !bot.persona && <span className="muted">{t("还没写设定：先告诉它你想让它做什么、资料从哪里来、哪些事先问你，它会记住。")}</span>}
        {p.lead && <span className="muted">{t("主 Agent 自己做，或者分给合适的助手；每个任务照常判级、审批。")}</span>}
        {group && <span className="muted">{t("你说一句大家都回答；输入 @ 选一个，就只有它回答。")}</span>}
        {loose && <div className="note warn"><TriangleAlert /><span>{t("{name} 没有只读模式：它拿到的是读写文件和联网查询的工具（不给终端），能改登录账号够得着的任何文件。这类任务固定按 L2 审批。", { name: title(loose.kind) })}</span></div>}
      </div></div></div>}
    {p.gone ? <div className="chat-compose"><div className="chat-col"><div className="chat-gone">{t("里面有智能体已经删掉了，这个会话只能看，不能接着聊。")}</div></div></div>
      : <Composer key={boxKey} id={id || p.key} who={who} members={members} busy={busy} onStop={stop} ready={ready && (!id || !!chat)} send={send}
        start={lastTune && { model: lastTune.model, effort: lastTune.effort, provider: lastTune.provider }}
        placeholder={group ? t("说点什么，@ 谁就只问谁") : t("向 {name} 提问", { name: p.name })}
        make={(text, write, tune) => (id ? { chat: id, text, write, ...tune } : { peers, text, write, ...tune })}
        dir={!id && !unsure && onHost.length ? { value: dir, set: setDir, need: needDir, hint: onHost.some((s) => !s.card?.dir) ? "/srv/app" : t("用各助手卡片上的目录") } : undefined}
        extra={(set, empty) => !id && empty && starters.length > 0 && <div className="chat-ideas">{starters.map(([label, text]) => <button key={label} title={text} onClick={() => set(text)}>{label}</button>)}</div>}
        note={needDir ? t("它还没登记，要先填一个工作目录。") : undefined} />}
  </>;
}

// ---------- 先指定主 Agent ----------

function LeadSetup({ slots, info, home, setInfo }: { slots: Slot[]; info: CrewInfo; home: boolean; setInfo: (r: CrewInfo) => void }) {
  const t = useT();
  const owner = useStore((s) => s.boot?.user?.role === "owner");
  const hosts = useStore((s) => s.hosts);
  const picks = useMemo(() => recommendLead(slots, info.tokens ?? [], hosts), [slots, info, hosts.map((h) => h.name + h.status.online).join()]); // eslint-disable-line react-hooks/exhaustive-deps
  const [choosing, setChoosing] = useState<{ first?: string } | null>(null);
  const bots = botSlots(info.bots), next = nextBot(info);
  const dialog = choosing && <MainDialog info={info} slots={slots} first={choosing.first} setInfo={setInfo} onClose={() => setChoosing(null)} />;
  // 装了 Hermes 的：自己建一个来当，名字、性格都是自己的；建过的挑一个。
  if (home || bots.length) {
    return (
      <div className="bot-none lead-none">
        <span className="bot-trio">{(bots.length > 2 ? bots.slice(0, 3).map((b) => b.face) : ["spark.amber", "ball.ink", "bloom.pink"]).map((f, i) => <BotFace key={i} face={f} size={i === 1 ? 84 : 66} live />)}</span>
        <b>{next ? t(nextOpen(info) ? (next.ready ? "正在让 {name} 接上 Hostower" : "正在建 {name}") : next.ready ? "{name} 没接上" : "{name} 没建成", { name: next.name }) : bots.length ? t("选一个当主 Agent") : t("先建一个主 Agent")}</b>
        <span className="muted">{t("有事就跟主 Agent 说：它自己做，或者分给合适的助手再汇总。名字、介绍和设定都由你定，以后随时能改。")}</span>
        {!owner ? <span className="muted">{t("只有所有者能指定主 Agent")}</span> : (
          <div className="lead-none-acts">
            {next ? <button className="btn primary" onClick={() => setChoosing({})}>{t("看看进度")}</button>
              : bots.length ? <button className="btn primary" onClick={() => setChoosing({ first: key(bots[0]) })}><Crown />{t("选一个")}</button>
              : <><Link className="btn primary" to={botEditURL() + "&main=1"}><Plus />{t("新建智能体")}</Link>
                <button className="btn" onClick={() => setChoosing({})}>{t("用已有的助手")}</button></>}
          </div>
        )}
        {dialog}
      </div>
    );
  }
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
            : picks[0].connected ? <button className="btn primary" onClick={() => setChoosing({ first: key(picks[0].slot) })}><Crown />{t("设为主 Agent")}</button>
            : <Link className="btn primary" to="/apps">{t("先去接入 MCP")}</Link>}
        </div>
      ) : (
        <span className="hint">{t("还没有能当主 Agent 的助手：在“应用”里装一个 Claude Code、Codex、Hermes 或 OpenClaw，再在“已安装”里把它连接到 Hostower。")} <Link to="/apps">{t("去应用里安装")}</Link></span>
      )}
      {picks.length > 0 && !picks[0].connected && <span className="hint">{t("在“应用 → 已安装”里点它的“连接到 Hostower”，接入后回到这里指定。")}</span>}
      {owner && <button className="btn lead-other" onClick={() => setChoosing({})}><Users />{t("选别的助手")}<ChevronRight className="lead-other-go" /></button>}
      {dialog}
    </div>
  );
}
