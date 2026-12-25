package gateway

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/kernel"
)

func TestAlephCredentialsNotCloned(t *testing.T) {
	cmd, err := botCommand("create", &agentCard{Host: "web-1", Container: "hermes-docker", Profile: "writer", Kind: "hermes", Name: "助手"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if i, j := strings.Index(cmd, "flock -n"), strings.Index(cmd, "python3 -I -c"); i < 0 || j < i || strings.Contains(cmd, "hermes profile create") {
		t.Fatal("克隆应在锁内完成，且没有直接复制默认密钥的分支")
	}
	for _, key := range []string{"hostower_aleph", "aleph_resources", "HOSTOWER_ALEPH_TOKEN", "aleph_res_"} {
		if !strings.Contains(cmd, key) {
			t.Errorf("克隆未覆盖 %s", key)
		}
	}
}

func TestAlephResourcesApproval(t *testing.T) {
	s := memorySetup(t, "mem")
	installAs(t, s, "web-1", "aleph", "catalog")
	in := alephResourcesBody{Host: "web-1", Preview: true, AlephResources: apps.AlephResources{Op: "connect", Instance: "hermes-a", Local: "catalog", Mode: "search"}}
	in.Secret = in.secretPrefix() + "test"
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	key := "aleph_res_" + base64.RawURLEncoding.EncodeToString(b)
	if err := s.Secrets.Put("app/"+in.Secret, []byte(key)); err != nil {
		t.Fatal(err)
	}
	post := func(x alephResourcesBody, role string, fresh bool, want int) string {
		t.Helper()
		raw, _ := json.Marshal(x)
		r := httptest.NewRequest("POST", "/api/v1/apps/aleph-resources", bytes.NewReader(raw))
		w := httptest.NewRecorder()
		s.appAlephResources(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, memorySession(role, fresh))))
		got := w.Body.String()
		if strings.Contains(got, key) {
			t.Fatal("响应中含有密钥")
		}
		if w.Code != want {
			t.Fatalf("%s %s 应返回 %d，得到 %d：%.180s", role, x.Op, want, w.Code, got)
		}
		return got
	}
	post(in, "ops", true, 403)
	before := len(s.Kernel.List(0))
	if preview := post(in, "owner", false, 200); !strings.Contains(preview, "hostower_aleph") || len(s.Kernel.List(0)) != before {
		t.Fatal("预览没有生成命令或创建了请求")
	}
	if err := s.cardSave(agentCard{V: 1, Host: "web-1", Kind: "hermes", Container: in.Instance, Profile: "writer"}); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*alephResourcesBody){
		func(x *alephResourcesBody) { x.Instance = "hermes-b" },
		func(x *alephResourcesBody) { x.Profile = "writer" },
		func(x *alephResourcesBody) { x.Profile = "unknown" },
		func(x *alephResourcesBody) { x.Local = "mem" },
		func(x *alephResourcesBody) { x.Local = ""; x.Endpoint = "https://example.com/agent-resources" },
		func(x *alephResourcesBody) { x.Secret += "other" },
	} {
		x := in
		change(&x)
		post(x, "owner", true, 400)
	}
	x := in
	x.Profile = "writer"
	x.Op = "check"
	x.Mode, x.Secret, x.Local = "", "", ""
	post(x, "owner", true, 200)
	x.Instance = "hermes-b"
	post(x, "owner", true, 400)
	in.Preview = false
	post(in, "owner", false, 403)
	var out struct{ Requests []*kernel.Request }
	if err := json.Unmarshal([]byte(post(in, "owner", true, 200)), &out); err != nil || len(out.Requests) != 1 {
		t.Fatalf("未生成审批请求 %v", err)
	}
	q := out.Requests[0]
	if q.State != kernel.StatePending || q.Input == nil || q.Input.Ref != "app/"+in.Secret || q.Input.Kind != "secret" || !strings.HasPrefix(q.Snippet, alephResourcesSource) {
		t.Fatalf("请求不符合审批或密钥引用约束：%s", q.State)
	}
	post(in, "owner", true, 409)
}
