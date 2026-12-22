// 英文词典：手机和浏览器推送（push.ts、pages/Notify.tsx）。
const dict: Record<string, string> = {
  "手机和浏览器推送": "Phone and browser push",
  "这台设备": "This device",
  "打开推送": "Turn on push",
  "推送已打开，这台设备上应该会弹出一条测试通知": "Push is on. A test notification should appear on this device",
  "通知直接弹在这台手机或电脑上，不用装别的软件；内容在面板上加密，推送服务看不到。要在几台设备上收，就在每台设备上各添加一次。": "Notifications pop up right on this phone or computer, with no extra app. The content is encrypted on the panel, so the push service cannot read it. To receive them on several devices, add each device once from that device.",
  "推送只能在 HTTPS 地址上用。": "Push only works on an HTTPS address.",
  "iPhone 和 iPad 要先把 Hostower 加到主屏幕：在 Safari 里点“分享 → 添加到主屏幕”，再从主屏幕打开它，回到这里添加。需要 iOS 16.4 或更新的版本。": "On iPhone and iPad, add Hostower to the Home Screen first: in Safari tap \"Share → Add to Home Screen\", open it from the Home Screen, then come back here. Requires iOS 16.4 or later.",
  "这个浏览器不支持推送，换 Chrome、Edge、Firefox 或 Safari 试试。": "This browser does not support push. Try Chrome, Edge, Firefox or Safari.",
  "浏览器里已经禁止了 Hostower 发通知。到浏览器的网站设置里把“通知”改成允许，再回来添加。": "Notifications from Hostower are blocked in this browser. Set \"Notifications\" to Allow in the browser's site settings, then come back.",
};

export default dict;
