package apps

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tsienwan/hostower/internal/snippet"
)

const SearchAdapter = "aleph-search"

// SearchGrants 只接收公开名称和摘要。短指纹用于索引密钥引用，也不允许冲突。
func SearchGrants(raw string) (map[string]string, error) {
	grants := map[string]string{}
	if raw == "" {
		return grants, nil
	}
	if strings.Count(raw, ",") >= 32 {
		return nil, errors.New("一个适配器最多授权 32 位助手")
	}
	seen := map[string]bool{}
	for _, entry := range strings.Split(raw, ",") {
		name, digest, ok := strings.Cut(entry, ":")
		if !ok || !InstanceRe.MatchString(name) || !sha256Re.MatchString(digest) || grants[name] != "" || seen[digest[:16]] {
			return nil, errors.New("助手授权无效或重复，请重新添加")
		}
		grants[name] = digest
		seen[digest[:16]] = true
	}
	return grants, nil
}

// OnlyRevokesSearch 允许在索引暂时停机时撤销授权。增加、替换授权或更换凭据仍需在线核验。
func OnlyRevokesSearch(old, next map[string]string, replaceKey bool) bool {
	if replaceKey || old["prowlarr"] != next["prowlarr"] || old["port"] != next["port"] || old["public_url"] != next["public_url"] {
		return false
	}
	before, e1 := SearchGrants(old["grants"])
	after, e2 := SearchGrants(next["grants"])
	if e1 != nil || e2 != nil || len(after) >= len(before) {
		return false
	}
	for name, hash := range after {
		if before[name] != hash {
			return false
		}
	}
	return true
}

// 审批和执行之间可能换了容器。让密钥进入搜索进程之前再次核对来源及其网络。
func adapterGuard(rec Record) (string, error) {
	peer := rec.Params["prowlarr"]
	if !InstanceRe.MatchString(peer) || !InstanceRe.MatchString(rec.Instance) || peer == rec.Instance || peer == rec.Instance+"-relay" || peer == rec.Instance+"-search" {
		return "", errors.New("请选择同一主机上正在运行的 Prowlarr 实例")
	}
	return fmt.Sprintf(`[ "$(docker inspect --type container -f '{{.State.Running}}/{{index .Config.Labels "com.hostower.app"}}/{{index .Config.Labels "com.docker.compose.project"}}/{{index .Config.Labels "com.docker.compose.service"}}/{{with index .NetworkSettings.Networks "%[1]s_default"}}joined{{end}}' %[1]s 2>/dev/null)" = "true/%[1]s/%[1]s/prowlarr/joined" ] && [ "$(docker network inspect -f '{{index .Labels "com.docker.compose.project"}}/{{index .Labels "com.docker.compose.network"}}' %[1]s_default 2>/dev/null)" = "%[1]s/default" ] || { echo 'hostower: 请检查 Prowlarr 的运行状态和网络归属'; exit 3; }; `, peer), nil
}

