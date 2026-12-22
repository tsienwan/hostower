// 英文词典：告警线、免打扰时段、维护中、站点检查、登录提醒（pages/AlertLines.tsx、pages/Notify.tsx、Maintenance.tsx 等）。
const dict: Record<string, string> = {
  "告警线": "Alert lines",
  "使用率超过多少、持续多久才通知": "How high usage has to go, and for how long, before you are notified",
  "默认@@告警线": "Default",
  "单独设一台主机": "Set one host",
  "磁盘看用得最满的那个挂载点。降到告警线以下一段（磁盘 5%，内存和 CPU 10%）并保持 5 分钟才算恢复，恢复了再通知一次。": "For disks, the fullest mount point counts. Usage has to drop a bit below the line (5% for disk, 10% for memory and CPU) and stay there for 5 minutes to count as recovered; you are told once more then.",
  "不通知": "Don't notify",
  "告警线已保存": "Alert lines saved",
  "默认的告警线": "Default alert lines",
  "{host} 的告警线": "Alert lines for {host}",
  "跟随默认（{line}）": "Follow default ({line})",
  "单独设": "Set separately",
  "超过": "Above",
  "{kind}的告警线（百分比）": "{kind} alert line (percent)",
  "持续@@告警线": "for",
  "填 {min} 到 {max} 之间的整数": "Enter a whole number from {min} to {max}",
  "降到 {n}% 以下 5 分钟算恢复": "Recovered after 5 minutes below {n}%",
};

export default dict;
