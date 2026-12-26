package gateway

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/kernel"
)

// 一个索引经同机 Aleph 服务于两个独立 Hermes；审批和应用密钥引用都不能串用。
func TestAlephMultipleHermes(t *testing.T) {
	s := memorySetup(t, "mem")
	installAs(t, s, "web-1", "aleph", "catalog")
	installAs(t, s, "web-1", "aleph", "catalog-2")
	a := alephResourcesBody{Host: "web-1", AlephResources: apps.AlephResources{Instance: "hermes-a", Local: "catalog", Mode: "search", Op: "connect"}}
	b := a
	b.Instance, b.Mode = "hermes-b", "confirm"
	c := b
	c.Local = "catalog-2"
	token := func() string {
		buf := make([]byte, 32)
		if _, err := rand.Read(buf); err != nil {
			t.Fatal(err)
		}
		return "aleph_res_" + base64.RawURLEncoding.EncodeToString(buf)
	}
	ka, kb := token(), token()
	a.Secret, b.Secret = a.secretPrefix()+"a", b.secretPrefix()+"b"
	put := func(name, value string, want int) {
		t.Helper()
		raw, _ := json.Marshal(map[string]string{"name": name, "value": value})
		r := httptest.NewRequest("PUT", "/api/v1/appsecrets", bytes.NewReader(raw))
		w := httptest.NewRecorder()
		s.putAppSecret(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, memorySession("owner", true))))
		if w.Code != want || strings.Contains(w.Body.String(), value) {
			t.Fatalf("写入应用密钥返回 %d，预期 %d 或响应包含值", w.Code, want)
		}
	}
	put(a.Secret, strings.TrimPrefix(ka, "aleph_res_"), 400)
	put("aleph-res-user", strings.TrimPrefix(ka, "aleph_res_"), 200)
	put(a.Secret, ka, 200)
	put(b.Secret, kb, 200)
	post := func(in alephResourcesBody, want int) *kernel.Request {
		t.Helper()
		raw, _ := json.Marshal(in)
		r := httptest.NewRequest("POST", "/api/v1/apps/aleph-resources", bytes.NewReader(raw))
		w := httptest.NewRecorder()
		s.appAlephResources(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, memorySession("owner", true))))
		if strings.Contains(w.Body.String(), ka) || strings.Contains(w.Body.String(), kb) {
			t.Fatal("响应包含授权密钥")
		}
		if w.Code != want {
			t.Fatalf("目标 %s / %s 状态 %d，预期 %d", in.Instance, in.Local, w.Code, want)
		}
		if want != 200 {
			return nil
		}
		var res struct{ Requests []*kernel.Request }
		if json.Unmarshal(w.Body.Bytes(), &res) != nil || len(res.Requests) != 1 {
			t.Fatal("没有独立审批")
		}
		q := res.Requests[0]
		if q.State != kernel.StatePending || q.Input == nil || q.Input.Ref != "app/"+in.Secret || len(q.Targets) != 1 || !strings.Contains(q.Targets[0].Command, "h="+in.Instance+"; net=") {
			t.Fatal("审批未锁定目标实例及凭据引用")
		}
		return q
	}
	c.Secret = b.Secret
	post(c, 400)
	c = b
	c.Secret = a.Secret
	post(c, 400)
	// 跨主机无需把搜索服务或 Aleph 部署在 Hermes 所在主机。即使助手同名，
	// 也不允许复用另一主机、同机专网或另一 HTTPS 地址的密钥引用。
	installAs(t, s, "web-2", "hermes-docker", "hermes-a")
	remote := a
	remote.Host, remote.Local, remote.Endpoint = "web-2", "", "https://media.example.com:8443/agent-resources"
	post(remote, 400)
	remote.Secret = remote.secretPrefix() + "c"
	put(remote.Secret, token(), 200)
	// 两台主机可以有同名实例和同名助手。先确保每个备选目标本身都有效，再逐一交叉试用密钥。
	writer := remote
	writer.Profile = "writer"
	for _, v := range []struct {
		host, instance, profile string
		ready                   bool
	}{
		{"web-2", "hermes-a", "writer", true}, {"web-1", "hermes-a", "writer", true},
		{"web-2", "hermes-a", "editor", true}, {"web-2", "hermes-c", "other", true}, {"web-2", "hermes-a", "pending", false},
	} {
		if err := s.cardSave(agentCard{V: 1, Host: v.host, Container: v.instance, Kind: "hermes", Profile: v.profile, Name: v.profile, botCard: botCard{Ready: v.ready}}); err != nil {
			t.Fatal(err)
		}
	}
	post(writer, 400) // 默认助手的授权
	writer.Secret = writer.secretPrefix() + "writer"
	put(writer.Secret, token(), 200)
	for _, change := range []func(*alephResourcesBody){
		func(x *alephResourcesBody) { x.Host = "web-1" },
		func(x *alephResourcesBody) { x.Profile = "editor" },
		func(x *alephResourcesBody) { x.Profile = "" },
	} {
		x := writer
		change(&x)
		post(x, 400)
	}
	for _, profile := range []string{"pending", "other", "default"} {
		x := writer
		x.Profile = profile
		x.Secret = x.secretPrefix() + "invalid"
		put(x.Secret, token(), 200)
		post(x, 400)
	}
	pending := post(writer, 200)
	if pending.Targets[0].Host != writer.Host || !strings.Contains(pending.Intent, "hermes-a/writer") || pending.Targets[0].TimeoutSec != 720 {
		t.Fatal("具名助手的审批目标或回滚超时不正确")
	}
	denyIt(t, s, pending.ID)
	wrong := remote
	wrong.Host = a.Host
	post(wrong, 400)
	wrong = remote
	wrong.Endpoint = "https://other.example.com/agent-resources"
	post(wrong, 400)
	wrong = remote
	wrong.Local = "catalog"
	post(wrong, 400)
	target := post(remote, 200).Targets[0]
	if target.Host != remote.Host || target.TimeoutSec != 600 || !strings.Contains(target.Command, remote.Endpoint) || strings.Contains(target.Command, "docker network create") {
		t.Fatal("跨主机接入必须在 Hermes 所在主机使用指定的 HTTPS 地址，不能创建同机网络")
	}
	left := post(a, 200)
	post(c, 400)
	right := post(b, 200)
	if left.ID == right.ID || left.Input.Ref == right.Input.Ref {
		t.Fatal("同机配对错误复用了请求或密钥")
	}
	post(a, 409)
	post(b, 409)
}

