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
	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/secrets"
)

// 接入新主机：只有所有者能用；生成专用账号的凭据、把主机加进清单、提交一个等批准的 L2 请求；
// 一次性凭据不进响应、审计和凭据存储；已有的别的主机不能这样“接入”覆盖。
func TestOnboardAPI(t *testing.T) {
	s, _ := chatSetup(t)
	master := make([]byte, 32)
	rand.Read(master)
	store := secrets.New(s.DB, master)
	s.SSHCert = executor.NewSSH(store, s.DB)
	var managed []inventory.Host
	base := s.Kernel.Inventory()
	s.SaveHost = func(h inventory.Host, create bool) error {
		managed = append(managed, h)
		s.Kernel.SetInventory(base.WithManaged(managed))
		return nil
	}
	const pw = "one-time-root-password-91c2"
	post := func(role, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/v1/hosts/onboard", strings.NewReader(body))
		sess := &auth.Session{User: &auth.User{ID: "u1", Name: "owner", Role: role}, CreatedAt: time.Now()}
		r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, sess))
		w := httptest.NewRecorder()
		s.onboardHost(w, r)
		return w
	}
	body := `{"name":"new-1","addr":"192.0.2.50","executor":"sim","password":"` + pw + `"}`
	if w := post("ops", body); w.Code != 403 {
		t.Fatalf("不是所有者应该 403：%d", w.Code)
	}
	if w := post("owner", `{"name":"new-1","addr":"192.0.2.50","executor":"sim"}`); w.Code != 400 {
		t.Fatalf("没填密码也没填私钥应该 400：%d", w.Code)
	}
	existing := base.Hosts()[0].Name
	if w := post("owner", `{"name":"`+existing+`","addr":"192.0.2.51","executor":"sim","password":"x"}`); w.Code != 400 {
		t.Fatalf("已有的主机不能这样接入：%d %s", w.Code, w.Body)
	}
	w := post("owner", body)
	if w.Code != 200 {
		t.Fatalf("接入失败：%d %s", w.Code, w.Body)
	}
	if strings.Contains(w.Body.String(), pw) {
		t.Fatal("响应里出现了一次性凭据")
	}
	var out struct {
		Requests []struct{ Level, State, OneTime string } `json:"requests"`
	}
	json.Unmarshal(w.Body.Bytes(), &out)
	if len(out.Requests) != 1 || out.Requests[0].Level != "L2" || out.Requests[0].State != "pending" || out.Requests[0].OneTime != "password" {
		t.Fatalf("应该提交一个等批准的 L2 接入请求：%s", w.Body)
	}
	h, ok := s.Kernel.Inventory().Host("new-1")
	if !ok || h.Credential != "ref:ssh/new-1" {
		t.Fatalf("主机没有按新凭据加进清单：%+v", h)
	}
	raw, err := store.Get("ssh/new-1")
	var cred executor.SSHCredential
	if err != nil || json.Unmarshal(raw, &cred) != nil || cred.User != "hostower" || !strings.Contains(cred.PrivateKey, "PRIVATE KEY") {
		t.Fatalf("专用账号的凭据不对：%v", err)
	}
	// 上次没接完的主机可以重新接入，用的还是同一把密钥。
	if w := post("owner", body); w.Code != 200 {
		t.Fatalf("重新接入失败：%d %s", w.Code, w.Body)
	}
	var dump string
	rows, _ := s.DB.Query("SELECT body FROM audit UNION ALL SELECT body FROM requests")
	for rows.Next() {
		var b string
		rows.Scan(&b)
		dump += b
	}
	rows.Close()
	if strings.Contains(dump, pw) {
		t.Fatal("审计或请求记录里出现了一次性凭据")
	}
}
