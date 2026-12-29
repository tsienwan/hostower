package gateway

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/kernel"
)

const alephResourcesSource = "app-aleph-resources:"

// 仅保护资源向导生成的专用名称，不影响用户自行命名的其他应用密钥。
var alephResourceRef = regexp.MustCompile(`^aleph-res-[0-9a-f]{24}-[a-z0-9._-]+$`)
var alephResourceKey = regexp.MustCompile(`^aleph_res_[a-zA-Z0-9_-]{43}$`)
var searchUnready = regexp.MustCompile(`(?i)\b(?:unhealthy|health:\s*starting)\b`)

type alephResourcesBody struct {
	apps.AlephResources
	Host    string `json:"host"`
	Secret  string `json:"secret"`
	Preview bool   `json:"preview"`
}

// 同一份密钥引用只可发往首次选择的主机、容器、助手和地址。
func (in alephResourcesBody) secretPrefix() string {
	fields := []string{in.Host, in.Instance, in.Profile, in.Local, in.Endpoint}
	if in.Adapter != "" || in.AdapterHost != "" {
		// 即使两个适配器共用同一个 HTTPS 入口，也不能互用授权或改为手填地址绕过校验。
		fields = append([]string{apps.SearchAdapter, in.AdapterHost, in.Adapter}, fields...)
	}
	sum := sha256.Sum256([]byte(strings.Join(fields, "\n")))
	return fmt.Sprintf("aleph-res-%x-", sum[:12])
}

// 适配器有两个固定容器，两个都属于该应用、都在运行才能接入。列表中的网络只供展示。
func (in alephResourcesBody) adapterGrant(source hostApps) string {
	if source.Error != "" || source.Host != in.AdapterHost || in.Op != "connect" || in.Mode != "search" {
		return ""
	}
	a := findInstalled(source, in.Adapter)
	if a == nil || a.Type != apps.TypeCompose || a.App != apps.SearchAdapter || a.MovedTo != "" || len(a.Containers) != 2 || !running(a) {
		return ""
	}
	relay, search := false, false
	for _, c := range a.Containers {
		if searchUnready.MatchString(c.Status) {
			return ""
		}
		relay = relay || c.Name == in.Adapter+"-relay"
		search = search || c.Name == in.Adapter+"-search"
	}
	if !relay || !search {
		return ""
	}
	if in.AdapterHost == in.Host {
		if in.Local != in.Adapter || in.Endpoint != "" {
			return ""
		}
	} else if in.Local != "" || in.Endpoint != a.Params["public_url"]+"/agent-resources" || !apps.AlephPublicEndpoint(a.Params["public_url"]) {
		return ""
	}
	suffix, ok := strings.CutPrefix(in.Secret, in.secretPrefix())
	if !ok || len(suffix) != 16 {
		return ""
	}
	grants, err := apps.SearchGrants(a.Params["grants"])
	if err != nil {
		return ""
	}
	match := ""
	for _, digest := range grants {
		if strings.HasPrefix(digest, suffix) {
			if match != "" {
				return ""
			}
			match = digest
		}
	}
	return match
}

// 跨主机接入命令只在 Hermes 所在的主机执行，因此还需在请求来源中标出适配器。
func adapterMark(t appTarget) string { return "|aleph-search:" + t.Host + "/" + t.Instance + "|" }

// 只占用本次操作涉及的实例，避免检查完待审批列表到实际提交之间另一侧也提交。
// 接入时第一个目标为 Hermes。不同 Hermes 共用同一来源时，允许各自独立等待审批。
func (s *Server) reserveResources(w http.ResponseWriter, targets []appTarget, pairing bool) func() {
	return s.reserveConnections(w, targets, pairing, pairing)
}

// 绑定将重建两端，不可跳过第二个目标正在执行的资源授权。
func (s *Server) reserveConnections(w http.ResponseWriter, targets []appTarget, pairing, shareSource bool) func() {
	if len(targets) == 0 {
		return func() {}
	}
	held := map[appTarget]bool{}
	release := func() {
		for t := range held {
			s.resourceChanges.Delete(t)
		}
	}
	busy := func() func() {
		release()
		writeErr(w, 409, "上一个操作还没做完，等它做完再试")
		return nil
	}
	for _, t := range targets {
		if held[t] {
			continue
		}
		if _, taken := s.resourceChanges.LoadOrStore(t, struct{}{}); taken {
			return busy()
		}
		held[t] = true
	}
	for _, q := range s.Kernel.List(0) {
		if !memoryPending(q) {
			continue
		}
		link := strings.HasPrefix(q.Snippet, alephResourcesSource)
		if !pairing && !link && !strings.HasPrefix(q.Snippet, bindingSource) {
			continue
		}
		for t := range held {
			if shareSource && link && t != targets[0] {
				continue
			}
			if touchesApp(q, t.Host, t.Instance) || link && strings.Contains(q.Snippet, adapterMark(t)) {
				return busy()
			}
		}
	}
	return release
}

