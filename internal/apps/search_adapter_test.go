package apps

import (
	"crypto/sha256"
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func testGrants(n int) string {
	entries := make([]string, n)
	for i := range entries {
		name := fmt.Sprintf("bot-%d", i)
		entries[i] = fmt.Sprintf("%s:%x", name, sha256.Sum256([]byte(name)))
	}
	return strings.Join(entries, ",")
}

func TestAdapterGrantSet(t *testing.T) {
	a, _ := catalog(t).Get(SearchAdapter)
	for _, n := range []int{0, 1, 2, 32} {
		raw := testGrants(n)
		v, err := a.Values(map[string]string{"grants": raw})
		g, e := SearchGrants(raw)
		if err != nil || e != nil || len(g) != n || v["grants"] != raw {
			t.Fatalf("授权数 %d: %v / %v", n, err, e)
		}
	}
	a1 := testGrants(1)
	_, d, _ := strings.Cut(a1, ":")
	for _, raw := range []string{testGrants(33), a1 + ",", a1 + ",copy:" + d, a1 + ",copy:" + d[:16] + strings.Repeat("0", 48), strings.Replace(testGrants(2), "bot-1", "bot-0", 1), "bad/name:" + d, "bot:plain", a1 + "\nfoo:bar"} {
		if _, err := a.Values(map[string]string{"grants": raw}); err == nil {
			t.Error("无效、歧义或超额授权未被拒绝")
		}
	}
	for _, raw := range []string{"http://example.com", "https://example.com/path", "https://example.com:88888", "https://u@example.com", "https://127.0.0.1"} {
		if _, err := a.Values(map[string]string{"public_url": raw}); err == nil {
			t.Errorf("无效的跨机地址 %s", raw)
		}
	}
}

func TestOnlyRevokesSearch(t *testing.T) {
	old := map[string]string{"grants": testGrants(2), "prowlarr": "idx"}
	revoke := map[string]string{"grants": testGrants(1), "prowlarr": "idx"}
	if !OnlyRevokesSearch(old, revoke, false) || OnlyRevokesSearch(old, revoke, true) || OnlyRevokesSearch(revoke, old, false) {
		t.Fatal("停机时只能缩减授权，不能替换凭据或增加授权")
	}
	for _, change := range []map[string]string{
		{"grants": "", "prowlarr": "new"},
		{"grants": "", "prowlarr": "idx", "public_url": "https://example.com"},
		{"grants": strings.Replace(testGrants(1), "bot-0", "bot-2", 1), "prowlarr": "idx"},
		{"grants": "wrong", "prowlarr": "idx"},
	} {
		if OnlyRevokesSearch(old, change, false) {
			t.Error("撤权时不能改动其他设置或授权归属")
		}
	}
}

func TestAdapterPlan(t *testing.T) {
	a, _ := catalog(t).Get(SearchAdapter)
	v, err := a.Values(map[string]string{"prowlarr": "idx", "public_url": "https://example.com", "grants": testGrants(2)})
	if err != nil {
		t.Fatal(err)
	}
	s := map[string]string{"key": "index-ref"}
	if _, err := a.PlanInstall("idx", v, s, ""); err == nil {
		t.Fatal("没有拒绝同名索引")
	}
	if _, err := a.PlanInstall("lookup", v, nil, ""); err == nil {
		t.Fatal("缺少索引密钥")
	}
	p, err := a.PlanInstall("lookup", v, s, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Secrets) != 1 || p.Secrets["ALEPH_SEARCH_KEY"] != "index-ref" || strings.Contains(p.Command, "index-ref") || strings.Contains(p.Compose, "example.com") {
		t.Fatal("安装命令泄露密钥引用或误用了公开地址")
	}
	type svc struct {
		Environment map[string]string
		Network     string `yaml:"network_mode"`
		Ports       []string
		Command     []string
		Name        string `yaml:"container_name"`
	}
	var doc struct{ Services map[string]svc }
	if err := yaml.Unmarshal([]byte(p.Compose), &doc); err != nil {
		t.Fatal(err)
	}
	r, q := doc.Services["relay"], doc.Services["search"]
	if len(doc.Services) != 2 || r.Name != "lookup-relay" || q.Name != "lookup-search" || len(r.Ports) != 1 || r.Ports[0] != "127.0.0.1:8661:8660" || len(q.Ports) != 0 || q.Network != "service:relay" || strings.Join(q.Command, " ") != "-search-only -addr 127.0.0.1:8661" {
		t.Fatal("服务、容器名称或监听范围错误")
	}
	if r.Environment["ALEPH_SEARCH_KEY"] != "" || q.Environment["ALEPH_SEARCH_KEY"] == "" || q.Environment["ALEPH_SEARCH_URL"] != "http://idx:9696" || r.Environment["SEARCH_GRANTS_FILE"] != "/run/search-access/grants" || q.Environment["SEARCH_GRANTS_FILE"] != "" || strings.Contains(p.Compose, v["grants"]) {
		t.Fatal("服务权限分配有误")
	}
	rec := Record{Type: TypeCompose, Instance: "lookup", App: SearchAdapter, Version: a.Version, Params: v, Envs: []string{"ALEPH_SEARCH_KEY"}}
	for _, key := range []string{"prowlarr", "public_url"} {
		if _, err := a.PlanConfigure(rec, map[string]string{key: map[string]string{"prowlarr": "idx2", "public_url": "https://other.example.com"}[key], "grants": ""}, s); err == nil {
			t.Error("不应在撤销的同一步切换来源或地址")
		}
	}
	change, err := a.PlanConfigure(rec, map[string]string{"grants": testGrants(1)}, nil)
	if err != nil || !strings.Contains(change.Command, searchUnchanged(rec)) || !strings.Contains(change.Command, "mv -f grants.next access/grants") || strings.Contains(change.Command, "bot-1:") || strings.Contains(change.Command, "--force-recreate") || strings.Contains(change.Command, "docker inspect") {
		t.Fatalf("撤销应只更新授权文件，不依赖索引在线或重启容器 %v", err)
	}
	update, err := a.PlanUpdate(rec, a.Version)
	if err != nil || !strings.Contains(update.Command, " pull && ") || !strings.Contains(update.Command, v["grants"]) {
		t.Fatalf("更新后应保留授权 %v", err)
	}
	for _, plan := range []*Install{p, update} {
		cmd := plan.Command
		if !strings.Contains(cmd, searchLock) || !strings.Contains(cmd, "idx/default") || !strings.Contains(cmd, "--force-recreate --wait") || strings.Index(cmd, "mv -f app.json.next") < strings.Index(cmd, "--wait") || !strings.Contains(cmd, "docker network connect") {
			t.Error("缺少来源校验、就绪检查或网络恢复")
		}
		if sh, err := exec.LookPath("sh"); err == nil {
			c := exec.Command(sh, "-n")
			c.Stdin = strings.NewReader(cmd + "\n")
			if b, err := c.CombinedOutput(); err != nil {
				t.Fatalf("命令语法错误 %v %s", err, b)
			}
		}
	}
	rec.Params["grants"] = ""
	if _, err := a.PlanConfigure(rec, map[string]string{"prowlarr": "idx2"}, nil); err == nil {
		t.Fatal("不应将原密钥带到新索引")
	}
	if _, err := a.PlanConfigure(rec, map[string]string{"prowlarr": "idx2"}, s); err != nil {
		t.Fatal(err)
	}
	if _, err := (&AppRestore{Rec: rec}).Steps(); err == nil {
		t.Fatal("旧授权不能通过备份恢复")
	}
	if err := (&Migration{Rec: rec}).check(); err == nil {
		t.Fatal("不应跨主机自动复制授权")
	}
}
