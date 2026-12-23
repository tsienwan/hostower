// 法文词典：助手这一次是怎么做的（pages/AgentSteps.tsx）。
const dict: Record<string, string> = {
  "思考过程": "Réflexion",
  "用了 {n} 次工具": "Appels d'outils : {n}",
  "过程": "Déroulement",
  "没有取到过程。": "Impossible de charger le déroulement.",
  "这种助手只说用过哪些工具，不给更细的过程。": "Cet assistant indique seulement les outils utilisés, sans plus de détails.",
  "过程太长，中间省略了一部分。": "Le déroulement est trop long ; une partie du milieu a été omise.",
  "运行命令": "Commande exécutée",
  "读取文件": "Fichier lu",
  "查看目录": "Dossier consulté",
  "修改文件": "Fichier modifié",
  "搜索内容": "Recherche",
  "上网查": "Recherche en ligne",
  "交给子助手": "Confié à un sous-assistant",
  "列计划": "Planification",
  "看原始输出": "Afficher la sortie brute",
  "收起原始输出": "Masquer la sortie brute",
  "思考": "Réflexion",
  "结果": "Résultat",
};

export default dict;
