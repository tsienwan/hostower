package kernel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	_ "time/tzdata" // 定时任务按所有者选的时区算时间；精简的容器镜像里没有系统的时区数据

	"github.com/tsienwan/hostower/internal/cron"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

// 定时任务：到了时间，把一条在创建时就定死的命令照常提交进内核。
//
// 它不是旁路：每次触发都走 submitCommand → 判级 → admit，和人在页面上提交的一样留痕、一样执行。
// 没人在场时的批准靠“预先批准”：所有者在网页上当场验证后保存任务，就是批准了这份内容的摘要（时间表、每台主机上的命令）。
// 之后的每次触发重新判级、重新算摘要，只有摘要和批准的那一份一致、等级是 L1 或 L2 才放行，
// 审计里记成 approval.schedule，写明是谁在什么时候批准的。别的情况照常等人批：
// 批准被撤销了、规则更新或主机敏感度调高之后还没重新保存过。
// L3 的命令不能建成定时任务。
// 档位（tier.go）只管 AI 发起的请求，不作用到定时任务上。

// ScheduleApprover 是按预先批准放行时批准记录和审计里的“批准人”。
const ScheduleApprover = "预先批准"

var (
	ErrScheduleOwner   = errors.New("定时任务只有所有者能在网页上管理")
	ErrScheduleL3      = errors.New("禁止的操作（L3）不能建成定时任务")
	ErrSchedulePrior   = errors.New("只读的（L0）定时任务不需要批准")
	ErrScheduleBusy    = errors.New("上一次触发的请求还没结束，这一次跳过")
	ErrScheduleOff     = errors.New("定时任务已停用")
	errScheduleInvalid = errors.New("定时任务的内容不完整")
)

// ScheduleApproval 是所有者对一个定时任务内容的预先批准。
type ScheduleApproval struct {
	Digest string    `json:"digest"` // 批准的是哪一份内容
	By     string    `json:"by"`
	ByID   string    `json:"byId"`
	At     time.Time `json:"at"`
	// DevBypass 表示这次批准发生在开发模式的令牌会话里，没有经过真正的验证。
	DevBypass bool `json:"devBypass,omitempty"`
}

// Schedule 是一个定时任务。Cron、TZ、Hosts、Command、TimeoutSec 是它的内容，创建或修改时定死。
type Schedule struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Cron    string   `json:"cron"`
	TZ      string   `json:"tz"` // IANA 时区名，比如 Asia/Shanghai
	Hosts   []string `json:"hosts"`
	Command string   `json:"command"`
	// TimeoutSec 是命令自己的超时（秒）；0 表示用默认的。
	TimeoutSec int  `json:"timeoutSec,omitempty"`
	Enabled    bool `json:"enabled"`
	// Source 是触发出来的请求的来源标记（Request.Snippet），只用于留痕和显示。
	Source string `json:"source,omitempty"`

	CreatedBy string            `json:"createdBy"`
	CreatedAt time.Time         `json:"createdAt"`
	UpdatedAt time.Time         `json:"updatedAt"`
	Approved  *ScheduleApproval `json:"approved,omitempty"`

	// 最近一次触发：提交出去的请求，或者没提交成的原因。
	LastRun     *time.Time `json:"lastRun,omitempty"`
	LastRequest string     `json:"lastRequest,omitempty"`
	LastNote    string     `json:"lastNote,omitempty"`
}

// ScheduleView 是给页面看的定时任务：加上现在判出来的等级、内容摘要和下一次触发的时间。
type ScheduleView struct {
	Schedule
	Level    risk.Level     `json:"level"`
	Findings []risk.Finding `json:"findings"`
	// Digest 是现在这份内容的摘要：预先批准时要带上它。
	Digest string `json:"digest"`
	// Prior 说明预先批准的状态：ok（已批准，触发时自动执行）、needed（能预先批准，但还没批准或批准的不是现在这份）、
	// none（L0，不需要）。
	Prior   string     `json:"prior"`
	Next    *time.Time `json:"next,omitempty"`
	Problem string     `json:"problem,omitempty"` // 现在提交会失败的原因（比如主机已经不在清单里）
}

