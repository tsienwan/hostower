// 德文词典：告警线、免打扰时段、维护中、站点检查、登录提醒（pages/AlertLines.tsx、pages/Notify.tsx、Maintenance.tsx 等）。
const dict: Record<string, string> = {
  "告警线": "Warnschwellen",
  "使用率超过多少、持续多久才通知": "Ab welcher Auslastung und nach welcher Dauer benachrichtigt wird",
  "默认@@告警线": "Standard",
  "单独设一台主机": "Einzelnen Host einstellen",
  "磁盘看用得最满的那个挂载点。降到告警线以下一段（磁盘 5%，内存和 CPU 10%）并保持 5 分钟才算恢复，恢复了再通知一次。": "Bei Datenträgern zählt der vollste Einhängepunkt. Die Auslastung muss etwas unter die Schwelle fallen (5 % bei Datenträgern, 10 % bei Speicher und CPU) und 5 Minuten dort bleiben, damit sie als normal gilt; dann werden Sie noch einmal benachrichtigt.",
  "不通知": "Nicht benachrichtigen",
  "告警线已保存": "Warnschwellen gespeichert",
  "默认的告警线": "Standard-Warnschwellen",
  "{host} 的告警线": "Warnschwellen für {host}",
  "跟随默认（{line}）": "Standard übernehmen ({line})",
  "单独设": "Eigene Einstellung",
  "超过": "Über",
  "{kind}的告警线（百分比）": "Warnschwelle {kind} (Prozent)",
  "持续@@告警线": "für",
  "填 {min} 到 {max} 之间的整数": "Ganze Zahl von {min} bis {max} eingeben",
  "降到 {n}% 以下 5 分钟算恢复": "Normal nach 5 Minuten unter {n} %",
};

export default dict;
