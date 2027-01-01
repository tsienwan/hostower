#!/usr/bin/env bash
# Hostower 一键安装（也用于升级）：
#
#   bash <(curl -fsSL https://raw.githubusercontent.com/tsienwan/hostower/main/install.sh)
#
# 它做的事情都很直白，先读一遍再运行也不费事：
#   1. 检查环境：Linux、root（或 sudo）、Docker 和 Docker Compose v2；
#   2. 找到要装的版本（默认是最新的正式版本），从那个版本的标签下载对应的 compose 文件；
#   3. 在安装目录（默认 /opt/hostower）建好 data/ 和 config/，用 docker compose 启动；
#   4. 用了 --url https://域名 时，在这台机器上装 Caddy，把域名反向代理到面板，Caddy 自动申请 HTTPS 证书；
#   5. 第一次安装时打印访问地址和初始密码。
# 再运行一次就是升级：换成新版本的 compose 文件（旧的留一份 .bak），data/ 原样保留。
#
# 用法：install.sh [版本] [--host] [--dir 目录] [--url 对外地址] [--no-proxy]
#   版本       比如 v0.53.12；不写就装最新的正式版本
#   --host     装宿主机版：还会把这台机器作为内置的 local 主机来管理（特权容器，等于这台机器上的 root）
#   --dir      安装目录，默认 /opt/hostower
#   --url      对外访问地址，比如 https://hostower.example.com。是 https:// 加域名时，脚本会装好 Caddy 并申请证书，
#              装完直接用这个地址打开（域名要先解析到这台机器，80 和 443 端口要对外开放）
#   --no-proxy 只记下对外地址，不装 Caddy（反向代理自己配，或者用隧道）
# 环境变量 GITHUB_TOKEN：仓库或发布页不公开时用它访问 GitHub。
set -euo pipefail

REPO="tsienwan/hostower"
VERSION=""
FLAVOR="default"
DIR="/opt/hostower"
PUBLIC_URL=""
PROXY=1

# 界面语言跟随系统：中文环境说中文，其余说英文。
case "${LC_ALL:-${LANG:-}}" in zh*) ZH=1 ;; *) ZH=0 ;; esac
say() { if [ "$ZH" = 1 ]; then printf '%s\n' "$1"; else printf '%s\n' "$2"; fi; }
die() { say "错误：$1" "Error: $2" >&2; exit 1; }

while [ $# -gt 0 ]; do
  case "$1" in
    --host) FLAVOR="host" ;;
    --dir) shift; DIR="${1:?}" ;;
    --url) shift; PUBLIC_URL="${1:?}" ;;
    --no-proxy) PROXY=0 ;;
    -h|--help) sed -n '2,23p' "$0" 2>/dev/null || true; exit 0 ;;
    v[0-9]*) VERSION="$1" ;;
    *) die "不认识的参数：$1" "unknown argument: $1" ;;
  esac
  shift
done

# ---- 1. 环境 ----
[ "$(uname -s)" = "Linux" ] || die "只支持 Linux" "Linux only"
SUDO=""
if [ "$(id -u)" != 0 ]; then
  command -v sudo >/dev/null 2>&1 || die "需要 root 或 sudo" "root or sudo is required"
  SUDO="sudo"
fi
command -v curl >/dev/null 2>&1 || die "需要 curl" "curl is required"
if ! command -v docker >/dev/null 2>&1; then
  say "没有找到 Docker。可以按官方文档安装：https://docs.docker.com/engine/install/" \
      "Docker was not found. Install it following https://docs.docker.com/engine/install/"
  exit 1
fi
$SUDO docker compose version >/dev/null 2>&1 || die "需要 Docker Compose v2（docker compose 命令）" "Docker Compose v2 (the docker compose command) is required"
case "$PUBLIC_URL" in ""|https://*|http://*) ;; *) die "--url 要以 https:// 开头" "--url must start with https://" ;; esac

gh_curl() {
  if [ -n "${GITHUB_TOKEN:-}" ]; then
    curl -fsSL -H "Authorization: Bearer $GITHUB_TOKEN" "$@"
  else
    curl -fsSL "$@"
  fi
}

