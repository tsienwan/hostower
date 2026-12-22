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
  "你的角色不能设置维护": "Votre rôle ne permet pas de régler la maintenance",
  "维护的结束时间要在现在之后": "La maintenance doit se terminer dans le futur",
  "维护时间最长 30 天": "La maintenance dure 30 jours au maximum",
  "提前结束维护": "Maintenance terminée plus tôt",
  "主机进入维护，期间不发它的离线、资源、应用、证书、站点通知": "Hôte en maintenance ; ses notifications hors ligne, ressources, application, certificat et site sont suspendues",
  "经面板重启": "Redémarrage depuis le panneau",
  "关掉的网站检查": "Sites dont la vérification est coupée",
  "你的角色不能改网站检查": "Votre rôle ne permet pas de modifier la vérification des sites",
  "这台主机上没有这个站点": "Cet hôte n'a pas ce site",
  "不再检查这个网站能不能打开": "Ce site n'est plus vérifié",
  "恢复检查这个网站能不能打开": "La vérification de ce site reprend",
  "登录来源": "Sources de connexion",
  "登录来源检查的时间": "Heure de la vérification des sources de connexion",
};

export default dict;
