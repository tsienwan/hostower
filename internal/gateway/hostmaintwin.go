package gateway

import (
	"context"
	"net/http"
	"time"

	"github.com/tsienwan/hostower/internal/hostmaint"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/notify"
)

// 维护中：自己在重启、搬迁一台主机时，期间不发它的离线、资源、应用、证书、站点通知（判断在 notify/maintenance.go）。
// 能批准请求的人都可以设和提前结束，先写审计、写不进去就不改。经面板重启主机时自动给 15 分钟。

// rebootMaintenance 是经面板重启时自动给的维护时间：一分钟后才开始重启，再留出开机和应用起来的时间。
const rebootMaintenance = 15 * time.Minute

// maintActor 是自动进入维护时审计里写的名字。
const maintActor = "经面板重启"

func (s *Server) hostMaintenance(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if _, ok := s.Kernel.Inventory().Host(name); !ok {
		writeErr(w, 404, "主机不存在")
		return
	}
	if !actor(sessionOf(r)).CanApprove {
		writeErr(w, 403, "你的角色不能设置维护")
		return
	}
	if r.Method == http.MethodDelete {
		cur, on := s.Notify.Maintenances()[name]
		if !on {
			writeJSON(w, 200, map[string]any{"ok": true})
			return
		}
		if err := s.auditErr(r, audit.Entry{Type: "host.maintenance.ended", Host: name, Message: "提前结束维护", Detail: map[string]any{"until": time.UnixMilli(cur.Until).UTC().Format(time.RFC3339)}}); err != nil {
			writeErr(w, 500, "写审计失败，没有修改")
			return
		}
		if _, err := s.Notify.EndMaintenance(name); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		s.maintenanceChanged()
		writeJSON(w, 200, map[string]any{"ok": true})
		return
	}
	var in struct {
		Until int64 `json:"until"` // 毫秒时间戳
	}
	if !readJSON(w, r, &in) {
		return
	}
	now := time.Now()
	if err := notify.CheckMaintenance(in.Until, now); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if err := s.auditErr(r, audit.Entry{Type: "host.maintenance", Host: name, Message: "主机进入维护，期间不发它的离线、资源、应用、证书、站点通知",
		Detail: map[string]any{"until": time.UnixMilli(in.Until).UTC().Format(time.RFC3339)}}); err != nil {
		writeErr(w, 500, "写审计失败，没有修改")
		return
	}
	if err := s.Notify.SetMaintenance(name, notify.Maintenance{Until: in.Until, At: now.UnixMilli(), By: sessionOf(r).User.Name}); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.maintenanceChanged()
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) maintenanceChanged() {
	s.Kernel.Publish(kernel.Event{Type: "system", Data: map[string]any{"maintenance": true}})
}

// RunRebootMaintenance 盯着正在执行的请求：重启主机的命令一开始跑，就让那台主机进入 15 分钟的维护。
func (s *Server) RunRebootMaintenance(ctx context.Context) {
	if s.Notify == nil {
		return
	}
	events, unsubscribe := s.Kernel.Subscribe()
	defer unsubscribe()
	for {
		select {
		case <-ctx.Done():
			return
		case ev := <-events:
			if r, ok := ev.Data.(*kernel.Request); ok && ev.Type == "request" {
				s.rebootStarted(ctx, r)
			}
		}
	}
}

// rebootStarted 同一次重启会随着请求的状态变化来好几回：时间从那一步开始执行算起，已经够长的不再改。
func (s *Server) rebootStarted(ctx context.Context, r *kernel.Request) {
	for _, t := range r.Targets {
		if t.StartedAt == nil || time.Since(*t.StartedAt) > rebootMaintenance || !hostmaint.IsReboot(t.Command) {
			continue
		}
		if t.State != "running" && t.State != "ok" {
			continue // 没跑起来的不算
		}
		until := t.StartedAt.Add(rebootMaintenance)
		if s.Notify.Maintenances()[t.Host].Until >= until.UnixMilli() {
			continue
		}
		if _, err := s.Kernel.Audit().Append(ctx, audit.Entry{Type: "host.maintenance", Actor: maintActor, ActorKind: string(kernel.System), RequestID: r.ID, Host: t.Host,
			Message: "主机进入维护，期间不发它的离线、资源、应用、证书、站点通知", Detail: map[string]any{"until": until.UTC().Format(time.RFC3339)}}); err != nil {
			s.Log.Error("写审计失败，没有自动进入维护", "host", t.Host, "err", err)
			continue
		}
		if err := s.Notify.SetMaintenance(t.Host, notify.Maintenance{Until: until.UnixMilli(), At: t.StartedAt.UnixMilli(), By: maintActor, Auto: true}); err != nil {
			s.Log.Error("自动进入维护失败", "host", t.Host, "err", err)
			continue
		}
		s.maintenanceChanged()
	}
}
