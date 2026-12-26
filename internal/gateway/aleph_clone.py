# 默认助手可能手工接入了 Aleph，始终用已去掉授权的副本作克隆来源。
# Hermes 发布新 profile 后立即通知常驻网关，不能先克隆密钥再清理。
import os, re, shutil, subprocess, sys, tempfile
from pathlib import Path
from ruamel.yaml import YAML

KEY = re.compile(r"aleph_res_[A-Za-z0-9_-]{43}")
TOKEN = re.compile(r"HOSTOWER_ALEPH_TOKEN(?:_PROFILE_[A-Z0-9_]+)?")

def clone():
    root = Path("/opt/data")
    os.umask(0o077)
    with tempfile.TemporaryDirectory(dir=root, prefix=".hostower-clone-") as tmp:
        home = Path(tmp)
        yaml = YAML()
        yaml.preserve_quotes = True
        config, dotenv = root/"config.yaml", root/".env"
        if config.is_symlink() or dotenv.is_symlink():
            raise ValueError()
        cfg = yaml.load(config.read_bytes()) if config.exists() else None
        if cfg is None:
            cfg = {}
        servers = cfg.get("mcp_servers")
        if servers is not None:
            # 手动配置的 MCP 可能换过名称，也可能直接写了请求头。
            for name, server in list(servers.items()):
                text = str(server)
                if name in ("hostower_aleph", "aleph_resources") or "/agent-resources" in text or TOKEN.search(text) or KEY.search(text):
                    del servers[name]
        yaml.dump(cfg, home/"config.yaml")
        env = dotenv.read_text().splitlines(keepends=True) if dotenv.exists() else []
        (home/".env").write_text("".join(line for line in env
            if not re.match(r"^\s*(export\s+)?"+TOKEN.pattern+r"\s*=", line)
            and not KEY.search(line)))
        (root/"profiles").mkdir(exist_ok=True)
        skills = root/"skills"
        managed = skills/"aleph-resources"
        if not skills.is_symlink() and not managed.is_symlink() and (managed/".hostower-skill.json").exists():
            # 受管资源技能属于已授权的助手，其他技能仍按 Hermes 的克隆规则保留。
            def skip(folder, names):
                ignored = {"aleph-resources"} if Path(folder) == skills else set()
                for name in names:
                    p = Path(folder)/name
                    if not (p.is_symlink() or p.is_dir() or p.is_file()):
                        ignored.add(name)
                return ignored
            shutil.copytree(skills, home/"skills", symlinks=True, ignore=skip)
        elif skills.exists():
            (home/"skills").symlink_to(skills)
        for item in ("profiles", "SOUL.md", "plugins", "memories", "cache", "hindsight"):
            if (root/item).exists():
                (home/item).symlink_to(root/item)
        # 用 Hermes 自身的克隆流程保留模型、技能和记忆。只换它读取默认设置的位置。
        inherited = {k:v for k,v in os.environ.items() if not TOKEN.fullmatch(k) and not KEY.search(v)}
        p = subprocess.run(["hermes", "profile", "create", sys.argv[1], "--clone-from", "default",
            "--no-alias", "--description", sys.argv[2]], env=dict(inherited, HERMES_HOME=tmp),
            stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        if p.returncode or not (root/"profiles"/sys.argv[1]/"config.yaml").is_file():
            raise ValueError()

try:
    clone()
except Exception:
    sys.exit(1)
