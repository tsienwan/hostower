// 法文词典：会话接入（pages/ChatLink.tsx）。
const dict: Record<string, string> = {
  "会话接入": "Accès aux conversations",
  "让自己的另一个应用（比如 Aleph）接进“助手”的会话": "Permettre à une autre de vos applications, comme Aleph, de rejoindre les conversations de « Assistants »",
  "一个应用用一个令牌，把它和面板的地址一起填进那个应用。从那边发的消息算这个名称发起的，照常判级、审批；要让只读以外的不用每次批准，到“助手的档位”里给它设。令牌只显示一次，签发前要先验证身份。": "Utilisez un jeton par application et saisissez-le dans celle-ci avec l’adresse du panneau. Les messages envoyés depuis cette application comptent comme émis sous ce nom et sont évalués et approuvés comme d’habitude ; pour ne pas approuver à chaque fois ce qui dépasse la lecture seule, réglez son mode dans « Modes d'approbation des assistants ». Le jeton n’est affiché qu’une fois et vous devez confirmer votre identité avant l’émission.",
  "吊销后，用令牌 {name} 的应用立刻看不到这里的会话，也发不了消息。": "Une fois le jeton {name} révoqué, l’application qui l’utilise ne voit plus ces conversations et ne peut plus envoyer de messages.",
  "面板的地址": "Adresse du panneau",
  "接入的应用能做": "Une application connectée peut",
  "列出助手和它们能用的模型": "Lister les assistants et les modèles qu’ils peuvent utiliser",
  "看你的会话、发消息，取回复里提到的文件": "Lire vos conversations, envoyer des messages et récupérer les fichiers cités dans les réponses",
  "停止它自己发出的消息": "Arrêter les messages qu’elle a envoyés",
  "在 Hermes 里新建和修改智能体，照常判级、审批": "Créer et modifier des bots dans Hermes, avec l’évaluation et l’approbation habituelles",
  "接入的应用不能做": "Une application connectée ne peut pas",
  "批准或拒绝任何请求": "Approuver ou refuser une demande",
  "开终端、暂停或恢复执行，改设置、凭据和档位": "Ouvrir un terminal, suspendre ou reprendre l’exécution, modifier les réglages, les identifiants ou les modes",
  "看到会话以外的请求": "Voir les demandes en dehors des conversations",
};

export default dict;
