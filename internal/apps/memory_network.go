package apps

import (
	_ "embed"
	"errors"
	"strconv"
	"strings"

	"github.com/tsienwan/hostower/internal/snippet"
)

//go:embed memory_probe.py
var memoryProbePy string

// 同机时只把 Hindsight 的 API 加进各个 Hermes 自己的网络。Hermes 不加入数据库的网络，
// 也不加入另一个 Hermes 的网络。两个方向的重建都使用同一份名单，不在 Hermes 另存一份。
type memoryPeer struct {
	memory, hermes, person, rev string
}

// IndexMemoryPeers 在同一台主机的安装记录中双向索引。迁移后可能仍保留旧的本机 URL，
// 不能凭 URL 把新主机上恰好同名的 Hermes 接进来。多份名单争用一个 Hermes 时不自动接。
func IndexMemoryPeers(list []Installed, host string) {
	hermes := map[string]*Record{}
	owners := map[string]int{}
	for i := range list {
		rec := &list[i].Record
		rec.memoryPeers = nil
		rec.memoryConflict = false
		if rec.Type == TypeCompose && rec.MovedTo == "" && rec.App == "hermes-docker" && InstanceRe.MatchString(rec.Instance) {
			hermes[rec.Instance] = rec
		}
	}
	for i := range list {
		rec := &list[i].Record
		if rec.Type != TypeCompose || rec.MovedTo != "" || rec.App != "hindsight" || !InstanceRe.MatchString(rec.Instance) {
			continue
		}
		m, err := ParseMemory(*rec)
		if err != nil {
			continue
		}
		for _, l := range m.Links {
			if l.Host != host || hermes[l.Instance] == nil || rec.Instance == l.Instance {
				continue
			}
			owners[l.Instance]++
			hermes[l.Instance].memoryConflict = owners[l.Instance] > 1
			if l.URL == MemoryLocalURL(rec.Instance) {
				rec.memoryPeers = append(rec.memoryPeers, memoryPeer{rec.Instance, l.Instance, l.Person, m.Rev})
			}
		}
	}
	for i := range list {
		rec := &list[i].Record
		if rec.App != "hindsight" {
			continue
		}
		peers := rec.memoryPeers
		rec.memoryPeers = nil
		for _, p := range peers {
			if owners[p.hermes] == 1 {
				rec.memoryPeers = append(rec.memoryPeers, p)
				hermes[p.hermes].memoryPeers = []memoryPeer{p}
			}
		}
	}
}

const memoryNetworkError = `{ echo 'hostower: 连不进 Hermes 的容器网络：在“已安装”里重新启动 Hermes，再试一次'; exit 1; }; `

// 不能只看容器名：旧容器被删除后同名容器可能不属于这个应用。
func memoryMatches(inst, service string) string {
	name := inst
	if service != "hermes" {
		name += "-" + service
	}
	return `[ "$(docker inspect --type container -f '{{index .Config.Labels "com.hostower.app"}} {{index .Config.Labels "com.docker.compose.service"}}' ` + name + ` 2>/dev/null)" = "` + inst + " " + service + `" ]`
}

func memoryService(inst, service string) string {
	return memoryMatches(inst, service) + ` || { echo 'hostower: 这台主机上没有这个实例'; exit 3; }; `
}

// 核对已经接过的 Hermes 数据卷上的标记。重装、换卷、同名迁入的实例不继承前一个实例的授权。
// 只查归属，不读密钥；旧版已经写过这个标记。
func memoryOwned(hermes, person string) string {
	return `docker exec -u hermes ` + hermes + ` python3 -I -c 'import json,os,sys; f="/opt/data/hindsight/hostower.json"; sys.exit(os.path.realpath(f) != f or json.load(open(f)).get("who") != "` + person + `")' </dev/null >/dev/null 2>&1`
}

func memoryNetworkOwner(h string) string {
	return `[ "$(docker network inspect -f '{{index .Labels "com.docker.compose.project"}} {{index .Labels "com.docker.compose.network"}}' ` + MemoryNetwork(h) + ` 2>/dev/null)" = "` + h + ` default" ]`
}

