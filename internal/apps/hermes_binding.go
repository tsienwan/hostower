package apps

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/tsienwan/hostower/internal/snippet"
)

// HermesBinding 由网关针对两份已安装记录生成。两端各存同一份，不含令牌。
// 受管地址不能出现在普通参数中，解除后重新使用原来的手填配置。
type HermesBinding struct {
	Version    int    `json:"version"`
	ID         string `json:"id"`
	AlephHost  string `json:"alephHost"`
	Aleph      string `json:"aleph"`
	HermesHost string `json:"hermesHost"`
	Hermes     string `json:"hermes"`
	AlephURL   string `json:"alephURL"`
	HermesURL  string `json:"hermesURL"`
}

var (
	bindingID         = regexp.MustCompile(`^[0-9a-f]{32}$`)
	errBindingInvalid = errors.New("Aleph 和 Hermes 的绑定信息与实例或地址不符")
	errBindingInUse   = errors.New("请先解除 Aleph 和 Hermes 的双向绑定")
	errBindingRestore = errors.New("请核对备份与当前的双向绑定是否一致，并只恢复数据")
)

func bindingApp(app string) bool {
	return app == "aleph" || app == "hermes-docker"
}

func (b *HermesBinding) sameHost() bool { return b.AlephHost == b.HermesHost }

// BindingFingerprint 只用于让已绑定的 Aleph 识别所属的助手卡片。
// 绑定编号是随机生成的，摘要不含主机和地址，不能作为凭据。
func (r Record) BindingFingerprint(host string) string {
	b := r.Binding
	if b == nil || r.MovedTo != "" || r.Type != TypeCompose || b.validate(r.App, r.Instance, r.Params) != nil {
		return ""
	}
	if r.App == "aleph" && b.AlephHost != host || r.App == "hermes-docker" && b.HermesHost != host {
		return ""
	}
	sum := sha256.Sum256([]byte(b.ID))
	return hex.EncodeToString(sum[:])
}

func (b *HermesBinding) network() string { return "hw-ab-" + b.ID[:20] }

func (b *HermesBinding) localURL(instance, port string) string {
	return "http://" + instance + "-" + b.network() + ":" + port
}

// 私网只接受规范的 IPv4 隧道地址和端口，不接受任意主机名或路径。
func bindingTunnel(raw string) (string, string) {
	u, err := url.Parse(raw)
	if err != nil || !validPort(u.Port()) || !ValidBind(u.Hostname()) || !tunnelBind(u.Hostname()) ||
		raw != "http://"+u.Hostname()+":"+u.Port() {
		return "", ""
	}
	return u.Hostname(), u.Port()
}

func (b *HermesBinding) endpoint(app string) (string, string, string) {
	if app == "aleph" {
		return b.Aleph, b.AlephURL, "8660"
	}
	return b.Hermes, b.HermesURL, "8642"
}

func (b *HermesBinding) validate(app, instance string, params map[string]string) error {
	if b.Version != 1 || !bindingID.MatchString(b.ID) || !bindingApp(app) ||
		!hostNameRe.MatchString(b.AlephHost) || !hostNameRe.MatchString(b.HermesHost) ||
		!InstanceRe.MatchString(b.Aleph) || !InstanceRe.MatchString(b.Hermes) ||
		(b.sameHost() && b.Aleph == b.Hermes) {
		return errBindingInvalid
	}
	for _, side := range []string{"aleph", "hermes-docker"} {
		owner, endpoint, port := b.endpoint(side)
		if side == app && owner != instance {
			return errBindingInvalid
		}
		if AlephPublicEndpoint(endpoint) && endpoint == strings.ToLower(endpoint) {
			if side == app && side == "aleph" && params["public_url"] != endpoint {
				return errBindingInvalid
			}
			continue
		}
		if b.sameHost() {
			if endpoint != b.localURL(owner, port) {
				return errBindingInvalid
			}
			continue
		}
		if ip, p := bindingTunnel(endpoint); ip == "" || (side == app && params["port"] != p) {
			return errBindingInvalid
		}
	}
	if app == "hermes-docker" && params["aleph_url"] != "" && params["aleph_url"] != b.AlephURL {
		return errBindingInvalid
	}
	return nil
}

