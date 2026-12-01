// de 词典：统一登录（Authelia）的登录界面（src/portal）和它的设置。
const dict: Record<string, string> = {
  "欢迎回来":
    "Willkommen zurück",
  "请先验证身份":
    "Bitte bestätigen Sie, dass Sie es sind",
  "继续之前，需要确认是你本人。":
    "Bevor es weitergeht, müssen wir bestätigen, dass Sie es sind.",
  "两步验证":
    "Zwei-Schritt-Verifizierung",
  "授权":
    "Autorisieren",
  "出了点问题":
    "Etwas ist schiefgelaufen",
  "重试":
    "Erneut versuchen",
  "重置密码":
    "Passwort zurücksetzen",
  "这里没有开放自助重置密码。忘记密码时，请联系管理员。":
    "Eine Passwortrücksetzung per Selbstbedienung gibt es hier nicht. Wenn Sie Ihr Passwort vergessen haben, wenden Sie sich an Ihren Administrator.",
  "返回登录":
    "Zurück zur Anmeldung",
  "请输入用户名和密码":
    "Geben Sie Benutzername und Passwort ein",
  "用户名或密码不对":
    "Benutzername oder Passwort ist falsch",
  "Passkey 登录失败：这个 Passkey 可能没有在这里注册过":
    "Anmeldung mit Passkey fehlgeschlagen: Diese Passkey ist hier vielleicht nicht registriert",
  "登录后继续前往 {host}":
    "Melden Sie sich an, um zu {host} weiterzugehen",
  "用你的账号继续":
    "Mit Ihrem Konto fortfahren",
  "用 Passkey 登录":
    "Mit Passkey anmelden",
  "或用密码":
    "oder mit Passwort",
  "隐藏密码":
    "Passwort verbergen",
  "显示密码":
    "Passwort anzeigen",
  "大写锁定已打开":
    "Feststelltaste ist aktiviert",
  "在这台设备上保持登录":
    "Auf diesem Gerät angemeldet bleiben",
  "正在登录…":
    "Anmeldung läuft …",
  "继续":
    "Weiter",
  "还没有两步验证":
    "Noch keine Zwei-Schritt-Verifizierung",
  "这里要求两步验证，而 {user} 还没有绑定动态码或 Passkey。先绑定一个，再回来继续。":
    "Hier ist eine Zwei-Schritt-Verifizierung nötig, und {user} hat noch keinen Einmalcode und keine Passkey eingerichtet. Richten Sie zuerst eines ein und kommen Sie dann zurück.",
  "去绑定":
    "Einrichten",
  "你好，{user}。再验证一步就好。":
    "Hallo {user}. Nur noch ein Schritt.",
  "换一个账号":
    "Anderes Konto verwenden",
  "6 位动态码":
    "6-stelliger Code",
  "动态码不对或已过期，请看验证器里最新的那一个":
    "Der Code ist falsch oder abgelaufen. Verwenden Sie den neuesten aus Ihrer Authenticator-App.",
  "输入验证器 App 里的 6 位数字":
    "Geben Sie den 6-stelligen Code aus Ihrer Authenticator-App ein",
  "用这台设备上的 Passkey 确认是你本人":
    "Bestätigen Sie mit einer Passkey auf diesem Gerät, dass Sie es sind",
  "等待 Passkey…":
    "Warte auf Passkey …",
  "用 Passkey 验证":
    "Mit Passkey bestätigen",
  "密码不对":
    "Passwort ist falsch",
  "再输一次密码":
    "Passwort erneut eingeben",
  "你用 Passkey 登录了 {user}。这里要求两步验证，请再输入密码。":
    "Sie haben sich mit einer Passkey bei {user} angemeldet. Hier ist eine Zwei-Schritt-Verifizierung nötig, geben Sie also auch Ihr Passwort ein.",
  "要跳去的地址不在允许的范围内，没有跳转。":
    "Die Zieladresse ist nicht erlaubt, daher wurde nicht weitergeleitet.",
  "登录成功":
    "Angemeldet",
  "正在跳转…":
    "Weiterleitung …",
  "已登录":
    "Sie sind angemeldet",
  "你已经以 {user} 的身份登录。可以回到原来的页面，或者关闭这个页面。":
    "Sie sind als {user} angemeldet. Kehren Sie zur vorherigen Seite zurück oder schließen Sie diese Seite.",
  "管理两步验证":
    "Zwei-Schritt-Verifizierung verwalten",
  "已退出登录。":
    "Sie sind abgemeldet.",
  "重新登录":
    "Erneut anmelden",
  "链接里没有验证码的编号。":
    "Der Link enthält keine Code-ID.",
  "这个一次性验证码已经作废。":
    "Dieser Einmalcode wurde widerrufen.",
  "作废失败：验证码可能已经用过或过期了。":
    "Widerruf fehlgeschlagen: Der Code wurde vielleicht schon verwendet oder ist abgelaufen.",
  "作废一次性验证码":
    "Einmalcode widerrufen",
  "没能确认你的身份":
    "Ihre Identität konnte nicht bestätigt werden",
  "没有拿到要跳转的地址":
    "Es wurde keine Zieladresse zurückgegeben",
  "授权 {app}":
    "{app} autorisieren",
  "这个应用请求用你的账号登录，并读取下面这些信息：":
    "Diese App möchte Sie mit Ihrem Konto anmelden und Folgendes lesen:",
  "请再输入一次密码确认":
    "Geben Sie zur Bestätigung Ihr Passwort erneut ein",
  "同意":
    "Zulassen",
  "你的唯一标识":
    "Ihre eindeutige Kennung",
  "你的名字和用户名":
    "Ihr Name und Benutzername",
  "你的邮箱":
    "Ihre E-Mail",
  "你所在的分组":
    "Ihre Gruppen",
  "在你离开后继续访问":
    "Zugriff, während Sie weg sind",
  "已授权":
    "Autorisiert",
  "可以回到原来的设备或应用继续了。":
    "Sie können zum ursprünglichen Gerät oder zur App zurückkehren und fortfahren.",
  "这次授权已经拒绝，可以关闭这个页面。":
    "Diese Autorisierung wurde abgelehnt. Sie können diese Seite schließen.",
  "{user} 的动态码和 Passkey。绑定或删除之前要先验证一次身份。":
    "Einmalcodes und Passkeys von {user}. Vor dem Hinzufügen oder Entfernen bestätigen Sie Ihre Identität.",
  "已绑定，{date} 添加":
    "Eingerichtet, hinzugefügt am {date}",
  "还没有绑定。用手机上的验证器 App（Google Authenticator、1Password 等）生成 6 位数字。":
    "Noch nicht eingerichtet. Erzeugen Sie 6-stellige Codes mit einer Authenticator-App auf Ihrem Telefon (Google Authenticator, 1Password u. a.).",
  "用指纹、面容或设备密码登录，比密码和动态码更难被钓鱼。":
    "Anmeldung per Fingerabdruck, Gesicht oder Geräte-PIN. Schwerer abzufischen als Passwörter und Codes.",
  "{date} 添加":
    "Hinzugefügt am {date}",
  "最近使用 {date}":
    "zuletzt verwendet am {date}",
  "动态码已绑定。":
    "Einmalcodes sind eingerichtet.",
  "删除动态码？":
    "Einmalcodes entfernen?",
  "删除后不能再用动态码登录。如果没有 Passkey，需要两步验证的站点会进不去。":
    "Danach können Sie sich nicht mehr mit Codes anmelden. Ohne Passkey kommen Sie nicht mehr auf Seiten mit Zwei-Schritt-Pflicht.",
  "动态码已删除。":
    "Einmalcodes entfernt.",
  "Passkey 已添加。":
    "Passkey hinzugefügt.",
  "删除后这个 Passkey 不能再用来登录。设备上保存的那一份可以在系统设置里另外删掉。":
    "Mit dieser Passkey können Sie sich dann nicht mehr anmelden. Die auf dem Gerät gespeicherte Kopie entfernen Sie separat in den Systemeinstellungen.",
  "Passkey 已删除。":
    "Passkey entfernt.",
  "验证码不对，或者已经过期了":
    "Der Code ist falsch oder abgelaufen",
  "先用两步验证确认是你本人。":
    "Bestätigen Sie zuerst per Zwei-Schritt-Verifizierung, dass Sie es sind.",
  "改用一次性验证码":
    "Stattdessen Einmalcode verwenden",
  "已经发出一个一次性验证码，请把收到的验证码填在下面。":
    "Ein Einmalcode wurde gesendet. Geben Sie ihn unten ein.",
  "一次性验证码":
    "Einmalcode",
  "动态码不对，请看验证器里最新的那一个再试":
    "Der Code ist falsch. Versuchen Sie den neuesten aus Ihrer Authenticator-App.",
  "用验证器 App 扫描二维码，再输入它显示的 6 位数字。":
    "Scannen Sie den QR-Code mit Ihrer Authenticator-App und geben Sie den angezeigten 6-stelligen Code ein.",
  "扫不了？手动输入密钥":
    "Scannen klappt nicht? Schlüssel manuell eingeben",
  "给它起个名字":
    "Geben Sie ihr einen Namen",
  "方便以后认出是哪台设备，比如“工作电脑”。":
    "Damit Sie das Gerät später erkennen, etwa „Arbeitslaptop“.",
  "服务暂时连不上，请检查网络后重试":
    "Der Dienst ist gerade nicht erreichbar. Prüfen Sie Ihre Verbindung und versuchen Sie es erneut.",
  "尝试次数太多，请 {n} 秒后再试":
    "Zu viele Versuche. Versuchen Sie es in {n} Sekunden erneut.",
  "请求失败（{code}）":
    "Anfrage fehlgeschlagen ({code})",
  "登录界面":
    "Anmeldeseite",
  "Hostower 设计的（分栏）":
    "Hostower-Design (zweispaltig)",
  "Authelia 自带的":
    "Integrierte Seite von Authelia",
  "只换外观，登录、两步验证和会话都还是 Authelia 在处理。登录页上不显示背后是什么服务、接了哪些应用。":
    "Nur das Aussehen ändert sich: Anmeldung, Zwei-Schritt-Verifizierung und Sitzungen verwaltet weiterhin Authelia. Die Anmeldeseite verrät nicht, welcher Dienst dahintersteht oder welche Apps angebunden sind.",
};

export default dict;
