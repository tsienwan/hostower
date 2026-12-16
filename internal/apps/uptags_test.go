package apps

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const upTagsManifest = `apiVersion: hostower/v1
kind: App
name: demo
version: 1.0.3-1
title: Demo
category: 数据库
icon: box
description: 测试用
summary: 测试用
type: compose
compose: |
  services:
    app:
      image: example/demo:v1.0.3
    db:
      image: redis:7.4
`

func upTagsApp(t *testing.T, manifest string) *App {
	t.Helper()
	a, err := Parse([]byte(manifest))
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// 上游同一大版本里有新标签时，更新换成新标签、记进 app.json；之后改设置沿用它。
func TestUpdateToUpstreamTag(t *testing.T) {
	a := upTagsApp(t, upTagsManifest)
	rec := Record{App: "demo", Type: TypeCompose, Instance: "demo", Version: "1.0.3-1"}
	p, err := a.planUpdate(rec, "", map[string]string{"example/demo": "v1.0.4"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.Compose, "image: example/demo:v1.0.4") || !strings.Contains(p.Compose, "image: redis:7.4") {
		t.Errorf("compose 里的镜像不对：\n%s", p.Compose)
	}
	if !strings.Contains(p.Command, `"tags":{"example/demo":"v1.0.4"}`) || !strings.Contains(p.Command, "pull") {
		t.Errorf("app.json 要记下换过的标签，并且先拉取：\n%s", p.Command)
	}
	rec.Tags = p.Tags
	if got := strings.Join(a.ImagesFor(rec), ","); got != "example/demo:v1.0.4,redis:7.4" {
		t.Errorf("实例实际用的镜像：%s", got)
	}
	c, err := a.PlanConfigure(rec, nil, nil)
	if err != nil || !strings.Contains(c.Compose, "example/demo:v1.0.4") {
		t.Errorf("改设置要沿用换过的标签：%v\n%s", err, c.Compose)
	}
}

// 目录收录了同样新或更新的版本以后，换过的标签就去掉；跨大版本、写法不一样、不比目录新的标签都不认。
func TestKeepTags(t *testing.T) {
	newer := upTagsApp(t, strings.NewReplacer("1.0.3-1", "1.0.5-1", "v1.0.3", "v1.0.5").Replace(upTagsManifest))
	rec := Record{App: "demo", Type: TypeCompose, Instance: "demo", Version: "1.0.3-1", Tags: map[string]string{"example/demo": "v1.0.4"}}
	p, err := newer.PlanUpdate(rec, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Tags) != 0 || !strings.Contains(p.Compose, "example/demo:v1.0.5") || strings.Contains(p.Command, `"tags"`) {
		t.Errorf("目录已经更新：要回到目录里的标签：%v\n%s", p.Tags, p.Compose)
	}
	a := upTagsApp(t, upTagsManifest)
	for _, bad := range []string{"v2.0.0", "1.0.4", "v1.0.3", "v1.0.2", "latest"} {
		if got := a.keepTags(map[string]string{"example/demo": bad}); got != nil {
			t.Errorf("%s 不该留下：%v", bad, got)
		}
	}
	if got := a.keepTags(map[string]string{"other/app": "v9.9.9"}); got != nil {
		t.Errorf("目录里没有的镜像不该留下：%v", got)
	}
}

func TestUpstreamTags(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "example/demo"):
			w.Write([]byte(`{"tags":["v1.0.3","v1.0.4","v1.1.0-rc1","v2.0.0","latest"]}`))
		default:
			w.WriteHeader(500)
		}
	}))
	defer srv.Close()
	r := NewRegistry()
	r.RegistryBase = func(string) string { return srv.URL }
	got, err := r.UpstreamTags(context.Background(), []string{"example/demo:v1.0.3", "redis:7.4"})
	if err != nil || len(got) != 1 || got["example/demo"] != "v1.0.4" {
		t.Errorf("只换同一大版本里最新的正式版：%v %v", got, err)
	}
	if got, err := r.UpstreamTags(context.Background(), []string{"example/broken:v1.0.0"}); got != nil || err == nil {
		t.Errorf("仓库出错时返回错误：%v %v", got, err)
	}
}
