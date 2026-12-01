// fr 词典：统一登录（Authelia）的登录界面（src/portal）和它的设置。
const dict: Record<string, string> = {
  "欢迎回来":
    "Bon retour",
  "请先验证身份":
    "Vérifiez d’abord votre identité",
  "继续之前，需要确认是你本人。":
    "Avant de continuer, nous devons confirmer que c’est bien vous.",
  "两步验证":
    "Vérification en deux étapes",
  "授权":
    "Autoriser",
  "出了点问题":
    "Un problème est survenu",
  "重试":
    "Réessayer",
  "重置密码":
    "Réinitialiser le mot de passe",
  "这里没有开放自助重置密码。忘记密码时，请联系管理员。":
    "La réinitialisation du mot de passe en libre-service n’est pas disponible ici. Si vous l’avez oublié, contactez votre administrateur.",
  "返回登录":
    "Retour à la connexion",
  "请输入用户名和密码":
    "Saisissez votre nom d’utilisateur et votre mot de passe",
  "用户名或密码不对":
    "Nom d’utilisateur ou mot de passe incorrect",
  "Passkey 登录失败：这个 Passkey 可能没有在这里注册过":
    "Échec de la connexion par passkey : cette passkey n’est peut-être pas enregistrée ici",
  "登录后继续前往 {host}":
    "Connectez-vous pour continuer vers {host}",
  "用你的账号继续":
    "Continuer avec votre compte",
  "用 Passkey 登录":
    "Se connecter avec une passkey",
  "或用密码":
    "ou avec un mot de passe",
  "隐藏密码":
    "Masquer le mot de passe",
  "显示密码":
    "Afficher le mot de passe",
  "大写锁定已打开":
    "Verr. Maj est activé",
  "在这台设备上保持登录":
    "Rester connecté sur cet appareil",
  "正在登录…":
    "Connexion…",
  "继续":
    "Continuer",
  "还没有两步验证":
    "Pas encore de vérification en deux étapes",
  "这里要求两步验证，而 {user} 还没有绑定动态码或 Passkey。先绑定一个，再回来继续。":
    "Une vérification en deux étapes est requise ici, et {user} n’a encore configuré ni code à usage unique ni passkey. Configurez-en un d’abord, puis revenez.",
  "去绑定":
    "Configurer",
  "你好，{user}。再验证一步就好。":
    "Bonjour {user}. Plus qu’une étape.",
  "换一个账号":
    "Utiliser un autre compte",
  "6 位动态码":
    "Code à 6 chiffres",
  "动态码不对或已过期，请看验证器里最新的那一个":
    "Code incorrect ou expiré. Utilisez le plus récent de votre application d’authentification.",
  "输入验证器 App 里的 6 位数字":
    "Saisissez le code à 6 chiffres de votre application d’authentification",
  "用这台设备上的 Passkey 确认是你本人":
    "Confirmez que c’est vous avec une passkey de cet appareil",
  "等待 Passkey…":
    "En attente de la passkey…",
  "用 Passkey 验证":
    "Vérifier avec une passkey",
  "密码不对":
    "Mot de passe incorrect",
  "再输一次密码":
    "Saisissez à nouveau votre mot de passe",
  "你用 Passkey 登录了 {user}。这里要求两步验证，请再输入密码。":
    "Vous vous êtes connecté à {user} avec une passkey. Une vérification en deux étapes est requise ici : saisissez aussi votre mot de passe.",
  "要跳去的地址不在允许的范围内，没有跳转。":
    "L’adresse de destination n’est pas autorisée : aucune redirection.",
  "登录成功":
    "Connecté",
  "正在跳转…":
    "Redirection…",
  "已登录":
    "Vous êtes connecté",
  "你已经以 {user} 的身份登录。可以回到原来的页面，或者关闭这个页面。":
    "Vous êtes connecté en tant que {user}. Revenez à la page d’origine ou fermez celle-ci.",
  "管理两步验证":
    "Gérer la vérification en deux étapes",
  "已退出登录。":
    "Vous êtes déconnecté.",
  "重新登录":
    "Se reconnecter",
  "链接里没有验证码的编号。":
    "Le lien ne contient pas d’identifiant de code.",
  "这个一次性验证码已经作废。":
    "Ce code à usage unique a été révoqué.",
  "作废失败：验证码可能已经用过或过期了。":
    "Échec de la révocation : le code a peut-être déjà servi ou expiré.",
  "作废一次性验证码":
    "Révoquer le code à usage unique",
  "没能确认你的身份":
    "Impossible de confirmer votre identité",
  "没有拿到要跳转的地址":
    "Aucune adresse de redirection n’a été renvoyée",
  "授权 {app}":
    "Autoriser {app}",
  "这个应用请求用你的账号登录，并读取下面这些信息：":
    "Cette application veut vous connecter avec votre compte et lire les informations suivantes :",
  "请再输入一次密码确认":
    "Saisissez à nouveau votre mot de passe pour confirmer",
  "同意":
    "Autoriser",
  "你的唯一标识":
    "Votre identifiant unique",
  "你的名字和用户名":
    "Votre nom et votre nom d’utilisateur",
  "你的邮箱":
    "Votre e-mail",
  "你所在的分组":
    "Vos groupes",
  "在你离开后继续访问":
    "Accès en votre absence",
  "已授权":
    "Autorisé",
  "可以回到原来的设备或应用继续了。":
    "Vous pouvez revenir à l’appareil ou à l’application d’origine pour continuer.",
  "这次授权已经拒绝，可以关闭这个页面。":
    "Cette autorisation a été refusée. Vous pouvez fermer cette page.",
  "{user} 的动态码和 Passkey。绑定或删除之前要先验证一次身份。":
    "Codes à usage unique et passkeys de {user}. Vous vérifierez votre identité avant d’en ajouter ou d’en supprimer.",
  "已绑定，{date} 添加":
    "Configuré, ajouté le {date}",
  "还没有绑定。用手机上的验证器 App（Google Authenticator、1Password 等）生成 6 位数字。":
    "Pas encore configuré. Utilisez une application d’authentification sur votre téléphone (Google Authenticator, 1Password, etc.) pour générer des codes à 6 chiffres.",
  "用指纹、面容或设备密码登录，比密码和动态码更难被钓鱼。":
    "Connectez-vous avec votre empreinte, votre visage ou le code de l’appareil. Plus difficile à hameçonner qu’un mot de passe ou un code.",
  "{date} 添加":
    "Ajoutée le {date}",
  "最近使用 {date}":
    "dernière utilisation le {date}",
  "动态码已绑定。":
    "Les codes à usage unique sont configurés.",
  "删除动态码？":
    "Supprimer les codes à usage unique ?",
  "删除后不能再用动态码登录。如果没有 Passkey，需要两步验证的站点会进不去。":
    "Vous ne pourrez plus vous connecter avec des codes. Sans passkey, les sites qui exigent deux étapes vous seront fermés.",
  "动态码已删除。":
    "Codes à usage unique supprimés.",
  "Passkey 已添加。":
    "Passkey ajoutée.",
  "删除后这个 Passkey 不能再用来登录。设备上保存的那一份可以在系统设置里另外删掉。":
    "Cette passkey ne permettra plus de se connecter. La copie enregistrée sur l’appareil se supprime à part dans ses réglages système.",
  "Passkey 已删除。":
    "Passkey supprimée.",
  "验证码不对，或者已经过期了":
    "Le code est incorrect ou a expiré",
  "先用两步验证确认是你本人。":
    "Confirmez d’abord votre identité avec la vérification en deux étapes.",
  "改用一次性验证码":
    "Utiliser plutôt un code à usage unique",
  "已经发出一个一次性验证码，请把收到的验证码填在下面。":
    "Un code à usage unique a été envoyé. Saisissez-le ci-dessous.",
  "一次性验证码":
    "Code à usage unique",
  "动态码不对，请看验证器里最新的那一个再试":
    "Code incorrect. Réessayez avec le plus récent de votre application d’authentification.",
  "用验证器 App 扫描二维码，再输入它显示的 6 位数字。":
    "Scannez le code QR avec votre application d’authentification, puis saisissez le code à 6 chiffres affiché.",
  "扫不了？手动输入密钥":
    "Impossible de scanner ? Saisissez la clé à la main",
  "给它起个名字":
    "Donnez-lui un nom",
  "方便以后认出是哪台设备，比如“工作电脑”。":
    "Pour reconnaître l’appareil plus tard, par exemple « Portable du travail ».",
  "服务暂时连不上，请检查网络后重试":
    "Service injoignable pour l’instant. Vérifiez votre connexion et réessayez.",
  "尝试次数太多，请 {n} 秒后再试":
    "Trop de tentatives. Réessayez dans {n} secondes.",
  "请求失败（{code}）":
    "Échec de la requête ({code})",
  "登录界面":
    "Page de connexion",
  "Hostower 设计的（分栏）":
    "Design Hostower (deux colonnes)",
  "Authelia 自带的":
    "Page intégrée d’Authelia",
  "只换外观，登录、两步验证和会话都还是 Authelia 在处理。登录页上不显示背后是什么服务、接了哪些应用。":
    "Seule l’apparence change : Authelia gère toujours la connexion, la vérification en deux étapes et les sessions. La page de connexion ne révèle ni le service derrière elle ni les applications connectées.",
};

export default dict;