// ScheduleInput 是创建或修改定时任务时提交的内容。
type ScheduleInput struct {
	ID      string
	Name    string
	Cron    string
	TZ      string
	Hosts   []string
	Command string
	// TimeoutSec 是命令自己的超时（秒）；0 表示用默认的，最长 MaxStepTimeout。
	TimeoutSec int
	Enabled    bool
	// Source 是来源标记；空表示不改。
	Source string
}

func (k *Kernel) checkScheduleActor(by Actor) error {
	if by.Kind != Human || by.Entry != "web" || by.MaxLevel < risk.L3 {
		return ErrScheduleOwner
	}
	return nil
}

// schedulePrior 说明这个等级的定时任务能不能预先批准：L1、L2 可以。
// L0 不需要批准，L3 建不成任务。
func (k *Kernel) schedulePrior(level risk.Level) bool {
	return level == risk.L1 || level == risk.L2
}

func (k *Kernel) loadSchedules() error {
	rows, err := k.db.Query("SELECT body FROM schedules")
	if err != nil {
		return err
	}
	defer rows.Close()
	k.schedules = map[string]*Schedule{}
	for rows.Next() {
		var body string
		if err := rows.Scan(&body); err != nil {
			return err
		}
		var s Schedule
		if json.Unmarshal([]byte(body), &s) == nil && s.ID != "" {
			k.schedules[s.ID] = &s
		}
	}
	return rows.Err()
}

func (k *Kernel) storeSchedule(s *Schedule) error {
	body, err := json.Marshal(s)
	if err != nil {
		return err
	}
	_, err = k.db.Exec(`INSERT INTO schedules (id, body) VALUES (?, ?) ON CONFLICT(id) DO UPDATE SET body=excluded.body`, s.ID, string(body))
	return err
}

// commandSpec 是这个任务每次触发时提交的内容：只来自任务本身。
func (s *Schedule) commandSpec() CommandSpec {
	cmds := make(map[string]string, len(s.Hosts))
	for _, h := range s.Hosts {
		cmds[h] = s.Command
	}
	return CommandSpec{Hosts: s.Hosts, Commands: cmds, Intent: "定时任务：" + s.Name, Snippet: s.Source, Timeout: time.Duration(s.TimeoutSec) * time.Second}
}

// requestDigest 是这个任务提交出去的请求的摘要（和 submitCommand 里算的是同一个）。
func (s *Schedule) requestDigest() string {
	var parts []string
	for _, h := range s.Hosts {
		parts = append(parts, h, s.Command)
	}
	parts = append(parts, (*Input)(nil).identity())
	parts = append(parts, timeoutPart(s.TimeoutSec)...)
	return digest("command", parts...)
}

// scheduleDigest 是预先批准绑定的摘要：时间表加上请求的摘要。改了其中任何一项，批准作废。
func scheduleDigest(cronExpr, tz, requestDigest string) string {
	return digest("schedule", cronExpr, tz, requestDigest)
}

func (k *Kernel) scheduleView(s *Schedule) ScheduleView {
	v := ScheduleView{Schedule: *s, Digest: scheduleDigest(s.Cron, s.TZ, s.requestDigest())}
	v.Hosts = append([]string{}, s.Hosts...)
	inv := k.Inventory()
	for _, name := range s.Hosts {
		h, ok := inv.Host(name)
		if !ok {
			v.Problem = fmt.Sprintf("主机 %s 不存在", name)
			continue
		}
		lvl, fs := k.Assess(h, s.Command, risk.L0)
		v.Level = risk.Max(v.Level, lvl)
		v.Findings = append(v.Findings, fs...)
	}
	switch {
	case v.Level == risk.L0:
		v.Prior = "none"
	case s.Approved != nil && s.Approved.Digest == v.Digest:
		v.Prior = "ok"
	default:
		v.Prior = "needed"
	}
	if sp, err := cron.Parse(s.Cron); err == nil && s.Enabled {
		if loc, err := time.LoadLocation(s.TZ); err == nil {
			if n := sp.Next(time.Now().In(loc)); !n.IsZero() {
				v.Next = &n
			}
		}
	}
	return v
}

