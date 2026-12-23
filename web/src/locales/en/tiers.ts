// en 词典：主机的档位和 L3 的批准（设置页、审批页）。
const dict: Record<string, string> = {
  "只有所有者能改这个开关。": "Only the owner can change this switch.",
  "增强采集程序": "Enhanced collector",
  "增强采集自动更新":
    "Collector auto-update",
  "{by} 于 {at} 打开":
    "Turned on by {by} at {at}",
  "已打开增强采集自动更新":
    "Collector auto-update turned on",
  "已关闭增强采集自动更新":
    "Collector auto-update turned off",
  "面板更新以后，把主机上旧版的增强采集程序直接换成面板自带的版本，不用再批准。只放行这一种请求：命令固定、程序是面板自己带着的那一份（内核会核对摘要）、只更新原本就装着的主机。关着时照样发起更新请求，等你批准。在审计里记为“增强采集自动更新”。":
    "After a panel update, replace the old enhanced collector on your hosts with the panel's own version without asking for approval. Only this one kind of request is let through: a fixed command, the program the panel ships with (the kernel checks its digest), and only on hosts that already have it. When off, update requests are still submitted and wait for your approval. Recorded in the audit log as \"Collector auto-update\".",
  "主机的档位":
    "Host approval modes",
  "默认档位":
    "Default mode",
  "档位":
    "Mode",
  "来源@@档位":
    "Source",
  "跟随默认":
    "Follow default",
  "跟随默认（固定审批）":
    "Follow default (always Ask)",
  "跟随默认（{tier}）":
    "Follow default ({tier})",
  "主机 {name}":
    "host {name}",
  "审批@@档位":
    "Ask",
  "自动@@档位":
    "Auto",
  "完全放开":
    "Full access",
  "AI 提交的变更都等人批":
    "Changes submitted by AI all wait for a person",
  "AI 提交的 L1 直接执行，L2 仍等人批":
    "L1 submitted by AI runs directly; L2 still waits for a person",
  "AI 提交的 L1、L2 都直接执行":
    "L1 and L2 submitted by AI both run directly",
  "面板所在的主机：没单独设过时固定按审批":
    "The host the panel runs on: always Ask unless set individually",
  "{by} 于 {at} 设定":
    "set by {by} at {at}",
  "档位已更新":
    "Mode updated",
  "只有所有者能改档位。":
    "Only the owner can change modes.",
  "让 AI 助手（MCP 入口）提交的请求少等人批。只作用于 AI 发起的请求：L3、人发起的请求、终端都不受影响；一次请求涉及的每台主机都允许才直接执行。按档位执行的请求在审计里记为“策略批准”。":
    "Lets requests submitted by AI assistants (the MCP entry) wait less for a person. It only affects requests made by AI: L3, requests made by people and terminals are not affected, and a request runs directly only if every host it touches allows it. Requests run this way are recorded in the audit log as “policy approval”.",
  "没单独设过的主机跟随它（现在 {n} 台）。{hint}":
    "Hosts not set individually follow it ({n} now). {hint}",
  "把{what}设成“完全放开”？AI 提交的 L1、L2 会不经人看就执行；被网页、日志里的恶意文字带偏时，它能做的事等于那台主机登录账号能做的一切（L3 除外）。只给试验机、能随时重建的机器这样设。":
    "Set {what} to “Full access”? L1 and L2 submitted by AI will run without anyone looking; if malicious text in a web page or log leads it astray, it can do anything that host's login account can do (except L3). Only use this for test machines and machines you can rebuild at any time.",
  "按主机的档位（策略批准）":
    "By host mode (policy approval)",
  "{name} 请求在 {n} 台主机上执行最危险的操作（L3），只有所有者能批准":
    "{name} asks to run the most dangerous kind of operation (L3) on {n} hosts; only the owner can approve it",
  "提交给所有者审批":
    "Submit for the owner's approval",
  "批准任何请求（L1、L2 回网页批准，主机的档位允许时直接执行；L3 只有所有者能批）":
    "Approve any request (L1 and L2 are approved on the web page, or run directly when the host's mode allows; only the owner can approve L3)",
  "最危险":
    "Most dangerous",
  "只有所有者能在网页上当场验证后批准":
    "Only the owner can approve, after verifying on the web page",
  "最危险的操作。只有所有者能在网页上当场验证身份、手动输入确认后批准；任何档位都不会让它自动执行。":
    "The most dangerous kind of operation. Only the owner can approve it, after verifying their identity on the web page and typing the confirmation; no mode ever runs it automatically.",
};

export default dict;
