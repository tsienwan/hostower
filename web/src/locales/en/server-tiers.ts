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
};

export default dict;
