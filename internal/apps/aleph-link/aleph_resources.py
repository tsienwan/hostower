# 在容器内由 hermes 用户运行。只有输入流、私有环境文件和短期回滚记录接触密钥。
import contextlib, hashlib, io, json, os, re, socket, stat, subprocess, sys, tempfile, time
import urllib.parse, urllib.request
from pathlib import Path
from ruamel.yaml import YAML

SERVICE = "hostower_aleph"
TOKEN = "HOSTOWER_ALEPH_TOKEN"
KEY = re.compile(r"aleph_res_[a-zA-Z0-9_-]{43}")
RESOURCE_SKILL = "__ALEPH_RESOURCE_SKILL__"
SKILL_VERSION = re.compile(r"(?:0|[1-9][0-9]{0,8})(?:\.(?:0|[1-9][0-9]{0,8})){2}")

class Refused(Exception):
    pass

class Unreachable(Refused):
    pass

@contextlib.contextmanager
def lock(base):
    # 容器内的共享锁同时覆盖插件与 Hostower 旧入口，不能同时改两个助手。
    import fcntl
    fd = os.open(base/".aleph-link.lock", os.O_NOFOLLOW | os.O_CREAT | os.O_RDWR, 0o600)
    try:
        fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
        yield
    finally:
        os.close(fd)

def require(ok, why="Aleph 资源配置不一致，请检查助手的配置"):
    if not ok:
        raise Refused(why)

def write(path, value, *, exclusive=False):
    require(not path.is_symlink())
    if value is None:
        path.unlink(missing_ok=True)
        return
    f = tempfile.NamedTemporaryFile(dir=path.parent, delete=False)
    tmp = Path(f.name)
    try:
        with f:
            f.write(value)
            f.flush()
            os.fsync(f.fileno())
        if exclusive:
            os.link(tmp, path)
        else:
            os.replace(tmp, path)
    finally:
        tmp.unlink(missing_ok=True)

def read(path):
    require(not path.is_symlink())
    return path.read_bytes() if path.exists() else None

def marker(path):
    raw = read(path)
    if raw is not None:
        data = json.loads(raw)
        require(data["version"] == 1)
        return data

def _skill_file(path):
    try:
        st = path.lstat()
    except FileNotFoundError:
        return None
    require(stat.S_ISREG(st.st_mode) and st.st_nlink == 1 and st.st_size <= 65536)
    fd = os.open(path, os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0) | getattr(os, "O_NONBLOCK", 0))
    with os.fdopen(fd, "rb") as f:
        require(os.path.samestat(st, os.fstat(fd)))
        return f.read(65537)

def _refresh_skill(home):
    # 现有会话沿用已保存的提示词。在 Hermes 支持时，按目标助手登记一次下轮刷新。
    # 与 sessions refresh-prompts 同一入口，不在插件中再次启动 Hermes 或重载网关。
    db = home/"state.db"
    if not db.is_symlink() and db.is_file() and db.stat().st_nlink == 1:
        from persistence_assembly import open_persistence, profile_scope
        scope = profile_scope(home=home)
        require(scope.profile_dir == home)
        with open_persistence(scope) as store:
            store.sessions.request_prompt_refresh(None)

def _skill_template():
    content = RESOURCE_SKILL.encode()
    if not content.startswith(b"---"):
        # 手动安装完整插件目录时，说明和脚本在同一份发布包内。
        source = Path(__file__).parent/"aleph-resources"/"SKILL.md"
        require(source.resolve() == source)
        content = _skill_file(source)
    require(content and content.startswith(b"---") and len(content) <= 65536)
    return content.replace(b"\r\n", b"\n")

def _skill_version(content):
    # 内嵌和手动复制的版本都来自同一个 SKILL.md 的开头，和插件版本、安装记录格式无关。
    lines = content.decode().splitlines()
    if not lines or lines[0] != "---":
        return ""
    header = lines[1:lines.index("---", 1)]
    versions = [line.partition(":")[2].strip() for line in header if line.startswith("version:")]
    if not versions:
        return ""
    require(len(versions) == 1 and SKILL_VERSION.fullmatch(versions[0]))
    return versions[0]

