// 贴着按钮弹出的小面板（选模型、备用模型、权限和目录共用）：点外面、按 Esc 关掉，手机上占满一行。
import { useEffect, useLayoutEffect, useRef } from "react";

export const popWidth = () => { const vw = document.documentElement.clientWidth; return vw < 480 ? vw - 20 : 372; };

/** side 是和按钮的哪一边对齐。平时往上弹；drop 是下边放得下就往下弹。 */
export function usePopUp(open: boolean, onClose: () => void, { side = "right", drop = false }: { side?: "left" | "right"; drop?: boolean } = {}) {
  const btn = useRef<HTMLButtonElement>(null);
  const pop = useRef<HTMLDivElement>(null);
  const place = () => {
    const b = btn.current?.getBoundingClientRect(), el = pop.current;
    if (!b || !el) return;
    const vw = document.documentElement.clientWidth, w = popWidth();
    el.style.width = w + "px";
    el.style.left = Math.max(10, Math.min(side === "left" ? b.left : b.right - w, vw - w - 10)) + "px";
    const above = b.top - 20, below = window.innerHeight - b.bottom - 20;
    const down = drop && (below > 360 || below > above);
    el.style.top = down ? b.bottom + 8 + "px" : "";
    el.style.bottom = down ? "" : window.innerHeight - b.top + 8 + "px";
    el.style.maxHeight = Math.max(180, down ? below : above) + "px";
  };
  useLayoutEffect(() => { if (open) place(); });
  useEffect(() => {
    if (!open) return;
    // 按钮自己可能就在弹窗里；上面又盖了别的弹窗（例如就地批准）时，点它、按 Esc 都是给它的。
    const mine = btn.current?.closest(".overlay") ?? null;
    const down = (e: PointerEvent) => { const x = e.target as Element, over = x.closest?.(".overlay"); if (!btn.current?.contains(x) && !pop.current?.contains(x) && (!over || over === mine)) onClose(); };
    const key = (e: KeyboardEvent) => { if (e.key === "Escape" && [...document.querySelectorAll(".overlay")].at(-1) === (mine ?? undefined)) { e.stopPropagation(); onClose(); btn.current?.focus(); } };
    const move = () => requestAnimationFrame(place);
    window.addEventListener("pointerdown", down);
    window.addEventListener("keydown", key, true);
    window.addEventListener("resize", move);
    window.addEventListener("scroll", move, true);
    window.visualViewport?.addEventListener("resize", move);
    return () => {
      window.removeEventListener("pointerdown", down); window.removeEventListener("keydown", key, true);
      window.removeEventListener("resize", move); window.removeEventListener("scroll", move, true); window.visualViewport?.removeEventListener("resize", move);
    };
  }, [open]); // eslint-disable-line react-hooks/exhaustive-deps
  return { btn, pop };
}
