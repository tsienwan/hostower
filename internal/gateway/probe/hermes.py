# 问 Hermes Agent 自己：登录了哪些供应商、各有哪些模型、每个模型认哪几档思考强度，现在设了哪些备用模型。只读，不带出任何凭据。
import json, os, sys
from os import environ

def main():
    from hermes_cli.inventory import build_model_options_payload, load_picker_context
    try:
        from hermes_cli.main_provider_setup import _main_model_reasoning_efforts as offered
    except Exception:
        offered = None
    try:
        from agent.reasoning_effort import route_supported_efforts as accepted
    except Exception:
        accepted = None

    try:
        from hermes_cli.auth import PROVIDER_REGISTRY as known
    except Exception:
        known = {}

    # Hermes 用云端连接器时会自己给 Nous 建一个匿名身份，它跑不了模型，Hermes 自己也当成没登录；
    # 可是列清单时只看登录文件里有没有这一家，会把 Nous 的整份目录都列出来。这种不算接上了。
    def phantom(slug):
        if slug != "nous":
            return False
        try:
            from hermes_cli.anon_auth import guest_without_free_tier
            from hermes_cli.auth import get_provider_auth_state
            from hermes_cli.auth_nous import get_nous_auth_status_local
            return guest_without_free_tier(get_provider_auth_state(slug)) and not get_nous_auth_status_local().get("logged_in")
        except Exception:
            return False

    # 这一家是怎么接上的：key 填的 API Key，login 账号或订阅登录，own 自己加的接口，free 不用登录的试用；Anthropic 两种都可能，不猜。
    def how(slug, row):
        if row.get("free_tier_row"):
            return "free"
        if row.get("is_user_defined") or slug == "custom":
            return "own"
        kind = getattr(known.get(slug), "auth_type", "") or ""
        if slug == "anthropic" or not kind:
            return ""
        return "key" if kind == "api_key" else "login" if kind.startswith("oauth") else ""

    def levels(slug, model, cap):
        if cap.get("reasoning") is False:
            return []
        out = cap.get("reasoning_efforts")
        if not out and offered:
            out = offered(model, slug)
            if out is None:
                return []
        if not out:
            return None
        off = cap.get("can_disable_reasoning") is not False
        if accepted:
            ok = accepted(slug, model)
            out = [x for x in out if x in ok]
            off = off and "none" in ok
        return (["none"] if off else []) + [x for x in out if x != "none"]

    def safe(slug, model, cap):
        try:
            return levels(slug, model, cap)
        except Exception:
            return None

    # 备用模型：它自己的，和每个智能体的。条目里可能带接口地址和 Key，只取供应商和模型名，
    # 再说一声有没有自己的地址；供应商写成清单里的编号。
    def backups(ids):
        from hermes_cli.config import read_raw_config
        from hermes_cli.fallback_config import get_fallback_chain
        c = chains()

        def read(home):
            environ["HERMES_HOME"] = home
            conf = read_raw_config()
            return conf.get("model"), get_fallback_chain(conf)

        def named(p):
            bare = p[7:] if p.startswith("custom:") else p
            return next((i for i in (p, bare, "custom:" + bare) if i in ids), p)

        model, mine = read(c.root)
        base = c.url(model) if isinstance(model, dict) else ""

        # url：写了自己的接口地址，和默认模型用的不是同一个。
        def show(chain):
            return [{"provider": named(e["provider"]), "model": e["model"], "url": c.url(e) not in ("", base)} for e in chain]

        # late：还是 Hermes 以前的名单，没跟上的。
        bots, late, past, dirs = {}, [], c.past(), os.path.join(c.root, "profiles")
        for bot in sorted(os.listdir(dirs)) if os.path.isdir(dirs) else []:
            if os.path.isfile(os.path.join(dirs, bot, "config.yaml")):
                got = read(os.path.join(dirs, bot))[1]
                bots[bot] = show(got)
                if c.keys(got) != c.keys(mine) and c.keys(got) in past:
                    late.append(bot)
        return {"fallback": show(mine), "bots": bots, "late": late}

    data = build_model_options_payload(load_picker_context(), refresh=True)
    rows = []
    for r in data.get("providers") or []:
        slug, caps = r.get("slug") or "", r.get("capabilities") or {}
        # 这个账号的套餐用不了的（例如免费账号选付费模型），Hermes 列出来但不让选。
        locked = set(r.get("unavailable_models") or [])
        models = [m for m in r.get("models") or [] if m not in locked]
        if phantom(slug) or (locked and not models):
            continue
        rows.append({"id": slug, "name": r.get("name") or slug, "expired": bool(r.get("reauth_required")), "auth": how(slug, r),
                     "models": [{"id": m, "efforts": safe(slug, m, caps.get(m) or {})} for m in models]})
    out = {"provider": data.get("provider") or "", "model": data.get("model") or "", "providers": rows}
    try:
        out.update(backups({r["id"] for r in rows}))
    except Exception:
        pass
    print("\n@caps " + json.dumps(out, separators=(",", ":")))

main()
