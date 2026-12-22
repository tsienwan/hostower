package kernel

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

// 分步请求：若干步按顺序执行，每一步是某台主机上的一条命令，可以带一条回滚命令。
// 一步失败就停，然后把已经开始过的步骤的回滚命令倒着执行一遍。
//
// 它和普通命令走同一条路（提交 → 判级 → 审批 → start → 执行器 → 审计），只是执行的顺序不同：
// 每一步、每一条回滚命令都照常判级，一起取最高；整个请求只批准一次，摘要覆盖全部步骤。
// 步骤在提交时全部定死——执行过程中不会根据结果换命令、跳步骤或加步骤。

const (
	// MaxPlanSteps 是一个分步请求最多的步数。
	MaxPlanSteps = 20
	// MaxStepTimeout 是单独一步能声明的最长超时（搬数据这类步骤会超过默认的命令超时）。
	MaxStepTimeout = 6 * time.Hour
	// MaxStepRelay 是从前面一步的输出送进后面一步标准输入的上限：只够传一行公钥这样的小东西。
	MaxStepRelay = 4 << 10
	// undoTimeout 是一条回滚命令的超时；这一步自己声明了更长的超时，回滚也用那个（搬过去要多久，搬回来也要多久）。
	undoTimeout = 10 * time.Minute
)

// PlanStep 是分步请求里的一步。
type PlanStep struct {
	Title   string // 这一步是做什么的（给人看）
	Host    string
	Command string
	// Undo 是回滚命令：这一步开始执行之后，只要整个请求没有全部成功，就会执行它。所以它必须能重复执行。
	Undo string
	// Timeout 是这一步自己的超时；零表示用默认的命令超时，最长 MaxStepTimeout。
	Timeout time.Duration
	// Input 是只送给这一步标准输入的凭据（只有引用）。
	Input *Input
	// StdinFrom 非零表示把前面第几步（从 1 开始）的输出送进这一步的标准输入，最多 MaxStepRelay 字节。
	// 收的那条命令要自己检查内容的格式。
	StdinFrom int
}

// PlanSpec 是一次分步请求。
type PlanSpec struct {
	Steps    []PlanStep
	Intent   string
	Snippet  string     // 来源及版本，仅用于留痕
	Declared risk.Level // 提交时声明的等级，只参与取最高
}

// SubmitPlan 是分步请求进入内核的入口。
func (k *Kernel) SubmitPlan(ctx context.Context, actor Actor, spec PlanSpec) (*Request, error) {
	if err := k.refusePaused(ctx, actor, "提交分步请求"); err != nil {
		return nil, err
	}
	if len(spec.Steps) == 0 {
		return nil, errors.New("分步请求里没有步骤")
	}
	if len(spec.Steps) > MaxPlanSteps {
		return nil, fmt.Errorf("分步请求最多 %d 步", MaxPlanSteps)
	}
	inv := k.Inventory()
	r := &Request{
		ID: newID(), Kind: "plan", Intent: spec.Intent, Actor: actor,
		Snippet: spec.Snippet, Declared: spec.Declared, CreatedAt: time.Now(),
	}
	var parts []string
	for i, st := range spec.Steps {
		n := i + 1
		h, ok := inv.Host(st.Host)
		if !ok {
			return nil, fmt.Errorf("主机 %s 不存在", st.Host)
		}
		if strings.TrimSpace(st.Command) == "" {
			return nil, fmt.Errorf("第 %d 步没有要执行的命令", n)
		}
		if st.Timeout < 0 || st.Timeout > MaxStepTimeout {
			return nil, fmt.Errorf("第 %d 步的超时不能超过 %s", n, MaxStepTimeout)
		}
		if st.StdinFrom < 0 || st.StdinFrom >= n {
			return nil, fmt.Errorf("第 %d 步的输入只能来自它前面的步骤", n)
		}
		if st.StdinFrom > 0 && st.Input != nil {
			return nil, fmt.Errorf("第 %d 步的标准输入只能有一个来源", n)
		}
		lvl, fs := k.Assess(h, st.Command, spec.Declared)
		if st.Undo != "" {
			// 回滚命令和正常步骤一样判级，一起取最高。
			ul, ufs := k.Assess(h, st.Undo, spec.Declared)
			lvl = risk.Max(lvl, ul)
			fs = append(fs, ufs...)
		}
		r.Targets = append(r.Targets, &Target{
			Host: st.Host, Sensitivity: h.Sensitivity, Command: st.Command, Level: lvl, Findings: fs, State: "waiting",
			Step: n, Title: st.Title, Undo: st.Undo, TimeoutSec: int(st.Timeout / time.Second), Input: st.Input, StdinFrom: st.StdinFrom,
		})
		r.Level = risk.Max(r.Level, lvl)
		parts = append(parts, st.Host, st.Command, st.Undo, strconv.Itoa(int(st.Timeout/time.Second)), st.Input.identity(), strconv.Itoa(st.StdinFrom))
	}
	r.Digest = digest(r.Kind, parts...)
	return k.admit(ctx, r)
}

