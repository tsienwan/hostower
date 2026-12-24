package gateway

import (
	"context"
	"database/sql"
	"net"
	"net/netip"
	"time"

	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/netcfg"
	"github.com/tsienwan/hostower/internal/notify"
)

// 有人从陌生地址登录主机：每 10 分钟用只读查询（netcfg.AcceptedCommand，L0）看一遍每台主机上 sshd 放行的登录，
// 出现以前没见过的来源就通知。同一个 /24（IPv6 /64）算同一个来源；第一次看到一台主机时，已有的来源都记成见过的。
// 面板自己连这台主机的来源（也就是经面板开的终端、执行的命令）直接记成见过的，不报。
// 来源记在 login_sources 表里，每台主机最多 500 个，180 天没再出现过的丢掉。
// 没有启用的通知渠道订阅“有人从新地址登录主机”时整个检查不做。

const (
	loginWatchFirst = 4 * time.Minute
	loginWatchEvery = 10 * time.Minute
	loginWindowMax  = 7 * 24 * time.Hour // 第一次、或者很久没看成时，最多往回看多久
	loginSourceMax  = 500
	loginSourceKeep = 180 * 24 * time.Hour
	loginNewFor     = 7 * 24 * time.Hour // 页面上“第一次出现”标多久
)

// loginWatchActor 是后台检查的发起人。它只做只读查询。
var loginWatchActor = kernel.Actor{ID: "system:login-watch", Name: "登录来源检查", Kind: kernel.System, Entry: "schedule"}

// RunLoginWatch 是登录来源检查的后台循环。
func (s *Server) RunLoginWatch(ctx context.Context) {
	t := time.NewTimer(loginWatchFirst)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if s.Notify != nil && s.Notify.Subscribed("host.login") {
			s.loginWatchOnce(ctx)
		}
		t.Reset(loginWatchEvery)
	}
}

func (s *Server) loginWatchOnce(ctx context.Context) {
	status := s.mcpStatus()
	for _, h := range s.Kernel.Inventory().Hosts() {
		if ctx.Err() != nil {
			return
		}
		if st := status[h.Name]; st.Known && !st.Online {
			continue
		}
		// 从上次看成的时候接着看，多看 15 分钟：主机的日志落盘会晚一点。
		now, since := time.Now(), s.loginChecked(ctx, h.Name)
		window := loginWindowMax
		if d := now.Sub(since) + 15*time.Minute; !since.IsZero() && d < window {
			window = d
		}
		out, _, err := s.Kernel.Query(ctx, loginWatchActor, h.Name, netcfg.AcceptedCommand(int(window/time.Minute)))
		if err != nil {
			continue // 连不上、暂停执行：下一轮从上次看成的时候接着看
		}
		fresh, err := s.noteLogins(ctx, h.Name, out, since, now)
		if err != nil {
			s.Log.Warn("记录登录来源失败", "host", h.Name, "err", err)
			continue
		}
		s.Notify.NewHostLogins(h.Name, s.loginViews(fresh))
	}
}

// loginChecked 返回一台主机上次看成是什么时候；还没看过时是零。
func (s *Server) loginChecked(ctx context.Context, host string) time.Time {
	var at int64
	if err := s.DB.QueryRowContext(ctx, "SELECT at FROM login_checks WHERE host = ?", host).Scan(&at); err != nil {
		return time.Time{}
	}
	return time.UnixMilli(at)
}

