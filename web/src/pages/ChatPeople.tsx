// 会话按“和谁聊”排：一个智能体、一个助手是一行，几个助手一起聊过就是一个群。和同一个人的几个会话是几个话题。
// 这里只有归并、未读和左边那一列；对话在 ChatThread.tsx，拼在一起的是 AgentChat.tsx。
import { useEffect, useMemo, useState, type ReactNode } from "react";
import { ChevronDown, Crown, Plus, Search, TriangleAlert, Users, X } from "lucide-react";
import { api, type AgentCard, type BotCard, type ChatBrief, type ChatHit, type ChatPeer, type Req } from "../api";
import { formatStamp, lang, t as tr, timeZone, useT } from "../i18n";
import { At } from "../at";
import { Drop } from "../drop";
import { useDebounced } from "../ui";
import { agents } from "./agentmeta";
import { LeadMark, SlotFace, slotKey, title, type Slot } from "./AgentCrew";
import { Dots } from "./AgentSteps";
import type { Mood } from "./BotFace";

export interface Person {
  /** 主机/种类，智能体再加编号；群是 g:成员+成员。 */
  key: string;
  peers: ChatPeer[];
  /** 现在还在的成员。 */
  slots: Slot[];
  name: string;
  duty?: string;
  /** 起过名字的群：成员都叫什么。 */
  members?: string;
  lead?: boolean;
  /** 里面有智能体已经删掉了：只能看。 */
  gone?: boolean;
  /** 建过智能体的 Hermes 自己，没聊过、也不是主 Agent：平时找的是里面的智能体，列表里不单独占一行，搜得到。 */
  bare?: boolean;
  /** 和它的话题，新的在前。 */
  chats: ChatBrief[];
}

export const isGroup = (p: { peers: ChatPeer[] }) => p.peers.length > 1;
export const personKey = (peers: ChatPeer[]) => (peers.length === 1 ? slotKey(peers[0]) : "g:" + peers.map(slotKey).sort().join("+"));
export const personURL = (key: string) => "/agents?with=" + encodeURIComponent(key);

/** 一个助手叫什么：智能体和登记过的用名字，别的写它是哪一种。 */
export const slotName = (s: { kind: string; profile?: string; name?: string; card?: AgentCard }) => s.card?.name ?? (s.profile ? s.name || tr("智能体") : title(s.kind));

/** 把助手、智能体和会话归到每个人名下。helpers 是主机上的助手，bots 是智能体；known 是名单已经取到了，这时才说得准谁已经删掉；groups 是起过的群名。 */
export function peopleOf(helpers: Slot[], bots: Slot[], lead: Slot | undefined, chats: ChatBrief[], known: boolean, groups: Record<string, string>): Person[] {
  const m = new Map<string, Person>();
  const all = new Map([...helpers, ...bots].map((s) => [slotKey(s), s]));
  const add = (s: Slot) => {
    const key = slotKey(s);
    if (!m.has(key)) m.set(key, { key, peers: [peerOf(s)], slots: [s], name: slotName(s), duty: s.card?.duty, lead: !!lead && key === slotKey(lead), chats: [] });
  };
  if (lead) add(lead);
  bots.forEach(add);
  helpers.forEach(add);
  for (const c of chats) {
    const key = personKey(c.peers);
    let p = m.get(key);
    if (!p) {
      const slots = c.peers.map((x) => all.get(slotKey(x)) ?? (x.profile && known ? null : { ...x, kind: x.kind as Slot["kind"], seen: false }));
      m.set(key, p = { key, peers: c.peers, slots: slots.filter((s) => s !== null), ...groupName(key, c.peers.map((x, i) => slotName(slots[i] ?? x)), groups), gone: slots.some((s) => s === null), chats: [] });
    }
    p.chats.push(c);
  }
  for (const s of helpers) {
    const p = m.get(slotKey(s));
    if (p && s.kind === "hermes" && !p.lead && !p.chats.length) p.bare = bots.some((b) => b.host === s.host && b.container === s.container);
  }
  // 主 Agent 一直在最前面。别的聊过的按最近排；没聊过的保持原来的顺序：智能体、助手，最后是空的 Hermes。
  return [...m.values()].sort((a, b) => Number(!!b.lead) - Number(!!a.lead) || (b.chats[0]?.at ?? "").localeCompare(a.chats[0]?.at ?? "") || Number(!!a.bare) - Number(!!b.bare));
}
/** 群叫什么：起过名字的用名字，没起过的写成员。 */
export function groupName(key: string, names: string[], groups: Record<string, string>): { name: string; members?: string } {
  const own = groups[key.slice(2)], all = names.join(tr("、"));
  return own ? { name: own, members: all } : { name: all };
}
/** 同一台主机上重名的助手是第几个（按编号排，不随聊天先后变），不重名是空的。名单、点名和回复上写的是同一个数。 */
export function nthOf(k: string, people: Person[]): string {
  const bare = (p: Person) => p.name.replace(/\s+/g, "") + " " + p.peers[0].host;
  const me = people.find((p) => p.key === k);
  const same = me && !isGroup(me) ? people.filter((p) => !isGroup(p) && bare(p) === bare(me)).map((p) => p.key).sort() : [];
  return same.length > 1 ? "·" + (same.indexOf(k) + 1) : "";
}
export const peerOf = (s: Slot): ChatPeer => ({ host: s.host, kind: s.kind, container: s.container, profile: s.profile, dir: s.container ? undefined : s.card?.dir, name: s.profile ? s.card?.name : undefined, face: s.face });