def _start_skill_folder(stamp, record):
    # 先在同一文件系统写好归属记录，再让正式目录可见。首次安装中断后，重试时只会
    # 看到尚未安装或有记录的目录。没有记录的同名目录即使为空，也不能判为本插件所有。
    folder = stamp.parent
    folder.parent.mkdir(mode=0o700, exist_ok=True)
    require(folder.parent.resolve() == folder.parent)
    with tempfile.TemporaryDirectory(dir=folder.parent, prefix=".hostower-skill-") as tmp:
        staged = Path(tmp)/folder.name
        staged.mkdir(mode=0o700)
        write(staged/stamp.name, record, exclusive=True)
        require(folder.parent.resolve() == folder.parent and not folder.is_symlink() and not folder.exists())
        staged.rename(folder)

def skill_info(home, action="status", *, expected=None, installed=None):
    # 技能只是使用说明，不包含地址、密钥或权限。仅管理本助手有安装记录且未手改的内容。
    require(action in ("status", "install", "remove", "connect", "disconnect"))
    require(home.resolve() == home and home.is_dir())
    folder = home/"skills"/"aleph-resources"
    require(not folder.parent.is_symlink() and not folder.is_symlink())
    path, stamp = folder/"SKILL.md", folder/".hostower-skill.json"
    owner = hashlib.sha256(os.fsencode(home)).hexdigest()
    raw = _skill_file(stamp)
    if raw is None:
        require(not folder.exists())
        saved, old, policy = None, None, "auto"
    else:
        saved = json.loads(raw)
        policy = saved["policy"]
        require(type(saved["version"]) is int and saved["version"] == 1 and saved["owner"] == owner
                and policy in ("auto", "manual", "disabled"))
        old = _skill_file(path)
        if old is not None:
            require(hashlib.sha256(old).hexdigest() in (saved["digest"], saved.get("previous")))
    content = _skill_template()
    latest = _skill_version(content)
    require(latest)
    version = ""
    if old is not None:
        # 安装中断时以实际落盘文件的摘要选择对应版本。未标版的旧记录只能认确实一样的内容。
        field = "skill_version" if hashlib.sha256(old).hexdigest() == saved["digest"] else "previous_version"
        declared = _skill_version(old)
        version = saved.get(field, declared)
        require(isinstance(version, str) and (not version or SKILL_VERSION.fullmatch(version)))
        require(not declared or declared == version)
    def info(state, version=""):
        result = dict(state=state, skill_latest=latest)
        if version:
            result["skill_version"] = version
        return result
    if old is None:
        state = "disabled" if policy == "disabled" else "available"
    elif old == content:
        state = "installed"
    elif version and tuple(map(int, version.split("."))) >= tuple(map(int, latest.split("."))):
        # 版本冲突时不覆盖、不降级。只允许核对过双方版本的显式卸载或断开自动安装。
        # 用户文件、手改内容、无归属的目录在前面已经拒绝，不能走到这里。
        require(action in ("status", "disconnect") or
                (action == "remove" and expected == latest and installed == version))
        state = "conflict"
    else:
        state = "update"
    if expected is not None or installed is not None:
        require(expected == latest and installed == version)
    # 手工安装不依赖授权。明确移除后，重接、容器重建、旧配对升级都不能偷偷装回。
    if action == "status" or (action in ("connect", "disconnect") and policy != "auto"):
        return info(state, version)
    # 读取模板期间用户可能刚刚改过说明，不能据旧快照删除文件或更新安装记录。
    require(folder.resolve() == folder and _skill_file(stamp) == raw and _skill_file(path) == old)
    if action == "disconnect" and saved is None:
        return info("available")
    # 首次手工安装或明确移除后再安装才转入手工管理。只更新内容时沿用原策略。
    if action == "install" and (old is None or policy == "disabled"):
        policy = "manual"
    elif action == "remove":
        policy = "disabled"
    # 断开只清理自动安装的说明，保留归属记录和用户增添的文件。重接时可恢复自动安装。
    if action in ("remove", "disconnect"):
        content = None
    mark = dict(version=1, owner=owner, policy=policy, skill_version=latest if content else "",
                digest=hashlib.sha256(content).hexdigest() if content else None)
    result = {"disconnect": "available", "remove": "disabled"}.get(action, "installed")
    if saved == mark and old == content:
        return info(result, mark["skill_version"])
    # 写到一半中断也能识别升级前后的内容，不会据此接管手改文件。
    updating = dict(mark, previous=hashlib.sha256(old).hexdigest(), previous_version=version) if old and old != content else mark
    record = json.dumps(updating).encode()
    if raw is None:
        _start_skill_folder(stamp, record)
    else:
        write(stamp, record)
    require(folder.resolve() == folder and _skill_file(stamp) == record and _skill_file(path) == old)
    if old != content:
        write(path, content, exclusive=old is None)
    if updating != mark:
        require(folder.resolve() == folder and _skill_file(stamp) == record and _skill_file(path) == content)
        write(stamp, json.dumps(mark).encode())
    if old != content:
        with contextlib.suppress(Exception):
            _refresh_skill(home)
    return info(result, latest if content else "")

