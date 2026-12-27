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

// AlephProactivePy 给直连插件和会话入口共用。只在目标 Hermes 容器中运行，输入从标准输入传入。
//
//go:embed aleph-link/proactive.py
var AlephProactivePy string

// 代码随面板发布，包含在安装命令的摘要里。只在容器内以普通用户写入，既不下载
// 外部脚本也不修改宿主机。升级时只替换内容仍与上次安装一致的文件。
func alephLinkSetup() string {
	files, _ := json.Marshal(map[string]string{
		"plugin.yaml": alephLinkManifest, "__init__.py": alephLinkPlugin, "aleph_resources.py": alephResourcesPy,
		"proactive.py": AlephProactivePy,
	})
	script := `python3 -I - <<'ALEPH_LINK_SETUP' || exit 1
import hashlib, json, os, subprocess, sys, tempfile, time
from pathlib import Path
files = ` + string(files) + `
root = Path("/opt/data/plugins/aleph-link")
if root.resolve() != root:
    raise SystemExit("aleph-link: 插件目录不能是链接")
stamp = root/".hostower-install.json"
def digest(data):
    return hashlib.sha256(data).hexdigest()
expected = dict(version=1, files={name:digest(value.encode()) for name,value in files.items()})
def enable():
    subprocess.run(["hermes","plugins","enable","aleph-link"], check=True, stdout=subprocess.DEVNULL)
def gateway_slot():
    # 复用数据卷时 s6 可能已启动了旧网关。只看默认实例，用启动时间区分容器重建后复用的 PID。
    sys.path.insert(0, "/opt/hermes")
    from hermes_cli.service_manager import detect_service_manager, get_service_manager
    if detect_service_manager() != "s6":
        return None
    return get_service_manager().scandir/"gateway-default"
def gateway(slot):
    if not slot or not slot.is_dir():
        return None
    up, pid, since = subprocess.check_output(["/command/s6-svstat","-o","up,pid,updownsince",str(slot)],
                                             text=True, timeout=5).split()
    if up == "false":
        return None
    if up != "true" or not pid.isdigit() or int(pid) < 1:
        raise SystemExit("aleph-link: 不能确认当前网关状态")
    return pid+" "+since
upgrading = root.exists()
if upgrading:
    if not stamp.is_file() or stamp.is_symlink() or stamp.stat().st_nlink != 1:
        raise SystemExit("aleph-link: 已有同名插件，未覆盖")
    saved = json.loads(stamp.read_bytes())
    if (not isinstance(saved, dict) or saved.get("version") != 1 or not isinstance(saved.get("files"), dict)
            or set(saved["files"]) not in (set(files), set(files)-{"proactive.py"})):
        raise SystemExit("aleph-link: 安装记录无效，未覆盖")
    for name in files:
        path = root/name
        # 先前的三文件安装首次增加推理脚本。升级途中若已写入，只认本次的摘要。
        if name not in saved["files"] and not path.exists() and not path.is_symlink():
            continue
        # 升级在写入最后的安装记录前中断时，可能已有个别文件换成新版。仅允许这两个摘要。
        if (path.is_symlink() or not path.is_file() or path.stat().st_nlink != 1
                or digest(path.read_bytes()) not in (saved["files"].get(name), expected["files"][name])):
            raise SystemExit("aleph-link: 插件已手动修改，未覆盖")
    if saved == expected:
        enable()
        raise SystemExit(0)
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
        enable()
    else:
        # 清单变更也需要重载。先启用，再记录仍在使用旧插件的进程，最后才确认升级。
        changed = saved["files"] != expected["files"]
        if changed:
            for name in files:
                os.replace(staged/name,root/name)
        enable()
        slot = gateway_slot()
        current = gateway(slot)
        if current and (changed or saved.get("pending_gateway") == current):
            # 命令可能超时或在写回前被中断。重试时若网关已换代，就不再打断新进程。
            pending = staged/"pending"
            pending.write_bytes(json.dumps(dict(expected,pending_gateway=current)).encode())
            pending.chmod(0o600)
            os.replace(pending,stamp)
            try:
                subprocess.run(["hermes","gateway","restart","--yes","--detach"], check=True,
                               stdout=subprocess.DEVNULL, timeout=120)
            except (subprocess.CalledProcessError,subprocess.TimeoutExpired,OSError):
                raise SystemExit("aleph-link: 网关重载未确认，请在 Hermes 空闲时重试")
            # s6 接收了信号不等于网关已重启，等新进程出现再清除待重载标记。
            for _ in range(60):
                active = gateway(slot)
                if active and active != current:
                    break
                time.sleep(0.5)
            else:
                raise SystemExit("aleph-link: 网关重载未确认，请在 Hermes 空闲时重试")
        os.replace(staged/stamp.name,stamp)
ALEPH_LINK_SETUP`
	// Compose 先做变量插值。这里的数据都是静态源码，不能从运行环境代入。
	return strings.NewReplacer("$", "$$", "\n", "\n        ").Replace(script)
}
