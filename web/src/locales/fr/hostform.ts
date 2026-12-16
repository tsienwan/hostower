// Dictionnaire français：HostForm.tsx（新增、编辑主机）。
const dict: Record<string, string> = {
  "主机登录方式":
    "Connexion à l’hôte",
  "凭据类型":
    "Type d’identifiant",
  "提交接入请求":
    "Soumettre la demande d’intégration",
  "用 root 接入新服务器":
    "Intégrer un nouveau serveur avec root",
  "私钥":
    "Clé privée",
  "私钥口令（没有就留空）":
    "Phrase de passe de la clé (vide s’il n’y en a pas)",
  "选一条已有的凭据":
    "Choisir un identifiant existant",
  "面板用这里填的 root 密码或私钥登录一次：建专用账号 hostower（免密 sudo）、写入面板为它新生成的密钥，之后就用这个账号连接。填的内容只用这一次，不保存；提交后要你在网页上当场验证并批准，10 分钟内没批准就作废。":
    "Le panneau se connecte une seule fois avec le mot de passe root ou la clé saisis ici : il crée un compte dédié hostower (sudo sans mot de passe), installe une clé que le panneau génère pour lui, puis se connecte avec ce compte. Ce que vous saisissez ne sert qu’une fois et n’est jamais enregistré ; après envoi, vous devez vérifier votre identité et approuver sur la page web, et la demande expire faute d’approbation sous 10 minutes.",
  "本机直连": "Local (sans SSH)",
  "经 SSH 连回这台机器：地址只能是 127.0.0.1 或 localhost（可以带端口）。选一条能免密 sudo 的账号的凭据，就能管防火墙和站点；随时可以改回本机直连。":
    "Connexion à cette même machine via SSH : l’adresse doit être 127.0.0.1 ou localhost (port autorisé). Choisissez l’identifiant d’un compte avec sudo sans mot de passe pour gérer le pare-feu et les sites ; vous pouvez revenir à tout moment à la connexion locale.",
  "主机已更新": "Hôte mis à jour",
  "主机已添加": "Hôte ajouté",
  "编辑主机 {name}": "Modifier l'hôte {name}",
  "添加主机": "Ajouter un hôte",
  "取消": "Annuler",
  "保存": "Enregistrer",
  "添加": "Ajouter",
  "名称": "Nom",
  "地址": "Adresse",
  "192.0.2.10 或 192.0.2.10:2222": "192.0.2.10 ou 192.0.2.10:2222",
  "连接方式": "Connexion",
  "模拟主机": "Hôte simulé",
  "塔台 → 主机": "tour → hôte",
  "仅开发模式": "mode développement uniquement",
  "敏感度": "Sensibilité",
  "低": "Faible",
  "普通": "Normale",
  "高": "Élevée",
  "写操作自动升一级": "les écritures montent d'un niveau de risque",
  "SSH 凭据": "Identifiant SSH",
  "还没有凭据。先到“设置 → SSH 凭据”添加一条，再回来选。": "Aucun identifiant pour l'instant. Ajoutez-en un dans Paramètres → Identifiants SSH, puis revenez le choisir.",
  "没有配置主密钥，凭据功能不可用（见“设置”页的说明）。": "Aucune clé maîtresse n'est configurée, les identifiants sont donc indisponibles (voir les explications de la page Paramètres).",
  "标签": "Étiquettes",
  "输入后按回车新建，例如 web": "Saisissez puis appuyez sur Entrée pour ajouter, p. ex. web",
  "分组按标签自动匹配：带": "Les groupes correspondent automatiquement par étiquette : les hôtes étiquetés",
  "标签的主机会进入选择器是": "rejoignent les groupes dont le sélecteur est",
  "的分组。": ".",
};

export default dict;