func bindingField(parent *yaml.Node, name string, child *yaml.Node) {
	parent.Content = append(parent.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: name}, child)
}

func bindingString(s string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Value: s, Style: yaml.DoubleQuotedStyle}
}

// 保留默认网络和监听地址。同机专网是外部网络，Compose 重建会自动加入，
// 任一端 down 都不会删除另一端的网络。跨机仅追加该服务的端口，不开放 Hermes 控制台。
func (b *HermesBinding) configure(root *yaml.Node, app, instance string, values map[string]string) error {
	svc := mapGet(mapGet(root, "services"), bindingService(app))
	env, labels, ports := mapGet(svc, "environment"), mapGet(svc, "labels"), mapGet(svc, "ports")
	if env == nil || labels == nil || ports == nil || ports.Kind != yaml.SequenceNode {
		return errBindingInvalid
	}
	bindingField(labels, "com.hostower.binding", bindingString(b.ID))
	if app == "hermes-docker" {
		bindingField(env, "HERMES_ALEPH_BINDING", bindingString(b.ID))
		bindingField(env, "HERMES_ALEPH_PEER", bindingString(b.Aleph))
	}
	if b.sameHost() {
		nets := mapGet(root, "networks")
		if mapGet(svc, "networks") != nil || (nets != nil && !(app == "aleph" && nets.Kind == yaml.MappingNode && len(nets.Content) == 2 && mapGet(nets, "creator-egress") != nil)) {
			return errBindingInvalid
		}
		var svcNets, topNets yaml.Node
		if err := svcNets.Encode(map[string]any{
			"default": map[string]any{},
			"binding": map[string]any{"aliases": []string{instance + "-" + b.network()}},
		}); err != nil {
			return err
		}
		if err := topNets.Encode(map[string]any{
			"binding": map[string]any{"external": true, "name": b.network()},
		}); err != nil {
			return err
		}
		bindingField(svc, "networks", &svcNets)
		if nets == nil {
			bindingField(root, "networks", &topNets)
		} else {
			// 只把 Aleph 接入绑定专网，浏览器始终独占出站网络。
			nets.Content = append(nets.Content, topNets.Content...)
		}
	} else {
		_, endpoint, internal := b.endpoint(app)
		if ip, port := bindingTunnel(endpoint); ip != "" && values["bind"] != ip && values["bind"] != BindAll {
			ports.Content = append(ports.Content, bindingString(ip+":"+port+":"+internal))
		}
	}
	return nil
}

// PlanBinding 只能显式绑定或解除当前实例；换目标必须先解除旧的。
// 与升级共用校验和密钥处理，绝不把受管地址写到手动配置中。
func (a *App) PlanBinding(rec Record, binding *HermesBinding) (*Install, error) {
	if !bindingApp(rec.App) || a.Name != rec.App || a.Type != TypeCompose || rec.Type != a.Type || rec.MovedTo != "" {
		return nil, errBindingInvalid
	}
	if rec.Binding != nil && binding != nil && *rec.Binding != *binding {
		return nil, errBindingInUse
	}
	if a.UpgradeBlocked(rec.Version) {
		return nil, a.blockedErr(rec.Version)
	}
	values, err := a.Values(rec.Params)
	if err != nil {
		return nil, err
	}
	if binding == nil && rec.Binding == nil {
		return nil, errBindingInvalid
	}
	if binding != nil {
		copy := *binding
		binding = &copy
	}
	return a.planManaged(rec, values, nil, a.EffectiveRecord(rec).Version != a.Version, a.keepTags(rec.Tags), nil, binding)
}

func bindingService(app string) string {
	if app == "hermes-docker" {
		return "hermes"
	}
	return "aleph"
}

// 同一台主机两端共用一把锁，防止根据旧审批同时改写关联或删除对方的专网。
const bindingLock = `{ exec 8>../.hermes-binding.lock && flock -n 8 || { echo 'hostower: 请检查 flock 或稍后重试'; exit 3; }; } && `

func bindingUnchanged(rec Record) string {
	return revisionUnchanged("Aleph / Hermes", rec)
}

