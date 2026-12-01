// fr 词典：统一登录（Authelia）的设置、站点的“需要登录”。
const dict: Record<string, string> = {
  "面板的访问地址不是 HTTPS（{url}），Authelia 不接受这样的回调地址：先给面板配好 HTTPS 的访问地址，才能接入这个面板。":
    "L’adresse du panneau n’est pas en HTTPS ({url}) et Authelia n’accepte pas une telle adresse de rappel : donnez d’abord au panneau une adresse HTTPS pour le connecter.",
  "没有找到这个实例。":
    "Instance introuvable.",
  "面板的单点登录已经指向 {issuer}":
    "L’authentification unique du panneau pointe désormais vers {issuer}",
  "统一登录：{name}":
    "Connexion unifiée : {name}",
  "这里的设置写进 Authelia 的配置，先在容器里校验，通过才换上并重启它；不通过就保持原样。它决定谁能登录哪些站点和应用，所以按高危操作审批。":
    "Ces réglages sont écrits dans la configuration d’Authelia. Ils sont d’abord validés dans le conteneur, puis appliqués (avec redémarrage) seulement s’ils passent ; sinon rien ne change. Ils décident qui peut se connecter à quels sites et applications : ils sont donc approuvés comme une opération à haut risque.",
  "登录要求":
    "Exigence de connexion",
  "两步：密码加动态码，或密码加 Passkey":
    "Deux étapes : mot de passe et code à usage unique, ou mot de passe et passkey",
  "一步：只用密码，或只用 Passkey":
    "Une étape : mot de passe seul, ou passkey seule",
  "每次登录都要两样东西。密码被钓走了也登不进来。":
    "Chaque connexion demande deux éléments : un mot de passe hameçonné ne suffit pas.",
  "方便，但只靠密码时，密码一旦泄露就能登进所有接入的站点和应用。":
    "Pratique, mais avec un mot de passe seul, une fuite ouvre tous les sites et applications connectés.",
  "允许只用 Passkey 登录（不输用户名和密码）":
    "Autoriser la connexion avec une passkey seule (sans nom d’utilisateur ni mot de passe)",
  "Authelia 把只用 Passkey 算作一步：登录要求是两步时，用 Passkey 登录后还要再输一次密码。":
    "Authelia compte une passkey seule comme une étape : avec deux étapes exigées, vous saisissez encore votre mot de passe après la passkey.",
  "登录要求是一步时，按一下 Passkey 就能登录。":
    "Avec une seule étape exigée, une passkey suffit pour se connecter.",
  "登录要求覆盖的域名":
    "Domaines couverts par l’exigence",
  "{parent} 和它下面的所有子域名。站点要不要先登录，在“网络”页的站点上打开“需要登录”。":
    "{parent} et tous ses sous-domaines. L’obligation de connexion se règle sur chaque site, avec « Connexion requise » dans l’onglet Réseau.",
  "接入的应用（OIDC）":
    "Applications connectées (OIDC)",
  "接入这个面板":
    "Connecter ce panneau",
  "添加应用":
    "Ajouter une application",
  "支持 OIDC 的应用（OpenList、Open WebUI、Portainer、New API 等）在它自己的设置里填下面这些，就能跳到 Authelia 登录。具体字段名和回调地址以应用自己的文档为准。":
    "Les applications compatibles OIDC (OpenList, Open WebUI, Portainer, New API, etc.) se connectent via Authelia une fois les valeurs ci-dessous saisies dans leurs propres réglages. Les noms de champs et adresses de rappel suivent la documentation de chaque application.",
  "签发方（Issuer）":
    "Émetteur (Issuer)",
  "发现文档":
    "Document de découverte",
  "还没有接入的应用。":
    "Aucune application connectée pour l’instant.",
  "客户端编号（Client ID）":
    "Identifiant client (Client ID)",
  "小写字母、数字和连字符，2 到 32 个字符。":
    "Lettres minuscules, chiffres et tirets, de 2 à 32 caractères.",
  "应用怎么证明自己":
    "Authentification de l’application",
  "客户端密钥（client_secret_basic）":
    "Secret client (client_secret_basic)",
  "多数应用":
    "La plupart des applications",
  "客户端密钥（client_secret_post）":
    "Secret client (client_secret_post)",
  "公开客户端（PKCE，不要密钥）":
    "Client public (PKCE, sans secret)",
  "在应用里填同一个值。它在容器里算成摘要再存，主机上不留明文。":
    "Saisissez la même valeur dans l’application. Elle est hachée dans le conteneur avant d’être stockée ; aucun texte en clair ne reste sur l’hôte.",
  "回调地址（一行一个）":
    "Adresses de rappel (une par ligne)",
  "应用的设置页或文档里会给出，要是 https:// 开头的完整地址。":
    "La page de réglages ou la documentation de l’application l’indique ; ce doit être une adresse complète en https://.",
  "把面板的单点登录指向它":
    "Pointer l’authentification unique du panneau vers lui",
  "先提交这里的设置、批准执行，再点“把面板的单点登录指向它”：签发方填 {issuer}，客户端编号 hostower，允许的账号是安装时填的邮箱。原来的登录方式照常可用。":
    "Soumettez d’abord ces réglages et approuvez-les, puis cliquez sur « Pointer l’authentification unique du panneau vers lui » : l’émetteur devient {issuer}, l’identifiant client hostower, et le compte autorisé l’adresse e-mail saisie à l’installation. Vos modes de connexion actuels restent utilisables.",
  "点“预览”，看要执行的命令和风险等级。预览没有任何副作用。":
    "Cliquez sur « Aperçu » pour voir la commande qui sera exécutée et son niveau de risque. L’aperçu n’a aucun effet.",
  "要执行的命令":
    "Commande à exécuter",
  "列出走统一登录的站点":
    "Lister les sites qui utilisent la connexion unifiée",
  "还没有站点打开“需要登录”。":
    "Aucun site n’a encore « Connexion requise » activé.",
  "不用登录的路径":
    "Chemins sans connexion",
  "这几台主机读不到：{hosts}":
    "Impossible de lire ces hôtes : {hosts}",
  "先经统一登录（Authelia {addr}）":
    "Passe d’abord par la connexion unifiée (Authelia {addr})",
  "需要登录":
    "Connexion requise",
  "先经统一登录（Authelia）：没登录的访问会跳到登录页":
    "Passer d’abord par la connexion unifiée (Authelia) : les visiteurs non connectés sont renvoyés vers la page de connexion",
  "要用域名和 HTTPS 才能打开：登录状态只在 HTTPS 下、按域名通用。":
    "Nécessite un nom de domaine et HTTPS : l’état de connexion ne fonctionne qu’en HTTPS et se partage par domaine.",
  "适合自己没有登录、或登录不够安全的应用（比如 3x-ui 的面板）。要先在应用目录装好 Authelia。":
    "Utile pour les applications sans connexion propre ou avec une connexion faible (comme le panneau de 3x-ui). Installez d’abord Authelia depuis le catalogue.",
  "Authelia 在哪里":
    "Où tourne Authelia",
  "每个请求都要先问它一次，放在同一台主机或经 Tailscale 最好。它在别的主机上时，那边的监听地址要是 0.0.0.0。":
    "Chaque requête l’interroge d’abord : le même hôte ou une adresse Tailscale est idéal. S’il tourne sur un autre hôte, son adresse d’écoute là-bas doit être 0.0.0.0.",
  "Authelia 的地址":
    "Adresse d’Authelia",
  "Authelia 的端口":
    "Port d’Authelia",
  "不用登录的路径（一行一个，可不填）":
    "Chemins sans connexion (un par ligne, facultatif)",
  "给客户端或别人用的地址：3x-ui 的订阅链接、OpenList 的 WebDAV 和分享链接等。以 / 结尾的放行它下面的全部；不以 / 结尾的放行它自己和它下面的全部。":
    "Adresses utilisées par des clients ou d’autres personnes : liens d’abonnement de 3x-ui, WebDAV et liens de partage d’OpenList, etc. Un chemin finissant par / laisse passer tout ce qui est dessous ; sans / final, il laisse passer lui-même et tout ce qui est dessous.",
  "这个站点的域名要和 Authelia 登录页的域名在同一个上一级域名下（比如都在 example.com 下），登录状态才能通用。用户信息（Remote-User 等）会转给后面的应用；客户端自己带的同名请求头会被去掉。":
    "Le domaine de ce site doit partager un domaine parent avec la page de connexion d’Authelia (par exemple tous deux sous example.com) pour que l’état de connexion soit partagé. Les informations d’utilisateur (Remote-User, etc.) sont transmises à l’application derrière ; les en-têtes de même nom envoyés par le client sont supprimés.",
  "统一登录：登录要求、Passkey、接入的应用":
    "Connexion unifiée : exigence, passkeys, applications connectées",
  "统一登录":
    "Connexion unifiée",
};

export default dict;