# ---- 2. 版本 ----
if [ -z "$VERSION" ]; then
  VERSION="$(gh_curl "https://api.github.com/repos/$REPO/releases/latest" | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\(v[0-9][^"]*\)".*/\1/p' | head -n 1)" || true
  [ -n "$VERSION" ] || die "查不到最新版本（网络不通，或者仓库还没公开）" "could not find the latest release (network problem, or the repository is not public yet)"
fi
case "$VERSION" in v[0-9]*.[0-9]*.[0-9]*) ;; *) die "版本号格式不对：$VERSION" "bad version: $VERSION" ;; esac
COMPOSE="compose.yaml"
[ "$FLAVOR" = host ] && COMPOSE="compose.host.yaml"
say "安装 Hostower $VERSION（$([ "$FLAVOR" = host ] && echo 宿主机版 || echo 默认镜像)）到 $DIR" \
    "Installing Hostower $VERSION ($FLAVOR image) into $DIR"

# ---- 3. 文件和目录 ----
TMP="$(mktemp)"
trap 'rm -f "$TMP"' EXIT
gh_curl "https://raw.githubusercontent.com/$REPO/$VERSION/deploy/$COMPOSE" -o "$TMP" ||
  die "下载 $COMPOSE 失败" "failed to download $COMPOSE"
grep -q "ghcr.io/$REPO:" "$TMP" || die "下载到的 compose 文件不对" "the downloaded compose file looks wrong"
if [ -n "$PUBLIC_URL" ]; then
  sed -i "s#HOSTOWER_PUBLIC_URL: .*#HOSTOWER_PUBLIC_URL: $PUBLIC_URL#" "$TMP"
fi

$SUDO mkdir -p "$DIR/data" "$DIR/config"
FIRST=1
[ -s "$DIR/data/hostower.db" ] && FIRST=0
if [ -f "$DIR/compose.yaml" ]; then
  # 升级时保留原来的对外地址（没有用 --url 另外指定时）。
  if [ -z "$PUBLIC_URL" ]; then
    OLD_URL="$(sed -n 's/^[[:space:]]*HOSTOWER_PUBLIC_URL: \(.*\)$/\1/p' "$DIR/compose.yaml" | head -n 1)"
    [ -n "$OLD_URL" ] && sed -i "s#HOSTOWER_PUBLIC_URL: .*#HOSTOWER_PUBLIC_URL: $OLD_URL#" "$TMP"
  fi
  $SUDO cp "$DIR/compose.yaml" "$DIR/compose.yaml.bak"
fi
$SUDO install -m 0644 "$TMP" "$DIR/compose.yaml"
# 默认镜像以 UID 65532 运行，要能写 data/；宿主机版以 root 运行。
[ "$FLAVOR" = default ] && $SUDO chown 65532:65532 "$DIR/data"

# ---- 4. 启动 ----
(cd "$DIR" && $SUDO docker compose up -d) || die "启动失败，用 docker compose logs 查看原因" "failed to start; check docker compose logs"

