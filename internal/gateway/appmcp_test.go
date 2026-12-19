package gateway

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/auth"
	"github.com/tsienwan/hostower/internal/executor"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/kernel/risk"
	"github.com/tsienwan/hostower/internal/secrets"
)

// 一键接入 MCP：只有所有者能用；签发的令牌存成凭据、不进响应和命令；请求照常等人批准，标准输入只有引用；
// 重新接入先吊销旧令牌；断开立刻吊销、删掉存着的令牌；在设置页吊销也会删掉它。
func TestAppMCP(t *testing.T) {
	s := appSetup(t)
	master := make([]byte, 32)
	rand.Read(master)
	s.Secrets = secrets.New(s.DB, master)
	// 内核执行时要从凭据存储取令牌：换一个接上凭据存储的内核（清单和执行器照旧）。
	k, err := kernel.New(kernel.Config{DataDir: t.TempDir(), Secret: s.Secrets.Get}, s.DB, risk.New(), audit.Open(s.DB, nil), executor.Registry{"sim": executor.NewSim()}, s.Kernel.Inventory())
	if err != nil {
		t.Fatal(err)
	}
	s.Kernel = k
	ctx := context.Background()
	if _, err := s.DB.Exec("INSERT INTO users (id, name, role, created_at) VALUES ('u1', 'owner', 'owner', '2026-01-01T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}

	// 装一个 Hermes Agent（脚本版）。
	a, _ := s.apps.Get("hermes-agent")
	vals, _ := a.Values(nil)
	in, err := a.PlanInstall("hermes-agent", vals, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	runApproved(t, s, "web-1", in.Command)

	post := func(role, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/v1/apps/mcp", strings.NewReader(body))
		sess := &auth.Session{User: &auth.User{ID: "u1", Name: "owner", Role: role}, CreatedAt: time.Now(), Dev: true}
		r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, sess))
		w := httptest.NewRecorder()
		s.appMCP(w, r)
		return w
	}
	const body = `{"host":"web-1","instance":"hermes-agent","days":30}`
	if w := post("ops", body); w.Code != 403 {
		t.Fatalf("不是所有者应该 403：%d", w.Code)
	}
	if w := post("owner", `{"host":"web-1","instance":"hermes-agent","preview":true}`); w.Code != 200 || !strings.Contains(w.Body.String(), "mcp_servers.hostower.url") {
		t.Fatalf("预览不对：%d %s", w.Code, w.Body)
	}
	if list, _ := s.Auth.MCPTokens(); len(list) != 0 {
		t.Fatal("预览不该签发令牌")
	}

	connect := func() (*auth.MCPToken, *kernel.Request) {
		t.Helper()
		w := post("owner", body)
		if w.Code != 200 {
			t.Fatalf("接入失败：%d %s", w.Code, w.Body)
		}
		if strings.Contains(w.Body.String(), auth.MCPTokenPrefix) {
			t.Fatal("响应里出现了令牌本体")
		}
		var out struct {
			Requests []*kernel.Request `json:"requests"`
			Token    *auth.MCPToken    `json:"token"`
		}
		json.Unmarshal(w.Body.Bytes(), &out)
		if len(out.Requests) != 1 || out.Token == nil || out.Token.Name != "web-1.hermes-agent" {
			t.Fatalf("应该签发一个令牌、提交一个请求：%s", w.Body)
		}
		return out.Token, out.Requests[0]
	}
	tok, req := connect()
	stored, err := s.Secrets.Get(mcpSecretName(tok.ID))
	if err != nil || !strings.HasPrefix(string(stored), auth.MCPTokenPrefix) {
		t.Fatalf("令牌没有存成凭据：%v", err)
	}
	if found, _ := s.Auth.LookupMCPToken(string(stored)); found == nil || found.ID != tok.ID {
		t.Fatal("存的不是签发的那个令牌")
	}
	if req.State != kernel.StatePending || req.Input == nil || req.Input.Env[0].Ref != mcpSecretName(tok.ID) || strings.Contains(req.Targets[0].Command, string(stored)) {
		t.Fatalf("请求应该等人批准，令牌只以引用出现：%+v", req)
	}
	if _, err := s.Kernel.Approve(ctx, req.ID, testOwner, kernel.Proof{Digest: req.Digest, Reauthed: true, Typed: req.Confirm}); err != nil {
		t.Fatal(err)
	}
	waitState(t, s, req.ID, kernel.StateDone)

	// 重新接入：旧令牌吊销、旧凭据删掉。
	tok2, _ := connect()
	if tok2.ID == tok.ID {
		t.Fatal("重新接入应该换一个令牌")
	}
	if found, _ := s.Auth.LookupMCPToken(string(stored)); found != nil {
		t.Fatal("旧令牌还能用")
	}
	if _, err := s.Secrets.Get(mcpSecretName(tok.ID)); err == nil {
		t.Fatal("旧令牌的凭据没删")
	}

	// 断开：立刻吊销，删配置的请求照常等人批准。
	w := post("owner", `{"host":"web-1","instance":"hermes-agent","disconnect":true}`)
	if w.Code != 200 {
		t.Fatalf("断开失败：%d %s", w.Code, w.Body)
	}
	if list, _ := s.Auth.MCPTokens(); len(list) != 0 {
		t.Fatal("断开后令牌应该已经吊销")
	}
	if _, err := s.Secrets.Get(mcpSecretName(tok2.ID)); err == nil {
		t.Fatal("断开后存着的令牌应该删掉")
	}

	// 别的应用不能接入；mcp/ 开头的名字不能当主机凭据。
	if w := post("owner", `{"host":"web-1","instance":"nope","days":30}`); w.Code != 400 {
		t.Fatalf("没有的实例应该 400：%d", w.Code)
	}
	if _, err := secrets.RefName("ref:mcp/x"); err == nil {
		t.Fatal("mcp/ 应该是保留的凭据名")
	}
}
