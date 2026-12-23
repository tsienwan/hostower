// 服务端文案的法文词典：Agent 任务的校验错误、请求说明和判级理由。键是服务端发出的中文原文；带 {a} 的是模板。
const dict: Record<string, string> = {
  "不认识的 AI 编程助手": "Assistant de code IA inconnu",
  "任务不能为空，最长 {a} 个字": "La tâche ne peut pas être vide et est limitée à {a} caractères",
  "Agent 任务（{a}）：{b}": "Tâche Agent ({a}) : {b}",
  "Agent 任务（{a}）：{b}（{c} 台主机）": "Tâche Agent ({a}) : {b} ({c} hôte(s))",
  "汇总 {a} 的结果（{b}）": "Synthèse des résultats de {a} ({b})",
  "运行 AI 编程助手：它会按自己的权限设置读写文件、访问网络": "Exécute un assistant de code IA : il lit et écrit des fichiers et accède au réseau selon ses propres réglages de permissions",
  "让 AI 编程助手跳过权限确认或沙箱，等于让它在主机上随意执行命令": "Faire ignorer à un assistant de code IA les confirmations de permission ou le bac à sable revient à le laisser exécuter n’importe quelle commande sur l’hôte",
  "AI 编程助手的参数看不全，无法确认有没有跳过权限确认": "Les arguments de l’assistant de code IA ne sont pas entièrement visibles ; impossible de confirmer s’il ignore les confirmations de permission",
  "写审计失败，没有暂存": "Impossible d'écrire le journal d'audit : le fichier n'a pas été mis en attente",
  "写审计失败，没有取消：{a}": "Impossible d'écrire le journal d'audit : non annulé : {a}",
  "交给主 Agent（{a}）：{b}": "À l'agent principal ({a}) : {b}",
  "容器实例名不对": "Nom d'instance de conteneur invalide",
  "{a} 没有容器版": "{a} n'a pas d'édition conteneur",
  "会话不存在": "Cette conversation n’existe pas",
  "至少选一个助手，最多 {a} 个": "Choisissez au moins un assistant et au plus {a}",
  "交给主 Agent 时只能选它一个": "Pour confier une tâche à l’agent principal, ne choisissez que lui",
  "同一个助手选了两次": "Le même assistant est choisi deux fois",
  "这个会话太长了，请新开一个": "Cette conversation est trop longue ; commencez-en une nouvelle",
  "上一条还没回复完，等它结束再发": "La réponse au message précédent n’est pas terminée ; attendez la fin",
  "没有可以汇总的回复": "Aucune réponse à synthétiser",
  "{a} 是只读的助手，不能放开改文件": "{a} est un assistant en lecture seule ; il ne peut pas modifier de fichiers",
  "汇总各个助手的回复（{a}）": "Synthèse des réponses des assistants ({a})",
  "任务已经提交，但会话没存下来，到“活动”里看结果": "La tâche a été envoyée, mais la conversation n’a pas pu être enregistrée ; consultez le résultat dans « Activité »",
  "删除和助手的会话：{a}": "Conversation avec un assistant supprimée : {a}",
};

export default dict;
