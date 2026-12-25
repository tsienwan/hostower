package gateway

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/auth"
	"github.com/tsienwan/hostower/internal/executor"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/kernel/risk"
	"github.com/tsienwan/hostower/internal/secrets"
)

// memorySetup 是装好应用的模拟主机：web-1 上有 Hindsight（实例名 mem）和两个 Hermes，web-2 上有一个 Hermes。
func memorySetup(t *testing.T, mem string) *Server {
	t.Helper()
	s := appSetup(t)
	master := make([]byte, 32)
	rand.Read(master)
	s.Secrets = secrets.New(s.DB, master)
	k, err := kernel.New(kernel.Config{DataDir: t.TempDir(), Secret: s.Secrets.Get}, s.DB, risk.New(), audit.Open(s.DB, nil), executor.Registry{"sim": executor.NewSim()}, s.Kernel.Inventory())
	if err != nil {
		t.Fatal(err)
	}
	s.Kernel = k
	installAs(t, s, "web-1", "hindsight", mem)
	installAs(t, s, "web-1", "hermes-docker", "hermes-a")
	installAs(t, s, "web-1", "hermes-docker", "hermes-b")
	installAs(t, s, "web-2", "hermes-docker", "hermes-c")
	return s
}

func installAs(t *testing.T, s *Server, host, app, inst string) {
	t.Helper()
	a, ok := s.apps.Get(app)
	if !ok {
		t.Fatal("目录里没有 " + app)
	}
	vals, err := a.Values(nil)
	if err != nil {
		t.Fatal(err)
	}
	sec := map[string]string{}
	for _, p := range a.Params {
		if p.Type == "secret" && !p.Optional {
			sec[p.Name] = "test-ref"
		}
	}
	in, err := a.PlanInstall(inst, vals, sec, "")
	if err != nil {
		t.Fatal(err)
	}
	runApproved(t, s, host, in.Command)
}

func memorySession(role string, fresh bool) *auth.Session {
	at := time.Now()
	if !fresh {
		at = at.Add(-24 * time.Hour)
	}
	return &auth.Session{User: &auth.User{ID: "u1", Name: "owner", Role: role}, CreatedAt: at, Dev: fresh}
}

func memoryPost(s *Server, sess *auth.Session, body map[string]any) *httptest.ResponseRecorder {
	b, _ := json.Marshal(body)
	r := httptest.NewRequest("POST", "/api/v1/apps/memory", bytes.NewReader(b))
	w := httptest.NewRecorder()
	s.appMemorySet(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, sess)))
	return w
}

func memoryGet(t *testing.T, s *Server, inst, more string) *memoryView {
	t.Helper()
	r := httptest.NewRequest("GET", "/api/v1/apps/memory?host=web-1&instance="+inst+more, nil)
	w := httptest.NewRecorder()
	s.appMemory(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, memorySession("owner", true))))
	var v memoryView
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil {
		t.Fatalf("读不到记忆的状态：%d %s", w.Code, w.Body)
	}
	if strings.Contains(w.Body.String(), "memory/") {
		t.Fatalf("响应里不该有密钥的引用名：%s", w.Body)
	}
	return &v
}

// memoryDo 提交一次改动、批准，等它到 want 这个状态。
func memoryDo(t *testing.T, s *Server, body map[string]any, want kernel.State) *kernel.Request {
	t.Helper()
	w := memoryPost(s, memorySession("owner", true), body)
	var out struct{ Request *kernel.Request }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || out.Request == nil {
		t.Fatalf("%v：%d %s", body, w.Code, w.Body)
	}
	for _, ref := range memoryKeys(t, s) {
		if key, err := s.Secrets.Get(ref); err != nil || strings.Contains(w.Body.String(), string(key)) {
			t.Fatal("响应里不该有密钥", err)
		}
	}
	if out.Request.State == kernel.StatePending {
		if _, err := s.Kernel.Approve(context.Background(), out.Request.ID, testOwner, kernel.Proof{Digest: out.Request.Digest, Reauthed: true, Typed: out.Request.Confirm}); err != nil {
			t.Fatal(err)
		}
	}
	return waitState(t, s, out.Request.ID, want)
}

func memoryKeys(t *testing.T, s *Server) []string {
	t.Helper()
	list, err := s.Secrets.List()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, m := range list {
		if strings.HasPrefix(m.Name, apps.MemorySecretPrefix) {
			out = append(out, m.Name)
		}
	}
	return out
}

