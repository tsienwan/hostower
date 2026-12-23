// fr 词典：主机的档位和 L3 的批准（设置页、审批页）。
const dict: Record<string, string> = {
  "只有所有者能改这个开关。": "Seul le propriétaire peut modifier ce réglage.",
  "增强采集程序": "Collecteur avancé",
  "增强采集自动更新":
    "Mise à jour auto du collecteur",
  "{by} 于 {at} 打开":
    "Activé par {by} le {at}",
  "已打开增强采集自动更新":
    "Mise à jour auto du collecteur activée",
  "已关闭增强采集自动更新":
    "Mise à jour auto du collecteur désactivée",
  "面板更新以后，把主机上旧版的增强采集程序直接换成面板自带的版本，不用再批准。只放行这一种请求：命令固定、程序是面板自己带着的那一份（内核会核对摘要）、只更新原本就装着的主机。关着时照样发起更新请求，等你批准。在审计里记为“增强采集自动更新”。":
    "Après une mise à jour du panneau, remplace l'ancien collecteur avancé de vos hôtes par la version fournie avec le panneau, sans approbation. Seul ce type de demande passe : commande fixe, programme fourni par le panneau (le noyau vérifie son empreinte), uniquement sur les hôtes où il est déjà installé. Désactivé, les demandes de mise à jour sont quand même soumises et attendent votre approbation. Consigné dans l'audit sous « Mise à jour auto du collecteur ».",
  "主机的档位":
    "Modes d'approbation des hôtes",
  "默认档位":
    "Mode par défaut",
  "档位":
    "Mode",
  "来源@@档位":
    "Origine",
  "跟随默认":
    "Suivre le défaut",
  "跟随默认（固定审批）":
    "Suivre le défaut (toujours Approbation)",
  "跟随默认（{tier}）":
    "Suivre le défaut ({tier})",
  "主机 {name}":
    "l'hôte {name}",
  "审批@@档位":
    "Approbation",
  "自动@@档位":
    "Auto",
  "完全放开":
    "Accès complet",
  "AI 提交的变更都等人批":
    "Les modifications soumises par l'IA attendent toutes une personne",
  "AI 提交的 L1 直接执行，L2 仍等人批":
    "Le L1 soumis par l'IA s'exécute directement ; le L2 attend toujours une personne",
  "AI 提交的 L1、L2 都直接执行":
    "Le L1 et le L2 soumis par l'IA s'exécutent directement",
  "面板所在的主机：没单独设过时固定按审批":
    "L'hôte sur lequel tourne le panneau : toujours en Approbation tant qu'il n'est pas réglé individuellement",
  "{by} 于 {at} 设定":
    "réglé par {by} le {at}",
  "档位已更新":
    "Mode mis à jour",
  "只有所有者能改档位。":
    "Seul le propriétaire peut changer les modes.",
  "让 AI 助手（MCP 入口）提交的请求少等人批。只作用于 AI 发起的请求：L3、人发起的请求、终端都不受影响；一次请求涉及的每台主机都允许才直接执行。按档位执行的请求在审计里记为“策略批准”。":
    "Permet aux requêtes soumises par les assistants IA (l'entrée MCP) d'attendre moins souvent une personne. Ne concerne que les requêtes faites par l'IA : le L3, les requêtes faites par des personnes et les terminaux ne sont pas concernés, et une requête ne s'exécute directement que si tous les hôtes qu'elle touche l'autorisent. Les requêtes exécutées ainsi sont consignées dans l'audit comme « approbation par politique ».",
  "没单独设过的主机跟随它（现在 {n} 台）。{hint}":
    "Les hôtes non réglés individuellement le suivent ({n} actuellement). {hint}",
  "把{what}设成“完全放开”？AI 提交的 L1、L2 会不经人看就执行；被网页、日志里的恶意文字带偏时，它能做的事等于那台主机登录账号能做的一切（L3 除外）。只给试验机、能随时重建的机器这样设。":
    "Mettre {what} en « Accès complet » ? Le L1 et le L2 soumis par l'IA s'exécuteront sans que personne ne les voie ; si un texte malveillant dans une page web ou un journal l'égare, elle pourra faire tout ce que le compte de connexion de cet hôte peut faire (sauf L3). Réservez ce mode aux machines de test et aux machines que vous pouvez reconstruire à tout moment.",
  "按主机的档位（策略批准）":
    "Selon le mode de l'hôte (approbation par politique)",
  "{name} 请求在 {n} 台主机上执行最危险的操作（L3），只有所有者能批准":
    "{name} demande d'exécuter l'opération la plus dangereuse (L3) sur {n} hôtes ; seul le propriétaire peut l'approuver",
  "提交给所有者审批":
    "Soumettre à l'approbation du propriétaire",
  "批准任何请求（L1、L2 回网页批准，主机的档位允许时直接执行；L3 只有所有者能批）":
    "Approuver une requête (L1 et L2 s'approuvent sur la page web, ou s'exécutent directement si le mode de l'hôte le permet ; seul le propriétaire peut approuver le L3)",
  "最危险":
    "Le plus dangereux",
  "只有所有者能在网页上当场验证后批准":
    "Seul le propriétaire peut approuver, après vérification sur la page web",
  "最危险的操作。只有所有者能在网页上当场验证身份、手动输入确认后批准；任何档位都不会让它自动执行。":
    "L'opération la plus dangereuse. Seul le propriétaire peut l'approuver, après avoir vérifié son identité sur la page web et saisi la confirmation ; aucun mode ne l'exécute automatiquement.",
};

export default dict;
