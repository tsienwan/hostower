// 法文词典：服务端关于告警线、免打扰、维护、站点检查、登录的提示。
const dict: Record<string, string> = {
  "默认的告警线三项都要填": "Les seuils par défaut exigent les trois valeurs",
  "默认的告警线不能关掉；不想收到这类通知，在通知渠道里不勾选它": "Les seuils par défaut ne peuvent pas être désactivés. Pour ne plus recevoir ces notifications, décochez-les dans le canal",
  "告警线要在 {a}% 到 {b}% 之间": "Le seuil d'alerte doit être compris entre {a} % et {b} %",
  "持续时间要在 1 分钟到 24 小时之间": "La durée doit être comprise entre 1 minute et 24 heures",
  "修改默认的告警线": "Seuils d'alerte par défaut modifiés",
  "修改这台主机的告警线": "Seuils d'alerte de cet hôte modifiés",
  "这台主机的告警线改回跟随默认": "Cet hôte suit à nouveau les seuils par défaut",
  "免打扰的开始和结束时间不对，应该形如 23:00": "Heure de début ou de fin invalide ; le format attendu est 23:00",
  "免打扰的开始和结束时间不能一样": "Les heures calmes ne peuvent pas commencer et finir à la même heure",
};

export default dict;
