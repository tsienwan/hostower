// 法文词典：助手的档位（pages/AgentTiers.tsx）。
const dict: Record<string, string> = {
  "跟随主机": "Suivre l'hôte",
  "助手的档位": "Modes d'approbation des assistants",
  "还没有 AI 助手。在“应用 → 已安装”里把助手连接到 Hostower，或者在“MCP 接入”里签发令牌，它就会出现在这里。": "Aucun assistant IA pour l'instant. Connectez un assistant à Hostower dans Applications → Installées, ou délivrez un jeton dans Accès MCP, et il apparaîtra ici.",
  "默认@@助手": "Défaut",
  "给某个助手单独放宽或收紧，比如让 Claude Code 都要审批、巡检助手自动。没单独设的（灰色）先按它的默认，没设默认就跟随主机的档位；助手的默认管不到面板所在的主机。": "Assouplissez ou durcissez un assistant en particulier : par exemple, tout approuver pour Claude Code et laisser l'assistant de surveillance en automatique. Ce qui n'est pas réglé à part (en gris) suit le défaut de l'assistant ou, s'il n'en a pas, le mode de l'hôte ; le défaut d'un assistant ne s'applique pas à l'hôte du panneau.",
  "跟随主机（{tier}）": "Suivre l'hôte ({tier})",
  "{agent} 在 {host} 上的档位": "Mode de {agent} sur {host}",
  "{agent} 的默认档位": "Mode par défaut de {agent}",
  "不给它在这台主机上单独设": "Aucun réglage à part pour cet hôte",
  "不设默认，每台主机上按那台主机的档位": "Pas de défaut : chaque hôte garde son propre mode",
  "其他 {n} 台": "{n} autres",
  "给 {agent} 在另一台主机上单独设": "Régler {agent} à part sur un autre hôte",
  "{what}改成了“{tier}”": "{what} : « {tier} »",
  "{n} 台完全放开": "{n} en accès complet",
};
export default dict;
