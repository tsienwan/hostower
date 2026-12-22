// 德文词典：服务端关于告警线、免打扰、维护、站点检查、登录的提示。
const dict: Record<string, string> = {
  "默认的告警线三项都要填": "Für die Standard-Warnschwellen sind alle drei Werte nötig",
  "默认的告警线不能关掉；不想收到这类通知，在通知渠道里不勾选它": "Die Standard-Warnschwellen lassen sich nicht abschalten. Wer diese Benachrichtigungen nicht möchte, wählt sie im Kanal ab",
  "告警线要在 {a}% 到 {b}% 之间": "Die Warnschwelle muss zwischen {a} % und {b} % liegen",
  "持续时间要在 1 分钟到 24 小时之间": "Die Dauer muss zwischen 1 Minute und 24 Stunden liegen",
  "修改默认的告警线": "Standard-Warnschwellen geändert",
  "修改这台主机的告警线": "Warnschwellen dieses Hosts geändert",
  "这台主机的告警线改回跟随默认": "Dieser Host übernimmt wieder die Standard-Warnschwellen",
  "免打扰的开始和结束时间不对，应该形如 23:00": "Beginn oder Ende der Ruhezeit ist ungültig; erwartet wird z. B. 23:00",
  "免打扰的开始和结束时间不能一样": "Beginn und Ende der Ruhezeit dürfen nicht gleich sein",
  "你的角色不能设置维护": "Ihre Rolle darf die Wartung nicht einstellen",
  "维护的结束时间要在现在之后": "Die Wartung muss in der Zukunft enden",
  "维护时间最长 30 天": "Eine Wartung dauert höchstens 30 Tage",
  "提前结束维护": "Wartung vorzeitig beendet",
  "主机进入维护，期间不发它的离线、资源、应用、证书、站点通知": "Host in Wartung; seine Offline-, Ressourcen-, App-, Zertifikats- und Site-Meldungen ruhen",
  "经面板重启": "Neustart über das Panel",
  "关掉的网站检查": "Websites mit abgeschalteter Prüfung",
  "你的角色不能改网站检查": "Ihre Rolle darf die Website-Prüfung nicht ändern",
  "这台主机上没有这个站点": "Diese Website gibt es auf dem Host nicht",
  "不再检查这个网站能不能打开": "Diese Website wird nicht mehr geprüft",
  "恢复检查这个网站能不能打开": "Diese Website wird wieder geprüft",
  "登录来源": "Anmeldequellen",
  "登录来源检查的时间": "Zeitpunkt der Prüfung der Anmeldequellen",
};

export default dict;
