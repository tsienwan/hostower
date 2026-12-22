// 法文词典：告警线、免打扰时段、维护中、站点检查、登录提醒（pages/AlertLines.tsx、pages/Notify.tsx、Maintenance.tsx 等）。
const dict: Record<string, string> = {
  "告警线": "Seuils d'alerte",
  "使用率超过多少、持续多久才通知": "À partir de quel taux d'utilisation, et pendant combien de temps, vous êtes prévenu",
  "默认@@告警线": "Par défaut",
  "单独设一台主机": "Régler un hôte",
  "磁盘看用得最满的那个挂载点。降到告警线以下一段（磁盘 5%，内存和 CPU 10%）并保持 5 分钟才算恢复，恢复了再通知一次。": "Pour les disques, c'est le point de montage le plus rempli qui compte. L'utilisation doit repasser un peu sous le seuil (5 % pour le disque, 10 % pour la mémoire et le CPU) pendant 5 minutes pour être considérée comme rétablie ; vous êtes alors prévenu une fois de plus.",
  "不通知": "Ne pas notifier",
  "告警线已保存": "Seuils d'alerte enregistrés",
  "默认的告警线": "Seuils d'alerte par défaut",
  "{host} 的告警线": "Seuils d'alerte de {host}",
  "跟随默认（{line}）": "Suivre la valeur par défaut ({line})",
  "单独设": "Régler séparément",
  "超过": "Au-dessus de",
  "{kind}的告警线（百分比）": "Seuil d'alerte {kind} (pourcentage)",
  "持续@@告警线": "pendant",
  "填 {min} 到 {max} 之间的整数": "Saisissez un entier entre {min} et {max}",
  "降到 {n}% 以下 5 分钟算恢复": "Rétabli après 5 minutes sous {n} %",
};

export default dict;
