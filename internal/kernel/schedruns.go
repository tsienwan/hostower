package kernel

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// 定时任务的执行记录：每次触发、每次“马上跑一次”一行，跟着请求的状态更新；没提交成的（跳过、出错）也记一行。
// 只给页面显示用，不参与批准和触发的任何判断；要看完整的输出和依据，去看请求和审计。

// ErrScheduleRunning 是点“马上跑一次”时这个任务正在执行。
var ErrScheduleRunning = errors.New("这个任务正在执行，等它做完再跑")

// scheduleRunsKeep 是每个任务留多少条执行记录。
const scheduleRunsKeep = 20

// 没有提交成请求的两种情况。提交成了的，状态就是请求的状态。
const (
	runSkipped = "skipped" // 上一次还没结束，这一次跳过
	runError   = "error"   // 没提交成（比如主机没了）
)

// ScheduleRun 是一次执行。
type ScheduleRun struct {
	At      time.Time `json:"at"`
	State   string    `json:"state"`
	Request string    `json:"request,omitempty"`
	Manual  bool      `json:"manual,omitempty"` // 所有者点的“马上跑一次”
	Ms      int64     `json:"ms,omitempty"`     // 执行用了多久；没有执行的是 0
	Reason  string    `json:"reason,omitempty"` // 没成功的原因，只有一行
}

// ScheduleRuns 返回每个任务最近的执行，新的在前。
func (k *Kernel) ScheduleRuns(ctx context.Context) (map[string][]ScheduleRun, error) {
	rows, err := k.db.QueryContext(ctx, "SELECT schedule, at, state, COALESCE(request, ''), manual, ms, reason FROM schedule_runs ORDER BY id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]ScheduleRun{}
	for rows.Next() {
		var id, at string
		var r ScheduleRun
		if err := rows.Scan(&id, &at, &r.State, &r.Request, &r.Manual, &r.Ms, &r.Reason); err != nil {
			return nil, err
		}
		if r.At, err = time.Parse(time.RFC3339Nano, at); err == nil && len(out[id]) < scheduleRunsKeep {
			out[id] = append(out[id], r)
		}
	}
	return out, rows.Err()
}

// saveScheduleRun 把定时任务的请求现在的状态记进执行记录。请求每次写回数据库时调用（见 save）。
func (k *Kernel) saveScheduleRun(r *Request) {
	var ms int64
	reason := ""
	if r.State.terminal() {
		reason = clipLine(r.FailureReason(), 200)
		if (r.State == StateDone || r.State == StateFailed || r.State == StateInterrupted) && r.FinishedAt != nil {
			from := r.CreatedAt
			if r.DecidedAt != nil {
				from = *r.DecidedAt
			}
			ms = max(1, r.FinishedAt.Sub(from).Milliseconds())
		}
	}
	k.db.Exec(`INSERT INTO schedule_runs (schedule, at, state, request, manual, ms, reason) VALUES (?,?,?,?,?,?,?)
		ON CONFLICT(request) DO UPDATE SET state=excluded.state, ms=excluded.ms, reason=excluded.reason`,
		r.Schedule, r.CreatedAt.UTC().Format(time.RFC3339Nano), string(r.State), r.ID, r.Actor.Kind == Human, ms, reason)
}

// missedScheduleRun 记下一次没提交成的触发。
func (k *Kernel) missedScheduleRun(id string, at time.Time, cause error) {
	state := runError
	if errors.Is(cause, ErrScheduleBusy) {
		state = runSkipped
	}
	k.db.Exec("INSERT INTO schedule_runs (schedule, at, state, manual, ms, reason) VALUES (?,?,?,0,0,?)",
		id, at.UTC().Format(time.RFC3339Nano), state, clipLine(cause.Error(), 200))
}

func (k *Kernel) pruneScheduleRuns(id string) {
	k.db.Exec("DELETE FROM schedule_runs WHERE schedule = ? AND id NOT IN (SELECT id FROM schedule_runs WHERE schedule = ? ORDER BY id DESC LIMIT ?)", id, id, scheduleRunsKeep)
}

// scheduleRunning 返回这个任务正在执行的那个请求（到点触发的或者手动点的），没有就是空。
func (k *Kernel) scheduleRunning(id string) string {
	k.mu.Lock()
	defer k.mu.Unlock()
	for _, r := range k.reqs {
		if r.Schedule == id && r.State == StateRunning {
			return r.ID
		}
	}
	return ""
}

// SubmitScheduleNow 是“马上跑一次”：所有者在网页上点了，就把任务里定死的内容照常提交一次，内容不由调用方带进来。
// 发起人是点的那个人，不是定时任务的系统身份：它是一次普通的人发起的请求，照常判级、照常要人批准，
// 任务的预先批准只管到点触发的，不作用在它上面（见 scheduleRelease）。停用的任务也能跑，用来先试一次。
func (k *Kernel) SubmitScheduleNow(ctx context.Context, by Actor, id string) (*Request, error) {
	if err := k.checkScheduleActor(by); err != nil {
		return nil, err
	}
	k.schedMu.Lock()
	s, ok := k.schedules[id]
	if !ok {
		k.schedMu.Unlock()
		return nil, ErrNotFound
	}
	cp := *s
	k.schedMu.Unlock()
	if k.scheduleRunning(id) != "" {
		return nil, ErrScheduleRunning
	}
	spec := cp.commandSpec()
	spec.Intent = "马上跑一次定时任务：" + cp.Name
	r, err := k.submitCommand(ctx, by, spec, id)
	if err == nil {
		k.pruneScheduleRuns(id)
		k.Publish(Event{Type: "system", Data: map[string]any{"schedules": true}})
	}
	return r, err
}

// FailureReason 从一个没成功的请求里挑出一行原因：执行的错误、命令自己说的那一行（“hostower: …”），没有就取输出的最后一行。
// 成功的和还没结束的返回空。
func (r *Request) FailureReason() string {
	switch r.State {
	case StateDone, StatePending, StateRunning:
		return ""
	case StateDenied:
		return strings.TrimSpace("被拒绝 " + r.DenyReason)
	case StateExpired:
		return "没有人批准，已过期"
	case StateCancelled:
		return "被取消"
	case StateInterrupted:
		return "面板重启，中断了"
	}
	for _, t := range r.Targets {
		if t.State != "failed" && t.State != "error" {
			continue
		}
		if t.Error != "" {
			line, _, _ := strings.Cut(t.Error, "\n")
			return Redact(line)
		}
		lines := strings.Split(strings.TrimSpace(t.Output), "\n")
		for _, l := range lines {
			if l, ok := strings.CutPrefix(strings.TrimSpace(l), "hostower: "); ok {
				return Redact(l)
			}
		}
		if last := strings.TrimSpace(lines[len(lines)-1]); last != "" {
			return Redact(last)
		}
		if t.ExitCode != nil {
			return fmt.Sprintf("退出码 %d", *t.ExitCode)
		}
	}
	return ""
}

// clipLine 截到 n 个字符以内。
func clipLine(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
