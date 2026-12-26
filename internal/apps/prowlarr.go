package apps

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// ProwlarrAlephs 沿用 app.json 的 aleph 字段。空值不配对，单个实例名也是合法的列表。
// 排序保证相同选择渲染成相同的 Compose 文件，审批和更新不受勾选顺序影响。
func ProwlarrAlephs(raw string) ([]string, error) {
	return searchPeers(raw, false)
}

// ProwlarrRemoteAlephs 记录主机名和实例名。远端实例不加入本机的 Docker 网络。
func ProwlarrRemoteAlephs(raw string) ([]string, error) {
	return searchPeers(raw, true)
}

func searchPeers(raw string, remote bool) ([]string, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	if strings.Count(raw, ",") >= 16 {
		return nil, errors.New("最多关联 16 个 Aleph 实例")
	}
	names := strings.Split(raw, ",")
	for i, item := range names {
		name := strings.TrimSpace(item)
		instance := name
		if remote {
			host, inst, ok := strings.Cut(name, "/")
			if !ok || !hostNameRe.MatchString(host) {
				return nil, errors.New("远端 Aleph 需要指定主机和实例")
			}
			instance = inst
		}
		if !InstanceRe.MatchString(instance) || slices.Contains(names[:i], name) {
			return nil, errors.New("请选择不同的 Aleph 实例，名称只能用小写字母、数字和连字符")
		}
		names[i] = name
	}
	slices.Sort(names)
	return names, nil
}

type alephNetwork struct {
	Key, Name string
}

// 每个 Aleph 保持自己的默认网络。只让 Prowlarr 同时接入这些网络，
// 不把任何两个 Aleph 或 Hermes 拉进同一个共享网络。
func alephNetworksForSearch(raw string) ([]alephNetwork, error) {
	names, err := ProwlarrAlephs(raw)
	if err != nil {
		return nil, err
	}
	var out []alephNetwork
	for _, name := range names {
		key := "aleph"
		if len(names) > 1 {
			key += "-" + name
		}
		out = append(out, alephNetwork{Key: key, Name: name + "_default"})
	}
	return out, nil
}

// 审批后再核对 Docker 项目、服务、容器和网络的归属，不能仅凭网络名接入。
// 这里不读容器的环境变量，所有名字都由白名单验证。
func prowlarrGuard(rec Record) (string, error) {
	if rec.App != "prowlarr" {
		return "", nil
	}
	peers, err := ProwlarrAlephs(rec.Params["aleph"])
	if err != nil {
		return "", err
	}
	if !InstanceRe.MatchString(rec.Instance) {
		return "", errors.New("实例名不合法")
	}
	var b strings.Builder
	if len(peers) > 0 {
		// network inspect 只包含活动端点。停止的 Prowlarr 仍会在下次启动时加入原有网络。
		var nets []string
		for _, p := range peers {
			nets = append(nets, p+"_default")
		}
		b.WriteString(`others="$(docker ps -a --filter label=com.docker.compose.service=prowlarr --format '{{.Names}}')" || exit 3; ` +
			`for c in $others; do [ "$c" != "` + rec.Instance + `" ] || continue; ` +
			`networks="$(docker inspect --type container -f '{{range $net,$_ := .NetworkSettings.Networks}}{{println $net}}{{end}}' "$c" 2>/dev/null)" || exit 3; ` +
			`for net in $networks; do case "$net" in ` + strings.Join(nets, "|") + `) echo 'hostower: 此 Aleph 已关联其他 Prowlarr，请先解除原关联'; exit 3;; esac; done; done; `)
	}
	for _, peer := range peers {
		if peer == rec.Instance {
			return "", errors.New("Prowlarr 和 Aleph 不能使用相同的实例名")
		}
		fmt.Fprintf(&b, `[ "$(docker inspect --type container -f '{{index .Config.Labels "com.hostower.app"}}/{{index .Config.Labels "com.docker.compose.project"}}/{{index .Config.Labels "com.docker.compose.service"}}' %s 2>/dev/null)" = "%[1]s/%[1]s/aleph" ] && [ "$(docker network inspect -f '{{index .Labels "com.docker.compose.project"}}/{{index .Labels "com.docker.compose.network"}}' %[1]s_default 2>/dev/null)" = "%[1]s/default" ] || { echo 'hostower: %[1]s 不是本机已安装的 Aleph 或网络不匹配'; exit 3; }; `, peer)
		// Docker 网络标签不限制成员。拒绝已有无关端点的网络，避免让其他容器顺带访问搜索服务。
		fmt.Fprintf(&b, `members="$(docker network inspect -f '{{range .Containers}}{{println .Name}}{{end}}' %[1]s_default 2>/dev/null)" || exit 3; for m in $members; do case "$m" in %[1]s|%[2]s) ;; *) echo 'hostower: %[1]s 的网络中还有其他容器，请先检查关联'; exit 3;; esac; done; `, peer, rec.Instance)
	}
	return b.String(), nil
}

