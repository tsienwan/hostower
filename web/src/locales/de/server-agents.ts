// 服务端文案的德文词典：Agent 任务的校验错误、请求说明和判级理由。键是服务端发出的中文原文；带 {a} 的是模板。
const dict: Record<string, string> = {
  "不认识的 AI 编程助手": "Unbekannter KI-Coding-Assistent",
  "任务不能为空，最长 {a} 个字": "Die Aufgabe darf nicht leer und höchstens {a} Zeichen lang sein",
  "Agent 任务（{a}）：{b}": "Agent-Aufgabe ({a}): {b}",
  "Agent 任务（{a}）：{b}（{c} 台主机）": "Agent-Aufgabe ({a}): {b} ({c} Host(s))",
  "汇总 {a} 的结果（{b}）": "Ergebnisse von {a} zusammenfassen ({b})",
  "运行 AI 编程助手：它会按自己的权限设置读写文件、访问网络": "Führt einen KI-Coding-Assistenten aus: Er liest und schreibt Dateien und greift aufs Netzwerk zu, gemäß seinen eigenen Berechtigungseinstellungen",
  "让 AI 编程助手跳过权限确认或沙箱，等于让它在主机上随意执行命令": "Einen KI-Coding-Assistenten Berechtigungsabfragen oder die Sandbox überspringen zu lassen heißt, ihn beliebige Befehle auf dem Host ausführen zu lassen",
  "AI 编程助手的参数看不全，无法确认有没有跳过权限确认": "Die Argumente des KI-Coding-Assistenten sind nicht vollständig einsehbar; ob Berechtigungsabfragen übersprungen werden, lässt sich nicht bestätigen",
  "写审计失败，没有暂存": "Audit-Eintrag konnte nicht geschrieben werden; die Datei wurde nicht zwischengespeichert",
  "写审计失败，没有取消：{a}": "Audit-Eintrag konnte nicht geschrieben werden; nicht abgebrochen: {a}",
  "交给主 Agent（{a}）：{b}": "An den Haupt-Agent ({a}): {b}",
  "容器实例名不对": "Ungültiger Name der Container-Instanz",
  "{a} 没有容器版": "{a} hat keine Container-Edition",
  "会话不存在": "Diesen Chat gibt es nicht",
  "至少选一个助手，最多 {a} 个": "Wähle mindestens einen und höchstens {a} Assistenten",
  "交给主 Agent 时只能选它一个": "Für den Haupt-Agent darf nur er ausgewählt sein",
  "同一个助手选了两次": "Derselbe Assistent ist doppelt ausgewählt",
  "这个会话太长了，请新开一个": "Dieser Chat ist zu lang geworden; bitte einen neuen beginnen",
  "上一条还没回复完，等它结束再发": "Die letzte Nachricht wird noch beantwortet; bitte warten",
  "没有可以汇总的回复": "Es gibt keine Antworten zum Zusammenfassen",
  "{a} 是只读的助手，不能放开改文件": "{a} ist ein Nur-Lese-Assistent und darf keine Dateien ändern",
  "汇总各个助手的回复（{a}）": "Antworten der Assistenten zusammenfassen ({a})",
  "任务已经提交，但会话没存下来，到“活动”里看结果": "Die Aufgabe wurde gesendet, aber der Chat konnte nicht gespeichert werden; das Ergebnis steht unter „Aktivität“",
  "删除和助手的会话：{a}": "Chat mit einem Assistenten gelöscht: {a}",
};

export default dict;
