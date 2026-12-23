// 自绘的日期和时间控件：代替浏览器自带的（样式不受控，深色下是一块灰底，各个系统长得也不一样）。
// 值的写法和原生的一样：日期 "2027-03-05"，时间 "03:30"，两个一起 "2027-03-05T03:30"。都按界面的时区理解，这里不换算。
import { useCallback, useEffect, useLayoutEffect, useRef, useState, type KeyboardEvent, type RefObject } from "react";
import { createPortal } from "react-dom";
import { CalendarDays, ChevronDown, ChevronLeft, ChevronRight, Clock3 } from "lucide-react";
import { formatStamp, lang, useT } from "./i18n";

const pad = (n: number) => String(n).padStart(2, "0");
const iso = (d: Date) => d.getUTCFullYear() + "-" + pad(d.getUTCMonth() + 1) + "-" + pad(d.getUTCDate());
const day = (y: number, m: number, d: number) => new Date(Date.UTC(y, m, d));
const parse = (v: string) => { const m = /^(\d{4})-(\d\d)-(\d\d)$/.exec(v); return m ? day(+m[1], +m[2] - 1, +m[3]) : null; };
const show = (d: Date, o: Intl.DateTimeFormatOptions) => new Intl.DateTimeFormat(lang(), { ...o, timeZone: "UTC" }).format(d);

/** 一周从哪天开始：1 是周一，7 是周日。浏览器说不出来就从周一开始。 */
function firstDay(): number {
  try {
    const l = new Intl.Locale(lang()) as Intl.Locale & { getWeekInfo?: () => { firstDay: number }; weekInfo?: { firstDay: number } };
    return (l.getWeekInfo?.() ?? l.weekInfo)?.firstDay ?? 1;
  } catch { return 1; }
}

/** 贴着按钮的浮层：下面放不下就往上放；点外面、滚动、改窗口大小都关掉。 */
function useFloat(anchor: RefObject<HTMLElement | null>, width: number, height: number) {
  const [open, setOpen] = useState(false);
  const [style, setStyle] = useState<{ left: number; top?: number; bottom?: number; width: number } | null>(null);
  const pop = useRef<HTMLDivElement>(null);
  const close = useCallback(() => setOpen(false), []);
  useLayoutEffect(() => {
    if (!open || !anchor.current) return;
    const r = anchor.current.getBoundingClientRect(), vh = window.innerHeight;
    const left = Math.max(8, Math.min(r.left, window.innerWidth - width - 8));
    const below = vh - r.bottom - 14 >= height, above = r.top - 14 >= height;
    setStyle(below ? { left, top: r.bottom + 6, width } : above ? { left, bottom: vh - r.top + 6, width } : { left, top: Math.max(8, Math.min(r.bottom + 6, vh - height - 8)), width });
  }, [open, anchor, width, height]);
  useEffect(() => {
    if (!open) return;
    const inside = (e: Event) => anchor.current?.contains(e.target as Node) || pop.current?.contains(e.target as Node);
    const out = (e: Event) => { if (!inside(e)) close(); };
    // 开着时按 Esc 只收起它，不管焦点在哪，也不关外面的弹窗
    const esc = (e: globalThis.KeyboardEvent) => {
      if (e.key !== "Escape") return;
      e.preventDefault(); e.stopPropagation(); close();
      const a = anchor.current;
      (a instanceof HTMLButtonElement ? a : a?.querySelector("input"))?.focus();
    };
    window.addEventListener("keydown", esc, true);
    window.addEventListener("pointerdown", out);
    window.addEventListener("scroll", out, true);
    window.addEventListener("resize", close);
    return () => { window.removeEventListener("pointerdown", out); window.removeEventListener("scroll", out, true); window.removeEventListener("resize", close); window.removeEventListener("keydown", esc, true); };
  }, [open, anchor, close]);
  return { open, setOpen, close, style, pop };
}