// 恢复备份不能顺带恢复已撤销的网络授权，也不能通过同名实例跨主机继承。
func checkProwlarrRestore(rec Record, saved *Record, compose string) error {
	if rec.App != "prowlarr" || compose == "" {
		return nil
	}
	if saved == nil || saved.App != rec.App || saved.Instance != rec.Instance {
		return errors.New("备份与当前 Prowlarr 实例不匹配")
	}
	peers, err := ProwlarrAlephs(rec.Params["aleph"])
	previous, e := ProwlarrAlephs(saved.Params["aleph"])
	ext := parseExternals(compose)
	mismatch := errors.New("备份的 Aleph 关联与现在不同，请只恢复数据，再到修改设置里重新选择")
	if saved.Params["remote_aleph"] != rec.Params["remote_aleph"] || saved.Params["search_url"] != rec.Params["search_url"] ||
		(rec.Params["remote_aleph"] != "" && (saved.Params["bind"] != rec.Params["bind"] || saved.Params["port"] != rec.Params["port"])) ||
		err != nil || e != nil || !slices.Equal(peers, previous) || len(peers) != len(ext.networks) {
		return mismatch
	}
	for _, x := range peers {
		if !ext.networks[x+"_default"] {
			return mismatch
		}
	}
	return nil
}

// 只把相应实例名显示在面板里。私网名称和其他 Docker 网络均不返回前端。
// 配置与实际网络有差异时，不能把已移除/迁出的对象显示成可配对目标。
func indexSearchPeers(list []Installed, nets map[string][]string) {
	peers := map[string]string{}
	for _, x := range list {
		if (x.App != "aleph" && x.App != SearchAdapter) || x.Type != TypeCompose || x.MovedTo != "" {
			continue
		}
		for _, net := range nets[x.Instance] {
			if (x.App == "aleph" && net == x.Instance+"_default") || (strings.HasPrefix(net, "hw-ar-") && len(net) == 26) {
				if _, ok := peers[net]; ok {
					peers[net] = ""
				} else {
					peers[net] = x.Instance
				}
			}
		}
	}
	for i := range list {
		x := &list[i]
		if x.Type != TypeCompose || x.MovedTo != "" || (x.App != "prowlarr" && x.App != "hermes-docker") {
			continue
		}
		for _, net := range nets[x.Instance] {
			peer := peers[net]
			if peer != "" && ((x.App == "prowlarr" && net == peer+"_default") || (x.App == "hermes-docker" && strings.HasPrefix(net, "hw-ar-"))) {
				x.SearchPeers = append(x.SearchPeers, peer)
			}
		}
		slices.Sort(x.SearchPeers)
		x.SearchPeers = slices.Compact(x.SearchPeers)
	}
}

// 以读取时的原始记录为准，兼容旧记录字段顺序。等待审批期间换过关联时，
// 拒绝用旧计划覆盖新设置。摘要不落盘、不写进备份。
func searchRevision(line string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.TrimSuffix(line, "\r"))))
}

func searchUnchanged(rec Record, alternatives ...Record) string {
	return revisionUnchanged("Prowlarr", rec, alternatives...)
}

func revisionUnchanged(app string, rec Record, alternatives ...Record) string {
	var revisions []string
	for _, r := range append([]Record{rec}, alternatives...) {
		rev := r.searchRevision
		if rev == "" {
			rev = searchRevision(recordJSON(r))
		}
		if !slices.Contains(revisions, rev) {
			revisions = append(revisions, rev)
		}
	}
	return `case "$(printf '%s' "$(cat app.json)" | sha256sum | cut -d ' ' -f 1)" in ` + strings.Join(revisions, "|") + `) true;; *) echo 'hostower: ` + app + ` 设置已变化，请刷新后重试'; exit 3;; esac && `
}

// 同机的搜索实例在应用目录共享一把锁，避免同时审批时抢占同一个 Aleph 网络。
const searchLock = `{ exec 9>../.prowlarr.lock && flock -n 9 || { echo 'hostower: 无法锁定 Prowlarr，请检查 flock 或稍后重试'; exit 3; }; } && `

func checkSearchTargets(v map[string]string) error {
	local, err := ProwlarrAlephs(v["aleph"])
	if err != nil {
		return err
	}
	remote, err := ProwlarrRemoteAlephs(v["remote_aleph"])
	if err != nil {
		return err
	}
	if len(local)+len(remote) > 16 {
		return errors.New("最多关联 16 个 Aleph 实例")
	}
	if endpoint := v["search_url"]; endpoint != "" && (!altURLRe.MatchString(endpoint) || !validAlephURL(endpoint+"/agent-resources")) {
		return errors.New("请填写 Prowlarr 的 HTTPS 地址，不带路径、账号或参数")
	}
	if v["search_url"] != "" && v["bind"] != BindLocal || len(remote) > 0 && (v["bind"] == BindAll || v["bind"] == BindLocal && v["search_url"] == "") {
		return errors.New("跨主机请监听共同的隧道地址，或只监听本机并填写 HTTPS 反代地址")
	}
	return nil
}

// AlephPublicEndpoint 只接受资源授权入口支持的 HTTPS 基地址。
func AlephPublicEndpoint(base string) bool { return validAlephURL(base + "/agent-resources") }
