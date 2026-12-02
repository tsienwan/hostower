// en 词典：WireGuard 的服务端文字，以及卸载 Tailscale。
const dict: Record<string, string> = {
  "会打印 WireGuard 的私钥":
    "Would print the WireGuard private key",
  "参数要到运行时才确定，无法确认不会打印 WireGuard 的私钥":
    "Arguments are only known at run time, so it cannot be confirmed that the WireGuard private key is not printed",
  "生成新的 WireGuard 密钥":
    "Generates a new WireGuard key",
  "改变这台主机的 WireGuard 组网（影响它能被谁连上）":
    "Changes this host's WireGuard networking (affects who can connect to it)",
  "在 {a} 上新建 WireGuard 网卡 {b}":
    "Create WireGuard interface {b} on {a}",
  "删除 {a} 上的 WireGuard 网卡 {b}":
    "Delete WireGuard interface {b} on {a}",
  "启用 {a} 上的 WireGuard 网卡 {b}":
    "Enable WireGuard interface {b} on {a}",
  "停用 {a} 上的 WireGuard 网卡 {b}":
    "Disable WireGuard interface {b} on {a}",
  "修改 {a} 上 WireGuard 网卡 {b} 的对端":
    "Change peers of WireGuard interface {b} on {a}",
  "删除 {a} 上 WireGuard 网卡 {b} 的一个对端":
    "Remove a peer from WireGuard interface {b} on {a}",
  "在 {a} 上卸载 WireGuard":
    "Uninstall WireGuard from {a}",
  "用 WireGuard 连接 {a} 和 {b}":
    "Connect {a} and {b} with WireGuard",
  "在 {a} 上卸载 Tailscale":
    "Uninstall Tailscale from {a}",
  "请选另一台主机":
    "Choose another host",
  "两边都没写公网地址：至少要有一台能被对方直接连到":
    "No public address on either side: at least one host must be directly reachable by the other",
  "{a} 不是带前缀长度的地址（例如 192.0.2.1/24）":
    "{a} is not an address with a prefix length (for example 192.0.2.1/24)",
  "对方地址 {a} 要写成“地址:端口”，例如 203.0.113.5:51820":
    "Peer address {a} must be written as “address:port”, for example 203.0.113.5:51820",
  "对方地址 {a} 里的主机名不合法":
    "The host name in peer address {a} is invalid",
  "对端的公钥不对：应该是 44 个字符、以 = 结尾的一串（在对方设备上用 wg pubkey 得到）":
    "Invalid peer public key: it should be 44 characters ending in = (get it with wg pubkey on the other device)",
  "对端的名字只能用字母、数字、点、下划线和连字符，最长 63 个字符":
    "A peer name may only contain letters, digits, dots, underscores and hyphens, up to 63 characters",
  "保活间隔要在 0 到 65535 秒之间":
    "The keepalive interval must be between 0 and 65535 seconds",
  "要填 1 到 32 个允许的地址（通常是对方在隧道里的地址，例如 192.0.2.2/32）":
    "Enter 1 to 32 allowed addresses (usually the peer's tunnel address, for example 192.0.2.2/32)",
  "没有这块 WireGuard 网卡：{a}":
    "No such WireGuard interface: {a}",
  "网卡 {a} 不是 Hostower 建的，只能看状态和启停":
    "Interface {a} was not created by Hostower: you can only view its status and enable or disable it",
  "Hostower 就是经网卡 {a} 连到这台主机的：停用或删除会把它自己断在外面。先把这台主机的地址改成不经过这块网卡的，再来操作":
    "Hostower reaches this host through interface {a}: disabling or deleting it would lock Hostower out. Change this host's address to one that does not go through this interface first, then try again",
  "管不了 WireGuard":
    "WireGuard cannot be managed",
  "登录账号不是 root，也没有 sudo：管不了 WireGuard":
    "The login account is not root and has no sudo: WireGuard cannot be managed",
  "这台主机没有装 WireGuard 工具":
    "WireGuard tools are not installed on this host",
  "这台主机的系统不支持一键卸载，请在主机上自己卸载 wireguard-tools":
    "One-click uninstall is not supported on this system; uninstall wireguard-tools on the host yourself",
  "网卡名只能用字母、数字和 _=+.-，最长 15 个字符，例如 wg0":
    "An interface name may only contain letters, digits and _=+.-, up to 15 characters, for example wg0",
  "这台主机还没有装 WireGuard":
    "WireGuard is not installed on this host yet",
  "网卡 {a} 已经在运行了":
    "Interface {a} is already running",
  "网卡 {a} 不是用 {b} 下的配置启动的，Hostower 不知道怎么启用它":
    "Interface {a} was not started from a configuration in {b}, so Hostower does not know how to enable it",
  "网卡 {a} 没有在运行":
    "Interface {a} is not running",
  "网卡 {a} 不是 Hostower 建的：页面上只能看状态和启停，配置请在主机上改":
    "Interface {a} was not created by Hostower: here you can only view its status and enable or disable it; change its configuration on the host",
  "网卡 {a} 上没有这个对端":
    "Interface {a} has no such peer",
  "Hostower 就是经这个对端连到这台主机的：删掉它会把自己断在外面":
    "Hostower reaches this host through this peer: removing it would lock Hostower out",
  "这台主机上已经有网卡 {a} 了，换个名字":
    "This host already has an interface named {a}; choose another name",
  "隧道地址的前缀长度不合适：IPv4 用 /8 到 /32（通常 /24），IPv6 用 /48 到 /128（通常 /64）":
    "Unsuitable prefix length for the tunnel address: use /8 to /32 for IPv4 (usually /24) and /48 to /128 for IPv6 (usually /64)",
  "隧道地址要是一个具体的主机地址，例如 192.0.2.1/24（不能是网段本身的地址）":
    "The tunnel address must be a specific host address, for example 192.0.2.1/24 (not the network address itself)",
  "隧道网段和网卡 {a} 的 {b} 重叠了，换一个网段":
    "The tunnel network overlaps {b} on interface {a}; choose another network",
  "监听端口要在 1 到 65535 之间（通常用 51820）":
    "The listen port must be between 1 and 65535 (usually 51820)",
  "端口 {a} 已经被网卡 {b} 用了":
    "Port {a} is already used by interface {b}",
  "这台主机的系统不支持一键安装 WireGuard，请在主机上自己安装 wireguard-tools":
    "One-click WireGuard installation is not supported on this system; install wireguard-tools on the host yourself",
  "这是网卡 {a} 自己的公钥，不能加成对端":
    "This is interface {a}'s own public key; it cannot be added as a peer",
  "允许的地址 {a} 和对端 {b} 的 {c} 重叠了：同一个地址只能交给一个对端":
    "Allowed address {a} overlaps {c} of peer {b}: each address can belong to only one peer",
  "Hostower 就是经这个对端连到这台主机的：改掉它允许的地址会把自己断在外面":
    "Hostower reaches this host through this peer: changing its allowed addresses would lock Hostower out",
  "网卡 {a} 还没有隧道地址":
    "Interface {a} has no tunnel address yet",
  "读不到 {a} 上网卡 {b} 的公钥：网卡要在运行，才能读到公钥":
    "Cannot read the public key of interface {b} on {a}: the interface must be running for its public key to be read",
  "Hostower 就是经 Tailscale 连到这台主机的：卸载会把它自己断在外面。先把这台主机的地址改成不经过 Tailscale 的，再来操作":
    "Hostower reaches this host through Tailscale: uninstalling it would lock Hostower out. Change this host's address to one that does not go through Tailscale first, then try again",
  "这台主机的系统不支持一键卸载 Tailscale，请按 Tailscale 官网的说明卸载":
    "One-click Tailscale uninstall is not supported on this system; follow the instructions on the Tailscale website",
  "在 {a} 上卸载 Caddy":
    "Uninstall Caddy from {a}",
  "在 {a} 上卸载 Nginx":
    "Uninstall Nginx from {a}",
  "从 {a} 测线路":
    "Test lines from {a}",
  "从 {a} 测到 {b} 的线路":
    "Test lines from {a} to {b}",
  "你正经站点 {a} 访问面板：卸载 {b} 后面板会打不开。先改用别的地址访问面板，再来操作":
    "You are reaching the panel through site {a}: after uninstalling {b} the panel will not open. Open the panel through another address first, then try again",
  "登录账号不是 root，也没有 sudo：卸载不了 Caddy":
    "The login account is not root and has no sudo: Caddy cannot be uninstalled",
  "登录账号不是 root，也没有 sudo：卸载不了 Nginx":
    "The login account is not root and has no sudo: Nginx cannot be uninstalled",
  "这台主机的系统不支持一键卸载 Caddy，请在主机上自己卸载":
    "One-click Caddy uninstall is not supported on this system; uninstall it on the host yourself",
  "这台主机的系统不支持一键卸载 Nginx，请在主机上自己卸载":
    "One-click Nginx uninstall is not supported on this system; uninstall it on the host yourself",
  "要测 1 到 6 个地址":
    "Test 1 to 6 addresses",
  "线路测试的地址 {a} 不是 IP 地址":
    "Line test address {a} is not an IP address",
  "线路只能是 IPv4、IPv6 或隧道":
    "A line can only be IPv4, IPv6 or the tunnel",
  "地址 {a} 和线路类型对不上":
    "Address {a} does not match the line type",
};

export default dict;
