// 按钮下面弹出来的菜单：贴着按钮，放不下就往里收；点外面、按 Esc、选了一项就关掉，上下方向键能移动。
// 页面滚走了也关掉：留在原地的菜单会贴到别的按钮旁边，看着像是那一个的。
import { useCallback, useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import type { LucideIcon } from "lucide-react";

export interface DropItem { icon?: LucideIcon; label: ReactNode; side?: ReactNode; on?: boolean; danger?: boolean; line?: boolean; act: () => void }

export function Drop({ items, children, className, label, side = "right", width, title, disabled, opened }: { items: (DropItem | null | false | undefined)[]; children: ReactNode; className: string; label: string; side?: "left" | "right" | "center"; width?: number; /** 菜单最上面的一行小字：在给谁选。 */ title?: string; disabled?: boolean; /** 一画出来就打开。 */ opened?: boolean }) {
  const [open, setOpen] = useState(!!opened);
  const [pos, setPos] = useState<{ left: number; top: number; maxHeight: number } | null>(null);
  const btn = useRef<HTMLButtonElement>(null);
  const pop = useRef<HTMLDivElement>(null);
  const close = useCallback(() => { setOpen(false); setPos(null); }, []);
  const place = useCallback(() => {
    const b = btn.current?.getBoundingClientRect(), el = pop.current;
    if (!b || !el) return;
    const vw = document.documentElement.clientWidth, w = el.offsetWidth;
    const left = side === "left" ? b.left : side === "center" ? b.left + b.width / 2 - w / 2 : b.right - w;
    // 下面放不下、上面更宽敞时往上弹。
    const vv = window.visualViewport, foot = vv ? Math.min(window.innerHeight, vv.offsetTop + vv.height) : window.innerHeight; // 手机键盘开着时，下边界是键盘上沿
    const below = foot - b.bottom - 20, above = b.top - 20, h = el.scrollHeight + 2;
    const up = h > below && above > below;
    setPos({ left: Math.max(10, Math.min(left, vw - w - 10)), top: up ? Math.max(14, b.top - 6 - Math.min(h, above)) : b.bottom + 6, maxHeight: up ? above : below });
  }, [side]);
  useLayoutEffect(() => { if (open) place(); }, [open, place]);
  useEffect(() => {
    if (!open) return;
    const down = (e: PointerEvent) => { const x = e.target as Node; if (!btn.current?.contains(x) && !pop.current?.contains(x)) close(); };
    const key = (e: KeyboardEvent) => {
      if (e.key === "Escape") { e.stopPropagation(); close(); btn.current?.focus(); return; }
      if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
      e.preventDefault();
      const all = [...pop.current!.querySelectorAll<HTMLElement>("button")], i = all.indexOf(document.activeElement as HTMLElement);
      all[(i + (e.key === "ArrowDown" ? 1 : i < 0 ? 0 : -1) + all.length) % all.length]?.focus();
    };
    window.addEventListener("pointerdown", down);
    window.addEventListener("keydown", key, true);
    const move = () => requestAnimationFrame(place);
    window.addEventListener("resize", move);
    const from = btn.current!.getBoundingClientRect().top;
    const scrolled = (e: Event) => { if (!pop.current?.contains(e.target as Node) && Math.abs((btn.current?.getBoundingClientRect().top ?? 0) - from) > 4) close(); };
    document.addEventListener("scroll", scrolled, true);
    window.visualViewport?.addEventListener("resize", move);
    return () => {
      window.removeEventListener("pointerdown", down); window.removeEventListener("keydown", key, true);
      document.removeEventListener("scroll", scrolled, true);
      window.removeEventListener("resize", move); window.visualViewport?.removeEventListener("resize", move);
    };
  }, [open, close, place]);
  return (
    <>
      <button ref={btn} type="button" className={className + (open ? " open" : "")} aria-haspopup="menu" aria-expanded={open} aria-label={label} title={label} disabled={disabled} onClick={() => (open ? close() : setOpen(true))}>{children}</button>
      {open && createPortal(
        <div ref={pop} className="menu drop" role="menu" aria-label={label} style={{ ...(pos ?? { left: 0, top: 0, visibility: "hidden" }), width }}>
          {title && <div className="menu-title">{title}</div>}
          {items.map((x, i) => x && (
            <button key={i} type="button" role={x.on === undefined ? "menuitem" : "menuitemradio"} aria-checked={x.on} className={"menu-item" + (x.on ? " on" : "") + (x.danger ? " danger" : "") + (x.line ? " line" : "")} onClick={() => { close(); btn.current?.focus({ preventScroll: true }); x.act(); }}>
              {x.icon && <x.icon />}<span className="grow">{x.label}</span>{x.side}
            </button>
          ))}
        </div>, document.body)}
    </>
  );
}
