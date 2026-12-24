// 各种 AI 编程助手的元数据和头像，助手页和助手团队共用。
import agyURL from "../assets/brands/antigravity.svg?url";
import claudeURL from "../assets/brands/claude.svg?url";
import codexURL from "../assets/brands/codex.png?url";
import dshURL from "../assets/brands/deepseek.svg?url";
import hermesURL from "../assets/brands/hermes.png?url";
import hermesDarkURL from "../assets/brands/hermes-dark.png?url";
import openclawURL from "../assets/brands/openclaw.svg?url";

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
// 官方标志，和 Aleph 里用的是同一份：不改形状、不改颜色，不带底色和框，随页面打包，打开就有。
// Hermes 官方本来就有深浅两张（深色的那张沿着头发有一圈白线）；Codex 的原图是白花，浅色主题下换成黑花。
// 名称和标志是各自所有者的商标，这里只用来标明是哪个助手，不表示所有者认可或赞助本项目。
const logos: Record<AgentID, string[]> = { claude: [claudeURL], codex: [codexURL], agy: [agyURL], openclaw: [openclawURL], hermes: [hermesURL, hermesDarkURL], dsh: [dshURL] };

/** 助手的头像。px 直接给边长（像素）；busy 是正在干活，标志轻轻地晃。 */
export function AgentFace({ id, size, px, busy }: { id: AgentID; size?: "sm" | "xs"; px?: number; busy?: boolean }) {
  return (
    <span className={"agent-face " + id + (size ? " " + size : "") + (busy ? " busy" : "")} style={px ? { width: px, height: px, margin: 0 } : undefined} aria-hidden="true">
      {logos[id].map((x) => <img key={x} src={x} alt="" draggable={false} />)}
    </span>
  );
}

