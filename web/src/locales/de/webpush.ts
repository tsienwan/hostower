// Deutsches Wörterbuch: Push auf Handy und Browser (push.ts, pages/Notify.tsx).
const dict: Record<string, string> = {
  "手机和浏览器推送": "Push auf Handy und Browser",
  "这台设备": "Dieses Gerät",
  "打开推送": "Push einschalten",
  "推送已打开，这台设备上应该会弹出一条测试通知": "Push ist an. Auf diesem Gerät sollte eine Testbenachrichtigung erscheinen",
  "通知直接弹在这台手机或电脑上，不用装别的软件；内容在面板上加密，推送服务看不到。要在几台设备上收，就在每台设备上各添加一次。": "Benachrichtigungen erscheinen direkt auf diesem Handy oder Rechner, ganz ohne weitere App. Der Inhalt wird auf dem Panel verschlüsselt, der Push-Dienst kann ihn nicht lesen. Für mehrere Geräte jedes einmal auf dem Gerät selbst hinzufügen.",
  "推送只能在 HTTPS 地址上用。": "Push funktioniert nur über eine HTTPS-Adresse.",
  "iPhone 和 iPad 要先把 Hostower 加到主屏幕：在 Safari 里点“分享 → 添加到主屏幕”，再从主屏幕打开它，回到这里添加。需要 iOS 16.4 或更新的版本。": "Auf iPhone und iPad Hostower zuerst zum Home-Bildschirm hinzufügen: in Safari „Teilen → Zum Home-Bildschirm“ antippen, von dort öffnen und dann hier hinzufügen. Erfordert iOS 16.4 oder neuer.",
  "这个浏览器不支持推送，换 Chrome、Edge、Firefox 或 Safari 试试。": "Dieser Browser unterstützt kein Push. Chrome, Edge, Firefox oder Safari verwenden.",
  "浏览器里已经禁止了 Hostower 发通知。到浏览器的网站设置里把“通知”改成允许，再回来添加。": "Benachrichtigungen von Hostower sind in diesem Browser blockiert. In den Website-Einstellungen „Benachrichtigungen“ erlauben und dann erneut hinzufügen.",
};

export default dict;
