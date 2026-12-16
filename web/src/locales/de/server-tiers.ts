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
};

export default dict;
