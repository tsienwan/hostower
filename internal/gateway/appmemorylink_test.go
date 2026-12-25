package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/risk"
	"github.com/tsienwan/hostower/internal/netcfg"
	"github.com/tsienwan/hostower/internal/secrets"
)

// 加人、接上、改每轮带多少、换密钥、断开、移除、加回来、清空，从头走一遍。
func TestMemoryFlow(t *testing.T) {
	s := memorySetup(t, "mem")
	v := memoryGet(t, s, "mem", "")
	if v.State != "ok" || len(v.People) != 0 || v.KeysOff || !slices.Equal(v.Sizes, []int{600, 1000, 2000}) {
		t.Fatalf("刚装好的状态不对：%+v", v)
	}
	req := memoryDo(t, s, mbody("add", "name", " 甲 "), kernel.StateDone)
	if req.Level != risk.L1 || !strings.HasPrefix(req.Snippet, "app-memory:mem@") || req.Targets[0].Input == nil || len(req.Targets[0].Input.Env) != 1 {
		t.Fatalf("加人的请求不对：%+v", req)
	}
	memoryDo(t, s, mbody("add", "name", "乙"), kernel.StateDone)
	if w := memoryPost(s, memorySession("owner", true), mbody("add", "name", "乙")); w.Code != 400 || !strings.Contains(w.Body.String(), "已经有了") {
		t.Fatalf("重名应该拒绝：%d %s", w.Code, w.Body)
	}
	v = memoryGet(t, s, "mem", "&hermes=1")
	if len(v.People) != 2 || v.People[0].Name != "甲" || v.People[0].Count == nil || v.People[0].Count.N != 0 || v.At == nil {
		t.Fatalf("加人以后的状态不对：%+v", v)
	}
	a, b := v.People[0].ID, v.People[1].ID
	states := map[string]string{}
	for _, h := range v.Hermes {
		states[h.Host+"/"+h.Instance] = h.State
	}
	if want := map[string]string{"web-1/hermes-a": "ok", "web-1/hermes-b": "ok", "web-2/hermes-c": "tunnel"}; fmt.Sprint(states) != fmt.Sprint(want) {
		t.Fatalf("能接的 Hermes 不对：%v", states)
	}
	keys := memoryKeys(t, s)
	if len(keys) != 2 {
		t.Fatalf("应有两把密钥：%v", keys)
	}
	k1, _ := s.Secrets.Get(keys[0])
	k2, _ := s.Secrets.Get(keys[1])
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).Match(k1) || bytes.Equal(k1, k2) {
		t.Fatal("每个人的密钥应是各不相同的 64 位")
	}

	req = memoryDo(t, s, mbody("connect", "person", a, "link", hermesAt("web-1", "hermes-a"), "size", 1000), kernel.StateDone)
	if len(req.Targets) != 4 || req.Targets[2].Undo == "" || req.Targets[2].Input == nil || !strings.HasPrefix(req.Targets[2].Input.Ref, "memory/"+a) {
		t.Fatalf("应是加入网络、清旧设置、接上、记名单四步：%+v", req.Targets)
	}
	v = memoryGet(t, s, "mem", "&hermes=1")
	if l := v.People[0].Links; len(l) != 1 || l[0].State != "ok" || l[0].Size != 1000 || v.People[0].Count.N == 0 {
		t.Fatalf("接上以后不对：%+v", v.People[0])
	}
	if v.Hermes[0].State != "linked" || v.Hermes[0].Person != "甲" {
		t.Fatalf("接着的应标出来：%+v", v.Hermes)
	}
	// 一个 Hermes 只能接一个人。
	if w := memoryPost(s, memorySession("owner", true), mbody("connect", "person", b, "link", hermesAt("web-1", "hermes-a"), "size", 600)); w.Code != 400 || !strings.Contains(w.Body.String(), "接着 甲 的记忆") {
		t.Fatalf("接着别人的应该拒绝：%d %s", w.Code, w.Body)
	}
	// 没有隧道的接不了。
	if w := memoryPost(s, memorySession("owner", true), mbody("connect", "person", b, "link", hermesAt("web-2", "hermes-c"), "size", 600)); w.Code != 400 || !strings.Contains(w.Body.String(), "还没有隧道") {
		t.Fatalf("没有隧道的应该拒绝：%d %s", w.Code, w.Body)
	}
	memoryDo(t, s, mbody("size", "person", a, "link", hermesAt("web-1", "hermes-a"), "size", 2000), kernel.StateDone)
	if l := memoryGet(t, s, "mem", "").People[0].Links[0]; l.Size != 2000 {
		t.Fatalf("每轮带多少没记下：%+v", l)
	}
	if w := memoryPost(s, memorySession("owner", true), mbody("size", "person", a, "link", hermesAt("web-1", "hermes-a"), "size", 5)); w.Code != 400 {
		t.Fatalf("不在三档里的应该拒绝：%d", w.Code)
	}

	// 换密钥：两把都写、换 Hermes、只留新的。
	req = memoryDo(t, s, mbody("rotate", "person", a), kernel.StateDone)
	if len(req.Targets) != 3 || len(req.Targets[0].Input.Env) != 3 || len(req.Targets[2].Input.Env) != 2 {
		t.Fatalf("换密钥的步骤不对：%+v", req.Targets)
	}
	if v = memoryGet(t, s, "mem", ""); v.People[0].Rotating || v.KeysOff {
		t.Fatalf("换完以后不对：%+v", v)
	}
	// 换下来的旧密钥放够时间才删。
	if n := len(memoryKeys(t, s)); n != 3 {
		t.Fatalf("刚换下来的旧密钥先留着：%d", n)
	}
	s.DB.Exec("UPDATE secrets SET updated_at = '2026-01-01T00:00:00Z'")
	memoryGet(t, s, "mem", "")
	if left := memoryKeys(t, s); len(left) != 2 || slices.Contains(left, keysOf(keys, a)) {
		t.Fatalf("旧密钥应删掉、在用的不动：%v", left)
	}

	memoryDo(t, s, mbody("disconnect", "person", a, "link", hermesAt("web-1", "hermes-a")), kernel.StateDone)
	if v = memoryGet(t, s, "mem", ""); len(v.People[0].Links) != 0 {
		t.Fatalf("断开以后不该还有：%+v", v.People[0])
	}
	memoryDo(t, s, mbody("connect", "person", a, "link", hermesAt("web-1", "hermes-a"), "size", 600), kernel.StateDone)
	req = memoryDo(t, s, mbody("remove", "person", a), kernel.StateDone)
	if len(req.Targets) != 2 || len(req.Targets[1].Input.Env) != 1 {
		t.Fatalf("移除应先断开、再作废密钥：%+v", req.Targets)
	}
	if v = memoryGet(t, s, "mem", ""); !v.People[0].Gone || v.People[0].Count.N == 0 {
		t.Fatalf("移除以后记忆还在：%+v", v.People[0])
	}
	if w := memoryPost(s, memorySession("owner", true), mbody("connect", "person", a, "link", hermesAt("web-1", "hermes-a"), "size", 600)); w.Code != 400 {
		t.Fatalf("移除了的人不能再接：%d", w.Code)
	}
	memoryDo(t, s, mbody("readd", "person", a), kernel.StateDone)
	if v = memoryGet(t, s, "mem", ""); v.People[0].Gone || v.People[0].Count.N == 0 {
		t.Fatalf("加回来以后记忆应还在：%+v", v.People[0])
	}

	if w := memoryPost(s, memorySession("owner", true), mbody("clear", "person", a, "name", "乙")); w.Code != 400 {
		t.Fatalf("名字不对不能清空：%d", w.Code)
	}
	req = memoryDo(t, s, mbody("clear", "person", a, "name", "甲"), kernel.StateDone)
	if req.Level != risk.L2 || len(req.Targets) != 1 {
		t.Fatalf("清空应是 L2 的一步：%+v", req)
	}
	if v = memoryGet(t, s, "mem", ""); len(v.People) != 2 || v.People[0].Count.N != 0 {
		t.Fatalf("清空以后不对：%+v", v.People[0])
	}
	memoryDo(t, s, mbody("remove", "person", a), kernel.StateDone)
	memoryDo(t, s, mbody("clear", "person", a, "name", "甲"), kernel.StateDone)
	if v = memoryGet(t, s, "mem", ""); len(v.People) != 1 || v.People[0].ID != b {
		t.Fatalf("移除了的人清空以后应从名单里去掉：%+v", v.People)
	}
}

