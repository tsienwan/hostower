// de 词典：统一登录（Authelia）：应用目录的说明、服务端的提示。
const dict: Record<string, string> = {
  "先把 {a} 更新到目录里的版本（{b}）再改设置：新版本带了 Hostower 的登录界面":
    "Aktualisieren Sie {a} auf die Katalogversion ({b}), bevor Sie die Einstellungen ändern: Die neue Version enthält die Hostower-Anmeldeseite",
  "统一登录：用一个账号（密码加动态码，或 Passkey）登录面板和各个应用。":
    "Einheitliche Anmeldung: ein Konto (Passwort plus Einmalcode oder Passkey) für das Panel und Ihre Apps.",
  "支持 OIDC 的应用直接用它登录；不支持的（比如 3x-ui），在“网络”页的站点上打开“需要登录”，由反向代理先问它。登录要求、Passkey 和接入的应用都在“已安装”里点“配置”管理。会话、存储、签名用的密钥在第一次启动时自动生成，存在实例目录的 config 里；主人的密码来自应用密钥。":
    "Apps mit OIDC melden sich direkt darüber an; bei Apps ohne (etwa 3x-ui) schalten Sie an der Seite im Tab Netzwerk „Anmeldung erforderlich“ ein, dann fragt der Reverse-Proxy zuerst dort nach. Anmeldeanforderung, Passkeys und angebundene Apps verwalten Sie unter „Installiert“ → „Konfigurieren“. Schlüssel für Sitzung, Speicher und Signatur werden beim ersten Start erzeugt und im config-Verzeichnis der Instanz abgelegt; das Passwort des Eigentümers kommt aus einem App-Secret.",
  "登录页的域名":
    "Domain der Anmeldeseite",
  "例如 auth.example.com。要接入的站点都要在它的上一级域名（example.com）下面，登录状态才能通用。这个域名要在“网络”页加一个反向代理站点指过来。":
    "Zum Beispiel auth.example.com. Seiten, die es nutzen, müssen unter der übergeordneten Domain (example.com) liegen, damit der Anmeldestatus gilt. Legen Sie im Tab Netzwerk eine Reverse-Proxy-Seite für diese Domain an.",
  "反向代理和它在同一台主机上时用 127.0.0.1；入口在别的主机上（经 Tailscale 或 WireGuard 转过来）时选这台主机的隧道地址，端口只在隧道里能连到。": "127.0.0.1, wenn der Reverse Proxy auf demselben Host läuft; liegt der Einstieg auf einem anderen Host (Weiterleitung über Tailscale oder WireGuard), wählen Sie die Tunneladresse dieses Hosts – der Port ist dann nur durch den Tunnel erreichbar.",
  "邮箱":
    "E-Mail",
  "用来识别你；面板用 Authelia 登录时，“允许的账号”填这个邮箱。不会往这里发邮件。":
    "Dient zu Ihrer Identifikation; wenn sich das Panel über Authelia anmeldet, tragen Sie diese E-Mail unter „Erlaubte Konten“ ein. Es werden keine Mails dorthin geschickt.",
  "登录密码":
    "Anmeldepasswort",
  "每次启动都按它重新生成密码的摘要：要改密码，在“修改设置”里换一个应用密钥。动态码和 Passkey 不受影响。":
    "Der Passwort-Hash wird bei jedem Start daraus neu erzeugt: Zum Ändern wählen Sie unter „Einstellungen ändern“ ein anderes App-Secret. Einmalcodes und Passkeys bleiben unberührt.",
  "用户名和邮箱是安装时填的，密码是选的应用密钥。":
    "Benutzername und E-Mail sind die bei der Installation angegebenen; das Passwort ist das gewählte App-Secret.",
  "在“网络”页给登录页的域名加一个反向代理站点（HTTPS），转到这个实例的端口；入口在别的主机上时转到这台主机的 Tailscale 地址。":
    "Legen Sie im Tab Netzwerk eine Reverse-Proxy-Seite (HTTPS) für die Anmeldedomain an, die auf den Port dieser Instanz weiterleitet; ist der Einstieg ein anderer Host, leiten Sie auf die Tailscale-Adresse dieses Hosts.",
  "用浏览器打开登录页的域名，用户名加密码登录，再在“设置”里绑定动态码和 Passkey。绑定时要输的验证码不发邮件，写在容器里的 /config/notification.txt：这个文件只有 root 能读，在主机的终端里运行 `sudo docker exec {a} cat /config/notification.txt` 查看。":
    "Öffnen Sie die Anmeldedomain im Browser, melden Sie sich mit Benutzername und Passwort an und richten Sie dann unter „Einstellungen“ Einmalcodes und eine Passkey ein. Der dabei verlangte Bestätigungscode kommt nicht per Mail, sondern steht in /config/notification.txt im Container, die nur root lesen kann; zeigen Sie ihn mit `sudo docker exec {a} cat /config/notification.txt` in einem Terminal auf dem Host an.",
  "在“已安装”里点“配置”：选登录要求、要不要用 Passkey 直接登录、登记接入的应用（OIDC）。":
    "Klicken Sie unter „Installiert“ auf „Konfigurieren“: Anmeldeanforderung wählen, festlegen, ob eine Passkey allein genügt, und angebundene Apps (OIDC) eintragen.",
  "不支持 OIDC 的应用：在“网络”页它的站点上打开“需要登录”，填这个实例的地址和端口。":
    "Apps ohne OIDC: Schalten Sie an ihrer Seite im Tab Netzwerk „Anmeldung erforderlich“ ein und tragen Sie Adresse und Port dieser Instanz ein.",
  "用浏览器打开登录页的域名登录。绑定动态码、Passkey 时要输的验证码不发邮件，在主机的终端里运行 sudo docker exec {a} cat /config/notification.txt 查看。":
    "Öffnen Sie die Anmeldedomain im Browser, um sich anzumelden. Der Bestätigungscode beim Einrichten von Einmalcodes oder Passkeys kommt nicht per Mail; zeigen Sie ihn mit sudo docker exec {a} cat /config/notification.txt in einem Terminal auf dem Host an.",
  "登录要求只能是两步或一步":
    "Die Anmeldeanforderung kann nur zwei Schritte oder ein Schritt sein",
  "接入的应用最多 {a} 个":
    "Höchstens {a} angebundene Apps",
  "应用编号 {a} 不合法：小写字母、数字和连字符，2 到 32 个字符":
    "Client-ID {a} ist ungültig: Kleinbuchstaben, Ziffern und Bindestriche, 2 bis 32 Zeichen",
  "应用编号 {a} 重复了":
    "Client-ID {a} ist doppelt",
  "{a}：显示名要 1 到 40 个字，不能有花括号、引号、反斜杠和 $":
    "{a}: Der Anzeigename muss 1 bis 40 Zeichen haben, ohne geschweifte Klammern, Anführungszeichen, Backslashes oder $",
  "{a}：回调地址要有 1 到 {b} 个":
    "{a}: Es braucht 1 bis {b} Callback-Adressen",
  "{a}：回调地址 {b} 不合法：要是 https:// 开头的完整地址，不带 ? 和 #":
    "{a}: Callback-Adresse {b} ist ungültig: Es muss eine vollständige https://-Adresse ohne ? und # sein",
  "{a}：要选一个应用密钥当客户端密钥":
    "{a}: Wählen Sie ein App-Secret als Client-Secret",
  "{a}：换令牌的方式只能是公开客户端（PKCE）、client_secret_basic 或 client_secret_post":
    "{a}: Die Token-Authentifizierung muss öffentlicher Client (PKCE), client_secret_basic oder client_secret_post sein",
  "这个应用没有统一登录的设置":
    "Diese App hat keine Einstellungen für die einheitliche Anmeldung",
  "主机上记下的登录页域名不对：先在“修改设置”里填好它":
    "Die auf dem Host gespeicherte Anmeldedomain ist falsch: Tragen Sie sie zuerst unter „Einstellungen ändern“ ein",
  "跳转站点不需要登录":
    "Weiterleitungsseiten brauchen keine Anmeldung",
  "需要登录的站点要用域名和 HTTPS：登录状态只在 HTTPS 下、按域名通用":
    "Seiten mit Anmeldung brauchen einen Domainnamen und HTTPS: Der Anmeldestatus gilt nur über HTTPS und wird pro Domain geteilt",
  "统一登录服务的端口要在 1 到 65535 之间":
    "Der Port der einheitlichen Anmeldung muss zwischen 1 und 65535 liegen",
  "统一登录服务的地址只能是 IPv4 地址或主机名（不带协议、端口和路径）":
    "Die Adresse der einheitlichen Anmeldung kann nur eine IPv4-Adresse oder ein Hostname sein (ohne Schema, Port und Pfad)",
  "不用登录的路径最多 {a} 个":
    "Höchstens {a} Pfade ohne Anmeldung",
  "不用登录的路径 {a} 不合法：要以 / 开头，只能用字母、数字和 . _ ~ - /":
    "Pfad ohne Anmeldung {a} ist ungültig: Er muss mit / beginnen und darf nur Buchstaben, Ziffern und . _ ~ - / enthalten",
  "{a}：不是统一登录服务":
    "{a}: kein Dienst für einheitliche Anmeldung",
  "修改统一登录 {a} 的设置":
    "Einstellungen der einheitlichen Anmeldung {a} ändern",
  "{a} 接入应用的客户端密钥":
    "Client-Secrets der an {a} angebundenen Apps",
};

export default dict;
