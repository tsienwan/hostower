// fr 词典：助手团队和主 Agent 的服务端文字（错误、审计说明）。
const dict: Record<string, string> = {
  "读取助手卡片失败": "Échec de lecture des fiches d’assistants",
  "名字不能为空，最长 {a} 个字": "Le nom est obligatoire, {a} caractères au maximum",
  "职责最长 {a} 个字": "La mission fait au plus {a} caractères",
  "长期指示最长 {a} 个字": "Les consignes permanentes font au plus {a} caractères",
  "角色只能是通用、开发、审查、答疑之一": "Le rôle doit être général, développement, revue ou questions",
  "工作目录必须是绝对路径": "Le dossier de travail doit être un chemin absolu",
  "助手卡片最多 {a} 张": "{a} fiches d’assistants au maximum",
  "保存助手卡片失败": "Échec de l’enregistrement de la fiche",
  "没有这张助手卡片": "Fiche d’assistant introuvable",
  "删除助手卡片失败": "Échec de la suppression de la fiche",
  "保存主 Agent 失败": "Échec de l’enregistrement de l’agent principal",
  "找不到登录账号的家目录": "Dossier personnel du compte de connexion introuvable",
  "助手卡片 {a}（{b} 上的 {c}，{d!}）": "Fiche d’assistant {a} ({c} sur {b}, {d!})",
  "删除助手卡片 {a}（{b}）": "Fiche d’assistant {a} supprimée ({b})",
  "主 Agent：{a} → 没有（令牌已吊销）": "Agent principal : {a} → aucun (jeton révoqué)",
  "主 Agent：{a} → {b!}": "Agent principal : {a} → {b!}",
  "主 Agent：没有 → {a}": "Agent principal : aucun → {a}",
  "主 Agent：没有 → {a}（{b!}）": "Agent principal : aucun → {a} ({b!})",
  "主 Agent：{a}（{b!}） → {c}（{d!}）": "Agent principal : {a} ({b!}) → {c} ({d!})",
  "主 Agent：{a} → {b}（{c!}）": "Agent principal : {a} → {b} ({c!})",
  "主 Agent：{a}（{b!}） → {c}": "Agent principal : {a} ({b!}) → {c}",
  "{a} · 智能体 {b}": "{a} · bot {b}",
  "正在新建 {a}，等它建好再换主 Agent": "{a} est en cours de création. Attendez qu’il soit prêt avant de changer d’agent principal",
};

export default dict;