func keysOf(keys []string, id string) string {
	for _, k := range keys {
		if strings.HasPrefix(k, apps.MemorySecretPrefix+id) {
			return k
		}
	}
	return ""
}

// 换密钥换到一半：两把都有效，再换一次接着用已经生成的那把；重启过、密钥对不上的能修好。
func TestMemoryHalfway(t *testing.T) {
	s := memorySetup(t, "mem")
	installAs(t, s, "web-1", "hermes-docker", "hermes-half")
	memoryDo(t, s, mbody("add", "name", "甲"), kernel.StateDone)
	a := memoryGet(t, s, "mem", "").People[0].ID
	memoryDo(t, s, mbody("connect", "person", a, "link", hermesAt("web-1", "hermes-half"), "size", 1000), kernel.StateDone)
	memoryDo(t, s, mbody("rotate", "person", a), kernel.StateFailed)
	v := memoryGet(t, s, "mem", "")
	if !v.People[0].Rotating || len(v.People[0].Links) != 1 {
		t.Fatalf("应显示换到一半：%+v", v.People[0])
	}
	s.DB.Exec("UPDATE secrets SET updated_at = '2026-01-01T00:00:00Z'")
	memoryGet(t, s, "mem", "")
	before := memoryKeys(t, s)
	if len(before) != 2 {
		t.Fatalf("换到一半时两把都不能删：%v", before)
	}
	memoryDo(t, s, mbody("rotate", "person", a), kernel.StateDone)
	if after := memoryKeys(t, s); !slices.Equal(before, after) {
		t.Fatalf("再换一次应接着用那把新的，不再生成：%v %v", before, after)
	}
	if v = memoryGet(t, s, "mem", ""); v.People[0].Rotating {
		t.Fatal("应已经换完")
	}
	// 凭据库里的密钥丢了：别的操作先说清楚，修好时换一把新的。
	for _, k := range memoryKeys(t, s) {
		s.Secrets.Delete(k)
	}
	if w := memoryPost(s, memorySession("owner", true), mbody("add", "name", "乙")); w.Code != 400 || !strings.Contains(w.Body.String(), "修好") {
		t.Fatalf("密钥丢了应提示先修好：%d %s", w.Code, w.Body)
	}
	memoryDo(t, s, mbody("repair"), kernel.StateFailed) // -half：头一次重写又失败
	memoryDo(t, s, mbody("repair"), kernel.StateDone)
	if v = memoryGet(t, s, "mem", ""); v.People[0].Links[0].State != "ok" {
		t.Fatalf("修好以后不对：%+v", v.People[0])
	}
}

