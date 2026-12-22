package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/auth"
	"github.com/tsienwan/hostower/internal/kernel"
)

// 定时任务的接口和调度：只有所有者能建；预先批准要验证过身份；到点才触发，每个任务一次只触发一回；暂停时不触发。
func TestSchedulesAPIAndTick(t *testing.T) {
	s, _ := chatSetup(t)
	owner := &auth.User{ID: "u1", Name: "owner", Role: "owner"}
	call := func(sess *auth.Session, method, path, body string, h func(w *httptest.ResponseRecorder, r *httptest.ResponseRecorder)) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		w := httptest.NewRecorder()
		r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, sess))
		id := ""
		if p := strings.Split(strings.TrimPrefix(path, "/api/v1/schedules"), "/"); len(p) > 1 {
			id = p[1]
		}
		r.SetPathValue("id", id)
		switch {
		case strings.HasSuffix(path, "/approve") && method == "POST":
			s.approveSchedule(w, r)
		case strings.HasSuffix(path, "/approve"):
			s.revokeSchedule(w, r)
		case method == "DELETE":
			s.deleteSchedule(w, r)
		default:
			s.saveSchedule(w, r)
		}
		return w
	}
	host := s.Kernel.Inventory().Hosts()[0].Name
	body := `{"name":"重启 nginx","cron":"30 3 * * *","tz":"UTC","hosts":["` + host + `"],"command":"systemctl restart nginx","enabled":true}`
	if w := call(&auth.Session{User: &auth.User{ID: "u2", Name: "op", Role: "ops"}, CreatedAt: time.Now()}, "POST", "/api/v1/schedules", body, nil); w.Code != 403 {
		t.Fatalf("不是所有者应该 403：%d", w.Code)
	}
	// 保存就是批准：没验证过身份的会话存不了要批准的内容，回 403 让页面弹验证框。
	if w := call(&auth.Session{User: owner}, "POST", "/api/v1/schedules", body, nil); w.Code != 403 || !strings.Contains(w.Body.String(), auth.ErrNeedVerify.Error()) || len(s.Kernel.Schedules()) != 0 {
		t.Fatalf("没验证身份应该 403：%d %s", w.Code, w.Body)
	}
	fresh := &auth.Session{User: owner, CreatedAt: time.Now()}
	w := call(fresh, "POST", "/api/v1/schedules", body, nil)
	if w.Code != 200 {
		t.Fatalf("新建失败：%d %s", w.Code, w.Body)
	}
	var v kernel.ScheduleView
	json.Unmarshal(w.Body.Bytes(), &v)
	if v.ID == "" || v.Prior != "ok" || v.Approved == nil {
		t.Fatalf("验证过的会话保存就是批准：%+v", v)
	}
	// 撤销之后可以单独再批。
	if w := call(fresh, "DELETE", "/api/v1/schedules/"+v.ID+"/approve", "", nil); w.Code != 200 {
		t.Fatalf("撤销失败：%d", w.Code)
	}
	// 没验证过身份的会话不能预先批准；摘要不对也不行。
	if w := call(&auth.Session{User: owner}, "POST", "/api/v1/schedules/"+v.ID+"/approve", `{"digest":"`+v.Digest+`"}`, nil); w.Code != 403 {
		t.Fatalf("没验证身份应该 403：%d", w.Code)
	}
	if w := call(fresh, "POST", "/api/v1/schedules/"+v.ID+"/approve", `{"digest":"deadbeef"}`, nil); w.Code != 409 {
		t.Fatalf("摘要不符应该 409：%d", w.Code)
	}
	if w := call(fresh, "POST", "/api/v1/schedules/"+v.ID+"/approve", `{"digest":"`+v.Digest+`"}`, nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"prior":"ok"`) {
		t.Fatalf("预先批准失败：%d %s", w.Code, w.Body)
	}

	at := func(hm string) time.Time {
		x, _ := time.Parse("2006-01-02 15:04:05", "2026-01-01 "+hm)
		return x
	}
	ctx := context.Background()
	if n := s.scheduleTick(ctx, at("03:28:50"), at("03:29:05")); n != 0 {
		t.Fatalf("没到点不该触发：%d", n)
	}
	if n := s.scheduleTick(ctx, at("03:29:50"), at("03:30:05")); n != 1 {
		t.Fatalf("到点应触发一次：%d", n)
	}
	if n := s.scheduleTick(ctx, at("03:30:05"), at("03:30:20")); n != 0 {
		t.Fatalf("同一分钟不该再触发：%d", n)
	}
	// 面板停了很久再起来：错过的不补跑。
	if n := s.scheduleTick(ctx, at("03:20:00"), at("03:40:00")); n != 0 {
		t.Fatalf("错过的不该补跑：%d", n)
	}
	var got *kernel.Request
	for _, r := range s.Kernel.List(10) {
		if r.Schedule == v.ID {
			got = r
		}
	}
	if got == nil || got.Actor.Kind != kernel.System || got.Actor.Entry != "schedule" || got.Actor.CanApprove || len(got.Approvals) != 1 || got.Approvals[0].By != kernel.ScheduleApprover {
		t.Fatalf("触发出来的请求应由系统身份发起、按预先批准放行：%+v", got)
	}
	// 暂停时不触发。
	s.Kernel.SetPaused(ctx, actor(fresh), true)
	if n := s.scheduleTick(ctx, at("03:29:50"), at("03:30:05")); n != 0 {
		t.Fatalf("暂停时不该触发：%d", n)
	}
	s.Kernel.SetPaused(ctx, actor(fresh), false)
	if w := call(fresh, "DELETE", "/api/v1/schedules/"+v.ID+"/approve", "", nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"prior":"needed"`) {
		t.Fatalf("撤销失败：%d %s", w.Code, w.Body)
	}
	if w := call(fresh, "DELETE", "/api/v1/schedules/"+v.ID, "", nil); w.Code != 200 || len(s.Kernel.Schedules()) != 0 {
		t.Fatalf("删除失败：%d", w.Code)
	}
}

