package netcfg

import (
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ---------- 成功登录的来源 ----------

// acceptedHead 是 AcceptedCommand 里和时间无关的前半段，模拟执行器靠它认出这条命令。
const acceptedHead = `echo '== client'; echo "${SSH_CONNECTION%% *}"; ` +
	`echo '== last'; last -n 100 -F -i 2>/dev/null || last -n 100 2>/dev/null; ` +
	`echo '== accepted'; `

const (
	sshdJournal = `journalctl -u ssh -u sshd -u 'ssh@*' -u 'sshd@*' --since '`
	sshdOutput  = ` minutes ago' --no-pager -q -o short-unix 2>/dev/null`
)

// AcceptedCommand 是只读的查询：最近 minutes 分钟里 sshd 放行的登录，按“认证方式、账号、来源地址”合并成一行，带次数和最后一次的时间。
// 必须是 L0（测试里锁住）。优先读 systemd 的日志，读不全时试免密 sudo；没有 journalctl 的系统退到登录日志文件的最后 5000 行。
// 日志里远程执行命令、传文件、开隧道的登录都有，last 只有开了终端的，所以 last 只用来补日志读不到的情况。
// 登录失败时对方可以把用户名写成“Accepted …”的样子，所以从行首对齐着认：时间、主机名、sshd 进程，后面紧跟 Accepted 才算。
func AcceptedCommand(minutes int) string {
	since := strconv.Itoa(minutes)
	return acceptedHead +
		`{ if command -v journalctl >/dev/null 2>&1; then sudo -n ` + sshdJournal + since + sshdOutput + ` || ` + sshdJournal + since + sshdOutput + `; ` +
		`else tail -n 5000 /var/log/auth.log 2>/dev/null || tail -n 5000 /var/log/secure 2>/dev/null || sudo -n tail -n 5000 /var/log/auth.log 2>/dev/null || sudo -n tail -n 5000 /var/log/secure 2>/dev/null || ` +
		`tail -n 5000 /var/log/messages 2>/dev/null || sudo -n tail -n 5000 /var/log/messages 2>/dev/null; fi; } | ` +
		`grep -E '^([A-Z][a-z]{2} +[0-9]+ )?[^ ]+ [^ ]+ ([a-z0-9]+[.][a-z]+ )?sshd[^ ]*: Accepted [a-z/-]+ for [^ ]+ from [0-9a-fA-F.:]+ port ' | ` +
		`awk '{for(i=3;i<8&&$i!="Accepted";i++);k=$(i+1)" "$(i+3)" "$(i+5);n[k]++;t[k]=i==4?$1:$1" "$2" "$3}END{for(k in n)print n[k],k,t[k]}' | head -n 200`
}

// IsAcceptedCommand 报告一条命令是不是 AcceptedCommand 生成的。
func IsAcceptedCommand(cmd string) bool { return strings.HasPrefix(cmd, acceptedHead) }

// Accepted 是一组相同的登录：同一个账号、同一个来源地址、同一种认证方式。
type Accepted struct {
	User   string
	From   netip.Addr
	Method string // publickey、password、keyboard-interactive/pam……；从 last 补的没有
	Count  int
	// Time 是最后一次的时间；日志里读不出准确时间时为零，At 是主机上的原文（主机自己的时区）。
	Time time.Time
	At   string
}

var acceptedMethodRe = regexp.MustCompile(`^[a-z/-]{2,40}$`)

// ParseAccepted 解析 AcceptedCommand 的输出。last 里早于 notBefore 的不要（它没有时间窗口，一直记到上次轮转）。
// client 是面板连这台主机用的来源地址，取不到时无效。主机上的内容不可信：地址必须能解析，其余字段只当文字用，长度有上限。
func ParseAccepted(out string, notBefore time.Time) (client netip.Addr, list []Accepted) {
	l := ParseLogins(out)
	seen := map[string]bool{}
	cur := ""
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		if strings.HasPrefix(line, "== ") {
			cur = strings.TrimPrefix(line, "== ")
			continue
		}
		if cur == "client" && !client.IsValid() {
			client = sourceAddr(line)
			continue
		}
		f := strings.Fields(line)
		if cur != "accepted" || len(f) < 5 || !acceptedMethodRe.MatchString(f[1]) {
			continue
		}
		n, err := strconv.Atoi(f[0])
		from := sourceAddr(f[3])
		if err != nil || n < 1 || !from.IsValid() {
			continue
		}
		a := Accepted{User: clipField(f[2]), From: from, Method: f[1], Count: n, At: clipField(strings.Join(f[4:], " "))}
		if sec, err := strconv.ParseFloat(f[4], 64); err == nil && len(f) == 5 && sec > 0 && sec < 1<<40 {
			a.Time = time.Unix(int64(sec), 0)
		} else if t, err := time.Parse(time.RFC3339Nano, f[4]); err == nil && len(f) == 5 {
			a.Time = t
		}
		seen[a.User+" "+from.String()] = true
		list = append(list, a)
	}
	for _, g := range l.Recent {
		from := sourceAddr(g.From)
		if !from.IsValid() || seen[g.User+" "+from.String()] {
			continue
		}
		at, err := time.Parse("2006-01-02 15:04:05", g.At)
		if err != nil || at.Before(notBefore) {
			continue
		}
		seen[g.User+" "+from.String()] = true
		list = append(list, Accepted{User: g.User, From: from, Count: 1, At: g.At})
	}
	return client, list
}

func sourceAddr(s string) netip.Addr {
	a, err := netip.ParseAddr(strings.TrimSpace(s))
	if err != nil || a.IsUnspecified() {
		return netip.Addr{}
	}
	return a.Unmap().WithZone("")
}

// SourceNet 是一个来源地址所在的网段：IPv4 /24、IPv6 /64。同一个网段算同一个来源，家用宽带换地址不会一直报。
func SourceNet(a netip.Addr) string {
	bits := 24
	if a = a.Unmap().WithZone(""); !a.IsValid() {
		return ""
	} else if a.Is6() {
		bits = 64
	}
	p, err := a.Prefix(bits)
	if err != nil {
		return ""
	}
	return p.String()
}
