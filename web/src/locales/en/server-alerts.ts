// 英文词典：服务端关于告警线、免打扰、维护、站点检查、登录的提示。
const dict: Record<string, string> = {
  "默认的告警线三项都要填": "The default alert lines need all three values",
  "默认的告警线不能关掉；不想收到这类通知，在通知渠道里不勾选它": "The default alert lines cannot be turned off. To stop these notifications, clear them in the notification channel",
  "告警线要在 {a}% 到 {b}% 之间": "The alert line must be between {a}% and {b}%",
  "持续时间要在 1 分钟到 24 小时之间": "The duration must be between 1 minute and 24 hours",
  "修改默认的告警线": "Default alert lines changed",
  "修改这台主机的告警线": "Alert lines of this host changed",
  "这台主机的告警线改回跟随默认": "This host follows the default alert lines again",
  "免打扰的开始和结束时间不对，应该形如 23:00": "The quiet hours start or end time is invalid; it should look like 23:00",
  "免打扰的开始和结束时间不能一样": "Quiet hours cannot start and end at the same time",
  "你的角色不能设置维护": "Your role cannot set maintenance",
  "维护的结束时间要在现在之后": "Maintenance must end in the future",
  "维护时间最长 30 天": "Maintenance can last 30 days at most",
  "提前结束维护": "Maintenance ended early",
  "主机进入维护，期间不发它的离线、资源、应用、证书、站点通知": "Host in maintenance; its offline, resource, app, certificate and site notifications are held back",
  "经面板重启": "Reboot from the panel",
  "关掉的网站检查": "Sites with checks turned off",
  "你的角色不能改网站检查": "Your role cannot change site checks",
  "这台主机上没有这个站点": "This host has no such site",
  "不再检查这个网站能不能打开": "Stopped checking whether this site opens",
  "恢复检查这个网站能不能打开": "Checking whether this site opens again",
  "登录来源": "Login sources",
  "登录来源检查的时间": "Time of the last login source check",
};

export default dict;
