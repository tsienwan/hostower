// Dictionnaire français : sauvegarde et restauration des applications (internal/apps/backup.go).
const dict: Record<string, string> = {
  "主机上的检查没有跑完": "La vérification sur l'hôte ne s'est pas terminée",
  "保留的份数要在 1 到 60 之间": "Le nombre de sauvegardes à garder doit être compris entre 1 et 60",
  "只有容器应用能恢复": "Seules les applications en conteneur peuvent être restaurées",
  "备份的名字不合法": "Nom de sauvegarde non valide",
  "没有选中要备份的数据": "Aucune donnée sélectionnée à sauvegarder",
  "要备份的数据不合法：{a}": "Élément de données non valide : {a}",
  "这份备份里没有当时的版本信息，只能恢复数据": "Cette sauvegarde n'indique pas sa version ; seules les données peuvent être restaurées",
  "主机上没有这一项数据：{a}": "L'hôte ne contient pas cette donnée : {a}",
  "主机上没有这份备份：{a}": "L'hôte ne contient pas cette sauvegarde : {a}",
  "这份备份旁边的说明文件读不出来，没法自动恢复": "Le fichier descriptif de cette sauvegarde est illisible ; restauration automatique impossible",
  "停止应用": "Arrêter l'application",
  "把现在的数据另存一份": "Enregistrer les données actuelles",
  "换回当时的版本和设置": "Revenir à cette version et à ses réglages",
  "换回备份里的数据": "Remettre les données de la sauvegarde",
  "启动应用": "Démarrer l'application",
  "备份 {a} 上应用 {b} 的数据": "Sauvegarder les données de l'application {b} sur {a}",
  "删除 {a} 上应用 {b} 的备份 {c}": "Supprimer la sauvegarde {c} de l'application {b} sur {a}",
  "把 {a} 上应用 {b} 的数据恢复到备份 {c}": "Restaurer les données de l'application {b} sur {a} depuis la sauvegarde {c}",
  "命令的超时不能超过 {a}": "Le délai de la commande ne peut pas dépasser {a}",
  "备份 {a} 的数据": "Sauvegarder les données de {a}",
  "更新 {a}": "Mettre à jour {a}",
  "更新应用实例 {a}，先备份数据": "Mettre à jour l’instance {a}, en sauvegardant d’abord les données",
  "更新应用实例 {a}，先备份数据，成功后删除旧镜像": "Mettre à jour l’instance {a}, en sauvegardant d’abord les données, puis supprimer les anciennes images",
};

export default dict;
