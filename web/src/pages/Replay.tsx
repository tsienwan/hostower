// 在页面里回放一次终端会话的录像（asciicast v2）。
// 录像只当终端输出画出来：没有连接任何主机，也不接收键盘输入。
import { useCallback, useEffect, useRef, useState } from "react";
import { Pause, Play, RotateCcw } from "lucide-react";
import { Terminal as XTerm } from "@xterm/xterm";
import { WebglAddon } from "@xterm/addon-webgl";
import "@xterm/xterm/css/xterm.css";
import { useResolvedTheme } from "../theme";
import { ts, useT } from "../i18n";
import { termFont, termThemes } from "../termTheme";

type Event = [at: number, kind: "o" | "r", data: string];
interface Cast { cols: number; rows: number; events: Event[]; length: number }

const IDLE = 1.5; // 停顿最多等这么久：没人想看一个人发呆十分钟
const speeds = [1, 2, 4, 8];

// 读录像，同时把长停顿压短：时间轴上的位置都是压缩之后的。
export function parseCast(text: string): Cast {
  const lines = text.split("\n");
  const head = JSON.parse(lines[0]) as { width?: number; height?: number };
  const events: Event[] = [];
  let last = 0, clock = 0;
  for (const line of lines.slice(1)) {
    if (!line) continue;
    let ev: unknown;
    try { ev = JSON.parse(line); } catch { break; } // 面板中途断电时最后一行可能只写了一半
    if (!Array.isArray(ev) || typeof ev[0] !== "number" || typeof ev[2] !== "string" || (ev[1] !== "o" && ev[1] !== "r")) continue;
    clock += Math.min(IDLE, Math.max(0, ev[0] - last));
    last = ev[0];
    events.push([clock, ev[1], ev[2]]);
  }
  return { cols: head.width || 100, rows: head.height || 30, events, length: clock };
}

const mmss = (s: number) => `${Math.floor(s / 60)}:${String(Math.floor(s % 60)).padStart(2, "0")}`;

