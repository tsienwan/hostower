// de 词典：WireGuard 卡片，以及 Tailscale 卡片的卸载和使用指南。
const dict: Record<string, string> = {
  "这个地址在 Docker 默认使用的网段里（172.17～172.31 开头），可能和这台主机上的容器网络冲突，建议换成 10 开头的私有地址。": "Diese Adresse liegt im Bereich, den Docker standardmäßig nutzt (beginnend mit 172.17–172.31), und kann mit Container-Netzwerken auf diesem Host kollidieren. Besser eine private Adresse verwenden, die mit 10 beginnt.",
  "在 {host} 上新建 WireGuard 网卡":
    "WireGuard-Schnittstelle auf {host} anlegen",
  "在 {host} 上安装 WireGuard 并新建网卡":
    "WireGuard auf {host} installieren und Schnittstelle anlegen",
  "这台主机还没有 WireGuard 工具：会先用系统的包管理器安装 wireguard-tools。":
    "Dieser Host hat noch keine WireGuard-Tools: wireguard-tools wird zuerst mit dem Paketmanager des Systems installiert.",
  "网卡名":
    "Schnittstellenname",
  "这台主机在隧道里的地址":
    "Tunneladresse dieses Hosts",
  "监听端口（UDP）":
    "Listen-Port (UDP)",
  "隧道地址用私有网段，几台主机用同一个网段里不同的地址（例如这台 .1、下一台 .2）。已经看过的主机的网卡会被避开。":
    "Für Tunneladressen ein privates Netz verwenden, mit einer anderen Adresse aus demselben Netz für jeden Host (zum Beispiel .1 für diesen, .2 für den nächsten). Schnittstellen auf bereits angesehenen Hosts werden gemieden.",
  "在防火墙（{tool}）上放行 {port}/udp":
    "{port}/udp in der Firewall ({tool}) freigeben",
  "这台主机没有启用 ufw 或 firewalld，不用另外放行。":
    "Auf diesem Host ist weder ufw noch firewalld aktiv; es muss nichts weiter freigegeben werden.",
  "云服务商的安全组（防火墙）也要放行这个 UDP 端口，否则对方连不进来。只由这台主机去连别人时可以不放行。":
    "Auch die Sicherheitsgruppe (Firewall) des Cloud-Anbieters muss diesen UDP-Port freigeben, sonst können sich Peers nicht verbinden. Baut nur dieser Host Verbindungen zu anderen auf, kann er geschlossen bleiben.",
  "私钥由主机自己生成，存在 /etc/wireguard 里只有 root 能读，不会出现在命令、请求、审计和页面上。这是高危操作，批准时要重新验证身份。":
    "Der private Schlüssel wird auf dem Host selbst erzeugt und in /etc/wireguard gespeichert, nur für root lesbar; er erscheint nie in Befehlen, Anfragen, im Audit oder auf dieser Seite. Das ist ein Hochrisiko-Vorgang; bei der Genehmigung ist eine erneute Identitätsprüfung nötig.",
  "修改网卡 {iface} 的对端":
    "Peer der Schnittstelle {iface} bearbeiten",
  "给网卡 {iface} 添加对端":
    "Peer zur Schnittstelle {iface} hinzufügen",
  "名字（可不填）":
    "Name (optional)",
  "例如 laptop":
    "z. B. laptop",
  "对方的公钥":
    "Öffentlicher Schlüssel des Peers",
  "公钥是 44 个字符、以 = 结尾的一串。":
    "Ein öffentlicher Schlüssel ist 44 Zeichen lang und endet auf =.",
  "在对方的 WireGuard 客户端里新建隧道后能看到它的公钥；不要填私钥。":
    "Im WireGuard-Client des Peers einen Tunnel anlegen, um seinen öffentlichen Schlüssel zu sehen. Niemals den privaten Schlüssel eintragen.",
  "允许的地址":
    "Erlaubte Adressen",
  "对方在隧道里的地址（一台设备写 /32）。对方背后还有要访问的网段时一起写上，用逗号隔开，会顺带加上路由。":
    "Tunneladresse des Peers (/32 für ein einzelnes Gerät). Liegen hinter dem Peer weitere Netze, die erreichbar sein sollen, diese kommagetrennt mit eintragen; dafür werden Routen angelegt.",
  "对方的公网地址（可不填）":
    "Öffentliche Adresse des Peers (optional)",
  "手机、家里的电脑这类没有固定公网地址的设备不用填，等它来连。":
    "Für Geräte ohne feste öffentliche Adresse wie Smartphones oder Rechner zu Hause leer lassen: Sie verbinden sich selbst.",
  "保活间隔（秒）":
    "Keepalive (Sekunden)",
  "0 表示不发。在 NAT 后面的一方填 25。":
    "0 schaltet es ab. Auf der Seite hinter NAT 25 eintragen.",
  "加上以后，拿着这把公钥对应私钥的设备就能经隧道连到这台主机。这是高危操作，批准时要重新验证身份。":
    "Danach kann das Gerät mit dem zu diesem öffentlichen Schlüssel gehörenden privaten Schlüssel diesen Host über den Tunnel erreichen. Das ist ein Hochrisiko-Vorgang; bei der Genehmigung ist eine erneute Identitätsprüfung nötig.",
  "用 WireGuard 连接 {host} 和另一台主机":
    "{host} per WireGuard mit einem anderen Host verbinden",
  "另一台主机":
    "Anderer Host",
  "选一台主机":
    "Host auswählen",
  "正在读取那台主机的 WireGuard 网卡…":
    "WireGuard-Schnittstellen dieses Hosts werden gelesen…",
  "{host} 上还没有 Hostower 建的 WireGuard 网卡：先到它的网络页新建一块（地址用和 {addr} 同一网段里的另一个），再回来连接。":
    "Auf {host} gibt es noch keine von Hostower angelegte WireGuard-Schnittstelle: Zuerst auf dessen Netzwerkseite eine anlegen (mit einer anderen Adresse aus demselben Netz wie {addr}) und dann zum Verbinden zurückkehren.",
  "打开 {host} 的网络页":
    "Netzwerkseite von {host} öffnen",
  "那台主机的网卡":
    "Schnittstelle auf jenem Host",
  "这块网卡没有在运行，读不到它的公钥：先在那台主机上启用它。":
    "Diese Schnittstelle läuft nicht, daher lässt sich ihr öffentlicher Schlüssel nicht lesen: Zuerst auf jenem Host aktivieren.",
  "两台已经连着了：再提交会按下面的地址更新两边的设置。":
    "Die beiden Hosts sind bereits verbunden: Erneutes Absenden aktualisiert beide Seiten mit den Adressen unten.",
  "{host} 的公网地址":
    "Öffentliche Adresse von {host}",
  "{other} 用它连过来；端口不写就用网卡的 {port}。":
    "{other} verbindet sich darüber hierher; ohne Port wird der Port der Schnittstelle ({port}) verwendet.",
  "{other} 用它连过去；端口不写就用网卡的 {port}。":
    "{other} verbindet sich darüber dorthin; ohne Port wird der Port der Schnittstelle ({port}) verwendet.",
  "至少写一边。一边在 NAT 后面（没有公网地址）时只写另一边，由它主动连过去并保持连接。":
    "Mindestens eine Seite ausfüllen. Liegt eine Seite hinter NAT (keine öffentliche Adresse), nur die andere ausfüllen: Die Seite hinter NAT baut die Verbindung auf und hält sie aufrecht.",
  "连好以后：{host} 用 {a} 访问 {other}，{other} 用 {b} 访问 {host}。":
    "Danach erreicht {host} {other} unter {a} und {other} erreicht {host} unter {b}.",
  "一个请求同时改两台主机，批准一次。这是高危操作，批准时要重新验证身份。":
    "Eine Anfrage ändert beide Hosts und wird einmal genehmigt. Das ist ein Hochrisiko-Vorgang; bei der Genehmigung ist eine erneute Identitätsprüfung nötig.",
  "<这台主机的公网地址>":
    "<öffentliche Adresse dieses Hosts>",
  "<客户端自己生成的私钥，不要发给任何人>":
    "<vom Client erzeugter privater Schlüssel; niemals weitergeben>",
  "<给它的隧道地址，例如 {ex}>":
    "<seine Tunneladresse, zum Beispiel {ex}>",
  "<网卡运行后才有>":
    "<verfügbar, sobald die Schnittstelle läuft>",
  "使用指南":
    "Anleitung",
  "把两台主机连起来":
    "Zwei Hosts verbinden",
  "在这台主机上点“新建网卡”：给它一个隧道地址（例如 {ex}）和监听端口（默认 51820/udp）。没装 WireGuard 会顺带装上。":
    "Auf diesem Host auf „Schnittstelle anlegen“ klicken: eine Tunneladresse (zum Beispiel {ex}) und einen Listen-Port (standardmäßig 51820/udp) angeben. Fehlt WireGuard, wird es dabei installiert.",
  "到另一台主机的网络页也新建一块网卡，地址用同一网段里的另一个（例如 {ex}）。":
    "Auf der Netzwerkseite des anderen Hosts ebenfalls eine Schnittstelle anlegen, mit einer anderen Adresse aus demselben Netz (zum Beispiel {ex}).",
  "回到任意一台，在网卡上点“连接另一台主机”，选那台主机，填两边的公网地址（至少一边要能被直接连到）。一个请求改两台，批准一次。":
    "Auf einem der beiden Hosts an der Schnittstelle auf „Anderen Host verbinden“ klicken, den anderen Host wählen und beide öffentlichen Adressen eintragen (mindestens eine Seite muss direkt erreichbar sein). Eine Anfrage ändert beide Hosts und wird einmal genehmigt.",
  "监听端口要在防火墙和云服务商的安全组里放行 UDP。新建网卡时可以顺带在 ufw / firewalld 上放行。":
    "Den Listen-Port für UDP in der Firewall und in der Sicherheitsgruppe des Cloud-Anbieters freigeben. Beim Anlegen der Schnittstelle lässt er sich gleich in ufw / firewalld freigeben.",
  "连上以后对端的“最近握手”会刷新。之后访问对方时用它的隧道地址；只监听隧道地址的服务不会暴露到公网。在这台主机上添加站点时，“转发到哪里”也可以选对方的隧道地址。":
    "Nach dem Verbinden aktualisiert sich der „Letzte Handshake“ des Peers. Danach den anderen Host über seine Tunneladresse ansprechen; Dienste, die nur auf Tunneladressen lauschen, sind nicht aus dem Internet erreichbar. Beim Hinzufügen einer Site auf diesem Host lässt sich unter „Weiterleiten an“ auch die Tunneladresse des anderen Hosts wählen.",
  "接入手机或电脑":
    "Smartphone oder Rechner anbinden",
  "在设备上装 WireGuard 客户端，新建一个空白隧道：客户端会自己生成密钥对，私钥不离开设备。":
    "Den WireGuard-Client auf dem Gerät installieren und einen leeren Tunnel anlegen: Der Client erzeugt sein Schlüsselpaar selbst, der private Schlüssel verlässt das Gerät nie.",
  "在这里点网卡上的“添加对端”，填设备的公钥，允许的地址填给它的隧道地址（一台设备写 /32），公网地址不用填。":
    "Hier an der Schnittstelle auf „Peer hinzufügen“ klicken, den öffentlichen Schlüssel des Geräts eintragen, als erlaubte Adresse seine Tunneladresse angeben (/32 für ein Gerät) und die öffentliche Adresse leer lassen.",
  "在设备上按下面的模板填好其余几项（尖括号里的换成实际的值），连接后在这里看到握手就通了。":
    "Auf dem Gerät den Rest nach der Vorlage unten ausfüllen (Teile in spitzen Klammern durch die echten Werte ersetzen). Sobald hier ein Handshake erscheint, funktioniert es.",
  "新建网卡后这里会给出客户端配置模板。":
    "Hier erscheint eine Vorlage für die Client-Konfiguration, sobald eine Schnittstelle angelegt ist.",
  "模板里的 AllowedIPs 只走隧道网段；不要改成 0.0.0.0/0 当作上网代理：WireGuard 的流量特征明显，跨境容易被识别和限速。":
    "AllowedIPs in der Vorlage leitet nur das Tunnelnetz. Nicht auf 0.0.0.0/0 ändern, um es als Internet-Proxy zu nutzen: WireGuard-Verkehr ist leicht zu erkennen und wird grenzüberschreitend oft identifiziert und gedrosselt.",
  "已经手动配好的网卡":
    "Von Hand konfigurierte Schnittstellen",
  "/etc/wireguard 里自己写的配置也会列出来，可以看状态、启用和停用；配置和对端请在主机上改，Hostower 不改它们，也不读里面的私钥。":
    "Selbst geschriebene Konfigurationen in /etc/wireguard werden ebenfalls aufgeführt: Status ansehen, aktivieren und deaktivieren ist möglich. Konfiguration und Peers bitte auf dem Host ändern; Hostower ändert sie nicht und liest die privaten Schlüssel darin nicht.",
  "还没有对端：用“连接另一台主机”或“添加对端”加一个。":
    "Noch keine Peers: mit „Anderen Host verbinden“ oder „Peer hinzufügen“ einen hinzufügen.",
  "没有在运行，读不到对端。":
    "Läuft nicht, daher lassen sich die Peers nicht lesen.",
  "对端":
    "Peer",
  "公网地址":
    "Öffentliche Adresse",
  "最近握手":
    "Letzter Handshake",
  "收 / 发":
    "Empfangen / gesendet",
  "（没有名字）":
    "(ohne Namen)",
  "等对方来连":
    "Wartet auf den Peer",
  "从未":
    "Nie",
  "修改":
    "Bearbeiten",
  "WireGuard（点对点加密隧道）":
    "WireGuard (verschlüsselte Punkt-zu-Punkt-Tunnel)",
  "正在执行…":
    "Wird ausgeführt…",
  "新建网卡":
    "Schnittstelle anlegen",
  "安装并新建网卡":
    "Installieren und Schnittstelle anlegen",
  "Hostower 就是经 WireGuard 连到这台主机的，卸载会把它自己断在外面":
    "Hostower erreicht diesen Host über WireGuard: Deinstallieren würde es selbst aussperren",
  "在主机之间（或主机和你的手机、电脑之间）搭加密隧道：每台有一个隧道地址，互相访问不用把服务端口对公网开放。不依赖第三方服务；私钥由主机自己生成、不离开主机。改动都是高危操作，批准时要重新验证身份。":
    "Baut verschlüsselte Tunnel zwischen Hosts auf (oder zwischen einem Host und Ihrem Smartphone oder Rechner): Jeder erhält eine Tunneladresse, sodass sie sich erreichen, ohne Dienstports ins Internet zu öffnen. Kein Drittanbieterdienst ist beteiligt; private Schlüssel werden auf dem Host erzeugt und verlassen ihn nie. Alle Änderungen sind Hochrisiko-Vorgänge; bei der Genehmigung ist eine erneute Identitätsprüfung nötig.",
  "这台主机的系统不支持一键安装 WireGuard，请在主机上自己安装 wireguard-tools。":
    "Die Ein-Klick-Installation von WireGuard wird auf diesem System nicht unterstützt; wireguard-tools selbst auf dem Host installieren.",
  "开机不会自动启用":
    "Beim Systemstart nicht aktiviert",
  "手动配置":
    "Von Hand konfiguriert",
  "Hostower 经它连接":
    "Hostower verbindet sich darüber",
  "连接另一台主机":
    "Anderen Host verbinden",
  "添加对端":
    "Peer hinzufügen",
  "Hostower 就是经这块网卡连到这台主机的，停用会把它自己断在外面":
    "Hostower erreicht diesen Host über diese Schnittstelle: Deaktivieren würde es selbst aussperren",
  "停用":
    "Deaktivieren",
  "删除网卡":
    "Schnittstelle löschen",
  "隧道地址":
    "Tunneladresse",
  "公钥":
    "Öffentlicher Schlüssel",
  "启用 {host} 上的网卡 {iface}":
    "Schnittstelle {iface} auf {host} aktivieren",
  "用 wg-quick 启用这块网卡，并设成开机自动启用。":
    "Startet diese Schnittstelle mit wg-quick und aktiviert sie beim Systemstart.",
  "停用 {host} 上的网卡 {iface}":
    "Schnittstelle {iface} auf {host} deaktivieren",
  "停用后经这块网卡的连接都会断开，开机也不再自动启用。配置和私钥留着，随时可以重新启用。":
    "Alle Verbindungen über diese Schnittstelle brechen ab, und sie wird beim Systemstart nicht mehr aktiviert. Konfiguration und privater Schlüssel bleiben erhalten; sie lässt sich jederzeit wieder aktivieren.",
  "删除 {host} 上的网卡 {iface}":
    "Schnittstelle {iface} auf {host} löschen",
  "停用这块网卡，并删除它的配置和私钥。对端那边的设置不会自动删，要到对方那里把这台主机删掉。私钥删了就找不回来，重新建的网卡会是新的公钥。":
    "Deaktiviert diese Schnittstelle und löscht ihre Konfiguration und ihren privaten Schlüssel. Die Einstellungen der Peers werden nicht automatisch entfernt; diesen Host dort entfernen. Ein gelöschter privater Schlüssel lässt sich nicht wiederherstellen, und eine neu angelegte Schnittstelle erhält einen neuen öffentlichen Schlüssel.",
  "从网卡 {iface} 上删除对端 {peer}":
    "Peer {peer} von Schnittstelle {iface} entfernen",
  "删除后那一端就连不进来了，网卡上别的对端不受影响。对方那边的设置不会自动删。":
    "Dieser Peer kann sich danach nicht mehr verbinden; andere Peers der Schnittstelle sind nicht betroffen. Die Einstellung auf der Seite des Peers wird nicht automatisch entfernt.",
  "在 {host} 上卸载 WireGuard":
    "WireGuard von {host} deinstallieren",
  "停用这台主机上所有的 WireGuard 网卡（包括手动配置的），然后卸载 wireguard-tools。":
    "Deaktiviert alle WireGuard-Schnittstellen auf diesem Host (auch von Hand konfigurierte) und deinstalliert dann wireguard-tools.",
  "同时删除 /etc/wireguard 里的所有配置和私钥（删了就找不回来）":
    "Auch alle Konfigurationen und privaten Schlüssel in /etc/wireguard löschen (nicht wiederherstellbar)",
  "不删的话，重新安装后网卡和私钥都还在。":
    "Bleiben sie erhalten, sind Schnittstellen und private Schlüssel nach einer Neuinstallation noch da.",
  "点“安装”：从 Tailscale 的官方软件源安装并启动服务。":
    "Auf „Installieren“ klicken: Tailscale wird aus seiner offiziellen Paketquelle installiert und der Dienst gestartet.",
  "点“加入网络”。没有授权密钥就选“在浏览器里登录”：批准后在请求的输出里打开登录链接，用你的 Tailscale 账号登录。想以后不用人登录，到 Tailscale 后台的 Settings → Keys 生成授权密钥，在“凭据”页存成应用密钥再选它。":
    "Auf „Netz beitreten“ klicken. Ohne Auth-Schlüssel „Im Browser anmelden“ wählen: Nach der Genehmigung den Anmeldelink in der Ausgabe der Anfrage öffnen und mit Ihrem Tailscale-Konto anmelden. Um die manuelle Anmeldung künftig zu sparen, in der Tailscale-Admin-Konsole unter Settings → Keys einen Auth-Schlüssel erzeugen, ihn auf der Seite „Zugangsdaten“ als App-Secret speichern und dann auswählen.",
  "在别的主机的网络页重复这两步，登录同一个账号：它们会出现在同一个网络里，互相用 100.x 的地址访问。":
    "Beide Schritte auf der Netzwerkseite weiterer Hosts wiederholen und mit demselben Konto anmelden: Sie landen im selben Netz und erreichen sich über ihre 100.x-Adressen.",
  "想从自己的电脑或手机访问，也在设备上装 Tailscale 客户端、登录同一个账号。":
    "Um sie vom eigenen Rechner oder Smartphone zu erreichen, auch dort den Tailscale-Client installieren und mit demselben Konto anmelden.",
  "在 Tailscale 后台可以设访问规则（ACL），限定哪些设备能连哪些端口。在另一台主机上添加站点时，“转发到哪里”可以选这台的 Tailscale 地址。":
    "In der Tailscale-Admin-Konsole lassen sich Zugriffsregeln (ACL) festlegen, die bestimmen, welche Geräte welche Ports erreichen dürfen. Beim Hinzufügen einer Site auf einem anderen Host lässt sich unter „Weiterleiten an“ die Tailscale-Adresse dieses Hosts wählen.",
  "和 WireGuard 怎么选：主机都有公网地址、只连几台时，WireGuard 更轻、不依赖第三方；有机器在 NAT 后面、设备多、想用名字互相访问时，Tailscale 更省事（它要用 Tailscale 的协调服务器）。":
    "Wahl zwischen diesem und WireGuard: Haben alle Hosts öffentliche Adressen und verbinden Sie nur wenige, ist WireGuard schlanker und braucht keinen Drittanbieter. Stehen Rechner hinter NAT, haben Sie viele Geräte oder wollen Sie sie per Name erreichen, ist Tailscale bequemer (es nutzt die Koordinationsserver von Tailscale).",
  "在 {host} 上卸载 Tailscale":
    "Tailscale von {host} deinstallieren",
  "先退出登录（这台设备从 Tailscale 网络里去掉；连不上 Tailscale 的服务器时跳过，之后可以到 Tailscale 后台手动删），再停止服务、卸载软件包，删掉安装时加的软件源和这台设备的状态。":
    "Meldet sich zuerst ab (entfernt dieses Gerät aus dem Tailscale-Netz; wird übersprungen, wenn die Server von Tailscale nicht erreichbar sind – dann in der Tailscale-Admin-Konsole von Hand entfernen), stoppt anschließend den Dienst, deinstalliert das Paket und löscht die bei der Installation hinzugefügte Paketquelle sowie den Zustand dieses Geräts.",
  "经 Tailscale 地址访问这台主机的站点和连接都会断开。":
    "Sites und Verbindungen, die diesen Host über seine Tailscale-Adresse erreichen, funktionieren dann nicht mehr.",
  "两台主机没有同一种公网地址（都有 IPv4 或都有 IPv6），测不了线路。":
    "Die beiden Hosts haben keine öffentliche Adresse derselben Art (beide IPv4 oder beide IPv6), daher lässt sich die Leitung nicht testen.",
  "正在测…（约 10 秒）":
    "Wird getestet… (etwa 10 Sekunden)",
  "再测一次":
    "Erneut testen",
  "测一下走 IPv4 还是 IPv6 更好":
    "Testen, ob IPv4 oder IPv6 besser ist",
  "从 {host} 经每种地址 ping {other} 20 次，比较丢包、延迟和抖动。只读，不用批准。":
    "Pingt {other} von {host} aus 20-mal über jede Adressart und vergleicht Paketverlust, Latenz und Jitter. Nur lesend, keine Genehmigung nötig.",
  "平均延迟":
    "Ø Latenz",
  "最好":
    "Am besten",
  "不通":
    "Nicht erreichbar",
  "隧道@@线路":
    "Tunnel",
  "建议两边都用 {fam} 地址连。":
    "Auf beiden Seiten {fam}-Adressen verwenden.",
  "填入 {fam} 地址":
    "{fam}-Adressen eintragen",
  "延迟和丢包反映的是线路好坏，带宽通常跟着走：丢包少、抖动小的那条传输也更稳。隧道比直连多一点点延迟是加解密的开销，正常。":
    "Latenz und Paketverlust spiegeln die Qualität der Route wider, und der Durchsatz folgt meist: Der Weg mit weniger Verlust und Jitter überträgt auch gleichmäßiger. Dass der Tunnel etwas mehr Latenz hat als die direkte Verbindung, liegt an der Verschlüsselung und ist normal.",
  "把 {host} 的连接地址从 {old} 改成隧道地址 {next}？之后面板经 WireGuard 连它，它的 SSH 端口可以不再对公网开放。改完会马上验证，连不上就自动改回去。":
    "Die Verbindungsadresse von {host} von {old} auf die Tunneladresse {next} ändern? Das Panel erreicht den Host dann über WireGuard, und sein SSH-Port muss nicht mehr ins Internet offen sein. Die Änderung wird sofort geprüft und automatisch zurückgenommen, wenn der Host nicht erreichbar ist.",
  "已改为经隧道连接 {host}":
    "{host} wird jetzt über den Tunnel erreicht",
  "经隧道连不上 {host}，已改回原来的地址 {old}：{err}":
    "{host} ist über den Tunnel nicht erreichbar; zurück zur vorherigen Adresse {old}: {err}",
  "测线路：比较经 IPv4、IPv6 和隧道到 {host} 的延迟和丢包":
    "Leitung testen: Latenz und Paketverlust zu {host} über IPv4, IPv6 und den Tunnel vergleichen",
  "测线路":
    "Leitung testen",
  "改为经隧道连接 {host}":
    "{host} über den Tunnel erreichen",
  "用域名访问这台主机上的服务":
    "Dienste auf diesem Host per Domain erreichen",
  "先到域名服务商那里加一条 A 记录（有 IPv6 再加 AAAA），指向这台主机的公网地址。":
    "Beim DNS-Anbieter einen A-Eintrag (und bei IPv6 einen AAAA-Eintrag) anlegen, der auf die öffentliche Adresse dieses Hosts zeigt.",
  "装 Caddy 或 Nginx（每台主机只装一个）。拿不定主意就选 Caddy：证书自动申请、自动续期，不用管。":
    "Caddy oder Nginx installieren (pro Host nur eines). Im Zweifel Caddy wählen: Zertifikate werden automatisch bezogen und erneuert.",
  "在防火墙和云服务商的安全组里放行 80 和 443 端口：申请证书和对外提供 HTTPS 都要用到。":
    "Die Ports 80 und 443 in der Firewall und in der Sicherheitsgruppe des Cloud-Anbieters freigeben: Sowohl das Beziehen von Zertifikaten als auch HTTPS brauchen sie.",
  "点“添加站点”，填域名，选“转发到哪里”：本机端口、静态目录，或者跳转。服务本身只监听 127.0.0.1 就行，不用对外开放。":
    "Auf „Site hinzufügen“ klicken, die Domain eintragen und „Weiterleiten an“ wählen: einen lokalen Port, ein statisches Verzeichnis oder eine Umleitung. Der Dienst selbst muss nur auf 127.0.0.1 lauschen und nicht nach außen offen sein.",
  "打开域名看一下。证书第一次申请要几秒到一分钟；打不开时点站点后面的“看日志”。":
    "Die Domain zum Prüfen öffnen. Das erste Zertifikat dauert einige Sekunden bis eine Minute; öffnet sie sich nicht, neben der Site auf „Logs anzeigen“ klicken.",
  "常见用法":
    "Häufige Anwendungen",
  "转发到别的主机：两台主机用 WireGuard 或 Tailscale 连起来以后，“转发到哪里”可以选对方的隧道地址，对方的服务不用对公网开放。":
    "An einen anderen Host weiterleiten: Sind zwei Hosts per WireGuard oder Tailscale verbunden, kann „Weiterleiten an“ die Tunneladresse des anderen Hosts verwenden, sodass dessen Dienst nicht ins Internet offen sein muss.",
  "和别的程序共用 443：比如代理工具要按 SNI 分流时，让它占 443，把不认识的域名转给 Caddy 或 Nginx 监听的另一个端口（例如 8443）。这需要在主机上手动改配置。":
    "Port 443 mit einem anderen Programm teilen: Wenn etwa ein Proxy-Tool nach SNI verteilt, lassen Sie es 443 belegen und unbekannte Domains an einen anderen Port weiterreichen, auf dem Caddy oder Nginx lauscht (zum Beispiel 8443). Das erfordert eine manuelle Konfiguration auf dem Host.",
  "Nginx 的证书由 certbot 管：下面的“证书”卡片可以演练续期和手动续期，它每天自动检查两次。":
    "Nginx-Zertifikate verwaltet certbot: Die Karte „Zertifikate“ unten kann die Erneuerung testen oder manuell erneuern, und certbot prüft automatisch zweimal am Tag.",
  "卸载：点“卸载”会停止服务、删掉软件包，站点随之停止。默认把配置留在主机上，以后重装还能接着用；勾上“连配置一起删”才会删掉配置目录。":
    "Deinstallieren: „Deinstallieren“ stoppt den Dienst und entfernt das Paket, und die Sites stoppen mit. Standardmäßig bleibt die Konfiguration auf dem Host, sodass eine Neuinstallation sie wieder aufgreift; „Auch die Konfiguration löschen“ ankreuzen, um das Konfigurationsverzeichnis zu entfernen.",
  "你正经这台主机上的站点 {addr} 访问面板，卸载后面板会打不开":
    "Sie erreichen das Panel über die Site {addr} auf diesem Host; nach dem Deinstallieren öffnet sich das Panel nicht mehr",
  "卸载 {name}":
    "{name} deinstallieren",
  "在 {host} 上卸载 {name}":
    "{name} von {host} deinstallieren",
  "停止 {name} 并卸载它的软件包。":
    "Stoppt {name} und deinstalliert das Paket.",
  "你正经站点 {addr} 访问面板：卸载 {name} 后面板会打不开。先改用别的地址访问面板，再来操作。":
    "Sie erreichen das Panel über die Site {addr}: Nach dem Deinstallieren von {name} öffnet sich das Panel nicht mehr. Öffnen Sie das Panel zuerst über eine andere Adresse und versuchen Sie es dann erneut.",
  "这台主机上 Hostower 添加的 {n} 个站点会一起停止服务：{list}":
    "Die {n} von Hostower auf diesem Host angelegten Sites stoppen ebenfalls: {list}",
  "连配置一起删（/etc/caddy 和 Caddy 申请的证书）":
    "Auch die Konfiguration löschen (/etc/caddy und die von Caddy bezogenen Zertifikate)",
  "连配置一起删（/etc/nginx；certbot 申请的证书留着）":
    "Auch die Konfiguration löschen (/etc/nginx; von certbot bezogene Zertifikate bleiben erhalten)",
  "不勾时配置留在主机上，以后重新安装还能接着用。":
    "Ohne Häkchen bleibt die Konfiguration auf dem Host und wird nach einer Neuinstallation wieder verwendet.",
};

export default dict;
