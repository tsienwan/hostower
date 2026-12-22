package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/auth"
	"github.com/tsienwan/hostower/internal/hostbill"
	"github.com/tsienwan/hostower/internal/metrics"
	"github.com/tsienwan/hostower/internal/notify"
)

func TestHostBilling(t *testing.T) {
	s := appSetup(t)
	s.Sampler = metrics.NewSampler(s.Kernel, time.Second, s.DB)
	do := func(h http.HandlerFunc, host, body string) *httptest.ResponseRecorder {
		req := asOwner(httptest.NewRequest("PUT", "/x", strings.NewReader(body)))
		req.Header.Set("Content-Type", "application/json")
		req.SetPathValue("name", host)
		w := httptest.NewRecorder()
		h(w, req)
		return w
	}
	exp := time.Now().AddDate(0, 0, 2).Format("2006-01-02")
	body := `{"provider":"Example Cloud","expires":"` + exp + `","cycle":"year","price":"12","currency":"USD","url":"https://example.com/renew"}`
	if w := do(s.saveHostBilling, "nope", body); w.Code != 404 {
		t.Fatalf("没有的主机：%d", w.Code)
	}
	if w := do(s.saveHostBilling, "web-1", strings.Replace(body, "https:", "http:", 1)); w.Code != 400 {
		t.Fatalf("只许 https：%d", w.Code)
	}
	if w := do(s.saveHostBilling, "web-1", body); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	list := func() map[string]*hostbill.Info {
		w := do(s.hosts, "", "")
		var out struct {
			Hosts []struct {
				Name    string
				Billing *hostbill.Info
			}
		}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		m := map[string]*hostbill.Info{}
		for _, h := range out.Hosts {
			m[h.Name] = h.Billing
		}
		return m
	}
	if m := list(); m["web-1"] == nil || !m["web-1"].Soon || *m["web-1"].Days != 2 || m["web-2"] != nil {
		t.Fatalf("%+v", m)
	}
	// 别的角色看不到费用，也改不了。
	for _, h := range []http.HandlerFunc{s.hosts, s.saveHostBilling, s.renewHost} {
		req := httptest.NewRequest("PUT", "/x", strings.NewReader(body))
		req = req.WithContext(context.WithValue(req.Context(), ctxKey{}, &auth.Session{User: &auth.User{ID: "u2", Name: "ops", Role: "ops"}}))
		req.SetPathValue("name", "web-1")
		w := httptest.NewRecorder()
		h(w, req)
		if strings.Contains(w.Body.String(), "Example Cloud") || !(w.Code == 403 || strings.Contains(w.Body.String(), `"hosts"`)) {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
	}
	if w := do(s.renewHost, "web-1", `{"expires":"`+exp+`"}`); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	if w := do(s.renewHost, "web-1", `{"expires":"`+exp+`"}`); w.Code != 409 {
		t.Fatalf("点了两次只推一个周期：%d", w.Code)
	}
	if m := list(); m["web-1"].Soon {
		t.Fatalf("续费后不该再提示：%+v", m["web-1"])
	}
	// 删主机时一起清掉。
	s.forgetHost(context.Background(), "web-1")
	if m := list(); m["web-1"] != nil {
		t.Fatalf("%+v", m["web-1"])
	}
}

// 后台检查只提醒快到期、而且还在主机列表里的；还早的、没填到期日的、已经删掉的都不管。
func TestHostExpiryOnce(t *testing.T) {
	s := appSetup(t)
	hub, err := notify.New(s.DB, nil, s.Log, func() string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	s.Notify = hub
	ctx, now := context.Background(), time.Date(2026, 12, 23, 10, 0, 0, 0, time.Local)
	for host, i := range map[string]hostbill.Info{
		"web-1": {Expires: "2026-12-29", Cycle: "month"},
		"web-2": {Expires: "2027-01-10", Cycle: "month"},
		"gone":  {Expires: "2026-12-24", Cycle: "year"},
	} {
		if err := hostbill.Save(ctx, s.DB, host, i); err != nil {
			t.Fatal(err)
		}
	}
	s.hostExpiryOnce(ctx, now)
	var got string
	if err := s.DB.QueryRow(`SELECT group_concat(host || ' ' || level) FROM (SELECT host, level FROM host_expiry_alerts ORDER BY host, level)`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != "web-1 30,web-1 7" {
		t.Fatalf("只该提醒 web-1 的 7 天那一档：%s", got)
	}
}