// 列表带着执行记录和连着失败的次数；“马上跑一次”只有所有者能点，提交出来的是他自己的请求。
func TestScheduleRunsAPI(t *testing.T) {
	s, _ := chatSetup(t)
	host := s.Kernel.Inventory().Hosts()[0].Name
	owner := &auth.Session{User: &auth.User{ID: "u1", Name: "owner", Role: "owner"}, CreatedAt: time.Now()}
	v, err := s.Kernel.SaveSchedule(context.Background(), actor(owner), kernel.ScheduleInput{Name: "重启 nginx", Cron: "30 3 * * *", TZ: "UTC", Hosts: []string{host}, Command: "systemctl restart nginx", Enabled: true}, kernel.Proof{Reauthed: true})
	if err != nil {
		t.Fatal(err)
	}
	do := func(sess *auth.Session, method string, h func(http.ResponseWriter, *http.Request)) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/api/v1/schedules/"+v.ID+"/run", nil)
		r.SetPathValue("id", v.ID)
		w := httptest.NewRecorder()
		h(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, sess)))
		return w
	}
	if w := do(&auth.Session{User: &auth.User{ID: "u2", Name: "op", Role: "ops"}, CreatedAt: time.Now()}, "POST", s.runSchedule); w.Code != 403 {
		t.Fatalf("不是所有者应该 403：%d", w.Code)
	}
	w := do(owner, "POST", s.runSchedule)
	var got struct{ Request kernel.Request }
	if json.Unmarshal(w.Body.Bytes(), &got); w.Code != 200 || got.Request.State != kernel.StatePending || got.Request.Actor.Name != "owner" || got.Request.Actor.Kind != kernel.Human {
		t.Fatalf("应该是所有者自己的、等批准的请求：%d %s", w.Code, w.Body)
	}
	w = do(owner, "GET", s.listSchedules)
	var list struct{ Schedules []scheduleItem }
	if json.Unmarshal(w.Body.Bytes(), &list); len(list.Schedules) != 1 || len(list.Schedules[0].Runs) != 1 || !list.Schedules[0].Runs[0].Manual || list.Schedules[0].Runs[0].Request != got.Request.ID {
		t.Fatalf("列表里应该有这次执行：%s", w.Body)
	}
}

func TestFailingRuns(t *testing.T) {
	for in, want := range map[string]int{
		"":                               0,
		"done failed failed":             0,
		"failed failed done failed":      2,
		"running failed":                 1,
		"skipped error denied failed":    2,
		"cancelled pending expired done": 1,
		"interrupted":                    1,
	} {
		var runs []kernel.ScheduleRun
		for _, st := range strings.Fields(in) {
			runs = append(runs, kernel.ScheduleRun{State: st})
		}
		if got := failingRuns(runs); got != want {
			t.Errorf("%q：得到 %d，应该是 %d", in, got, want)
		}
	}
}
