package apps

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed aleph-link/plugin.yaml
var alephLinkManifest string

//go:embed aleph-link/__init__.py
var alephLinkPlugin string

// 代码随面板发布，包含在安装命令的摘要里。只在容器内以普通用户写入，既不下载
// 外部脚本也不修改宿主机。升级时只替换内容仍与上次安装一致的文件。
func alephLinkSetup() string {
	files, _ := json.Marshal(map[string]string{
		"plugin.yaml": alephLinkManifest, "__init__.py": alephLinkPlugin, "aleph_resources.py": alephResourcesPy,
	})
	script := `aleph_refresh=$(python3 -I - <<'ALEPH_LINK_SETUP'
import hashlib, json, os, sys, tempfile
from pathlib import Path
files = ` + string(files) + `
root = Path("/opt/data/plugins/aleph-link")
if root.resolve() != root:
    raise SystemExit("aleph-link: 插件目录不能是链接")
stamp = root/".hostower-install.json"
def digest(data):
    return hashlib.sha256(data).hexdigest()
expected = dict(version=1, files={name:digest(value.encode()) for name,value in files.items()})
reload_active = False
upgrading = root.exists()
if upgrading:
    if not stamp.is_file() or stamp.is_symlink() or stamp.stat().st_nlink != 1:
        raise SystemExit("aleph-link: 已有同名插件，未覆盖")
    saved = json.loads(stamp.read_bytes())
    if (not isinstance(saved, dict) or saved.get("version") != 1 or not isinstance(saved.get("files"), dict)
            or set(saved["files"]) != set(files)):
        raise SystemExit("aleph-link: 安装记录无效，未覆盖")
    for name in files:
        path = root/name
        # 升级在写入最后的安装记录前中断时，可能已有个别文件换成新版。仅允许这两个摘要。
        if (path.is_symlink() or not path.is_file() or path.stat().st_nlink != 1
                or digest(path.read_bytes()) not in (saved["files"][name], expected["files"][name])):
            raise SystemExit("aleph-link: 插件已手动修改，未覆盖")
    if saved == expected:
        raise SystemExit(0)
    # 复用数据卷时，s6 可能已经用旧插件启动。只有代码变更且原网关正在运行时才重载一次。
    if any(saved["files"][name] != expected["files"][name] for name in files if name.endswith(".py")):
        try:
            sys.path.insert(0, "/opt/hermes")
            from hermes_cli.service_manager import detect_service_manager, get_service_manager
            reload_active = detect_service_manager() == "s6" and get_service_manager().is_running("gateway-default")
        except Exception:
            pass
root.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
# 先把文件全部写好。首次安装一次换入完整目录，升级保留其他内容并最后替换安装记录。
with tempfile.TemporaryDirectory(dir=root.parent, prefix=".aleph-link-") as tmp:
    staged = Path(tmp)/"new"
    staged.mkdir(mode=0o700)
    artifacts = {**files, stamp.name:json.dumps(expected)}
    for name,value in artifacts.items():
        with (staged/name).open("xb") as f:
            f.write(value.encode())
        (staged/name).chmod(0o600)
    if not upgrading:
        staged.rename(root)
    else:
        for name in artifacts:
            os.replace(staged/name,root/name)
if reload_active:
    print("reload")
ALEPH_LINK_SETUP
) && hermes plugins enable aleph-link >/dev/null || exit 1
if [ "$aleph_refresh" = reload ]; then
  timeout 35 hermes gateway restart --yes --detach >/dev/null || echo 'aleph-link: 请在 Hermes 空闲时重启网关以加载新版插件' >&2
fi`
	// Compose 先做变量插值。这里的数据都是静态源码，不能从运行环境代入。
	return strings.NewReplacer("$", "$$", "\n", "\n        ").Replace(script)
}
