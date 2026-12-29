package apps

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"fmt"
	"strings"
)

// 来自同一版 Aleph 的 Chromium 沙箱配置。Compose 要求宿主机上的文件路径，
// 因此在审批前把内容和校验值固定在计划内，不依赖运行时下载，也不关闭沙箱。
//
//go:embed browser/seccomp.json
var creatorSeccomp string

// 首次启动时漏掉口令仍可能通过容器探活，之后却无法解开原来保存的令牌。
const alephKeyGuard = `( grep -q '^ALEPH_KEY=.' .env || { echo 'hostower: 缺少 Aleph 加密口令，请先恢复原来的 ALEPH_KEY 再重试'; exit 3; } ) && `

const creatorPolicy = "aleph-browser-v1.json"

func hasCreatorBrowser(r Record) bool {
	return r.App == "aleph" && r.Params["creator_browser"] == "on"
}

// 临时文件在权限为 0700 的实例目录里。校验通过才替换，不消耗应用密钥所在的标准输入。
func writeCreatorPolicy(r Record) string {
	if !hasCreatorBrowser(r) {
		return ""
	}
	content := strings.ReplaceAll(creatorSeccomp, "\r\n", "\n")
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	_, _ = z.Write([]byte(content))
	_ = z.Close()
	return fmt.Sprintf(`( f=%s.pending && [ ! -L "$f" ] && printf '%%s' '%s' | base64 -d | gzip -d > "$f" && printf '%%s  %%s\n' '%x' "$f" | sha256sum -c - >/dev/null && mv -f "$f" %s ) && `,
		creatorPolicy, base64.StdEncoding.EncodeToString(buf.Bytes()), sha256.Sum256([]byte(content)), creatorPolicy)
}

// 只清理当前项目的浏览器服务和专用网络，不碰用户额外接入的服务和登录卷。
// Compose 通过指定的旧清单定位该服务，即使新清单已不再包含它。
func removeCreatorBrowser(inst, file string) string {
	return `docker compose -p ` + inst + ` -f ` + file + ` rm -sf creator-browser </dev/null && ` +
		`net="$(docker network ls -q --no-trunc --filter label=` + composeProject + `=` + inst + ` --filter label=com.docker.compose.network=creator-egress)" && { [ -z "$net" ] || docker network rm "$net" >/dev/null; } && `
}

// 恢复前的快照和迁移会直接用 docker run 挂载登录卷。先建带归属标签的卷，
// 否则 Docker 会隐式建出未标记的卷，关闭浏览器后再次备份或卸载就找不到它。
// 已有同名卷时 create 不会改变原标签，另行核对，避免写入其他应用的数据。
func ensureCreatorProfile(inst string) string {
	name := inst + "_creator-profiles"
	project := composeProject + "=" + inst
	const volume = "com.docker.compose.volume=creator-profiles"
	return "docker volume create --label " + project + " --label " + volume + " " + name + " >/dev/null && " +
		"{ docker volume ls -q --filter label=" + project + " --filter label=" + volume + " | grep -qxF -- " + name +
		" || { echo 'hostower: 无法确认 Aleph 浏览器登录卷的归属'; exit 3; }; } && "
}

// 关闭浏览器后保留登录数据。彻底卸载时 Compose 已经看不到这两个卷，
// 再按项目、卷名和 Compose 标签精确核对。禁止扫掉同项目的其他卷。
func purgeCreatorVolumes(r Record) string {
	if r.App != "aleph" {
		return ""
	}
	return ` && for v in creator-profiles creator-bridge; do n=` + r.Instance + `_"$v"; ` +
		`found="$(docker volume ls -q --filter label=` + composeProject + `=` + r.Instance + ` --filter label=com.docker.compose.volume="$v")" || exit 3; ` +
		`if printf '%s\n' "$found" | grep -qxF -- "$n"; then docker volume rm "$n" >/dev/null || exit 3; fi; done`
}

// AlephContainer 只认当前记录对应的受管服务组合。Docker 返回的先后顺序不固定，
// 发布浏览器不参与助手绑定和搜索关联，也不能用任意第二个容器顶替它。
func (a Installed) AlephContainer() (Container, bool) {
	if a.App != "aleph" || a.Type != TypeCompose || a.MovedTo != "" || !InstanceRe.MatchString(a.Instance) {
		return Container{}, false
	}
	if !hasCreatorBrowser(a.Record) {
		if len(a.Containers) == 1 && a.Containers[0].Name == a.Instance {
			return a.Containers[0], true
		}
	} else if len(a.Containers) == 2 {
		for i, c := range a.Containers {
			if c.Name == a.Instance && a.Containers[1-i].Name == a.Instance+"-creator-browser" {
				return c, true
			}
		}
	}
	return Container{}, false
}
