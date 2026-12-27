package apps

import (
	"context"
	"crypto/sha256"
	"fmt"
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

func TestImageVersions(t *testing.T) {
	const img = "example/demo:"
	for _, tc := range []struct {
		name, version, observed, override, update, newer, current, target string
	}{
		{"按目录升级", "1.0.2-1", "v1.0.2", "", "1.0.3-1", "", "1.0.2", "1.0.3"},
		{"上游先发布", "1.0.3-1", "v1.0.3", "", "", "v1.0.4", "1.0.3", "1.0.4"},
		{"已按上游升级", "1.0.3-1", "v1.0.4", "v1.0.4", "", "", "1.0.4", ""},
		{"继续追上游", "1.0.3-1", "v1.0.4", "v1.0.4", "", "v1.0.5", "1.0.4", "1.0.5"},
		{"只变更清单", "1.0.2-1", "v1.0.3", "v1.0.3", "1.0.3-1", "", "1.0.3", "1.0.3"},
		{"清单保留更高标签", "1.0.2-1", "v1.0.4", "v1.0.4", "1.0.3-1", "", "1.0.4", "1.0.4"},
		{"记录新但容器仍旧", "1.0.3-1", "v1.0.3", "v1.0.4", "", "", "1.0.3", ""},
		{"镜像信息缺失", "1.0.3-1", "", "", "", "v1.0.4", "", ""},
		{"浮动标签", "1.0.3-1", "latest", "", "", "", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := upTagsApp(t, upTagsManifest)
			r := Record{Instance: "demo", App: a.Name, Type: TypeCompose, Version: tc.version}
			if tc.override != "" {
				r.Tags = map[string]string{"example/demo": tc.override}
			}
			out := recordJSON(r) + "\n---\ndemo\tdemo-db\trunning\tUp\t\tdefault\tredis:7.4\n" +
				"demo\tdemo-app\trunning\tUp\t\tdefault\tdocker.io/" + img + tc.observed
			inst := ParseList(out)[0]
			current, target := a.ImageVersions(inst, tc.update, tc.newer)
			if current != tc.current || target != tc.target || recordJSON(inst.Record) != recordJSON(r) {
				t.Fatalf("得到 %q → %q，预期 %q → %q，安装记录应保持不变", current, target, tc.current, tc.target)
			}
			a.Compose = strings.Replace(a.Compose, "redis:7.4", "redis:7.4.1", 1)
			if cur, dst := a.ImageVersions(inst, tc.update, tc.newer); cur != "" || dst != "" {
				t.Fatal("多个可升级镜像不能猜测主版本")
			}
		})
	}
}

func TestCatalogCatchUpBoundAleph(t *testing.T) {
	b, rec, _ := bindingFixture(t)
	app, _ := catalog(t).Get("aleph")
	name, _ := splitImage(app.Images()[0])
	setVersion := func(version string) {
		app.Compose = strings.Replace(app.Compose, app.Images()[0], name+":"+version, 1)
		app.Version = version + "-1"
	}
	setVersion("0.20.2")
	rec.Version = app.Version
	rec.Params, _ = app.Values(rec.Params)
	rec.Tags = map[string]string{name: "0.21.1"}
	p, err := app.PlanBinding(rec, &b)
	if err != nil {
		t.Fatal(err)
	}
	raw := recordJSON(*p.BindingRecord)
	out := fmt.Sprintf("%s\n---\n%s\t%s\trunning\tUp\t\tdefault\t%s:0.21.1\n---\n---\n%x  /home/deploy/.hostower/apps/%s/compose.yaml\n",
		raw, rec.Instance, rec.Instance, name, sha256.Sum256([]byte(p.Compose)), rec.Instance)
	setVersion("0.21.1")
	read := ParseList(out)[0].Record
	if got := app.EffectiveRecord(read); got.Version != app.Version || len(got.Tags) != 0 || *got.Binding != b {
		t.Fatalf("绑定实例已用同一镜像和配置：%+v", got)
	}
	if recordJSON(read) != raw {
		t.Fatal("判断版本改动了安装记录")
	}
	config, err := app.PlanConfigure(read, nil, nil)
	if err != nil || strings.Contains(config.Command, " pull ") || !strings.Contains(config.Command, searchRevision(raw)) {
		t.Fatalf("保存设置应保留原始绑定校验且无需拉取：%v", err)
	}
	for label, data := range map[string]string{
		"容器仍为旧镜像":  strings.Replace(out, name+":0.21.1", name+":0.20.2", 1),
		"摘要来自别的实例": strings.Replace(out, "/"+rec.Instance+"/compose.yaml", "/other/compose.yaml", 1),
		"旧主机没有摘要":  strings.Split(out, "---\n---")[0],
		"缺少镜像列":    strings.Replace(out, "\t"+name+":0.21.1", "", 1),
	} {
		if got := app.EffectiveRecord(ParseList(data)[0].Record); got.Version != rec.Version {
			t.Errorf("%s不能判为已更新", label)
		}
	}
}

func TestCatalogCatchUpGuards(t *testing.T) {
	old := upTagsApp(t, upTagsManifest)
	rec := Record{App: old.Name, Type: TypeCompose, Instance: "demo", Version: old.Version}
	current := upTagsApp(t, strings.NewReplacer("1.0.3-1", "1.0.4-1", "v1.0.3", "v1.0.4").Replace(upTagsManifest))
	deploy := func(tag string) Record {
		t.Helper()
		r := rec
		r.Tags = map[string]string{"example/demo": tag}
		p, err := old.PlanUpdate(r, "")
		if err != nil {
			t.Fatal(err)
		}
		r.deployed = &deployment{sum: fmt.Sprintf("%x", sha256.Sum256([]byte(p.Compose))), images: map[string]string{
			"demo-app": "example/demo:" + tag, "demo-db": "docker.io/library/redis:7.4",
		}}
		return r
	}
	ahead := current.EffectiveRecord(deploy("v1.0.5"))
	if ahead.Version != current.Version || ahead.Tags["example/demo"] != "v1.0.5" {
		t.Fatalf("更高的上游版本应保留：%+v", ahead)
	}
	for label, change := range map[string]func(*App, *Record){
		"清单修订":   func(a *App, r *Record) { a.Version = "1.0.4-2" },
		"新增部署设置": func(a *App, r *Record) { a.Compose += "      restart: always\n" },
		"依赖镜像变化": func(a *App, r *Record) { a.Compose = strings.Replace(a.Compose, "redis:7.4", "redis:8", 1) },
		"依赖容器缺失": func(a *App, r *Record) { delete(r.deployed.images, "demo-db") },
		"参数不一致":  func(a *App, r *Record) { r.Params = map[string]string{"removed": "value"} },
		"阻止原地升级": func(a *App, r *Record) { a.Upgrade = &Upgrade{BlockFrom: []string{"1.0.3"}} },
		"缺少标签记录": func(a *App, r *Record) { r.Tags = nil },
		"跨大版本":   func(a *App, r *Record) { r.Version = "0.9.8-1" },
	} {
		a, r := *current, deploy("v1.0.4")
		change(&a, &r)
		if got := a.EffectiveRecord(r); got.Version != r.Version {
			t.Errorf("%s不能判为已更新", label)
		}
	}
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