export function DateField({ value, onChange, id, min, max, clearable = true, label }: {
  value: string; onChange: (v: string) => void; id?: string; min?: string; max?: string; clearable?: boolean; label?: string;
}) {
  const t = useT();
  const btn = useRef<HTMLButtonElement>(null);
  const grid = useRef<HTMLDivElement>(null);
  const { open, setOpen, close, style, pop } = useFloat(btn, 292, 356);
  const today = formatStamp(Date.now()).slice(0, 10);
  const picked = parse(value);
  // at 是键盘停在哪一天，也决定显示哪个月；months 是正在挑月份。
  const [at, setAt] = useState(() => picked ?? parse(today)!);
  const [months, setMonths] = useState(false);
  useEffect(() => { if (open) { setAt(parse(value) ?? parse(today)!); setMonths(false); requestAnimationFrame(() => grid.current?.focus({ preventScroll: true })); } }, [open]); // eslint-disable-line react-hooks/exhaustive-deps

  const y = at.getUTCFullYear(), m = at.getUTCMonth();
  const off = (v: string) => (!!min && v < min) || (!!max && v > max);
  const move = (months: number) => { const last = day(y, m + months + 1, 0).getUTCDate(); setAt(day(y, m + months, Math.min(at.getUTCDate(), last))); };
  const done = (v: string) => { onChange(v); close(); btn.current?.focus(); };
  const start = firstDay();
  const lead = (day(y, m, 1).getUTCDay() - (start % 7) + 7) % 7;
  const days = Array.from({ length: 42 }, (_, i) => day(y, m, 1 - lead + i));

  const onKey = (e: KeyboardEvent) => {
    if (months || e.target !== grid.current) return;
    const step: Record<string, number> = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -7, ArrowDown: 7 };
    if (step[e.key]) setAt(day(y, m, at.getUTCDate() + step[e.key]));
    else if (e.key === "PageUp") move(e.shiftKey ? -12 : -1);
    else if (e.key === "PageDown") move(e.shiftKey ? 12 : 1);
    else if (e.key === "Enter" || e.key === " ") { if (!off(iso(at))) done(iso(at)); }
    else return;
    e.preventDefault();
  };

  return (
    <>
      <button ref={btn} id={id} type="button" className={"select-btn" + (open ? " open" : "")} aria-haspopup="dialog" aria-expanded={open} aria-label={label} onClick={() => setOpen(!open)}>
        <span className={"ellipsis grow" + (picked ? "" : " muted")}>{picked ? show(picked, { year: "numeric", month: "short", day: "numeric", weekday: "short" }) : t("选一天")}</span>
        <CalendarDays className="pick-icon" />
      </button>
      {open && style && createPortal(
        <div ref={pop} className="cal" role="dialog" aria-label={label ?? t("选一天")} style={style} onKeyDown={onKey}>
          <div className="cal-head">
            <button type="button" className={"cal-title" + (months ? " open" : "")} aria-expanded={months} onClick={() => setMonths(!months)}>
              {months ? show(at, { year: "numeric" }) : show(at, { year: "numeric", month: "long" })}<ChevronDown />
            </button>
            <button type="button" className="cal-nav" aria-label={months ? t("上一年") : t("上个月")} onClick={() => move(months ? -12 : -1)}><ChevronLeft /></button>
            <button type="button" className="cal-nav" aria-label={months ? t("下一年") : t("下个月")} onClick={() => move(months ? 12 : 1)}><ChevronRight /></button>
          </div>
          {months ? (
            <div className="cal-months">
              {Array.from({ length: 12 }, (_, i) => (
                <button key={i} type="button" className={"cal-month" + (picked && picked.getUTCFullYear() === y && picked.getUTCMonth() === i ? " on" : "") + (today.slice(0, 7) === y + "-" + pad(i + 1) ? " today" : "")}
                  onClick={() => { move(i - m); setMonths(false); requestAnimationFrame(() => grid.current?.focus({ preventScroll: true })); }}>{show(day(y, i, 1), { month: "short" })}</button>
              ))}
            </div>
          ) : (
            <>
              <div className="cal-week" aria-hidden>{days.slice(0, 7).map((d) => <span key={d.getUTCDay()}>{show(d, { weekday: "narrow" })}</span>)}</div>
              <div ref={grid} className="cal-days" role="grid" tabIndex={0} aria-label={show(at, { dateStyle: "full" })}>
                {days.map((d) => {
                  const v = iso(d);
                  return (
                    <button key={v} type="button" tabIndex={-1} disabled={off(v)} aria-label={show(d, { dateStyle: "long" })} aria-current={v === today ? "date" : undefined} aria-pressed={v === value}
                      className={"cal-day" + (d.getUTCMonth() !== m ? " out" : "") + (v === value ? " on" : "") + (v === today ? " today" : "") + (v === iso(at) ? " at" : "")}
                      onClick={() => done(v)}>{d.getUTCDate()}</button>
                  );
                })}
              </div>
            </>
          )}
          <div className="cal-foot">
            {clearable && <button type="button" className="btn ghost sm" disabled={!value} onClick={() => done("")}>{t("清除")}</button>}
            <span className="grow" />
            <button type="button" className="btn ghost sm" disabled={off(today)} onClick={() => done(today)}>{t("今天")}</button>
          </div>
        </div>,
        document.body,
      )}
    </>
  );
}

