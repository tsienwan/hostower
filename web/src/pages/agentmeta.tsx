// 各种 AI 编程助手的元数据和头像，助手页和助手团队共用。
import { createContext, useContext } from "react";

export type AgentID = "claude" | "codex" | "agy" | "dsh" | "openclaw" | "hermes";
// unconfined：没有只读模式的助手（文件工具读写不分、限制不到工作目录里），派给它的任务固定按高危审批。
// docker：同一个助手的容器版应用。它在容器里常驻、碰不到主机上的文件；派给它的任务用 docker exec 在容器里运行。
export const agents: { id: AgentID; title: string; app?: string; docker?: string; letter: string; color: string; summary: boolean; task: boolean; unconfined?: boolean }[] = [
  { id: "claude", title: "Claude Code", app: "claude-code", letter: "C", color: "#D97757", summary: true, task: true },
  { id: "codex", title: "Codex CLI", app: "codex", letter: "X", color: "#10A37F", summary: false, task: true },
  { id: "agy", title: "Antigravity CLI", app: "antigravity-cli", letter: "A", color: "#4E87F6", summary: false, task: true },
  { id: "openclaw", title: "OpenClaw", app: "openclaw", docker: "openclaw-docker", letter: "O", color: "#E5484D", summary: false, task: true },
  { id: "hermes", title: "Hermes Agent", app: "hermes-agent", docker: "hermes-docker", letter: "H", color: "#8E6FD8", summary: false, task: true, unconfined: true },
  { id: "dsh", title: "DeepSeek Harness", app: "deepseek-harness", letter: "D", color: "#5786FE", summary: false, task: false },
];
/** 应用名 → 目录里的官方图标（data: 地址）。目录还没取到时是空的，头像先显示字母。 */
export const Logos = createContext<Record<string, string>>({});

/** 助手的头像：白底上放官方图标；目录里没有图标的退回彩色底加字母。px 直接给边长（像素）。 */
export function AgentFace({ id, size, px }: { id: AgentID; size?: "sm" | "xs"; px?: number }) {
  const logos = useContext(Logos);
  const a = agents.find((g) => g.id === id)!;
  const cls = "agent-face" + (size ? " " + size : "");
  const logo = a.app ? logos[a.app] : undefined;
  const box = px ? { width: px, height: px, margin: 0, fontSize: px * 0.46 } : undefined;
  if (logo) return <span className={cls + " logo"} style={box} aria-hidden="true"><img src={logo} alt="" /></span>;
  return <span className={cls} style={{ background: a.color, ...box }} aria-hidden="true">{a.letter}</span>;
}

