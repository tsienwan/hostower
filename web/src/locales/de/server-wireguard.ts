// de 词典：WireGuard 的服务端文字，以及卸载 Tailscale。
const dict: Record<string, string> = {
  "会打印 WireGuard 的私钥":
    "Würde den privaten WireGuard-Schlüssel ausgeben",
  "参数要到运行时才确定，无法确认不会打印 WireGuard 的私钥":
    "Argumente stehen erst zur Laufzeit fest; es lässt sich nicht bestätigen, dass der private WireGuard-Schlüssel nicht ausgegeben wird",
  "生成新的 WireGuard 密钥":
    "Erzeugt einen neuen WireGuard-Schlüssel",
  "改变这台主机的 WireGuard 组网（影响它能被谁连上）":
    "WireGuard-Vernetzung dieses Hosts ändern (beeinflusst, wer ihn erreichen kann)",
  "在 {a} 上新建 WireGuard 网卡 {b}":
    "WireGuard-Schnittstelle {b} auf {a} anlegen",
  "删除 {a} 上的 WireGuard 网卡 {b}":
    "WireGuard-Schnittstelle {b} auf {a} löschen",
  "启用 {a} 上的 WireGuard 网卡 {b}":
    "WireGuard-Schnittstelle {b} auf {a} aktivieren",
  "停用 {a} 上的 WireGuard 网卡 {b}":
    "WireGuard-Schnittstelle {b} auf {a} deaktivieren",
  "修改 {a} 上 WireGuard 网卡 {b} 的对端":
    "Peers der WireGuard-Schnittstelle {b} auf {a} ändern",
  "删除 {a} 上 WireGuard 网卡 {b} 的一个对端":
    "Einen Peer von WireGuard-Schnittstelle {b} auf {a} entfernen",
  "在 {a} 上卸载 WireGuard":
    "WireGuard von {a} deinstallieren",
  "用 WireGuard 连接 {a} 和 {b}":
    "{a} und {b} per WireGuard verbinden",
  "在 {a} 上卸载 Tailscale":
    "Tailscale von {a} deinstallieren",
  "请选另一台主机":
    "Bitte einen anderen Host wählen",
  "两边都没写公网地址：至少要有一台能被对方直接连到":
    "Auf keiner Seite ist eine öffentliche Adresse angegeben: Mindestens ein Host muss für den anderen direkt erreichbar sein",
  "{a} 不是带前缀长度的地址（例如 192.0.2.1/24）":
    "{a} ist keine Adresse mit Präfixlänge (zum Beispiel 192.0.2.1/24)",
  "对方地址 {a} 要写成“地址:端口”，例如 203.0.113.5:51820":
    "Die Peer-Adresse {a} muss als „Adresse:Port“ angegeben werden, zum Beispiel 203.0.113.5:51820",
  "对方地址 {a} 里的主机名不合法":
    "Der Hostname in der Peer-Adresse {a} ist ungültig",
  "对端的公钥不对：应该是 44 个字符、以 = 结尾的一串（在对方设备上用 wg pubkey 得到）":
    "Ungültiger öffentlicher Schlüssel des Peers: Er muss 44 Zeichen lang sein und auf = enden (auf dem anderen Gerät mit wg pubkey abrufbar)",
  "对端的名字只能用字母、数字、点、下划线和连字符，最长 63 个字符":
    "Ein Peer-Name darf nur Buchstaben, Ziffern, Punkte, Unterstriche und Bindestriche enthalten und höchstens 63 Zeichen lang sein",
  "保活间隔要在 0 到 65535 秒之间":
    "Das Keepalive-Intervall muss zwischen 0 und 65535 Sekunden liegen",
  "要填 1 到 32 个允许的地址（通常是对方在隧道里的地址，例如 192.0.2.2/32）":
    "1 bis 32 erlaubte Adressen angeben (meist die Tunneladresse des Peers, zum Beispiel 192.0.2.2/32)",
  "没有这块 WireGuard 网卡：{a}":
    "Keine solche WireGuard-Schnittstelle: {a}",
  "网卡 {a} 不是 Hostower 建的，只能看状态和启停":
    "Die Schnittstelle {a} wurde nicht von Hostower angelegt: Nur Status ansehen sowie aktivieren und deaktivieren ist möglich",
  "Hostower 就是经网卡 {a} 连到这台主机的：停用或删除会把它自己断在外面。先把这台主机的地址改成不经过这块网卡的，再来操作":
    "Hostower erreicht diesen Host über die Schnittstelle {a}: Deaktivieren oder Löschen würde es selbst aussperren. Zuerst die Adresse dieses Hosts auf eine ändern, die nicht über diese Schnittstelle läuft, und dann erneut versuchen",
  "管不了 WireGuard":
    "WireGuard lässt sich nicht verwalten",
  "登录账号不是 root，也没有 sudo：管不了 WireGuard":
    "Das Anmeldekonto ist nicht root und hat kein sudo: WireGuard lässt sich nicht verwalten",
  "这台主机没有装 WireGuard 工具":
    "Auf diesem Host sind keine WireGuard-Tools installiert",
  "这台主机的系统不支持一键卸载，请在主机上自己卸载 wireguard-tools":
    "Ein-Klick-Deinstallation wird auf diesem System nicht unterstützt; wireguard-tools selbst auf dem Host deinstallieren",
  "网卡名只能用字母、数字和 _=+.-，最长 15 个字符，例如 wg0":
    "Ein Schnittstellenname darf nur Buchstaben, Ziffern und _=+.- enthalten und höchstens 15 Zeichen lang sein, zum Beispiel wg0",
  "这台主机还没有装 WireGuard":
    "WireGuard ist auf diesem Host noch nicht installiert",
  "网卡 {a} 已经在运行了":
    "Die Schnittstelle {a} läuft bereits",
  "网卡 {a} 不是用 {b} 下的配置启动的，Hostower 不知道怎么启用它":
    "Die Schnittstelle {a} wurde nicht aus einer Konfiguration in {b} gestartet; Hostower weiß nicht, wie sie zu aktivieren ist",
  "网卡 {a} 没有在运行":
    "Die Schnittstelle {a} läuft nicht",
  "网卡 {a} 不是 Hostower 建的：页面上只能看状态和启停，配置请在主机上改":
    "Die Schnittstelle {a} wurde nicht von Hostower angelegt: Hier lassen sich nur Status ansehen sowie aktivieren und deaktivieren; die Konfiguration bitte auf dem Host ändern",
  "网卡 {a} 上没有这个对端":
    "Die Schnittstelle {a} hat keinen solchen Peer",
  "Hostower 就是经这个对端连到这台主机的：删掉它会把自己断在外面":
    "Hostower erreicht diesen Host über diesen Peer: Ihn zu entfernen würde es selbst aussperren",
  "这台主机上已经有网卡 {a} 了，换个名字":
    "Auf diesem Host gibt es bereits eine Schnittstelle {a}; bitte einen anderen Namen wählen",
  "隧道地址的前缀长度不合适：IPv4 用 /8 到 /32（通常 /24），IPv6 用 /48 到 /128（通常 /64）":
    "Ungeeignete Präfixlänge für die Tunneladresse: für IPv4 /8 bis /32 (meist /24), für IPv6 /48 bis /128 (meist /64) verwenden",
  "隧道地址要是一个具体的主机地址，例如 192.0.2.1/24（不能是网段本身的地址）":
    "Die Tunneladresse muss eine konkrete Host-Adresse sein, zum Beispiel 192.0.2.1/24 (nicht die Netzadresse selbst)",
  "隧道网段和网卡 {a} 的 {b} 重叠了，换一个网段":
    "Das Tunnelnetz überschneidet sich mit {b} der Schnittstelle {a}; bitte ein anderes Netz wählen",
  "监听端口要在 1 到 65535 之间（通常用 51820）":
    "Der Listen-Port muss zwischen 1 und 65535 liegen (meist 51820)",
  "端口 {a} 已经被网卡 {b} 用了":
    "Port {a} wird bereits von der Schnittstelle {b} verwendet",
  "这台主机的系统不支持一键安装 WireGuard，请在主机上自己安装 wireguard-tools":
    "Die Ein-Klick-Installation von WireGuard wird auf diesem System nicht unterstützt; wireguard-tools selbst auf dem Host installieren",
  "这是网卡 {a} 自己的公钥，不能加成对端":
    "Das ist der eigene öffentliche Schlüssel der Schnittstelle {a}; er kann nicht als Peer hinzugefügt werden",
  "允许的地址 {a} 和对端 {b} 的 {c} 重叠了：同一个地址只能交给一个对端":
    "Die erlaubte Adresse {a} überschneidet sich mit {c} des Peers {b}: Jede Adresse kann nur einem Peer gehören",
  "Hostower 就是经这个对端连到这台主机的：改掉它允许的地址会把自己断在外面":
    "Hostower erreicht diesen Host über diesen Peer: Seine erlaubten Adressen zu ändern würde es selbst aussperren",
  "网卡 {a} 还没有隧道地址":
    "Die Schnittstelle {a} hat noch keine Tunneladresse",
  "读不到 {a} 上网卡 {b} 的公钥：网卡要在运行，才能读到公钥":
    "Der öffentliche Schlüssel der Schnittstelle {b} auf {a} lässt sich nicht lesen: Die Schnittstelle muss laufen, damit ihr öffentlicher Schlüssel gelesen werden kann",
  "Hostower 就是经 Tailscale 连到这台主机的：卸载会把它自己断在外面。先把这台主机的地址改成不经过 Tailscale 的，再来操作":
    "Hostower erreicht diesen Host über Tailscale: Deinstallieren würde es selbst aussperren. Zuerst die Adresse dieses Hosts auf eine ändern, die nicht über Tailscale läuft, und dann erneut versuchen",
  "这台主机的系统不支持一键卸载 Tailscale，请按 Tailscale 官网的说明卸载":
    "Die Ein-Klick-Deinstallation von Tailscale wird auf diesem System nicht unterstützt; folgen Sie der Anleitung auf der Tailscale-Website",
  "在 {a} 上卸载 Caddy":
    "Caddy von {a} deinstallieren",
  "在 {a} 上卸载 Nginx":
    "Nginx von {a} deinstallieren",
  "从 {a} 测线路":
    "Leitungen von {a} aus testen",
  "从 {a} 测到 {b} 的线路":
    "Leitungen von {a} zu {b} testen",
  "你正经站点 {a} 访问面板：卸载 {b} 后面板会打不开。先改用别的地址访问面板，再来操作":
    "Sie erreichen das Panel über die Site {a}: Nach dem Deinstallieren von {b} öffnet sich das Panel nicht mehr. Öffnen Sie das Panel zuerst über eine andere Adresse und versuchen Sie es dann erneut",
  "登录账号不是 root，也没有 sudo：卸载不了 Caddy":
    "Das Anmeldekonto ist nicht root und hat kein sudo: Caddy lässt sich nicht deinstallieren",
  "登录账号不是 root，也没有 sudo：卸载不了 Nginx":
    "Das Anmeldekonto ist nicht root und hat kein sudo: Nginx lässt sich nicht deinstallieren",
  "这台主机的系统不支持一键卸载 Caddy，请在主机上自己卸载":
    "Die Ein-Klick-Deinstallation von Caddy wird auf diesem System nicht unterstützt; deinstallieren Sie es selbst auf dem Host",
  "这台主机的系统不支持一键卸载 Nginx，请在主机上自己卸载":
    "Die Ein-Klick-Deinstallation von Nginx wird auf diesem System nicht unterstützt; deinstallieren Sie es selbst auf dem Host",
  "要测 1 到 6 个地址":
    "1 bis 6 Adressen testen",
  "线路测试的地址 {a} 不是 IP 地址":
    "Die Adresse {a} für den Leitungstest ist keine IP-Adresse",
  "线路只能是 IPv4、IPv6 或隧道":
    "Eine Leitung kann nur IPv4, IPv6 oder der Tunnel sein",
  "地址 {a} 和线路类型对不上":
    "Adresse {a} passt nicht zur Leitungsart",
};

export default dict;
