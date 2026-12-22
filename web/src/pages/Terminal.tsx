// 主机的交互终端。打开终端是高危操作：先当场确认，确认后才连上；整段会话会被录制。
import { useCallback, useEffect, useRef, useState } from "react";
import { Link, useParams, useSearchParams } from "react-router-dom";
import { ArrowLeft, ChevronRight, FileCode2, Highlighter, KeyRound, Play, Power, RotateCw, SquareTerminal, TriangleAlert, Video } from "lucide-react";
import { Terminal as XTerm } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";
import { WebglAddon } from "@xterm/addon-webgl";
import "@xterm/xterm/css/xterm.css";
import { api, type Req } from "../api";
import { toast, useStore } from "../store";
import { useResolvedTheme } from "../theme";
import { ts, useT } from "../i18n";
import { ApprovalCard } from "./Requests";
import { createHighlighter } from "../termHighlight";
import { termFont, termThemes } from "../termTheme";
import { SnippetInsert, TermKeys, ctrlOf } from "./TermTools";

const HL_KEY = "hostower.term.highlight";
const loadHL = () => { try { return localStorage.getItem(HL_KEY) !== "0"; } catch { return true; } };

type Phase = "requesting" | "confirm" | "connecting" | "open" | "closed" | "error";

export function TerminalPage() {
  const t = useT();
  const { name = "" } = useParams();
  // ?login=<应用名>：订阅登录。登录命令按应用名从内置目录里查（不接受地址栏里写的任意命令），连上后预先填进终端，回车由人来按。
  // 容器应用的命令里有 {instance}：换成 ?instance= 给的实例名，只接受实例名允许的字符。
  const [sp] = useSearchParams();
  const loginApp = sp.get("login") ?? "";
  const loginInstance = sp.get("instance") ?? "";
  const [login, setLogin] = useState<{ title: string; command: string; hint?: string } | null>(null);
  useEffect(() => {
    if (!loginApp) return;
    api.apps().then((c) => {
      const a = c.apps.find((x) => x.name === loginApp);
      if (!a?.ai?.login) return;
      let command = a.ai.login;
      if (command.includes("{instance}")) {
        if (!/^[a-z0-9][a-z0-9-]{0,30}$/.test(loginInstance)) return;
        command = command.replaceAll("{instance}", loginInstance);
      }
      setLogin({ title: ts(a.title), command, hint: a.ai.loginHint });
    }).catch(() => {});
  }, [loginApp, loginInstance]);
  const loginRef = useRef<string>("");
  loginRef.current = login?.command ?? "";
  const host = useStore((s) => s.hosts.find((h) => h.name === name));
  const paused = useStore((s) => s.paused);
  const [req, setReq] = useState<Req | null>(null);
  const live = useStore((s) => s.requests.find((r) => r.id === req?.id));
  const [phase, setPhase] = useState<Phase>("requesting");
  const [message, setMessage] = useState("");
  const box = useRef<HTMLDivElement>(null);
  const theme = useResolvedTheme();
  const term = useRef<XTerm | null>(null);
  const sock = useRef<WebSocket | null>(null);
  const ended = useRef(false); // 是用户自己点了“结束会话”
  // 关键词高亮：只影响页面上的显示。用 ref 让它在会话中途也能开关。
  const [highlight, setHighlight] = useState(loadHL);
  const hl = useRef(highlight);
  const toggleHL = () => setHighlight((v) => { hl.current = !v; try { localStorage.setItem(HL_KEY, !v ? "1" : "0"); } catch { /* 存不了就只在这次生效 */ } return !v; });
  // 触屏设备：屏幕键盘没有 Esc、Tab、Ctrl 和方向键，下面补一条。Ctrl 按一下管下一个字符。
  const [touch] = useState(() => window.matchMedia("(pointer: coarse)").matches);
  const [ctrl, setCtrl] = useState(false);
  const ctrlRef = useRef(false);
  const holdCtrl = (v: boolean) => { ctrlRef.current = v; setCtrl(v); };
  const [inserting, setInserting] = useState(false);
  const sendKeys = (data: string) => { const ws = sock.current; if (ws?.readyState === WebSocket.OPEN) ws.send(new TextEncoder().encode(ctrlRef.current ? ctrlOf(data) : data)); if (ctrlRef.current) holdCtrl(false); };
  // 经 xterm 粘贴：主机上的 shell 支持“括号粘贴”时，多行内容只会停在命令行上，不会一行行跑起来。
  const pasteText = (text: string) => {
    const xt = term.current;
    if (!xt || !text) return;
    if (/[\r\n]/.test(text.trim()) && !xt.modes.bracketedPasteMode) { toast(t("现在贴多行会直接一行行执行，所以没有贴。先退出正在运行的程序，回到命令行再试。"), "err"); return; }
    xt.paste(text.trim());
    xt.focus();
  };
  const pasteClipboard = () => {
    if (!navigator.clipboard?.readText) { toast(t("浏览器不让网页读剪贴板，请长按终端粘贴"), "err"); return; }
    navigator.clipboard.readText().then(pasteText).catch(() => toast(t("浏览器不让网页读剪贴板，请长按终端粘贴"), "err"));
  };
  const end = () => { ended.current = true; sock.current?.close(1000); };

  // 进入页面就提交一个“开终端”的请求；它要当场确认之后才生效。
  const request = useCallback(() => {
    setPhase("requesting");
    setMessage("");
    setReq(null);
    api.openTerminal(name).then((r) => { setReq(r); setPhase("confirm"); }).catch((e) => { setMessage(e.message); setPhase("error"); });
  }, [name]);
  useEffect(() => { request(); }, [request]);

  // 请求被批准（或被拒绝、过期）后切换阶段。
  const state = live?.state ?? req?.state;
  useEffect(() => {
    if (phase !== "confirm" || !state) return;
    if (state === "running") setPhase("connecting");
    else if (state !== "pending") { setMessage(state === "denied" ? t("已取消。") : state === "expired" ? t("确认超时了。") : t("请求没有通过。")); setPhase("error"); }
  }, [state, phase, t]);

  // 连上终端。
  useEffect(() => {
    if (phase !== "connecting" || !req || !box.current) return;
    const xt = new XTerm({
      fontFamily: termFont, fontSize: 13.5, lineHeight: 1.25,
      cursorBlink: true, scrollback: 10000, theme: termThemes[theme], allowProposedApi: false,
    });
    const fit = new FitAddon();
    xt.loadAddon(fit);
    xt.open(box.current);
    // 用 WebGL 绘制：不依赖运行时插入的内联样式，和严格的内容安全策略兼容。
    try { xt.loadAddon(new WebglAddon()); } catch { /* 不支持 WebGL 时退回默认绘制 */ }
    fit.fit();
    term.current = xt;

    // 复制和粘贴：拖动选中后松开鼠标就复制；有选区时 Ctrl+C 是复制而不是中断；Ctrl+V 交给浏览器粘贴。
    const copy = () => {
      const text = xt.getSelection();
      if (!text) return;
      const done = () => toast(t("已复制 {n} 个字符", { n: text.length }));
      // 浏览器不给剪贴板权限时，退回到老办法：借一个看不见的文本框复制。
      const fallback = () => {
        const ta = document.createElement("textarea");
        ta.value = text;
        ta.setAttribute("readonly", "");
        ta.className = "clip-helper";
        document.body.appendChild(ta);
        ta.select();
        let ok = false;
        try { ok = document.execCommand("copy"); } catch { ok = false; }
        ta.remove();
        xt.focus();
        if (ok) done(); else toast(t("没能自动复制，请用右键菜单里的“复制”"));
      };
      if (navigator.clipboard?.writeText) navigator.clipboard.writeText(text).then(done).catch(fallback); else fallback();
    };
    const onMouseUp = () => setTimeout(copy, 0);
    box.current.addEventListener("mouseup", onMouseUp);
    xt.attachCustomKeyEventHandler((e) => {
      if (e.type !== "keydown" || !(e.ctrlKey || e.metaKey) || e.altKey) return true;
      const k = e.key.toLowerCase();
      if (k === "c" && xt.hasSelection()) { copy(); xt.clearSelection(); return false; }
      if (k === "v") return false;
      return true;
    });
    const host = box.current;

    const ws = new WebSocket(`${location.protocol === "https:" ? "wss" : "ws"}://${location.host}/api/v1/terminal/${req.id}/ws?cols=${xt.cols}&rows=${xt.rows}`);
    ws.binaryType = "arraybuffer";
    sock.current = ws;
    ended.current = false;
    const enc = new TextEncoder();
    const dec = new TextDecoder("utf-8");
    const paint = createHighlighter();
    ws.onopen = () => {
      setPhase("open");
      xt.focus();
      // 等提示符出来再填登录命令（不带回车）。
      if (loginRef.current) setTimeout(() => { if (ws.readyState === WebSocket.OPEN && loginRef.current) ws.send(enc.encode(loginRef.current)); }, 900);
    };
    ws.onmessage = (e) => {
      if (!(e.data instanceof ArrayBuffer)) return;
      // 高亮器要一直跟着输出走（它记着当前有没有颜色、是不是全屏程序），关掉高亮时只是不用它的结果。
      const text = dec.decode(new Uint8Array(e.data), { stream: true });
      const painted = paint(text);
      xt.write(hl.current ? painted : text);
    };
    ws.onclose = (e) => { setMessage(ended.current ? t("你结束了会话。") : e.reason || t("连接已断开。")); setPhase((p) => (p === "open" || p === "connecting" ? "closed" : p)); };
    const onData = xt.onData((d) => {
      if (ctrlRef.current) { d = ctrlOf(d); holdCtrl(false); }
      if (ws.readyState === WebSocket.OPEN) ws.send(enc.encode(d));
    });
    const onResize = xt.onResize(({ cols, rows }) => ws.readyState === WebSocket.OPEN && ws.send(JSON.stringify({ cols, rows })));
    // 尺寸变了之后要整屏重绘一次：否则 WebGL 画布会留白，直到下一次有输出或点击。
    const ro = new ResizeObserver(() => { try { fit.fit(); requestAnimationFrame(() => xt.refresh(0, xt.rows - 1)); } catch { /* 容器还没有尺寸 */ } });
    ro.observe(box.current);
    return () => { host.removeEventListener("mouseup", onMouseUp); ro.disconnect(); onData.dispose(); onResize.dispose(); ws.close(); xt.dispose(); term.current = null; sock.current = null; };
    // 主题变化由下面单独处理，不重连。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [phase === "connecting" || phase === "open" || phase === "closed", req?.id]);

  // 屏幕键盘弹出时，页面本身不会变矮，终端的下半截（正在敲的那一行）会躲在键盘后面：跟着看得见的高度收缩，并收起底栏。
  const typing = phase === "open" && touch;
  useEffect(() => {
    const vv = window.visualViewport;
    if (!typing || !vv) return;
    const root = document.documentElement;
    const sync = () => {
      const up = window.innerHeight - vv.height > 120;
      root.classList.toggle("kb-open", up);
      root.style.setProperty("--vvh", vv.height + "px");
      if (up) window.scrollTo(0, 0);
    };
    sync();
    vv.addEventListener("resize", sync);
    vv.addEventListener("scroll", sync);
    return () => { vv.removeEventListener("resize", sync); vv.removeEventListener("scroll", sync); root.classList.remove("kb-open"); root.style.removeProperty("--vvh"); };
  }, [typing]);

  useEffect(() => { if (term.current) term.current.options.theme = termThemes[theme]; }, [theme]);

  const showTerm = phase === "connecting" || phase === "open" || phase === "closed";
  return (
    <>
      <div className="topbar">
        <Link to="/" className="crumb hide-sm">{t("总览")}</Link>
        <ChevronRight size={14} className="crumb-sep hide-sm" />
        <Link to={`/hosts/${name}`} className="crumb">{name}</Link>
        <ChevronRight size={14} className="crumb-sep" />
        <h1>{t("终端")}</h1>
        {phase === "open" && <span className="badge ok"><Video />{t("录制中")}</span>}
        {phase === "connecting" && <span className="badge neutral">{t("连接中…")}</span>}
        {phase === "closed" && <span className="badge neutral">{t("已结束")}</span>}
        <span className="grow" />
        {showTerm && <span className="muted hide-sm" style={{ fontSize: 12.5 }}>{t("选中即复制 · Ctrl+V 粘贴 · 滚轮翻看历史")}</span>}
        {showTerm && <button className={"btn" + (highlight ? " active" : "")} aria-pressed={highlight} onClick={toggleHL} title={t("给输出里的错误、警告、成功、地址等关键内容上色（只影响显示，不影响录像）")}><Highlighter /><span className="hide-sm">{t("高亮")}</span></button>}
        {phase === "open" && !touch && <button className="btn" onClick={() => setInserting(true)} title={t("选一个 Snippet，把命令填进终端")}><FileCode2 /><span className="hide-sm">{t("插入 Snippet")}</span></button>}
        {(phase === "open" || phase === "connecting") && <button className="btn danger" onClick={end} title={t("断开并结束这次会话；也可以在终端里输入 exit")}><Power /><span className="hide-sm">{t("结束会话")}</span></button>}
        {(phase === "closed" || phase === "error") && <Link className="btn" to={`/hosts/${name}`}><ArrowLeft /><span className="hide-sm">{t("返回主机")}</span></Link>}
        {(phase === "closed" || phase === "error") && <button className="btn primary" onClick={request} disabled={paused}><RotateCw />{t("重新打开")}</button>}
{req && phase === "closed" && <Link className="btn" to={`/requests/${req.id}?replay=1`}><Play /><span className="hide-sm">{t("回放")}</span></Link>}
      </div>
      <div className="content term-content">
        {phase === "requesting" && <div className="card"><div className="empty sm"><span>{t("正在准备…")}</span></div></div>}
        {phase === "error" && (
          <div className="card"><div className="empty"><TriangleAlert /><strong>{t("终端没有打开")}</strong><span>{ts(message)}</span></div></div>
        )}
        {phase === "confirm" && req && (
          <div className="page narrow">
            <ApprovalCard r={live ?? req} title={t("打开 {name} 的终端", { name })}
              lead={<>{t("终端里敲的命令")}<b>{t("不会逐条判级")}</b>{t("，包括平时会被禁止的命令，所以打开终端按高危操作处理。整段会话会被录制并写入审计")}{host?.sensitivity === "high" ? t("；这是一台高敏感主机") : ""}{t("。")}</>} />
          </div>
        )}
        {login && showTerm && (
          <div className="note" style={{ margin: "0 0 10px" }}><KeyRound /><span>
            {t("订阅登录 {app}：终端里已经填好 ", { app: login.title })}<span className="mono">{login.command}</span>{t("，按回车开始。")}{login.hint ? " " + ts(login.hint) : ""}
            {" "}{t("登录完成后输入 exit 结束会话。")}
          </span></div>
        )}
        {showTerm && (
          <div className="term-frame">
            <div ref={box} className="term-box" />
            {phase === "open" && touch && (
              <TermKeys ctrl={ctrl} onCtrl={() => { holdCtrl(!ctrl); term.current?.focus(); }} send={sendKeys} paste={pasteClipboard} snippet={() => setInserting(true)}
                arrow={(d) => sendKeys((term.current?.modes.applicationCursorKeysMode ? "\x1bO" : "\x1b[") + d)} />
            )}
            {phase === "closed" && <div className="term-closed"><SquareTerminal size={16} />{t("会话已结束：{message}　录像已保存，点右上角回放，以后也能在“活动”里找到。", { message: ts(message) })}</div>}
          </div>
        )}
      </div>
      {inserting && <SnippetInsert host={name} onClose={() => setInserting(false)} onInsert={(cmd) => { setInserting(false); pasteText(cmd); }} />}
    </>
  );
}
