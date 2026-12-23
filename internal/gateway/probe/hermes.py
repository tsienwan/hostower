# 问 Hermes Agent 自己：登录了哪些供应商、各有哪些模型、每个模型认哪几档思考强度。只读，不带出任何凭据。
import json, sys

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

    # 这一家是怎么接上的：key 填的 API Key，login 账号或订阅登录，own 自己加的接口；Anthropic 两种都可能，不猜。
    def how(slug, row):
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

    data = build_model_options_payload(load_picker_context(), refresh=True)
    rows = []
    for r in data.get("providers") or []:
        slug, caps = r.get("slug") or "", r.get("capabilities") or {}
        rows.append({"id": slug, "name": r.get("name") or slug, "expired": bool(r.get("reauth_required")), "auth": how(slug, r),
                     "models": [{"id": m, "efforts": safe(slug, m, caps.get(m) or {})} for m in r.get("models") or []]})
    print("\n@caps " + json.dumps({"provider": data.get("provider") or "", "model": data.get("model") or "", "providers": rows}, separators=(",", ":")))

main()
