package gateway

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/tsienwan/hostower/internal/hostmaint"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/netcfg"
	"github.com/tsienwan/hostower/internal/seccheck"
)

// 安全体检：四段只读查询（L0），结论由 internal/seccheck 给。
//
// 主机页打开时现查。总览只提示有要紧项的主机，用的是内存里记着的结果：有人看总览、而某台主机的结果超过一天时，
// 才在后台重新查一遍。没人看就不查；面板重启后从头查。

const (
	checkupEvery  = 24 * time.Hour
	checkupRetry  = time.Hour // 没查成（离线、暂停执行）隔多久再试
	checkupAtOnce = 3
)

// checkupActor 是后台体检的发起人。它只做只读查询。
var checkupActor = kernel.Actor{ID: "system:checkup", Name: "安全体检", Kind: kernel.System, Entry: "schedule"}

type checkups struct {
	mu      sync.Mutex
	reports map[string]seccheck.Report
	next    map[string]time.Time // 最早什么时候再在后台查
	running bool
}

func (c *checkups) put(host string, r seccheck.Report) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.reports == nil {
		c.reports = map[string]seccheck.Report{}
	}
	c.reports[host] = r
	c.setNext(host, checkupEvery)
}

// forget 忘掉一台删除了的主机。
func (c *checkups) forget(host string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.reports, host)
	delete(c.next, host)
}

// setNext 在持有锁时调用。
func (c *checkups) setNext(host string, d time.Duration) {
	if c.next == nil {
		c.next = map[string]time.Time{}
	}
	c.next[host] = time.Now().Add(d)
}

// checkup 查一台主机。几段查询一起跑，等最慢的那个。
func (s *Server) checkup(ctx context.Context, a kernel.Actor, host string) (seccheck.Report, error) {
	h, ok := s.Kernel.Inventory().Host(host)
	if !ok {
		return seccheck.Report{}, kernel.ErrNotFound
	}
	cmds := []string{netcfg.DetectCommand, netcfg.LoginsCommand, hostmaint.StatusCommand, seccheck.Command}
	out, errs := make([]string, len(cmds)), make([]error, len(cmds))
	var wg sync.WaitGroup
	for i, c := range cmds {
		wg.Go(func() { out[i], _, errs[i] = s.Kernel.Query(ctx, a, host, c) })
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return seccheck.Report{}, err
		}
	}
	r := seccheck.Build(seccheck.Input{Net: netcfg.Parse(out[0], sshPortOf(h)), Logins: netcfg.ParseLogins(out[1]), Maint: hostmaint.Parse(out[2]), Extra: out[3]}, time.Now())
	s.checkups.put(host, r)
	return r, nil
}

func (s *Server) hostCheckup(w http.ResponseWriter, r *http.Request) {
	rep, err := s.checkup(r.Context(), actor(sessionOf(r)), r.PathValue("name"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, rep)
}

type checkupAlert struct {
	Host  string          `json:"host"`
	Items []seccheck.Item `json:"items"`
}

// listCheckups 给总览用：有要紧项的主机，和后台还在不在查（页面隔一会儿再问一次）。
func (s *Server) listCheckups(w http.ResponseWriter, r *http.Request) {
	due := s.checkupsDue()
	if len(due) > 0 {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 10*time.Minute)
		go func() {
			defer cancel()
			s.runCheckups(ctx, due)
		}()
	}
	out := []checkupAlert{}
	s.checkups.mu.Lock()
	defer s.checkups.mu.Unlock()
	for _, h := range s.Kernel.Inventory().Hosts() {
		if c := s.checkups.reports[h.Name].Crit(); len(c) > 0 {
			out = append(out, checkupAlert{Host: h.Name, Items: c})
		}
	}
	writeJSON(w, 200, map[string]any{"hosts": out, "checking": s.checkups.running})
}

// checkupsDue 返回该重新查的主机，并标上“在查了”；已经有一轮在跑就返回空。
func (s *Server) checkupsDue() []string {
	s.checkups.mu.Lock()
	defer s.checkups.mu.Unlock()
	if s.checkups.running || s.Kernel.Paused() {
		return nil
	}
	var due []string
	for _, h := range s.Kernel.Inventory().Hosts() {
		if time.Now().After(s.checkups.next[h.Name]) {
			due = append(due, h.Name)
		}
	}
	s.checkups.running = len(due) > 0
	return due
}

func (s *Server) runCheckups(ctx context.Context, hosts []string) {
	sem := make(chan struct{}, checkupAtOnce)
	var wg sync.WaitGroup
	for _, h := range hosts {
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			if _, err := s.checkup(ctx, checkupActor, h); err != nil {
				s.checkups.mu.Lock()
				s.checkups.setNext(h, checkupRetry)
				s.checkups.mu.Unlock()
			}
		})
	}
	wg.Wait()
	s.checkups.mu.Lock()
	s.checkups.running = false
	s.checkups.mu.Unlock()
}
