// Deutsches Wörterbuch: Sicherung und Wiederherstellung von Apps (internal/apps/backup.go).
const dict: Record<string, string> = {
  "主机上的检查没有跑完": "Die Prüfung auf dem Host wurde nicht abgeschlossen",
  "保留的份数要在 1 到 60 之间": "Die Zahl der aufzubewahrenden Sicherungen muss zwischen 1 und 60 liegen",
  "只有容器应用能恢复": "Nur Container-Apps können wiederhergestellt werden",
  "备份的名字不合法": "Ungültiger Name der Sicherung",
  "没有选中要备份的数据": "Keine Daten zum Sichern ausgewählt",
  "要备份的数据不合法：{a}": "Ungültiger Dateneintrag: {a}",
  "这份备份里没有当时的版本信息，只能恢复数据": "Diese Sicherung enthält keine Versionsangabe; nur die Daten lassen sich wiederherstellen",
  "主机上没有这一项数据：{a}": "Diese Daten gibt es auf dem Host nicht: {a}",
  "主机上没有这份备份：{a}": "Diese Sicherung gibt es auf dem Host nicht: {a}",
  "这份备份旁边的说明文件读不出来，没法自动恢复": "Die Beschreibungsdatei zu dieser Sicherung ist nicht lesbar; automatische Wiederherstellung nicht möglich",
  "停止应用": "App anhalten",
  "把现在的数据另存一份": "Aktuelle Daten sichern",
  "换回当时的版本和设置": "Damalige Version und Einstellungen zurückholen",
  "换回备份里的数据": "Daten aus der Sicherung zurückholen",
  "启动应用": "App starten",
  "备份 {a} 上应用 {b} 的数据": "Daten der App {b} auf {a} sichern",
  "删除 {a} 上应用 {b} 的备份 {c}": "Sicherung {c} der App {b} auf {a} löschen",
  "把 {a} 上应用 {b} 的数据恢复到备份 {c}": "Daten der App {b} auf {a} auf Sicherung {c} zurücksetzen",
  "命令的超时不能超过 {a}": "Das Zeitlimit des Befehls darf {a} nicht überschreiten",
  "备份 {a} 的数据": "Daten von {a} sichern",
  "更新 {a}": "{a} aktualisieren",
  "更新应用实例 {a}，先备份数据": "App-Instanz {a} aktualisieren, vorher Daten sichern",
  "更新应用实例 {a}，先备份数据，成功后删除旧镜像": "App-Instanz {a} aktualisieren, vorher Daten sichern, danach alte Images löschen",
};

export default dict;
