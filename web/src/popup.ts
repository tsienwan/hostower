// 会话输入框里往上弹的小面板（选模型、权限和目录共用）：贴着按钮的上边，点外面、按 Esc 关掉，手机上占满一行。
import { useEffect, useLayoutEffect, useRef } from "react";

export const popWidth = () => { const vw = document.documentElement.clientWidth; return vw < 480 ? vw - 20 : 372; };

/** side 是和按钮的哪一边对齐。 */
export function usePopUp(open: boolean, onClose: () => void, side: "left" | "right" = "right") {
  const btn = useRef<HTMLButtonElement>(null);
  const pop = useRef<HTMLDivElement>(null);
  const place = () => {
    const b = btn.current?.getBoundingClientRect(), el = pop.current;
    if (!b || !el) return;
    const vw = document.documentElement.clientWidth, w = popWidth();
    el.style.width = w + "px";
    el.style.left = Math.max(10, Math.min(side === "left" ? b.left : b.right - w, vw - w - 10)) + "px";
    el.style.bottom = window.innerHeight - b.top + 8 + "px";
    el.style.maxHeight = Math.max(180, b.top - 20) + "px";
  };
  useLayoutEffect(() => { if (open) place(); });
  useEffect(() => {
    if (!open) return;
    const down = (e: PointerEvent) => { const x = e.target as Element; if (!btn.current?.contains(x) && !pop.current?.contains(x) && !x.closest?.(".overlay")) onClose(); };
    const key = (e: KeyboardEvent) => { if (e.key === "Escape" && !document.querySelector(".overlay")) { e.stopPropagation(); onClose(); btn.current?.focus(); } };
    const move = () => requestAnimationFrame(place);
    window.addEventListener("pointerdown", down);
    window.addEventListener("keydown", key, true);
    window.addEventListener("resize", move);
    window.visualViewport?.addEventListener("resize", move);
    return () => {
      window.removeEventListener("pointerdown", down); window.removeEventListener("keydown", key, true);
      window.removeEventListener("resize", move); window.visualViewport?.removeEventListener("resize", move);
    };
  }, [open]); // eslint-disable-line react-hooks/exhaustive-deps
  return { btn, pop };
}
