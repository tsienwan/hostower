package gateway

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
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
			task, bot := s.botTaskOf(sc.ID)
			if bot && s.botGone(task) {
				break // 智能体已经删掉了
			}
			fired++
			req, err := s.Kernel.SubmitScheduled(ctx, scheduleActor(sc.Schedule), sc.ID)
			if err != nil {
				s.Log.Warn("定时任务没有提交成", "schedule", sc.Name, "err", err)
			} else if bot {
				s.botTaskRan(task, req)
			}
			break
		}
	}
	return fired
}

// scheduleItem 是页面上的一个定时任务：加上最近的执行记录（新的在前）和最近连着失败了几次。
type scheduleItem struct {
	kernel.ScheduleView
	Runs    []kernel.ScheduleRun `json:"runs"`
	Failing int                  `json:"failing,omitempty"`
	// Bot 非空表示这是一个智能体的定时工作（bottasks.go），在和它的会话里改。
	Bot *scheduleBot `json:"bot,omitempty"`
}

type scheduleBot struct {
	Host    string `json:"host"`
	Profile string `json:"profile"`
	Name    string `json:"name,omitempty"` // 智能体现在的名字
	Task    string `json:"task"`
	Gone    bool   `json:"gone,omitempty"` // 智能体已经删掉了，到点不再运行
}

func itemOf(v kernel.ScheduleView, runs []kernel.ScheduleRun) scheduleItem {
	if runs == nil {
		runs = []kernel.ScheduleRun{}
	}
	return scheduleItem{ScheduleView: v, Runs: runs, Failing: failingRuns(runs)}
}

func (s *Server) listSchedules(w http.ResponseWriter, r *http.Request) {
	runs, err := s.Kernel.ScheduleRuns(r.Context())
	if err != nil {
		writeErr(w, 500, "读取失败")
		return
	}
	bound, err := s.botTaskRows()
	if err != nil {
		writeErr(w, 500, "读取失败")
		return
	}
	out := []scheduleItem{}
	for _, v := range s.Kernel.Schedules() {
		it := itemOf(v, runs[v.ID])
		if b, ok := bound[v.ID]; ok {
			it.Bot = &scheduleBot{Host: b.host, Profile: b.profile, Task: b.task, Gone: s.botGone(b)}
			if c, err := s.crewCard(b.host, "hermes", b.profile); err == nil && c != nil {
				it.Bot.Name = c.Name
			}
		}
		out = append(out, it)
	}
	writeJSON(w, 200, map[string]any{"schedules": out})
}

// failingRuns 数最近连着失败了几次，遇到成功的为止。
// 还没结束的、被人拒绝或取消的、跳过的不说明命令好不好：不算失败，也不打断。
func failingRuns(runs []kernel.ScheduleRun) int {
	n := 0
	for _, r := range runs {
		switch r.State {
		case string(kernel.StateDone):
			return n
		case string(kernel.StateFailed), string(kernel.StateInterrupted), string(kernel.StateExpired), string(kernel.StateRejected), "error":
			n++
		}
	}
	return n
}

// runSchedule 是“马上跑一次”：以点的人的身份提交任务里定死的内容，之后和他自己提交的请求一样判级、批准。
func (s *Server) runSchedule(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	task, bot := s.botTaskOf(r.PathValue("id"))
	if bot && s.botGone(task) {
		writeErr(w, 409, "这个智能体已经删掉了")
		return
	}
	req, err := s.Kernel.SubmitScheduleNow(r.Context(), actor(sessionOf(r)), r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	if bot {
		s.botTaskRan(task, req)
	}
	writeJSON(w, 200, map[string]any{"request": req})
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
	if _, bot := s.botTaskOf(r.PathValue("id")); bot {
		// 停用、启用和改时间可以，命令和主机要到和它的会话里改。
		for _, v := range s.Kernel.Schedules() {
			if v.ID == r.PathValue("id") && (strings.TrimSpace(in.Command) != v.Command || !slices.Equal(in.Hosts, v.Hosts)) {
				writeErr(w, 400, "这是智能体的定时工作，到和它的会话里改")
				return
			}
		}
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
	s.unbindBotTask(r.PathValue("id"))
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
