// fr 词典：WireGuard 的服务端文字，以及卸载 Tailscale。
const dict: Record<string, string> = {
  "会打印 WireGuard 的私钥":
    "Afficherait la clé privée WireGuard",
  "参数要到运行时才确定，无法确认不会打印 WireGuard 的私钥":
    "Les arguments ne sont connus qu’à l’exécution : impossible de confirmer que la clé privée WireGuard n’est pas affichée",
  "生成新的 WireGuard 密钥":
    "Génère une nouvelle clé WireGuard",
  "改变这台主机的 WireGuard 组网（影响它能被谁连上）":
    "Modifier le réseau WireGuard de cet hôte (change qui peut s’y connecter)",
  "在 {a} 上新建 WireGuard 网卡 {b}":
    "Créer l’interface WireGuard {b} sur {a}",
  "删除 {a} 上的 WireGuard 网卡 {b}":
    "Supprimer l’interface WireGuard {b} sur {a}",
  "启用 {a} 上的 WireGuard 网卡 {b}":
    "Activer l’interface WireGuard {b} sur {a}",
  "停用 {a} 上的 WireGuard 网卡 {b}":
    "Désactiver l’interface WireGuard {b} sur {a}",
  "修改 {a} 上 WireGuard 网卡 {b} 的对端":
    "Modifier les pairs de l’interface WireGuard {b} sur {a}",
  "删除 {a} 上 WireGuard 网卡 {b} 的一个对端":
    "Retirer un pair de l’interface WireGuard {b} sur {a}",
  "在 {a} 上卸载 WireGuard":
    "Désinstaller WireGuard de {a}",
  "用 WireGuard 连接 {a} 和 {b}":
    "Connecter {a} et {b} avec WireGuard",
  "在 {a} 上卸载 Tailscale":
    "Désinstaller Tailscale de {a}",
  "请选另一台主机":
    "Choisissez un autre hôte",
  "两边都没写公网地址：至少要有一台能被对方直接连到":
    "Aucune adresse publique d’un côté comme de l’autre : au moins un hôte doit être joignable directement par l’autre",
  "{a} 不是带前缀长度的地址（例如 192.0.2.1/24）":
    "{a} n’est pas une adresse avec longueur de préfixe (par exemple 192.0.2.1/24)",
  "对方地址 {a} 要写成“地址:端口”，例如 203.0.113.5:51820":
    "L’adresse du pair {a} doit s’écrire « adresse:port », par exemple 203.0.113.5:51820",
  "对方地址 {a} 里的主机名不合法":
    "Le nom d’hôte de l’adresse du pair {a} n’est pas valide",
  "对端的公钥不对：应该是 44 个字符、以 = 结尾的一串（在对方设备上用 wg pubkey 得到）":
    "Clé publique du pair invalide : elle doit faire 44 caractères et se terminer par = (obtenez-la avec wg pubkey sur l’autre appareil)",
  "对端的名字只能用字母、数字、点、下划线和连字符，最长 63 个字符":
    "Le nom d’un pair ne peut contenir que des lettres, des chiffres, des points, des tirets bas et des tirets, et compte au plus 63 caractères",
  "保活间隔要在 0 到 65535 秒之间":
    "L’intervalle de keepalive doit être compris entre 0 et 65535 secondes",
  "要填 1 到 32 个允许的地址（通常是对方在隧道里的地址，例如 192.0.2.2/32）":
    "Saisissez de 1 à 32 adresses autorisées (en général l’adresse du pair dans le tunnel, par exemple 192.0.2.2/32)",
  "没有这块 WireGuard 网卡：{a}":
    "Aucune interface WireGuard de ce nom : {a}",
  "网卡 {a} 不是 Hostower 建的，只能看状态和启停":
    "L’interface {a} n’a pas été créée par Hostower : vous pouvez seulement voir son état, l’activer ou la désactiver",
  "Hostower 就是经网卡 {a} 连到这台主机的：停用或删除会把它自己断在外面。先把这台主机的地址改成不经过这块网卡的，再来操作":
    "Hostower se connecte à cet hôte via l’interface {a} : la désactiver ou la supprimer lui couperait son propre accès. Remplacez d’abord l’adresse de cet hôte par une adresse qui ne passe pas par cette interface, puis réessayez",
  "管不了 WireGuard":
    "Impossible de gérer WireGuard",
  "登录账号不是 root，也没有 sudo：管不了 WireGuard":
    "Le compte de connexion n’est pas root et n’a pas sudo : impossible de gérer WireGuard",
  "这台主机没有装 WireGuard 工具":
    "Les outils WireGuard ne sont pas installés sur cet hôte",
  "这台主机的系统不支持一键卸载，请在主机上自己卸载 wireguard-tools":
    "La désinstallation en un clic n’est pas prise en charge sur ce système ; désinstallez wireguard-tools vous-même sur l’hôte",
  "网卡名只能用字母、数字和 _=+.-，最长 15 个字符，例如 wg0":
    "Le nom d’une interface ne peut contenir que des lettres, des chiffres et _=+.-, et compte au plus 15 caractères, par exemple wg0",
  "这台主机还没有装 WireGuard":
    "WireGuard n’est pas encore installé sur cet hôte",
  "网卡 {a} 已经在运行了":
    "L’interface {a} est déjà active",
  "网卡 {a} 不是用 {b} 下的配置启动的，Hostower 不知道怎么启用它":
    "L’interface {a} n’a pas été démarrée depuis une configuration de {b} : Hostower ne sait pas comment l’activer",
  "网卡 {a} 没有在运行":
    "L’interface {a} n’est pas active",
  "网卡 {a} 不是 Hostower 建的：页面上只能看状态和启停，配置请在主机上改":
    "L’interface {a} n’a pas été créée par Hostower : ici, vous pouvez seulement voir son état, l’activer ou la désactiver ; modifiez sa configuration sur l’hôte",
  "网卡 {a} 上没有这个对端":
    "L’interface {a} n’a pas ce pair",
  "Hostower 就是经这个对端连到这台主机的：删掉它会把自己断在外面":
    "Hostower se connecte à cet hôte via ce pair : le retirer lui couperait son propre accès",
  "这台主机上已经有网卡 {a} 了，换个名字":
    "Cet hôte a déjà une interface nommée {a} ; choisissez un autre nom",
  "隧道地址的前缀长度不合适：IPv4 用 /8 到 /32（通常 /24），IPv6 用 /48 到 /128（通常 /64）":
    "Longueur de préfixe inadaptée pour l’adresse de tunnel : utilisez /8 à /32 en IPv4 (en général /24) et /48 à /128 en IPv6 (en général /64)",
  "隧道地址要是一个具体的主机地址，例如 192.0.2.1/24（不能是网段本身的地址）":
    "L’adresse de tunnel doit être une adresse d’hôte précise, par exemple 192.0.2.1/24 (pas l’adresse du réseau lui-même)",
  "隧道网段和网卡 {a} 的 {b} 重叠了，换一个网段":
    "Le réseau du tunnel chevauche {b} de l’interface {a} ; choisissez un autre réseau",
  "监听端口要在 1 到 65535 之间（通常用 51820）":
    "Le port d’écoute doit être compris entre 1 et 65535 (en général 51820)",
  "端口 {a} 已经被网卡 {b} 用了":
    "Le port {a} est déjà utilisé par l’interface {b}",
  "这台主机的系统不支持一键安装 WireGuard，请在主机上自己安装 wireguard-tools":
    "L’installation en un clic de WireGuard n’est pas prise en charge sur ce système ; installez wireguard-tools vous-même sur l’hôte",
  "这是网卡 {a} 自己的公钥，不能加成对端":
    "C’est la clé publique de l’interface {a} elle-même : elle ne peut pas être ajoutée comme pair",
  "允许的地址 {a} 和对端 {b} 的 {c} 重叠了：同一个地址只能交给一个对端":
    "L’adresse autorisée {a} chevauche {c} du pair {b} : une adresse ne peut appartenir qu’à un seul pair",
  "Hostower 就是经这个对端连到这台主机的：改掉它允许的地址会把自己断在外面":
    "Hostower se connecte à cet hôte via ce pair : modifier ses adresses autorisées lui couperait son propre accès",
  "网卡 {a} 还没有隧道地址":
    "L’interface {a} n’a pas encore d’adresse de tunnel",
  "读不到 {a} 上网卡 {b} 的公钥：网卡要在运行，才能读到公钥":
    "Impossible de lire la clé publique de l’interface {b} sur {a} : l’interface doit être active pour que sa clé publique soit lisible",
  "Hostower 就是经 Tailscale 连到这台主机的：卸载会把它自己断在外面。先把这台主机的地址改成不经过 Tailscale 的，再来操作":
    "Hostower se connecte à cet hôte via Tailscale : le désinstaller lui couperait son propre accès. Remplacez d’abord l’adresse de cet hôte par une adresse qui ne passe pas par Tailscale, puis réessayez",
  "这台主机的系统不支持一键卸载 Tailscale，请按 Tailscale 官网的说明卸载":
    "La désinstallation en un clic de Tailscale n’est pas prise en charge sur ce système ; suivez les instructions du site de Tailscale",
  "在 {a} 上卸载 Caddy":
    "Désinstaller Caddy de {a}",
  "在 {a} 上卸载 Nginx":
    "Désinstaller Nginx de {a}",
  "从 {a} 测线路":
    "Tester les lignes depuis {a}",
  "从 {a} 测到 {b} 的线路":
    "Tester les lignes de {a} vers {b}",
  "你正经站点 {a} 访问面板：卸载 {b} 后面板会打不开。先改用别的地址访问面板，再来操作":
    "Vous accédez au panneau par le site {a} : après la désinstallation de {b}, le panneau ne s’ouvrira plus. Ouvrez d’abord le panneau par une autre adresse, puis réessayez",
  "登录账号不是 root，也没有 sudo：卸载不了 Caddy":
    "Le compte de connexion n’est pas root et n’a pas sudo : impossible de désinstaller Caddy",
  "登录账号不是 root，也没有 sudo：卸载不了 Nginx":
    "Le compte de connexion n’est pas root et n’a pas sudo : impossible de désinstaller Nginx",
  "这台主机的系统不支持一键卸载 Caddy，请在主机上自己卸载":
    "La désinstallation en un clic de Caddy n’est pas prise en charge sur ce système ; désinstallez-le vous-même sur l’hôte",
  "这台主机的系统不支持一键卸载 Nginx，请在主机上自己卸载":
    "La désinstallation en un clic de Nginx n’est pas prise en charge sur ce système ; désinstallez-le vous-même sur l’hôte",
  "要测 1 到 6 个地址":
    "Testez de 1 à 6 adresses",
  "线路测试的地址 {a} 不是 IP 地址":
    "L’adresse de test de ligne {a} n’est pas une adresse IP",
  "线路只能是 IPv4、IPv6 或隧道":
    "Une ligne ne peut être qu’IPv4, IPv6 ou le tunnel",
  "地址 {a} 和线路类型对不上":
    "L’adresse {a} ne correspond pas au type de ligne",
};

export default dict;
