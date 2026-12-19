// 英文词典：助手的档位（pages/AgentTiers.tsx）。
const dict: Record<string, string> = {
  "把选中的 {n} 项设成“完全放开”？这些助手提交的 L1、L2 会不经人看就执行；被网页、日志里的恶意文字带偏时，它能做的事等于那台主机登录账号能做的一切（L3 除外）。只给试验机、能随时重建的机器这样设。": "Set the {n} selected items to Full access? L1 and L2 requests from these assistants will run without anyone looking; if text on a web page or in a log misleads them, they can do anything the host's login account can do (except L3). Only do this for test machines you can rebuild at any time.",
  "已更新 {n} 项": "Updated {n} items",
  "这个助手的默认：{tier}": "This assistant's default: {tier}",
  "没设：跟随每台主机的档位": "Not set: follows each host's mode",
  "单独设在这台主机上": "Set for this host only",
  "跟随这个助手的默认": "Follows this assistant's default",
  "跟随主机的档位": "Follows the host's mode",
  "跟随主机": "Follow host",
  "跟随": "follows",
  "助手的档位": "Assistant approval modes",
  "同一台主机上，不同的 AI 助手可以有不同的档位，比如 Claude Code 要审批、巡检助手自动。每个助手按“它在这台主机上的设定 → 它的默认 → 主机的档位”取第一个设过的；面板所在的主机不受助手默认的影响。点格子（或行首、列头的勾选框）选中几项，再点下面的“设为…”一起改。": "On the same host, different AI assistants can have different approval modes, for example Ask for Claude Code and Auto for a monitoring assistant. Each assistant uses the first one that is set: its setting for that host → its default → the host's mode. The panel's own host is not affected by assistant defaults. Click cells (or the checkboxes at the start of a row or top of a column) to select several, then use \"Set to…\" below to change them together.",
  "还没有 AI 助手。在“应用 → 已安装”里把助手连接到 Hostower，或者在“MCP 接入”里签发令牌，它就会出现在这里。": "No AI assistants yet. Connect an assistant to Hostower under Apps → Installed, or issue a token under MCP access, and it appears here.",
  "助手": "Assistant",
  "选中这一列": "Select this column",
  "默认@@助手": "Default",
  "选中这一行": "Select this row",
  "已选 {n} 项，设为": "{n} selected, set to",
};
export default dict;