def resource_skill(home, action="status"):
    return skill_info(home, action)["state"]

def sync_skill(home, connected):
    # 用户自有技能、只读目录和旧 Hermes 不支持的刷新都不能影响授权或回滚。
    with contextlib.suppress(Exception):
        resource_skill(home, "connect" if connected else "disconnect")

def binding(home):
    # 同一个 Hermes 网关可加载多份配置。子助手不能继承默认助手的同名变量。
    variable = TOKEN if home.parent.name != "profiles" else TOKEN+"_PROFILE_"+home.name.upper().replace("-", "_")
    return variable, re.compile(r"^\s*(?:export\s+)?("+TOKEN+"|"+re.escape(variable)+r")\s*=")

def signature(home, env, config, mark):
    # 网关或用户可随时修改别的 MCP、模型和环境变量。只比较本工具及相关变量，绝不回写旧文件。
    _, entry = binding(home)
    managed = [s for s in (env or b"").decode().splitlines() if entry.match(s)]
    cfg = YAML().load(config or b"{}")
    if cfg is None:
        cfg = {}
    require(isinstance(cfg, dict))
    servers = cfg.get("mcp_servers")
    if servers is None:
        servers = {}
    require(isinstance(servers, dict))
    section = {SERVICE: servers[SERVICE]} if SERVICE in servers else {}
    return [hashlib.sha256(raw).hexdigest() if raw is not None else None
            for raw in (json.dumps(managed).encode(), json.dumps(section, sort_keys=True).encode(), mark)]

def snapshot(home):
    return signature(home, read(home/".env"), read(home/"config.yaml"), read(home/".hostower-aleph.json"))

def spec(url, variable=TOKEN):
    return {"url": url, "headers": {"Authorization": "Bearer $"+"{"+variable+"}"}, "skip_preflight": True}

def authority(url):
    # 每位助手的同机专网别名不同。授权编号属于 Aleph 实例，不能把两个实例的 legacy 视作同一份授权。
    address = urllib.parse.urlsplit(url)
    name = address.hostname
    if address.scheme == "http" and address.port == 8660:
        name = re.sub(r"-hw-ar-[0-9a-f]{20}$", "", name)
    return address.scheme, name, address.port or 443

class Direct(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *unused):
        return None

def inspect_grant(url, key, mode):
    require(KEY.fullmatch(key), "请使用 Aleph 资源授权的密钥")
    client = urllib.request.build_opener(urllib.request.ProxyHandler({}), Direct())
    def rpc(i, method, params):
        body = json.dumps(dict(jsonrpc="2.0", method=method, params=params, id=i)).encode()
        req = urllib.request.Request(url, body, headers={"Content-Type":"application/json", "Accept":"application/json", "Authorization":"Bearer "+key})
        try:
            with client.open(req, timeout=12) as res:
                require(res.status == 200 and res.url == url)
                data = json.loads(res.read(65537))
                require(data["jsonrpc"] == "2.0" and data["id"] == i and "error" not in data)
                return data["result"]
        except Exception:
            raise Unreachable("连不上 Aleph，请检查地址、证书和授权")
    info = rpc(1, "initialize", dict(protocolVersion="2025-06-18", capabilities={}, clientInfo=dict(name="hostower", version="1")))
    require(info["serverInfo"]["name"] == "aleph-resources")
    data = rpc(2, "tools/list", {})
    meta = data.get("_meta", {}).get("aleph", {})
    tools = sorted(t.get("name") for t in data["tools"])
    expected = ["find_resources"] if mode == "search" else ["find_resources", "list_downloads", "save_resource"]
    require(mode in ("search", "confirm", "auto") and mode == meta.get("mode") and
            not data.get("nextCursor") and tools == expected and
            re.fullmatch(r"legacy|[0-9a-f]{16}", meta.get("id", "")) and
            type(meta.get("limit")) is int and 1 <= meta["limit"] <= 20,
            "Aleph 返回的授权或工具与所选权限不符")
    return dict(version=1, url=url, mode=mode, grant=meta["id"], limit=meta["limit"])

