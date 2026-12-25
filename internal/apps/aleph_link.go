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
	script := `python3 -I - <<'ALEPH_LINK_SETUP' && hermes plugins enable aleph-link >/dev/null || exit 1
import hashlib, json, os, tempfile
from pathlib import Path
files = ` + string(files) + `
root = Path("/opt/data/plugins/aleph-link")
if root.resolve() != root:
    raise SystemExit("aleph-link: 插件目录不能是链接")
stamp = root/".hostower-install.json"
def digest(data):
    return hashlib.sha256(data).hexdigest()
expected = dict(version=1, files={name:digest(value.encode()) for name,value in files.items()})
if root.exists():
    if not stamp.is_file() or stamp.is_symlink():
        raise SystemExit("aleph-link: 已有同名插件，未覆盖")
    saved = json.loads(stamp.read_bytes())
    for name in files:
        path = root/name
        if path.is_symlink() or digest(path.read_bytes()) != saved["files"][name]:
            raise SystemExit("aleph-link: 插件已手动修改，未覆盖")
    if saved == expected:
        raise SystemExit(0)
root.mkdir(mode=0o700, parents=True, exist_ok=True)
for name,value in {**files, stamp.name:json.dumps(expected)}.items():
    with tempfile.NamedTemporaryFile(dir=root, delete=False) as f:
        f.write(value.encode())
    os.replace(f.name,root/name)
ALEPH_LINK_SETUP`
	// Compose 先做变量插值。这里的数据都是静态源码，不能从运行环境代入。
	return strings.NewReplacer("$", "$$", "\n", "\n        ").Replace(script)
}