func mbody(op string, kv ...any) map[string]any {
	b := map[string]any{"host": "web-1", "instance": "mem", "op": op}
	for i := 0; i+1 < len(kv); i += 2 {
		b[kv[i].(string)] = kv[i+1]
	}
	return b
}

func hermesAt(host, inst string) map[string]string {
	return map[string]string{"host": host, "instance": inst}
}

// 只有所有者能看、能改；会动到密钥、清空记忆和接 Hermes 的还要当场验证身份，预览不用。
func TestMemoryWhoMay(t *testing.T) {
	s := memorySetup(t, "mem")
	r := httptest.NewRequest("GET", "/api/v1/apps/memory?host=web-1&instance=mem", nil)
	w := httptest.NewRecorder()
	s.appMemory(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, memorySession("ops", true))))
	if w.Code != 403 {
		t.Fatalf("不是所有者应该 403：%d", w.Code)
	}
	for _, q := range []string{"host=web-1&instance=nope", "host=nope&instance=mem", "host=web-1&instance=../x", "host=web-1&instance=hermes-a"} {
		w := httptest.NewRecorder()
		if s.appMemory(w, asOwner(httptest.NewRequest("GET", "/api/v1/apps/memory?"+q, nil))); w.Code < 400 {
			t.Errorf("%s：应报错，得到 %d", q, w.Code)
		}
	}
	if w := memoryPost(s, memorySession("ops", true), mbody("add", "name", "甲")); w.Code != 403 {
		t.Fatalf("不是所有者应该 403：%d", w.Code)
	}
	if w := memoryPost(s, memorySession("owner", false), mbody("add", "name", "甲")); w.Code != 403 {
		t.Fatalf("没有当场验证应该 403：%d %s", w.Code, w.Body)
	}
	if w := memoryPost(s, memorySession("owner", false), mbody("add", "name", "甲", "preview", true)); w.Code != 200 || !strings.Contains(w.Body.String(), "keys.new") {
		t.Fatalf("预览不用验证：%d %s", w.Code, w.Body)
	}
	if len(memoryKeys(t, s)) != 0 {
		t.Fatal("预览不该生成密钥")
	}
	for op, verify := range memoryOps {
		if want := !slices.Contains([]string{"retry", "disconnect", "size", "forget"}, op); verify != want {
			t.Errorf("%s：要不要验证身份不对", op)
		}
	}
	if w := memoryPost(s, memorySession("owner", true), mbody("nope")); w.Code != 400 {
		t.Fatalf("未知操作应该 400：%d", w.Code)
	}
}

// 几种异常状态：读得出来、说得清，名单读不出来时什么都不让改。
func TestMemoryStates(t *testing.T) {
	for inst, want := range map[string]string{"mem-starting": "starting", "mem-bad": "unhealthy", "mem-nodata": "ok", "mem-unreadable": "unreadable", "mem-mismatch": "ok"} {
		s := memorySetup(t, inst)
		body := map[string]any{"host": "web-1", "instance": inst, "op": "add", "name": "甲"}
		if inst == "mem-unreadable" {
			if w := memoryPost(s, memorySession("owner", true), body); w.Code != 400 || !strings.Contains(w.Body.String(), "读不出来") {
				t.Errorf("名单读不出来时应该拒绝：%d %s", w.Code, w.Body)
			}
		} else {
			memoryDo(t, s, body, kernel.StateDone)
		}
		v := memoryGet(t, s, inst, "")
		if v.State != want || v.KeysOff != (inst == "mem-mismatch") {
			t.Errorf("%s：%+v", inst, v)
		}
		if inst == "mem-nodata" && (v.At != nil || v.People[0].Count != nil) {
			t.Errorf("读不到数字时不该给出数字：%+v", v)
		}
		if inst == "mem-mismatch" {
			body["op"] = "repair"
			memoryDo(t, s, body, kernel.StateDone)
			if memoryGet(t, s, inst, "").KeysOff {
				t.Error("修好以后密钥应对得上")
			}
		}
	}
	s := memorySetup(t, "mem")
	runApproved(t, s, "web-1", "cd ~/.hostower/apps/mem && docker compose -p mem stop")
	if v := memoryGet(t, s, "mem", ""); v.State != "stopped" {
		t.Errorf("应是没在运行：%+v", v)
	}
	if w := memoryPost(s, memorySession("owner", true), mbody("add", "name", "甲")); w.Code != 400 || !strings.Contains(w.Body.String(), "没在运行") {
		t.Errorf("没在运行时应该拒绝：%d %s", w.Code, w.Body)
	}
}