def separate_grant(base, home, target):
    # 一份授权的任务、目录和搜索结果共用，不能交给本容器的另一个助手。
    for other in [base, *(base/"profiles").glob("*")]:
        if other == home or not other.is_dir() or other.is_symlink():
            continue
        # 直连只能在同一授权下换钥或断开，未确认前保留该授权；不阻塞其他助手的独立授权。
        pending = marker(other/".hostower-aleph-pending.json")
        if pending:
            request = pending.get("request")
            require(request and (pending["old"] or pending["new"]) and request["grant"] != target["grant"] and
                    all(not x or x["grant"] == request["grant"] for x in (pending["old"], pending["new"])),
                    "上一次接入中断，请先恢复")
        item = marker(other/".hostower-aleph.json")
        # 新授权编号随机生成，改用同一实例的其他地址也不能复用。只有旧版固定编号需区分来源。
        require(not item or item["grant"] != target["grant"] or
                (target["grant"] == "legacy" and authority(item["url"]) != authority(target["url"])),
                "这份授权已给其他助手使用，请单独授权")

def apply_change(home, op, mode, url, expected="", *, link=None):
    config, env = home/"config.yaml", home/".env"
    mark, pending = home/".hostower-aleph.json", home/".hostower-aleph-pending.json"
    def persist(path, obj):
        write(path, None if obj is None else json.dumps(obj).encode())
    journal = marker(pending)
    # 面板的旧版恢复、提交命令不能越过直连事务的身份核对。
    if journal and "request" in journal:
        require(link and link.get("request") == journal["request"], "上一次接入中断，请先恢复")
    if op == "commit":
        apply_skill = journal and "restored" not in journal and marker(mark) == journal["new"]
        pending.unlink()
        if apply_skill:
            sync_skill(home, bool(journal["new"]))
        return
    yaml = YAML()
    yaml.preserve_quotes = True
    yaml.width = 4096
    config_raw, env_raw = read(config), read(env)
    cfg = yaml.load(config_raw or b"{}")
    if cfg is None:
        cfg = {}
    require(isinstance(cfg, dict))
    servers = cfg.get("mcp_servers")
    if servers is None:
        servers = {}
    require(isinstance(servers, dict))
    lines = (env_raw or b"").decode().splitlines(keepends=True)
    variable, entry = binding(home)
    matches = [s for s in lines if entry.match(s)]
    current = marker(mark)
    def unmanaged():
        # 真正接入前的孤网清理与手动恢复须遵循同样的判断，不能先断开手动配置的网络再报冲突。
        tools = str(servers)
        return (SERVICE in servers or "aleph_resources" in servers or "/agent-resources" in tools
                or TOKEN in tools or matches or KEY.search(tools) or any(KEY.search(line) for line in lines))
    if op == "recover-status":
        if journal is not None:
            print("pending")
            return
        require(current is None and not unmanaged(), "没有需要恢复的配置")
        print("empty")
        return
    def update(dest, token, name):
        require(read(env) == env_raw and read(config) == config_raw, "配置正在变化，稍后再试")
        require(name in (TOKEN, variable))
        if link and op != "rollback":
            journal.update(request=link["request"], before=snapshot(home),
                           key_hash=hashlib.sha256(token.encode()).hexdigest(),
                           had_env=env_raw is not None, had_config=config_raw is not None,
                           had_servers="mcp_servers" in cfg, null_servers=cfg.get("mcp_servers") is None)
        kept = "".join(s for s in lines if not entry.match(s))
        if dest:
            require(KEY.fullmatch(token))
            if kept and not kept.endswith("\n"):
                kept += "\n"
            kept += name+"='"+token+"'\n"
            servers[SERVICE] = spec(dest["url"], name)
            cfg["mcp_servers"] = servers
        else:
            servers.pop(SERVICE, None)
            if link and op == "rollback" and not servers:
                if not journal["had_servers"]:
                    cfg.pop("mcp_servers", None)
                elif journal["null_servers"]:
                    cfg["mcp_servers"] = None
        out = io.StringIO()
        yaml.dump(cfg, out)
        next_env = kept.encode() if kept or env_raw is not None else None
        next_config = out.getvalue().encode()
        next_mark = json.dumps(dest).encode() if dest else None
        if link:
            # 先写日志，断电后只允许恢复我们自己准备或部分写入的文件。
            if op == "rollback":
                if not kept and not journal["had_env"]:
                    next_env = None
                if not cfg and not journal["had_config"] and next_config.strip() == b"{}":
                    next_config = None
            journal["restored" if op == "rollback" else "prepared"] = signature(home, next_env, next_config, next_mark)
            persist(pending, journal)
        write(env, next_env)
        write(config, next_config)
        write(mark, next_mark)
    if op == "rollback":
        require(journal, "没有需要恢复的配置")
        allowed = [spec(x["url"], name) for x in (journal["old"], journal["new"]) if x for name in (TOKEN, variable)]
        require(SERVICE not in servers or servers[SERVICE] in allowed)
        require(current in (journal["old"], journal["new"]))
        update(journal["old"], journal["token"], journal.get("variable", TOKEN))
        # 网关重载也可能失败，成功之前保留恢复记录。
        if link is None:
            print("keep" if journal["old"] and journal["old"]["url"].startswith("http://") else "drop")
        return
    if op in ("connect", "disconnect", "check", "status"):
        require(not journal, "上一次接入中断，请先恢复")
    before, previous = "", variable
    if current:
        require(len(matches) == 1)
        previous = entry.match(matches[0]).group(1)
        require(link is None or previous == variable, "请先在面板中重新接入这位助手")
        require(servers.get(SERVICE) == spec(current["url"], previous))
        before = matches[0].partition("=")[2].strip().strip("'")
        require(KEY.fullmatch(before))
    else:
        require(SERVICE not in servers and not matches, "同名的工具或变量已存在，未改动")
    if op == "status":
        require(current or not unmanaged(), "同名的工具或变量已存在，未改动")
        require(not current or not url or current["url"] == url, "更换地址前请先断开原连接")
        if link is not None:
            return current
        print("bound" if current else "empty")
        return
    if op in ("check", "verified"):
        require(current is not None, "这个助手没有托管的 Aleph 连接")
        verified = inspect_grant(current["url"], before, current["mode"])
        # 限额由 Aleph 在每次保存时执行，单独调整不换密钥，也不需要重新接入。
        require(verified == dict(current, limit=verified["limit"]), "Aleph 的授权已变化，请重新接入")
        args = ["hermes"] + (["-p", profile] if profile else [])
        result = subprocess.run(args + ["mcp", "test", SERVICE], stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=90)
        require(result.returncode == 0, "Hermes 试连 Aleph 失败")
        if op == "check":
            sync_skill(home, True)
        print("hostower: Aleph MCP ✓", verified["grant"], verified["mode"], verified["limit"])
        print("hostower: 试连验证的是助手配置，无法确认常驻会话使用的授权。接入后请新开会话试搜。")
        return
    if op == "removed":
        require(current is None)
        return
    require(op in ("connect", "disconnect"))
    # 直连接口只能管理当前助手、当前地址上的同一份授权，不接管别人或用户手填的配置。
    if link is not None:
        require(current or not unmanaged(), "同名的工具或变量已存在，未改动")
        require(not current or (current["url"] == url and current["grant"] == link["grant"]))
        if op == "disconnect":
            if not current:
                return False
            require(current["mode"] == mode)
    target, key = None, ""
    if op == "connect":
        # 手填的工具可以自取名字，不能悄悄叠加第二份权限或替换用户配置。
        require(not any(k == "aleph_resources" or "/agent-resources" in str(v) or TOKEN in str(v)
                        or KEY.search(str(v)) for k, v in servers.items() if k != SERVICE),
                "同名的工具或变量已存在，未改动")
        require(not current or current["url"] == url, "更换地址前请先断开原连接")
        key = link["key"] if link is not None else sys.stdin.readline().strip()
        if expected:
            # 密钥可能在审批期间被替换。先核对授权编号，再向适配器发起第一次请求。
            digest = hashlib.sha256(key.encode()).hexdigest()
            grant = hashlib.sha256(("hostower/search-relay/grant/" + digest).encode()).hexdigest()[:16]
            require(mode == "search" and grant == expected, "请选择与搜索适配器匹配的只读授权")
        if link is not None:
            # 直连第一遍只做本地核对。网关释放所有锁再探测网络，第二遍重新核对后才落盘。
            separate_grant(link["base"], home, link)
            files = snapshot(home)
            if link["probe"] is None:
                return files
            require(files == link["probe"]["files"])
            target = link["probe"]["target"]
            require(target["grant"] == link["grant"] and target["mode"] == mode and target["url"] == url)
        else:
            target = inspect_grant(url, key, mode)
            separate_grant(Path("/opt/data"), home, target)
        if expected:
            require(target["grant"] == expected, "请选择与搜索适配器匹配的只读授权")
    else:
        require(current is not None, "这个助手没有托管的 Aleph 连接")
    # 核对 Aleph 时助手可能已被删除、同名重建。落盘前再核对一次身份与配置。
    if link is not None:
        require(link["unchanged"]() and current == marker(mark) and not marker(pending))
        require(read(env) == env_raw and read(config) == config_raw)
    journal = dict(version=1, old=current, new=target, token=before, variable=previous)
    if link:
        update(target, key, variable)
        return
    persist(pending, journal)
    try:
        update(target, key, variable)
    except Exception:
        apply_change(home, "rollback", mode, url)
        pending.unlink()
        raise

