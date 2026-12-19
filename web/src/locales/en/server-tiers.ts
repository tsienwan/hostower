// en 词典：主机档位的服务端文字（错误、审计说明）。
const dict: Record<string, string> = {
  "主机 {a} 已删除，清除它的档位（{b!}）":
    "Host {a} was deleted; its approval mode ({b!}) was cleared",
  "档位只有所有者能在网页上修改":
    "Only the owner can change modes, on the web page",
  "档位只能是审批、自动、完全放开之一":
    "The mode must be one of Ask, Auto and Full access",
  "默认档位：{a!} → {b!}":
    "Default mode: {a!} → {b!}",
  "主机 {a} 的档位：{b!} → {c!}":
    "Mode of host {a}: {b!} → {c!}",
  "审批":
    "Ask",
  "自动":
    "Auto",
  "完全放开":
    "Full access",
  "跟随默认":
    "Follow default",
  "策略批准":
    "Policy approval",
  "按主机的档位放行":
    "Approved by host mode",
  "主机 {a} 已删除，清除助手在它上面的档位":
    "Host {a} was deleted; assistant modes set on it were cleared",
  "助手 {a} 的令牌已吊销，清除它的档位":
    "The token of assistant {a} was revoked; its modes were cleared",
  "助手的档位：{a}":
    "Assistant modes: {a}",
  "批量修改助手的档位：{a} 项":
    "Changed assistant modes in bulk: {a} items",
  "一次最多改 1000 项，至少一项":
    "Change between 1 and 1000 items at a time",
  "助手名称不对：{a}":
    "Invalid assistant name: {a}",
  "同一项改了两次：{a}":
    "The same item was changed twice: {a}",
  "没有名为 {a} 的 MCP 令牌":
    "There is no MCP token named {a}",
};

export default dict;
