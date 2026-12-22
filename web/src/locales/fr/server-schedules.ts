// Dictionnaire français : historique des tâches planifiées (internal/kernel/schedruns.go).
const dict: Record<string, string> = {
  "马上跑一次定时任务：{a}": "Exécution immédiate de la tâche planifiée : {a}",
  "被拒绝 {a}": "Refusé : {a}",
  "没有人批准，已过期": "Personne ne l’a approuvée ; expirée",
  "被取消": "Annulée",
  "面板重启，中断了": "Interrompue par un redémarrage du panneau",
  "退出码 {a}": "Code de sortie {a}",
  "这个任务正在执行，等它做完再跑": "Cette tâche est en cours. Attendez qu’elle se termine",
};

export default dict;