// stepInput 返回分步请求里一步的标准输入；没有就返回 nil。
func (k *Kernel) stepInput(r *Request, t *Target) (io.ReadCloser, error) {
	if t.Input != nil {
		return k.openInput(t.Input)
	}
	if t.StdinFrom <= 0 {
		return nil, nil
	}
	if t.StdinFrom >= t.Step || t.StdinFrom > len(r.Targets) {
		return nil, errors.New("这一步的输入来源不对")
	}
	k.mu.Lock()
	src := r.Targets[t.StdinFrom-1]
	out, state, total, truncated := src.Output, src.State, src.OutputBytes, src.Truncated
	k.mu.Unlock()
	if state != "ok" {
		return nil, fmt.Errorf("第 %d 步没有成功，它的输出不能用", t.StdinFrom)
	}
	if truncated || total > MaxStepRelay || len(out) > MaxStepRelay {
		return nil, fmt.Errorf("第 %d 步的输出超过 %d 字节，不能送进这一步", t.StdinFrom, MaxStepRelay)
	}
	return io.NopCloser(strings.NewReader(out)), nil
}

// runPlan 按顺序执行分步请求；有一步失败（或被取消）就倒着回滚。
func (k *Kernel) runPlan(ctx context.Context, r *Request) {
	defer func() {
		k.mu.Lock()
		if cancel, ok := k.cancels[r.ID]; ok {
			cancel()
			delete(k.cancels, r.ID)
		}
		k.mu.Unlock()
	}()

	last, failed := -1, false
	for i, t := range r.Targets {
		if ctx.Err() != nil || k.paused.Load() {
			failed = true
			break
		}
		last = i
		if !k.runTarget(ctx, r, t) {
			failed = true
			break
		}
	}
	undone := 0
	// 暂停的意思是“什么都不再执行”，回滚命令也不执行：停在这里，等人决定怎么办。
	if failed && !k.paused.Load() {
		for i := last; i >= 0; i-- {
			if k.paused.Load() {
				break
			}
			if t := r.Targets[i]; t.Undo != "" {
				k.runUndo(r, t)
				undone++
			}
		}
	}

	k.mu.Lock()
	defer k.mu.Unlock()
	okN, failN, skipN := 0, 0, 0
	for _, t := range r.Targets {
		switch t.State {
		case "ok":
			okN++
		case "skipped", "waiting":
			t.State = "skipped"
			skipN++
		default:
			failN++
		}
	}
	now := time.Now()
	r.FinishedAt = &now
	switch {
	case ctx.Err() != nil:
		r.State = StateCancelled
	case failed:
		r.State = StateFailed
	default:
		r.State = StateDone
	}
	if _, err := k.audit.Append(context.Background(), audit.Entry{Type: "exec.finished", Actor: r.Actor.Name, RequestID: r.ID, Parent: r.AuditSeq,
		Level: r.Level.String(), Detail: map[string]any{"ok": okN, "failed": failN, "skipped": skipN, "undone": undone, "state": r.State}}); err != nil {
		slog.Error("写审计失败：分步请求的结果没有记下来", "request", r.ID, "err", err)
	}
	k.changed(r)
}

// runUndo 执行一步的回滚命令，并写一条审计记录。
// 它不用请求的上下文：请求被取消时也要把已经做了的收拾回去。
func (k *Kernel) runUndo(r *Request, t *Target) {
	k.mu.Lock()
	t.UndoState = "running"
	k.Publish(Event{Type: "request", Data: clone(r, false)})
	k.mu.Unlock()

	var (
		code int
		err  error
	)
	h, ok := k.Inventory().Host(t.Host)
	ex := k.execs[h.Executor]
	switch {
	case !ok:
		err = fmt.Errorf("主机 %s 已不在清单里", t.Host)
	case ex == nil:
		err = fmt.Errorf("执行器 %q 不可用", h.Executor)
	default:
		timeout := max(undoTimeout, time.Duration(t.TimeoutSec)*time.Second)
		cctx, cancel := context.WithTimeout(context.Background(), timeout)
		code, err = ex.Exec(cctx, h, t.Undo, &capture{k: k, r: r, t: t, max: k.cfg.MaxOutput, undo: true})
		if errors.Is(cctx.Err(), context.DeadlineExceeded) {
			err = fmt.Errorf("超过 %s 未结束，已终止", timeout)
		}
		cancel()
	}

	k.mu.Lock()
	switch {
	case err != nil:
		t.UndoState, t.UndoError = "error", err.Error()
	case code != 0:
		t.UndoState = "failed"
	default:
		t.UndoState = "ok"
	}
	summary := Summarize(t.UndoOutput)
	k.mu.Unlock()

	entry := audit.Entry{
		Type: "exec.undo", Actor: r.Actor.Name, ActorKind: string(r.Actor.Kind), Entry: r.Actor.Entry,
		RequestID: r.ID, Parent: r.AuditSeq, Host: t.Host, Intent: r.Intent, Command: t.Undo,
		Level: t.Level.String(), Output: summary, Snippet: r.Snippet,
		Detail: map[string]any{"step": t.Step, "title": t.Title},
	}
	if len(r.Approvals) > 0 {
		entry.Approver = r.Approvals[len(r.Approvals)-1].By
	}
	if err != nil {
		entry.Message = err.Error()
	} else {
		entry.ExitCode = &code
	}
	if _, aerr := k.audit.Append(context.Background(), entry); aerr != nil {
		slog.Error("写审计失败：一次回滚没有记下来", "request", r.ID, "host", t.Host, "err", aerr)
	}

	k.mu.Lock()
	k.changed(r)
	k.mu.Unlock()
}
