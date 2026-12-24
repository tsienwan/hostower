// 会话的输入框：文字、权限和目录、模型和思考强度、预计等级、发送或停止。写了一半的话按会话留着，切走再回来还在；
// 群聊里打 @ 能点名，点了谁就只有谁回答。发出去以后照常判级、审批，这里的等级只是提前估一下。
import { useEffect, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { ArrowUp, AtSign, Check, ChevronDown, FolderOpen, Lock, Pencil, Square } from "lucide-react";
import { api, type ChatSend, type ChatTune, type Level } from "../api";
import { useT } from "../i18n";
import { usePopUp } from "../popup";
import { LevelBadge } from "../ui";
import { agents } from "./agentmeta";
import { SlotFace, readOnlyRole, type Slot } from "./AgentCrew";
import { TunePicker, recallTune, rememberTune } from "./ChatTune";

export const unconfined = (kind: string) => !!agents.find((a) => a.id === kind)?.unconfined;

export type Who = { host: string; kind: string; container?: string; profile?: string; face?: string; card?: Slot["card"]; provider?: string; model?: string };
/** 群聊里能点名的人；label 在这个群里不重复。 */
export type Member = { key: string; label: string; s: { kind: string; profile?: string; face?: string } };
/** 工作目录：在主机上直接运行的助手才有；need 是还没有目录可用、必须填。 */
export interface Dir { value: string; set: (v: string) => void; hint: string; need: boolean }

/** 文字里点了谁的名；没点、全点了都是都回答（返回 undefined）。 */
export function mentioned(text: string, members: Member[]): string[] | undefined {
  const out: string[] = [];
  let s = text;
  for (const m of [...members].sort((a, b) => b.label.length - a.label.length)) {
    // 大小写不用打对；两个名字只差大小写时才要分清
    const twin = members.some((x) => x !== m && x.label.toLowerCase() === m.label.toLowerCase());
    const next = s.replace(new RegExp("@" + m.label.replace(/[\\^$.*+?()[\]{}|/]/g, "\\$&"), twin ? "gu" : "giu"), " ");
    if (next === s) continue;
    out.push(m.key);
    s = next;
  }
  return out.length && out.length < members.length ? out : undefined;
}

const DRAFT = "hostower.chat.draft";
const drafts = (): Record<string, string> => { try { return JSON.parse(localStorage.getItem(DRAFT) || "{}") ?? {}; } catch { return {}; } };
function keepDraft(k: string, text: string) {
  const all = drafts();
  delete all[k];
  if (text.trim()) all[k] = text;
  const list = Object.entries(all).slice(-40); // 只留最近写的
  try { localStorage.setItem(DRAFT, JSON.stringify(Object.fromEntries(list))); } catch { /* 存不下就算了 */ }
}

/** 现在开着的输入框，按草稿归谁记：没发出去的话要还给它，不能只写进草稿——它会用自己的内容盖掉。 */
const boxes = new Map<string, { back: (text: string) => void; move: (to: string) => void }>();
const join = (...parts: string[]) => parts.filter((x) => x.trim()).join("\n");

/** 权限和目录：输入框左下的一个小按钮，写着现在的选择，点开是一张小面板。 */
function OptPicker({ choice, locked, write, setWrite, dir }: { choice: boolean; locked: boolean; write: boolean; setWrite: (v: boolean) => void; dir?: Dir }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const { btn, pop } = usePopUp(open, () => setOpen(false), { side: "left" });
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

/** id 是草稿记在哪个会话名下；start 是这个会话上一条用的模型和思考强度，新话题没有，用上次给这种助手选的；
 * members 非空是群聊；extra 放在输入框上面，能往输入框里填字。 */
export function Composer({ id, who, members, busy, onStop, placeholder, make, send, start, ready = true, dir, extra, note }: {
  id: string; who: Who[]; members?: Member[]; busy?: boolean; onStop?: () => void; placeholder: string; make: (text: string, write: boolean, tune: ChatTune) => ChatSend; start?: ChatTune; send: (body: ChatSend, moved?: (id: string) => void) => Promise<boolean>;
  ready?: boolean; dir?: Dir; extra?: (set: (text: string) => void, empty: boolean) => ReactNode; note?: ReactNode;
}) {
  const t = useT();
  const [text, setText] = useState(() => drafts()[id] ?? "");
  const [write, setWrite] = useState(false);
  const [sending, setSending] = useState(false);
  const [level, setLevel] = useState<Level | null>(null);
  // 上次选的按助手的种类记；智能体各记各的（它们自己就有选好的模型）。
  const kinds = [...new Set(who.map((w) => (w.profile ? w.kind + "/" + w.profile : w.kind)))].sort().join("+");
  const [tune, setTune] = useState<ChatTune>(() => start ?? recallTune(kinds));
  // 会话载入以前不知道它上一条用的是什么，载入后换成它自己的。
  useEffect(() => { setTune(start ?? recallTune(kinds)); }, [kinds, !start]); // eslint-disable-line react-hooks/exhaustive-deps
  const input = useRef<HTMLTextAreaElement>(null);
  const root = useRef<HTMLDivElement>(null);
  // 手机上输入框浮在对话上面：把现在多高告诉样式，对话最下面留出一样的空。
  useLayoutEffect(() => {
    const el = root.current!, main = el.closest<HTMLElement>(".chat-main");
    const all = document.documentElement.style;
    const ro = new ResizeObserver(() => {
      if (el.offsetHeight) main?.style.setProperty("--foot-h", el.offsetHeight + "px");
      all.setProperty("--chat-foot", el.offsetHeight + "px");
    });
    ro.observe(el);
    return () => { ro.disconnect(); all.removeProperty("--chat-foot"); };
  }, []);
  useLayoutEffect(() => {
    const el = input.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = Math.min(el.scrollHeight + 2, 220) + "px";
  }, [text]);
  const owner = useRef(id); // 草稿现在归谁：新话题发出去、有了编号以后就归那个话题
  useEffect(() => { const h = setTimeout(() => keepDraft(owner.current, text), 300); return () => { clearTimeout(h); }; }, [text]);
  const latest = useRef(text);
  latest.current = text;
  useEffect(() => {
    const k = id, late = drafts()[k] ?? "";
    if (late !== latest.current && late) { latest.current = late; setText(late); } // 上一个输入框关掉时才存下的最后几个字
    owner.current = k;
    const box = {
      back: (was: string) => { const next = join(was, latest.current); latest.current = next; setText(next); keepDraft(owner.current, next); },
      move: (to: string) => { keepDraft(k, ""); owner.current = to; keepDraft(to, latest.current); },
    };
    boxes.set(k, box);
    return () => { if (boxes.get(k) === box) boxes.delete(k); keepDraft(owner.current, latest.current); };
  }, [id]);

  // 点名：光标前面是“@几个字”时列出成员。
  const [at, setAt] = useState<{ from: number; word: string } | null>(null);
  const [pick, setPick] = useState(0);
  const look = () => {
    const el = input.current;
    if (!members || !el) return;
    const m = /(?:^|[^A-Za-z0-9._-])@([^\s@]*)$/.exec(el.value.slice(0, el.selectionStart));
    const next = m ? { from: el.selectionStart - m[1].length - 1, word: m[1].toLowerCase() } : null;
    setAt((o) => (o?.from === next?.from && o?.word === next?.word ? o : next));
  };
  const names = useMemo(() => {
    if (!at || !members) return [];
    // 名字已经打全的排在最前面，回车选的就是这个人，不会变成名字更长的那一个；只剩这个人时不用再选。
    const whole = (m: Member) => Number(m.label.toLowerCase() === at.word);
    const list = members.filter((m) => m.label.toLowerCase().includes(at.word)).sort((a, b) => whole(b) - whole(a));
    return list.length === 1 && whole(list[0]) ? [] : list;
  }, [at, members]);
  useEffect(() => setPick(0), [at?.word]);
  // 键盘弹起、窗口或输入框变大变小时，列表跟着输入框走
  const [, moved] = useState(0);
  useEffect(() => {
    if (!at) return;
    const again = () => requestAnimationFrame(() => moved((n) => n + 1)), ro = new ResizeObserver(again);
    ro.observe(root.current!);
    window.addEventListener("resize", again);
    window.visualViewport?.addEventListener("resize", again);
    return () => { ro.disconnect(); window.removeEventListener("resize", again); window.visualViewport?.removeEventListener("resize", again); };
  }, [!at]); // eslint-disable-line react-hooks/exhaustive-deps
  const popAt = () => {
    const r = input.current!.closest(".chat-box")!.getBoundingClientRect();
    return { left: r.left, bottom: window.innerHeight - r.top + 8, maxWidth: r.width, maxHeight: Math.min(300, r.top - 20) };
  };
  const put = (m: Member) => {
    const el = input.current!, end = el.selectionStart, head = text.slice(0, at!.from) + "@" + m.label + " ";
    setText(head + text.slice(end).replace(/^ /, ""));
    setAt(null);
    requestAnimationFrame(() => { el.focus(); el.setSelectionRange(head.length, head.length); });
  };
  const atSign = () => {
    const el = input.current!, i = el.selectionStart, pad = i > 0 && !/\s$/.test(text.slice(0, i)) ? " @" : "@";
    setText(text.slice(0, i) + pad + text.slice(el.selectionEnd));
    requestAnimationFrame(() => { el.focus(); el.setSelectionRange(i + pad.length, i + pad.length); look(); });
  };

  const locked = who.some((s) => readOnlyRole(s.card?.role));
  // 没有只读模式的助手（Hermes）选了也不起作用：全是这种时不显示权限。
  const choice = !locked && who.some((s) => !unconfined(s.kind));
  const canWrite = write && choice;
  const ok = ready && text.trim() !== "" && who.length > 0 && !busy && !sending;
  // 停下来一会儿以后在后台估一次等级，显示在发送按钮旁边。发出去以后照常判级，就地批准框里有完整的命令。
  const body = make(text.trim(), canWrite, tune);
  if (members) body.to = mentioned(text, members);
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
    const was = text, k = owner.current;
    setText("");
    latest.current = "";
    keepDraft(k, "");
    // 新话题有了编号：等的时候又写的字跟着过去。中途切走又切回来的，改的是现在开着的那个输入框；没开着就只挪草稿。
    const sent = await send(body, (to) => {
      const box = boxes.get(k);
      if (box) return box.move(to);
      keepDraft(to, drafts()[k] ?? "");
      keepDraft(k, "");
    });
    if (!sent) {
      // 没发出去就放回来，和等的时候又写的接在一起：输入框还开着（或者切走又切回来了）就放进去，没开着就留在草稿里。
      const box = boxes.get(k);
      if (box) box.back(was); else keepDraft(k, join(was, drafts()[k] ?? ""));
    }
    setSending(false);
  };
  return (
    <div className="chat-compose" ref={root}><div className="chat-col">
      {extra?.((x) => { setText(x); input.current?.focus(); }, !text)}
      <div className="chat-box">
        {names.length > 0 && createPortal(
          <div className="at-pop" role="listbox" aria-label={t("点名")} style={popAt()}>
            {names.map((m, i) => (
              <button key={m.key} type="button" role="option" aria-selected={i === pick} className={i === pick ? "on" : ""} onPointerDown={(e) => e.preventDefault()} onPointerEnter={() => setPick(i)} onClick={() => put(m)}>
                <SlotFace s={m.s} px={24} /><span>{m.label}</span>
              </button>
            ))}
          </div>, document.body)}
        <textarea ref={input} rows={1} maxLength={4000} value={text} placeholder={placeholder} aria-label={placeholder} onChange={(e) => { setText(e.target.value); look(); }} onSelect={look} onBlur={() => setAt(null)}
          onKeyDown={(e) => {
            if (names.length && !e.nativeEvent.isComposing) {
              if (e.key === "ArrowDown" || e.key === "ArrowUp") { e.preventDefault(); setPick((pick + (e.key === "ArrowDown" ? 1 : names.length - 1)) % names.length); return; }
              if (e.key === "Enter" || e.key === "Tab") { e.preventDefault(); put(names[pick]); return; }
              if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); setAt(null); return; }
            }
            // 电脑上回车发送、Shift 加回车换行；手机键盘上的回车是换行。输入法选字时的回车不算。
            if (e.key !== "Enter" || e.shiftKey || e.nativeEvent.isComposing) return;
            if (!e.ctrlKey && !e.metaKey && matchMedia("(pointer: coarse)").matches) return;
            e.preventDefault();
            submit();
          }} />
        <div className="chat-bar">
          {members && <button type="button" className="chat-at" onClick={atSign} title={t("点名：@ 谁就只有谁回答")} aria-label={t("点名：@ 谁就只有谁回答")}><AtSign /></button>}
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