// 只配置 Hermes 使用者交来的受限授权。绝不代替 Aleph 开权限、生成或撤销密钥。
func (s *Server) appAlephResources(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	var in alephResourcesBody
	if !readJSON(w, r, &in) {
		return
	}
	if !in.Preview && !s.requireVerified(w, r) {
		return
	}
	if _, ok := s.Kernel.Inventory().Host(in.Host); !ok {
		fail(w, kernel.ErrNotFound)
		return
	}
	ha := s.installedRecords(r.Context(), actor(sessionOf(r)), []string{in.Host})[0]
	x := findInstalled(ha, in.Instance)
	if ha.Error != "" || !usableHermes(x) {
		writeErr(w, 400, "请选择正在运行的容器版 Hermes")
		return
	}
	if in.Profile != "" {
		c, err := s.crewCard(in.Host, "hermes", in.Profile)
		if err != nil || c == nil || c.Host != in.Host || c.Kind != "hermes" || c.Profile != in.Profile || c.Container != in.Instance || in.Op == "connect" && !c.Ready {
			writeErr(w, 400, "这个 Hermes 里没有该助手")
			return
		}
	}
	if in.Adapter != "" && in.AdapterHost != "" {
		source := ha
		if in.AdapterHost != in.Host {
			if _, ok := s.Kernel.Inventory().Host(in.AdapterHost); !ok {
				fail(w, kernel.ErrNotFound)
				return
			}
			source = s.installedRecords(r.Context(), actor(sessionOf(r)), []string{in.AdapterHost})[0]
		}
		in.GrantSHA256 = in.adapterGrant(source)
		if in.GrantSHA256 == "" {
			writeErr(w, 400, "请选择运行中的搜索适配器，并核对地址和只读授权")
			return
		}
	} else if in.Local != "" {
		a := findInstalled(ha, in.Local)
		if a == nil || !a.Known {
			writeErr(w, 400, "请选择同一主机上正在运行的 Aleph")
			return
		}
		if main, ok := a.AlephContainer(); !ok || main.State != "running" {
			writeErr(w, 400, "请选择同一主机上正在运行的 Aleph")
			return
		}
	}
	cmd, err := in.Command()
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	pt := plannedTarget{host: in.Host, command: cmd, timeout: 10 * time.Minute}
	if in.Op == "connect" && in.Profile != "" {
		// 新助手接管、两次授权检查、重载、试连和失败回滚的等待合计可达 603 秒，留出容器调度余量。
		pt.timeout = 12 * time.Minute
	}
	if in.Op == "connect" {
		if !appSecretRe.MatchString(in.Secret) || !alephResourceRef.MatchString(in.Secret) || !strings.HasPrefix(in.Secret, in.secretPrefix()) || s.Secrets == nil || !s.Secrets.Available() {
			writeErr(w, 400, "请选择 Aleph 资源授权密钥")
			return
		}
		ref := "app/" + in.Secret
		known, err := s.Secrets.List()
		found := false
		for _, m := range known {
			if m.Name == ref {
				found = true
				break
			}
		}
		if err != nil || !found {
			writeErr(w, 400, "请选择 Aleph 资源授权密钥")
			return
		}
		pt.input = &kernel.Input{Kind: "secret", Label: "Aleph 资源授权密钥", Ref: ref}
	} else if in.Secret != "" {
		writeErr(w, 400, "请选择 Hermes 助手、Aleph 地址和匹配的授权")
		return
	}
	name := in.Instance
	if in.Profile != "" {
		name += "/" + in.Profile
	}
	intent := func(int) string {
		switch in.Op {
		case "check":
			return "检查 Aleph 资源连接 " + name
		case "disconnect":
			return "移除 Aleph 资源连接 " + name
		case "recover":
			return "恢复 Aleph 资源配置 " + name
		default:
			return "接入 Aleph 资源 " + name + " (" + in.Mode + ")"
		}
	}
	source := alephResourcesSource + in.Instance + "@" + x.Version
	targets := []appTarget{{Host: in.Host, Instance: in.Instance}}
	if in.Adapter != "" {
		t := appTarget{Host: in.AdapterHost, Instance: in.Adapter}
		targets = append(targets, t)
		source += adapterMark(t)
	} else if in.Local != "" {
		targets = append(targets, appTarget{Host: in.Host, Instance: in.Local})
	} else if in.Op != "connect" {
		// 断开与恢复沿用旧协议，不传来源。仅用观测到的同机专网避免重建时碰撞。
		for _, peer := range x.SearchPeers {
			if a := findInstalled(ha, peer); a != nil && a.App == apps.SearchAdapter {
				t := appTarget{Host: in.Host, Instance: peer}
				targets = append(targets, t)
				source += adapterMark(t)
			}
		}
	}
	// 保留与记忆操作间的提交互斥，不在锁内查询远程主机。
	s.memoryMu.Lock()
	defer s.memoryMu.Unlock()
	release := s.reserveResources(w, targets, true)
	if release == nil {
		return
	}
	defer release()
	s.submitPlan(w, r, []plannedTarget{pt}, in.Preview, kernel.Strategy{}, intent, source)
}