/** 群里的头像叠在一起，最多两个。 */
export function PersonFace({ p, size, mood, follow }: { p: { peers: ChatPeer[]; slots?: Slot[]; gone?: boolean; lead?: boolean }; size: number; mood?: Mood; follow?: boolean }) {
  const list = p.peers.filter((x) => agents.some((a) => a.id === x.kind)).slice(0, 2);
  const faceOf = (x: ChatPeer) => p.slots?.find((s) => slotKey(s) === slotKey(x)) ?? x;
  if (list.length < 2) return <span className={"p-face" + (p.gone ? " gone" : "")} style={{ width: size, height: size }}>{list[0] && <SlotFace s={faceOf(list[0])} px={size} mood={mood} follow={follow} />}{p.lead && <LeadMark face={list[0] && faceOf(list[0]).face} />}</span>;
  return <span className={"p-face two" + (p.gone ? " gone" : "")} style={{ width: size, height: size }}>{list.map((x) => <SlotFace key={slotKey(x)} s={faceOf(x)} px={Math.round(size * 0.64)} mood={mood} />)}</span>;
}

// ---------- 时间和文字 ----------

/** 今天写几点，昨天写昨天，一周内写星期几，更早写日期。 */
export function shortTime(at: string): string {
  const stamp = formatStamp(at), today = formatStamp(Date.now()).slice(0, 10), d = stamp.slice(0, 10);
  const days = Math.round((Date.parse(today) - Date.parse(d)) / 86400_000);
  if (days <= 0) return stamp.slice(11, 16);
  if (days === 1) return tr("昨天");
  if (days < 7) return new Intl.DateTimeFormat(lang(), { weekday: "short", timeZone: timeZone() }).format(new Date(at));
  return new Intl.DateTimeFormat(lang(), { month: "numeric", day: "numeric", year: d.slice(0, 4) === today.slice(0, 4) ? undefined : "numeric", timeZone: timeZone() }).format(new Date(at));
}
/** 单独看也说得清是哪天几点：今天 20:16、昨天 20:16、12/3 20:16。 */
export function dayTime(at: string): string {
  const stamp = formatStamp(at), today = formatStamp(Date.now()).slice(0, 10), d = stamp.slice(0, 10), clock = stamp.slice(11, 16);
  const days = Math.round((Date.parse(today) - Date.parse(d)) / 86400_000);
  if (days <= 1) return `${days <= 0 ? tr("今天") : tr("昨天")} ${clock}`;
  return new Intl.DateTimeFormat(lang(), { month: "numeric", day: "numeric", year: d.slice(0, 4) === today.slice(0, 4) ? undefined : "numeric", timeZone: timeZone() }).format(new Date(at)) + " " + clock;
}
/** 去掉 Markdown 的记号，压成一行，给列表里的最后一句用。 */
export const plainLine = (s: string) => s.replace(/```\w*|^\s*(#{1,6}|>|[-*+]|\d+[.)])\s+/gm, " ").replace(/\|[-: |]+\|/g, " ").replace(/\*\*|__|`/g, "").replace(/\|/g, " ").replace(/\[([^\]]*)\]\([^)]*\)/g, "$1").replace(/\s+/g, " ").trim();

