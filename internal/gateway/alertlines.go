package gateway

import (
	"net/http"
	"reflect"

	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/notify"
)

// 告警线：磁盘、内存、CPU 超过多少、持续多久才通知。看任何登录的人都可以；改只有所有者能做，先写审计、写不进去就不改。

func (s *Server) alertLines(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPut && !s.setAlertLines(w, r) {
		return
	}
	writeJSON(w, 200, s.Notify.Lines())
}

func (s *Server) setAlertLines(w http.ResponseWriter, r *http.Request) bool {
	if !ownerOnly(w, r) {
		return false
	}
	var in struct {
		// Host 为空是改默认的一套；否则是这台主机单独设的，Lines 里没有的项跟随默认，空的就是全部跟随默认。
		Host  string       `json:"host"`
		Lines notify.Lines `json:"lines"`
	}
	if !readJSON(w, r, &in) {
		return false
	}
	if _, ok := s.Kernel.Inventory().Host(in.Host); in.Host != "" && !ok {
		writeErr(w, 404, "主机不存在")
		return false
	}
	next, err := notify.CheckLines(in.Host, in.Lines)
	if err != nil {
		writeErr(w, 400, err.Error())
		return false
	}
	cur := s.Notify.Lines()
	old, msg := cur.Default, "修改默认的告警线"
	if in.Host != "" {
		old, msg = cur.Hosts[in.Host], "修改这台主机的告警线"
		if len(next) == 0 {
			msg = "这台主机的告警线改回跟随默认"
		}
	}
	if len(old) == len(next) && (len(old) == 0 || reflect.DeepEqual(old, next)) {
		return true
	}
	if err := s.auditErr(r, audit.Entry{Type: "notify.lines", Host: in.Host, Message: msg, Detail: map[string]any{"before": old, "after": next}}); err != nil {
		writeErr(w, 500, "写审计失败，没有修改")
		return false
	}
	if err := s.Notify.SetLines(in.Host, next); err != nil {
		writeErr(w, 500, err.Error())
		return false
	}
	return true
}
