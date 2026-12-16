// en 词典：统一登录（Authelia）：应用目录的说明、服务端的提示。
const dict: Record<string, string> = {
  "先把 {a} 更新到目录里的版本（{b}）再改设置：新版本带了 Hostower 的登录界面":
    "Update {a} to the catalog version ({b}) before changing its settings: the new version includes the Hostower sign-in page",
  "统一登录：用一个账号（密码加动态码，或 Passkey）登录面板和各个应用。":
    "Unified sign-in: one account (password plus one-time code, or a passkey) for the panel and your apps.",
  "支持 OIDC 的应用直接用它登录；不支持的（比如 3x-ui），在“网络”页的站点上打开“需要登录”，由反向代理先问它。登录要求、Passkey 和接入的应用都在“已安装”里点“配置”管理。会话、存储、签名用的密钥在第一次启动时自动生成，存在实例目录的 config 里；主人的密码来自应用密钥。":
    "Apps with OIDC sign in through it directly; for apps without it (such as 3x-ui), turn on “Require sign-in” on the site in the Network tab and the reverse proxy asks it first. The sign-in requirement, passkeys and connected apps are managed from “Installed” → “Configure”. Session, storage and signing keys are generated on first start and kept in the instance's config directory; the owner's password comes from an app secret.",
  "登录页的域名":
    "Sign-in page domain",
  "例如 auth.example.com。要接入的站点都要在它的上一级域名（example.com）下面，登录状态才能通用。这个域名要在“网络”页加一个反向代理站点指过来。":
    "For example auth.example.com. Sites that use it must be under its parent domain (example.com) for the sign-in state to carry over. Add a reverse-proxy site for this domain on the Network tab.",
  "反向代理和它在同一台主机上时用 127.0.0.1；入口在别的主机上（经 Tailscale 或 WireGuard 转过来）时选这台主机的隧道地址，端口只在隧道里能连到。": "Use 127.0.0.1 when the reverse proxy is on the same host; when the entry point is on another host (forwarding over Tailscale or WireGuard), pick this host's tunnel address so the port is reachable only through the tunnel.",
  "邮箱":
    "Email",
  "用来识别你；面板用 Authelia 登录时，“允许的账号”填这个邮箱。不会往这里发邮件。":
    "Identifies you; when the panel signs in with Authelia, put this email in “Allowed accounts”. No mail is sent to it.",
  "登录密码":
    "Sign-in password",
  "每次启动都按它重新生成密码的摘要：要改密码，在“修改设置”里换一个应用密钥。动态码和 Passkey 不受影响。":
    "The password hash is regenerated from it on every start: to change the password, pick another app secret under “Edit settings”. One-time codes and passkeys are not affected.",
  "用户名和邮箱是安装时填的，密码是选的应用密钥。":
    "The username and email are the ones entered at install time; the password is the chosen app secret.",
  "在“网络”页给登录页的域名加一个反向代理站点（HTTPS），转到这个实例的端口；入口在别的主机上时转到这台主机的 Tailscale 地址。":
    "On the Network tab, add a reverse-proxy site (HTTPS) for the sign-in domain that forwards to this instance's port; if the entry point is another host, forward to this host's Tailscale address.",
  "用浏览器打开登录页的域名，用户名加密码登录，再在“设置”里绑定动态码和 Passkey。绑定时要输的验证码不发邮件，写在容器里的 /config/notification.txt：这个文件只有 root 能读，在主机的终端里运行 `sudo docker exec {a} cat /config/notification.txt` 查看。":
    "Open the sign-in domain in a browser, sign in with username and password, then add a one-time code app and a passkey under “Settings”. The verification code asked for while adding them is not emailed: it is written to /config/notification.txt inside the container, which only root can read; view it by running `sudo docker exec {a} cat /config/notification.txt` in a terminal on the host.",
  "在“已安装”里点“配置”：选登录要求、要不要用 Passkey 直接登录、登记接入的应用（OIDC）。":
    "In “Installed”, click “Configure”: choose the sign-in requirement, whether a passkey alone can sign in, and register connected apps (OIDC).",
  "不支持 OIDC 的应用：在“网络”页它的站点上打开“需要登录”，填这个实例的地址和端口。":
    "Apps without OIDC: turn on “Require sign-in” on their site in the Network tab and enter this instance's address and port.",
  "用浏览器打开登录页的域名登录。绑定动态码、Passkey 时要输的验证码不发邮件，在主机的终端里运行 sudo docker exec {a} cat /config/notification.txt 查看。":
    "Open the sign-in domain in a browser to sign in. The verification code asked for when adding a one-time code app or passkey is not emailed; view it by running sudo docker exec {a} cat /config/notification.txt in a terminal on the host.",
  "登录要求只能是两步或一步":
    "The sign-in requirement can only be two steps or one step",
  "接入的应用最多 {a} 个":
    "At most {a} connected apps",
  "应用编号 {a} 不合法：小写字母、数字和连字符，2 到 32 个字符":
    "Client ID {a} is invalid: lowercase letters, digits and hyphens, 2 to 32 characters",
  "应用编号 {a} 重复了":
    "Client ID {a} is used twice",
  "{a}：显示名要 1 到 40 个字，不能有花括号、引号、反斜杠和 $":
    "{a}: the display name must be 1 to 40 characters, without braces, quotes, backslashes or $",
  "{a}：回调地址要有 1 到 {b} 个":
    "{a}: there must be 1 to {b} callback addresses",
  "{a}：回调地址 {b} 不合法：要是 https:// 开头的完整地址，不带 ? 和 #":
    "{a}: callback address {b} is invalid: it must be a full https:// address without ? or #",
  "{a}：要选一个应用密钥当客户端密钥":
    "{a}: choose an app secret to use as the client secret",
  "{a}：换令牌的方式只能是公开客户端（PKCE）、client_secret_basic 或 client_secret_post":
    "{a}: token authentication must be public client (PKCE), client_secret_basic or client_secret_post",
  "这个应用没有统一登录的设置":
    "This app has no unified sign-in settings",
  "主机上记下的登录页域名不对：先在“修改设置”里填好它":
    "The sign-in domain recorded on the host is wrong: set it under “Edit settings” first",
  "跳转站点不需要登录":
    "Redirect sites don't need sign-in",
  "需要登录的站点要用域名和 HTTPS：登录状态只在 HTTPS 下、按域名通用":
    "Sites that require sign-in need a domain name and HTTPS: the sign-in state only works over HTTPS and is shared per domain",
  "统一登录服务的端口要在 1 到 65535 之间":
    "The unified sign-in port must be between 1 and 65535",
  "统一登录服务的地址只能是 IPv4 地址或主机名（不带协议、端口和路径）":
    "The unified sign-in address can only be an IPv4 address or host name (no scheme, port or path)",
  "不用登录的路径最多 {a} 个":
    "At most {a} paths without sign-in",
  "不用登录的路径 {a} 不合法：要以 / 开头，只能用字母、数字和 . _ ~ - /":
    "Path without sign-in {a} is invalid: it must start with / and use only letters, digits and . _ ~ - /",
  "{a}：不是统一登录服务":
    "{a}: not a unified sign-in service",
  "修改统一登录 {a} 的设置":
    "Change unified sign-in settings of {a}",
  "{a} 接入应用的客户端密钥":
    "Client secrets of the apps connected to {a}",
};

export default dict;
