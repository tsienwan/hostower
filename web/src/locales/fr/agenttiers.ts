// 法文词典：助手的档位（pages/AgentTiers.tsx）。
const dict: Record<string, string> = {
  "把选中的 {n} 项设成“完全放开”？这些助手提交的 L1、L2 会不经人看就执行；被网页、日志里的恶意文字带偏时，它能做的事等于那台主机登录账号能做的一切（L3 除外）。只给试验机、能随时重建的机器这样设。": "Passer les {n} éléments sélectionnés en Accès complet ? Les demandes L1 et L2 de ces assistants s'exécuteront sans que personne ne les voie ; si un texte malveillant dans une page web ou un journal les induit en erreur, ils peuvent faire tout ce que peut faire le compte de connexion de l'hôte (sauf L3). Réservez cela aux machines de test que vous pouvez reconstruire à tout moment.",
  "已更新 {n} 项": "{n} éléments mis à jour",
  "这个助手的默认：{tier}": "Défaut de cet assistant : {tier}",
  "没设：跟随每台主机的档位": "Non défini : suit le mode de chaque hôte",
  "单独设在这台主机上": "Défini pour cet hôte seulement",
  "跟随这个助手的默认": "Suit le défaut de cet assistant",
  "跟随主机的档位": "Suit le mode de l'hôte",
  "跟随主机": "Suivre l'hôte",
  "跟随": "suit",
  "助手的档位": "Modes d'approbation des assistants",
  "同一台主机上，不同的 AI 助手可以有不同的档位，比如 Claude Code 要审批、巡检助手自动。每个助手按“它在这台主机上的设定 → 它的默认 → 主机的档位”取第一个设过的；面板所在的主机不受助手默认的影响。点格子（或行首、列头的勾选框）选中几项，再点下面的“设为…”一起改。": "Sur un même hôte, chaque assistant IA peut avoir son propre mode, par exemple Approbation pour Claude Code et Auto pour un assistant de surveillance. Chaque assistant prend le premier défini : son réglage pour cet hôte → son défaut → le mode de l'hôte. L'hôte du panneau n'est pas concerné par les défauts des assistants. Cliquez sur des cases (ou sur les cases à cocher en début de ligne ou en tête de colonne) pour en sélectionner plusieurs, puis utilisez « Définir… » ci-dessous pour les changer ensemble.",
  "还没有 AI 助手。在“应用 → 已安装”里把助手连接到 Hostower，或者在“MCP 接入”里签发令牌，它就会出现在这里。": "Aucun assistant IA pour l'instant. Connectez un assistant à Hostower dans Applications → Installées, ou délivrez un jeton dans Accès MCP, et il apparaîtra ici.",
  "助手": "Assistant",
  "选中这一列": "Sélectionner cette colonne",
  "默认@@助手": "Défaut",
  "选中这一行": "Sélectionner cette ligne",
  "已选 {n} 项，设为": "{n} sélectionnés, définir sur",
};
export default dict;