export default function Replay({ id }: { id: string }) {
  const t = useT();
  const theme = useResolvedTheme();
  const root = useRef<HTMLDivElement>(null);
  const box = useRef<HTMLDivElement>(null);
  const term = useRef<XTerm | null>(null);
  const cast = useRef<Cast | null>(null);
  const pos = useRef(0);      // 放到第几秒
  const next = useRef(0);     // 下一个要画的事件
  const [error, setError] = useState("");
  const [length, setLength] = useState(0);
  const [shown, setShown] = useState(0);
  const [playing, setPlaying] = useState(false);
  const [speed, setSpeed] = useState(1);

  // 字号跟着宽度走，让录像里的一整行正好放下；太窄时停在看得清的大小，左右滚动着看。
  const fit = useCallback(() => {
    const xt = term.current, el = box.current;
    if (!xt || !el) return;
    xt.options.fontSize = Math.max(9, Math.min(14, Math.floor((el.clientWidth - 24) / (xt.cols * 0.602) * 2) / 2));
  }, []);

  const apply = useCallback((ev: Event) => {
    const xt = term.current;
    if (!xt) return;
    if (ev[1] === "o") { xt.write(ev[2]); return; }
    const m = /^(\d{1,3})x(\d{1,3})$/.exec(ev[2]);
    if (m && +m[1] >= 20 && +m[1] <= 500 && +m[2] >= 5 && +m[2] <= 200) { xt.resize(+m[1], +m[2]); fit(); }
  }, [fit]);

  // 跳到某一秒：往后就接着画，往前就清屏从头画到那里。
  const seek = useCallback((to: number) => {
    const c = cast.current, xt = term.current;
    if (!c || !xt) return;
    if (to < pos.current) { xt.reset(); xt.resize(c.cols, c.rows); fit(); next.current = 0; }
    let buf = "";
    while (next.current < c.events.length && c.events[next.current][0] <= to) {
      const ev = c.events[next.current++];
      // 一次跳很远时把输出拼起来再画，比一条条画快得多。
      if (ev[1] === "o") buf += ev[2]; else { if (buf) xt.write(buf); buf = ""; apply(ev); }
    }
    if (buf) xt.write(buf);
    pos.current = to;
    setShown(to);
  }, [apply, fit]);

  useEffect(() => {
    let on = true;
    const xt = new XTerm({ fontFamily: termFont, fontSize: 13, lineHeight: 1.25, disableStdin: true, cursorBlink: false, scrollback: 10000, theme: termThemes[theme], allowProposedApi: false });
    term.current = xt;
    const ro = new ResizeObserver(fit);
    fetch(`/api/v1/terminal/${encodeURIComponent(id)}/recording`, { credentials: "same-origin" })
      .then(async (r) => { if (!r.ok) throw new Error((await r.json().catch(() => null))?.error || String(r.status)); return r.text(); })
      .then((text) => {
        if (!on || !box.current) return;
        const c = parseCast(text);
        cast.current = c;
        xt.resize(c.cols, c.rows);
        xt.open(box.current);
        try { xt.loadAddon(new WebglAddon()); } catch { /* 不支持 WebGL 时退回默认绘制 */ }
        fit();
        ro.observe(box.current);
        requestAnimationFrame(() => root.current?.scrollIntoView({ block: "nearest" })); // 播放条要看得见
        setLength(c.length);
        setPlaying(c.events.length > 0);
        if (!c.events.length) setError("这次会话没有输出");
      })
      .catch((e: Error) => { if (on) setError(e.message || "录像读不出来"); });
    return () => { on = false; ro.disconnect(); xt.dispose(); term.current = null; cast.current = null; pos.current = 0; next.current = 0; };
    // 主题变化由下面单独处理。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id, fit]);

  useEffect(() => { if (term.current) term.current.options.theme = termThemes[theme]; }, [theme]);

  useEffect(() => {
    if (!playing) return;
    let frame = 0, before = performance.now();
    const tick = (now: number) => {
      const c = cast.current;
      if (!c) return;
      const to = Math.min(c.length, pos.current + (Math.min(250, now - before) / 1000) * speed);
      before = now;
      seek(to);
      if (to >= c.length) { setPlaying(false); return; }
      frame = requestAnimationFrame(tick);
    };
    frame = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(frame);
  }, [playing, speed, seek]);

  const atEnd = length > 0 && shown >= length;
  const toggle = () => { if (atEnd) { seek(0); setPlaying(true); } else setPlaying((p) => !p); };
  const label = atEnd ? t("从头再放") : playing ? t("暂停") : t("播放");
  return (
    <div className="replay" ref={root}>
      <div className="replay-screen" onClick={() => { if (!error && !term.current?.hasSelection()) toggle(); }}>
        <div ref={box} />
        {error && <div className="replay-msg">{ts(error)}</div>}
      </div>
      <div className="replay-bar">
        <button type="button" className="btn ghost icon sm" disabled={!!error} onClick={toggle} title={label} aria-label={label}>{atEnd ? <RotateCcw /> : playing ? <Pause /> : <Play />}</button>
        <input type="range" min={0} max={length || 1} step={0.05} value={shown} disabled={!!error} aria-label={t("播放进度")} aria-valuetext={mmss(shown)}
          style={{ ["--at" as string]: `${length ? (shown / length) * 100 : 0}%` }} onChange={(e) => seek(Number(e.target.value))} />
        <span className="num replay-time">{mmss(shown)} / {mmss(length)}</span>
        <button type="button" className="btn ghost sm num replay-speed" disabled={!!error} title={t("播放速度")} aria-label={t("播放速度")} onClick={() => setSpeed((s) => speeds[(speeds.indexOf(s) + 1) % speeds.length])}>{speed}×</button>
      </div>
    </div>
  );
}