// 只管人的几样：重名、名字对不上、移除、加回来、清空。
func TestMemoryPeople(t *testing.T) {
	s := memorySetup(t, "mem")
	for _, n := range []string{"甲", "乙"} {
		memoryDo(t, s, mbody("add", "name", n), kernel.StateDone)
	}
	owner := memorySession("owner", true)
	if w := memoryPost(s, owner, mbody("add", "name", " 乙")); w.Code != 400 || !strings.Contains(w.Body.String(), "已经有了") {
		t.Fatalf("重名应该拒绝：%d %s", w.Code, w.Body)
	}
	a := memoryGet(t, s, "mem", "").People[0].ID
	memoryDo(t, s, mbody("remove", "person", a), kernel.StateDone)
	if v := memoryGet(t, s, "mem", ""); !v.People[0].Gone || len(v.People) != 2 {
		t.Fatalf("移除以后还留在名单里：%+v", v.People)
	}
	if w := memoryPost(s, owner, mbody("rotate", "person", a)); w.Code != 400 {
		t.Fatalf("移除了的人不能换密钥：%d", w.Code)
	}
	memoryDo(t, s, mbody("readd", "person", a), kernel.StateDone)
	if w := memoryPost(s, owner, mbody("clear", "person", a, "name", "乙")); w.Code != 400 || !strings.Contains(w.Body.String(), "名字不对") {
		t.Fatalf("名字不对不能清空：%d", w.Code)
	}
	memoryDo(t, s, mbody("remove", "person", a), kernel.StateDone)
	if req := memoryDo(t, s, mbody("clear", "person", a, "name", "甲"), kernel.StateDone); req.Level != risk.L2 || req.Confirm == "" {
		t.Fatalf("清空应是 L2：%+v", req)
	}
	if v := memoryGet(t, s, "mem", ""); len(v.People) != 1 || v.People[0].Name != "乙" {
		t.Fatalf("移除了的人清空以后应从名单里去掉：%+v", v.People)
	}
}

// 审计暂时不可写时，清理流程不能先删掉密钥。
func TestMemoryCleanupNeedsAudit(t *testing.T) {
	s := memorySetup(t, "mem")
	memoryDo(t, s, mbody("add", "name", "甲"), kernel.StateDone)
	ref := memoryKeys(t, s)[0]
	if _, err := s.DB.Exec("CREATE TRIGGER no_audit BEFORE INSERT ON audit BEGIN SELECT RAISE(ABORT, 'test'); END"); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "/api/v1/apps/memory", nil)
	s.dropMemoryKey(r, ref, "web-1", "mem", "unused")
	if !slices.Contains(memoryKeys(t, s), ref) {
		t.Fatal("写审计失败时不应删除密钥")
	}
}

// 两个 Hindsight 同时接同一台 Hermes 时，后来的要等第一份审批结束再查名单。
func TestMemoryPendingLink(t *testing.T) {
	s := memorySetup(t, "mem")
	installAs(t, s, "web-1", "hindsight", "mem-alt")
	memoryDo(t, s, mbody("add", "name", "甲"), kernel.StateDone)
	memoryDo(t, s, mbody("add", "instance", "mem-alt", "name", "乙"), kernel.StateDone)
	first := memoryGet(t, s, "mem", "").People[0].ID
	second := memoryGet(t, s, "mem-alt", "").People[0].ID
	link := hermesAt("web-1", "hermes-a")
	w := memoryPost(s, memorySession("owner", true), mbody("connect", "person", first, "link", link, "size", 600))
	var out struct{ Request *kernel.Request }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || out.Request == nil || out.Request.State != kernel.StatePending {
		t.Fatal("第一次接入应等批准")
	}
	b := mbody("connect", "instance", "mem-alt", "person", second, "link", link, "size", 600)
	if w := memoryPost(s, memorySession("owner", true), b); w.Code != 400 || !strings.Contains(w.Body.String(), "还没做完") {
		t.Fatalf("等待审批时不能重复接入同一个 Hermes，状态码 %d", w.Code)
	}
	if _, err := s.Kernel.Deny(context.Background(), out.Request.ID, testOwner, "测试"); err != nil {
		t.Fatal(err)
	}
	memoryDo(t, s, b, kernel.StateDone)
}