// Schedules 列出所有定时任务，按名字排。
func (k *Kernel) Schedules() []ScheduleView {
	k.schedMu.Lock()
	defer k.schedMu.Unlock()
	out := make([]ScheduleView, 0, len(k.schedules))
	for _, s := range k.schedules {
		out = append(out, k.scheduleView(s))
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name || (out[i].Name == out[j].Name && out[i].ID < out[j].ID)
	})
	return out
}

// SaveSchedule 创建（ID 为空）或修改一个定时任务。只有所有者能在网页上做；先写审计，写不进去就不改。
// 保存就是批准：这份内容需要预先批准（L1、L2）而现在没有对得上的批准时，
// 要当场验证过身份（proof.Reauthed），保存的同时记下批准；没验证过返回 ErrReauth，什么都不改。
// 只改名字、停用启用不动已有的批准，也不需要验证。
func (k *Kernel) SaveSchedule(ctx context.Context, by Actor, in ScheduleInput, proof Proof) (ScheduleView, error) {
	if err := k.checkScheduleActor(by); err != nil {
		return ScheduleView{}, err
	}
	in.Name, in.Cron, in.TZ, in.Command = strings.TrimSpace(in.Name), strings.Join(strings.Fields(in.Cron), " "), strings.TrimSpace(in.TZ), strings.TrimSpace(in.Command)
	if in.Name == "" || len(in.Name) > 120 || in.Command == "" || len(in.Command) > 16<<10 || len(in.Hosts) == 0 {
		return ScheduleView{}, errScheduleInvalid
	}
	if len(in.Hosts) > k.cfg.MaxHosts {
		return ScheduleView{}, fmt.Errorf("一次最多 %d 台主机", k.cfg.MaxHosts)
	}
	if in.TimeoutSec < 0 || time.Duration(in.TimeoutSec)*time.Second > MaxStepTimeout {
		return ScheduleView{}, fmt.Errorf("命令的超时不能超过 %s", MaxStepTimeout)
	}
	if _, err := cron.Parse(in.Cron); err != nil {
		return ScheduleView{}, err
	}
	if _, err := time.LoadLocation(in.TZ); err != nil || in.TZ == "" || in.TZ == "Local" {
		return ScheduleView{}, errors.New("不认识的时区")
	}
	inv := k.Inventory()
	seen := map[string]bool{}
	var hosts []string
	level := risk.L0
	for _, name := range in.Hosts {
		h, ok := inv.Host(name)
		if !ok {
			return ScheduleView{}, fmt.Errorf("主机 %s 不存在", name)
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		hosts = append(hosts, name)
		lvl, _ := k.Assess(h, in.Command, risk.L0)
		level = risk.Max(level, lvl)
	}
	sort.Strings(hosts)
	if level >= risk.L3 {
		return ScheduleView{}, ErrScheduleL3
	}

	k.schedMu.Lock()
	defer k.schedMu.Unlock()
	now := time.Now().UTC()
	next := &Schedule{ID: in.ID, CreatedBy: by.Name, CreatedAt: now}
	msg := "新建定时任务：" + in.Name
	if in.ID != "" {
		old, ok := k.schedules[in.ID]
		if !ok {
			return ScheduleView{}, ErrNotFound
		}
		cp := *old
		next = &cp
		msg = "修改定时任务：" + in.Name
	} else {
		next.ID = "sc_" + strings.TrimPrefix(newID(), "rq_")
	}
	next.Name, next.Cron, next.TZ, next.Hosts, next.Command, next.TimeoutSec, next.Enabled, next.UpdatedAt = in.Name, in.Cron, in.TZ, hosts, in.Command, in.TimeoutSec, in.Enabled, now
	if in.Source != "" {
		next.Source = in.Source
	}
	d := scheduleDigest(next.Cron, next.TZ, next.requestDigest())
	cleared := next.Approved != nil && next.Approved.Digest != d
	if cleared {
		next.Approved = nil
	}
	approved := false
	if next.Approved == nil && k.schedulePrior(level) {
		if !proof.Reauthed {
			return ScheduleView{}, ErrReauth
		}
		next.Approved = &ScheduleApproval{Digest: d, By: by.Name, ByID: by.ID, At: now, DevBypass: proof.DevBypass}
		approved = true
	}
	entry := audit.Entry{Type: "schedule.saved", Actor: by.Name, ActorKind: string(by.Kind), Entry: by.Entry,
		Message: msg, Command: next.Command, Level: level.String(),
		Detail: map[string]any{"schedule": next.ID, "cron": next.Cron, "tz": next.TZ, "hosts": hosts, "enabled": next.Enabled, "digest": d, "approvalCleared": cleared, "approved": approved}}
	if approved {
		entry.Approver = by.Name
	}
	if _, err := k.audit.Append(ctx, entry); err != nil {
		return ScheduleView{}, fmt.Errorf("写审计失败，操作中止：%w", err)
	}
	if err := k.storeSchedule(next); err != nil {
		return ScheduleView{}, err
	}
	k.schedules[next.ID] = next
	k.Publish(Event{Type: "system", Data: map[string]any{"schedules": true}})
	return k.scheduleView(next), nil
}

// DeleteSchedule 删除一个定时任务。
func (k *Kernel) DeleteSchedule(ctx context.Context, by Actor, id string) error {
	if err := k.checkScheduleActor(by); err != nil {
		return err
	}
	k.schedMu.Lock()
	defer k.schedMu.Unlock()
	s, ok := k.schedules[id]
	if !ok {
		return ErrNotFound
	}
	if _, err := k.audit.Append(ctx, audit.Entry{Type: "schedule.deleted", Actor: by.Name, ActorKind: string(by.Kind), Entry: by.Entry,
		Message: "删除定时任务：" + s.Name, Command: s.Command, Detail: map[string]any{"schedule": id}}); err != nil {
		return fmt.Errorf("写审计失败，操作中止：%w", err)
	}
	if _, err := k.db.Exec("DELETE FROM schedules WHERE id = ?", id); err != nil {
		return err
	}
	k.db.Exec("DELETE FROM schedule_runs WHERE schedule = ?", id)
	delete(k.schedules, id)
	k.Publish(Event{Type: "system", Data: map[string]any{"schedules": true}})
	return nil
}

// ApproveSchedule 预先批准一个定时任务现在的内容（保存时已经批准过的不用再批；撤销过、或者等级后来变了的用它重新批）。
// 只有所有者能在网页上做，要当场验证过身份；批准绑定到内容摘要。approve 为 false 时是撤销批准（不需要验证）。
func (k *Kernel) ApproveSchedule(ctx context.Context, by Actor, id string, proof Proof, approve bool) (ScheduleView, error) {
	if err := k.checkScheduleActor(by); err != nil {
		return ScheduleView{}, err
	}
	k.schedMu.Lock()
	defer k.schedMu.Unlock()
	s, ok := k.schedules[id]
	if !ok {
		return ScheduleView{}, ErrNotFound
	}
	v := k.scheduleView(s)
	cp := *s
	entry := audit.Entry{Actor: by.Name, ActorKind: string(by.Kind), Entry: by.Entry, Command: s.Command, Level: v.Level.String(),
		Detail: map[string]any{"schedule": id, "cron": s.Cron, "tz": s.TZ, "hosts": s.Hosts, "digest": v.Digest}}
	if approve {
		if v.Problem != "" {
			return ScheduleView{}, errors.New(v.Problem)
		}
		if !k.schedulePrior(v.Level) {
			return ScheduleView{}, ErrSchedulePrior
		}
		if !proof.Reauthed {
			return ScheduleView{}, ErrReauth
		}
		if proof.Digest != v.Digest {
			return ScheduleView{}, ErrDigest
		}
		cp.Approved = &ScheduleApproval{Digest: v.Digest, By: by.Name, ByID: by.ID, At: time.Now().UTC(), DevBypass: proof.DevBypass}
		entry.Type, entry.Message, entry.Approver = "schedule.approved", "预先批准定时任务："+s.Name, by.Name
	} else {
		if s.Approved == nil {
			return v, nil
		}
		cp.Approved = nil
		entry.Type, entry.Message = "schedule.revoked", "撤销定时任务的预先批准："+s.Name
	}
	if _, err := k.audit.Append(ctx, entry); err != nil {
		return ScheduleView{}, fmt.Errorf("写审计失败，操作中止：%w", err)
	}
	if err := k.storeSchedule(&cp); err != nil {
		return ScheduleView{}, err
	}
	k.schedules[id] = &cp
	k.Publish(Event{Type: "system", Data: map[string]any{"schedules": true}})
	return k.scheduleView(&cp), nil
}

// SubmitScheduled 是定时任务触发时的入口：把任务里定死的内容照常提交。调用方只给出是哪个任务，内容不由它带进来。
// 上一次触发的请求还在等批准或执行中、或者手动点的那一次还在执行时，这一次跳过。
func (k *Kernel) SubmitScheduled(ctx context.Context, actor Actor, id string) (*Request, error) {
	if actor.Kind != System || actor.Entry != "schedule" || actor.CanApprove {
		return nil, ErrNotAllowed
	}
	k.schedMu.Lock()
	s, ok := k.schedules[id]
	if !ok {
		k.schedMu.Unlock()
		return nil, ErrNotFound
	}
	cp := *s
	k.schedMu.Unlock()
	if !cp.Enabled {
		return nil, ErrScheduleOff
	}
	now := time.Now().UTC()
	note := func(r *Request, err error) {
		k.schedMu.Lock()
		defer k.schedMu.Unlock()
		cur, ok := k.schedules[id]
		if !ok {
			return
		}
		cur.LastRun, cur.LastNote = &now, ""
		if r != nil {
			cur.LastRequest = r.ID
		}
		if err != nil {
			cur.LastNote = err.Error()
		}
		k.storeSchedule(cur)
		if err != nil && r == nil {
			k.missedScheduleRun(id, now, err)
		}
		k.pruneScheduleRuns(id)
		k.Publish(Event{Type: "system", Data: map[string]any{"schedules": true}})
	}
	busy := k.scheduleRunning(id) // 手动点的那一次正在执行也算
	if cp.LastRequest != "" {
		if prev, err := k.Get(cp.LastRequest); err == nil && !prev.State.terminal() {
			busy = prev.ID
		}
	}
	if busy != "" {
		k.audit.Append(ctx, audit.Entry{Type: "schedule.skipped", Actor: actor.Name, ActorKind: string(actor.Kind), Entry: actor.Entry,
			RequestID: busy, Message: "上一次触发的请求还没结束，这一次跳过：" + cp.Name, Detail: map[string]any{"schedule": id}})
		note(nil, ErrScheduleBusy)
		return nil, ErrScheduleBusy
	}
	r, err := k.submitCommand(ctx, actor, cp.commandSpec(), id)
	note(r, err)
	return r, err
}

// scheduleRelease 看一个刚提交的请求能不能按预先批准放行。能放行时返回依据（写进审计和批准记录）。
// 条件一个都不能少：请求是定时任务的入口提交的、等级能预先批准（L1、L2）、没有暂停，
// 而且这个任务有预先批准、批准的摘要和这次提交的内容算出来的一致。
func (k *Kernel) scheduleRelease(r *Request) (*ScheduleApproval, string, bool) {
	if r.Schedule == "" || r.Kind != "command" || r.Actor.Kind != System || r.Actor.Entry != "schedule" || !k.schedulePrior(r.Level) || k.paused.Load() {
		return nil, "", false
	}
	k.schedMu.Lock()
	defer k.schedMu.Unlock()
	s, ok := k.schedules[r.Schedule]
	if !ok || !s.Enabled || s.Approved == nil || s.Approved.Digest != scheduleDigest(s.Cron, s.TZ, r.Digest) {
		return nil, "", false
	}
	a := *s.Approved
	return &a, "定时任务“" + s.Name + "”的内容由 " + a.By + " 于 " + a.At.Format("2006-01-02 15:04") + " UTC 预先批准", true
}
