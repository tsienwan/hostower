// fr 词典：智能体的服务端文字（错误、请求说明、审计）。
const dict: Record<string, string> = {
  "这个智能体已经删掉了": "Ce bot a été supprimé",
  "{a} 还没建好": "{a} n’est pas encore prêt",
  "智能体不能当主 Agent": "Un bot ne peut pas être l’agent principal",
  "和智能体 {a} 对话：{b}": "Conversation avec le bot {a} : {b}",
  "智能体的编号不对": "Identifiant de bot non valide",
  "介绍最长 {a} 个字": "La description est limitée à {a} caractères",
  "设定最长 {a} 个字": "Les instructions sont limitées à {a} caractères",
  "头像不对": "Avatar non valide",
  "新建智能体 {a}": "Créer le bot {a}",
  "修改智能体 {a}": "Modifier le bot {a}",
  "删除智能体 {a}": "Supprimer le bot {a}",
  "新建智能体 {a}（{b} 上的 {c}）": "Créer le bot {a} ({c} sur {b})",
  "修改智能体 {a}（{b} 上的 {c}）": "Modifier le bot {a} ({c} sur {b})",
  "删除智能体 {a}（{b} 上的 {c}）": "Supprimer le bot {a} ({c} sur {b})",
  "换智能体 {a} 的头像": "Avatar du bot {a} modifié",
  "从列表里移走智能体 {a}（{b}，没有动 Hermes）": "Bot {a} retiré de la liste ({b}, Hermes inchangé)",
  "保存智能体失败": "Échec de l’enregistrement du bot",
  "移走智能体失败": "Échec du retrait du bot",
  "没有这个智能体": "Ce bot n’existe pas",
  "上一次的改动还没做完，等它结束再改": "La modification précédente est encore en cours. Attendez qu’elle se termine",
  "没有做完就中断了": "Interrompu avant la fin",
  "Hermes 里没有这个智能体，可能在别处删掉了": "Hermes n’a pas ce bot. Il a peut-être été supprimé ailleurs",
};

export default dict;
