// de 词典：主机档位的服务端文字（错误、审计说明）。
const dict: Record<string, string> = {
  "主机 {a} 已删除，清除它的档位（{b!}）":
    "Host {a} wurde gelöscht; sein Freigabemodus ({b!}) wurde entfernt",
  "档位只有所有者能在网页上修改":
    "Nur der Eigentümer kann Modi ändern, und nur auf der Webseite",
  "档位只能是审批、自动、完全放开之一":
    "Der Modus muss Freigabe, Automatisch oder Vollzugriff sein",
  "默认档位：{a!} → {b!}":
    "Standardmodus: {a!} → {b!}",
  "主机 {a} 的档位：{b!} → {c!}":
    "Modus von Host {a}: {b!} → {c!}",
  "审批":
    "Freigabe",
  "自动":
    "Automatisch",
  "完全放开":
    "Vollzugriff",
  "跟随默认":
    "Standard folgen",
  "策略批准":
    "Freigabe per Richtlinie",
  "按主机的档位放行":
    "Freigegeben nach Modus des Hosts",
  "主机 {a} 已删除，清除助手在它上面的档位":
    "Host {a} wurde gelöscht; die darauf gesetzten Assistenten-Modi wurden entfernt",
  "助手 {a} 的令牌已吊销，清除它的档位":
    "Das Token des Assistenten {a} wurde widerrufen; seine Modi wurden entfernt",
  "助手的档位：{a}":
    "Modi der Assistenten: {a}",
  "批量修改助手的档位：{a} 项":
    "Modi der Assistenten gesammelt geändert: {a} Einträge",
  "一次最多改 1000 项，至少一项":
    "Zwischen 1 und 1000 Einträge auf einmal ändern",
  "助手名称不对：{a}":
    "Ungültiger Assistentenname: {a}",
  "同一项改了两次：{a}":
    "Derselbe Eintrag wurde zweimal geändert: {a}",
  "没有名为 {a} 的 MCP 令牌":
    "Es gibt kein MCP-Token namens {a}",
};

export default dict;
