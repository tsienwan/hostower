# 仅检测本实例已有的 Hostower 记忆插件。不读取凭据，不安装插件，命令输出不带回面板。
import json, os, re, socket, subprocess, sys, time

tag = "/opt/data/hindsight/hostower.json"
if not os.path.isfile(tag):
    sys.exit(0)
if os.path.realpath(tag) != tag:
    sys.exit(1)
with open(tag, encoding="utf-8") as f:
    if not re.fullmatch(r"p[0-9a-f]{8}", json.load(f).get("who") or ""):
        sys.exit(0)
# 等待容器自己的启动和依赖恢复流程结束，避免把启动过程误判为插件失效。
for _ in range(120):
    try:
        socket.create_connection(("127.0.0.1", 8642), 2).close()
        break
    except OSError:
        time.sleep(1)
else:
    sys.exit(1)
r = subprocess.run(["hermes", "memory", "status"], stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                   stderr=subprocess.DEVNULL, timeout=90)
sys.exit(0 if r.returncode == 0 and re.search(rb"Status:\s+available\b", r.stdout) else 1)