def wait_profile(home, timeout):
    # 只向本机网关询问这个助手是否由它服务。控制接口没有公开已载入的 MCP 授权。
    from gateway.control_socket import query_gateway_control
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        state = query_gateway_control(Path("/opt/data"), "resolve-profile", params={"home": str(home)}, timeout=3)
        if state and state.get("state") == "ready" and state.get("attachable") is True:
            try:
                socket.create_connection(("127.0.0.1", 8642), 2).close()
                return
            except OSError:
                pass
        time.sleep(1)
    raise Refused("Hermes 重载失败")

def main():
    global profile
    op, profile, mode, url = sys.argv[1:5]
    expected = sys.argv[5] if len(sys.argv) > 5 else ""
    base = Path("/opt/data")
    home = base/"profiles"/profile if profile else base
    require(home.is_dir() and home.resolve() == home, "这个 Hermes 里没有该助手")
    sys.path.insert(0, "/opt/hermes")
    if op in ("idle", "reload-profile"):
        # 默认助手重启会涉及整个实例。只改智能体时只询问它自己的工作。
        from hermes_cli.gateway_lifecycle_guards import live_work
        # 克隆已完成时网关可能尚未发现新助手（每 30 秒重扫）。接入先等它就绪再查忙闲，
        # 不能先写入授权再试重载。只有接入带 mode，不拦截没有就绪的助手的恢复和断开。
        if op == "idle" and profile and mode:
            wait_profile(home, 45)
        work = live_work(base, profile=profile or None)
        require(work is not None and work.get("active_agents") == 0 and work.get("active_work") == [],
                "Hermes 正忙或无法确认空闲，请稍后再试")
        if op == "reload-profile":
            result = subprocess.run(["hermes", "-p", profile, "gateway", "restart"],
                stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=90)
            require(result.returncode == 0 and b"restarted by the host gateway" in result.stdout, "Hermes 重载失败")
        return
    if op in ("verified", "removed", "ready", "check"):
        wait_profile(home, 8 if op == "check" else 120)
        if op == "ready":
            return
    with lock(base):
        apply_change(home, op, mode, url, expected)

if __name__ == "__main__":
    try:
        main()
    except Refused as exc:
        print("hostower:", exc)
        sys.exit(1)
    except Exception:
        print("hostower: Aleph 资源配置不一致，请检查助手的配置")
        sys.exit(1)
