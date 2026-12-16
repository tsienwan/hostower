// fr 词典：统一登录（Authelia）：应用目录的说明、服务端的提示。
const dict: Record<string, string> = {
  "先把 {a} 更新到目录里的版本（{b}）再改设置：新版本带了 Hostower 的登录界面":
    "Mettez {a} à jour vers la version du catalogue ({b}) avant de modifier ses réglages : la nouvelle version inclut la page de connexion Hostower",
  "统一登录：用一个账号（密码加动态码，或 Passkey）登录面板和各个应用。":
    "Connexion unifiée : un seul compte (mot de passe et code à usage unique, ou passkey) pour le panneau et vos applications.",
  "支持 OIDC 的应用直接用它登录；不支持的（比如 3x-ui），在“网络”页的站点上打开“需要登录”，由反向代理先问它。登录要求、Passkey 和接入的应用都在“已安装”里点“配置”管理。会话、存储、签名用的密钥在第一次启动时自动生成，存在实例目录的 config 里；主人的密码来自应用密钥。":
    "Les applications compatibles OIDC se connectent directement par lui ; pour les autres (comme 3x-ui), activez « Connexion requise » sur le site dans l’onglet Réseau et le proxy inverse l’interroge d’abord. L’exigence de connexion, les passkeys et les applications connectées se gèrent depuis « Installées » → « Configurer ». Les clés de session, de stockage et de signature sont générées au premier démarrage et rangées dans le dossier config de l’instance ; le mot de passe du propriétaire vient d’un secret d’application.",
  "登录页的域名":
    "Domaine de la page de connexion",
  "例如 auth.example.com。要接入的站点都要在它的上一级域名（example.com）下面，登录状态才能通用。这个域名要在“网络”页加一个反向代理站点指过来。":
    "Par exemple auth.example.com. Les sites qui l’utilisent doivent être sous son domaine parent (example.com) pour partager l’état de connexion. Ajoutez un site en proxy inverse pour ce domaine dans l’onglet Réseau.",
  "反向代理和它在同一台主机上时用 127.0.0.1；入口在别的主机上（经 Tailscale 或 WireGuard 转过来）时选这台主机的隧道地址，端口只在隧道里能连到。": "Utilisez 127.0.0.1 quand le proxy inverse est sur le même hôte ; quand l’entrée est sur un autre hôte (transfert par Tailscale ou WireGuard), choisissez l’adresse de tunnel de cet hôte : le port n’est joignable que par le tunnel.",
  "邮箱":
    "E-mail",
  "用来识别你；面板用 Authelia 登录时，“允许的账号”填这个邮箱。不会往这里发邮件。":
    "Sert à vous identifier ; quand le panneau se connecte via Authelia, indiquez cette adresse dans « Comptes autorisés ». Aucun e-mail n’y est envoyé.",
  "登录密码":
    "Mot de passe de connexion",
  "每次启动都按它重新生成密码的摘要：要改密码，在“修改设置”里换一个应用密钥。动态码和 Passkey 不受影响。":
    "Le hachage du mot de passe est régénéré à chaque démarrage : pour changer de mot de passe, choisissez un autre secret d’application dans « Modifier les réglages ». Les codes à usage unique et les passkeys ne sont pas touchés.",
  "用户名和邮箱是安装时填的，密码是选的应用密钥。":
    "Le nom d’utilisateur et l’e-mail sont ceux saisis à l’installation ; le mot de passe est le secret d’application choisi.",
  "在“网络”页给登录页的域名加一个反向代理站点（HTTPS），转到这个实例的端口；入口在别的主机上时转到这台主机的 Tailscale 地址。":
    "Dans l’onglet Réseau, ajoutez un site en proxy inverse (HTTPS) pour le domaine de connexion vers le port de cette instance ; si l’entrée est un autre hôte, visez l’adresse Tailscale de cet hôte.",
  "用浏览器打开登录页的域名，用户名加密码登录，再在“设置”里绑定动态码和 Passkey。绑定时要输的验证码不发邮件，写在容器里的 /config/notification.txt：这个文件只有 root 能读，在主机的终端里运行 `sudo docker exec {a} cat /config/notification.txt` 查看。":
    "Ouvrez le domaine de connexion dans un navigateur, connectez-vous avec nom d’utilisateur et mot de passe, puis ajoutez des codes à usage unique et une passkey dans « Paramètres ». Le code de vérification demandé alors n’est pas envoyé par e-mail : il est écrit dans /config/notification.txt à l’intérieur du conteneur, lisible seulement par root ; affichez-le en exécutant `sudo docker exec {a} cat /config/notification.txt` dans un terminal de l’hôte.",
  "在“已安装”里点“配置”：选登录要求、要不要用 Passkey 直接登录、登记接入的应用（OIDC）。":
    "Dans « Installées », cliquez sur « Configurer » : choisissez l’exigence de connexion, si une passkey seule suffit, et enregistrez les applications connectées (OIDC).",
  "不支持 OIDC 的应用：在“网络”页它的站点上打开“需要登录”，填这个实例的地址和端口。":
    "Applications sans OIDC : activez « Connexion requise » sur leur site dans l’onglet Réseau et indiquez l’adresse et le port de cette instance.",
  "用浏览器打开登录页的域名登录。绑定动态码、Passkey 时要输的验证码不发邮件，在主机的终端里运行 sudo docker exec {a} cat /config/notification.txt 查看。":
    "Ouvrez le domaine de connexion dans un navigateur pour vous connecter. Le code de vérification demandé lors de l’ajout d’un code à usage unique ou d’une passkey n’est pas envoyé par e-mail ; affichez-le en exécutant sudo docker exec {a} cat /config/notification.txt dans un terminal de l’hôte.",
  "登录要求只能是两步或一步":
    "L’exigence de connexion ne peut être que deux étapes ou une étape",
  "接入的应用最多 {a} 个":
    "{a} applications connectées au maximum",
  "应用编号 {a} 不合法：小写字母、数字和连字符，2 到 32 个字符":
    "Identifiant client {a} invalide : lettres minuscules, chiffres et tirets, de 2 à 32 caractères",
  "应用编号 {a} 重复了":
    "L’identifiant client {a} est en double",
  "{a}：显示名要 1 到 40 个字，不能有花括号、引号、反斜杠和 $":
    "{a} : le nom affiché doit faire de 1 à 40 caractères, sans accolades, guillemets, barres obliques inverses ni $",
  "{a}：回调地址要有 1 到 {b} 个":
    "{a} : il faut de 1 à {b} adresses de rappel",
  "{a}：回调地址 {b} 不合法：要是 https:// 开头的完整地址，不带 ? 和 #":
    "{a} : l’adresse de rappel {b} est invalide : ce doit être une adresse complète en https:// sans ? ni #",
  "{a}：要选一个应用密钥当客户端密钥":
    "{a} : choisissez un secret d’application comme secret client",
  "{a}：换令牌的方式只能是公开客户端（PKCE）、client_secret_basic 或 client_secret_post":
    "{a} : l’authentification du jeton doit être client public (PKCE), client_secret_basic ou client_secret_post",
  "这个应用没有统一登录的设置":
    "Cette application n’a pas de réglages de connexion unifiée",
  "主机上记下的登录页域名不对：先在“修改设置”里填好它":
    "Le domaine de connexion enregistré sur l’hôte est incorrect : renseignez-le d’abord dans « Modifier les réglages »",
  "跳转站点不需要登录":
    "Les sites de redirection n’ont pas besoin de connexion",
  "需要登录的站点要用域名和 HTTPS：登录状态只在 HTTPS 下、按域名通用":
    "Les sites à connexion requise ont besoin d’un nom de domaine et de HTTPS : l’état de connexion ne fonctionne qu’en HTTPS et se partage par domaine",
  "统一登录服务的端口要在 1 到 65535 之间":
    "Le port de la connexion unifiée doit être entre 1 et 65535",
  "统一登录服务的地址只能是 IPv4 地址或主机名（不带协议、端口和路径）":
    "L’adresse de la connexion unifiée ne peut être qu’une adresse IPv4 ou un nom d’hôte (sans protocole, port ni chemin)",
  "不用登录的路径最多 {a} 个":
    "{a} chemins sans connexion au maximum",
  "不用登录的路径 {a} 不合法：要以 / 开头，只能用字母、数字和 . _ ~ - /":
    "Le chemin sans connexion {a} est invalide : il doit commencer par / et n’utiliser que lettres, chiffres et . _ ~ - /",
  "{a}：不是统一登录服务":
    "{a} : ce n’est pas un service de connexion unifiée",
  "修改统一登录 {a} 的设置":
    "Modifier les réglages de connexion unifiée de {a}",
  "{a} 接入应用的客户端密钥":
    "Secrets clients des applications connectées à {a}",
};

export default dict;