// 接不上的会收拾回去；没做完时不接受别的改动；Hermes 停了的说明是哪一个。
func TestMemoryBlocked(t *testing.T) {
	s := memorySetup(t, "mem")
	installAs(t, s, "web-1", "hermes-docker", "hermes-fail")
	memoryDo(t, s, mbody("add", "name", "甲"), kernel.StateDone)
	a := memoryGet(t, s, "mem", "").People[0].ID
	req := memoryDo(t, s, mbody("connect", "person", a, "link", hermesAt("web-1", "hermes-fail"), "size", 1000), kernel.StateFailed)
	if req.Targets[2].UndoState != "ok" || req.Targets[3].State != "skipped" {
		t.Fatalf("接不上时应断开、不记名单：%+v", req.Targets)
	}
	if v := memoryGet(t, s, "mem", ""); len(v.People[0].Links) != 0 {
		t.Fatalf("没接上的不该记下：%+v", v.People[0])
	}
	w := memoryPost(s, memorySession("owner", true), mbody("add", "name", "乙"))
	var out struct{ Request *kernel.Request }
	json.Unmarshal(w.Body.Bytes(), &out)
	if w.Code != 200 || memoryGet(t, s, "mem", "").Busy != out.Request.ID {
		t.Fatalf("应标出没做完的请求：%d %s", w.Code, w.Body)
	}
	n := len(memoryKeys(t, s))
	if w := memoryPost(s, memorySession("owner", true), mbody("add", "name", "丙")); w.Code != 400 || !strings.Contains(w.Body.String(), "还没做完") {
		t.Fatalf("没做完时应该拒绝：%d %s", w.Code, w.Body)
	}
	if len(memoryKeys(t, s)) != n {
		t.Fatal("被拒绝的不该留下密钥")
	}
	if _, err := s.Kernel.Deny(context.Background(), out.Request.ID, testOwner, "测试"); err != nil {
		t.Fatal(err)
	}
	// 没批准的请求留下的密钥，放够时间以后删掉。
	s.DB.Exec("UPDATE secrets SET updated_at = '2026-01-01T00:00:00Z'")
	memoryGet(t, s, "mem", "")
	if len(memoryKeys(t, s)) != 1 {
		t.Fatalf("被拒绝的请求留下的密钥应删掉：%v", memoryKeys(t, s))
	}

	memoryDo(t, s, mbody("connect", "person", a, "link", hermesAt("web-1", "hermes-a"), "size", 1000), kernel.StateDone)
	runApproved(t, s, "web-1", "cd ~/.hostower/apps/hermes-a && docker compose -p hermes-a stop")
	if v := memoryGet(t, s, "mem", ""); v.People[0].Links[0].State != "stopped" {
		t.Fatalf("应标出它没在运行：%+v", v.People[0])
	}
	if w := memoryPost(s, memorySession("owner", true), mbody("remove", "person", a)); w.Code != 400 || !strings.Contains(w.Body.String(), "hermes-a · web-1 没在运行") {
		t.Fatalf("应说明是哪一个停了：%d %s", w.Code, w.Body)
	}
	// 停机时无法清除卷中的授权。即使是离线时打开的旧面板，也不能把找得到的实例忘掉。
	forget := mbody("forget", "person", a, "link", hermesAt("web-1", "hermes-a"))
	if w := memoryPost(s, memorySession("owner", true), forget); w.Code != 400 || !strings.Contains(w.Body.String(), "启动它") {
		t.Fatalf("停机不能直接去掉记录：%d %s", w.Code, w.Body)
	}
	runApproved(t, s, "web-1", "cd ~/.hostower/apps/hermes-a && docker compose -p hermes-a start")
	if w := memoryPost(s, memorySession("owner", true), forget); w.Code != 400 || !strings.Contains(w.Body.String(), "先断开") {
		t.Fatalf("已恢复运行，不能绕开断开操作：%d %s", w.Code, w.Body)
	}
	memoryDo(t, s, mbody("disconnect", "person", a, "link", hermesAt("web-1", "hermes-a")), kernel.StateDone)
	memoryDo(t, s, mbody("connect", "person", a, "link", hermesAt("web-1", "hermes-a"), "size", 1000), kernel.StateDone)
	uninstall, err := apps.PlanAction(installedOf(t, s, "web-1", "hermes-a").Record, "", apps.ActUninstall)
	if err != nil {
		t.Fatal(err)
	}
	runApproved(t, s, "web-1", uninstall)
	memoryDo(t, s, forget, kernel.StateDone)
	memoryDo(t, s, mbody("remove", "person", a), kernel.StateDone)
}

