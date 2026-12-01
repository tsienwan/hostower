// de 词典：统一登录（Authelia）的设置、站点的“需要登录”。
const dict: Record<string, string> = {
  "面板的访问地址不是 HTTPS（{url}），Authelia 不接受这样的回调地址：先给面板配好 HTTPS 的访问地址，才能接入这个面板。":
    "Die Adresse des Panels ist kein HTTPS ({url}), und Authelia akzeptiert keine solche Callback-Adresse: Geben Sie dem Panel zuerst eine HTTPS-Adresse, um es anzubinden.",
  "没有找到这个实例。":
    "Diese Instanz wurde nicht gefunden.",
  "面板的单点登录已经指向 {issuer}":
    "Das Single Sign-on des Panels zeigt jetzt auf {issuer}",
  "统一登录：{name}":
    "Einheitliche Anmeldung: {name}",
  "这里的设置写进 Authelia 的配置，先在容器里校验，通过才换上并重启它；不通过就保持原样。它决定谁能登录哪些站点和应用，所以按高危操作审批。":
    "Diese Einstellungen werden in die Konfiguration von Authelia geschrieben. Sie werden zuerst im Container geprüft und nur bei Erfolg übernommen (mit Neustart); sonst bleibt alles, wie es ist. Sie legen fest, wer sich bei welchen Seiten und Apps anmelden kann, und werden deshalb wie eine Hochrisiko-Operation freigegeben.",
  "登录要求":
    "Anmeldeanforderung",
  "两步：密码加动态码，或密码加 Passkey":
    "Zwei Schritte: Passwort plus Einmalcode oder Passwort plus Passkey",
  "一步：只用密码，或只用 Passkey":
    "Ein Schritt: nur Passwort oder nur Passkey",
  "每次登录都要两样东西。密码被钓走了也登不进来。":
    "Jede Anmeldung braucht zwei Dinge; ein abgefischtes Passwort allein reicht nicht.",
  "方便，但只靠密码时，密码一旦泄露就能登进所有接入的站点和应用。":
    "Bequem, aber mit Passwort allein öffnet ein geleaktes Passwort alle angebundenen Seiten und Apps.",
  "允许只用 Passkey 登录（不输用户名和密码）":
    "Anmeldung nur mit Passkey erlauben (ohne Benutzername und Passwort)",
  "Authelia 把只用 Passkey 算作一步：登录要求是两步时，用 Passkey 登录后还要再输一次密码。":
    "Authelia zählt eine Passkey allein als einen Schritt: Bei zwei Schritten geben Sie nach der Passkey-Anmeldung noch Ihr Passwort ein.",
  "登录要求是一步时，按一下 Passkey 就能登录。":
    "Bei einem Schritt genügt die Passkey zur Anmeldung.",
  "登录要求覆盖的域名":
    "Abgedeckte Domains",
  "{parent} 和它下面的所有子域名。站点要不要先登录，在“网络”页的站点上打开“需要登录”。":
    "{parent} und alle Subdomains. Ob eine Seite eine Anmeldung verlangt, stellen Sie an der Seite selbst ein: „Anmeldung erforderlich“ im Tab Netzwerk.",
  "接入的应用（OIDC）":
    "Angebundene Apps (OIDC)",
  "接入这个面板":
    "Dieses Panel anbinden",
  "添加应用":
    "App hinzufügen",
  "支持 OIDC 的应用（OpenList、Open WebUI、Portainer、New API 等）在它自己的设置里填下面这些，就能跳到 Authelia 登录。具体字段名和回调地址以应用自己的文档为准。":
    "Apps mit OIDC-Unterstützung (OpenList, Open WebUI, Portainer, New API u. a.) melden sich über Authelia an, sobald Sie die folgenden Werte in deren eigenen Einstellungen eintragen. Feldnamen und Callback-Adressen richten sich nach der Dokumentation der jeweiligen App.",
  "签发方（Issuer）":
    "Aussteller (Issuer)",
  "发现文档":
    "Discovery-Dokument",
  "还没有接入的应用。":
    "Noch keine Apps angebunden.",
  "客户端编号（Client ID）":
    "Client-ID",
  "小写字母、数字和连字符，2 到 32 个字符。":
    "Kleinbuchstaben, Ziffern und Bindestriche, 2 bis 32 Zeichen.",
  "应用怎么证明自己":
    "Wie sich die App ausweist",
  "客户端密钥（client_secret_basic）":
    "Client-Secret (client_secret_basic)",
  "多数应用":
    "Die meisten Apps",
  "客户端密钥（client_secret_post）":
    "Client-Secret (client_secret_post)",
  "公开客户端（PKCE，不要密钥）":
    "Öffentlicher Client (PKCE, ohne Secret)",
  "在应用里填同一个值。它在容器里算成摘要再存，主机上不留明文。":
    "Tragen Sie denselben Wert in der App ein. Er wird im Container gehasht und erst dann gespeichert; auf dem Host bleibt kein Klartext.",
  "回调地址（一行一个）":
    "Callback-Adressen (eine pro Zeile)",
  "应用的设置页或文档里会给出，要是 https:// 开头的完整地址。":
    "Steht in den Einstellungen oder der Dokumentation der App; es muss eine vollständige Adresse mit https:// sein.",
  "把面板的单点登录指向它":
    "Single Sign-on des Panels darauf richten",
  "先提交这里的设置、批准执行，再点“把面板的单点登录指向它”：签发方填 {issuer}，客户端编号 hostower，允许的账号是安装时填的邮箱。原来的登录方式照常可用。":
    "Senden Sie zuerst diese Einstellungen ab und geben Sie sie frei, dann klicken Sie auf „Single Sign-on des Panels darauf richten“: Aussteller wird {issuer}, Client-ID hostower und das erlaubte Konto die bei der Installation angegebene E-Mail. Ihre bisherigen Anmeldewege funktionieren weiter.",
  "点“预览”，看要执行的命令和风险等级。预览没有任何副作用。":
    "Klicken Sie auf „Vorschau“, um den auszuführenden Befehl und seine Risikostufe zu sehen. Die Vorschau ändert nichts.",
  "要执行的命令":
    "Auszuführender Befehl",
  "列出走统一登录的站点":
    "Seiten mit einheitlicher Anmeldung auflisten",
  "还没有站点打开“需要登录”。":
    "Noch keine Seite hat „Anmeldung erforderlich“ eingeschaltet.",
  "不用登录的路径":
    "Pfade ohne Anmeldung",
  "这几台主机读不到：{hosts}":
    "Diese Hosts konnten nicht gelesen werden: {hosts}",
  "先经统一登录（Authelia {addr}）":
    "Zuerst über die einheitliche Anmeldung (Authelia {addr})",
  "需要登录":
    "Anmeldung erforderlich",
  "先经统一登录（Authelia）：没登录的访问会跳到登录页":
    "Zuerst über die einheitliche Anmeldung (Authelia): Nicht angemeldete Besucher landen auf der Anmeldeseite",
  "要用域名和 HTTPS 才能打开：登录状态只在 HTTPS 下、按域名通用。":
    "Braucht einen Domainnamen und HTTPS: Der Anmeldestatus gilt nur über HTTPS und wird pro Domain geteilt.",
  "适合自己没有登录、或登录不够安全的应用（比如 3x-ui 的面板）。要先在应用目录装好 Authelia。":
    "Sinnvoll für Apps ohne eigene oder mit schwacher Anmeldung (etwa das 3x-ui-Panel). Installieren Sie zuerst Authelia aus dem App-Katalog.",
  "Authelia 在哪里":
    "Wo Authelia läuft",
  "每个请求都要先问它一次，放在同一台主机或经 Tailscale 最好。它在别的主机上时，那边的监听地址要是 0.0.0.0。":
    "Jede Anfrage fragt zuerst dort nach; am besten derselbe Host oder eine Tailscale-Adresse. Läuft es auf einem anderen Host, muss dessen Listen-Adresse 0.0.0.0 sein.",
  "Authelia 的地址":
    "Adresse von Authelia",
  "Authelia 的端口":
    "Port von Authelia",
  "不用登录的路径（一行一个，可不填）":
    "Pfade ohne Anmeldung (einer pro Zeile, optional)",
  "给客户端或别人用的地址：3x-ui 的订阅链接、OpenList 的 WebDAV 和分享链接等。以 / 结尾的放行它下面的全部；不以 / 结尾的放行它自己和它下面的全部。":
    "Adressen für Clients oder andere Personen: 3x-ui-Abo-Links, WebDAV und Freigabelinks von OpenList usw. Ein Pfad mit / am Ende lässt alles darunter durch; ohne abschließendes / sich selbst und alles darunter.",
  "这个站点的域名要和 Authelia 登录页的域名在同一个上一级域名下（比如都在 example.com 下），登录状态才能通用。用户信息（Remote-User 等）会转给后面的应用；客户端自己带的同名请求头会被去掉。":
    "Die Domain dieser Seite muss mit der Anmeldeseite von Authelia eine gemeinsame übergeordnete Domain haben (z. B. beide unter example.com), damit der Anmeldestatus gilt. Benutzerinformationen (Remote-User usw.) gehen an die App dahinter; gleichnamige Header vom Client werden entfernt.",
  "统一登录：登录要求、Passkey、接入的应用":
    "Einheitliche Anmeldung: Anforderung, Passkeys, angebundene Apps",
  "统一登录":
    "Einheitliche Anmeldung",
};

export default dict;
