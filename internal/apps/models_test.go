package apps

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// 模型目录：按发布日期从新到旧；不能调用工具的、停用的、名字不合规则的不列；查不到时退回上一次的结果。
func TestModelCatalog(t *testing.T) {
	hits, fail := 0, false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if fail {
			http.Error(w, "boom", 500)
			return
		}
		w.Write([]byte(`{
		 "deepseek":{"models":{
		   "a":{"id":"model-old","release_date":"2025-01-01","tool_call":true},
		   "b":{"id":"model-new","release_date":"2026-02-01","tool_call":true},
		   "c":{"id":"model-image","release_date":"2026-03-01","tool_call":false},
		   "d":{"id":"model-gone","release_date":"2026-03-02","tool_call":true,"status":"deprecated"},
		   "e":{"id":"bad name; rm -rf /","release_date":"2026-03-03","tool_call":true}}},
		 "someone-else":{"models":{"x":{"id":"x","release_date":"2026-01-01","tool_call":true}}}}`))
	}))
	defer srv.Close()
	c := &ModelCatalog{URL: srv.URL, Client: srv.Client(), TTL: time.Hour}
	ctx := context.Background()

	got := c.For(ctx, "claude")
	if strings.Join(got.Providers["deepseek"], ",") != "model-new,model-old" || got.At == nil || got.Error != "" {
		t.Fatalf("目录没读对：%+v", got)
	}
	if len(got.Providers) != 1 {
		t.Fatalf("对不上的供应商不该出现：%+v", got.Providers)
	}
	// 同一份目录给别的工具用，不再去查。
	if h := c.For(ctx, "hermes"); len(h.Providers["deepseek"]) != 2 || hits != 1 {
		t.Fatalf("缓存没生效：%d 次请求", hits)
	}
	// 过期后查不到：退回上一次的结果，并说明原因；失败也缓存一会儿。
	fail = true
	c.tried = time.Now().Add(-2 * time.Hour)
	got = c.For(ctx, "claude")
	if len(got.Providers["deepseek"]) != 2 || got.Error == "" || hits != 2 {
		t.Fatalf("查不到时应退回旧结果：%+v（%d 次请求）", got, hits)
	}
	if c.For(ctx, "claude"); hits != 2 {
		t.Fatalf("失败的结果也该缓存一会儿：%d 次请求", hits)
	}
	// 每个对照的供应商编号都要是这里真有的预置。
	for key := range modelCatalogIDs {
		kind, id, _ := strings.Cut(key, "/")
		if _, ok := findProvider(kind, id); !ok {
			t.Errorf("modelCatalogIDs 里的 %s 不是已有的预置", key)
		}
	}
}
