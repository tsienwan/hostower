// 德文词典：助手的档位（pages/AgentTiers.tsx）。
const dict: Record<string, string> = {
  "把选中的 {n} 项设成“完全放开”？这些助手提交的 L1、L2 会不经人看就执行；被网页、日志里的恶意文字带偏时，它能做的事等于那台主机登录账号能做的一切（L3 除外）。只给试验机、能随时重建的机器这样设。": "Die {n} ausgewählten Einträge auf Vollzugriff setzen? L1- und L2-Anfragen dieser Assistenten laufen dann, ohne dass jemand sie ansieht; lassen sie sich von Text auf einer Webseite oder in einem Log in die Irre führen, können sie alles tun, was das Login-Konto des Hosts darf (außer L3). Nur für Testrechner verwenden, die sich jederzeit neu aufsetzen lassen.",
  "已更新 {n} 项": "{n} Einträge aktualisiert",
  "这个助手的默认：{tier}": "Standard dieses Assistenten: {tier}",
  "没设：跟随每台主机的档位": "Nicht gesetzt: folgt dem Modus jedes Hosts",
  "单独设在这台主机上": "Nur für diesen Host gesetzt",
  "跟随这个助手的默认": "Folgt dem Standard dieses Assistenten",
  "跟随主机的档位": "Folgt dem Modus des Hosts",
  "跟随主机": "Host folgen",
  "跟随": "folgt",
  "助手的档位": "Freigabemodi der Assistenten",
  "同一台主机上，不同的 AI 助手可以有不同的档位，比如 Claude Code 要审批、巡检助手自动。每个助手按“它在这台主机上的设定 → 它的默认 → 主机的档位”取第一个设过的；面板所在的主机不受助手默认的影响。点格子（或行首、列头的勾选框）选中几项，再点下面的“设为…”一起改。": "Auf demselben Host können verschiedene KI-Assistenten verschiedene Modi haben, zum Beispiel Freigabe für Claude Code und Automatisch für einen Überwachungsassistenten. Jeder Assistent nimmt den ersten gesetzten: seine Einstellung für diesen Host → sein Standard → der Modus des Hosts. Der Host des Panels ist von Assistenten-Standards nicht betroffen. Klicken Sie auf Zellen (oder auf die Kontrollkästchen am Zeilenanfang oder im Spaltenkopf), um mehrere auszuwählen, und ändern Sie sie unten mit „Setzen auf…“ gemeinsam.",
  "还没有 AI 助手。在“应用 → 已安装”里把助手连接到 Hostower，或者在“MCP 接入”里签发令牌，它就会出现在这里。": "Noch keine KI-Assistenten. Verbinden Sie unter Apps → Installiert einen Assistenten mit Hostower oder stellen Sie unter MCP-Zugang ein Token aus, dann erscheint er hier.",
  "助手": "Assistent",
  "选中这一列": "Diese Spalte auswählen",
  "默认@@助手": "Standard",
  "选中这一行": "Diese Zeile auswählen",
  "已选 {n} 项，设为": "{n} ausgewählt, setzen auf",
};
export default dict;
