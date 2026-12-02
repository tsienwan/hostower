// fr 词典：自己发起的操作就地批准（quick.tsx）和设置页里的开关。
const dict: Record<string, string> = {
  "已开始执行。进度和结果在“活动”里也能看到":
    "Exécution lancée. La progression et les résultats sont aussi dans « Activité »",
  "请求留在“审批”里，过期之前都可以去批准":
    "La demande reste dans « Approbations » ; vous pouvez l’y approuver jusqu’à son expiration",
  "确认高危操作":
    "Confirmer l’opération à haut risque",
  "确认执行":
    "Confirmer",
  "稍后再批":
    "Approuver plus tard",
  "验证身份并执行":
    "Vérifier et exécuter",
  "这是高危操作：输入主机名确认，再用 Passkey 或动态码验证身份，就会开始执行。实际命令和判定理由可以在详情里核对。":
    "C’est une opération à haut risque : saisissez le nom de l’hôte pour confirmer, puis vérifiez votre identité avec une Passkey ou un code d’authentification, et l’exécution démarre. Les commandes réelles et les raisons du classement sont consultables dans les détails.",
  "确认后开始执行。实际命令和判定理由可以在详情里核对。":
    "L’exécution démarre dès que vous confirmez. Les commandes réelles et les raisons du classement sont consultables dans les détails.",
  "查看实际命令和判定理由":
    "Voir les commandes réelles et les raisons du classement",
  "L1 操作提交后会直接执行":
    "Les opérations L1 s’exécuteront dès leur soumission",
  "L1 操作提交后会先请你确认":
    "Les opérations L1 vous demanderont confirmation après leur soumission",
  "自己发起的操作":
    "Vos propres opérations",
  "只影响这台设备":
    "Ne concerne que cet appareil",
  "在页面上提交操作以后不用再去请求页批准：L1（变更）可以提交后直接执行；L2（高危）就地弹出确认框，输入主机名、用 Passkey 或动态码验证身份后执行；L3 仍要到请求页逐项核对。审计里照常记下是谁批准的。AI 提交的请求不受影响，它们看下面主机的档位。":
    "Après avoir soumis une opération sur une page, vous n’avez plus à aller l’approuver dans la page des demandes : les opérations L1 (modifications) peuvent s’exécuter dès leur soumission ; pour les L2 (haut risque), une confirmation s’ouvre sur place, où vous saisissez le nom de l’hôte et vérifiez votre identité avec une Passkey ou un code d’authentification ; les L3 se vérifient toujours point par point dans la page des demandes. L’audit enregistre toujours qui a approuvé. Les demandes soumises par l’IA ne sont pas concernées : elles suivent les modes d’approbation des hôtes ci-dessous.",
  "L1 操作提交后直接执行":
    "Exécuter les opérations L1 dès leur soumission",
  "关掉时，L1 操作也会先弹出确认框。":
    "Désactivé, les opérations L1 affichent aussi d’abord une confirmation.",
};

export default dict;