// 只允许这两个容器。服务端会收到凭据，不能接受同名网络或额外的 DNS 端点。
func memoryNetworkOK(inst, h string) string {
	api := MemoryAPI(inst)
	return memoryNetworkOwner(h) + ` && m_members="$(docker network inspect -f '{{range .Containers}}{{.Name}} {{end}}' ` + MemoryNetwork(h) + ` 2>/dev/null)" && { [ "$m_members" = "` + h + ` " ] || [ "$m_members" = "` + h + " " + api + ` " ] || [ "$m_members" = "` + api + " " + h + ` " ]; }`
}

func memoryPresent(inst, h string) string {
	return `docker network inspect -f '{{range .Containers}}{{println .Name}}{{end}}' ` + MemoryNetwork(h) + ` 2>/dev/null | grep -qxF -- ` + MemoryAPI(inst)
}

func memoryAttach(inst, h string) string {
	return "{ " + memoryNetworkOK(inst, h) + " && { " + memoryPresent(inst, h) + " || docker network connect " + MemoryNetwork(h) + " " + MemoryAPI(inst) + " 2>/dev/null; }; }"
}

func memoryLeave(inst, h string) string {
	// 已经删除容器或退出网络，重试也算成功。不要误断开同名、手工管理的网络。
	return "if " + memoryPresent(inst, h) + "; then " + memoryNetworkOwner(h) + " && " + memoryMatches(inst, "api") +
		" && docker network disconnect " + MemoryNetwork(h) + " " + MemoryAPI(inst) + " 2>/dev/null || " + memoryNetworkError + "fi; "
}

// MemoryJoin 让 Hindsight 加入同一台主机上一个 Hermes 的容器网络，undo 只退这一个。
func MemoryJoin(inst, hermes string) (cmd, undo string, err error) {
	if !InstanceRe.MatchString(inst) || !InstanceRe.MatchString(hermes) || inst == hermes {
		return "", "", errors.New("实例名不合法")
	}
	return memoryHead(inst) + memoryUp(MemoryAPI(inst)) + memoryService(inst, "api") + memoryService(hermes, "hermes") +
		memoryAttach(inst, hermes) + " || " + memoryNetworkError + "echo 'hostower: 好了'", memoryLeave(inst, hermes), nil
}

// memoryRejoin 用在更新、修改设置、启动、重启和恢复。审批后名单可能已更新，
// 也可能已经用原名新装了一个 Hermes：先核对名单版本及数据卷里的归属，绝不补发密钥。
// 对端停止时跳过，等它启动时从另一端恢复。个别失败不影响其他连接。
func memoryRejoin(rec Record) string {
	var out strings.Builder
	for _, p := range rec.memoryPeers {
		out.WriteString(`if grep -q '"rev":"` + p.rev + `"' "$HOME/.hostower/apps/` + p.memory + `/config.json" 2>/dev/null && ` +
			memoryMatches(p.memory, "api") + " && " + memoryMatches(p.hermes, "hermes") + " && " +
			memoryOwned(p.hermes, p.person) + "; then " +
			memoryAttach(p.memory, p.hermes) + ` || echo 'hostower: 连不进 Hermes 的容器网络：在“已安装”里重新启动 Hermes，再试一次'; fi; `)
	}
	// 跨机不会有本地网络记录。两种部署都在卷内先查托管标记，不在重建时暗中装包。
	if rec.App == "hermes-docker" && InstanceRe.MatchString(rec.Instance) {
		// 更新命令把 compose.yaml 放在第一行之后，探测脚本必须保持在同一行。
		probe := "exec(" + strconv.Quote(strings.TrimSpace(memoryProbePy)) + ")"
		out.WriteString("if " + memoryMatches(rec.Instance, "hermes") + "; then docker exec -u hermes " + rec.Instance +
			" python3 -I -c " + snippet.Quote(probe) +
			" </dev/null >/dev/null 2>&1 || echo 'hostower: 记忆插件装上了，但没跑起来：再接一次会重装，还不行就先更新 Hermes'; fi; ")
	}
	if out.Len() == 0 {
		return ""
	}
	return " && { " + out.String() + "true; }"
}

// Hermes 卸载时，先让这一个网络上的 Hindsight 退出，Compose 才能移除网络。
// 卸载 Hindsight 本身由 Compose 删除 API 及其所有端点，不改其他 Hermes 的网络。
func memoryBeforeDown(rec Record) string {
	if rec.App != "hermes-docker" || len(rec.memoryPeers) != 1 {
		return ""
	}
	p := rec.memoryPeers[0]
	return " && { " + memoryLeave(p.memory, p.hermes) + "}"
}
