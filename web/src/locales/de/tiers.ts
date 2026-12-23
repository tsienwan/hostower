// de 词典：主机的档位和 L3 的批准（设置页、审批页）。
const dict: Record<string, string> = {
  "只有所有者能改这个开关。": "Nur der Eigentümer kann diesen Schalter ändern.",
  "增强采集程序": "Erweiterter Collector",
  "增强采集自动更新":
    "Collector-Auto-Update",
  "{by} 于 {at} 打开":
    "Eingeschaltet von {by} am {at}",
  "已打开增强采集自动更新":
    "Collector-Auto-Update eingeschaltet",
  "已关闭增强采集自动更新":
    "Collector-Auto-Update ausgeschaltet",
  "面板更新以后，把主机上旧版的增强采集程序直接换成面板自带的版本，不用再批准。只放行这一种请求：命令固定、程序是面板自己带着的那一份（内核会核对摘要）、只更新原本就装着的主机。关着时照样发起更新请求，等你批准。在审计里记为“增强采集自动更新”。":
    "Nach einem Panel-Update wird der alte erweiterte Collector auf Ihren Hosts ohne Genehmigung durch die mitgelieferte Version des Panels ersetzt. Nur diese eine Art von Anfrage wird durchgelassen: fester Befehl, das vom Panel mitgebrachte Programm (der Kernel prüft den Hash), nur auf Hosts, auf denen er bereits installiert ist. Ausgeschaltet werden Update-Anfragen weiterhin gestellt und warten auf Ihre Genehmigung. Im Audit als „Collector-Auto-Update“ vermerkt.",
  "主机的档位":
    "Freigabemodi der Hosts",
  "默认档位":
    "Standardmodus",
  "档位":
    "Modus",
  "来源@@档位":
    "Herkunft",
  "跟随默认":
    "Standard folgen",
  "跟随默认（固定审批）":
    "Standard folgen (immer Freigabe)",
  "跟随默认（{tier}）":
    "Standard folgen ({tier})",
  "主机 {name}":
    "Host {name}",
  "审批@@档位":
    "Freigabe",
  "自动@@档位":
    "Automatisch",
  "完全放开":
    "Vollzugriff",
  "AI 提交的变更都等人批":
    "Von der KI eingereichte Änderungen warten alle auf einen Menschen",
  "AI 提交的 L1 直接执行，L2 仍等人批":
    "Von der KI eingereichtes L1 läuft direkt; L2 wartet weiter auf einen Menschen",
  "AI 提交的 L1、L2 都直接执行":
    "Von der KI eingereichtes L1 und L2 laufen beide direkt",
  "面板所在的主机：没单独设过时固定按审批":
    "Der Host, auf dem das Panel läuft: immer Freigabe, solange nicht einzeln eingestellt",
  "{by} 于 {at} 设定":
    "eingestellt von {by} am {at}",
  "档位已更新":
    "Modus aktualisiert",
  "只有所有者能改档位。":
    "Nur der Eigentümer kann Modi ändern.",
  "让 AI 助手（MCP 入口）提交的请求少等人批。只作用于 AI 发起的请求：L3、人发起的请求、终端都不受影响；一次请求涉及的每台主机都允许才直接执行。按档位执行的请求在审计里记为“策略批准”。":
    "Lässt von KI-Assistenten (über den MCP-Zugang) eingereichte Anfragen seltener auf einen Menschen warten. Gilt nur für Anfragen der KI: L3, Anfragen von Menschen und Terminals sind nicht betroffen, und eine Anfrage läuft nur dann direkt, wenn jeder betroffene Host es erlaubt. So ausgeführte Anfragen werden im Audit-Log als „Freigabe per Richtlinie“ vermerkt.",
  "没单独设过的主机跟随它（现在 {n} 台）。{hint}":
    "Nicht einzeln eingestellte Hosts folgen ihm (derzeit {n}). {hint}",
  "把{what}设成“完全放开”？AI 提交的 L1、L2 会不经人看就执行；被网页、日志里的恶意文字带偏时，它能做的事等于那台主机登录账号能做的一切（L3 除外）。只给试验机、能随时重建的机器这样设。":
    "{what} auf „Vollzugriff“ setzen? Von der KI eingereichtes L1 und L2 laufen dann, ohne dass jemand draufschaut; wird sie von bösartigem Text in einer Webseite oder einem Log in die Irre geführt, kann sie alles tun, was das Anmeldekonto dieses Hosts kann (außer L3). Nur für Testmaschinen und jederzeit neu aufsetzbare Maschinen verwenden.",
  "按主机的档位（策略批准）":
    "Nach Modus des Hosts (Freigabe per Richtlinie)",
  "{name} 请求在 {n} 台主机上执行最危险的操作（L3），只有所有者能批准":
    "{name} möchte auf {n} Hosts die gefährlichste Art von Vorgang (L3) ausführen; nur der Eigentümer kann das freigeben",
  "提交给所有者审批":
    "Dem Eigentümer zur Freigabe vorlegen",
  "批准任何请求（L1、L2 回网页批准，主机的档位允许时直接执行；L3 只有所有者能批）":
    "Anfragen freigeben (L1 und L2 werden auf der Webseite freigegeben oder laufen direkt, wenn der Modus des Hosts es erlaubt; L3 kann nur der Eigentümer freigeben)",
  "最危险":
    "Am gefährlichsten",
  "只有所有者能在网页上当场验证后批准":
    "Nur der Eigentümer kann freigeben, nach Bestätigung auf der Webseite",
  "最危险的操作。只有所有者能在网页上当场验证身份、手动输入确认后批准；任何档位都不会让它自动执行。":
    "Die gefährlichste Art von Vorgang. Nur der Eigentümer kann sie freigeben, nachdem er sich auf der Webseite vor Ort ausgewiesen und die Bestätigung eingetippt hat; kein Modus führt sie automatisch aus.",
};

export default dict;
