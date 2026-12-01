// en 词典：统一登录（Authelia）的设置、站点的“需要登录”。
const dict: Record<string, string> = {
  "面板的访问地址不是 HTTPS（{url}），Authelia 不接受这样的回调地址：先给面板配好 HTTPS 的访问地址，才能接入这个面板。":
    "The panel's address is not HTTPS ({url}), and Authelia does not accept such a callback address: give the panel an HTTPS address first to connect it.",
  "没有找到这个实例。":
    "This instance was not found.",
  "面板的单点登录已经指向 {issuer}":
    "The panel's single sign-on now points to {issuer}",
  "统一登录：{name}":
    "Unified sign-in: {name}",
  "这里的设置写进 Authelia 的配置，先在容器里校验，通过才换上并重启它；不通过就保持原样。它决定谁能登录哪些站点和应用，所以按高危操作审批。":
    "These settings are written into Authelia's configuration. They are validated inside the container first and only applied (with a restart) if they pass; otherwise nothing changes. They decide who can sign in to which sites and apps, so they are approved as a high-risk operation.",
  "登录要求":
    "Sign-in requirement",
  "两步：密码加动态码，或密码加 Passkey":
    "Two steps: password plus one-time code, or password plus passkey",
  "一步：只用密码，或只用 Passkey":
    "One step: password only, or passkey only",
  "每次登录都要两样东西。密码被钓走了也登不进来。":
    "Every sign-in needs two things, so a phished password alone is not enough.",
  "方便，但只靠密码时，密码一旦泄露就能登进所有接入的站点和应用。":
    "Convenient, but with a password alone, a leaked password opens every connected site and app.",
  "允许只用 Passkey 登录（不输用户名和密码）":
    "Allow signing in with a passkey alone (no username or password)",
  "Authelia 把只用 Passkey 算作一步：登录要求是两步时，用 Passkey 登录后还要再输一次密码。":
    "Authelia counts a passkey alone as one step: with a two-step requirement, you still enter your password after signing in with a passkey.",
  "登录要求是一步时，按一下 Passkey 就能登录。":
    "With a one-step requirement, one passkey tap signs you in.",
  "登录要求覆盖的域名":
    "Domains covered by the requirement",
  "{parent} 和它下面的所有子域名。站点要不要先登录，在“网络”页的站点上打开“需要登录”。":
    "{parent} and all of its subdomains. Whether a site requires sign-in is set on the site itself, with “Require sign-in” on the Network tab.",
  "接入的应用（OIDC）":
    "Connected apps (OIDC)",
  "接入这个面板":
    "Connect this panel",
  "添加应用":
    "Add app",
  "支持 OIDC 的应用（OpenList、Open WebUI、Portainer、New API 等）在它自己的设置里填下面这些，就能跳到 Authelia 登录。具体字段名和回调地址以应用自己的文档为准。":
    "Apps that support OIDC (OpenList, Open WebUI, Portainer, New API and others) can sign in through Authelia once you enter the values below in their own settings. Field names and callback addresses follow each app's own documentation.",
  "签发方（Issuer）":
    "Issuer",
  "发现文档":
    "Discovery document",
  "还没有接入的应用。":
    "No apps connected yet.",
  "客户端编号（Client ID）":
    "Client ID",
  "小写字母、数字和连字符，2 到 32 个字符。":
    "Lowercase letters, digits and hyphens, 2 to 32 characters.",
  "应用怎么证明自己":
    "How the app authenticates",
  "客户端密钥（client_secret_basic）":
    "Client secret (client_secret_basic)",
  "多数应用":
    "Most apps",
  "客户端密钥（client_secret_post）":
    "Client secret (client_secret_post)",
  "公开客户端（PKCE，不要密钥）":
    "Public client (PKCE, no secret)",
  "在应用里填同一个值。它在容器里算成摘要再存，主机上不留明文。":
    "Enter the same value in the app. It is hashed inside the container before it is stored; no plaintext stays on the host.",
  "回调地址（一行一个）":
    "Callback addresses (one per line)",
  "应用的设置页或文档里会给出，要是 https:// 开头的完整地址。":
    "The app's settings page or documentation gives it; it must be a full address starting with https://.",
  "把面板的单点登录指向它":
    "Point the panel's single sign-on to it",
  "先提交这里的设置、批准执行，再点“把面板的单点登录指向它”：签发方填 {issuer}，客户端编号 hostower，允许的账号是安装时填的邮箱。原来的登录方式照常可用。":
    "First submit these settings and approve them, then click “Point the panel's single sign-on to it”: the issuer becomes {issuer}, the client ID hostower, and the allowed account the email entered at install time. Your existing sign-in methods keep working.",
  "点“预览”，看要执行的命令和风险等级。预览没有任何副作用。":
    "Click “Preview” to see the command that will run and its risk level. Previewing has no side effects.",
  "要执行的命令":
    "Command to run",
  "列出走统一登录的站点":
    "List sites that use unified sign-in",
  "还没有站点打开“需要登录”。":
    "No site has “Require sign-in” turned on yet.",
  "不用登录的路径":
    "Paths without sign-in",
  "这几台主机读不到：{hosts}":
    "Could not read these hosts: {hosts}",
  "先经统一登录（Authelia {addr}）":
    "Goes through unified sign-in first (Authelia {addr})",
  "需要登录":
    "Require sign-in",
  "先经统一登录（Authelia）：没登录的访问会跳到登录页":
    "Go through unified sign-in (Authelia) first: visitors who are not signed in are sent to the sign-in page",
  "要用域名和 HTTPS 才能打开：登录状态只在 HTTPS 下、按域名通用。":
    "Needs a domain name and HTTPS: the sign-in state only works over HTTPS and is shared per domain.",
  "适合自己没有登录、或登录不够安全的应用（比如 3x-ui 的面板）。要先在应用目录装好 Authelia。":
    "Useful for apps with no sign-in of their own, or a weak one (such as the 3x-ui panel). Install Authelia from the app catalog first.",
  "Authelia 在哪里":
    "Where Authelia runs",
  "每个请求都要先问它一次，放在同一台主机或经 Tailscale 最好。它在别的主机上时，那边的监听地址要是 0.0.0.0。":
    "Every request asks it first, so the same host or a Tailscale address works best. If it runs on another host, its listen address there must be 0.0.0.0.",
  "Authelia 的地址":
    "Authelia address",
  "Authelia 的端口":
    "Authelia port",
  "不用登录的路径（一行一个，可不填）":
    "Paths without sign-in (one per line, optional)",
  "给客户端或别人用的地址：3x-ui 的订阅链接、OpenList 的 WebDAV 和分享链接等。以 / 结尾的放行它下面的全部；不以 / 结尾的放行它自己和它下面的全部。":
    "Addresses used by clients or other people: 3x-ui subscription links, OpenList WebDAV and share links, and so on. A path ending in / lets through everything under it; one without the trailing / lets through itself and everything under it.",
  "这个站点的域名要和 Authelia 登录页的域名在同一个上一级域名下（比如都在 example.com 下），登录状态才能通用。用户信息（Remote-User 等）会转给后面的应用；客户端自己带的同名请求头会被去掉。":
    "This site's domain must share a parent domain with Authelia's sign-in page (for example both under example.com) for the sign-in state to carry over. User details (Remote-User and so on) are passed to the app behind it; headers with the same names sent by the client are removed.",
  "统一登录：登录要求、Passkey、接入的应用":
    "Unified sign-in: requirement, passkeys, connected apps",
  "统一登录":
    "Unified sign-in",
};

export default dict;
