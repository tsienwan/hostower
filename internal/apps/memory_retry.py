import json, sys, urllib.error, urllib.parse, urllib.request
who, key = sys.argv[1], ""
with open("/home/hindsight/.pg0/hostower/keys") as f:
    for line in f:
        a, _, b = line.strip().partition("=")
        if a == who:
            key = b
def ask(path, method="GET"):
    r = urllib.request.Request("http://127.0.0.1:8888/v1/default/banks" + path, method=method, headers={"Authorization": "Bearer " + key})
    return json.load(urllib.request.urlopen(r, timeout=60))
try:
    for b in ask("")["banks"]:
        p = "/" + urllib.parse.quote(b["bank_id"], safe="")
        for i in range(20):
            n = 0
            for o in ask(p + "/operations?status=failed&limit=100")["operations"]:
                try:
                    ask(p + "/operations/" + o["id"] + "/retry", "POST")
                    n += 1
                except urllib.error.HTTPError as e:
                    if e.code not in (404, 409):
                        raise
            if not n:
                break
        if ask(p + "/consolidation/recover", "POST").get("retried_count"):
            ask(p + "/consolidate", "POST")
except Exception as e:
    print("hostower: 没能重新整理（" + type(e).__name__ + "）")
    sys.exit(1)
print("hostower: 重新排上了，过一会儿回来看")
