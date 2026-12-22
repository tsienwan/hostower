// 终端页的两样帮手：手机上的按键条（屏幕键盘没有 Esc、Tab、Ctrl、方向键），和“插入 Snippet”。
import { useEffect, useMemo, useState, type PointerEvent } from "react";
import { ArrowDown, ArrowLeft, ArrowRight, ArrowUp, ChevronRight, ClipboardPaste, FileCode2, Search } from "lucide-react";
import { Link } from "react-router-dom";
import { api, type Snippet } from "../api";
import { cached, remember } from "../cache";
import { fail } from "../store";
import { Empty, Modal, useDebounced } from "../ui";
import { useT } from "../i18n";
import { ParamField } from "./Snippets";

/** 把一个字符变成按住 Ctrl 时的控制字符（Ctrl+C → \x03）；没有对应的就原样返回。 */
export function ctrlOf(ch: string): string {
  const c = ch.toUpperCase().charCodeAt(0);
  if (ch.length !== 1) return ch;
  if (c >= 0x40 && c <= 0x5f) return String.fromCharCode(c & 0x1f);
  return ch === " " ? "\0" : ch === "?" ? "\x7f" : ch;
}

export function TermKeys({ ctrl, onCtrl, send, arrow, paste, snippet }: {
  ctrl: boolean; onCtrl: () => void; send: (data: string) => void; arrow: (dir: "A" | "B" | "C" | "D") => void; paste: () => void; snippet: () => void;
}) {
  const t = useT();
  // 按下时不让按钮抢走焦点，否则屏幕键盘会收起来。
  const hold = (e: PointerEvent) => e.preventDefault();
  const key = (label: React.ReactNode, act: () => void, name?: string, on?: boolean) => (
    <button type="button" className={"term-key" + (on ? " on" : "")} aria-label={name} aria-pressed={on} onPointerDown={hold} onMouseDown={(e) => e.preventDefault()} onClick={act}>{label}</button>
  );
  return (
    <div className="term-keys" role="toolbar" aria-label={t("终端按键")}>
      {key("Esc", () => send("\x1b"))}
      {key("Tab", () => send("\t"))}
      {key("Ctrl", onCtrl, undefined, ctrl)}
      {key("^C", () => send("\x03"), "Ctrl+C")}
      {key(<ArrowUp />, () => arrow("A"), t("上"))}
      {key(<ArrowDown />, () => arrow("B"), t("下"))}
      {key(<ArrowLeft />, () => arrow("D"), t("左"))}
      {key(<ArrowRight />, () => arrow("C"), t("右"))}
      {["/", "-", "|", "~"].map((c) => <span key={c} style={{ display: "contents" }}>{key(c, () => send(c))}</span>)}
      {key(<ClipboardPaste />, paste, t("粘贴"))}
      {key(<FileCode2 />, snippet, t("插入 Snippet"))}
    </div>
  );
}

/** 选一个 Snippet，填好参数，把渲染出来的命令放进终端；回车由人来按。 */
export function SnippetInsert({ host, onInsert, onClose }: { host: string; onInsert: (command: string) => void; onClose: () => void }) {
  const t = useT();
  const [list, setList] = useState<Snippet[] | null>(() => cached<Snippet[]>("snippets") ?? null);
  const [q, setQ] = useState("");
  const [picked, setPicked] = useState<Snippet | null>(null);
  const [values, setValues] = useState<Record<string, unknown>>({});
  const [command, setCommand] = useState("");
  const [error, setError] = useState("");
  useEffect(() => { api.snippets().then((r) => setList(remember("snippets", r.snippets))).catch(fail); }, []);
  const shown = useMemo(() => {
    const w = q.trim().toLowerCase();
    return (list ?? []).filter((s) => !w || `${s.name} ${s.title} ${s.description ?? ""} ${s.command}`.toLowerCase().includes(w));
  }, [list, q]);

  const pick = (s: Snippet) => {
    setPicked(s);
    setValues(Object.fromEntries((s.params ?? []).filter((p) => p.default !== undefined).map((p) => [p.name, p.default])));
    setCommand("");
    setError("");
  };
  // 渲染在服务端做：参数的校验和加引号的办法和正式执行时是同一份。
  const dValues = useDebounced(values, 200);
  useEffect(() => {
    if (!picked || dValues !== values) return;
    let on = true;
    api.classify({ snippet: picked.name, params: dValues, hosts: [host] })
      .then((p) => { if (on) { setCommand(p.targets[0]?.command ?? ""); setError(""); } })
      .catch((e: Error) => { if (on) { setCommand(""); setError(e.message); } });
    return () => { on = false; };
  }, [picked, dValues, values, host]);

  const missing = (picked?.params ?? []).some((p) => p.required && (values[p.name] === undefined || values[p.name] === ""));
  return (
    <Modal title={picked ? picked.title || picked.name : t("插入 Snippet")} onClose={onClose}
      footer={picked
        ? <><button className="btn" onClick={() => setPicked(null)}>{t("选别的")}</button><button className="btn primary" disabled={!command || missing || dValues !== values} onClick={() => onInsert(command)}>{t("放进终端")}</button></>
        : <button className="btn" onClick={onClose}>{t("取消")}</button>}>
      {!picked ? (
        <div className="col" style={{ gap: 10 }}>
          {(list?.length ?? 0) > 6 && <div className="search"><Search /><input className="input" value={q} onChange={(e) => setQ(e.target.value)} placeholder={t("搜索 Snippet")} aria-label={t("搜索 Snippet")} /></div>}
          {list?.length === 0 ? <Empty icon={<FileCode2 />} title={t("还没有 Snippet")}><Link to="/snippets">{t("去新建一个")}</Link></Empty>
            : <div className="snip-pick">{shown.map((s) => (
                <button key={s.name} type="button" onClick={() => pick(s)}>
                  <span className="grow"><span className="ellipsis">{s.title || s.name}</span><span className="mono ellipsis">{s.command.split("\n")[0]}</span></span><ChevronRight />
                </button>
              ))}</div>}
        </div>
      ) : (
        <div className="col" style={{ gap: 14 }}>
          {(picked.params ?? []).map((p) => <ParamField key={p.name} p={p} value={values[p.name]} onChange={(v) => setValues({ ...values, [p.name]: v })} />)}
          {command && <pre className="code"><span className="prompt">$ </span>{command}</pre>}
          {error && !missing && <div className="hint" style={{ color: "var(--crit)" }}>{error}</div>}
          <span className="hint">{t("只是把命令填进终端，不会自动执行，要自己按回车。")}</span>
        </div>
      )}
    </Modal>
  );
}
