// 德文词典：助手的档位（pages/AgentTiers.tsx）。
const dict: Record<string, string> = {
  "跟随主机": "Host folgen",
  "助手的档位": "Freigabemodi der Assistenten",
  "还没有 AI 助手。在“应用 → 已安装”里把助手连接到 Hostower，或者在“MCP 接入”里签发令牌，它就会出现在这里。": "Noch keine KI-Assistenten. Verbinden Sie unter Apps → Installiert einen Assistenten mit Hostower oder stellen Sie unter MCP-Zugang ein Token aus, dann erscheint er hier.",
  "默认@@助手": "Standard",
  "给某个助手单独放宽或收紧，比如让 Claude Code 都要审批、巡检助手自动。没单独设的（灰色）先按它的默认，没设默认就跟随主机的档位；助手的默认管不到面板所在的主机。": "Einzelne Assistenten lockerer oder strenger einstellen, zum Beispiel Freigabe für Claude Code und Automatik für den Überwachungsassistenten. Was nicht eigens gesetzt ist (grau), folgt dem Standard des Assistenten oder, wenn keiner gesetzt ist, dem Modus des Hosts; der Standard eines Assistenten gilt nicht für den Host des Panels.",
  "跟随主机（{tier}）": "Host folgen ({tier})",
  "{agent} 在 {host} 上的档位": "Modus von {agent} auf {host}",
  "{agent} 的默认档位": "Standardmodus von {agent}",
  "不给它在这台主机上单独设": "Für diesen Host nichts eigens setzen",
  "不设默认，每台主机上按那台主机的档位": "Kein Standard: Es gilt der Modus des jeweiligen Hosts",
  "其他 {n} 台": "{n} weitere",
  "给 {agent} 在另一台主机上单独设": "{agent} auf einem weiteren Host eigens einstellen",
  "{what}改成了“{tier}”": "{what} ist jetzt „{tier}“",
  "{n} 台完全放开": "{n} mit Vollzugriff",
};
export default dict;
