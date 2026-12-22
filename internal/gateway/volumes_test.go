package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

func TestContainerVolumes(t *testing.T) {
	s := appSetup(t)
	ctx := context.Background()
	list := func() []apps.Volume {
		w := httptest.NewRecorder()
		s.containerVolumes(w, asOwner(httptest.NewRequest("GET", "/x?host=web-1", nil)))
		var out struct{ Volumes []apps.Volume }
		if json.Unmarshal(w.Body.Bytes(), &out); w.Code != 200 {
			t.Fatalf("数据卷列表：%d %s", w.Code, w.Body)
		}
		return out.Volumes
	}
	before := list()
	if len(before) == 0 {
		t.Fatal("应有数据卷")
	}
	w := httptest.NewRecorder()
	s.containerVolumes(w, asOwner(httptest.NewRequest("GET", "/x?host=web-1&sizes=1", nil)))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"old-blog_db":412700000`) {
		t.Errorf("大小：%d %s", w.Code, w.Body)
	}

	rm := func(names ...string) *httptest.ResponseRecorder {
		b, _ := json.Marshal(map[string]any{"host": "web-1", "action": "volume-rm", "volumes": names})
		w := httptest.NewRecorder()
		s.containerAct(w, asOwner(httptest.NewRequest("POST", "/x", bytes.NewReader(b))))
		return w
	}
	if w = rm("stack_uploads"); w.Code != 400 || !strings.Contains(w.Body.String(), "正在被容器") {
		t.Errorf("在用的卷不能删：%d %s", w.Code, w.Body)
	}
	w = rm("old-blog_db", "gitea_data")
	var req kernel.Request
	if err := json.Unmarshal(w.Body.Bytes(), &req); err != nil || req.State != kernel.StatePending || req.Level != risk.L2 {
		t.Fatalf("删除应等批准：%d %s", w.Code, w.Body)
	}
	if _, err := s.Kernel.Approve(ctx, req.ID, testOwner, kernel.Proof{Digest: req.Digest, Reauthed: true, Typed: req.Confirm}); err != nil {
		t.Fatal(err)
	}
	waitState(t, s, req.ID, kernel.StateDone)
	if after := list(); len(after) != len(before)-2 {
		t.Errorf("删完应少两个：%d → %d", len(before), len(after))
	}
}