// 即使以其他应用的名字重新提交安装，也不能覆盖当前双向绑定。旧版未绑定实例仍可原样重装。
func bindingInstallGuard(instance string) string {
	file := instanceDir(instance) + "/app.json"
	return `if [ -e ` + file + ` ] && grep -Eq '"app"[[:space:]]*:[[:space:]]*"(aleph|hermes-docker)"' ` + file + `; then ` +
		`exec 8>"$HOME/.hostower/apps/.hermes-binding.lock" && flock -n 8 || exit 3; ` +
		`if grep -Eq '"creator_browser"[[:space:]]*:[[:space:]]*"on"' ` + file + `; then echo 'hostower: 已启用 VPS 浏览器，请通过“修改设置”调整'; exit 3; fi; ` +
		`if grep -Eq '"binding"[[:space:]]*:[[:space:]]*\{' ` + file + `; then echo 'hostower: ` + errBindingInUse.Error() + `'; exit 3; fi; fi; `
}

// 容器丢失时允许从已批准的 Compose 重建；已有同名容器必须属于当前绑定。
func startBinding(rec Record, action string) (string, error) {
	b := rec.Binding
	if err := b.validate(rec.App, rec.Instance, rec.Params); err != nil {
		return "", err
	}
	cmd := "cd " + instanceDir(rec.Instance) + " && " + bindingLock + bindingUnchanged(rec)
	cmd += `names="$(docker ps -a --format '{{.Names}}' </dev/null)" && { ! printf '%s\n' "$names" | grep -qxF -- ` + rec.Instance + " || " + BindingContainer(rec) + "; } && "
	if b.sameHost() {
		cmd += "{ " + b.networkScript() + "ab_open; } && "
	}
	if rec.App == "aleph" {
		cmd += alephKeyGuard
	}
	cmd += "docker compose -p " + rec.Instance + " up -d --wait --wait-timeout 90"
	if action == ActRestart {
		cmd += " --force-recreate"
	}
	cmd += " && " + BindingContainer(rec)
	if b.sameHost() {
		cmd += ` && ab_check && printf '%s\n' "$ab_members" | grep -qxF -- ` + rec.Instance
	}
	return cmd + memoryRejoin(rec) + alephRejoin(rec), nil
}

// BindingContainer 在批准执行时复核容器名、实例、服务和绑定标签。
func BindingContainer(rec Record) string {
	if !InstanceRe.MatchString(rec.Instance) || !bindingApp(rec.App) || (rec.Binding != nil && !bindingID.MatchString(rec.Binding.ID)) {
		return "false"
	}
	want := "/" + rec.Instance + " " + rec.Instance + " " + rec.Instance + " " + bindingService(rec.App)
	if rec.Binding != nil {
		want += " " + rec.Binding.ID
	}
	return `[ "$(docker inspect --type container -f '{{.Name}} {{index .Config.Labels "com.hostower.app"}} {{index .Config.Labels "com.docker.compose.project"}} {{index .Config.Labels "com.docker.compose.service"}}{{with index .Config.Labels "com.hostower.binding"}} {{.}}{{end}}' ` + rec.Instance + ` </dev/null 2>/dev/null)" = ` + snippet.Quote(want) + " ]"
}

// 不复用重名网络。核对完整绑定编号、网络类型及所有成员的容器标签，
// 最后一个成员退出时按网络 ID 删除，避免清理另一个同名网络。
func (b *HermesBinding) networkScript() string {
	n := b.network()
	a := Record{App: "aleph", Instance: b.Aleph, Binding: b}
	h := Record{App: "hermes-docker", Instance: b.Hermes, Binding: b}
	return `ab_check() { ` +
		`[ "$(docker network inspect -f '{{.Name}} {{.Driver}} {{.Internal}} {{index .Labels "com.hostower.binding"}}' "$ab_id")" = "` + n + ` bridge true ` + b.ID + `" ] || return 1; ` +
		`ab_members="$(docker network inspect -f '{{range .Containers}}{{println .Name}}{{end}}' "$ab_id")" || return 1; ` +
		`for c in $ab_members; do case "$c" in ` + b.Aleph + `) ` + BindingContainer(a) + ` || return 1;; ` + b.Hermes + `) ` + BindingContainer(h) + ` || return 1;; *) return 1;; esac; done; }; ` +
		`ab_open() { ab_id="$(docker network inspect -f '{{.Id}}' ` + n + ` 2>/dev/null)" || ab_id="$(docker network create --internal --driver bridge --label com.hostower.binding=` + b.ID + " " + n + `)" || return 1; ab_check; }; ` +
		`ab_close() { ab_check && { [ -n "$ab_members" ] || docker network rm "$ab_id" >/dev/null; }; }; `
}

