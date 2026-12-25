import glob, http.client, json, os, re, socket, subprocess, sys, time, urllib.error, urllib.request
op, who = sys.argv[1:3]
D = "/opt/data"
def die(m):
    print("hostower: " + m)
    sys.exit(1)
def load(p):
    try:
        with open(p, encoding="utf-8") as f:
            v = json.load(f)
        return v if isinstance(v, dict) else {}
    except (OSError, ValueError):
        return {}
def save(p, v):
    os.makedirs(os.path.dirname(p), mode=0o700, exist_ok=True)
    with open(os.open(p + ".new", os.O_WRONLY | os.O_CREAT | os.O_TRUNC | os.O_NOFOLLOW, 0o600), "w", encoding="utf-8") as f:
        json.dump(v, f, ensure_ascii=False)
    os.replace(p + ".new", p)
def move(src, dst):
    if os.path.islink(src) or os.path.islink(dst):
        die("读不出这个 Hermes 的记忆设置：先看看它是不是正常")
    if os.path.isdir(src):
        os.makedirs(dst, mode=0o700, exist_ok=True)
        for f in os.listdir(src):
            os.replace(src + "/" + f, dst + "/" + f)
def ready():
    for _ in range(120):
        try:
            return socket.create_connection(("127.0.0.1", 8642), 2).close()
        except OSError:
            time.sleep(1)
    die("Hermes 没有起来：到“已安装”里看它的状态")