// ---------- 未读 ----------

// 每个会话看到哪里记在这个浏览器里：最后一条的时间，加上回复完了没有。第一次用时，已有的都算看过。
const READ = "hostower.chat.read";
const markOf = (c: ChatBrief) => c.at + (c.open.length ? "…" : "");
const readMap = (): Record<string, string> | null => { try { return JSON.parse(localStorage.getItem(READ) ?? "null"); } catch { return null; } };
export function useUnread(chats: ChatBrief[] | null, viewing: string): (c: ChatBrief) => boolean {
  const [map, setMap] = useState(readMap);
  const [front, setFront] = useState(() => document.visibilityState === "visible");
  useEffect(() => { const f = () => setFront(document.visibilityState === "visible"); document.addEventListener("visibilitychange", f); return () => document.removeEventListener("visibilitychange", f); }, []);
  useEffect(() => {
    if (!chats) return;
    const old = map ?? {};
    const next = Object.fromEntries(chats.flatMap((c) => { const v = !map || (front && c.id === viewing) ? markOf(c) : old[c.id]; return v ? [[c.id, v]] : []; }));
    if (map && Object.keys(next).length === Object.keys(old).length && Object.entries(next).every(([k, v]) => old[k] === v)) return;
    try { localStorage.setItem(READ, JSON.stringify(next)); } catch { /* 存不下就算了 */ }
    setMap(next);
  }, [chats, viewing, front, map]);
  return (c) => !!map && c.id !== viewing && !c.open.length && map[c.id] !== markOf(c);
}

// ---------- 左边一列 ----------

const FOLD = 8;

export function PeopleList({ people, now, requests, unread, canCreate, setup, loading, onSetup, onOpen, onHit, onBot, onGroup }: {
  people: Person[]; now: string; requests: Req[]; unread: (c: ChatBrief) => boolean; canCreate: boolean; setup: "" | "choose" | "match"; loading: boolean;
  onSetup: () => void; onOpen: (key: string) => void; onHit: (c: ChatHit, word: string) => void; onBot: () => void; onGroup: () => void;
}) {
  const t = useT();
  const [q, setQ] = useState("");
  const [all, setAll] = useState(false);
  const word = useDebounced(q.trim(), 220);
  const [hits, setHits] = useState<ChatHit[] | null>(null);
  useEffect(() => {
    if (!word) { setHits(null); return; }
    let on = true;
    api.findChats(word).then((r) => { if (on) setHits(r.chats); }).catch(() => { if (on) setHits([]); });
    return () => { on = false; };
  }, [word]);
  const names = useMemo(() => new Map(people.map((p) => [p.key, p])), [people]);
  const typed = q.trim().toLowerCase();
  const found = typed ? people.filter((p) => [p.name, p.members, p.duty].join(" ").toLowerCase().includes(typed)) : people.filter((p) => !p.bare || p.key === now);
  // 没聊过的助手多的时候收起来；智能体和主 Agent 一直在。
  const quiet = !typed && found.length > FOLD && !all ? found.filter((p) => !p.chats.length && !p.lead && !p.peers[0].profile && p.key !== now) : [];
  const shown = quiet.length > 1 ? found.filter((p) => !quiet.includes(p)) : found;
  const several = new Set(found.map((p) => p.name).filter((n, i, l) => l.indexOf(n) !== i));
  return (
    <aside className="chat-side">
      <div className="chat-side-top">
        <label className="chat-find"><Search size={15} /><input value={q} onChange={(e) => setQ(e.target.value)} placeholder={t("搜索聊天")} aria-label={t("搜索聊天")} spellCheck={false} autoComplete="off" enterKeyHint="search" onKeyDown={(e) => { if (e.key === "Escape") setQ(""); }} />
          {q && <button type="button" onClick={() => setQ("")} aria-label={t("清空")}><X size={14} /></button>}</label>
        <Drop className="btn icon chat-add" label={t("新建@@按钮")} items={[canCreate && { icon: Plus, label: t("新建智能体"), act: onBot }, { icon: Users, label: t("新建群聊"), act: onGroup }]}><Plus /></Drop>
      </div>
      <div className="chat-list">
        {setup && !typed && (
          <button className={"chat-item" + (now === "setup" ? " on" : "")} onClick={onSetup}>
            <span className="chat-setup"><Crown size={19} /></span>
            <span className="chat-item-text"><span className="chat-item-top"><b>{setup === "choose" ? t("先指定一个主 Agent") : t("主 Agent 还没对上是哪个助手")}</b></span><span className="chat-item-sub two">{setup === "choose" ? t("它能把事情分给合适的助手") : t("点这里选一下，就能和它聊")}</span></span>
          </button>
        )}
        {!people.length && !typed && <span className="chat-none">{loading ? t("正在查看各台主机上的助手…") : t("还没有能聊的助手")}</span>}
        {shown.map((p) => <Row key={p.key} p={p} on={p.key === now} requests={requests} unread={unread} host={several.has(p.name) && !isGroup(p) ? p.peers[0].host + nthOf(p.key, people) : ""} onOpen={onOpen} />)}
        {quiet.length > 1 && <button className="chat-more" onClick={() => setAll(true)}>{t("还有 {n} 个没聊过的助手", { n: quiet.length })}<ChevronDown size={14} /></button>}
        {typed && (
          <>
            {hits && hits.length > 0 && <span className="chat-cap">{t("聊天内容")}</span>}
            {hits?.map((c) => {
              const p = names.get(personKey(c.peers));
              return (
                <button key={c.id} className="chat-item" onClick={() => onHit(c, word)}>
                  <PersonFace p={p ?? c} size={42} />
                  <span className="chat-item-text">
                    <span className="chat-item-top"><b>{p?.name ?? c.title}</b><time>{shortTime(c.at)}</time></span>
                    <span className="chat-item-sub two"><Marked text={c.turn < 0 ? c.title : plainLine(c.text)} word={word} /></span>
                  </span>
                </button>
              );
            })}
            {hits && !hits.length && !found.length && <span className="chat-none">{t("没有找到“{q}”", { q: q.trim() })}</span>}
          </>
        )}
      </div>
    </aside>
  );
}

