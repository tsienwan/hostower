package gateway

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/diskuse"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

func TestHostDisk(t *testing.T) {
	s := appSetup(t)
	ctx := context.Background()
	get := func(path string) (diskuse.Usage, *httptest.ResponseRecorder) {
		r := asOwner(httptest.NewRequest("GET", "/x?path="+url.QueryEscape(path), nil))
		r.SetPathValue("name", "web-1")
		w := httptest.NewRecorder()
		s.hostDisk(w, r)
		var u diskuse.Usage
		json.Unmarshal(w.Body.Bytes(), &u)
		return u, w
	}
	u, w := get("/")
	if w.Code != 200 || u.TotalKB == 0 || len(u.Dirs) == 0 || u.Dirs[0].Name != "var" {
		t.Fatalf("根分区：%d %+v", w.Code, u)
	}
	if v, _ := get("/var/"); v.Path != "/var" || v.TotalKB-u.Dirs[0].KB > 1 || u.Dirs[0].KB-v.TotalKB > 1 {
		t.Errorf("点进去应和上一层对得上：%d，上一层是 %d", v.TotalKB, u.Dirs[0].KB)
	}
	if _, w = get("etc"); w.Code != 400 {
		t.Errorf("不是绝对路径应拒绝：%d", w.Code)
	}
	if _, w = get("/root/.ssh"); w.Code == 200 || !strings.Contains(w.Body.String(), errSecretDir.Error()) {
		t.Errorf("放密钥的目录：%d %s", w.Code, w.Body)
	}

	c, err := s.diskClean(ctx, testOwner, "web-1")
	if err != nil || len(c.Items) == 0 {
		t.Fatalf("能清理的几项：%+v %v", c, err)
	}
	var keys []string
	for _, i := range c.Items {
		keys = append(keys, i.Key)
	}
	req, err := s.doDiskClean(ctx, testOwner, "web-1", keys)
	if err != nil || req.State != kernel.StatePending || req.Level != risk.L2 {
		t.Fatalf("清理应等批准：%v %+v", err, req)
	}
	if _, err := s.Kernel.Approve(ctx, req.ID, testOwner, kernel.Proof{Digest: req.Digest, Reauthed: true, Typed: req.Confirm}); err != nil {
		t.Fatal(err)
	}
	waitState(t, s, req.ID, kernel.StateDone)
	if c, _ = s.diskClean(ctx, testOwner, "web-1"); len(c.Items) != 0 {
		t.Errorf("清理完应没有了：%+v", c.Items)
	}
	if _, err := s.doDiskClean(ctx, testOwner, "web-1", []string{"/data"}); err == nil {
		t.Error("不能清任意目录")
	}
}
