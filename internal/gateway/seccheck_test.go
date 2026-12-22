package gateway

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/seccheck"
)

func TestHostCheckup(t *testing.T) {
	s := appSetup(t)
	get := func(name string) (seccheck.Report, int) {
		r := asOwner(httptest.NewRequest("GET", "/x", nil))
		r.SetPathValue("name", name)
		w := httptest.NewRecorder()
		s.hostCheckup(w, r)
		var rep seccheck.Report
		json.Unmarshal(w.Body.Bytes(), &rep)
		return rep, w.Code
	}
	rep, code := get("web-1")
	if code != 200 || len(rep.Items) < 8 || rep.At == 0 {
		t.Fatalf("体检：%d %+v", code, rep)
	}
	if _, code = get("nope"); code != 404 {
		t.Errorf("不存在的主机：%d", code)
	}
}

func TestCheckupAlerts(t *testing.T) {
	s := appSetup(t)
	list := func() (out struct {
		Hosts    []checkupAlert
		Checking bool
	}) {
		w := httptest.NewRecorder()
		s.listCheckups(w, asOwner(httptest.NewRequest("GET", "/x", nil)))
		if json.Unmarshal(w.Body.Bytes(), &out); w.Code != 200 || out.Hosts == nil {
			t.Fatalf("列表：%d %s", w.Code, w.Body)
		}
		return out
	}
	// 第一次看总览：还没有结果，后台开始查；查完就不再查了。
	if out := list(); !out.Checking || len(out.Hosts) != 0 {
		t.Fatalf("第一次：%+v", out)
	}
	for i := 0; list().Checking; i++ {
		if i > 200 {
			t.Fatal("后台体检没有结束")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if d := s.checkupsDue(); d != nil {
		t.Errorf("刚查过不该再查：%v", d)
	}
	for _, h := range s.Kernel.Inventory().Hosts() {
		if s.checkups.next[h.Name].IsZero() {
			t.Errorf("%s 没有查", h.Name)
		}
	}
	// 只列有要紧项的，而且只带要紧的那几项。
	s.checkups.put("web-1", seccheck.Report{Items: []seccheck.Item{{Key: "root-login", Level: seccheck.Crit, Why: "password"}, {Key: "reboot", Level: seccheck.Warn, Why: "required"}}})
	s.checkups.put("web-2", seccheck.Report{Items: []seccheck.Item{{Key: "reboot", Level: seccheck.Warn, Why: "required"}}})
	out := list()
	if len(out.Hosts) != 1 || out.Hosts[0].Host != "web-1" || len(out.Hosts[0].Items) != 1 {
		t.Errorf("要紧的：%+v", out.Hosts)
	}
	s.checkups.forget("web-1")
	if len(list().Hosts) != 0 {
		t.Error("删掉的主机不该还在提示里")
	}
}
