"""Hermes API 服务的 Aleph 接入插件。插件不提供命令、文件或通用配置接口。"""
import hashlib
import ipaddress
import json
import os
import re
import secrets
import subprocess
import sys
import threading
import urllib.parse

from . import proactive
from .aleph_resources import KEY, SKILL_VERSION, Refused, Unreachable, apply_change, inspect_grant, lock, marker, read, require, skill_info, snapshot, sync_skill, write

_SLOTS = threading.BoundedSemaphore(2)
_PROFILE = re.compile(r"[a-z0-9][a-z0-9-]{0,39}")
_HOST = re.compile(r"[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?")
_TX = re.compile("[0-9a-f]{32}")


def _endpoint(origin):
    # 只连部署者事先指定的精确地址，不跟随重定向，不从连接请求中获取目标。
    parsed = urllib.parse.urlsplit(origin)
    host = parsed.hostname or ""
    port = parsed.port
    # 只有面板在受管绑定中同时注入的精确来源才允许走专网或隧道。
    if parsed.scheme == "http":
        binding = os.getenv("HERMES_ALEPH_BINDING", "")
        peer = os.getenv("HERMES_ALEPH_PEER", "")
        if (not _TX.fullmatch(binding) or not re.fullmatch(r"[a-z0-9][a-z0-9-]{0,30}", peer)
                or not port or origin != f"http://{host}:{port}"):
            raise ValueError()
        if host != f"{peer}-hw-ab-{binding[:20]}" or port != 8660:
            # 与面板 ValidBind 的私网和共享地址空间一致，不能放行环回、链路本地或公网。
            ip = ipaddress.IPv4Address(host)
            private = ("100.64.0.0/10", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16")  # hygiene:allow 标准网段
            if str(ip) != host or not any(ip in ipaddress.IPv4Network(net) for net in private):
                raise ValueError()
        return origin + "/agent-resources"
    if ":" in host:
        address = ipaddress.IPv6Address(host)
        parsed_ip = address.ipv4_mapped or address
        if ("%" in host or origin != "https://[" + host + "]" + (":" + str(port) if port else "")
                or parsed_ip.is_loopback or parsed_ip.is_unspecified or parsed_ip.is_multicast or parsed_ip.is_link_local):
            raise ValueError()
        return origin + "/agent-resources"
    if (not host or not re.fullmatch(r"https://[a-z0-9.:-]{1,290}", origin)
            or origin != "https://" + host + (":" + str(port) if port else "")
            or "." not in host or host.endswith(".localhost")
            or not all(_HOST.fullmatch(label) for label in host.split("."))):
        raise ValueError()
    if all(re.fullmatch(r"0x[0-9a-f]+|[0-9]+", label) for label in host.split(".")):
        address = ipaddress.IPv4Address(host)
        if address.is_loopback or address.is_unspecified or address.is_multicast or address.is_link_local:
            raise ValueError()
    return origin + "/agent-resources"


def _identity(home, scope, create=True):
    # 实例和每位助手各自保留一个随机标记。重建容器不丢，删除同名助手再新建则不复用。
    path = home / ".aleph-link-id"
    raw = read(path)
    if raw is None and create:
        raw = json.dumps(dict(version=1, nonce=secrets.token_hex(16))).encode()
        write(path, raw)
    obj = json.loads(raw)
    if obj["version"] != 1 or not re.fullmatch("[0-9a-f]{32}", obj["nonce"]):
        raise ValueError()
    return hashlib.sha256((scope + "/" + obj["nonce"]).encode()).hexdigest()[:32]


def _display_name(home, profile, meta):
    title = meta.get("bot_title") or meta.get("display_name")
    # 旧的 Hostower 智能体未设置 Hermes 的展示名。只识别面板生成的固定开头，
    # 不返回职责、设定或文件内容，识别不到就保留智能体编号。
    if not title and re.fullmatch(r"[a-z0-9-]{2,24}-[a-f0-9]{6}", profile):
        path = home / "SOUL.md"
        try:
            if path.is_file() and not path.is_symlink():
                with path.open("rb") as f:
                    match = re.match(r"你叫「([^「」\r\n]{1,80})」。", f.read(352).decode(errors="ignore"))
                if match:
                    title = match[1].strip()
        except OSError:
            pass
    if (not title or "aleph_res_" in title or not title.isprintable()
            or os.environ.get("API_SERVER_KEY") and os.environ["API_SERVER_KEY"] in title):
        return profile or "Hermes"
    return title[:80]


def _profiles(base):
    from hermes_cli.profiles import profiles_to_serve, read_profile_meta
    from hermes_cli.config import load_config

    multiplex = (load_config().get("gateway") or {}).get("multiplex_profiles") is not False
    for name, home in profiles_to_serve(multiplex):
        if name == "default":
            profile = ""
        elif name == "current" or not _PROFILE.fullmatch(name):
            continue
        else:
            profile = name
        expected = base / "profiles" / profile if profile else base
        if home != expected or home.resolve() != expected or not home.is_dir():
            continue
        yield profile, _display_name(home, profile, read_profile_meta(home)), home


def _targets(instance, url, profiles):
    rows = []
    for name, (title, home) in profiles.items():
        row = dict(profile=name, name=title, online=False, state="conflict")
        try:
            skill = skill_info(home)
            row["skill"] = skill.pop("state")
            row.update(skill)
        except Exception:
            row["skill"] = "conflict"
        try:
            row["identity"] = _identity(home, instance + "/" + name)
            pending = marker(home / ".hostower-aleph-pending.json")
            if pending:
                current = pending["request"]
                require(current["profile"] == name and current["bridge"] == instance and current["url"] == url
                        and current["identity"] == row["identity"])
                _verify_pending(home, pending)
                if pending["new"]:
                    require(_TX.fullmatch(current["transaction"]))
                    row["transaction"] = current["transaction"]
            else:
                current = apply_change(home, "status", "", url, link={})
            if current:
                if (not re.fullmatch(r"[0-9a-f]{16}", current["grant"])
                        or current["mode"] not in ("search", "confirm", "auto")):
                    raise Refused()
                row.update(state="managed", url=url, grant=current["grant"], mode=current["mode"])
            else:
                row.update(state="empty")
            row["online"] = True
        except Exception:
            # 一份损坏的 YAML 或过期的标记只影响它所属的助手。
            pass
        rows.append(row)
    result = dict(version=1, instance=instance, url=url, targets=rows, proactive=True)
    binding = os.getenv("HERMES_ALEPH_BINDING", "")
    if _TX.fullmatch(binding):
        result["binding"] = binding
    return 200, result


def _verify_pending(home, journal):
    req = journal["request"]
    require(bool(journal["new"]) == ("transaction" in req))
    require(all((journal["new"] or journal["old"])[k] == req[k] for k in ("mode", "url", "grant")))
    require(not journal["old"] or all(journal["old"][k] == req[k] for k in ("url", "grant")))
    actual = snapshot(home)
    # 允许在三次原子替换之间中断。发现手动变更立即停下，不能据旧日志改回去。
    require(all(actual[i] in (journal["before"][i], journal["prepared"][i],
                             journal.get("restored", journal["before"])[i]) for i in range(3)))
    return actual


def _disconnect(home, link):
    pending = marker(home / ".hostower-aleph-pending.json")
    if pending:
        # 断开没有单独的确认步骤。只允许原助手和授权重试刚才被中断的操作。
        require(pending.get("request") == link["request"])
        actual = _verify_pending(home, pending)
        if actual != pending["prepared"] and actual != pending["before"]:
            apply_change(home, "rollback", "", "", link=link)
        apply_change(home, "commit", "", "", link=link)
    if apply_change(home, "disconnect", link["mode"], link["url"], link=link) is not False:
        apply_change(home, "commit", "", "", link=link)


def _transaction(home, op, link):
    req = link["request"]
    pending = marker(home / ".hostower-aleph-pending.json")
    path = home / ".aleph-link-receipts.json"
    receipts = (marker(path) or {}).get("items", [])
    prior = next((v for v in receipts if v["request"]["transaction"] == req["transaction"]), None)
    if pending:
        require(pending.get("request") == req)
        actual = _verify_pending(home, pending)
        if op == "connect":
            require(not prior and "restored" not in pending and actual == pending["prepared"])
            require(pending["key_hash"] == hashlib.sha256(link["key"].encode()).hexdigest())
            return
    if prior:
        # 已经处理过的重试只查回执，不能修改新授权或把已提交的事务回滚。
        require(prior["request"] == req and prior["op"] == op and prior["files"] == snapshot(home))
        if pending:
            apply_change(home, "commit", "", "", link=link)
        return
    if op == "connect":
        # 网络探测期间收到的撤回必须优先。即使旧回执已被挤出最近记录也不能写入。
        if link["probe"] is not None:
            require(link["probe"]["history"] == receipts)
        files = apply_change(home, op, req["mode"], req["url"], link=link)
        if files is not None:
            return dict(files=files, history=receipts)
        return
    if op == "finalize":
        require(pending and "restored" not in pending and actual == pending["prepared"])
    elif pending and actual != pending.get("restored") and actual != pending["before"]:
        apply_change(home, "rollback", "", "", link=link)
        require(snapshot(home) == marker(home / ".hostower-aleph-pending.json")["restored"])
    # 先保留最近的无密钥回执，再清除含旧密钥的日志。未送达的接入也记回滚，拒绝晚到的请求。
    receipts.append(dict(request=req, op=op, files=snapshot(home)))
    write(path, json.dumps(dict(version=1, items=receipts[-32:])).encode())
    if pending:
        apply_change(home, "commit", "", "", link=link)


def _change(base, instance, url, profiles, op, body, probe):
    from hermes_cli.config_backend import path_write_lock

    fields = {"version", "bridge", "identity", "profile", "url", "grant", "mode"}
    if op != "disconnect":
        fields.add("transaction")
    if op == "connect":
        fields.add("key")
    if (op not in ("connect", "disconnect", "finalize", "rollback") or not isinstance(body, dict) or set(body) != fields
            or type(body["version"]) is not int or body["version"] != 1
            or any(not isinstance(body[k], str) for k in fields - {"version"})
            or not re.fullmatch("[0-9a-f]{16}", body["grant"])
            or op != "disconnect" and not _TX.fullmatch(body["transaction"])
            or body["mode"] not in ("search", "confirm", "auto")
            or op == "connect" and not KEY.fullmatch(body["key"])):
        return 400, {"error": "invalid"}
    profile = body["profile"]
    if profile not in profiles or body["bridge"] != instance or body["url"] != url:
        return 403, {"error": "denied"}
    _, home = profiles[profile]
    def unchanged():
        return (home.is_dir() and home.resolve() == home
                and (home / ".aleph-link-id").is_file()
                and body["identity"] == _identity(home, instance + "/" + profile, create=False))
    with path_write_lock(home / "config.yaml", "config"), path_write_lock(home / ".env"):
        if not unchanged():
            return 403, {"error": "denied"}
        # 受管助手和手动安装的插件用同一套授权握手、并发保护和失败回退。
        link = dict(body, base=base, unchanged=unchanged, probe=probe)
        link["request"] = {k: v for k, v in body.items() if k != "key"}
        if op == "disconnect":
            _disconnect(home, link)
        else:
            needed = _transaction(home, op, link)
            if needed is not None:
                return None, needed
    # 新配置由网关定期重新发现。仅表示已落盘，不声称所有常驻会话都已重载。
    result = dict(version=1, bridge=instance, profile=profile, identity=body["identity"],
                  grant=body["grant"], mode=body["mode"], reload=True)
    if "transaction" in body:
        result["transaction"] = body["transaction"]
    return 200, result


def _skill_change(instance, profiles, body):
    fields = {"version", "instance", "profile", "identity", "skill", "action"}
    pins = {"expected_version", "installed_version"}
    if (not isinstance(body, dict) or set(body) not in (fields, fields | pins)
            or type(body["version"]) is not int or body["version"] != 1
            or any(not isinstance(body[k], str) for k in set(body) - {"version"})
            or "expected_version" in body and not SKILL_VERSION.fullmatch(body["expected_version"])
            or body.get("installed_version") and not SKILL_VERSION.fullmatch(body["installed_version"])
            or body["skill"] != "aleph-resources" or body["action"] not in ("install", "remove")):
        return 400, {"error": "invalid"}
    profile = body["profile"]
    if body["instance"] != instance or profile not in profiles:
        return 403, {"error": "denied"}
    _, home = profiles[profile]
    if (home.resolve() != home or not (home/".aleph-link-id").is_file()
            or _identity(home, instance + "/" + profile, create=False) != body["identity"]):
        return 403, {"error": "denied"}
    info = skill_info(home, body["action"], expected=body.get("expected_version"), installed=body.get("installed_version"))
    return 200, dict(version=1, instance=instance, profile=profile, identity=body["identity"],
                     skill="aleph-resources", **info)


def _locked(base, url, op, body, probe=None):
    with lock(base):
        instance = _identity(base, os.getenv("HERMES_ALEPH_INSTANCE", "") + "/" + url)
        profiles = {p: (title, home) for p, title, home in _profiles(base)}
        if op == "targets":
            return _targets(instance, url, profiles)
        if op == "skill":
            return _skill_change(instance, profiles, body)
        return _change(base, instance, url, profiles, op, body, probe)


def _proactive_home(base, url, body):
    with lock(base):
        if body["url"] != url or _endpoint(os.environ.get("HERMES_ALEPH_URL", "")) != url:
            return None
        instance = _identity(base, os.getenv("HERMES_ALEPH_INSTANCE", "") + "/" + url, create=False)
        if body["instance"] != instance:
            return None
        for profile, _, home in _profiles(base):
            if profile == body["profile"]:
                if ((home/".aleph-link-id").is_file()
                        and _identity(home, instance + "/" + profile, create=False) == body["identity"]):
                    return home
                return None


def _proactive(base, url, body):
    fields = {"instance", "profile", "identity", "url"}
    if (not isinstance(body, dict) or set(body) != fields | {"version", "now", "topics", "history"}
            or type(body["version"]) is not int or body["version"] != 1
            or any(not isinstance(body[k], str) for k in fields)):
        return 400, {"error": "invalid"}
    data = {k: body[k] for k in ("now", "topics", "history")}
    try:
        proactive.validate(data)
    except ValueError:
        return 400, {"error": "invalid"}
    home = _proactive_home(base, url, body)
    if home is None:
        return 403, {"error": "denied"}
    if not _SLOTS.acquire(blocking=False):
        return 429, {"error": "busy"}
    try:
        # 进程只拿到选定助手的目录。请求内容经标准输入传入，等待模型时不持有配置锁。
        env = dict(HOME=str(home), HERMES_HOME=str(home), PATH=os.defpath, LANG="C.UTF-8")
        # 沿用网关的解释器及已安装的包，既不依赖容器镜像的源码路径，也不从工作目录加载模块。
        result = subprocess.run([sys.executable, "-I", "-B", os.path.abspath(proactive.__file__)],
                                input=json.dumps(data).encode(), env=env, cwd="/", timeout=45,
                                stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, check=True)
        if len(result.stdout) > 4096:
            raise ValueError()
        answer = proactive.check_reply(json.loads(result.stdout), data["topics"])
        if any(key and key in answer["text"] for key in (os.getenv("API_SERVER_KEY"), os.getenv("HOSTOWER_ALEPH_TOKEN"))):
            raise ValueError()
    except (OSError, subprocess.SubprocessError, ValueError, RecursionError):
        return 502, {"error": "unreachable"}
    finally:
        _SLOTS.release()
    if _proactive_home(base, url, body) != home:
        return 403, {"error": "denied"}
    return 200, dict(version=1, instance=body["instance"], profile=body["profile"], identity=body["identity"], **answer)


def _handle(base, url, op, request):
    from gateway.platform_adapter import RouteResponse

    def reply(status, obj):
        return RouteResponse(status, json.dumps(obj), "application/json")

    if request.query or len(request.body) > (65536 if op == "proactive" else 2048):
        return reply(400, {"error": "invalid"})
    body = None
    if op != "targets":
        try:
            if request.content_type != "application/json":
                return reply(400, {"error": "invalid"})
            body = json.loads(request.body)
        except (ValueError, RecursionError):
            return reply(400, {"error": "invalid"})
    try:
        if op == "proactive":
            return reply(*_proactive(base, url, body))
        status, data = _locked(base, url, op, body)
        if status is None:
            # 等待 Aleph 时不能持有实例或配置文件锁，否则超时后发来的撤回也会被锁挡住。
            data["target"] = inspect_grant(url, body["key"], body["mode"])
            status, data = _locked(base, url, op, body, data)
        return reply(status, data)
    except Unreachable:
        return reply(502, {"error": "unreachable"})
    except Exception:
        # 不把远端报文、文件内容或密钥带到日志和响应。
        return reply(409, {"error": "conflict"})


def register(ctx):
    from hermes_constants import get_default_hermes_root, get_hermes_home

    base = get_default_hermes_root()
    if get_hermes_home() != base or base.resolve() != base:
        return
    try:
        url = _endpoint(os.environ.get("HERMES_ALEPH_URL", ""))
    except ValueError:
        return
    # 只注册在默认网关上，沿用 Hermes 对主 API 密钥的校验。不给任何智能体注册管理工具。
    for op in ("targets", "connect", "disconnect", "finalize", "rollback", "skill", "proactive"):
        ctx.register_sdk_http_route("GET" if op == "targets" else "POST", "/" + op,
                                    lambda request, op=op: _handle(base, url, op, request))
    # 旧配对升级后只补回说明，沿用本实例的授权检查。其他来源、手动配置和未提交的事务都跳过。
    try:
        with lock(base):
            for _, _, home in _profiles(base):
                try:
                    if (home/".hostower-aleph.json").is_file() and apply_change(home, "status", "", url, link={}):
                        sync_skill(home, True)
                except Exception:
                    continue
    except Exception:
        # 网关加载时可能正在接入，交给原事务在提交时安装。
        pass