// 修改绑定、切换 Aleph 浏览器和更新沿用相同的受管 Compose 路径。所有检查先于写入；容器启动、
// 标签复核、旧网络恢复全部成功才提交 app.json，失败则恢复原容器及其连接。
func (a *App) planLinkedCompose(in *Install, rec, next Record, keep []string, pull bool, removeOld []ImageInUse) (*Install, error) {
	b := next.Binding
	if rec.Binding != nil {
		if err := rec.Binding.validate(rec.App, rec.Instance, rec.Params); err != nil {
			return nil, err
		}
		if rec.Params["aleph_url"] != next.Params["aleph_url"] || in.Secrets["HERMES_API_KEY"] != "" || in.Secrets["ALEPH_KEY"] != "" {
			return nil, errBindingInUse
		}
		b = rec.Binding
	}
	if rec.App != a.Name || rec.Type != a.Type || rec.MovedTo != "" {
		return nil, errBindingInvalid
	}
	next.memoryPeers = rec.memoryPeers
	if b != nil {
		in.BindingRecord = &next
	}
	localBinding := b != nil && b.sameHost()
	enabling := !hasCreatorBrowser(rec) && hasCreatorBrowser(next)
	disabling := hasCreatorBrowser(rec) && !hasCreatorBrowser(next)
	var cmd strings.Builder
	cmd.WriteString("docker compose version </dev/null >/dev/null 2>&1 && umask 077 && cd " + instanceDir(rec.Instance) + " && " + bindingLock + bindingUnchanged(rec))
	if b != nil {
		cmd.WriteString(BindingContainer(rec) + " && ")
	} else {
		// 容器丢失时允许从受管清单重建；不碰同名的其他容器。
		cmd.WriteString(`names="$(docker ps -a --format '{{.Names}}' </dev/null)" && { ! printf '%s\n' "$names" | grep -qxF -- ` + rec.Instance + " || " + BindingContainer(rec) + "; } && ")
	}
	ext := parseExternals(in.Compose)
	if localBinding {
		// 此专网由本次计划创建并逐一检查成员，其余共享网络仍需预先存在。
		delete(ext.networks, b.network())
	}
	cmd.WriteString("{ " + subpathGuard(in.Compose) + externalGuard(ext) + a.nonlocalBind(next.Params) + "true; } && ")
	if next.Binding != nil {
		_, endpoint, _ := next.Binding.endpoint(rec.App)
		if ip, _ := bindingTunnel(endpoint); ip != "" && next.Params["bind"] == BindLocal {
			cmd.WriteString("{ " + a.nonlocalBind(map[string]string{"bind": ip}) + "true; } && ")
		}
	}
	if rec.App == "aleph" && len(in.Secrets) == 0 {
		// 在启动浏览器或修改网络前检查原口令。
		cmd.WriteString(alephKeyGuard)
	}
	cmd.WriteString(writeCreatorPolicy(next))
	cmd.WriteString("cat > compose.yaml.pending <<'" + heredocTag + "' && ( ")
	compose := "docker compose -p " + rec.Instance
	up := compose + " up -d --wait --wait-timeout 90"
	if hasCreatorBrowser(rec) && hasCreatorBrowser(next) && !pull && (rec.Binding == nil) != (next.Binding == nil) {
		// 只更改助手绑定时，浏览器的运行状态和登录会话都不应被打扰。
		up += " --no-deps aleph"
	}
	up += " </dev/null"
	if localBinding {
		cmd.WriteString(b.networkScript())
	}
	cmd.WriteString("ab_join() { true" + memoryRejoin(rec) + alephRejoin(rec) + "; }; ")
	cmd.WriteString("ab_apply() { ")
	if pull {
		cmd.WriteString(compose + " -f compose.yaml.pending pull </dev/null && ")
	}
	cmd.WriteString("printf '%s\\n' " + snippet.Quote(recordJSON(next)) + " > app.json.pending && cp -p compose.yaml compose.yaml.prev && ")
	replaceKey := rec.App == "aleph" && len(in.Secrets) > 0
	if replaceKey {
		// 只在明确重选口令时修复丢失的 .env，失败回退也不能以空口令重启。
		cmd.WriteString("cat > .env.pending && " + strings.ReplaceAll(alephKeyGuard, ".env", ".env.pending"))
		cmd.WriteString("{ if grep -q '^ALEPH_KEY=.' .env 2>/dev/null; then cp -p .env .env.prev; else cp -p .env.pending .env.prev; fi; } && ")
	} else if len(in.Secrets) > 0 {
		cmd.WriteString("cp -p .env .env.prev && ")
	}
	if localBinding {
		cmd.WriteString("ab_open </dev/null && ")
	}
	cmd.WriteString("ab_active=1 && ")
	if enabling {
		// 先让浏览器用临时清单单独通过探活，此时原 Aleph 仍在服务。
		cmd.WriteString(compose + " -f compose.yaml.pending up -d --wait --wait-timeout 90 creator-browser </dev/null && ")
	}
	if replaceKey {
		cmd.WriteString("mv -f .env.pending .env && ")
	} else if len(in.Secrets) > 0 {
		cmd.WriteString("( " + writeEnv(keep) + "true ) && ")
	}
	cmd.WriteString("mv -f compose.yaml.pending compose.yaml && ab_switched=1 && " + up + " && " + BindingContainer(next) + " && ab_join && ")
	if localBinding {
		if next.Binding != nil {
			cmd.WriteString("ab_check && printf '%s\\n' \"$ab_members\" | grep -qxF -- " + rec.Instance + " && ")
		} else {
			cmd.WriteString("ab_close && ")
		}
	}
	if disabling {
		cmd.WriteString(removeCreatorBrowser(rec.Instance, "compose.yaml.prev"))
	}
	cmd.WriteString("mv -f app.json.pending app.json; }; ")
	cmd.WriteString("ab_restore() { ")
	if enabling {
		cmd.WriteString(`file=compose.yaml; [ ! -f compose.yaml.pending ] || file=compose.yaml.pending; ` + removeCreatorBrowser(rec.Instance, `"$file"`) + "true || echo 'hostower: 浏览器未清理，请检查应用状态'; ")
	}
	cmd.WriteString("mv -f compose.yaml.prev compose.yaml && ")
	if len(in.Secrets) > 0 {
		cmd.WriteString("mv -f .env.prev .env && ")
	}
	if localBinding && rec.Binding != nil {
		cmd.WriteString("ab_open && ")
	}
	if enabling {
		// 旧服务还没被替换时，不重启它，也不启动原本停着的实例。
		cmd.WriteString(`{ [ "$ab_switched" = 1 ] || return 0; } && `)
	}
	cmd.WriteString(up + " && " + BindingContainer(rec) + " && ab_join")
	if localBinding && rec.Binding == nil {
		cmd.WriteString(" && ab_close")
	}
	cmd.WriteString("; }; ab_clean() { rm -f compose.yaml.pending app.json.pending compose.yaml.prev")
	if len(in.Secrets) > 0 {
		cmd.WriteString(" .env.prev")
	}
	if replaceKey {
		cmd.WriteString(" .env.pending")
	}
	cmd.WriteString("; }; ab_switched=0; ab_active=0; ab_apply || { if [ \"$ab_active\" = 1 ]; then ab_restore || { echo 'hostower: 未能恢复原容器，请检查应用状态'; exit 3; }; fi; ab_clean; exit 3; }; ab_clean )")
	if len(removeOld) > 0 {
		cmd.WriteString(removeImagesSuffix(OldImages(removeOld, in.Compose)))
	}
	cmd.WriteString("\n" + in.Compose + heredocTag)
	in.Command = cmd.String()
	return in, nil
}
