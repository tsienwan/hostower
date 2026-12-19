// fr 词典：主机档位的服务端文字（错误、审计说明）。
const dict: Record<string, string> = {
  "主机 {a} 已删除，清除它的档位（{b!}）":
    "Hôte {a} supprimé ; son mode d'approbation ({b!}) a été effacé",
  "档位只有所有者能在网页上修改":
    "Seul le propriétaire peut changer les modes, depuis la page web",
  "档位只能是审批、自动、完全放开之一":
    "Le mode doit être Approbation, Auto ou Accès complet",
  "默认档位：{a!} → {b!}":
    "Mode par défaut : {a!} → {b!}",
  "主机 {a} 的档位：{b!} → {c!}":
    "Mode de l'hôte {a} : {b!} → {c!}",
  "审批":
    "Approbation",
  "自动":
    "Auto",
  "完全放开":
    "Accès complet",
  "跟随默认":
    "Suivre le défaut",
  "策略批准":
    "Approbation par politique",
  "按主机的档位放行":
    "Autorisé selon le mode de l'hôte",
  "主机 {a} 已删除，清除助手在它上面的档位":
    "L'hôte {a} a été supprimé ; les modes d'assistants définis dessus ont été effacés",
  "助手 {a} 的令牌已吊销，清除它的档位":
    "Le jeton de l'assistant {a} a été révoqué ; ses modes ont été effacés",
  "助手的档位：{a}":
    "Modes des assistants : {a}",
  "批量修改助手的档位：{a} 项":
    "Modes des assistants modifiés en lot : {a} éléments",
  "一次最多改 1000 项，至少一项":
    "Modifiez entre 1 et 1000 éléments à la fois",
  "助手名称不对：{a}":
    "Nom d'assistant invalide : {a}",
  "同一项改了两次：{a}":
    "Le même élément est modifié deux fois : {a}",
  "没有名为 {a} 的 MCP 令牌":
    "Aucun jeton MCP nommé {a}",
};

export default dict;
