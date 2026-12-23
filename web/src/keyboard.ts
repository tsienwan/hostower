// 屏幕键盘弹出时，页面本身不会变矮，正在敲的那一行会躲在键盘后面：跟着看得见的高度收缩，并收起底栏（样式在 .kb-open）。
import { useEffect } from "react";

/** on 为真时跟着屏幕键盘收缩。只在触屏上有意义。 */
export function useKeyboardFit(on: boolean) {
  useEffect(() => {
    const vv = window.visualViewport;
    if (!on || !vv) return;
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
  }, [on]);
}
