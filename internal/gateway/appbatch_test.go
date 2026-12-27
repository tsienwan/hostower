package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/tsienwan/hostower/internal/auth"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

func TestAppAutoApprove(t *testing.T) {
	s := appSetup(t)
	installOld(t, s, "web-1")
	if n, err := s.autoUpdateCheck(context.Background()); err != nil || n != 1 {
		t.Fatalf("生成应用更新请求失败 %d %v", n, err)
	}
	var item kernel.AppApproval
	for _, req := range s.Kernel.List(10) {
		if req.Actor.ID == kernel.AppUpdateActorID && req.State == kernel.StatePending {
			item = kernel.AppApproval{ID: req.ID, Digest: req.Digest}
		}
	}
	dev := false
	send := func(role string, body any, status int) {
		t.Helper()
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("POST", "/api/v1/apps/auto/approve", bytes.NewReader(b))
		sess := &auth.Session{Dev: dev, User: &auth.User{ID: "u1", Name: "owner", Role: role}}
		w := httptest.NewRecorder()
		s.appAutoApprove(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, sess)))
		if w.Code != status {
			t.Fatalf("应返回 %d，实际 %d %s", status, w.Code, w.Body)
		}
	}
	body := map[string]any{"items": []kernel.AppApproval{item}}
	send("ops", body, 403)
	send("owner", map[string]any{"items": []kernel.AppApproval{item}, "reauth": true}, 400)
	send("owner", map[string]any{"items": []kernel.AppApproval{{ID: item.ID, Digest: ""}}}, 409)
	send("owner", body, 200)
	waitState(t, s, item.ID, kernel.StateDone)
	send("owner", body, 409)

	var items []kernel.AppApproval
	for _, host := range []string{"web-1", "web-2"} {
		req, err := s.Kernel.SubmitCommand(context.Background(), appAutoActor, kernel.CommandSpec{
			Hosts: []string{host}, Commands: map[string]string{host: "hostname"}, Declared: risk.L2,
			Snippet: "app-auto:redis@1.0.0", AppUpdates: []kernel.AppUpdateTarget{{Host: host, App: "redis", Instance: "cache", Version: "1.0.0", HostScope: s.Kernel.AppHostScope(host)}},
		})
		if err != nil {
			t.Fatal(err)
		}
		items = append(items, kernel.AppApproval{ID: req.ID, Digest: req.Digest})
	}
	body = map[string]any{"items": items, "typed": "2"}
	send("owner", body, 428)
	dev = true
	send("owner", body, 200)
	for _, it := range items {
		req := waitState(t, s, it.ID, kernel.StateDone)
		if len(req.Approvals) != 1 || !req.Approvals[0].DevBypass || req.Approvals[0].Reauth {
			t.Fatal("开发模式应逐项留痕")
		}
	}
}
