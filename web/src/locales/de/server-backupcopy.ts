// Deutsches Wörterbuch: App-Sicherung auf einen anderen Host kopieren (internal/apps/backupcopy.go, gateway/appbackupcopy.go).
const dict: Record<string, string> = {
  "目标主机：生成一次性密钥": "Zielhost: Einmalschlüssel erzeugen",
  "源主机：让这把密钥只能读取这份备份": "Quellhost: Schlüssel darf nur diese Sicherung lesen",
  "目标主机：试连源主机": "Zielhost: Verbindung zum Quellhost testen",
  "目标主机：直接拉取备份，核对大小和 SHA-256": "Zielhost: Sicherung direkt holen, Größe und SHA-256 prüfen",
  "源主机：收回密钥": "Quellhost: Schlüssel zurückziehen",
  "目标主机：收尾": "Zielhost: aufräumen",
  "把备份放进应用的备份里，核对大小和 SHA-256": "Sicherung zu denen der App legen, Größe und SHA-256 prüfen",
  "把 {a} 上应用 {b} 的备份 {c} 复制到 {d}": "Sicherung {c} der App {b} auf {a} nach {d} kopieren",
  "把应用 {a} 的备份 {b} 从 {c} 取回到 {d}": "Sicherung {b} der App {a} von {c} nach {d} zurückholen",
  "删除 {a} 上从 {b} 复制来的备份 {c}": "Von {b} kopierte Sicherung {c} auf {a} löschen",
  "目标主机和这份备份所在的主机不能是同一台": "Der Zielhost darf nicht der Host sein, auf dem die Sicherung liegt",
  "源主机上的检查没有跑完": "Die Prüfung auf dem Quellhost wurde nicht abgeschlossen",
  "目标主机上的检查没有跑完": "Die Prüfung auf dem Zielhost wurde nicht abgeschlossen",
  "主机上没有这份备份，或者它不完整": "Der Host hat diese Sicherung nicht, oder sie ist unvollständig",
  "这份备份是另一个应用的：{a}": "Diese Sicherung gehört zu einer anderen App: {a}",
  "现在不能复制：检查没有通过，请重新检查": "Kopieren nicht möglich: Prüfung nicht bestanden, bitte erneut prüfen",
  "源主机上的账号名不合法": "Ungültiger Kontoname auf dem Quellhost",
  "没有读到源主机的 SSH 主机公钥（ed25519），没法确认连上的是不是它": "Der öffentliche SSH-Hostschlüssel (ed25519) des Quellhosts war nicht lesbar, seine Identität lässt sich nicht prüfen",
  "主机的名字不合法": "Ungültiger Hostname",
};

export default dict;
