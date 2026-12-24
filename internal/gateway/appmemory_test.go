package gateway

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/tsienwan/hostower/internal/auth"
)

// 名单和状态只有所有者看得到；刚装好的 Hindsight 是空的名单、正常的状态。
func TestMemoryView(t *testing.T) {
	s := appSetup(t)
	a, _ := s.apps.Get("hindsight")
	vals, err := a.Values(nil)
	if err != nil {
		t.Fatal(err)
	}
	in, err := a.PlanInstall("mem", vals, map[string]string{"llm_key": "x", "db_password": "x"}, "")
	if err != nil {
		t.Fatal(err)
	}
	runApproved(t, s, "web-1", in.Command)
	get := func(role, q string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/api/v1/apps/memory?"+q, nil)
		w := httptest.NewRecorder()
		s.appMemory(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, &auth.Session{User: &auth.User{ID: "u1", Name: "owner", Role: role}})))
		return w
	}
	if w := get("ops", "host=web-1&instance=mem"); w.Code != 403 {
		t.Fatalf("不是所有者应该 403：%d", w.Code)
	}
	var v memoryView
	if w := get("owner", "host=web-1&instance=mem"); w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil || v.State != "ok" || len(v.People) != 0 || v.At == nil || v.KeysOff {
		t.Fatalf("刚装好的状态不对：%d %s", w.Code, w.Body)
	}
	for _, q := range []string{"host=web-1&instance=nope", "host=nope&instance=mem", "host=web-1&instance=../x"} {
		if w := get("owner", q); w.Code < 400 {
			t.Errorf("%s：应报错，得到 %d", q, w.Code)
		}
	}
}
