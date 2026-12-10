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
	"github.com/tsienwan/hostower/internal/secrets"
)

// 短期证书的接口：只有所有者能改；开启会生成 CA、提交一个 L2 请求并打开开关；
// 没用证书连上时不能移除原来的密钥；预览不留下任何东西；每次改动都写审计。
func TestSSHCertAPI(t *testing.T) {
	s, _ := chatSetup(t)
	master := make([]byte, 32)
	rand.Read(master)
	s.SSHCert = executor.NewSSH(secrets.New(s.DB, master), s.DB)
	host := s.Kernel.Inventory().Hosts()[0].Name
	owner := &auth.Session{User: &auth.User{ID: "u1", Name: "owner", Role: "owner"}, CreatedAt: time.Now()}
	post := func(sess *auth.Session, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/v1/hosts/"+host+"/sshcert", strings.NewReader(body))
		r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, sess))
		r.SetPathValue("name", host)
		w := httptest.NewRecorder()
		s.hostSSHCertAction(w, r)
		return w
	}
	status := func() sshCertStatus {
		r := httptest.NewRequest("GET", "/api/v1/hosts/"+host+"/sshcert", nil)
		r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, owner))
		r.SetPathValue("name", host)
		w := httptest.NewRecorder()
		s.hostSSHCert(w, r)
		var st sshCertStatus
		if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil || w.Code != 200 {
			t.Fatalf("读状态失败：%d %s", w.Code, w.Body)
		}
		return st
	}
	count := func(typ string) (n int) {
		s.DB.QueryRow("SELECT COUNT(*) FROM audit WHERE json_extract(body, '$.type') = ?", typ).Scan(&n)
		return
	}

	if st := status(); !st.Supported || st.State != "" || st.Fingerprint != "" || st.Minutes != 5 {
		t.Fatalf("初始状态不对：%+v", st)
	}
	if w := post(&auth.Session{User: &auth.User{ID: "u2", Name: "op", Role: "ops"}, CreatedAt: time.Now()}, `{"action":"enable"}`); w.Code != 403 {
		t.Fatalf("不是所有者应该 403：%d", w.Code)
	}
	// 预览：只给出命令和等级，不生成 CA、不改开关、不提交请求。
	w := post(owner, `{"action":"enable","preview":true}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"level":"L2"`) || !strings.Contains(w.Body.String(), "TrustedUserCAKeys") {
		t.Fatalf("预览不对：%d %s", w.Code, w.Body)
	}
	if st := status(); st.State != "" || st.Fingerprint != "" || count("sshcert.ca") != 0 {
		t.Fatalf("预览不应当留下东西：%+v", st)
	}
	if w := post(owner, `{"action":"dropkey"}`); w.Code != 400 {
		t.Fatalf("没开证书时不能移除密钥：%d %s", w.Code, w.Body)
	}
	if w := post(owner, `{"action":"disable"}`); w.Code != 400 {
		t.Fatalf("没开时不能停用：%d", w.Code)
	}
	// 开启：生成 CA，提交一个等批准的 L2 请求，打开开关。
	w = post(owner, `{"action":"enable"}`)
	var out struct {
		Requests []struct {
			State string `json:"state"`
			Level string `json:"level"`
		} `json:"requests"`
	}
	json.Unmarshal(w.Body.Bytes(), &out)
	if w.Code != 200 || len(out.Requests) != 1 || out.Requests[0].Level != "L2" || out.Requests[0].State != "pending" {
		t.Fatalf("开启应当提交一个等批准的 L2 请求：%d %s", w.Code, w.Body)
	}
	st := status()
	if st.State != executor.CertOn || st.By != "owner" || !strings.HasPrefix(st.Fingerprint, "SHA256:") {
		t.Fatalf("开启后的状态不对：%+v", st)
	}
	if count("sshcert.ca") != 1 || count("sshcert.enabled") != 1 {
		t.Fatalf("开启应当写两条审计：%d %d", count("sshcert.ca"), count("sshcert.enabled"))
	}
	// 再开一次不会换 CA。
	post(owner, `{"action":"enable"}`)
	if st2 := status(); st2.Fingerprint != st.Fingerprint || count("sshcert.ca") != 1 {
		t.Fatal("签发密钥不应当重新生成")
	}
	// 签发密钥不出现在凭据列表里，也不能从凭据接口删掉。
	r := httptest.NewRequest("DELETE", "/api/v1/secrets?name=sshca/user", nil)
	r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, owner))
	dw := httptest.NewRecorder()
	s.Secrets = secrets.New(s.DB, master)
	s.deleteSecret(dw, r)
	if dw.Code != 400 {
		t.Fatalf("签发密钥不应当能删：%d", dw.Code)
	}
	// 模拟主机开了就算用证书连上：这时才能移除原来的密钥。
	if w := post(owner, `{"action":"dropkey"}`); w.Code != 200 || !strings.Contains(w.Body.String(), `"level":"L2"`) {
		t.Fatalf("移除密钥应当提交 L2 请求：%d %s", w.Code, w.Body)
	}
	if w := post(owner, `{"action":"restorekey"}`); w.Code != 200 {
		t.Fatalf("加回密钥失败：%d %s", w.Code, w.Body)
	}
	if w := post(owner, `{"action":"bogus"}`); w.Code != 400 {
		t.Fatalf("不认识的操作应该 400：%d", w.Code)
	}
	if w := post(owner, `{"action":"disable"}`); w.Code != 200 || count("sshcert.disabled") != 1 {
		t.Fatalf("停用失败：%d %s", w.Code, w.Body)
	}
	if st := status(); st.State != "" {
		t.Fatalf("模拟主机停用后应当直接关掉：%+v", st)
	}
}
