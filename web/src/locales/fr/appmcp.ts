// 法文词典：一键接入 Hostower 的 MCP（pages/AppMCP.tsx）。
const dict: Record<string, string> = {
  "连接到 Hostower": "Connecter à Hostower",
  "连接到 Hostower：让它通过 MCP 查看主机、提交请求": "Connecter à Hostower : lui permettre de consulter les hôtes et de soumettre des demandes via MCP",
  "把 {name} 接入 Hostower": "Connecter {name} à Hostower",
  "面板给它签发一个 MCP 令牌，把 Hostower 的地址写进它的配置、令牌写进只有登录账号能读的文件，最后试连一次。之后它能查看主机、提交请求：每条命令照常判级，按主机的档位决定要不要等你批准，L3 永远要你当场验证。令牌不会显示出来，也不会出现在命令和审计里。": "Le panneau lui délivre un jeton MCP, écrit l’adresse de Hostower dans sa configuration et le jeton dans un fichier lisible seulement par le compte de connexion, puis essaie une fois la connexion. Ensuite il peut consulter les hôtes et soumettre des demandes : chaque commande est classée comme d’habitude, le mode d'approbation de l’hôte décide s’il attend votre approbation, et L3 exige toujours une vérification sur le moment. Le jeton n’est jamais affiché et n’apparaît ni dans les commandes ni dans le journal d’audit.",
  "现在的状态": "État actuel",
  "已接入，令牌 {name}": "Connecté, jeton {name}",
  "还没接入": "Pas connecté",
  "重新接入（换一个新令牌）": "Reconnecter (nouveau jeton)",
  "断开": "Déconnecter",
  "令牌有效期": "Validité du jeton",
  "到期后它就连不上了，到时候再接入一次。接入要先验证身份。": "À l’expiration il ne peut plus se connecter ; reconnectez-le alors. La connexion demande de vérifier votre identité.",
  "断开会马上吊销令牌，再提交一个请求把它配置里的 Hostower 和存着的令牌删掉。": "La déconnexion révoque tout de suite le jeton, puis soumet une demande qui retire Hostower et le jeton enregistré de sa configuration.",
  "要不要等你批准由主机的档位决定，在 ": "L’attente de votre approbation dépend du mode d'approbation de l’hôte, réglé dans ",
  "设置 → 安全 → 主机的档位": "Paramètres → Sécurité → Modes d'approbation des hôtes",
  " 里改。": ".",
  "要执行的命令": "Commande à exécuter",
  "接入": "Connecter",
  "重新接入": "Reconnecter",
};

export default dict;
