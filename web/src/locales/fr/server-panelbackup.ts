// Dictionnaire français : sauvegarde automatique du panneau (internal/gateway/panelbackup.go, internal/panelbackup, internal/backup).
const dict: Record<string, string> = {
  "时间要写成 HH:MM": "L’heure doit être au format HH:MM",
  "不认识这个时区": "Fuseau horaire inconnu",
  "备份做好了，但删除多出来的旧备份失败：{a}": "Sauvegarde faite, mais la suppression des anciennes en trop a échoué : {a}",
  "面板备份失败：{a}": "Échec de la sauvegarde du panneau : {a}",
  "面板在备份途中停掉了，没有做完": "Le panneau s’est arrêté pendant la sauvegarde, elle est inachevée",
  "读不到备份的口令：{a}": "Phrase secrète de sauvegarde illisible : {a}",
  "磁盘空间不够：备份要留出 {a} MB，只剩 {b} MB": "Espace disque insuffisant : il faut {a} Mo libres, il ne reste que {b} Mo",
  "备份面板的数据": "Sauvegarder les données du panneau",
  "写审计失败，没有备份：{a}": "Échec d’écriture de l’audit, pas de sauvegarde : {a}",
  "读不出已有的备份": "Impossible de lire les sauvegardes existantes",
  "关闭面板自动备份，删除存着的口令": "Désactiver la sauvegarde automatique du panneau et supprimer la phrase secrète",
  "已经关闭，但存着的口令没有删掉": "Désactivée, mais la phrase secrète n’a pas été supprimée",
  "没有配置主密钥，存不了口令": "Aucune clé maîtresse : impossible d’enregistrer la phrase secrète",
  "要先设一个口令": "Définissez d’abord une phrase secrète",
  "口令至少要 12 个字符": "La phrase secrète doit compter au moins 12 caractères",
  "口令太长": "Phrase secrète trop longue",
  "面板自动备份：每天 {a}（{b}），留 {c} 份": "Sauvegarde automatique du panneau : chaque jour à {a} ({b}), garder {c}",
  "口令没有保存成功": "La phrase secrète n’a pas été enregistrée",
  "没有打开自动备份，或者正在备份": "La sauvegarde automatique est désactivée, ou une sauvegarde est en cours",
  "取数据库快照失败：{a}": "Échec de l’instantané de la base de données : {a}",
  "写完重新读一遍时没有通过核对：{a}": "La relecture de vérification a échoué : {a}",
  "写完重新读一遍时没有通过核对": "La relecture de vérification a échoué",
  "在命令行备份面板的数据": "Sauvegarde des données du panneau en ligne de commande",
  "在命令行从备份恢复面板的数据": "Restauration des données du panneau en ligne de commande",
};

export default dict;
