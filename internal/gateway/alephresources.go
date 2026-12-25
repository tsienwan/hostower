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

type alephResourcesBody struct {
	apps.AlephResources
	Host    string `json:"host"`
	Secret  string `json:"secret"`
	Preview bool   `json:"preview"`
}

// 同一份密钥引用只可发往首次选择的主机、容器、助手和地址。
func (in alephResourcesBody) secretPrefix() string {
	sum := sha256.Sum256([]byte(strings.Join([]string{in.Host, in.Instance, in.Profile, in.Local, in.Endpoint}, "\n")))
	return fmt.Sprintf("aleph-res-%x-", sum[:12])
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
	cmd, err := in.Command()
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if !in.Preview && !s.requireVerified(w, r) {
		return
	}
	if _, ok := s.Kernel.Inventory().Host(in.Host); !ok {
		fail(w, kernel.ErrNotFound)
		return
	}
	s.memoryMu.Lock()
	defer s.memoryMu.Unlock()
	ha := s.installedRecords(r.Context(), actor(sessionOf(r)), []string{in.Host})[0]
	x := findInstalled(ha, in.Instance)
	if ha.Error != "" || x == nil || !isHermes(x) || !running(x) {
		writeErr(w, 400, "请选择正在运行的容器版 Hermes")
		return
	}
	if in.Profile != "" {
		c, err := s.crewCard(in.Host, "hermes", in.Profile)
		if err != nil || c == nil || c.Container != in.Instance {
			writeErr(w, 400, "这个 Hermes 里没有该助手")
			return
		}
	}
	if in.Local != "" {
		a := findInstalled(ha, in.Local)
		if a == nil || a.App != "aleph" || a.MovedTo != "" || !running(a) {
			writeErr(w, 400, "请选择同一主机上正在运行的 Aleph")
			return
		}
	}
	for _, q := range s.Kernel.List(0) {
		// 不同 Hermes 配对只共用 Aleph 服务，不共用配置、网络或重载操作。
		// 同一 Hermes 仍串行，涉及同机 Aleph 的其他运行中操作仍互斥。
		pairing := strings.HasPrefix(q.Snippet, alephResourcesSource)
		if memoryPending(q) && (pairing || strings.HasPrefix(q.Snippet, memorySource) || q.State == kernel.StateRunning) &&
			(touchesApp(q, in.Host, in.Instance) || !pairing && in.Local != "" && touchesApp(q, in.Host, in.Local)) {
			writeErr(w, 409, "上一个操作还没做完，等它做完再试")
			return
		}
	}
	pt := plannedTarget{host: in.Host, command: cmd, timeout: 10 * time.Minute}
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
	s.submitPlan(w, r, []plannedTarget{pt}, in.Preview, kernel.Strategy{}, intent, alephResourcesSource+in.Instance+"@"+x.Version)
}
