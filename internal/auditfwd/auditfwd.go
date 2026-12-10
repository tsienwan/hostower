// Package auditfwd 把审计记录的副本发到面板之外：一个 syslog 接收端，或者一个 Webhook。
//
// 面板被攻破后，数据库和数据目录里的副本都在攻击者手里；发到别的机器上的那一份他改不了。
//
// 它只读审计：挂在审计的“外部副本”上被叫醒，然后按序号从数据库里读出还没发的记录，原样（带哈希）发出去。
// 它不参与审计的写入，没有路径能改或删审计记录；发不出去不影响任何操作，只是攒着，接收端恢复后按顺序补发。
// 发到哪一条记在设置里（audit.forward.cursor），重启后接着发；同一条可能发两次，接收端按 seq 去重。
package auditfwd

import (
	"bytes"
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/secrets"
)

const (
	configKey = "audit.forward"
	cursorKey = "audit.forward.cursor"
	// TokenName 是 Webhook 令牌在凭据库里的名字（系统保留，不出现在凭据列表里，主机凭据不能引用）。
	TokenName = "audit/forward-token"

	batchSize = 50
	// udpMax 是 UDP 一条消息的上限：超过的只发序号和哈希，完整内容留在面板里。
	udpMax = 8000
)

// Config 是外发的设置。Kind 为空表示没开。
type Config struct {
	Kind  string `json:"kind"`  // "" | syslog | webhook
	Proto string `json:"proto"` // syslog：udp | tcp | tls
	Addr  string `json:"addr"`  // syslog：主机:端口
	URL   string `json:"url"`   // webhook：http(s) 地址
}

// Status 是外发的现状。
type Status struct {
	Config
	HasToken  bool   `json:"hasToken"`
	Pending   int64  `json:"pending"`   // 还没发出去的条数
	LastOK    string `json:"lastOk"`    // 最近一次发成功的时间
	LastError string `json:"lastError"` // 最近一次失败的原因（发成功后清空）
	LastErrAt string `json:"lastErrorAt"`
}

var addrRe = regexp.MustCompile(`^[A-Za-z0-9._:\[\]-]{1,253}$`)

