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
};

export default dict;