# ---- 5. HTTPS（--url 是 https://域名 时）----
# 在这台机器上装 Caddy，把域名反向代理到面板（127.0.0.1:8693），Caddy 自动申请和续期证书。
# 站点文件由面板自己生成（hostower caddy-site），和主机“网络”页的“站点”里添加的是同一种写法，以后可以在页面上修改或撤下。
# 80 或 443 已经被别的程序（比如 Nginx）占着时不动它，只告诉你怎么接。
PROXY_STATE=""
HOST=""
proxy_skip() { PROXY_STATE="skip"; say "不自动配置 HTTPS：$1" "Not setting up HTTPS automatically: $2"; }
setup_proxy() {
  HOST="${PUBLIC_URL#https://}"
  HOST="$(printf '%s' "${HOST%/}" | tr '[:upper:]' '[:lower:]')"
  case "$HOST" in
    ""|*[!a-z0-9.-]*|.*|*.|*..*) proxy_skip "--url 要是 https:// 加不带端口和路径的域名" "--url must be https:// followed by a domain without port or path"; return ;;
  esac
  if printf '%s' "$HOST" | grep -Eq '^[0-9.]+$'; then
    proxy_skip "IP 地址申请不到公开证书，请用域名" "public certificates cannot be issued for an IP address; use a domain"; return
  fi
  local p busy who
  for p in 80 443; do
    busy="$($SUDO ss -Htlnp "sport = :$p" 2>/dev/null | grep -v '"caddy"' | head -n 1 || true)"
    if [ -n "$busy" ]; then
      who="$(printf '%s' "$busy" | sed -n 's/.*users:(("\([^"]*\)".*/\1/p')"
      proxy_skip "端口 $p 已经被 ${who:-别的程序} 占用，请在它那里把 $HOST 反向代理到 127.0.0.1:8693" \
                 "port $p is already used by ${who:-another program}; reverse-proxy $HOST to 127.0.0.1:8693 there"
      return
    fi
  done
  if ! command -v caddy >/dev/null 2>&1; then
    say "安装 Caddy（反向代理，自动申请 HTTPS 证书）……" "Installing Caddy (reverse proxy with automatic HTTPS)..."
    if command -v apt-get >/dev/null 2>&1; then
      # 新装的系统可能还没有软件包列表：装不上时先 apt-get update 再试一次。
      { $SUDO env DEBIAN_FRONTEND=noninteractive apt-get install -y -q caddy >/dev/null 2>&1 ||
        { $SUDO apt-get update -qq >/dev/null && $SUDO env DEBIAN_FRONTEND=noninteractive apt-get install -y -q caddy >/dev/null; }; } ||
        { proxy_skip "用 apt 安装 Caddy 失败" "installing Caddy with apt failed"; return; }
    elif command -v dnf >/dev/null 2>&1; then
      $SUDO dnf install -y -q caddy >/dev/null ||
        { proxy_skip "用 dnf 安装 Caddy 失败（RHEL 系通常要先启用 EPEL 或 Caddy 的 COPR 源）" "installing Caddy with dnf failed (RHEL-like systems usually need EPEL or Caddy's COPR repository)"; return; }
    else
      proxy_skip "这个系统不支持自动安装 Caddy，请按 https://caddyserver.com/docs/install 安装" "this system is not supported; install Caddy following https://caddyserver.com/docs/install"
      return
    fi
  fi
  local site file log cf=/etc/caddy/Caddyfile
  site="$(cd "$DIR" && $SUDO docker compose exec -T hostower /hostower caddy-site "$HOST" 2>/dev/null)" ||
    { proxy_skip "这个版本的面板不能生成站点配置" "this version cannot generate the site configuration"; return; }
  file="$(printf '%s\n' "$site" | head -n 1)"
  case "$file" in /etc/caddy/sites.d/*.caddy) ;; *) proxy_skip "生成的站点配置不对" "the generated site configuration looks wrong"; return ;; esac
  if ! $SUDO test -f "$file"; then
    # 原有的 Caddyfile 里已经写了这个域名：沿用它，不重复添加。
    if $SUDO grep -Eqs "^[[:space:]]*(https?://)?$(printf '%s' "$HOST" | sed 's/[.]/[.]/g')([[:space:],:{]|\$)" "$cf"; then
      say "$cf 里已经配置了 $HOST，沿用它。" "$cf already has $HOST; keeping it."
    else
      $SUDO mkdir -p /etc/caddy/sites.d
      $SUDO install -d -o caddy -g caddy /var/log/caddy
      # 站点的日志文件先建好、交给 caddy：用 root 跑 caddy validate 会以 root 身份建出它，Caddy 之后写不进去。
      log="$(printf '%s\n' "$site" | sed -n 's/^[[:space:]]*output file \(\/var\/log\/caddy\/[^[:space:]]*\)$/\1/p' | head -n 1)"
      if [ -n "$log" ]; then $SUDO touch "$log" && $SUDO chown caddy:caddy "$log"; fi
      $SUDO grep -qs '^import /etc/caddy/sites.d/' "$cf" || printf '\nimport /etc/caddy/sites.d/*.caddy\n' | $SUDO tee -a "$cf" >/dev/null
      printf '%s\n' "$site" | tail -n +2 | $SUDO tee "$file" >/dev/null
      if ! $SUDO caddy validate --config "$cf" --adapter caddyfile >/dev/null 2>&1; then
        $SUDO mv -f "$file" "$file.rejected"
        proxy_skip "Caddy 配置校验没通过（已撤下 $file）；运行 caddy validate --config $cf 查看原因" \
                   "Caddy rejected the configuration (moved $file aside); run caddy validate --config $cf for details"
        return
      fi
    fi
  fi
  $SUDO systemctl enable caddy >/dev/null 2>&1 || true
  $SUDO systemctl reload-or-restart caddy ||
    { proxy_skip "Caddy 启动失败，用 journalctl -u caddy 查看原因" "Caddy failed to start; check journalctl -u caddy"; return; }
  say "等 Caddy 申请证书（最多 90 秒）……" "Waiting for Caddy to obtain a certificate (up to 90 seconds)..."
  for _ in $(seq 1 30); do
    # 从本机连自己（--resolve 指到 127.0.0.1），不依赖 DNS 和回环路由；证书没申请下来时 TLS 握手失败。
    if curl -sS -o /dev/null --max-time 3 --resolve "$HOST:443:127.0.0.1" "https://$HOST/" 2>/dev/null; then
      PROXY_STATE="ok"
      return
    fi
    sleep 3
  done
  PROXY_STATE="pending"
}
if [ "$PROXY" = 1 ] && [ "${PUBLIC_URL#https://}" != "$PUBLIC_URL" ]; then
  setup_proxy
fi

URL="$(sed -n 's/^[[:space:]]*HOSTOWER_PUBLIC_URL: \(.*\)$/\1/p' "$DIR/compose.yaml" | head -n 1)"
if [ "$FIRST" = 1 ]; then
  for _ in $(seq 1 30); do
    $SUDO test -s "$DIR/data/initial-password" && break
    sleep 1
  done
  PASS="$($SUDO cat "$DIR/data/initial-password" 2>/dev/null || true)"
  echo
  say "Hostower 已经启动。" "Hostower is running."
  say "  地址：  $URL" "  URL:      $URL"
  say "  用户名：admin" "  User:     admin"
  say "  密码：  ${PASS:-（还没生成，稍后运行 sudo cat $DIR/data/initial-password）}" \
      "  Password: ${PASS:-(not ready yet; run sudo cat $DIR/data/initial-password later)}"
  echo
  if [ "$PROXY_STATE" != ok ] && [ "$PROXY_STATE" != pending ]; then
    say "它只监听本机的 127.0.0.1。在远程服务器上，先在自己的电脑上建一条 SSH 隧道，再打开 http://localhost:8693：" \
        "It listens on 127.0.0.1 only. On a remote server, open an SSH tunnel from your computer first, then browse to http://localhost:8693:"
    echo "  ssh -L 8693:127.0.0.1:8693 <user>@<server>"
  fi
  # shellcheck disable=SC1111 # 中文引号是有意的
  say "登录后请立刻修改密码，并在“设置 → 安全”里添加 Passkey 或动态码。" \
      "After signing in, change the password and add a Passkey or authenticator under Settings → Security."
else
  say "Hostower 已更新到 $VERSION，数据保留不变（旧的 compose 文件在 compose.yaml.bak）。" \
      "Hostower has been updated to $VERSION; your data is unchanged (the old compose file is in compose.yaml.bak)."
fi
case "$PROXY_STATE" in
  ok)
    echo
    say "HTTPS 已配置好：Caddy 把 https://$HOST 转给面板，证书自动续期。" \
        "HTTPS is ready: Caddy serves https://$HOST and renews the certificate automatically." ;;
  pending)
    RESOLVED="$(getent hosts "$HOST" 2>/dev/null | awk '{print $1}' | head -n 1 || true)"
    echo
    say "Caddy 已经配置好，但证书还没申请下来。请确认 $HOST 已经解析到这台机器（现在解析到：${RESOLVED:-没有解析}），" \
        "Caddy is configured but the certificate is not there yet. Make sure $HOST resolves to this machine (it now resolves to: ${RESOLVED:-nothing}),"
    say "并且 80 和 443 端口对外开放（云服务商的安全组或防火墙）。Caddy 会自己重试；查看进度：journalctl -u caddy -n 50" \
        "and that ports 80 and 443 are open (cloud security group or firewall). Caddy keeps retrying; check progress with: journalctl -u caddy -n 50" ;;
esac
echo
say "常用命令（在 $DIR 目录下）：docker compose ps | docker compose logs -f | docker compose down" \
    "Useful commands (in $DIR): docker compose ps | docker compose logs -f | docker compose down"
