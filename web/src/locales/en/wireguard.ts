// en 词典：WireGuard 卡片，以及 Tailscale 卡片的卸载和使用指南。
const dict: Record<string, string> = {
  "这个地址在 Docker 默认使用的网段里（172.17～172.31 开头），可能和这台主机上的容器网络冲突，建议换成 10 开头的私有地址。": "This address is in the range Docker uses by default (starting with 172.17–172.31) and may clash with container networks on this host. Use a private address starting with 10 instead.",
  "在 {host} 上新建 WireGuard 网卡":
    "Create a WireGuard interface on {host}",
  "在 {host} 上安装 WireGuard 并新建网卡":
    "Install WireGuard on {host} and create an interface",
  "这台主机还没有 WireGuard 工具：会先用系统的包管理器安装 wireguard-tools。":
    "This host has no WireGuard tools yet: wireguard-tools will be installed first with the system package manager.",
  "网卡名":
    "Interface name",
  "这台主机在隧道里的地址":
    "This host's tunnel address",
  "监听端口（UDP）":
    "Listen port (UDP)",
  "隧道地址用私有网段，几台主机用同一个网段里不同的地址（例如这台 .1、下一台 .2）。已经看过的主机的网卡会被避开。":
    "Use a private network for tunnel addresses, with a different address in the same network for each host (for example .1 for this one, .2 for the next). Interfaces on hosts you have already viewed are avoided.",
  "在防火墙（{tool}）上放行 {port}/udp":
    "Allow {port}/udp in the firewall ({tool})",
  "这台主机没有启用 ufw 或 firewalld，不用另外放行。":
    "Neither ufw nor firewalld is enabled on this host, so nothing else needs to be opened.",
  "云服务商的安全组（防火墙）也要放行这个 UDP 端口，否则对方连不进来。只由这台主机去连别人时可以不放行。":
    "Your cloud provider's security group (firewall) must also allow this UDP port, or peers cannot connect in. If this host only ever connects out to others, you can leave it closed.",
  "私钥由主机自己生成，存在 /etc/wireguard 里只有 root 能读，不会出现在命令、请求、审计和页面上。这是高危操作，批准时要重新验证身份。":
    "The private key is generated on the host itself and stored in /etc/wireguard, readable only by root; it never appears in commands, requests, the audit log or this page. This is a high-risk operation: approving it requires verifying your identity again.",
  "修改网卡 {iface} 的对端":
    "Edit a peer of interface {iface}",
  "给网卡 {iface} 添加对端":
    "Add a peer to interface {iface}",
  "名字（可不填）":
    "Name (optional)",
  "例如 laptop":
    "e.g. laptop",
  "对方的公钥":
    "Peer public key",
  "公钥是 44 个字符、以 = 结尾的一串。":
    "A public key is 44 characters ending in =.",
  "在对方的 WireGuard 客户端里新建隧道后能看到它的公钥；不要填私钥。":
    "Create a tunnel in the peer's WireGuard client to see its public key. Never enter the private key.",
  "允许的地址":
    "Allowed addresses",
  "对方在隧道里的地址（一台设备写 /32）。对方背后还有要访问的网段时一起写上，用逗号隔开，会顺带加上路由。":
    "The peer's tunnel address (/32 for a single device). If there are networks behind the peer you want to reach, add them separated by commas; routes are added for them.",
  "对方的公网地址（可不填）":
    "Peer public address (optional)",
  "手机、家里的电脑这类没有固定公网地址的设备不用填，等它来连。":
    "Leave empty for devices without a fixed public address, such as phones or home computers: they connect in.",
  "保活间隔（秒）":
    "Keepalive (seconds)",
  "0 表示不发。在 NAT 后面的一方填 25。":
    "0 turns it off. Use 25 on the side behind NAT.",
  "加上以后，拿着这把公钥对应私钥的设备就能经隧道连到这台主机。这是高危操作，批准时要重新验证身份。":
    "Once added, the device holding the private key for this public key can reach this host through the tunnel. This is a high-risk operation: approving it requires verifying your identity again.",
  "用 WireGuard 连接 {host} 和另一台主机":
    "Connect {host} to another host with WireGuard",
  "另一台主机":
    "Other host",
  "选一台主机":
    "Choose a host",
  "正在读取那台主机的 WireGuard 网卡…":
    "Reading that host's WireGuard interfaces…",
  "{host} 上还没有 Hostower 建的 WireGuard 网卡：先到它的网络页新建一块（地址用和 {addr} 同一网段里的另一个），再回来连接。":
    "{host} has no WireGuard interface created by Hostower yet: create one on its Network tab first (with another address in the same network as {addr}), then come back to connect.",
  "打开 {host} 的网络页":
    "Open the Network tab of {host}",
  "那台主机的网卡":
    "Interface on that host",
  "这块网卡没有在运行，读不到它的公钥：先在那台主机上启用它。":
    "This interface is not running, so its public key cannot be read: enable it on that host first.",
  "两台已经连着了：再提交会按下面的地址更新两边的设置。":
    "The two hosts are already connected: submitting again updates both sides with the addresses below.",
  "{host} 的公网地址":
    "Public address of {host}",
  "{other} 用它连过来；端口不写就用网卡的 {port}。":
    "{other} connects in through it; without a port, the interface's {port} is used.",
  "{other} 用它连过去；端口不写就用网卡的 {port}。":
    "{other} connects out to it; without a port, the interface's {port} is used.",
  "至少写一边。一边在 NAT 后面（没有公网地址）时只写另一边，由它主动连过去并保持连接。":
    "Fill in at least one side. If one side is behind NAT (no public address), fill in only the other side: the one behind NAT connects out and keeps the connection alive.",
  "连好以后：{host} 用 {a} 访问 {other}，{other} 用 {b} 访问 {host}。":
    "Once connected, {host} reaches {other} at {a}, and {other} reaches {host} at {b}.",
  "一个请求同时改两台主机，批准一次。这是高危操作，批准时要重新验证身份。":
    "One request changes both hosts and is approved once. This is a high-risk operation: approving it requires verifying your identity again.",
  "<这台主机的公网地址>":
    "<this host's public address>",
  "<客户端自己生成的私钥，不要发给任何人>":
    "<private key generated by the client; never share it>",
  "<给它的隧道地址，例如 {ex}>":
    "<its tunnel address, for example {ex}>",
  "<网卡运行后才有>":
    "<available once the interface is running>",
  "使用指南":
    "Guide",
  "把两台主机连起来":
    "Connect two hosts",
  "在这台主机上点“新建网卡”：给它一个隧道地址（例如 {ex}）和监听端口（默认 51820/udp）。没装 WireGuard 会顺带装上。":
    "On this host, click “Create interface”: give it a tunnel address (for example {ex}) and a listen port (51820/udp by default). WireGuard is installed along the way if needed.",
  "到另一台主机的网络页也新建一块网卡，地址用同一网段里的另一个（例如 {ex}）。":
    "On the other host's Network tab, create an interface too, with another address in the same network (for example {ex}).",
  "回到任意一台，在网卡上点“连接另一台主机”，选那台主机，填两边的公网地址（至少一边要能被直接连到）。一个请求改两台，批准一次。":
    "On either host, click “Connect another host” on the interface, choose the other host and fill in both public addresses (at least one side must be directly reachable). One request changes both hosts and is approved once.",
  "监听端口要在防火墙和云服务商的安全组里放行 UDP。新建网卡时可以顺带在 ufw / firewalld 上放行。":
    "Allow the listen port over UDP in the firewall and in your cloud provider's security group. When creating the interface you can open it in ufw / firewalld at the same time.",
  "连上以后对端的“最近握手”会刷新。之后访问对方时用它的隧道地址；只监听隧道地址的服务不会暴露到公网。在这台主机上添加站点时，“转发到哪里”也可以选对方的隧道地址。":
    "Once connected, the peer's “Latest handshake” updates. From then on, reach the other host at its tunnel address; services listening only on tunnel addresses are not exposed to the internet. When adding a site on this host, you can also pick the other host's tunnel address as the forwarding target.",
  "接入手机或电脑":
    "Connect a phone or computer",
  "在设备上装 WireGuard 客户端，新建一个空白隧道：客户端会自己生成密钥对，私钥不离开设备。":
    "Install the WireGuard client on the device and create an empty tunnel: the client generates its own key pair, and the private key never leaves the device.",
  "在这里点网卡上的“添加对端”，填设备的公钥，允许的地址填给它的隧道地址（一台设备写 /32），公网地址不用填。":
    "Here, click “Add peer” on the interface, enter the device's public key, set the allowed address to its tunnel address (/32 for one device) and leave the public address empty.",
  "在设备上按下面的模板填好其余几项（尖括号里的换成实际的值），连接后在这里看到握手就通了。":
    "On the device, fill in the rest using the template below (replace the parts in angle brackets). Once you see a handshake here, it is working.",
  "新建网卡后这里会给出客户端配置模板。":
    "A client configuration template appears here once you create an interface.",
  "模板里的 AllowedIPs 只走隧道网段；不要改成 0.0.0.0/0 当作上网代理：WireGuard 的流量特征明显，跨境容易被识别和限速。":
    "AllowedIPs in the template only routes the tunnel network. Do not change it to 0.0.0.0/0 to use it as an internet proxy: WireGuard traffic is easy to fingerprint and is often identified and throttled across borders.",
  "已经手动配好的网卡":
    "Interfaces you configured by hand",
  "/etc/wireguard 里自己写的配置也会列出来，可以看状态、启用和停用；配置和对端请在主机上改，Hostower 不改它们，也不读里面的私钥。":
    "Configurations you wrote yourself in /etc/wireguard are listed too: you can view their status and enable or disable them. Change their configuration and peers on the host; Hostower does not modify them or read the private keys in them.",
  "还没有对端：用“连接另一台主机”或“添加对端”加一个。":
    "No peers yet: add one with “Connect another host” or “Add peer”.",
  "没有在运行，读不到对端。":
    "Not running, so its peers cannot be read.",
  "对端":
    "Peer",
  "公网地址":
    "Public address",
  "最近握手":
    "Latest handshake",
  "收 / 发":
    "Received / sent",
  "（没有名字）":
    "(no name)",
  "等对方来连":
    "Waits for the peer",
  "从未":
    "Never",
  "修改":
    "Edit",
  "WireGuard（点对点加密隧道）":
    "WireGuard (encrypted point-to-point tunnels)",
  "正在执行…":
    "Running…",
  "新建网卡":
    "Create interface",
  "安装并新建网卡":
    "Install and create interface",
  "Hostower 就是经 WireGuard 连到这台主机的，卸载会把它自己断在外面":
    "Hostower reaches this host through WireGuard; uninstalling it would lock Hostower out",
  "在主机之间（或主机和你的手机、电脑之间）搭加密隧道：每台有一个隧道地址，互相访问不用把服务端口对公网开放。不依赖第三方服务；私钥由主机自己生成、不离开主机。改动都是高危操作，批准时要重新验证身份。":
    "Builds encrypted tunnels between hosts (or between a host and your phone or computer): each gets a tunnel address, so they can reach each other without exposing service ports to the internet. No third-party service is involved; private keys are generated on the host and never leave it. All changes are high-risk operations: approving them requires verifying your identity again.",
  "这台主机的系统不支持一键安装 WireGuard，请在主机上自己安装 wireguard-tools。":
    "One-click WireGuard installation is not supported on this system; install wireguard-tools on the host yourself.",
  "开机不会自动启用":
    "Not enabled at boot",
  "手动配置":
    "Configured by hand",
  "Hostower 经它连接":
    "Hostower connects through it",
  "连接另一台主机":
    "Connect another host",
  "添加对端":
    "Add peer",
  "Hostower 就是经这块网卡连到这台主机的，停用会把它自己断在外面":
    "Hostower reaches this host through this interface; disabling it would lock Hostower out",
  "停用":
    "Disable",
  "删除网卡":
    "Delete interface",
  "隧道地址":
    "Tunnel address",
  "公钥":
    "Public key",
  "启用 {host} 上的网卡 {iface}":
    "Enable interface {iface} on {host}",
  "用 wg-quick 启用这块网卡，并设成开机自动启用。":
    "Brings this interface up with wg-quick and enables it at boot.",
  "停用 {host} 上的网卡 {iface}":
    "Disable interface {iface} on {host}",
  "停用后经这块网卡的连接都会断开，开机也不再自动启用。配置和私钥留着，随时可以重新启用。":
    "All connections through this interface drop, and it is no longer enabled at boot. Its configuration and private key are kept, so you can enable it again at any time.",
  "删除 {host} 上的网卡 {iface}":
    "Delete interface {iface} on {host}",
  "停用这块网卡，并删除它的配置和私钥。对端那边的设置不会自动删，要到对方那里把这台主机删掉。私钥删了就找不回来，重新建的网卡会是新的公钥。":
    "Disables this interface and deletes its configuration and private key. The peers' settings are not removed automatically; remove this host on their side. A deleted private key cannot be recovered, and a recreated interface gets a new public key.",
  "从网卡 {iface} 上删除对端 {peer}":
    "Remove peer {peer} from interface {iface}",
  "删除后那一端就连不进来了，网卡上别的对端不受影响。对方那边的设置不会自动删。":
    "That peer can no longer connect; other peers on the interface are not affected. The setting on the peer's side is not removed automatically.",
  "在 {host} 上卸载 WireGuard":
    "Uninstall WireGuard from {host}",
  "停用这台主机上所有的 WireGuard 网卡（包括手动配置的），然后卸载 wireguard-tools。":
    "Disables every WireGuard interface on this host (including ones configured by hand), then uninstalls wireguard-tools.",
  "同时删除 /etc/wireguard 里的所有配置和私钥（删了就找不回来）":
    "Also delete all configurations and private keys in /etc/wireguard (they cannot be recovered)",
  "不删的话，重新安装后网卡和私钥都还在。":
    "If you keep them, the interfaces and private keys are still there after reinstalling.",
  "点“安装”：从 Tailscale 的官方软件源安装并启动服务。":
    "Click “Install”: Tailscale is installed from its official package repository and the service is started.",
  "点“加入网络”。没有授权密钥就选“在浏览器里登录”：批准后在请求的输出里打开登录链接，用你的 Tailscale 账号登录。想以后不用人登录，到 Tailscale 后台的 Settings → Keys 生成授权密钥，在“凭据”页存成应用密钥再选它。":
    "Click “Join network”. Without an auth key, choose “Sign in in a browser”: after approval, open the sign-in link in the request output and sign in with your Tailscale account. To skip the manual sign-in next time, generate an auth key under Settings → Keys in the Tailscale admin console, save it as an app secret on the Credentials page, then choose it.",
  "在别的主机的网络页重复这两步，登录同一个账号：它们会出现在同一个网络里，互相用 100.x 的地址访问。":
    "Repeat both steps on the Network tab of other hosts, signing in with the same account: they join the same network and reach each other at their 100.x addresses.",
  "想从自己的电脑或手机访问，也在设备上装 Tailscale 客户端、登录同一个账号。":
    "To reach them from your own computer or phone, install the Tailscale client on the device and sign in with the same account.",
  "在 Tailscale 后台可以设访问规则（ACL），限定哪些设备能连哪些端口。在另一台主机上添加站点时，“转发到哪里”可以选这台的 Tailscale 地址。":
    "In the Tailscale admin console you can set access rules (ACLs) that limit which devices may reach which ports. When adding a site on another host, you can pick this host's Tailscale address as the forwarding target.",
  "和 WireGuard 怎么选：主机都有公网地址、只连几台时，WireGuard 更轻、不依赖第三方；有机器在 NAT 后面、设备多、想用名字互相访问时，Tailscale 更省事（它要用 Tailscale 的协调服务器）。":
    "Choosing between this and WireGuard: when all hosts have public addresses and you connect only a few, WireGuard is lighter and needs no third party. When some machines are behind NAT, you have many devices or want to reach them by name, Tailscale is less work (it relies on Tailscale's coordination servers).",
  "在 {host} 上卸载 Tailscale":
    "Uninstall Tailscale from {host}",
  "先退出登录（这台设备从 Tailscale 网络里去掉；连不上 Tailscale 的服务器时跳过，之后可以到 Tailscale 后台手动删），再停止服务、卸载软件包，删掉安装时加的软件源和这台设备的状态。":
    "Signs out first (removing this device from the Tailscale network; skipped if Tailscale's servers cannot be reached, in which case remove it in the Tailscale admin console), then stops the service, uninstalls the package, and deletes the package repository added at install time and this device's state.",
  "经 Tailscale 地址访问这台主机的站点和连接都会断开。":
    "Sites and connections that reach this host through its Tailscale address will stop working.",
  "两台主机没有同一种公网地址（都有 IPv4 或都有 IPv6），测不了线路。":
    "The two hosts have no public address of the same kind (both IPv4 or both IPv6), so the line cannot be tested.",
  "正在测…（约 10 秒）":
    "Testing… (about 10 seconds)",
  "再测一次":
    "Test again",
  "测一下走 IPv4 还是 IPv6 更好":
    "Test whether IPv4 or IPv6 is better",
  "从 {host} 经每种地址 ping {other} 20 次，比较丢包、延迟和抖动。只读，不用批准。":
    "Pings {other} 20 times from {host} over each kind of address and compares loss, latency and jitter. Read-only, no approval needed.",
  "平均延迟":
    "Avg latency",
  "最好":
    "Best",
  "不通":
    "Unreachable",
  "隧道@@线路":
    "Tunnel",
  "建议两边都用 {fam} 地址连。":
    "Use {fam} addresses on both sides.",
  "填入 {fam} 地址":
    "Fill in {fam} addresses",
  "延迟和丢包反映的是线路好坏，带宽通常跟着走：丢包少、抖动小的那条传输也更稳。隧道比直连多一点点延迟是加解密的开销，正常。":
    "Latency and loss reflect the quality of the route, and throughput usually follows: the path with less loss and jitter also transfers more steadily. The tunnel adding a little latency over the direct path is the encryption overhead and is normal.",
  "把 {host} 的连接地址从 {old} 改成隧道地址 {next}？之后面板经 WireGuard 连它，它的 SSH 端口可以不再对公网开放。改完会马上验证，连不上就自动改回去。":
    "Change the connection address of {host} from {old} to the tunnel address {next}? The panel will then reach it through WireGuard, and its SSH port no longer needs to be open to the internet. The change is verified right away and reverted automatically if the host cannot be reached.",
  "已改为经隧道连接 {host}":
    "{host} is now reached through the tunnel",
  "经隧道连不上 {host}，已改回原来的地址 {old}：{err}":
    "Could not reach {host} through the tunnel; reverted to the previous address {old}: {err}",
  "测线路：比较经 IPv4、IPv6 和隧道到 {host} 的延迟和丢包":
    "Test the line: compare latency and loss to {host} over IPv4, IPv6 and the tunnel",
  "测线路":
    "Test the line",
  "改为经隧道连接 {host}":
    "Reach {host} through the tunnel",
  "用域名访问这台主机上的服务":
    "Reach services on this host by domain name",
  "先到域名服务商那里加一条 A 记录（有 IPv6 再加 AAAA），指向这台主机的公网地址。":
    "At your DNS provider, add an A record (and an AAAA record if you have IPv6) pointing to this host's public address.",
  "装 Caddy 或 Nginx（每台主机只装一个）。拿不定主意就选 Caddy：证书自动申请、自动续期，不用管。":
    "Install Caddy or Nginx (only one per host). If unsure, pick Caddy: certificates are obtained and renewed automatically.",
  "在防火墙和云服务商的安全组里放行 80 和 443 端口：申请证书和对外提供 HTTPS 都要用到。":
    "Open ports 80 and 443 in the firewall and in your cloud provider's security group: both obtaining certificates and serving HTTPS need them.",
  "点“添加站点”，填域名，选“转发到哪里”：本机端口、静态目录，或者跳转。服务本身只监听 127.0.0.1 就行，不用对外开放。":
    "Click “Add site”, enter the domain and choose “Forward to”: a local port, a static directory or a redirect. The service itself only needs to listen on 127.0.0.1 and does not have to be exposed.",
  "打开域名看一下。证书第一次申请要几秒到一分钟；打不开时点站点后面的“看日志”。":
    "Open the domain to check. The first certificate takes a few seconds to a minute; if it does not open, click “View logs” next to the site.",
  "常见用法":
    "Common uses",
  "转发到别的主机：两台主机用 WireGuard 或 Tailscale 连起来以后，“转发到哪里”可以选对方的隧道地址，对方的服务不用对公网开放。":
    "Forward to another host: once two hosts are connected with WireGuard or Tailscale, “Forward to” can use the other host's tunnel address, so its service does not need to be open to the internet.",
  "和别的程序共用 443：比如代理工具要按 SNI 分流时，让它占 443，把不认识的域名转给 Caddy 或 Nginx 监听的另一个端口（例如 8443）。这需要在主机上手动改配置。":
    "Share port 443 with another program: for example, when a proxy tool routes by SNI, let it own 443 and pass unknown domains on to another port that Caddy or Nginx listens on (for example 8443). This needs manual configuration on the host.",
  "Nginx 的证书由 certbot 管：下面的“证书”卡片可以演练续期和手动续期，它每天自动检查两次。":
    "Nginx certificates are managed by certbot: the “Certificates” card below can do a renewal dry run or renew manually, and it checks automatically twice a day.",
  "卸载：点“卸载”会停止服务、删掉软件包，站点随之停止。默认把配置留在主机上，以后重装还能接着用；勾上“连配置一起删”才会删掉配置目录。":
    "Uninstall: “Uninstall” stops the service and removes the package, and the sites stop with it. By default the configuration stays on the host so a reinstall can pick it up again; tick “Also delete the configuration” to remove the configuration directory.",
  "你正经这台主机上的站点 {addr} 访问面板，卸载后面板会打不开":
    "You are reaching the panel through site {addr} on this host; after uninstalling, the panel will not open",
  "卸载 {name}":
    "Uninstall {name}",
  "在 {host} 上卸载 {name}":
    "Uninstall {name} from {host}",
  "停止 {name} 并卸载它的软件包。":
    "Stops {name} and removes its package.",
  "你正经站点 {addr} 访问面板：卸载 {name} 后面板会打不开。先改用别的地址访问面板，再来操作。":
    "You are reaching the panel through site {addr}: after uninstalling {name} the panel will not open. Open the panel through another address first, then try again.",
  "这台主机上 Hostower 添加的 {n} 个站点会一起停止服务：{list}":
    "The {n} sites Hostower added on this host will stop as well: {list}",
  "连配置一起删（/etc/caddy 和 Caddy 申请的证书）":
    "Also delete the configuration (/etc/caddy and the certificates Caddy obtained)",
  "连配置一起删（/etc/nginx；certbot 申请的证书留着）":
    "Also delete the configuration (/etc/nginx; certificates obtained by certbot are kept)",
  "不勾时配置留在主机上，以后重新安装还能接着用。":
    "If unticked, the configuration stays on the host and is used again after a reinstall.",
};

export default dict;
