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
        if job.get("soft"):
            return  # 这次不是来改备用模型的：没有这个功能，也就没有要补的
        fail("这个版本的 Hermes Agent 设不了备用模型，先把它更新到新版本")
    c = chains()

    # 每个智能体有自己的一份 config.yaml；Hermes 按这个环境变量找是哪一份。
    def use(bot):
        os.environ["HERMES_HOME"] = os.path.join(c.root, "profiles", bot) if bot else c.root

    def load(bot):
        use(bot)
        return copy.deepcopy(read_raw_config()) or {}

    def section(conf):
        m = conf.get("model")
        return m if isinstance(m, dict) else {}

    def quiet(f, *args):
        with contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()):
            f(*args)

    def put(name, value):
        quiet(set_config_value, name, json.dumps(value, ensure_ascii=False), True)

    was = job.get("was") or {}
    home = load("")
    # 打不开的设置，Hermes 读出来是空的：照着空的往下写，会把智能体原来的都弄丢。
    at = os.path.join(c.root, "config.yaml")
    if not home and not job.get("soft") and os.path.exists(at):
        try:
            import yaml
            with open(at, encoding="utf-8") as f:
                yaml.safe_load(f)
        except ImportError:
            pass
        except Exception:
            fail("Hermes Agent 的 config.yaml 打不开，什么都没改：先把它修好，再存一次")
    before = get_fallback_chain(home)

    # 自己填地址的接口：Hermes 正用着它时，条目里不写地址就行；不是正用着的，要写明地址和 Key 的变量名才连得上。
    # 换过地址的，原来写着旧地址的也跟着换。
    def fill(e, conf):
        now = section(home)
        if c.vendor(was.get("provider")) == c.vendor(now.get("provider")) and was.get("base_url") and e.get("base_url") == c.url(was):
            e = {**e, "base_url": now.get("base_url") or e["base_url"]}
        if e.get("base_url") or c.vendor(section(conf).get("provider")) == c.vendor(e["provider"]):
            return e
        for m in (now, was):
            if c.vendor(m.get("provider")) == c.vendor(e["provider"]) and m.get("base_url"):
                return {**e, **{k: m[k] for k in ("base_url", "api_mode", "key_env", "api_key_env", "api_key") if m.get(k)}}
        return e

    # 已经设过的条目原样留着；同一个模型设过两条（地址不同）的，两条都留着。mine 是这里现在的名单，再没有就到 more 里找。
    # mine 里名字特殊、面板上写不了的，留在原来的位置；fresh 是刚照着 Hermes 建出来的，那些不是它自己的，不留。
    def build(want, mine, *more, fresh=False):
        out = []
        for w in want:
            for chain in (mine, *more):
                same = [e for e in chain if c.key(e) == c.key(w)]
                if same:
                    out += same
                    break
            else:
                out.append({"provider": w["provider"], "model": w["model"]})
        for i, e in enumerate(mine):
            if c.odd(e) and not fresh:
                out.insert(min(i, len(out)), e)
        return out

    class Lost(Exception):
        pass

    def save(bot, conf, chain):
        use(bot)
        chain = [fill(e, conf) for e in chain]
        # 自己加的供应商写在 Hermes 的设置里：智能体那一份里没有的话一起带过去，不然轮到它时找不到。
        names = [e["provider"] for e in chain] if bot else []
        for name in dict.fromkeys(n[7:] if n.startswith("custom:") else n for n in names):
            mine, theirs = conf.get("providers"), home.get("providers")
            if isinstance(theirs, dict) and name in theirs and name not in (mine if isinstance(mine, dict) else {}) and re.fullmatch(r"[A-Za-z0-9_-]+", name):
                put("providers." + name, theirs[name])
        if get_fallback_chain(conf) == chain:
            return
        put("fallback_providers", chain)
        if "fallback_model" in conf:
            quiet(unset_config_value, "fallback_model")
        if c.keys(get_fallback_chain(load(bot))) != c.keys(get_fallback_chain({"fallback_providers": chain})):
            raise Lost

    # Hermes 自己报的错只写是哪一类：原文里可能带着要写的内容，也就是接口地址和 Key。
    def why(e):
        return "写入以后再读，备用模型对不上" if isinstance(e, Lost) else type(e).__name__

    try:
        after = before if job.get("list") is None else build(job["list"], before)
        known = [k for k in c.past() if k not in (c.keys(before), c.keys(after))][-20:] + [c.keys(before), c.keys(after)]
        moved = c.keys(after) != c.keys(before)
        if moved and os.path.isdir(os.path.join(c.root, "profiles")):
            with open(c.memo + ".new", "w", encoding="utf-8") as f:
                json.dump(known, f)
            os.replace(c.memo + ".new", c.memo)
        # 先写智能体，最后才写 Hermes 自己：有一个没写成，Hermes 就还是原来的，再存一次能接着做完。
        bad = []
        for b in job.get("bots") or []:
            if not os.path.isdir(os.path.join(c.root, "profiles", b["id"])):
                continue
            try:
                conf, mode = load(b["id"]), b["mode"]
                mine = get_fallback_chain(conf)
                if mode == "off":
                    want = []
                elif mode == "own":
                    want = build(b.get("list") or [], mine, after, before, fresh=b.get("fresh"))
                elif mode == "keep" or mode == "auto" and mine and c.keys(mine) not in known:
                    want = mine  # 单独设过的，不跟着换
                else:
                    want = after
                save(b["id"], conf, want)
            except (Exception, SystemExit) as e:
                bad.append((b.get("name"), why(e)))
        if job.get("list") is not None or was:
            save("", home, before if bad else after)
    except (Exception, SystemExit) as e:
        fail("Hermes Agent 没有写进去：" + why(e))
    if bad and bad[0][0]:
        fail("智能体 " + "、".join("%s (%s)" % x for x in bad) + " 没写进去" + ("，Hermes 的备用模型也先没换" if moved else "") + "：看看它的 config.yaml 能不能打开，修好或者删掉它，再存一次")
    if bad:
        fail("Hermes Agent 没有写进去：" + bad[0][1])


