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
};

export default dict;