// 接另一台主机上的 Hermes：改成监听隧道地址，已经接着的一起改好；同一台主机上的不受影响。更新以后补接容器网络。
func TestMemoryAcrossHosts(t *testing.T) {
	s := memorySetup(t, "mem")
	installAs(t, s, "web-2", "hermes-docker", "hermes-d")
	ctx := context.Background()
	for _, h := range []string{"web-1", "web-2"} {
		for range 2 { // 先装、再加入
			_, st, err := s.detect(ctx, testOwner, h)
			if err != nil {
				t.Fatal(err)
			}
			act := "install"
			if st.Tailscale.Installed {
				act = "up"
			}
			cmd, err := netcfg.TSCommand(st, netcfg.TSRequest{Action: act, Options: netcfg.TSOptions{Hostname: h, AcceptDNS: true}}, false)
			if err != nil {
				t.Skipf("%s 的模拟系统不支持一键装 Tailscale：%v", h, err)
			}
			runApproved(t, s, h, cmd)
		}
	}
	memoryDo(t, s, mbody("add", "name", "甲"), kernel.StateDone)
	a := memoryGet(t, s, "mem", "").People[0].ID
	memoryDo(t, s, mbody("connect", "person", a, "link", hermesAt("web-1", "hermes-a"), "size", 1000), kernel.StateDone)
	v := memoryGet(t, s, "mem", "&hermes=1")
	for _, h := range v.Hermes {
		if h.Host == "web-2" && (h.State != "ok" || !h.Bind) {
			t.Fatalf("有隧道的应能接、要改监听地址：%+v", h)
		}
	}
	w := memoryPost(s, memorySession("owner", true), mbody("connect", "person", a, "link", hermesAt("web-2", "hermes-c"), "size", 1000, "preview", true))
	var pre struct{ Check memoryPreview }
	json.Unmarshal(w.Body.Bytes(), &pre)
	if w.Code != 200 || pre.Check.Bind == "" || pre.Check.Relink != 0 || pre.Check.Steps[0].Undo == "" || pre.Check.Level != risk.L1 {
		t.Fatalf("预览应写明要改的监听地址：%d %s", w.Code, w.Body)
	}
	if !strings.Contains(pre.Check.Steps[0].Command, "docker network connect hermes-a_default mem-api") {
		t.Fatal("重建容器以后应把同一台主机上接着的 Hermes 补接回去")
	}
	memoryDo(t, s, mbody("connect", "person", a, "link", hermesAt("web-2", "hermes-c"), "size", 1000), kernel.StateDone)
	if b := installedOf(t, s, "web-1", "mem").Params["bind"]; b != pre.Check.Bind {
		t.Fatalf("监听地址没改：%s", b)
	}
	for _, l := range memoryGet(t, s, "mem", "").People[0].Links {
		if l.State != "ok" {
			t.Fatalf("两个都应正常：%+v", l)
		}
	}
	// 监听地址已经是隧道地址：再接一个不用改。
	memoryDo(t, s, mbody("connect", "person", a, "link", hermesAt("web-2", "hermes-d"), "size", 1000), kernel.StateDone)

	// 跨机更新只检查本机已有插件，不应按同机方式接入名为 mem-api 的容器。
	x := installedOf(t, s, "web-2", "hermes-c")
	app, _ := s.apps.Get("hermes-docker")
	update, err := app.PlanUpdate(x.Record, app.Version)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(update.Command, `\"memory\", \"status\"`) || strings.Contains(update.Command, "_default mem-api") {
		t.Fatal("跨机升级不应改成本机网络，也应检查已有的记忆插件")
	}
	runApproved(t, s, "web-2", update.Command)
	links := memoryGet(t, s, "mem", "").People[0].Links
	if len(links) != 3 {
		t.Fatal("跨机升级丢失了连接")
	}
	for _, l := range links {
		if l.State != "ok" || l.Size != 1000 {
			t.Fatalf("跨机升级后记忆连接不对：%+v", l)
		}
	}

	// 有人把监听地址改回只给本机用：另一台上的要重新接上，同一台上的不受影响。
	set := func(bind string) {
		x := installedOf(t, s, "web-1", "mem")
		app, _ := s.apps.Get("hindsight")
		in, err := app.PlanConfigure(x.Record, map[string]string{"bind": bind}, nil)
		if err != nil {
			t.Fatal(err)
		}
		runApproved(t, s, "web-1", in.Command)
	}
	set("127.0.0.1")
	got := map[string]string{}
	for _, l := range memoryGet(t, s, "mem", "").People[0].Links {
		got[l.Instance] = l.State
	}
	if got["hermes-a"] != "ok" || got["hermes-c"] != "moved" || got["hermes-d"] != "moved" {
		t.Fatalf("改回去以后的状态不对：%v", got)
	}
	if w := memoryPost(s, memorySession("owner", true), mbody("rotate", "person", a)); w.Code != 400 || !strings.Contains(w.Body.String(), "重新接上") {
		t.Fatalf("地址变了时换密钥应先停下：%d %s", w.Code, w.Body)
	}
	req := memoryDo(t, s, mbody("connect", "person", a, "link", hermesAt("web-2", "hermes-c")), kernel.StateDone)
	if req.Targets[0].Undo != "" || len(req.Targets) != 4 {
		t.Fatalf("应是改监听地址、改好 hermes-d、接上 hermes-c、记名单：%+v", req.Targets)
	}
	for _, l := range memoryGet(t, s, "mem", "").People[0].Links {
		if l.State != "ok" || l.Size != 1000 {
			t.Fatalf("重新接上以后都应正常：%+v", l)
		}
	}
	// 主机从面板里移走以后，它上面的 Hermes 标成找不到。
	ms, err := s.loadMemory(ctx, testOwner, "web-1", "mem")
	if err != nil {
		t.Fatal(err)
	}
	delete(ms.hosts, "web-2")
	if st := ms.linkState(ms.list.Links[1]); st != linkMissing {
		t.Fatalf("应是找不到：%s", st)
	}
	ms.hosts["web-2"] = hostApps{Host: "web-2", Error: "连不上"}
	if st := ms.linkState(ms.list.Links[1]); st != linkOffline {
		t.Fatalf("应是连不上：%s", st)
	}
	// 容器和名单都还在，隧道却断了：不能把新密钥发往原地址。修好只能针对仍可验证的实例。
	_, st, err := s.detect(ctx, testOwner, "web-2")
	if err != nil {
		t.Fatal(err)
	}
	down, err := netcfg.TSCommand(st, netcfg.TSRequest{Action: "down"}, false)
	if err != nil {
		t.Fatal(err)
	}
	runApproved(t, s, "web-2", down)
	for _, l := range memoryGet(t, s, "mem", "").People[0].Links {
		if (l.Host == "web-1" && l.State != linkOK) || (l.Host == "web-2" && l.State != linkMoved) {
			t.Fatalf("隧道断开后的状态不对：%+v", l)
		}
	}
	if w := memoryPost(s, memorySession("owner", true), mbody("rotate", "person", a)); w.Code != 400 {
		t.Fatal("不能通过失效的隧道换密钥")
	}
	repair := memoryDo(t, s, mbody("repair"), kernel.StateDone)
	for _, target := range repair.Targets {
		if target.Host == "web-2" {
			t.Fatal("修复不能把密钥传给失效地址")
		}
	}
}

