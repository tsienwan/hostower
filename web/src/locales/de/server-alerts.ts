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
};

export default dict;