// Validate 检查设置，并把它整理成规范的写法。
func (c Config) Validate() (Config, error) {
	switch c.Kind {
	case "":
		return Config{}, nil
	case "syslog":
		if c.Proto != "udp" && c.Proto != "tcp" && c.Proto != "tls" {
			return c, errors.New("syslog 的传输方式只能是 udp、tcp 或 tls")
		}
		host, port, err := net.SplitHostPort(c.Addr)
		p, perr := strconv.Atoi(port)
		if err != nil || host == "" || !addrRe.MatchString(c.Addr) || perr != nil || p < 1 || p > 65535 {
			return c, errors.New("syslog 地址要写成 主机:端口，比如 logs.example.com:6514")
		}
		return Config{Kind: "syslog", Proto: c.Proto, Addr: c.Addr}, nil
	case "webhook":
		u, err := url.Parse(c.URL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || u.Fragment != "" || len(c.URL) > 2000 {
			return c, errors.New("Webhook 地址要以 http:// 或 https:// 开头，不能带用户名和密码")
		}
		return Config{Kind: "webhook", URL: u.String()}, nil
	}
	return c, errors.New("不认识的外发方式")
}

// Target 是写进审计和日志里的目的地：只有主机部分，地址里可能带着的路径和参数不出现。
func (c Config) Target() string {
	switch c.Kind {
	case "syslog":
		return "syslog+" + c.Proto + "://" + c.Addr
	case "webhook":
		if u, err := url.Parse(c.URL); err == nil {
			return u.Scheme + "://" + u.Host
		}
	}
	return ""
}

// Forwarder 是外发器。它实现 audit.Sink，但 Write 只是叫醒后台的发送循环，不会拖住审计。
type Forwarder struct {
	db      *sql.DB
	alog    *audit.Log
	secrets *secrets.Store
	log     *slog.Logger
	wake    chan struct{}
	// Hostname 写进 syslog 消息的主机名一栏。
	Hostname string

	mu     sync.Mutex
	status Status
	conn   net.Conn // syslog 的 tcp / tls 连接，坏了就重连
	client *http.Client
}

// New 建一个外发器。Attach 之后才能读审计。
func New(db *sql.DB, sec *secrets.Store, log *slog.Logger) *Forwarder {
	return &Forwarder{db: db, secrets: sec, log: log, wake: make(chan struct{}, 1), Hostname: "hostower",
		client: &http.Client{Timeout: 15 * time.Second,
			// 不跟着跳转走：记录只发给所有者填的那个地址。
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// Attach 交给它读审计用的句柄（审计日志要先带着它这个外部副本打开，所以分两步）。
func (f *Forwarder) Attach(l *audit.Log) { f.alog = l }

// Write 是 audit.Sink：有新记录了。只叫醒发送循环。
func (f *Forwarder) Write(audit.Record) error {
	select {
	case f.wake <- struct{}{}:
	default:
	}
	return nil
}

func (f *Forwarder) setting(key string) string {
	var v string
	f.db.QueryRow("SELECT value FROM settings WHERE key = ?", key).Scan(&v)
	return v
}

func (f *Forwarder) save(key, value string) error {
	_, err := f.db.Exec("INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value", key, value)
	return err
}

// Config 读出当前的设置。
func (f *Forwarder) Config() Config {
	var c Config
	if json.Unmarshal([]byte(f.setting(configKey)), &c) != nil {
		return Config{}
	}
	return c
}

func (f *Forwarder) cursor() int64 {
	n, _ := strconv.ParseInt(f.setting(cursorKey), 10, 64)
	return n
}

func (f *Forwarder) head() int64 {
	var n sql.NullInt64
	f.db.QueryRow("SELECT MAX(seq) FROM audit").Scan(&n)
	return n.Int64
}

// Save 保存设置。token 为空表示保持原来的令牌；clearToken 为真时删掉它。
// 新开或者换了目的地时，从当前最新的一条之后开始发：不会把历史记录一股脑倒给新的接收端。
func (f *Forwarder) Save(c Config, token string, clearToken bool) error {
	c, err := c.Validate()
	if err != nil {
		return err
	}
	old := f.Config()
	if c.Kind == "webhook" && token != "" {
		if !f.secrets.Available() {
			return errors.New("没有主密钥，存不了令牌")
		}
		if err := f.secrets.Put(TokenName, []byte(token)); err != nil {
			return err
		}
	}
	if c.Kind != "webhook" || clearToken {
		f.secrets.Delete(TokenName)
	}
	body, _ := json.Marshal(c)
	if err := f.save(configKey, string(body)); err != nil {
		return err
	}
	if c != old {
		if err := f.save(cursorKey, strconv.FormatInt(f.head(), 10)); err != nil {
			return err
		}
		f.mu.Lock()
		f.status = Status{}
		if f.conn != nil {
			f.conn.Close()
			f.conn = nil
		}
		f.mu.Unlock()
	}
	f.Write(audit.Record{})
	return nil
}

// Status 返回设置和现状，不含令牌本体。
func (f *Forwarder) Status() Status {
	f.mu.Lock()
	st := f.status
	f.mu.Unlock()
	st.Config = f.Config()
	if st.Kind != "" {
		st.Pending = max(f.head()-f.cursor(), 0)
	}
	if st.Kind == "webhook" {
		_, err := f.secrets.Get(TokenName)
		st.HasToken = err == nil
	}
	return st
}

// Run 是发送循环：被叫醒或者每分钟看一次，有没发的就按顺序发；失败了等一会儿再试，间隔从 5 秒涨到 5 分钟。
func (f *Forwarder) Run(ctx context.Context) {
	wait := time.Duration(0)
	for {
		if wait > 0 {
			// 上次失败了：等够间隔再试，这期间来的新记录不提前触发。
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
		} else {
			select {
			case <-ctx.Done():
				return
			case <-f.wake:
			case <-time.After(time.Minute):
			}
		}
		err := f.Flush(ctx)
		f.mu.Lock()
		now := time.Now().UTC().Format(time.RFC3339)
		if err != nil {
			if f.status.LastError == "" {
				f.log.Warn("审计外发失败，稍后重试", "err", err)
			}
			f.status.LastError, f.status.LastErrAt = err.Error(), now
			wait = min(max(wait*2, 5*time.Second), 5*time.Minute)
		} else {
			wait = 0
		}
		f.mu.Unlock()
	}
}

// Flush 把还没发的记录发完。出错就停在那一条，下次从它接着发。
func (f *Forwarder) Flush(ctx context.Context) error {
	if f.alog == nil {
		return nil
	}
	for {
		c := f.Config()
		if c.Kind == "" {
			return nil
		}
		recs, err := f.alog.After(ctx, f.cursor(), batchSize)
		if err != nil {
			return err
		}
		if len(recs) == 0 {
			return nil
		}
		if err := f.send(ctx, c, recs); err != nil {
			return err
		}
		if err := f.save(cursorKey, strconv.FormatInt(recs[len(recs)-1].Seq, 10)); err != nil {
			return err
		}
		f.mu.Lock()
		f.status.LastOK, f.status.LastError, f.status.LastErrAt = time.Now().UTC().Format(time.RFC3339), "", ""
		f.mu.Unlock()
	}
}

func (f *Forwarder) send(ctx context.Context, c Config, recs []audit.Record) error {
	if c.Kind == "webhook" {
		return f.sendWebhook(ctx, c, recs)
	}
	return f.sendSyslog(ctx, c, recs)
}

func (f *Forwarder) sendWebhook(ctx context.Context, c Config, recs []audit.Record) error {
	body, err := json.Marshal(map[string]any{"source": "hostower", "records": recs})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", c.URL, bytes.NewReader(body))
	if err != nil {
		return errors.New("Webhook 地址不对")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "hostower-audit")
	if tok, err := f.secrets.Get(TokenName); err == nil && len(tok) > 0 {
		req.Header.Set("Authorization", "Bearer "+string(tok))
	}
	resp, err := f.client.Do(req)
	if err != nil {
		// 错误信息里可能带着完整地址，只留下原因。
		var ue *url.Error
		if errors.As(err, &ue) {
			return fmt.Errorf("连接失败：%v", ue.Err)
		}
		return errors.New("连接失败")
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("接收端返回 HTTP %d", resp.StatusCode)
	}
	return nil
}

// SyslogLine 把一条记录写成 RFC 5424 的消息：设施是 log audit（13），级别 info，正文是这条记录的 JSON。
func SyslogLine(host string, r audit.Record, limit int) []byte {
	body, _ := json.Marshal(r)
	if limit > 0 && len(body) > limit {
		body, _ = json.Marshal(map[string]any{"seq": r.Seq, "ts": r.TS, "hash": r.Hash, "prevHash": r.PrevHash, "truncated": true})
	}
	return []byte("<110>1 " + r.TS + " " + host + " hostower - audit - " + string(body))
}

func (f *Forwarder) sendSyslog(ctx context.Context, c Config, recs []audit.Record) error {
	f.mu.Lock()
	conn := f.conn
	f.conn = nil
	f.mu.Unlock()
	if conn == nil {
		d := net.Dialer{Timeout: 10 * time.Second}
		var err error
		if c.Proto == "tls" {
			host, _, _ := net.SplitHostPort(c.Addr)
			conn, err = (&tls.Dialer{NetDialer: &d, Config: &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}}).DialContext(ctx, "tcp", c.Addr)
		} else {
			conn, err = d.DialContext(ctx, c.Proto, c.Addr)
		}
		if err != nil {
			return fmt.Errorf("连不上 %s：%v", c.Addr, err)
		}
	}
	limit := 0
	if c.Proto == "udp" {
		limit = udpMax
	}
	conn.SetWriteDeadline(time.Now().Add(15 * time.Second))
	for _, r := range recs {
		line := SyslogLine(f.Hostname, r, limit)
		if c.Proto != "udp" {
			line = append(line, '\n') // TCP 上一行一条（RFC 6587 的换行分帧）
		}
		if _, err := conn.Write(line); err != nil {
			conn.Close()
			return fmt.Errorf("发送失败：%v", err)
		}
	}
	f.mu.Lock()
	f.conn = conn
	f.mu.Unlock()
	return nil
}