// 名单跟着应用迁移走；“已安装”里看不到名单，凭据列表里看不到密钥；做着的时候两台主机上的应用都算忙。
func TestMemoryElsewhere(t *testing.T) {
	s := memorySetup(t, "mem")
	ctx := context.Background()
	memoryDo(t, s, mbody("add", "name", "甲's"), kernel.StateDone)
	a := memoryGet(t, s, "mem", "").People[0].ID
	memoryDo(t, s, mbody("connect", "person", a, "link", hermesAt("web-1", "hermes-a"), "size", 1000), kernel.StateDone)

	w := httptest.NewRecorder()
	s.appInstalled(w, asOwner(httptest.NewRequest("GET", "/api/v1/apps/installed?hosts=web-1", nil)))
	if w.Code != 200 || strings.Contains(w.Body.String(), "甲") || strings.Contains(w.Body.String(), "memory/") {
		t.Fatalf("“已安装”里不该有名单：%d %s", w.Code, w.Body)
	}
	w = httptest.NewRecorder()
	s.listSecrets(w, asOwner(httptest.NewRequest("GET", "/api/v1/secrets", nil)))
	if w.Code != 200 || strings.Contains(w.Body.String(), "memory/") {
		t.Fatalf("凭据列表里不该有记忆密钥：%s", w.Body)
	}
	if !secrets.Reserved("memory/x") {
		t.Fatal("memory/ 开头的凭据名是系统自己用的")
	}
	if e := maskEnv("HINDSIGHT_API_TENANT_USERS=甲:abc"); !e.Masked {
		t.Fatal("每个人的密钥应遮住")
	}

	pw := memoryPost(s, memorySession("owner", true), mbody("disconnect", "person", a, "link", hermesAt("web-1", "hermes-a")))
	var out struct{ Request *kernel.Request }
	json.Unmarshal(pw.Body.Bytes(), &out)
	reqs := s.Kernel.List(0)
	if !appsBusy(reqs).has("web-1", "hermes-a") || !memoryHosts(reqs)["web-1"] || memoryHosts(reqs)["web-2"] {
		t.Fatal("做着的时候应算忙")
	}
	if _, err := s.Kernel.Deny(ctx, out.Request.ID, testOwner, "测试"); err != nil {
		t.Fatal(err)
	}
	if len(memoryHosts(s.Kernel.List(0))) != 0 {
		t.Fatal("做完就不算忙了")
	}

	for _, n := range []string{"llm", "db"} {
		if err := s.Secrets.Put("app/"+n, []byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	_, spec, err := s.planMigrate(ctx, testOwner, appMigrateBody{From: "web-1", Instance: "mem", To: "web-2", Mode: "submit", Ack: true,
		Items: []string{"volume:mem_data"}, Secrets: map[string]string{"llm_key": "llm", "db_password": "db"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range spec.Steps {
		if strings.Contains(st.Command, "app.json") && regexp.MustCompile(`"config":\{[^\n]*app\.json`).MatchString(strings.SplitN(st.Command, "config.json", 2)[0]) {
			t.Fatal("名单不该写进 app.json")
		}
	}
	req, err := s.Kernel.SubmitPlan(ctx, testOwner, *spec)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Kernel.Approve(ctx, req.ID, testOwner, kernel.Proof{Digest: req.Digest, Reauthed: true, Typed: req.Confirm}); err != nil {
		t.Fatal(err)
	}
	waitState(t, s, req.ID, kernel.StateDone)
	r := httptest.NewRequest("GET", "/api/v1/apps/memory?host=web-2&instance=mem", nil)
	w = httptest.NewRecorder()
	s.appMemory(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, memorySession("owner", true))))
	var v memoryView
	if json.Unmarshal(w.Body.Bytes(), &v); w.Code != 200 || len(v.People) != 1 || v.People[0].Name != "甲's" || v.People[0].Links[0].State != "moved" {
		t.Fatalf("迁到新主机以后名单应还在、Hermes 要重新接上：%d %s", w.Code, w.Body)
	}
	r = httptest.NewRequest("GET", "/api/v1/apps/memory?host=web-1&instance=mem", nil)
	w = httptest.NewRecorder()
	s.appMemory(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, memorySession("owner", true))))
	if w.Code == 200 {
		t.Fatal("旧主机上的那个不该再能管")
	}
}