/** 标出找到的那几个字。 */
function Marked({ text, word }: { text: string; word: string }): ReactNode {
  const i = text.toLowerCase().indexOf(word.toLowerCase());
  return i < 0 ? text : <>{text.slice(0, i)}<mark>{text.slice(i, i + word.length)}</mark>{text.slice(i + word.length)}</>;
}

function Row({ p, on, requests, unread, host, onOpen }: { p: Person; on: boolean; requests: Req[]; unread: (c: ChatBrief) => boolean; host: string; onOpen: (key: string) => void }) {
  const t = useT();
  const last = p.chats[0];
  const busy = p.chats.find((c) => c.open.length);
  const wait = p.chats.find((c) => c.open.some((q) => requests.find((r) => r.id === q)?.state === "pending"));
  const fresh = p.chats.some(unread);
  const intro = p.duty || (p.slots[0]?.card as BotCard | undefined)?.persona?.replace(/\s+/g, " ") || (p.peers[0].profile ? t("还没聊过，打个招呼吧") : title(p.peers[0].kind) + " · " + p.peers[0].host);
  return (
    <button className={"chat-item bf-hover" + (on ? " on" : "")} title={isGroup(p) ? p.members ?? p.name : undefined} aria-current={on || undefined} onClick={() => onOpen(p.key)}>
      <PersonFace p={p} size={42} mood={busy && !wait ? "busy" : undefined} />
      <span className="chat-item-text">
        <span className="chat-item-top">
          <b>{p.name}</b>{host && <i className="mono">{host}</i>}
          {last && <time>{shortTime(last.at)}</time>}
        </span>
        <span className="chat-item-sub">
          {wait ? <span className="chat-ask">{t("等你批准@@会话")} · {wait.title}</span>
            : busy ? <span className="chat-live">{t("正在回答")}<Dots /></span>
            : <span className="ellipsis">{last?.bad && <TriangleAlert size={12} className="chat-bad" aria-label={t("没有成功")} />}{p.gone ? t("已删除") + " · " : ""}{last ? <At text={plainLine(last.last)} /> : intro}</span>}
          {fresh && <i className="chat-dot" title={t("有新回复")} aria-label={t("有新回复")} />}
        </span>
      </span>
    </button>
  );
}
