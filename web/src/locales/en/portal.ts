// en 词典：统一登录（Authelia）的登录界面（src/portal）和它的设置。
const dict: Record<string, string> = {
  "欢迎回来":
    "Welcome back",
  "请先验证身份":
    "Please verify it's you",
  "继续之前，需要确认是你本人。":
    "Before you continue, we need to confirm it's you.",
  "两步验证":
    "Two-step verification",
  "授权":
    "Authorize",
  "出了点问题":
    "Something went wrong",
  "重试":
    "Try again",
  "重置密码":
    "Reset password",
  "这里没有开放自助重置密码。忘记密码时，请联系管理员。":
    "Self-service password reset isn't available here. If you forgot your password, contact your administrator.",
  "返回登录":
    "Back to sign-in",
  "请输入用户名和密码":
    "Enter your username and password",
  "用户名或密码不对":
    "Incorrect username or password",
  "Passkey 登录失败：这个 Passkey 可能没有在这里注册过":
    "Passkey sign-in failed: this passkey may not be registered here",
  "登录后继续前往 {host}":
    "Sign in to continue to {host}",
  "用你的账号继续":
    "Continue with your account",
  "用 Passkey 登录":
    "Sign in with a passkey",
  "或用密码":
    "or use a password",
  "隐藏密码":
    "Hide password",
  "显示密码":
    "Show password",
  "大写锁定已打开":
    "Caps Lock is on",
  "在这台设备上保持登录":
    "Stay signed in on this device",
  "正在登录…":
    "Signing in…",
  "继续":
    "Continue",
  "还没有两步验证":
    "No two-step verification yet",
  "这里要求两步验证，而 {user} 还没有绑定动态码或 Passkey。先绑定一个，再回来继续。":
    "Two-step verification is required here, and {user} hasn't set up a one-time code or passkey yet. Set one up first, then come back.",
  "去绑定":
    "Set it up",
  "你好，{user}。再验证一步就好。":
    "Hi {user}. Just one more step.",
  "换一个账号":
    "Use another account",
  "6 位动态码":
    "6-digit code",
  "动态码不对或已过期，请看验证器里最新的那一个":
    "The code is wrong or expired. Use the newest one in your authenticator app.",
  "输入验证器 App 里的 6 位数字":
    "Enter the 6-digit code from your authenticator app",
  "用这台设备上的 Passkey 确认是你本人":
    "Confirm it's you with a passkey on this device",
  "等待 Passkey…":
    "Waiting for passkey…",
  "用 Passkey 验证":
    "Verify with a passkey",
  "密码不对":
    "Incorrect password",
  "再输一次密码":
    "Enter your password again",
  "你用 Passkey 登录了 {user}。这里要求两步验证，请再输入密码。":
    "You signed in to {user} with a passkey. Two-step verification is required here, so enter your password as well.",
  "要跳去的地址不在允许的范围内，没有跳转。":
    "The address to go to isn't allowed, so you weren't redirected.",
  "登录成功":
    "Signed in",
  "正在跳转…":
    "Redirecting…",
  "已登录":
    "You're signed in",
  "你已经以 {user} 的身份登录。可以回到原来的页面，或者关闭这个页面。":
    "You're signed in as {user}. Go back to the page you came from, or close this page.",
  "管理两步验证":
    "Manage two-step verification",
  "已退出登录。":
    "You've signed out.",
  "重新登录":
    "Sign in again",
  "链接里没有验证码的编号。":
    "The link has no code ID.",
  "这个一次性验证码已经作废。":
    "This one-time code has been revoked.",
  "作废失败：验证码可能已经用过或过期了。":
    "Couldn't revoke it: the code may already be used or expired.",
  "作废一次性验证码":
    "Revoke one-time code",
  "没能确认你的身份":
    "Couldn't confirm your identity",
  "没有拿到要跳转的地址":
    "No address to continue to was returned",
  "授权 {app}":
    "Authorize {app}",
  "这个应用请求用你的账号登录，并读取下面这些信息：":
    "This app wants to sign you in with your account and read the following:",
  "请再输入一次密码确认":
    "Enter your password again to confirm",
  "同意":
    "Allow",
  "你的唯一标识":
    "Your unique identifier",
  "你的名字和用户名":
    "Your name and username",
  "你的邮箱":
    "Your email",
  "你所在的分组":
    "Your groups",
  "在你离开后继续访问":
    "Access while you're away",
  "已授权":
    "Authorized",
  "可以回到原来的设备或应用继续了。":
    "You can go back to the original device or app to continue.",
  "这次授权已经拒绝，可以关闭这个页面。":
    "This authorization was denied. You can close this page.",
  "{user} 的动态码和 Passkey。绑定或删除之前要先验证一次身份。":
    "One-time codes and passkeys for {user}. You'll verify your identity before adding or removing one.",
  "已绑定，{date} 添加":
    "Set up, added {date}",
  "还没有绑定。用手机上的验证器 App（Google Authenticator、1Password 等）生成 6 位数字。":
    "Not set up yet. Use an authenticator app on your phone (Google Authenticator, 1Password and others) to generate 6-digit codes.",
  "用指纹、面容或设备密码登录，比密码和动态码更难被钓鱼。":
    "Sign in with your fingerprint, face or device PIN. Harder to phish than passwords and codes.",
  "{date} 添加":
    "Added {date}",
  "最近使用 {date}":
    "last used {date}",
  "动态码已绑定。":
    "One-time codes are set up.",
  "删除动态码？":
    "Remove one-time codes?",
  "删除后不能再用动态码登录。如果没有 Passkey，需要两步验证的站点会进不去。":
    "You won't be able to sign in with codes anymore. Without a passkey, sites that require two-step verification will be locked.",
  "动态码已删除。":
    "One-time codes removed.",
  "Passkey 已添加。":
    "Passkey added.",
  "删除后这个 Passkey 不能再用来登录。设备上保存的那一份可以在系统设置里另外删掉。":
    "This passkey will no longer sign you in. You can remove the copy saved on your device in its system settings.",
  "Passkey 已删除。":
    "Passkey removed.",
  "验证码不对，或者已经过期了":
    "The code is wrong or has expired",
  "先用两步验证确认是你本人。":
    "First confirm it's you with two-step verification.",
  "改用一次性验证码":
    "Use a one-time code instead",
  "已经发出一个一次性验证码，请把收到的验证码填在下面。":
    "A one-time code has been sent. Enter it below.",
  "一次性验证码":
    "One-time code",
  "动态码不对，请看验证器里最新的那一个再试":
    "That code is wrong. Try the newest one in your authenticator app.",
  "用验证器 App 扫描二维码，再输入它显示的 6 位数字。":
    "Scan the QR code with your authenticator app, then enter the 6-digit code it shows.",
  "扫不了？手动输入密钥":
    "Can't scan? Enter the key manually",
  "给它起个名字":
    "Give it a name",
  "方便以后认出是哪台设备，比如“工作电脑”。":
    "So you can tell later which device it is, for example “Work laptop”.",
  "服务暂时连不上，请检查网络后重试":
    "Can't reach the service right now. Check your connection and try again.",
  "尝试次数太多，请 {n} 秒后再试":
    "Too many attempts. Try again in {n} seconds.",
  "请求失败（{code}）":
    "Request failed ({code})",
  "登录界面":
    "Sign-in page",
  "Hostower 设计的（分栏）":
    "Hostower design (split layout)",
  "Authelia 自带的":
    "Authelia's built-in page",
  "只换外观，登录、两步验证和会话都还是 Authelia 在处理。登录页上不显示背后是什么服务、接了哪些应用。":
    "Only the look changes: Authelia still handles sign-in, two-step verification and sessions. The sign-in page doesn't reveal what's behind it or which apps are connected.",
};

export default dict;
