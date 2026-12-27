// 一个话题里的对话。一对一不逐条带头像：我的在右边，它的在左边，一条回复按段落拆成几个气泡；它在干活时底下才冒出会动的头像。
// 群聊里每条回复开头写一次是谁。每条消息背后是普通请求，要批准时这里就有按钮；它是怎么做的，点气泡上面那一行展开看。
import { useCallback, useEffect, useLayoutEffect, useRef, useState, type RefObject } from "react";
import { Link } from "react-router-dom";
import { ArrowDown, CalendarClock, Check, ChevronDown, ChevronUp, CircleSlash, Copy, ExternalLink, Pencil, RotateCcw, Search, Shuffle, Sigma, TriangleAlert } from "lucide-react";
import type { AgentChat, ChatBrief, ChatReply, ChatTurn, ModelSwitch, Req } from "../api";
import { backAfterApproval, fail, toast } from "../store";
import { Select } from "../controls";
import { At } from "../at";
import { Markdown } from "../markdown";
import { formatStamp, ts, useT } from "../i18n";
import { LevelBadge } from "../ui";
import { approveHere, canApproveHere } from "../quick";
import { SlotFace, slotKey as key } from "./AgentCrew";
import { AgentSteps, took } from "./AgentSteps";
import { ReplyFiles } from "./ChatFiles";
import { effortName } from "./ChatTune";
import { shortTime } from "./ChatPeople";

export const isOpen = (r: ChatReply) => r.state === "pending" || r.state === "running";
export type Named = { host: string; kind: string; profile?: string; name?: string };
/** 要在对话里找的内容；turn 是从第几条开始看（搜索结果点进来时有）。 */
export interface FindIn { word: string; turn?: number }

/** 今天只写几点，别的日子前面加上哪天。 */
function whenText(at: string): string {
  const day = shortTime(at), hm = formatStamp(at).slice(11, 16);
  return day === hm ? hm : day + " " + hm;
}

/** 把一条回复按空行拆成几个气泡：列表、表格、代码、引用跟着前一段；带标题的、段落多的是一篇东西，不拆。 */
export function bubbles(text: string): string[] {
  const blocks: string[] = [];
  let cur: string[] = [], fence = "";
  for (const line of text.split("\n")) {
    const m = /^\s*(`{3,}|~{3,})(.*)$/.exec(line);
    if (fence) { cur.push(line); if (m && m[1].startsWith(fence) && !m[2].trim()) fence = ""; continue; }
    if (m) fence = m[1];
    if (line.trim() || m) { cur.push(line); continue; }
    if (cur.length) blocks.push(cur.join("\n"));
    cur = [];
  }
  if (cur.length) blocks.push(cur.join("\n"));
  if (blocks.some((b) => /^ {0,3}#{1,6}\s/.test(b) || /^\[[^\]]+\]:\s/.test(b))) return [text];
  const out: string[] = [];
  for (const b of blocks) {
    if (/^\s*([-*_])(\s*\1){2,}\s*$/.test(b)) continue; // 单独一条分隔线：拆开的气泡之间不用再画
    const tail = /^(\s{2,}|\s*([-*+]|\d+[.)])\s|\s*\||\s*>|\s*(`{3}|~{3}))/.test(b);
    if (out.length && (tail || /[:：]\s*$/.test(out.at(-1)!))) out[out.length - 1] += "\n\n" + b;
    else out.push(b);
  }
  return out.length > 6 ? [text] : out;
}

/** 往前再画 step 条，从第几条画起；剩下不到十条的一起画了，不为几条留个按钮。 */
const back = (from: number, step: number) => (from - step > 10 ? from - step : 0);

