package gateway

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"github.com/tsienwan/hostower/internal/agentbin"
	"github.com/tsienwan/hostower/internal/executor"
	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/metrics"
)

// 面板更新以后，装过增强采集程序的主机上还是旧版本：自动发起“更新到面板自带的这一版”的请求，等人批准。
// 和应用自动更新一样，它只发起、不批准——L1 以上的请求总要有人批准，这条由内核保证。
// 同处理器架构的主机并成一个请求，批准一次就全部更新。每台主机的每个版本只发起一次：
// 还在等批准或执行中就不再提交；被人拒绝过就不再提交；过期、失败的隔一天再提交。

const (
	agentAutoStateKey = "agent.autoupdate.state"
	// 启动后等采样器连上各台主机、读到采集程序的版本再查。
	agentAutoFirst = 3 * time.Minute
	// 之后定期再看：面板更新时不在线的主机，上线以后也能补上。
	agentAutoEvery = 6 * time.Hour
)

// agentAutoActor 是自动发起更新时的发起人。它只能发起，不能批准。
var agentAutoActor = kernel.Actor{ID: "system:agent-updates", Name: "增强采集自动更新", Kind: kernel.System, Entry: "schedule"}

func (s *Server) loadAgentAuto() {
	s.agentAuto = &appAuto{sent: map[string]appAutoSent{}}
	if s.DB == nil {
		return
	}
	var v string
	if s.DB.QueryRow("SELECT value FROM settings WHERE key = ?", agentAutoStateKey).Scan(&v) == nil {
		json.Unmarshal([]byte(v), &s.agentAuto.sent)
	}
}

// RunAgentUpdates 是后台循环：启动后三分钟查一次，之后每 6 小时查一次。
// 所有者打开“增强采集自动更新”时（内核发出 agentAuto 事件）马上再查一次。
// 发起的请求能不能免批准执行由内核决定（kernel/agentauto.go），这里只管提出。
func (s *Server) RunAgentUpdates(ctx context.Context) {
	t := time.NewTimer(agentAutoFirst)
	defer t.Stop()
	events, cancel := s.Kernel.Subscribe()
	defer cancel()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case ev := <-events:
			if d, _ := ev.Data.(map[string]any); ev.Type != "system" || d["agentAuto"] != true {
				continue
			}
			t.Stop()
		}
		if n, err := s.agentUpdateCheck(ctx, time.Now()); err != nil {
			s.Log.Warn("增强采集自动更新检查失败", "err", err)
		} else if n > 0 {
			s.Log.Info("已发起增强采集程序的更新请求", "requests", n, "auto", s.Kernel.AgentAuto().On)
		}
		t.Reset(agentAutoEvery)
	}
}

// outdatedAgents 列出在线、装着别的版本采集程序的主机（按名字排序）。模拟主机装不了采集程序，跳过。
// 开发构建没有正式的版本号，不发起。
func outdatedAgents(hosts []inventory.Host, all map[string]metrics.Status, version string) []string {
	if version == "" || version == "dev" {
		return nil
	}
	var out []string
	for _, h := range hosts {
		st, ok := all[h.Name]
		if !ok || !st.Online || st.Agent == "" || st.Agent == version || h.Executor == "sim" {
			continue
		}
		out = append(out, h.Name)
	}
	sort.Strings(out)
	return out
}

// agentUpdateCheck 查一遍，发起需要的更新请求，返回提交了几个。
func (s *Server) agentUpdateCheck(ctx context.Context, now time.Time) (int, error) {
	aa := s.agentAuto
	if aa == nil {
		return 0, nil
	}
	aa.mu.Lock()
	if aa.running {
		aa.mu.Unlock()
		return 0, nil
	}
	aa.running = true
	aa.mu.Unlock()
	defer func() {
		aa.mu.Lock()
		aa.running = false
		raw, _ := json.Marshal(aa.sent)
		aa.mu.Unlock()
		s.saveSetting(agentAutoStateKey, string(raw))
	}()

	groups := map[string][]string{} // 架构 → 主机
	keys := map[string]string{}     // 主机 → 记录用的键
	if s.Sampler == nil {
		return 0, nil
	}
	for _, h := range outdatedAgents(s.Kernel.Inventory().Hosts(), s.Sampler.All(false), s.Version) {
		key := h + "@" + s.Version
		aa.mu.Lock()
		send := aa.shouldSend(s.Kernel, key, now)
		aa.mu.Unlock()
		if !send {
			continue
		}
		out, code, err := s.Kernel.Query(ctx, agentAutoActor, h, "uname -m")
		if err != nil || code != 0 {
			continue // 这一轮读不到就下一轮再说
		}
		arch := agentbin.Arch(out)
		if arch == "" {
			continue
		}
		if _, _, ok := agentbin.Get(arch); !ok {
			continue
		}
		groups[arch] = append(groups[arch], h)
		keys[h] = key
	}
	archs := make([]string, 0, len(groups))
	for a := range groups {
		archs = append(archs, a)
	}
	sort.Strings(archs)
	n := 0
	var firstErr error
	for _, arch := range archs {
		hosts := groups[arch]
		input, err := s.stageAgent(arch, arch)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		spec := kernel.CommandSpec{Hosts: hosts, Commands: map[string]string{}, Input: input,
			Intent: "把增强采集程序更新到 " + s.Version + "（" + strings.Join(hosts, "、") + "，linux/" + arch + "）"}
		for _, h := range hosts {
			spec.Commands[h] = executor.AgentUpdateCommand
		}
		req, err := s.Kernel.SubmitCommand(ctx, agentAutoActor, spec)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		n++
		aa.mu.Lock()
		for _, h := range hosts {
			aa.sent[keys[h]] = appAutoSent{Req: req.ID, At: now}
		}
		aa.mu.Unlock()
	}
	return n, firstErr
}
