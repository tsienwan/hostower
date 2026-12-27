package kernel

import (
	"context"
	"crypto/subtle"
	"fmt"
	"strconv"
	"time"

	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

// AppApproval 是所有者在批量核对时看到的一份请求。目标、身份、等级只读内核的记录。
type AppApproval struct {
	ID     string `json:"id"`
	Digest string `json:"digest"`
}

const MaxAppApprovals = 50

// ApproveAppUpdates 对一次选定的整批应用自动更新做一次决定。只要有一项失效，整批都不启动。
// 一次验证只用于这批确定的摘要。原请求各自保留自己的审批记录、执行结果和取消入口。
func (k *Kernel) ApproveAppUpdates(ctx context.Context, items []AppApproval, by Actor, proof Proof) ([]*Request, error) {
	deny := func(err error) ([]*Request, error) {
		k.audit.Append(ctx, audit.Entry{Type: "approval.refused", Actor: by.Name, ActorKind: string(by.Kind),
			Entry: by.Entry, Message: err.Error(), Detail: map[string]any{"appUpdates": len(items)}})
		return nil, err
	}
	if by.Kind != Human || by.Entry != "web" || !by.CanApprove || by.MaxLevel < risk.L3 || len(items) == 0 || len(items) > MaxAppApprovals {
		return deny(ErrNotAllowed)
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.paused.Load() {
		return nil, ErrPaused
	}

	instances := make(map[[2]string]bool)
	hosts := make(map[string]bool)
	reqs := make([]*Request, 0, len(items))
	level := risk.L1
	for _, item := range items {
		r := k.reqs[item.ID]
		switch {
		case r == nil:
			return nil, ErrNotFound
		case r.State != StatePending:
			return nil, ErrNotPending
		case (r.Level != risk.L1 && r.Level != risk.L2) || !k.validAppUpdates(r):
			return deny(ErrNotAllowed)
		case r.ExpiresAt == nil || !time.Now().Before(*r.ExpiresAt):
			k.expire(r)
			return nil, ErrExpired
		case subtle.ConstantTimeCompare([]byte(item.Digest), []byte(r.Digest)) != 1:
			return deny(ErrDigest)
		}
		reqs = append(reqs, r)
		level = risk.Max(level, r.Level)
		// 同一请求被重复勾选，或同一实例的不同版本同时待批，都不能在一批里执行两次。
		for _, u := range r.appUpdates {
			key := [2]string{u.Host, u.Instance}
			if instances[key] {
				return deny(ErrNotAllowed)
			}
			instances[key], hosts[u.Host] = true, true
		}
	}
	if level == risk.L2 {
		if !proof.Reauthed {
			return deny(ErrReauth)
		}
		confirm := strconv.Itoa(len(hosts))
		if len(hosts) == 1 {
			confirm = reqs[0].Targets[0].Host
		}
		if proof.Typed != confirm {
			return deny(ErrConfirm)
		}
	}

	// 单条审计一次写入所有编号及其摘要，避免部分写入时留下已经批准的假象。
	reauth := proof.Reauthed && !proof.DevBypass
	if _, err := k.audit.Append(ctx, audit.Entry{
		Type: "approval.granted", Actor: reqs[0].Actor.Name, ActorKind: string(System), Approver: by.Name,
		Entry: by.Entry, Level: level.String(),
		Detail: map[string]any{"items": items, "reauth": reauth, "devBypass": proof.DevBypass},
	}); err != nil {
		return nil, fmt.Errorf("写审计失败，操作中止：%w", err)
	}
	now := time.Now()
	for i, r := range reqs {
		r.DecidedAt = &now
		r.Approvals = append(r.Approvals, Approval{By: by.Name, ByID: by.ID, At: now, Reauth: reauth, DevBypass: proof.DevBypass})
		k.start(r)
		reqs[i] = clone(r, false)
	}
	return reqs, nil
}

// matchesAppHost 以实际交给执行器的清单快照为准，核对这台主机上的所有实例。
func (r *Request) matchesAppHost(host, scope string) bool {
	found := false
	for _, u := range r.appUpdates {
		if u.Host == host {
			if u.HostScope != scope {
				return false
			}
			found = true
		}
	}
	return found
}

// acquireAppHost 让不同请求里的同一台主机串行更新，避免多个备份和容器重建相互干扰。
// 等待不占用内核锁，暂停或取消请求时可以立即退出。
func (k *Kernel) acquireAppHost(ctx context.Context, host string) func() {
	for {
		k.mu.Lock()
		if ctx.Err() != nil {
			k.mu.Unlock()
			return nil
		}
		done := k.appRuns[host]
		if done == nil {
			done = make(chan struct{})
			k.appRuns[host] = done
			k.mu.Unlock()
			return func() {
				k.mu.Lock()
				defer k.mu.Unlock()
				if k.appRuns[host] == done {
					delete(k.appRuns, host)
					close(done)
				}
			}
		}
		k.mu.Unlock()
		select {
		case <-done:
		case <-ctx.Done():
			return nil
		}
	}
}
