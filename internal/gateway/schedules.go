package gateway

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/tsienwan/hostower/internal/auth"
	"github.com/tsienwan/hostower/internal/cron"
	"github.com/tsienwan/hostower/internal/kernel"
)

// 定时任务的网关部分：到点触发，以及所有者管理任务的接口。
//
// 触发时网关只告诉内核“是哪个任务”，提交什么内容由内核从任务里取（见 kernel/schedule.go）。
// 发起人是固定的系统身份（Entry: "schedule"、不能批准）；预先批准只能由所有者在网页上当场验证后给出（保存任务时一并给出）。
// 聊天和 MCP 入口没有这些接口。

func scheduleActor(sc kernel.Schedule) kernel.Actor {
	return kernel.Actor{ID: "schedule:" + sc.ID, Name: "定时任务：" + sc.Name, Kind: kernel.System, Entry: "schedule"}
}

// RunSchedules 是定时任务的调度循环：每 15 秒看一眼有没有到点的任务。
// 面板停着的时候错过的不补跑；暂停执行时不触发。
func (s *Server) RunSchedules(ctx context.Context) {
	last := time.Now()
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			s.scheduleTick(ctx, last, now)
			last = now
		}
	}
}

// scheduleTick 触发 (last, now] 这段时间里到点的任务，每个任务最多触发一次。
// 间隔超过两分钟（机器休眠、时钟被调过）时只看当前这一分钟。
func (s *Server) scheduleTick(ctx context.Context, last, now time.Time) int {
	if s.Kernel.Paused() {
		return 0
	}
	from := last.Truncate(time.Minute).Add(time.Minute)
	if now.Sub(last) > 2*time.Minute || now.Before(last) {
		from = now.Truncate(time.Minute)
	}
	fired := 0
	for _, sc := range s.Kernel.Schedules() {
		if !sc.Enabled {
			continue
		}
		sp, err := cron.Parse(sc.Cron)
		if err != nil {
			continue
		}
		loc, err := time.LoadLocation(sc.TZ)
		if err != nil {
			continue
		}
		for m := from; !m.After(now); m = m.Add(time.Minute) {
			if !sp.Match(m.In(loc)) {
				continue
			}
			fired++
			if _, err := s.Kernel.SubmitScheduled(ctx, scheduleActor(sc.Schedule), sc.ID); err != nil {
				s.Log.Warn("定时任务没有提交成", "schedule", sc.Name, "err", err)
			}
			break
		}
	}
	return fired
}

func (s *Server) listSchedules(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"schedules": s.Kernel.Schedules()})
}

type scheduleBody struct {
	Name    string   `json:"name"`
	Cron    string   `json:"cron"`
	TZ      string   `json:"tz"`
	Hosts   []string `json:"hosts"`
	Command string   `json:"command"`
	// TimeoutSec 是命令自己的超时（秒），应用备份这类任务会带上；0 表示用默认的。
	TimeoutSec int  `json:"timeoutSec"`
	Enabled    bool `json:"enabled"`
}

// saveSchedule 创建（没有 id）或修改一个定时任务。保存就是批准：内容需要预先批准时要先验证过身份，
// 没验证过回 403 和固定的提示，页面弹出验证框再重试。
func (s *Server) saveSchedule(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	var in scheduleBody
	if !readJSON(w, r, &in) {
		return
	}
	sess := sessionOf(r)
	verified := s.Auth.Verified(sess)
	v, err := s.Kernel.SaveSchedule(r.Context(), actor(sess), kernel.ScheduleInput{
		ID: r.PathValue("id"), Name: in.Name, Cron: in.Cron, TZ: in.TZ, Hosts: in.Hosts, Command: in.Command, TimeoutSec: in.TimeoutSec, Enabled: in.Enabled},
		kernel.Proof{Reauthed: verified, DevBypass: verified && sess.Dev})
	if errors.Is(err, kernel.ErrReauth) {
		writeErr(w, http.StatusForbidden, auth.ErrNeedVerify.Error())
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, v)
}

func (s *Server) deleteSchedule(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	if err := s.Kernel.DeleteSchedule(r.Context(), actor(sessionOf(r)), r.PathValue("id")); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// approveSchedule 预先批准一个定时任务现在的内容：要先当场验证身份，批准绑定到页面上看到的那份内容的摘要。
func (s *Server) approveSchedule(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) || !s.requireVerified(w, r) {
		return
	}
	var in struct{ Digest string }
	if !readJSON(w, r, &in) {
		return
	}
	sess := sessionOf(r)
	v, err := s.Kernel.ApproveSchedule(r.Context(), actor(sess), r.PathValue("id"), kernel.Proof{Digest: in.Digest, Reauthed: true, DevBypass: sess.Dev}, true)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, v)
}

func (s *Server) revokeSchedule(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	v, err := s.Kernel.ApproveSchedule(r.Context(), actor(sessionOf(r)), r.PathValue("id"), kernel.Proof{}, false)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, v)
}