/** 外面按话题给 key：换话题就重新来，从最近的画起。key 前面加了字，和旁边输入框的 key 不重。 */
export function Thread({ chat, group, nameOf, whereOf, mate, older, onOlder, ran, requests, onSummary, onRetry, find, setFind }: {
  chat: AgentChat; group: boolean; nameOf: (p: Named) => string; whereOf: (p: Named) => string; mate: (host: string, profile: string) => string; older?: ChatBrief; onOlder: () => void; ran: number; requests: Req[];
  onSummary: (who: string) => Promise<boolean>; onRetry?: (turn: ChatTurn, r: ChatReply) => Promise<boolean>; find: FindIn | null; setFind: (f: FindIn | null) => void;
}) {
  const t = useT();
  const box = useRef<HTMLDivElement>(null);
  const col = useRef<HTMLDivElement>(null);
  const [away, setAway] = useState(false); // 离最下面有一段距离：给一个回到最新的按钮
  // 一开始只画最近 20 条，更早的点按钮再画：一百条全画出来，手机要卡好几秒。记的是第几条，来新的不影响它。
  const [from, setFrom] = useState(() => (find ? 0 : back(chat.turns.length, 20)));
  if (find && from) setFrom(0); // 查找、从搜索结果进来：全部画出来才找得到；关掉查找也不收回去
  const last = chat.turns.at(-1)!;
  // 打开话题、发出新的一条、回复到了的时候，把最后一条对到上面来，从头看；自己往回翻着看时不打断。
  const at = useRef("");
  const near = useRef(true);
  const end = useRef(false); // 已经滑到最底下了
  const moved = useRef(false); // 打开或者跳到最新之后，自己动手翻过没有。只看离底部多远不行：上一条回复很长时，停在它的开头也离得远
  useEffect(() => {
    const el = box.current, hand = () => { moved.current = true; }, kinds = ["wheel", "touchmove", "pointerdown", "keydown"];
    kinds.forEach((k) => el?.addEventListener(k, hand, { passive: true }));
    return () => kinds.forEach((k) => el?.removeEventListener(k, hand));
  }, []);
  useEffect(() => { moved.current = false; }, [ran]); // 点了“马上做一次”：等的就是它，翻过也过去
  const mark = chat.id + ":" + chat.turns.length;
  const done = last.replies.filter((r) => !isOpen(r)).length;
  const lastTop = () => (col.current?.querySelector<HTMLElement>(".chat-turn.last")?.offsetTop ?? 0) - parseFloat(getComputedStyle(box.current!).paddingTop);
  const seen = useRef({ top: 0, tall: 0 }); // 上次看到的滚动位置和对话高度
  const look = () => {
    const el = box.current;
    if (!el) return;
    seen.current = { top: el.scrollTop, tall: col.current?.offsetHeight ?? 0 };
    const left = el.scrollHeight - el.scrollTop - el.clientHeight;
    near.current = left < 160;
    end.current = left < 8;
    setAway(left > 320);
  };
  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return;
    // 自己发的总是跳过去；定时工作、别的应用发来的，往回翻着看时不打断。
    const fresh = !at.current || (at.current !== mark && (!moved.current || (!last.auto && !last.via)));
    at.current = mark;
    if (!find && (fresh || near.current)) { el.scrollTop = lastTop(); moved.current = false; }
    look();
  }, [mark, done]); // eslint-disable-line react-hooks/exhaustive-deps
  // 上面多画了一截：往下挪同样多，正在看的那几行留在原地。
  const drawn = useRef(from), held = useRef(false);
  useLayoutEffect(() => {
    const el = box.current;
    if (!el || !col.current || drawn.current === from) return;
    drawn.current = from;
    held.current = true;
    el.scrollTop = seen.current.top + col.current.offsetHeight - seen.current.tall;
    look();
  }, [from]);
  // 图片取回来时内容会往下长：本来就在最下面的话跟着往下，不往回跳，也不越过最后一条的开头。
  // 键盘弹起、输入框变高时能看的地方变矮：本来停在最底下的话还停在最底下，正在看的那几行不会被盖住。
  useEffect(() => {
    const el = box.current;
    if (!el || !col.current) return;
    const ro = new ResizeObserver((list) => {
      const bottom = el.scrollHeight - el.clientHeight;
      if (end.current && list.some((x) => x.target === el)) el.scrollTop = bottom;
      else if (near.current && !held.current) el.scrollTop = Math.max(el.scrollTop, Math.min(lastTop(), bottom));
      held.current = false; // 刚才变高是因为上面多画了，不是最后一条变长
      look();
    });
    ro.observe(col.current);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);
  const good = last.replies.filter((r) => r.state === "ok" && r.text);
  const canSum = !!onRetry && !last.summary && !last.replies.some(isOpen) && good.length > 1;
  const [who, setWho] = useState("");
  const [busy, setBusy] = useState(false);
  const by = good.find((r) => key(r) === who) ?? good.find((r) => r.kind === "claude") ?? good[0];
  return (
    <div className="chat-view">
      <div className="chat-scroll" ref={box} onScroll={look}><div className="chat-col" ref={col}>
        {from > 0 && <button className="chat-older" data-nofind onClick={() => { look(); setFrom(back(from, 40)); }}><ChevronUp size={14} /><span>{t("更早的还有 {n} 条", { n: from })}</span></button>}
        {!from && older && <button className="chat-older" data-nofind onClick={onOlder}><ChevronUp size={14} /><span>{t("上一个话题")} · {older.title}</span></button>}
        {chat.turns.map((turn, i) => {
          if (i < from) return null;
          const gap = !turn.auto && (i === 0 || Date.parse(turn.at) - Date.parse(chat.turns[i - 1].at) > 3600_000);
          return <Turn key={i} chat={chat.id} n={i} last={i === chat.turns.length - 1} stamp={gap} group={group} turn={turn} nameOf={nameOf} whereOf={whereOf} mate={mate} requests={requests} onRetry={onRetry} />;
        })}
        {canSum && (
          <div className="chat-sum" data-nofind>
            <span>{t("把这几份回复汇总成一份，交给")}</span>
            <div className="chat-sum-who"><Select value={key(by)} onChange={setWho} options={good.map((r) => ({ value: key(r), label: [nameOf(r), whereOf(r)].filter(Boolean).join(" · ") }))} /></div>
            <button className="btn" disabled={busy} onClick={async () => { setBusy(true); await onSummary(key(by)); setBusy(false); }}><Sigma />{t("汇总")}</button>
          </div>
        )}
      </div></div>
      <button className={"chat-down" + (away ? " on" : "")} tabIndex={away ? 0 : -1} aria-hidden={!away} onClick={() => box.current?.scrollTo({ top: box.current.scrollHeight, behavior: "smooth" })} title={t("回到最新")} aria-label={t("回到最新")}><ArrowDown /></button>
      {find && <FindBar key={chat.id} box={box} col={col} find={find} onClose={() => setFind(null)} />}
    </div>
  );
}

