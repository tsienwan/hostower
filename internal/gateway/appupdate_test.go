package gateway

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/auth"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

// postAction 走一遍 /apps/action，返回提交出来的请求。
func postAction(t *testing.T, s *Server, body string) []*kernel.Request {
	t.Helper()
	r := httptest.NewRequest("POST", "/api/v1/apps/action", strings.NewReader(body))
	w := httptest.NewRecorder()
	r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, &auth.Session{User: &auth.User{ID: "u1", Name: "owner", Role: "owner"}, CreatedAt: time.Now()}))
	s.appAction(w, r)
	if w.Code != 200 {
		t.Fatalf("%s\n%d %s", body, w.Code, w.Body)
	}
	var out struct {
		Requests []*kernel.Request
		Error    string
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || out.Error != "" {
		// 预览时 requests 是个数字，不走这里。
		t.Fatalf("%v %s", err, w.Body)
	}
	return out.Requests
}

func TestUpdateWithBackup(t *testing.T) {
	s := appSetup(t)
	ctx := context.Background()
	installPlain(t, s, "web-1", "uptime-kuma")
	kuma, _ := s.apps.Get("uptime-kuma")
	vals, _ := kuma.Values(nil)
	in, err := kuma.PlanInstall("kuma-2", vals, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	runApproved(t, s, "web-1", in.Command)
	installPlain(t, s, "web-2", "uptime-kuma")
	state := func(host, inst string) int {
		t.Helper()
		st, err := s.backupState(ctx, testOwner, host, inst, nil)
		if err != nil {
			t.Fatal(err)
		}
		return len(st.Backups)
	}

	// 一台主机一个分步请求，按实例依次“先备份、再更新”；L1，不用输入主机名。
	reqs := postAction(t, s, `{"action":"update","backup":true,"targets":[{"host":"web-1","instance":"uptime-kuma"},{"host":"web-1","instance":"kuma-2"},{"host":"web-2","instance":"uptime-kuma"}]}`)
	if len(reqs) != 2 {
		t.Fatalf("应是每台主机一个请求：%d", len(reqs))
	}
	r := reqs[0]
	var titles []string
	for _, tg := range r.Targets {
		titles = append(titles, tg.Title)
	}
	if r.Kind != "plan" || r.Level != risk.L1 || r.State != kernel.StatePending ||
		strings.Join(titles, "|") != "备份 uptime-kuma 的数据|更新 uptime-kuma|备份 kuma-2 的数据|更新 kuma-2" {
		t.Fatalf("步骤不对：%s %s %v", r.Kind, r.Level, titles)
	}
	if !strings.HasPrefix(r.Intent, "更新应用实例 kuma-2 → ") || !strings.HasSuffix(r.Intent, "，先备份数据") || r.Targets[0].TimeoutSec != 6*3600 || r.Targets[1].TimeoutSec != 0 {
		t.Fatalf("说明或超时不对：%s %d %d", r.Intent, r.Targets[0].TimeoutSec, r.Targets[1].TimeoutSec)
	}
	if strings.Contains(r.Targets[0].Command, "tail -n +") {
		t.Fatal("更新前的备份不该删旧的")
	}
	if _, err := s.Kernel.Approve(ctx, r.ID, testOwner, kernel.Proof{Digest: r.Digest}); err != nil {
		t.Fatal(err)
	}
	waitState(t, s, r.ID, kernel.StateDone)
	if state("web-1", "uptime-kuma") != 1 || state("web-1", "kuma-2") != 1 {
		t.Fatal("更新前应各留下一份备份")
	}

	// 只留最近几份：更新成功后多一步，删的是提交时列出来的那几份；没有要删的就不多这一步，还是 L1。
	one := `"backup":true,"targets":[{"host":"web-1","instance":"kuma-2"}]}`
	if r := postAction(t, s, `{"action":"update","backupKeep":2,`+one)[0]; len(r.Targets) != 2 || r.Level != risk.L1 {
		t.Fatalf("还没超出份数：%d 步 %s", len(r.Targets), r.Level)
	}
	st, err := s.backupState(ctx, testOwner, "web-1", "kuma-2", nil)
	if err != nil {
		t.Fatal(err)
	}
	r = postAction(t, s, `{"action":"update","backupKeep":1,`+one)[0]
	if len(r.Targets) != 3 || r.Level != risk.L2 || !strings.HasSuffix(r.Intent, "，先备份数据，成功后删除更早的备份") || r.Targets[2].Title != "删除 kuma-2 更早的备份" || !strings.HasPrefix(r.Targets[2].Command, "rm -f ") ||
		!strings.Contains(r.Targets[2].Command, "/kuma-2/"+st.Backups[0].Name+".tar.gz") {
		t.Fatalf("应多一步删掉更早的：%s %+v", r.Level, r.Targets)
	}

	// 不勾、或者操作不是更新：照旧是普通命令。
	if r := postAction(t, s, `{"action":"update","targets":[{"host":"web-2","instance":"uptime-kuma"}]}`)[0]; r.Kind != "command" {
		t.Fatalf("没勾先备份应是普通命令：%s", r.Kind)
	}
	if r := postAction(t, s, `{"action":"restart","backup":true,"targets":[{"host":"web-2","instance":"uptime-kuma"}]}`)[0]; r.Kind != "command" {
		t.Fatalf("重启不该带备份：%s", r.Kind)
	}

	// 自动发起的更新不带备份：“应用更新自动执行”只认普通命令。
	for _, x := range s.Kernel.List(50) {
		if x.Actor.Kind == kernel.System && x.Kind != "command" {
			t.Fatalf("系统身份发起了分步请求：%+v", x)
		}
	}
}

// 没有数据的应用没有备份这一步；定时备份里没选的数据，更新前也不备份。
func TestUpdateBackupItems(t *testing.T) {
	s := appSetup(t)
	ctx := context.Background()
	installPlain(t, s, "web-1", "uptime-kuma")
	proxy, _ := s.apps.Get("socks5-proxy")
	vals, _ := proxy.Values(nil)
	in, err := proxy.PlanInstall("proxy", vals, map[string]string{"password": "p"}, "")
	if err != nil {
		t.Fatal(err)
	}
	runApproved(t, s, "web-1", strings.Replace(in.Command, "cat > .env && ", "", 1))
	runApproved(t, s, "web-2", strings.Replace(in.Command, "cat > .env && ", "", 1))

	// 一台主机上全都没有数据：还是普通的更新请求，和有数据的那台分开。
	reqs := postAction(t, s, `{"action":"update","backup":true,"targets":[{"host":"web-1","instance":"proxy"},{"host":"web-1","instance":"uptime-kuma"},{"host":"web-2","instance":"proxy"}]}`)
	if len(reqs) != 2 || reqs[0].Kind != "plan" || len(reqs[0].Targets) != 3 || reqs[0].Targets[0].Title != "更新 proxy" ||
		reqs[1].Kind != "command" || reqs[1].Targets[0].Host != "web-2" || strings.Contains(reqs[1].Intent, "备份") {
		t.Fatalf("没有数据的应用不该有备份这一步：%+v", reqs)
	}

	// 设过定时备份的：沿用它选的数据。
	owner := testOwner
	owner.MaxLevel = risk.L3
	res, err := s.doAppBackup(ctx, owner, appBackupBody{Host: "web-1", Instance: "uptime-kuma", Mode: "command", Items: []string{"path:config"}, Keep: 5})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Kernel.SaveSchedule(ctx, owner, kernel.ScheduleInput{Name: "备份", Cron: "30 3 * * *", TZ: "UTC", Hosts: []string{"web-1"},
		Command: res["command"].(string), TimeoutSec: res["timeoutSec"].(int), Enabled: true}, kernel.Proof{Reauthed: true}); err != nil {
		t.Fatal(err)
	}
	r := postAction(t, s, `{"action":"update","backup":true,"targets":[{"host":"web-1","instance":"uptime-kuma"}]}`)[0]
	if cmd := r.Targets[0].Command; !strings.Contains(cmd, `"items":["path:config"]`) || !strings.Contains(cmd, `"keepAll":true`) {
		t.Fatalf("应沿用定时备份选的数据：\n%s", cmd)
	}
	// 份数也按定时备份自己的，不会被更新时选的份数删掉。
	if _, err := s.Kernel.Approve(ctx, r.ID, testOwner, kernel.Proof{Digest: r.Digest}); err != nil {
		t.Fatal(err)
	}
	waitState(t, s, r.ID, kernel.StateDone)
	if r := postAction(t, s, `{"action":"update","backup":true,"backupKeep":1,"targets":[{"host":"web-1","instance":"uptime-kuma"}]}`)[0]; len(r.Targets) != 2 {
		t.Fatalf("设过定时备份的不该在更新时清理：%+v", r.Targets)
	}
}