// noteLogins 把一次查询看到的来源记下来，返回以前没见过的登录。since 为零表示第一次看这台主机：全部记成见过的，不返回。
func (s *Server) noteLogins(ctx context.Context, host, out string, since, now time.Time) ([]netcfg.Accepted, error) {
	notBefore := time.Time{}
	if !since.IsZero() {
		notBefore = since.Add(-24 * time.Hour) // last 里是主机自己的时区，差不出一天
	}
	client, logins := netcfg.ParseAccepted(out, notBefore)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	known, err := loginSources(ctx, tx, host)
	if err != nil {
		return nil, err
	}
	var fresh []netcfg.Accepted
	added := map[string]bool{}
	note := func(ip netip.Addr, isNew bool) error {
		from := netcfg.SourceNet(ip)
		if src, ok := known[from]; ok {
			if now.Sub(src.last) < 24*time.Hour {
				return nil // 一天只更新一次，不每轮都写
			}
			src.last = now
			known[from] = src
			_, err := tx.ExecContext(ctx, "UPDATE login_sources SET last_seen = ? WHERE host = ? AND net = ?", now.UnixMilli(), host, from)
			return err
		}
		known[from] = loginSource{first: now, last: now, isNew: isNew}
		added[from] = isNew
		_, err := tx.ExecContext(ctx, "INSERT INTO login_sources (host, net, first_seen, last_seen, is_new) VALUES (?, ?, ?, ?, ?)", host, from, now.UnixMilli(), now.UnixMilli(), isNew)
		return err
	}
	if client.IsValid() {
		if err := note(client, false); err != nil {
			return nil, err
		}
	}
	for _, l := range logins {
		if err := note(l.From, !since.IsZero()); err != nil {
			return nil, err
		}
		if added[netcfg.SourceNet(l.From)] {
			fresh = append(fresh, l)
		}
	}
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{"INSERT INTO login_checks (host, at) VALUES (?, ?) ON CONFLICT(host) DO UPDATE SET at = excluded.at", []any{host, now.UnixMilli()}},
		{"DELETE FROM login_sources WHERE host = ? AND last_seen < ?", []any{host, now.Add(-loginSourceKeep).UnixMilli()}},
		{"DELETE FROM login_sources WHERE host = ? AND net NOT IN (SELECT net FROM login_sources WHERE host = ? ORDER BY last_seen DESC LIMIT ?)", []any{host, host, loginSourceMax}},
	} {
		if _, err := tx.ExecContext(ctx, q.sql, q.args...); err != nil {
			return nil, err
		}
	}
	return fresh, tx.Commit()
}

// loginSource 是一个来源网段。isNew 表示它是开始检查以后才第一次出现的。
type loginSource struct {
	first, last time.Time
	isNew       bool
}

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func loginSources(ctx context.Context, db querier, host string) (map[string]loginSource, error) {
	rows, err := db.QueryContext(ctx, "SELECT net, first_seen, last_seen, is_new FROM login_sources WHERE host = ?", host)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]loginSource{}
	for rows.Next() {
		var from string
		var first, last int64
		var src loginSource
		if err := rows.Scan(&from, &first, &last, &src.isNew); err != nil {
			return nil, err
		}
		src.first, src.last = time.UnixMilli(first), time.UnixMilli(last)
		out[from] = src
	}
	return out, rows.Err()
}

// loginViews 排成通知里的样子：来源是清单里别的主机时带上对外显示的名字，时间尽量换成面板的时区。
// 这个名字夹在来源那一栏里，通知统一换名（notify/alias.go）时认不出来，所以在这里就换好。
func (s *Server) loginViews(list []netcfg.Accepted) []notify.HostLogin {
	names := map[netip.Addr]string{}
	for _, h := range s.Kernel.Inventory().Hosts() {
		addr := h.Addr
		if host, _, err := net.SplitHostPort(addr); err == nil {
			addr = host
		}
		if a, err := netip.ParseAddr(addr); err == nil {
			names[a.Unmap()] = h.Name
		}
	}
	var out []notify.HostLogin
	for _, l := range list {
		v := notify.HostLogin{User: l.User, From: l.From.String(), Method: l.Method, At: l.At}
		if n := names[l.From]; n != "" {
			v.From += "（" + s.Aliases.Show(n) + "）"
		}
		if !l.Time.IsZero() {
			v.At = l.Time.Local().Format("2006-01-02 15:04:05")
		}
		out = append(out, v)
	}
	return out
}

// markNewLogins 在“登录记录”里标出最近 7 天才第一次出现的来源。
func (s *Server) markNewLogins(ctx context.Context, h inventory.Host, l *netcfg.Logins) {
	known, err := loginSources(ctx, s.DB, h.Name)
	if err != nil {
		s.Log.Warn("读取登录来源失败", "host", h.Name, "err", err)
		return
	}
	for i, r := range l.Recent {
		a, err := netip.ParseAddr(r.From)
		if err != nil || r.Panel {
			continue
		}
		src := known[netcfg.SourceNet(a)]
		l.Recent[i].New = src.isNew && time.Since(src.first) < loginNewFor
	}
}
