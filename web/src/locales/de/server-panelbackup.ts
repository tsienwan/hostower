// Deutsches Wörterbuch: automatische Sicherung des Panels (internal/gateway/panelbackup.go, internal/panelbackup, internal/backup).
const dict: Record<string, string> = {
  "时间要写成 HH:MM": "Die Uhrzeit muss HH:MM sein",
  "不认识这个时区": "Unbekannte Zeitzone",
  "备份做好了，但删除多出来的旧备份失败：{a}": "Sicherung erstellt, aber überzählige alte ließen sich nicht löschen: {a}",
  "面板备份失败：{a}": "Sicherung des Panels fehlgeschlagen: {a}",
  "面板在备份途中停掉了，没有做完": "Das Panel wurde während der Sicherung beendet; sie ist unvollständig",
  "读不到备份的口令：{a}": "Die Passphrase für die Sicherung ist nicht lesbar: {a}",
  "磁盘空间不够：备份要留出 {a} MB，只剩 {b} MB": "Zu wenig Speicherplatz: Die Sicherung braucht {a} MB frei, übrig sind {b} MB",
  "备份面板的数据": "Daten des Panels sichern",
  "写审计失败，没有备份：{a}": "Audit konnte nicht geschrieben werden, keine Sicherung: {a}",
  "读不出已有的备份": "Vorhandene Sicherungen sind nicht lesbar",
  "关闭面板自动备份，删除存着的口令": "Automatische Panel-Sicherung ausschalten und gespeicherte Passphrase löschen",
  "已经关闭，但存着的口令没有删掉": "Ausgeschaltet, aber die gespeicherte Passphrase wurde nicht gelöscht",
  "没有配置主密钥，存不了口令": "Kein Hauptschlüssel eingerichtet, die Passphrase lässt sich nicht speichern",
  "要先设一个口令": "Legen Sie zuerst eine Passphrase fest",
  "口令至少要 12 个字符": "Die Passphrase muss mindestens 12 Zeichen haben",
  "口令太长": "Die Passphrase ist zu lang",
  "面板自动备份：每天 {a}（{b}），留 {c} 份": "Automatische Panel-Sicherung: täglich um {a} ({b}), {c} behalten",
  "口令没有保存成功": "Die Passphrase wurde nicht gespeichert",
  "没有打开自动备份，或者正在备份": "Die automatische Sicherung ist aus oder läuft gerade",
  "取数据库快照失败：{a}": "Datenbank-Snapshot fehlgeschlagen: {a}",
  "写完重新读一遍时没有通过核对：{a}": "Die Prüfung beim erneuten Einlesen ist fehlgeschlagen: {a}",
  "写完重新读一遍时没有通过核对": "Die Prüfung beim erneuten Einlesen ist fehlgeschlagen",
  "在命令行备份面板的数据": "Daten des Panels per Kommandozeile gesichert",
  "在命令行从备份恢复面板的数据": "Daten des Panels per Kommandozeile wiederhergestellt",
};

export default dict;