function Turn({ chat, n, last, stamp, group, turn, nameOf, whereOf, mate, requests, onRetry }: {
  chat: string; n: number; last: boolean; stamp: boolean; group: boolean; turn: ChatTurn; nameOf: (p: Named) => string; whereOf: (p: Named) => string; mate: (host: string, profile: string) => string; requests: Req[]; onRetry?: (turn: ChatTurn, r: ChatReply) => Promise<boolean>;
}) {
  const t = useT();
  // 还没批准的按请求合成一条（同一个请求批一次就行），其余每个助手一条。
  const wait = [...new Set(turn.replies.filter((r) => r.state === "pending").map((r) => r.request))];
  const settled = !turn.replies.some(isOpen);
  return (
    <div className={"chat-turn" + (last ? " last" : "")} data-turn={n}>
      {stamp && <time className="chat-stamp">{whenText(turn.at)}</time>}
      {turn.proactive ? (
        <time className="chat-stamp">{whenText(turn.at)}</time>
      ) : turn.auto ? (
        <div className="chat-auto"><span><CalendarClock size={13} />{t("定时工作")} · {whenText(turn.at)}</span><p>{turn.text}</p></div>
      ) : (
        <div className="chat-me">
          <div className="chat-mine">{turn.summary ? t("把上面的回复汇总成一份。") : <At text={turn.text} />}</div>
          {(turn.via || turn.write) && <span className="chat-meta">{turn.via && <span>{t("从 {name} 发的", { name: turn.via })}</span>}{turn.write && <span className="chat-write"><Pencil size={10} />{t("可改文件")}</span>}</span>}
        </div>
      )}
      {wait.map((q) => <Pending key={q} id={q} req={requests.find((r) => r.id === q)} replies={turn.replies.filter((r) => r.request === q)} nameOf={nameOf} whereOf={whereOf} />)}
      {turn.replies.filter((r) => r.state !== "pending").map((r) => <Reply key={key(r)} chat={chat} n={n} turn={turn} r={r} name={nameOf(r)} where={whereOf(r)} group={group} mate={mate} retry={onRetry && last && settled ? () => onRetry(turn, r) : undefined} />)}
    </div>
  );
}

