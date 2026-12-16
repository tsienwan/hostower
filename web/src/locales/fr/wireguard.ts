// fr 词典：WireGuard 卡片，以及 Tailscale 卡片的卸载和使用指南。
const dict: Record<string, string> = {
  "这个地址在 Docker 默认使用的网段里（172.17～172.31 开头），可能和这台主机上的容器网络冲突，建议换成 10 开头的私有地址。": "Cette adresse est dans la plage utilisée par défaut par Docker (commençant par 172.17–172.31) et peut entrer en conflit avec les réseaux de conteneurs de cet hôte. Préférez une adresse privée commençant par 10.",
  "在 {host} 上新建 WireGuard 网卡":
    "Créer une interface WireGuard sur {host}",
  "在 {host} 上安装 WireGuard 并新建网卡":
    "Installer WireGuard sur {host} et créer une interface",
  "这台主机还没有 WireGuard 工具：会先用系统的包管理器安装 wireguard-tools。":
    "Cet hôte n’a pas encore les outils WireGuard : wireguard-tools sera d’abord installé avec le gestionnaire de paquets du système.",
  "网卡名":
    "Nom de l’interface",
  "这台主机在隧道里的地址":
    "Adresse de cet hôte dans le tunnel",
  "监听端口（UDP）":
    "Port d’écoute (UDP)",
  "隧道地址用私有网段，几台主机用同一个网段里不同的地址（例如这台 .1、下一台 .2）。已经看过的主机的网卡会被避开。":
    "Utilisez un réseau privé pour les adresses de tunnel, avec une adresse différente du même réseau pour chaque hôte (par exemple .1 pour celui-ci, .2 pour le suivant). Les interfaces des hôtes déjà consultés sont évitées.",
  "在防火墙（{tool}）上放行 {port}/udp":
    "Autoriser {port}/udp dans le pare-feu ({tool})",
  "这台主机没有启用 ufw 或 firewalld，不用另外放行。":
    "Ni ufw ni firewalld n’est actif sur cet hôte : rien d’autre à ouvrir.",
  "云服务商的安全组（防火墙）也要放行这个 UDP 端口，否则对方连不进来。只由这台主机去连别人时可以不放行。":
    "Le groupe de sécurité (pare-feu) du fournisseur cloud doit aussi autoriser ce port UDP, sinon les pairs ne pourront pas se connecter. Si cet hôte se connecte seulement vers les autres, vous pouvez le laisser fermé.",
  "私钥由主机自己生成，存在 /etc/wireguard 里只有 root 能读，不会出现在命令、请求、审计和页面上。这是高危操作，批准时要重新验证身份。":
    "La clé privée est générée sur l’hôte lui-même et stockée dans /etc/wireguard, lisible par root seulement ; elle n’apparaît jamais dans les commandes, les demandes, l’audit ni sur cette page. C’est une opération à haut risque : l’approbation exige de revérifier votre identité.",
  "修改网卡 {iface} 的对端":
    "Modifier un pair de l’interface {iface}",
  "给网卡 {iface} 添加对端":
    "Ajouter un pair à l’interface {iface}",
  "名字（可不填）":
    "Nom (facultatif)",
  "例如 laptop":
    "p. ex. laptop",
  "对方的公钥":
    "Clé publique du pair",
  "公钥是 44 个字符、以 = 结尾的一串。":
    "Une clé publique fait 44 caractères et se termine par =.",
  "在对方的 WireGuard 客户端里新建隧道后能看到它的公钥；不要填私钥。":
    "Créez un tunnel dans le client WireGuard du pair pour voir sa clé publique. Ne saisissez jamais la clé privée.",
  "允许的地址":
    "Adresses autorisées",
  "对方在隧道里的地址（一台设备写 /32）。对方背后还有要访问的网段时一起写上，用逗号隔开，会顺带加上路由。":
    "Adresse du pair dans le tunnel (/32 pour un seul appareil). S’il y a derrière le pair des réseaux à joindre, ajoutez-les séparés par des virgules ; les routes correspondantes sont ajoutées.",
  "对方的公网地址（可不填）":
    "Adresse publique du pair (facultatif)",
  "手机、家里的电脑这类没有固定公网地址的设备不用填，等它来连。":
    "Laissez vide pour les appareils sans adresse publique fixe, comme un téléphone ou un ordinateur à la maison : ce sont eux qui se connectent.",
  "保活间隔（秒）":
    "Keepalive (secondes)",
  "0 表示不发。在 NAT 后面的一方填 25。":
    "0 le désactive. Mettez 25 du côté qui est derrière un NAT.",
  "加上以后，拿着这把公钥对应私钥的设备就能经隧道连到这台主机。这是高危操作，批准时要重新验证身份。":
    "Une fois ajouté, l’appareil qui détient la clé privée correspondant à cette clé publique peut joindre cet hôte par le tunnel. C’est une opération à haut risque : l’approbation exige de revérifier votre identité.",
  "用 WireGuard 连接 {host} 和另一台主机":
    "Connecter {host} à un autre hôte avec WireGuard",
  "另一台主机":
    "Autre hôte",
  "选一台主机":
    "Choisir un hôte",
  "正在读取那台主机的 WireGuard 网卡…":
    "Lecture des interfaces WireGuard de cet hôte…",
  "{host} 上还没有 Hostower 建的 WireGuard 网卡：先到它的网络页新建一块（地址用和 {addr} 同一网段里的另一个），再回来连接。":
    "{host} n’a pas encore d’interface WireGuard créée par Hostower : créez-en d’abord une sur sa page Réseau (avec une autre adresse du même réseau que {addr}), puis revenez pour connecter.",
  "打开 {host} 的网络页":
    "Ouvrir la page Réseau de {host}",
  "那台主机的网卡":
    "Interface sur cet hôte",
  "这块网卡没有在运行，读不到它的公钥：先在那台主机上启用它。":
    "Cette interface n’est pas active, sa clé publique est donc illisible : activez-la d’abord sur cet hôte.",
  "两台已经连着了：再提交会按下面的地址更新两边的设置。":
    "Les deux hôtes sont déjà connectés : soumettre de nouveau met à jour les deux côtés avec les adresses ci-dessous.",
  "{host} 的公网地址":
    "Adresse publique de {host}",
  "{other} 用它连过来；端口不写就用网卡的 {port}。":
    "{other} l’utilise pour se connecter ici ; sans port, celui de l’interface ({port}) est utilisé.",
  "{other} 用它连过去；端口不写就用网卡的 {port}。":
    "{other} l’utilise pour se connecter là-bas ; sans port, celui de l’interface ({port}) est utilisé.",
  "至少写一边。一边在 NAT 后面（没有公网地址）时只写另一边，由它主动连过去并保持连接。":
    "Renseignez au moins un côté. Si un côté est derrière un NAT (sans adresse publique), ne renseignez que l’autre : le côté derrière le NAT se connecte et maintient la connexion.",
  "连好以后：{host} 用 {a} 访问 {other}，{other} 用 {b} 访问 {host}。":
    "Une fois connectés, {host} joint {other} à {a}, et {other} joint {host} à {b}.",
  "一个请求同时改两台主机，批准一次。这是高危操作，批准时要重新验证身份。":
    "Une seule demande modifie les deux hôtes et s’approuve une seule fois. C’est une opération à haut risque : l’approbation exige de revérifier votre identité.",
  "<这台主机的公网地址>":
    "<adresse publique de cet hôte>",
  "<客户端自己生成的私钥，不要发给任何人>":
    "<clé privée générée par le client ; ne la communiquez à personne>",
  "<给它的隧道地址，例如 {ex}>":
    "<son adresse de tunnel, par exemple {ex}>",
  "<网卡运行后才有>":
    "<disponible une fois l’interface active>",
  "使用指南":
    "Guide",
  "把两台主机连起来":
    "Connecter deux hôtes",
  "在这台主机上点“新建网卡”：给它一个隧道地址（例如 {ex}）和监听端口（默认 51820/udp）。没装 WireGuard 会顺带装上。":
    "Sur cet hôte, cliquez sur « Créer une interface » : donnez-lui une adresse de tunnel (par exemple {ex}) et un port d’écoute (51820/udp par défaut). WireGuard est installé au passage si nécessaire.",
  "到另一台主机的网络页也新建一块网卡，地址用同一网段里的另一个（例如 {ex}）。":
    "Sur la page Réseau de l’autre hôte, créez aussi une interface, avec une autre adresse du même réseau (par exemple {ex}).",
  "回到任意一台，在网卡上点“连接另一台主机”，选那台主机，填两边的公网地址（至少一边要能被直接连到）。一个请求改两台，批准一次。":
    "Sur l’un ou l’autre hôte, cliquez sur « Connecter un autre hôte » sur l’interface, choisissez l’autre hôte et renseignez les deux adresses publiques (au moins un côté doit être joignable directement). Une seule demande modifie les deux hôtes et s’approuve une seule fois.",
  "监听端口要在防火墙和云服务商的安全组里放行 UDP。新建网卡时可以顺带在 ufw / firewalld 上放行。":
    "Autorisez le port d’écoute en UDP dans le pare-feu et dans le groupe de sécurité du fournisseur cloud. À la création de l’interface, vous pouvez l’ouvrir en même temps dans ufw / firewalld.",
  "连上以后对端的“最近握手”会刷新。之后访问对方时用它的隧道地址；只监听隧道地址的服务不会暴露到公网。在这台主机上添加站点时，“转发到哪里”也可以选对方的隧道地址。":
    "Une fois connecté, la « Dernière poignée de main » du pair se met à jour. Joignez ensuite l’autre hôte à son adresse de tunnel ; les services qui n’écoutent que sur les adresses de tunnel ne sont pas exposés à Internet. En ajoutant un site sur cet hôte, vous pouvez aussi choisir l’adresse de tunnel de l’autre hôte dans « Rediriger vers ».",
  "接入手机或电脑":
    "Connecter un téléphone ou un ordinateur",
  "在设备上装 WireGuard 客户端，新建一个空白隧道：客户端会自己生成密钥对，私钥不离开设备。":
    "Installez le client WireGuard sur l’appareil et créez un tunnel vide : le client génère lui-même sa paire de clés, et la clé privée ne quitte jamais l’appareil.",
  "在这里点网卡上的“添加对端”，填设备的公钥，允许的地址填给它的隧道地址（一台设备写 /32），公网地址不用填。":
    "Ici, cliquez sur « Ajouter un pair » sur l’interface, saisissez la clé publique de l’appareil, indiquez comme adresse autorisée son adresse de tunnel (/32 pour un appareil) et laissez l’adresse publique vide.",
  "在设备上按下面的模板填好其余几项（尖括号里的换成实际的值），连接后在这里看到握手就通了。":
    "Sur l’appareil, complétez le reste d’après le modèle ci-dessous (remplacez les parties entre chevrons par les vraies valeurs). Dès qu’une poignée de main apparaît ici, la connexion fonctionne.",
  "新建网卡后这里会给出客户端配置模板。":
    "Un modèle de configuration client apparaît ici une fois l’interface créée.",
  "模板里的 AllowedIPs 只走隧道网段；不要改成 0.0.0.0/0 当作上网代理：WireGuard 的流量特征明显，跨境容易被识别和限速。":
    "Dans le modèle, AllowedIPs ne fait passer que le réseau du tunnel. Ne le remplacez pas par 0.0.0.0/0 pour en faire un proxy Internet : le trafic WireGuard est facile à reconnaître et souvent identifié et bridé aux frontières.",
  "已经手动配好的网卡":
    "Interfaces configurées à la main",
  "/etc/wireguard 里自己写的配置也会列出来，可以看状态、启用和停用；配置和对端请在主机上改，Hostower 不改它们，也不读里面的私钥。":
    "Les configurations que vous avez écrites vous-même dans /etc/wireguard sont aussi listées : vous pouvez voir leur état, les activer et les désactiver. Modifiez leur configuration et leurs pairs sur l’hôte ; Hostower ne les modifie pas et ne lit pas les clés privées qu’elles contiennent.",
  "还没有对端：用“连接另一台主机”或“添加对端”加一个。":
    "Aucun pair pour l’instant : ajoutez-en un avec « Connecter un autre hôte » ou « Ajouter un pair ».",
  "没有在运行，读不到对端。":
    "Inactive : impossible de lire ses pairs.",
  "对端":
    "Pair",
  "公网地址":
    "Adresse publique",
  "最近握手":
    "Dernière poignée de main",
  "收 / 发":
    "Reçu / envoyé",
  "（没有名字）":
    "(sans nom)",
  "等对方来连":
    "Attend le pair",
  "从未":
    "Jamais",
  "修改":
    "Modifier",
  "WireGuard（点对点加密隧道）":
    "WireGuard (tunnels chiffrés point à point)",
  "正在执行…":
    "Exécution…",
  "新建网卡":
    "Créer une interface",
  "安装并新建网卡":
    "Installer et créer une interface",
  "Hostower 就是经 WireGuard 连到这台主机的，卸载会把它自己断在外面":
    "Hostower se connecte à cet hôte via WireGuard : le désinstaller lui couperait son propre accès",
  "在主机之间（或主机和你的手机、电脑之间）搭加密隧道：每台有一个隧道地址，互相访问不用把服务端口对公网开放。不依赖第三方服务；私钥由主机自己生成、不离开主机。改动都是高危操作，批准时要重新验证身份。":
    "Crée des tunnels chiffrés entre hôtes (ou entre un hôte et votre téléphone ou ordinateur) : chacun reçoit une adresse de tunnel, et ils peuvent se joindre sans exposer de ports de service à Internet. Aucun service tiers n’intervient ; les clés privées sont générées sur l’hôte et ne le quittent jamais. Toute modification est une opération à haut risque : l’approbation exige de revérifier votre identité.",
  "这台主机的系统不支持一键安装 WireGuard，请在主机上自己安装 wireguard-tools。":
    "L’installation en un clic de WireGuard n’est pas prise en charge sur ce système ; installez wireguard-tools vous-même sur l’hôte.",
  "开机不会自动启用":
    "Non activée au démarrage",
  "手动配置":
    "Configurée à la main",
  "Hostower 经它连接":
    "Hostower passe par elle",
  "连接另一台主机":
    "Connecter un autre hôte",
  "添加对端":
    "Ajouter un pair",
  "Hostower 就是经这块网卡连到这台主机的，停用会把它自己断在外面":
    "Hostower se connecte à cet hôte via cette interface : la désactiver lui couperait son propre accès",
  "停用":
    "Désactiver",
  "删除网卡":
    "Supprimer l’interface",
  "隧道地址":
    "Adresse de tunnel",
  "公钥":
    "Clé publique",
  "启用 {host} 上的网卡 {iface}":
    "Activer l’interface {iface} sur {host}",
  "用 wg-quick 启用这块网卡，并设成开机自动启用。":
    "Monte cette interface avec wg-quick et l’active au démarrage.",
  "停用 {host} 上的网卡 {iface}":
    "Désactiver l’interface {iface} sur {host}",
  "停用后经这块网卡的连接都会断开，开机也不再自动启用。配置和私钥留着，随时可以重新启用。":
    "Toutes les connexions qui passent par cette interface sont coupées, et elle n’est plus activée au démarrage. Sa configuration et sa clé privée sont conservées : vous pouvez la réactiver à tout moment.",
  "删除 {host} 上的网卡 {iface}":
    "Supprimer l’interface {iface} sur {host}",
  "停用这块网卡，并删除它的配置和私钥。对端那边的设置不会自动删，要到对方那里把这台主机删掉。私钥删了就找不回来，重新建的网卡会是新的公钥。":
    "Désactive cette interface et supprime sa configuration et sa clé privée. Les réglages des pairs ne sont pas supprimés automatiquement : retirez cet hôte de leur côté. Une clé privée supprimée est irrécupérable, et une interface recréée aura une nouvelle clé publique.",
  "从网卡 {iface} 上删除对端 {peer}":
    "Retirer le pair {peer} de l’interface {iface}",
  "删除后那一端就连不进来了，网卡上别的对端不受影响。对方那边的设置不会自动删。":
    "Ce pair ne pourra plus se connecter ; les autres pairs de l’interface ne sont pas concernés. Le réglage côté pair n’est pas supprimé automatiquement.",
  "在 {host} 上卸载 WireGuard":
    "Désinstaller WireGuard de {host}",
  "停用这台主机上所有的 WireGuard 网卡（包括手动配置的），然后卸载 wireguard-tools。":
    "Désactive toutes les interfaces WireGuard de cet hôte (y compris celles configurées à la main), puis désinstalle wireguard-tools.",
  "同时删除 /etc/wireguard 里的所有配置和私钥（删了就找不回来）":
    "Supprimer aussi toutes les configurations et clés privées de /etc/wireguard (irrécupérables)",
  "不删的话，重新安装后网卡和私钥都还在。":
    "Si vous les gardez, les interfaces et les clés privées sont toujours là après une réinstallation.",
  "点“安装”：从 Tailscale 的官方软件源安装并启动服务。":
    "Cliquez sur « Installer » : Tailscale est installé depuis son dépôt officiel et le service est démarré.",
  "点“加入网络”。没有授权密钥就选“在浏览器里登录”：批准后在请求的输出里打开登录链接，用你的 Tailscale 账号登录。想以后不用人登录，到 Tailscale 后台的 Settings → Keys 生成授权密钥，在“凭据”页存成应用密钥再选它。":
    "Cliquez sur « Rejoindre le réseau ». Sans clé d’authentification, choisissez « Connexion dans le navigateur » : après l’approbation, ouvrez le lien de connexion dans la sortie de la demande et connectez-vous avec votre compte Tailscale. Pour éviter la connexion manuelle la prochaine fois, générez une clé d’authentification dans Settings → Keys de la console d’administration Tailscale, enregistrez-la comme secret d’application sur la page « Identifiants », puis choisissez-la.",
  "在别的主机的网络页重复这两步，登录同一个账号：它们会出现在同一个网络里，互相用 100.x 的地址访问。":
    "Répétez ces deux étapes sur la page Réseau des autres hôtes, avec le même compte : ils rejoignent le même réseau et se joignent par leurs adresses 100.x.",
  "想从自己的电脑或手机访问，也在设备上装 Tailscale 客户端、登录同一个账号。":
    "Pour y accéder depuis votre ordinateur ou votre téléphone, installez aussi le client Tailscale sur l’appareil et connectez-vous avec le même compte.",
  "在 Tailscale 后台可以设访问规则（ACL），限定哪些设备能连哪些端口。在另一台主机上添加站点时，“转发到哪里”可以选这台的 Tailscale 地址。":
    "Dans la console d’administration Tailscale, vous pouvez définir des règles d’accès (ACL) qui limitent quels appareils peuvent joindre quels ports. En ajoutant un site sur un autre hôte, vous pouvez choisir l’adresse Tailscale de cet hôte dans « Rediriger vers ».",
  "和 WireGuard 怎么选：主机都有公网地址、只连几台时，WireGuard 更轻、不依赖第三方；有机器在 NAT 后面、设备多、想用名字互相访问时，Tailscale 更省事（它要用 Tailscale 的协调服务器）。":
    "Choisir entre ceci et WireGuard : si tous les hôtes ont une adresse publique et que vous n’en reliez que quelques-uns, WireGuard est plus léger et ne dépend d’aucun tiers. Si certaines machines sont derrière un NAT, si vous avez beaucoup d’appareils ou voulez les joindre par leur nom, Tailscale demande moins d’efforts (il s’appuie sur les serveurs de coordination de Tailscale).",
  "在 {host} 上卸载 Tailscale":
    "Désinstaller Tailscale de {host}",
  "先退出登录（这台设备从 Tailscale 网络里去掉；连不上 Tailscale 的服务器时跳过，之后可以到 Tailscale 后台手动删），再停止服务、卸载软件包，删掉安装时加的软件源和这台设备的状态。":
    "Ferme d’abord la session (retire cet appareil du réseau Tailscale ; étape sautée si les serveurs de Tailscale sont injoignables, auquel cas retirez-le dans la console d’administration Tailscale), puis arrête le service, désinstalle le paquet et supprime le dépôt ajouté à l’installation ainsi que l’état de cet appareil.",
  "经 Tailscale 地址访问这台主机的站点和连接都会断开。":
    "Les sites et connexions qui joignent cet hôte par son adresse Tailscale cesseront de fonctionner.",
  "两台主机没有同一种公网地址（都有 IPv4 或都有 IPv6），测不了线路。":
    "Les deux hôtes n’ont pas d’adresse publique du même type (IPv4 des deux côtés ou IPv6 des deux côtés) : impossible de tester la ligne.",
  "正在测…（约 10 秒）":
    "Test en cours… (environ 10 secondes)",
  "再测一次":
    "Tester à nouveau",
  "测一下走 IPv4 还是 IPv6 更好":
    "Tester si IPv4 ou IPv6 est meilleur",
  "从 {host} 经每种地址 ping {other} 20 次，比较丢包、延迟和抖动。只读，不用批准。":
    "Envoie 20 pings de {host} vers {other} par chaque type d’adresse et compare la perte, la latence et la gigue. Lecture seule, aucune approbation nécessaire.",
  "平均延迟":
    "Latence moy.",
  "最好":
    "Meilleure",
  "不通":
    "Injoignable",
  "隧道@@线路":
    "Tunnel",
  "建议两边都用 {fam} 地址连。":
    "Utilisez des adresses {fam} des deux côtés.",
  "填入 {fam} 地址":
    "Remplir avec les adresses {fam}",
  "延迟和丢包反映的是线路好坏，带宽通常跟着走：丢包少、抖动小的那条传输也更稳。隧道比直连多一点点延迟是加解密的开销，正常。":
    "La latence et la perte reflètent la qualité de la route, et le débit suit généralement : le chemin avec le moins de perte et de gigue transfère aussi plus régulièrement. Le léger surcroît de latence du tunnel par rapport à la connexion directe vient du chiffrement ; c’est normal.",
  "把 {host} 的连接地址从 {old} 改成隧道地址 {next}？之后面板经 WireGuard 连它，它的 SSH 端口可以不再对公网开放。改完会马上验证，连不上就自动改回去。":
    "Remplacer l’adresse de connexion de {host}, {old}, par l’adresse de tunnel {next} ? Le panneau le joindra alors via WireGuard, et son port SSH n’aura plus besoin d’être ouvert sur Internet. Le changement est vérifié aussitôt et annulé automatiquement si l’hôte est injoignable.",
  "已改为经隧道连接 {host}":
    "{host} est désormais joint par le tunnel",
  "经隧道连不上 {host}，已改回原来的地址 {old}：{err}":
    "Impossible de joindre {host} par le tunnel ; retour à l’adresse précédente {old} : {err}",
  "测线路：比较经 IPv4、IPv6 和隧道到 {host} 的延迟和丢包":
    "Tester la ligne : comparer la latence et la perte vers {host} via IPv4, IPv6 et le tunnel",
  "测线路":
    "Tester la ligne",
  "改为经隧道连接 {host}":
    "Joindre {host} par le tunnel",
  "用域名访问这台主机上的服务":
    "Accéder aux services de cet hôte par un nom de domaine",
  "先到域名服务商那里加一条 A 记录（有 IPv6 再加 AAAA），指向这台主机的公网地址。":
    "Chez votre fournisseur DNS, ajoutez un enregistrement A (et AAAA si vous avez IPv6) pointant vers l’adresse publique de cet hôte.",
  "装 Caddy 或 Nginx（每台主机只装一个）。拿不定主意就选 Caddy：证书自动申请、自动续期，不用管。":
    "Installez Caddy ou Nginx (un seul par hôte). En cas de doute, choisissez Caddy : les certificats sont obtenus et renouvelés automatiquement.",
  "在防火墙和云服务商的安全组里放行 80 和 443 端口：申请证书和对外提供 HTTPS 都要用到。":
    "Ouvrez les ports 80 et 443 dans le pare-feu et dans le groupe de sécurité du fournisseur cloud : l’obtention des certificats et le service HTTPS en ont besoin.",
  "点“添加站点”，填域名，选“转发到哪里”：本机端口、静态目录，或者跳转。服务本身只监听 127.0.0.1 就行，不用对外开放。":
    "Cliquez sur « Ajouter un site », saisissez le domaine et choisissez « Rediriger vers » : un port local, un répertoire statique ou une redirection. Le service lui-même peut n’écouter que sur 127.0.0.1, sans être exposé.",
  "打开域名看一下。证书第一次申请要几秒到一分钟；打不开时点站点后面的“看日志”。":
    "Ouvrez le domaine pour vérifier. Le premier certificat prend de quelques secondes à une minute ; si la page ne s’ouvre pas, cliquez sur « Afficher les journaux » à côté du site.",
  "常见用法":
    "Usages courants",
  "转发到别的主机：两台主机用 WireGuard 或 Tailscale 连起来以后，“转发到哪里”可以选对方的隧道地址，对方的服务不用对公网开放。":
    "Rediriger vers un autre hôte : une fois deux hôtes reliés par WireGuard ou Tailscale, « Rediriger vers » peut utiliser l’adresse de tunnel de l’autre hôte, dont le service n’a alors pas besoin d’être ouvert sur Internet.",
  "和别的程序共用 443：比如代理工具要按 SNI 分流时，让它占 443，把不认识的域名转给 Caddy 或 Nginx 监听的另一个端口（例如 8443）。这需要在主机上手动改配置。":
    "Partager le port 443 avec un autre programme : par exemple, quand un outil proxy aiguille selon le SNI, laissez-lui le 443 et faites-lui passer les domaines inconnus vers un autre port écouté par Caddy ou Nginx (par exemple 8443). Cela demande une configuration manuelle sur l’hôte.",
  "Nginx 的证书由 certbot 管：下面的“证书”卡片可以演练续期和手动续期，它每天自动检查两次。":
    "Les certificats Nginx sont gérés par certbot : la carte « Certificats » ci-dessous permet de tester le renouvellement ou de renouveler manuellement, et certbot vérifie automatiquement deux fois par jour.",
  "卸载：点“卸载”会停止服务、删掉软件包，站点随之停止。默认把配置留在主机上，以后重装还能接着用；勾上“连配置一起删”才会删掉配置目录。":
    "Désinstallation : « Désinstaller » arrête le service et supprime le paquet, et les sites s’arrêtent avec lui. Par défaut, la configuration reste sur l’hôte pour qu’une réinstallation la reprenne ; cochez « Supprimer aussi la configuration » pour supprimer le répertoire de configuration.",
  "你正经这台主机上的站点 {addr} 访问面板，卸载后面板会打不开":
    "Vous accédez au panneau par le site {addr} de cet hôte ; après la désinstallation, le panneau ne s’ouvrira plus",
  "卸载 {name}":
    "Désinstaller {name}",
  "在 {host} 上卸载 {name}":
    "Désinstaller {name} de {host}",
  "停止 {name} 并卸载它的软件包。":
    "Arrête {name} et désinstalle son paquet.",
  "你正经站点 {addr} 访问面板：卸载 {name} 后面板会打不开。先改用别的地址访问面板，再来操作。":
    "Vous accédez au panneau par le site {addr} : après la désinstallation de {name}, le panneau ne s’ouvrira plus. Ouvrez d’abord le panneau par une autre adresse, puis réessayez.",
  "这台主机上 Hostower 添加的 {n} 个站点会一起停止服务：{list}":
    "Les {n} sites ajoutés par Hostower sur cet hôte s’arrêteront aussi : {list}",
  "连配置一起删（/etc/caddy 和 Caddy 申请的证书）":
    "Supprimer aussi la configuration (/etc/caddy et les certificats obtenus par Caddy)",
  "连配置一起删（/etc/nginx；certbot 申请的证书留着）":
    "Supprimer aussi la configuration (/etc/nginx ; les certificats obtenus par certbot sont conservés)",
  "不勾时配置留在主机上，以后重新安装还能接着用。":
    "Si la case n’est pas cochée, la configuration reste sur l’hôte et resservira après une réinstallation.",
};

export default dict;
