// 小部件：背景层、主题切换、语言切换、标志、数字滚动。
import { useEffect, useId, useRef, useState } from "react";
import { Check, ChevronsUpDown, Languages, Monitor, Moon, Sun } from "lucide-react";
import type { Host } from "./api";
import { setThemeMode, useThemeMode, type ThemeMode } from "./theme";
import { lang, langSetting, languages, setLang, useT, type LangMode } from "./i18n";

const reduced = () => window.matchMedia("(prefers-reduced-motion: reduce)").matches;

/** 全屏背景层：一层安静的纯色。内容本身才是主角。 */
export function Backdrop() {
  return <div className="backdrop" aria-hidden />;
}

const modes: { mode: ThemeMode; label: string; icon: typeof Sun }[] = [
  { mode: "system", label: "跟随系统", icon: Monitor },
  { mode: "dark", label: "深色", icon: Moon },
  { mode: "light", label: "浅色", icon: Sun },
];

/** 主题切换：一个图标按钮，点开后三选一（跟随系统 / 深色 / 浅色）。 */
export function ThemeSwitch({ placement = "top" }: { placement?: "top" | "bottom" }) {
  const t = useT();
  const mode = useThemeMode();
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  const Current = modes.find((m) => m.mode === mode)!.icon;

  useEffect(() => {
    if (!open) return;
    const onDown = (e: PointerEvent) => { if (!ref.current?.contains(e.target as Node)) setOpen(false); };
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && setOpen(false);
    window.addEventListener("pointerdown", onDown);
    window.addEventListener("keydown", onKey);
    return () => { window.removeEventListener("pointerdown", onDown); window.removeEventListener("keydown", onKey); };
  }, [open]);

  return (
    <div className="pop-anchor" ref={ref}>
      <button className="btn ghost icon sm" aria-haspopup="menu" aria-expanded={open} aria-label={t("主题")} title={t("主题")} onClick={() => setOpen(!open)}>
        <Current />
      </button>
      {open && (
        <div className={"menu " + placement} role="menu" aria-label={t("主题")}>
          {modes.map((m) => (
            <button key={m.mode} role="menuitemradio" aria-checked={mode === m.mode} className={"menu-item" + (mode === m.mode ? " on" : "")}
              onClick={() => { setThemeMode(m.mode); setOpen(false); }}>
              <m.icon /><span>{t(m.label)}</span>{mode === m.mode && <Check className="tick" />}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

export type HostTone = "ok" | "warn" | "crit" | "idle";

export function hostTone(h: Host): HostTone {
  const st = h.status, l = st.latest;
  if (!st.known) return "idle";
  if (!st.online) return "crit";
  if (l && (l.cpu >= 90 || l.mem >= 90 || l.disk >= 90)) return "crit";
  if (l && (l.cpu >= 75 || l.mem >= 75 || l.disk >= 75)) return "warn";
  return "ok";
}

// 数字从 0 滚上来只在打开页面后的第一次出现；之后切回总览直接显示当前值，只有数值变化时才滚动。
// 否则每次切页签都要等 0.7 秒的动画，看起来像在加载、像卡顿。
let introDone = false;

/** 数字滚动到目标值。 */
export function CountUp({ value }: { value: number }) {
  const skip = reduced() || introDone;
  const [shown, setShown] = useState(skip ? value : 0);
  const from = useRef(skip ? value : 0);
  useEffect(() => {
    if (reduced()) { setShown(value); return; }
    if (from.current === value) { setShown(value); return; }
    introDone = true; // 同一次渲染里的其他数字已经按“第一次”渲染过了，这里改标记不影响它们
    const start = performance.now(), a = from.current, d = 700;
    let raf = 0;
    const tick = (t: number) => {
      const p = Math.max(0, Math.min(1, (t - start) / d)); // 第一帧的时间可能比 start 还早一点，不能算出负数
      const v = Math.round(a + (value - a) * (1 - Math.pow(1 - p, 3)));
      from.current = v;
      setShown(v);
      if (p < 1) raf = requestAnimationFrame(tick);
    };
    raf = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(raf);
  }, [value]);
  return <>{shown.toLocaleString()}</>;
}

/** 项目标志：海上的灯塔。页面里用的是没有底板的版本——直接画在页面背景上，
 *  配色写在 styles/extras.css 的 .logo 里：深色主题下塔身是白的，浅色主题下是深色的。
 *  和 iOS 主屏幕图标（web/icons/apple-touch-icon.svg）、浏览器标签页图标（public/favicon.svg）是同一个图形。 */
export function Logo({ size = 28 }: { size?: number }) {
  // 同一页面上可能有两个标志，渐变和裁剪的 id 不能重复
  const id = useId().replace(/:/g, "");
  const sea = `${id}-sea`, beamR = `${id}-br`, beamL = `${id}-bl`;
  return (
    <svg className="logo" width={size} height={size} viewBox="6 4 88 88" role="img" aria-label="Hostower" style={{ flex: "none", display: "block" }}>
      <defs>
        <linearGradient id={beamR} x1="58" y1="0" x2="92" y2="0" gradientUnits="userSpaceOnUse">
          <stop offset="0" style={{ stopColor: "var(--logo-beam)", stopOpacity: "var(--logo-beam-a)" }} />
          <stop offset="1" style={{ stopColor: "var(--logo-beam)", stopOpacity: 0 }} />
        </linearGradient>
        <linearGradient id={beamL} x1="42" y1="0" x2="8" y2="0" gradientUnits="userSpaceOnUse">
          <stop offset="0" style={{ stopColor: "var(--logo-beam)", stopOpacity: "calc(var(--logo-beam-a) * 0.6)" }} />
          <stop offset="1" style={{ stopColor: "var(--logo-beam)", stopOpacity: 0 }} />
        </linearGradient>
        <clipPath id={sea}><path d="M8 80c7-5.4 14-5.4 21 0s14 5.4 21 0 14-5.4 21 0 14 5.4 21 0V0H8z" /></clipPath>
      </defs>
      <path className="logo-beam" d="M58 26.5 96 14.3v30.7z" fill={`url(#${beamR})`} />
      <path className="logo-beam" d="M42 26.5 4 17.9v23.6z" fill={`url(#${beamL})`} />
      <path d="M13 70c6.2-4.6 12.3-4.6 18.5 0s12.3 4.6 18.5 0 12.3-4.6 18.5 0 12.3 4.6 18.5 0" fill="none" stroke="var(--logo-wave1)" strokeWidth="5.5" strokeLinecap="round" style={{ opacity: "var(--logo-wave1-a)" }} />
      <g fill="currentColor">
        <path d="M37 23.5 50 12.5l13 11z" stroke="currentColor" strokeWidth="1.5" strokeLinejoin="round" />
        <circle cx="50" cy="10.6" r="2.3" />
        <rect x="35.5" y="34" width="29" height="5" rx="2.5" />
      </g>
      <rect x="40" y="23.5" width="20" height="11" rx="1" fill="var(--logo-lamp)" />
      <g clipPath={`url(#${sea})`}>
        <path d="M40 39h20l5.2 47H34.8z" fill="currentColor" />
        <path d="M38.6 51.5h22.8l.7 6H37.9z" fill="var(--logo-sea)" />
      </g>
      <path d="M8 80c7-5.4 14-5.4 21 0s14 5.4 21 0 14-5.4 21 0 14 5.4 21 0" fill="none" stroke="var(--logo-sea)" strokeWidth="7" strokeLinecap="round" />
    </svg>
  );
}

/** 语言切换：一个图标按钮，点开后选择。 */
/** named：不是一个小图标，而是写着当前语言的胶囊（登录页用）。 */
export function LangSwitch({ placement = "top", named }: { placement?: "top" | "bottom"; named?: boolean }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  const current = langSetting();
  useEffect(() => {
    if (!open) return;
    const onDown = (e: PointerEvent) => { if (!ref.current?.contains(e.target as Node)) setOpen(false); };
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && setOpen(false);
    window.addEventListener("pointerdown", onDown);
    window.addEventListener("keydown", onKey);
    return () => { window.removeEventListener("pointerdown", onDown); window.removeEventListener("keydown", onKey); };
  }, [open]);
  const options: { mode: LangMode; label: string }[] = [{ mode: "system", label: t("跟随系统") }, ...languages.map((l) => ({ mode: l.code as LangMode, label: l.label }))];
  return (
    <div className="pop-anchor" ref={ref}>
      <button type="button" className={named ? "btn lang-pill" : "btn ghost icon sm"} aria-haspopup="menu" aria-expanded={open} aria-label={t("语言")} title={named ? undefined : t("语言")} onClick={() => setOpen(!open)}>
        <Languages />{named && <><span>{languages.find((l) => l.code === lang())?.label}</span><ChevronsUpDown /></>}
      </button>
      {open && (
        <div className={"menu " + placement} role="menu" aria-label={t("语言")}>
          {options.map((o) => (
            <button key={o.mode} role="menuitemradio" aria-checked={current === o.mode} className={"menu-item" + (current === o.mode ? " on" : "")}
              onClick={() => { setLang(o.mode); setOpen(false); }}>
              <span>{o.label}</span>{current === o.mode && <Check className="tick" />}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
