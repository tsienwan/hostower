# 写 Hermes Agent 和它的智能体的备用模型。job 里只有供应商和模型名；接口地址、Key 的变量名这些由这里从原来的设置里取，
# 不带进命令，也不打印。出错时说清楚原因，退出码是 1。
def main(job):
    import contextlib, copy, io, json, os, re, sys

    def fail(why):
        print("hostower: " + why, file=sys.stderr, flush=True)
        os._exit(1)

    try:
        from hermes_cli.config import read_raw_config, set_config_value, unset_config_value
        from hermes_cli.fallback_config import get_fallback_chain
    except Exception:
        fail("这个版本的 Hermes Agent 设不了备用模型，先把它更新到新版本")
    try:
        from hermes_cli.providers import normalize_provider
    except Exception:
        normalize_provider = str.lower

    root = os.environ.get("HERMES_HOME") or os.path.expanduser("~/.hermes")

    # 每个智能体有自己的一份 config.yaml；Hermes 按这个环境变量找是哪一份。
    def load(bot):
        os.environ["HERMES_HOME"] = os.path.join(root, "profiles", bot) if bot else root
        return copy.deepcopy(read_raw_config()) or {}

    def vendor(name):
        name = normalize_provider(str(name or "").strip()) or ""
        return name[7:] if name.startswith("custom:") else name

    def key(e):
        return vendor(e.get("provider")), str(e.get("model") or "").strip().lower()

    def section(conf):
        m = conf.get("model")
        return m if isinstance(m, dict) else {}

    def put(name, value):
        with contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()):
            set_config_value(name, json.dumps(value, ensure_ascii=False), True)

    was = job.get("was") or {}
    home = load("")
    before = get_fallback_chain(home)

    # 自己填地址的接口：Hermes 正用着它时，条目里不写地址就行；不是正用着的，要写明地址和 Key 的变量名才连得上。
    # 换过地址的，原来写着旧地址的也跟着换。
    def fill(e, conf):
        now = section(home)
        if vendor(was.get("provider")) == vendor(now.get("provider")) and was.get("base_url") and e.get("base_url") == was["base_url"].rstrip("/"):
            e = {**e, "base_url": now.get("base_url") or e["base_url"]}
        if e.get("base_url") or vendor(section(conf).get("provider")) == vendor(e["provider"]):
            return e
        for m in (now, was):
            if vendor(m.get("provider")) == vendor(e["provider"]) and m.get("base_url"):
                return {**e, **{k: m[k] for k in ("base_url", "api_mode", "key_env", "api_key_env", "api_key") if m.get(k)}}
        return e

    # 已经设过的条目原样留着；同一个模型设过两条（地址不同）的，两条都留着。
    def build(want, *had):
        out = []
        for w in want:
            for chain in had:
                same = [e for e in chain if key(e) == key(w)]
                if same:
                    out += same
                    break
            else:
                out.append({"provider": w["provider"], "model": w["model"]})
        return out

    def save(bot, conf, chain):
        chain = [fill(e, conf) for e in chain]
        # 自己加的供应商写在 Hermes 的设置里：智能体那一份里没有的话一起带过去，不然轮到它时找不到。
        names = [e["provider"] for e in chain] if bot else []
        for name in dict.fromkeys(n[7:] if n.startswith("custom:") else n for n in names):
            mine, theirs = conf.get("providers"), home.get("providers")
            if isinstance(theirs, dict) and name in theirs and name not in (mine if isinstance(mine, dict) else {}) and re.fullmatch(r"[A-Za-z0-9_-]+", name):
                put("providers." + name, theirs[name])
        if conf.get("fallback_providers") != chain:
            put("fallback_providers", chain)
        if "fallback_model" in conf:
            with contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()):
                unset_config_value("fallback_model")
        if [key(e) for e in get_fallback_chain(load(bot))] != [key(e) for e in get_fallback_chain({"fallback_providers": chain})]:
            fail("写入以后再读，备用模型对不上")

    try:
        chain = before if job.get("list") is None else build(job["list"], before)
        if job.get("list") is not None or was:
            save("", home, chain)
        chain = get_fallback_chain(load(""))
        for b in job.get("bots") or []:
            if not os.path.isdir(os.path.join(root, "profiles", b["id"])):
                continue
            conf = load(b["id"])
            mine = get_fallback_chain(conf)
            if b["mode"] == "own":
                want = build(b.get("list") or [], mine, chain, before)
            elif b["mode"] == "keep" or (b["mode"] == "auto" and mine and [key(e) for e in mine] != [key(e) for e in before]):
                want = mine  # 自己另外设过的，不跟着换
            else:
                want = chain
            save(b["id"], conf, want)
    except (Exception, SystemExit) as e:
        fail("Hermes Agent 没有写进去：" + type(e).__name__)
