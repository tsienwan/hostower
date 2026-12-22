// Deutsches Wörterbuch: Push auf Handy und Browser (internal/notify/webpush.go) und Browserfehler beim Einschalten (push.ts).
const dict: Record<string, string> = {
  "没有允许通知，推送没有打开。": "Benachrichtigungen wurden nicht erlaubt, Push bleibt aus.",
  "浏览器连不上它的推送服务。检查这台设备能不能访问（Chrome 用的是谷歌的服务），或者换个浏览器。": "Der Browser erreicht seinen Push-Dienst nicht. Prüfen, ob dieses Gerät ihn erreichen kann (Chrome nutzt den von Google), oder einen anderen Browser verwenden.",
  "不认识这个浏览器的推送服务": "Unbekannter Push-Dienst dieses Browsers",
  "浏览器给的推送密钥不对": "Die Push-Schlüssel des Browsers sind ungültig",
  "推送用的签名密钥已损坏": "Der Signaturschlüssel für Push ist beschädigt",
  "这台设备的推送已经失效（关了通知权限或清了网站数据）：在那台设备上重新添加一次，或者删掉这个渠道": "Push an dieses Gerät funktioniert nicht mehr (Berechtigung entzogen oder Websitedaten gelöscht): auf dem Gerät erneut hinzufügen oder diesen Kanal löschen",
};

export default dict;