/** 读手打的时间："3:30"、"0330"、"3" 都认；读不出来是空的。 */
export function readTime(s: string): string {
  const m = /^\s*(\d{1,2})\s*[:：.]?\s*(\d{2})?\s*$/.exec(s);
  return m && +m[1] < 24 && +(m[2] ?? 0) < 60 ? pad(+m[1]) + ":" + (m[2] ?? "00") : "";
}

export function TimeField({ value, onChange, id, disabled, label }: { value: string; onChange: (v: string) => void; id?: string; disabled?: boolean; label?: string }) {
  const t = useT();
  const box = useRef<HTMLDivElement>(null);
  const { open, setOpen, close, style, pop } = useFloat(box, 176, 232);
  const [text, setText] = useState(value);
  useEffect(() => setText(value), [value]);
  const [h, m] = value ? value.split(":") : ["", ""];
  // 分钟每五分钟一格；手打的别的数也列出来。
  const mins = Array.from({ length: 12 }, (_, i) => pad(i * 5));
  if (m && !mins.includes(m)) { mins.push(m); mins.sort(); }
  useLayoutEffect(() => { if (open && style) pop.current?.querySelectorAll<HTMLElement>(".on").forEach((el) => { el.parentElement!.scrollTop = el.offsetTop - 84; }); }, [open, style]); // eslint-disable-line react-hooks/exhaustive-deps
  const commit = () => { const v = readTime(text); if (v) { setText(v); if (v !== value) onChange(v); } else setText(value); };
  return (
    <div ref={box} className={"time-field" + (open ? " open" : "")}>
      <input id={id} className="input num" inputMode="numeric" autoComplete="off" maxLength={5} placeholder="--:--" aria-label={label} disabled={disabled} value={text}
        onChange={(e) => { setText(e.target.value); if (/^\d\d:\d\d$/.test(e.target.value) && readTime(e.target.value)) onChange(e.target.value); }}
        onFocus={(e) => e.target.select()} onBlur={commit}
        onKeyDown={(e) => {
          if (e.key === "Enter") { commit(); close(); }
          else if (e.key === "ArrowDown" && !open) { e.preventDefault(); setOpen(true); }
        }} />
      <button type="button" tabIndex={-1} className="time-btn" disabled={disabled} aria-label={t("选时间")} onClick={() => setOpen(!open)}><Clock3 className="pick-icon" /></button>
      {open && style && createPortal(
        <div ref={pop} className="cal time-pop" role="dialog" aria-label={label ?? t("选时间")} style={style}>
          {([[Array.from({ length: 24 }, (_, i) => pad(i)), h, (v: string) => onChange(v + ":" + (m || "00")), t("时@@几点")], [mins, m, (v: string) => { onChange((h || "00") + ":" + v); close(); }, t("分@@几分")]] as const).map(([list, cur, set, name]) => (
            <div key={name} className="time-col">
              <span className="time-cap">{name}</span>
              <div className="time-list" role="listbox" aria-label={name}>
                {list.map((v) => <button key={v} type="button" role="option" aria-selected={v === cur} className={"time-item" + (v === cur ? " on" : "")} onClick={() => set(v)}>{v}</button>)}
              </div>
            </div>
          ))}
        </div>,
        document.body,
      )}
    </div>
  );
}

/** 日期和时间一起选。 */
export function DateTimeField({ value, onChange, id, min }: { value: string; onChange: (v: string) => void; id?: string; min?: string }) {
  const [d = "", h = ""] = value.split("T");
  return (
    <div className="datetime">
      <DateField id={id} value={d} min={min} clearable={false} onChange={(v) => onChange(v + "T" + (h || "08:00"))} />
      <TimeField value={h} onChange={(v) => onChange(d + "T" + v)} />
    </div>
  );
}
