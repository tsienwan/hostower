// 英文词典：手机和浏览器推送（internal/notify/webpush.go），以及打开推送时浏览器这边的错误（push.ts）。
const dict: Record<string, string> = {
  "没有允许通知，推送没有打开。": "Notifications were not allowed, so push stays off.",
  "浏览器连不上它的推送服务。检查这台设备能不能访问（Chrome 用的是谷歌的服务），或者换个浏览器。": "The browser cannot reach its push service. Check that this device can access it (Chrome uses Google's service), or try another browser.",
  "不认识这个浏览器的推送服务": "Unknown browser push service",
  "浏览器给的推送密钥不对": "The push keys from the browser are invalid",
  "推送用的签名密钥已损坏": "The signing key used for push is corrupt",
  "这台设备的推送已经失效（关了通知权限或清了网站数据）：在那台设备上重新添加一次，或者删掉这个渠道": "Push to this device no longer works (notifications were turned off or site data was cleared): add it again on that device, or delete this channel",
};

export default dict;