func TestAlephCloneDropsCustomTools(t *testing.T) {
	py, err := exec.LookPath("python3")
	if runtime.GOOS == "windows" {
		if x, e := exec.LookPath("py"); e == nil {
			py, err = x, nil
		}
	}
	if err != nil {
		t.Skip("没有 python3")
	}
	// 用自建临时目录模拟默认助手，不读取主机上的 Hermes 配置。
	src := strings.Replace(alephClone, `Path("/opt/data")`, `Path.cwd()`, 1)
	src = strings.Replace(src, "from ruamel.yaml import YAML", `
import json, secrets
from types import SimpleNamespace
class YAML:
    def load(self, data):
        return json.loads(data)
    def dump(self, data, path):
        path.write_text(json.dumps(data))
secret = "aleph_res_"+secrets.token_urlsafe(32)
root = Path.cwd()
original = {"mcp_servers": {"custom":{"url":"https://example.com/agent-resources"}, "inline":{"headers":{"Authorization":"Bearer "+secret}}, "other":{"command":"example"}}, "model":"example"}
(root/"config.yaml").write_text(json.dumps(original))
(root/".env").write_text("OTHER=keep\nMY_TOKEN="+secret+"\n")
(root/"skills"/"aleph-resources").mkdir(parents=True)
(root/"skills"/"aleph-resources"/".hostower-skill.json").write_text("{}")
(root/"skills"/"aleph-resources"/"SKILL.md").write_text("managed")
(root/"skills"/"books").mkdir()
(root/"skills"/"books"/"SKILL.md").write_text("keep")
Path.symlink_to=lambda *args, **kwargs: None
os.environ["HOSTOWER_ALEPH_TOKEN"]=secret
def run(cmd, env, **kwargs):
    home=Path(env["HERMES_HOME"])
    assert "HOSTOWER_ALEPH_TOKEN" not in env
    assert (home/".env").read_text()=="OTHER=keep\n"
    assert not (home/"skills"/"aleph-resources").exists()
    assert (home/"skills"/"books"/"SKILL.md").read_text()=="keep"
    assert (root/"skills"/"aleph-resources"/"SKILL.md").read_text()=="managed"
    assert json.loads((home/"config.yaml").read_text())=={"mcp_servers":{"other":{"command":"example"}}, "model":"example"}
    dest=root/"profiles"/"guide"
    dest.mkdir()
    (dest/"config.yaml").write_text("{}")
    assert json.loads((root/"config.yaml").read_text())==original
    return SimpleNamespace(returncode=0)
subprocess.run=run
sys.argv=["clone","guide","test"]
`, 1)
	p := exec.Command(py, "-I", "-B", "-")
	p.Dir, p.Stdin = t.TempDir(), strings.NewReader(src)
	if err := p.Run(); err != nil {
		t.Fatalf("克隆过滤失败：%v", err)
	}
}
