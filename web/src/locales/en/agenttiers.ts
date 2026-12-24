// 英文词典：助手的档位（pages/AgentTiers.tsx）。
const dict: Record<string, string> = {
  "跟随主机": "Follow host",
  "助手的档位": "Assistant approval modes",
  "还没有 AI 助手。在“应用 → 已安装”里把助手连接到 Hostower，或者在“MCP 接入”里签发令牌，它就会出现在这里。": "No AI assistants yet. Connect an assistant to Hostower under Apps → Installed, or issue a token under MCP access, and it appears here.",
  "默认@@助手": "Default",
  "给某个助手单独放宽或收紧，比如让 Claude Code 都要审批、巡检助手自动。没单独设的（灰色）先按它的默认，没设默认就跟随主机的档位；助手的默认管不到面板所在的主机。": "Loosen or tighten a single assistant, for example Ask for Claude Code and Auto for a monitoring assistant. Anything not set separately (gray) uses the assistant's default, or the host's mode if it has no default; an assistant's default does not apply to the panel's own host.",
  "跟随主机（{tier}）": "Follow host ({tier})",
  "{agent} 在 {host} 上的档位": "{agent}'s mode on {host}",
  "{agent} 的默认档位": "{agent}'s default mode",
  "不给它在这台主机上单独设": "Nothing set separately for this host",
  "不设默认，每台主机上按那台主机的档位": "No default: each host's own mode applies",
  "其他 {n} 台": "{n} more",
  "给 {agent} 在另一台主机上单独设": "Set {agent} separately on another host",
  "{what}改成了“{tier}”": "{what} is now “{tier}”",
  "{n} 台完全放开": "{n} at Full access",
};
export default dict;
