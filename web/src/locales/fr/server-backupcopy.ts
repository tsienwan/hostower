// Dictionnaire français : copier une sauvegarde d’application vers un autre hôte (internal/apps/backupcopy.go, gateway/appbackupcopy.go).
const dict: Record<string, string> = {
  "目标主机：生成一次性密钥": "Hôte cible : générer une clé à usage unique",
  "源主机：让这把密钥只能读取这份备份": "Hôte source : limiter la clé à la lecture de cette sauvegarde",
  "目标主机：试连源主机": "Hôte cible : tester la connexion à l’hôte source",
  "目标主机：直接拉取备份，核对大小和 SHA-256": "Hôte cible : récupérer la sauvegarde, vérifier taille et SHA-256",
  "源主机：收回密钥": "Hôte source : révoquer la clé",
  "目标主机：收尾": "Hôte cible : nettoyage",
  "把备份放进应用的备份里，核对大小和 SHA-256": "Placer la sauvegarde parmi celles de l’application, vérifier taille et SHA-256",
  "把 {a} 上应用 {b} 的备份 {c} 复制到 {d}": "Copier la sauvegarde {c} de l’application {b} sur {a} vers {d}",
  "把应用 {a} 的备份 {b} 从 {c} 取回到 {d}": "Récupérer la sauvegarde {b} de l’application {a} depuis {c} vers {d}",
  "删除 {a} 上从 {b} 复制来的备份 {c}": "Supprimer sur {a} la sauvegarde {c} copiée depuis {b}",
  "目标主机和这份备份所在的主机不能是同一台": "L’hôte cible ne peut pas être celui où se trouve la sauvegarde",
  "源主机上的检查没有跑完": "La vérification sur l’hôte source ne s’est pas terminée",
  "目标主机上的检查没有跑完": "La vérification sur l’hôte cible ne s’est pas terminée",
  "主机上没有这份备份，或者它不完整": "L’hôte n’a pas cette sauvegarde, ou elle est incomplète",
  "这份备份是另一个应用的：{a}": "Cette sauvegarde appartient à une autre application : {a}",
  "现在不能复制：检查没有通过，请重新检查": "Copie impossible : la vérification a échoué, recommencez-la",
  "源主机上的账号名不合法": "Nom de compte invalide sur l’hôte source",
  "没有读到源主机的 SSH 主机公钥（ed25519），没法确认连上的是不是它": "Clé publique d’hôte SSH (ed25519) de l’hôte source illisible : impossible de vérifier son identité",
  "主机的名字不合法": "Nom d’hôte invalide",
};

export default dict;