# 试连只允许直达选中的服务，不能把密钥发给环境代理或重定向地址。
class DirectOnly(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None
def ask(url, key):
    client = urllib.request.build_opener(urllib.request.ProxyHandler({}), DirectOnly())
    req = urllib.request.Request(url + "/v1/default/banks", headers={"Authorization": "Bearer " + key})
    with client.open(req, timeout=10) as response:
        if response.status != 200:
            raise OSError("Hindsight 未就绪")
def hermes(name, *args, wait=180):
    try:
        r = subprocess.run(["hermes"] + (["-p", name] if name else []) + list(args), stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, encoding="utf-8", errors="replace", timeout=wait)
        return r.returncode, r.stdout.strip()
    except subprocess.TimeoutExpired:
        return 1, ""
def provider(name):
    code, out = hermes(name, "config", "get", "memory.provider")
    if code:
        die("读不出这个 Hermes 的记忆设置：先看看它是不是正常")
    v = out.splitlines()[-1].strip().strip("\"'") if out else ""
    return "" if v in ("null", "None") else v
def available(name):
    code, out = hermes(name, "memory", "status")
    return code == 0 and re.search(r"Status:\s+available\b", out) is not None
def pinned(h):
    try:
        with open(h + "/.env", encoding="utf-8", errors="replace") as f:
            return os.environ.get("HINDSIGHT_BANK_ID") or re.search(r"^\s*(export\s+)?HINDSIGHT_BANK_ID\s*=\s*\S", f.read(), re.M)
    except OSError:
        return os.environ.get("HINDSIGHT_BANK_ID")
homes = [("", D)] + [(os.path.basename(p), p) for p in sorted(glob.glob(D + "/profiles/*")) if os.path.isdir(p)]
cfg = lambda h: h + "/hindsight/config.json"
tag = lambda h: h + "/hindsight/hostower.json"
def owner(h):
    # 只管理真实的助手目录。不能把从卷里读出来的任意内容当成待发队列的目录名。
    if os.path.realpath(h) != h or os.path.islink(h + "/hindsight") or os.path.islink(tag(h)) or os.path.islink(cfg(h)):
        die("读不出这个 Hermes 的记忆设置：先看看它是不是正常")
    current = load(tag(h)).get("who") or ""
    if current and (not isinstance(current, str) or not re.fullmatch(r"p[0-9a-f]{8}", current)):
        die("读不出这个 Hermes 的记忆设置：先看看它是不是正常")
    return current
mine = [(n, h) for n, h in homes if owner(h) and who in (owner(h), "any")]
if op == "on":
    url, size, key = sys.argv[3], int(sys.argv[4]), sys.stdin.readline().strip()
    if not re.fullmatch("[0-9a-f]{64}", key):
        die("没有收到密钥")
    for n, h in homes:
        if owner(h) not in ("", who):
            die("这个 Hermes 接着别人的记忆：先断开，再接")
        if pinned(h):
            die("这个 Hermes 的 .env 里写着 HINDSIGHT_BANK_ID，会记到别处去：先删掉那一行，再接")
        configured = provider(n)
        if configured and (not owner(h) or configured != "hindsight"):
            die("这个 Hermes 已经在用别的长期记忆（" + configured + "）：先在它那边关掉，再接")
    end = time.time() + 150
    while True:
        try:
            ask(url, key)
            break
        except urllib.error.HTTPError as e:
            if e.code in (401, 403):
                die("Hindsight 不认这把密钥：在“记忆”里点“修好”，再接一次")
        except (OSError, http.client.HTTPException):
            pass
        if time.time() > end:
            die("从这个 Hermes 连不上 " + url + "：看看 Hindsight 是不是正常；在两台主机上时，再看看它们之间的隧道和防火墙")
        time.sleep(3)
    for n, h in homes:
        t, s = load(tag(h)), h + "/hindsight/unsent-"
        if owner(h) != who:
            move(s + "retains", s + "other")
            move(s + who, s + "retains")
        t["who"] = who
        save(tag(h), t)
        save(cfg(h), dict(mode="local_external", api_url=url, api_key=key, bank_id=who, recall_sync=True, recall_min_scores={"semantic": 0.42}, recall_max_tokens=size))
        # 只有明确选择重新接入时才检测并修复重建后失效的依赖。更新、重建本身不安装插件。
        repair = sys.argv[5:] == ["repair-plugin"]
        if sys.argv[5:] != ["reuse"] and (not t.get("ready") or (repair and not available(n))):
            force = ["--force"] if os.path.isdir(h + "/plugins/hindsight") else []
            code, _ = hermes(n, "plugins", "install", "hindsight", "--enable", "--yes-deps", *force, wait=1800)
            if code or provider(n) != "hindsight":
                die("记忆插件没装上：这台主机要能打开 github.com 和 pypi.org，确认后再试一次")
        elif hermes(n, "config", "set", "memory.provider", "hindsight")[0]:
            die("改不了 Hermes 的记忆设置")
elif op == "test":
    if not mine:
        die("没接上：再试一次")
    ready()
    for n, h in mine:
        t = load(tag(h))
        t["ready"] = available(n)
        save(tag(h), t)
        if not t["ready"]:
            die("记忆插件装上了，但没跑起来：再接一次会重装，还不行就先更新 Hermes")
        current = load(cfg(h))
        if current.get("api_url") != sys.argv[3]:
            die("没接上：再试一次")
        try:  # 地址或密钥填错时 hermes memory status 照样显示 available：带着写进去的密钥真的连一次
            ask(sys.argv[3], current.get("api_key") or "")
        except (OSError, ValueError, http.client.HTTPException):
            die("没接上：再试一次")
elif op == "size":
    if not mine:
        die("这个 Hermes 没接着他的记忆：先断开，再重新接")
    for n, h in mine:
        c = load(cfg(h))
        c["recall_max_tokens"] = int(sys.argv[3])
        save(cfg(h), c)
elif op == "off":
    if not mine:
        sys.exit(9)
    for n, h in mine:
        if hermes(n, "memory", "off")[0]:
            die("改不了 Hermes 的记忆设置")
elif op == "clean":
    for n, h in mine:
        c, t, s = load(cfg(h)), load(tag(h)), h + "/hindsight/unsent-"
        c.pop("api_key", None)
        save(cfg(h), c)
        move(s + "retains", s + owner(h))
        t["who"] = ""
        save(tag(h), t)
    ready()