function Pending({ id, req, replies, nameOf, whereOf }: { id: string; req?: Req; replies: ChatReply[]; nameOf: (p: Named) => string; whereOf: (p: Named) => string }) {
  const t = useT();
  return (
    <div className="chat-wait" data-nofind>
      <span className="chat-wait-faces">{replies.slice(0, 3).map((r) => <SlotFace key={key(r)} s={r} px={28} mood={r.profile ? "idle" : undefined} />)}</span>
      <div className="chat-wait-text">
        <span className="chat-wait-head"><b>{t("等你批准@@会话")}</b>{req && <LevelBadge level={req.level} />}</span>
        <span className="muted">{replies.map((r) => nameOf(r) + " · " + (whereOf(r) || r.host)).join(t("、"))}</span>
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

/** 选定的模型没用上、换了备用的：谁答的、为什么换。原因是助手自己记下的，没记就不说。
 * 同一个模型名换了一家的，带上供应商；供应商也一样的，是换了一个接口地址。
 * 没答成的（备用的也不行，或者半路停了）不能说是它答的；为什么没成，上面写着。 */
function switchText(t: (s: string, v?: Record<string, string | number>) => string, s: ModelSwitch, answered: boolean): string {
  const v = { model: s.model, from: s.from };
  if (s.model.toLowerCase() === s.from.toLowerCase()) {
    if (s.fromProvider) v.from += " (" + s.fromProvider + ")";
    v.model += " (" + (s.provider && s.provider !== s.fromProvider ? s.provider : t("另一个接口地址")) + ")";
  }
  if (!answered) return t("{from} 没用上，换成备用模型 {model} 也没答成。", v);
  switch (s.why) {
    case "limit": return t("{from} 限流或额度用完了，这条由备用模型 {model} 回答。", v);
    case "busy": return t("{from} 那边出错或太忙，这条由备用模型 {model} 回答。", v);
    case "login": return t("{from} 的登录或 API Key 用不了，这条由备用模型 {model} 回答。", v);
    case "missing": return t("服务商说没有 {from} 这个模型，这条由备用模型 {model} 回答。", v);
    case "net": return t("连不上 {from}，这条由备用模型 {model} 回答。", v);
  }
  return t("{from} 没用上，这条由备用模型 {model} 回答。", v);
}

function Reply({ chat, n, turn, r, name, where, group, mate, retry }: { chat: string; n: number; turn: ChatTurn; r: ChatReply; name: string; where: string; group: boolean; mate: (host: string, profile: string) => string; retry?: () => Promise<boolean> }) {
  const t = useT();
  const [busy, setBusy] = useState(false);
  const live = r.state === "running", ok = r.state === "ok";
  const parts = ok && r.text ? (turn.proactive ? [r.text] : bubbles(r.text)) : [];
  const used = [r.start && r.end && took(Date.parse(r.end) - Date.parse(r.start)), r.switch?.model ?? turn.model, turn.effort && t("思考：{level}", { level: t(effortName[turn.effort] ?? turn.effort) })].filter(Boolean).join(" · ");
  return (
    <div className={"chat-reply" + (group ? " named" : "") + (live ? " live" : "")}>
      {group && <div className="chat-who"><SlotFace s={r} px={28} mood={live ? "busy" : undefined} /><b>{name}</b>{where && <span className="mono">{where}</span>}</div>}
      <div className="chat-said">
        <AgentSteps request={r.request} host={r.host} live={live} since={r.start} think={r.think} tools={r.tools} asked={r.asked?.map((id) => mate(r.host, id))} face={group ? undefined : <SlotFace s={r} px={30} mood="busy" />} />
        {parts.map((x, i) => <div key={i} className={"chat-bub" + (parts.length === 1 && x.length > 400 ? " wide" : "")}>{turn.proactive ? <div className="chat-plain">{x}</div> : <Markdown showTags text={x} className="pv-markdown chat-md" loading={<div className="chat-plain">{x}</div>} />}</div>)}
        {ok && !r.text && <div className="chat-bub muted">{t("做完了，没有回复内容。")}</div>}
        {!ok && !live && (
          <div className={"chat-bub chat-fail" + (calm.has(r.state) ? "" : " bad")}>
            <span className="chat-end">{calm.has(r.state) ? <CircleSlash size={14} /> : <TriangleAlert size={14} />}{t(endText[r.state] ?? r.state)}</span>
            {r.text && <pre className="chat-err">{ts(r.text)}</pre>}
            {retry && <button className="btn sm" disabled={busy} onClick={async () => { setBusy(true); await retry(); setBusy(false); }}><RotateCcw />{t("再试一次")}</button>}
          </div>
        )}
        <ReplyFiles chat={chat} turn={n} r={r} />
        {!live && r.switch && <div className="chat-swap" data-nofind><Shuffle size={13} /><span>{switchText(t, r.switch, ok)}</span></div>}
        {!live && (
          <div className="chat-acts" data-nofind>
            {r.text && <button title={t("复制")} aria-label={t("复制")} onClick={() => navigator.clipboard?.writeText(r.text!).then(() => toast(t("已复制"))).catch(fail)}><Copy /></button>}
            <Link to={"/requests/" + r.request} title={t("详情")} aria-label={t("详情")}><ExternalLink /></Link>
            {used && <span>{used}</span>}
          </div>
        )}
      </div>
    </div>
  );
}

// ---------- 在聊天中查找 ----------

const marks = (globalThis as { Highlight?: new (...r: Range[]) => unknown }).Highlight;
const registry = (globalThis.CSS as unknown as { highlights?: Map<string, unknown> } | undefined)?.highlights;
const BLOCK = "p, li, td, th, h1, h2, h3, h4, h5, h6, pre, .chat-mine, .chat-plain, .chat-err";

/** 找出 word 在对话里的每一处。同一段里跨着加粗、链接的也算；按钮和提示里的不算。 */
function findRanges(col: HTMLElement, word: string): Range[] {
  const w = word.trim().toLowerCase(), out: Range[] = [];
  if (!w) return out;
  let block: Element | null = null, nodes: Text[] = [], text = "";
  const flush = () => {
    const low = text.toLowerCase(), hay = low.length === text.length ? low : text;
    for (let i = hay.indexOf(w); i >= 0; i = hay.indexOf(w, i + w.length)) {
      const range = document.createRange();
      let from = 0, end = i + w.length;
      for (const n of nodes) {
        if (i >= from && i < from + n.length) range.setStart(n, i - from);
        if (end > from && end <= from + n.length) range.setEnd(n, end - from);
        from += n.length;
      }
      out.push(range);
    }
    nodes = []; text = "";
  };
  const walk = document.createTreeWalker(col, NodeFilter.SHOW_TEXT);
  while (walk.nextNode()) {
    const n = walk.currentNode as Text, el = n.parentElement;
    if (!el || el.closest("[data-nofind], .steps-box")) continue;
    const b = el.closest(BLOCK);
    if (!b) continue;
    if (b !== block) { flush(); block = b; }
    nodes.push(n); text += n.data;
  }
  flush();
  return out;
}

function FindBar({ box, col, find, onClose }: { box: RefObject<HTMLDivElement | null>; col: RefObject<HTMLDivElement | null>; find: FindIn; onClose: () => void }) {
  const t = useT();
  const [q, setQ] = useState(find.word);
  const [ranges, setRanges] = useState<Range[]>([]);
  const [i, setI] = useState(-1);
  const [asked, again] = useState(0); // 点了几次上一处、下一处：只有一处时位置不变，也要滚回去
  const input = useRef<HTMLInputElement>(null);
  const to = useRef(find.turn); // 从搜索结果点进来时，先到那一条
  const shown = useRef(""), hands = useRef(false); // 滚到过哪一处；之后有没有自己动手滚过
  const scan = useCallback(() => { if (col.current) setRanges(findRanges(col.current, q)); }, [col, q]);
  useEffect(() => { if (!find.word || matchMedia("(hover: hover)").matches) input.current?.focus(); }, []); // 手机上从搜索结果进来的先看，不弹键盘 // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => { setQ(find.word); to.current = find.turn; setI(-1); }, [find]);
  useEffect(() => {
    setI(-1);
    scan();
    if (!col.current) return;
    let h = 0;
    const mo = new MutationObserver(() => { clearTimeout(h); h = window.setTimeout(scan, 120); }); // 回复到了、排版库载入了
    mo.observe(col.current, { childList: true, subtree: true, characterData: true });
    return () => { clearTimeout(h); mo.disconnect(); };
  }, [scan, col]);
  // 一开始停在最近的一处；从搜索结果来的停在那一条里的第一处。
  useEffect(() => {
    if (!ranges.length) { setI(-1); return; }
    const turn = to.current === undefined ? -1 : ranges.findIndex((r) => r.startContainer.parentElement?.closest(".chat-turn")?.getAttribute("data-turn") === String(to.current));
    if (turn >= 0) { to.current = undefined; setI(turn); return; } // 那一条还没载入就先留着，等内容到了再找
    if (i < 0 || i >= ranges.length) setI(ranges.length - 1);
  }, [ranges, i]);
  useEffect(() => {
    if (marks && registry) {
      registry.set("chat-find", new marks(...ranges));
      registry.set("chat-find-now", new marks(...(ranges[i] ? [ranges[i]] : [])));
    }
    // 换到另一处才滚过去；停在同一处时，自己动手滚开过就不再拉回来（正在回答时内容一直在变，会反复重新扫描）。
    const spot = ranges[i] ? q + "|" + i : "";
    if (spot && spot === shown.current && hands.current) return;
    if (spot !== shown.current) hands.current = false;
    shown.current = spot;
    const r = ranges[i]?.getBoundingClientRect(), b = box.current?.getBoundingClientRect();
    const head = box.current?.closest(".chat-main")?.querySelector(".chat-hero")?.getBoundingClientRect().bottom ?? 0; // 手机上头像和名字压着对话的上面一截
    const foot = box.current?.parentElement?.querySelector(".find-bar")?.getBoundingClientRect().top ?? b?.bottom ?? 0;
    if (r && b && (r.top < Math.max(b.top, head) + 16 || r.bottom > foot - 16)) box.current!.scrollTop += r.top - b.top - b.height * 0.4;
  }, [ranges, i, box, asked]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => {
    const el = box.current, mark = () => { hands.current = true; }, kinds = ["wheel", "touchmove", "pointerdown", "keydown"];
    kinds.forEach((k) => el?.addEventListener(k, mark, { passive: true }));
    return () => kinds.forEach((k) => el?.removeEventListener(k, mark));
  }, [box]);
  useEffect(() => () => { registry?.delete("chat-find"); registry?.delete("chat-find-now"); }, []);
  const n = ranges.length;
  const step = (d: number) => { to.current = undefined; hands.current = false; if (n) { setI((i + d + n) % n); again((x) => x + 1); } };
  return (
    <div className="find-bar" role="search">
      <label className="find-box">
        <Search size={16} />
        <input ref={input} value={q} onChange={(e) => { to.current = undefined; setQ(e.target.value); }} placeholder={t("在聊天中查找")} aria-label={t("在聊天中查找")} spellCheck={false} autoComplete="off" enterKeyHint="search"
          onKeyDown={(e) => { if (e.key === "Escape") { e.stopPropagation(); onClose(); } else if (e.key === "Enter" && !e.nativeEvent.isComposing) { e.preventDefault(); step(e.shiftKey ? 1 : -1); } }} />
        {q.trim() && <span className="find-n num" aria-live="polite">{n ? `${i + 1}/${n}` : t("没有")}</span>}
      </label>
      <button className="find-go" disabled={!n} onClick={() => step(-1)} title={t("上一处")} aria-label={t("上一处")}><ChevronUp /></button>
      <button className="find-go" disabled={!n} onClick={() => step(1)} title={t("下一处")} aria-label={t("下一处")}><ChevronDown /></button>
      <button className="find-done" onClick={onClose}>{t("完成")}</button>
    </div>
  );
}