func planSearchAdapter(in *Install, old, rec Record, pull bool, removeOld []ImageInUse) (*Install, error) {
	replace := in.Secrets["ALEPH_SEARCH_KEY"] != ""
	guard, err := adapterGuard(rec)
	if err != nil {
		return nil, err
	}
	if _, err := SearchGrants(rec.Params["grants"]); err != nil {
		return nil, err
	}
	install := old.App == ""
	if !install {
		sourceChanged := old.Params["prowlarr"] != rec.Params["prowlarr"]
		addressChanged := old.Params["public_url"] != "" && old.Params["public_url"] != rec.Params["public_url"]
		if (sourceChanged || addressChanged) && old.Params["grants"] != "" {
			return nil, errors.New("请先移除并应用原有授权，再更换搜索来源或反代地址")
		}
		if sourceChanged && !replace {
			return nil, errors.New("更换 Prowlarr 时请重新选择 API 密钥")
		}
	}
	var b strings.Builder
	inst := rec.Instance
	dir := instanceDir(inst)
	b.WriteString(`docker compose version >/dev/null 2>&1 || { echo 'hostower: 这台主机没有 Docker Compose v2（docker compose 命令）'; exit 3; }; `)
	b.WriteString("( umask 077 && ")
	if install {
		b.WriteString("mkdir -p " + dir + " && ")
	}
	b.WriteString("cd " + dir + " && " + searchLock)
	if install {
		b.WriteString(`{ [ ! -e app.json ] || { echo 'hostower: 实例已存在，请刷新后重试'; exit 3; }; } && `)
	} else {
		b.WriteString(searchUnchanged(old))
	}
	// 纯授权变更不重启进程。索引离线时仍可缩小权限，任何新增授权都必须再核验来源。
	hot := !install && !replace && !pull && old.Params["prowlarr"] == rec.Params["prowlarr"] && old.Params["port"] == rec.Params["port"]
	if !hot || !OnlyRevokesSearch(old.Params, rec.Params, replace) {
		b.WriteString("{ " + guard + "true; } && ")
	}
	b.WriteString(`printf '%s\n' ` + snippet.Quote(recordJSON(rec)) + " > app.json.next && ")
	b.WriteString(`printf '%s\n' ` + snippet.Quote(rec.Params["grants"]) + " > grants.next && chmod 644 grants.next && ")
	// 两份临时文件都在同一文件系统。若记录写入失败则拒绝所有授权，等待重试。
	publish := `mv -f grants.next access/grants && { mv -f app.json.next app.json || { : > access/grants; exit 3; }; }`
	if hot {
		in.Command = b.String() + "[ -d access ] && " + publish + " )"
		return in, nil
	}
	b.WriteString("mkdir -p access && chmod 755 access && ")
	if install {
		b.WriteString(": > access/grants && chmod 644 access/grants && ")
	} else {
		b.WriteString(`wasUp="$(docker inspect --type container -f '{{.State.Running}}' ` + inst + `-relay 2>/dev/null || true)" && `)
	}
	// 失败时清空临时密钥文件，保留上一次成功部署的 .env 和配置。
	b.WriteString(`unset ALEPH_SEARCH_TOKEN ALEPH_SEARCH_KEY && trap 'if [ -f .env.next ]; then : > .env.next; fi' EXIT && `)
	if replace {
		b.WriteString(`cat > .env.next && `)
	} else {
		b.WriteString(`grep '^ALEPH_SEARCH_KEY=' .env > .env.next && `)
	}
	// 两个服务在同一网络命名空间里使用一次性内部凭据，面板和 Hermes 都不持有它。
	b.WriteString(`token="$(head -c 32 /dev/urandom | base64 | tr '/+' '_-' | tr -d '=\n')" && printf '%s\n' "$token" | grep -Eq '^[A-Za-z0-9_-]{43}$' && printf 'ALEPH_SEARCH_TOKEN=aleph_res_%s\n' "$token" >> .env.next && unset token && `)
	b.WriteString("cat > compose.next.yaml <<'" + heredocTag + "' && ")
	compose := "docker compose -p " + inst + " --env-file .env.next -f compose.next.yaml"
	if pull {
		b.WriteString(compose + " pull && ")
	}
	// 新配置未就绪时不能留下可被 start 重新启用的容器。这里只处理无数据卷的适配器项目。
	b.WriteString("{ " + compose + " up -d --force-recreate --wait --wait-timeout 90")
	b.WriteString(" || { " + compose + " down; ")
	if !install {
		// 只恢复变更前在运行的实例。原服务和私网恢复后仍向审批人报告这次变更失败。
		b.WriteString(`if [ "$wasUp" = true ]; then docker compose -p ` + inst + " up -d --wait --wait-timeout 90" + alephRejoin(old) + "; fi; ")
	}
	b.WriteString("exit 3; }; } && mv -f .env.next .env && mv -f compose.next.yaml compose.yaml && " + publish)
	b.WriteString(alephRejoin(rec))
	if len(removeOld) > 0 {
		b.WriteString(removeImagesSuffix(OldImages(removeOld, in.Compose)))
	}
	b.WriteString(" )\n" + in.Compose + heredocTag)
	in.Command = b.String()
	return in, nil
}
