# 认备用模型名单的几个小工具，接在 hermes.py（读）和 fallback.py（写）前面，两边认法一样。
def chains():
    import json, os, re
    from os import environ
    try:
        from hermes_cli.providers import normalize_provider
    except Exception:
        normalize_provider = str.lower

    class C:
        root = environ.get("HERMES_HOME") or os.path.expanduser("~/.hermes")
        # Hermes 用过的名单，只有供应商和模型名。智能体那里还是其中一份的，是没跟上（写到一半断了，或者 Hermes 换名单时它正在新建），
        # 不是单独设过的。
        memo = os.path.join(root, ".hostower-fallback.json")

        @staticmethod
        def vendor(name):
            name = normalize_provider(str(name or "").strip()) or ""
            return name[7:] if name.startswith("custom:") else name

        # 一个条目是哪一家的哪个模型。
        @staticmethod
        def key(e):
            return [C.vendor(e.get("provider")), str(e.get("model") or "").strip().lower()]

        @staticmethod
        def keys(chain):
            return [C.key(e) for e in chain]

        # 名字里有空格、中文这些的，面板写不了（Go 的 apps.ValidModel）。
        @staticmethod
        def odd(e):
            return not all(re.fullmatch(r"(?!-)[A-Za-z0-9._:/@~\[\]-]{1,120}", str(e.get(k) or "")) for k in ("provider", "model"))

        @staticmethod
        def url(e):
            return str(e.get("base_url") or "").strip().rstrip("/")

        @staticmethod
        def past():
            try:
                with open(C.memo, encoding="utf-8") as f:
                    got = json.load(f)
                return got if isinstance(got, list) else []
            except (OSError, ValueError):
                return []

    return C


