package netcfg

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ---------- 登录记录 ----------

// LoginsCommand 是只读的查询：现在谁登录着、最近的登录、最近 24 小时 sshd 日志里的失败记录。必须是 L0（测试里锁住）。
// 失败记录优先从 systemd 的日志读（读不全时试免密 sudo）；没有 journalctl 的系统退到登录日志文件的最后 5000 行。
// 只输出每个来源地址的条数（最多 10 个）和总数，不把整段日志搬回来。
// 最后两段说明这些失败记录有没有风险：sshd 实际生效的登录方式（sshd -T 要 root，读不到就不显示），以及 Fail2ban 在不在运行。
const LoginsCommand = `echo '== client'; echo "${SSH_CONNECTION%% *}"; ` +
	`echo '== who'; who 2>/dev/null; ` +
	`echo '== last'; last -n 30 -F -i 2>/dev/null || last -n 30 2>/dev/null; ` +
	`echo '== failed'; if command -v journalctl >/dev/null 2>&1; then echo 'src journal'; ` +
	`f="$({ sudo -n journalctl -u ssh -u sshd --since '24 hours ago' --no-pager -q -o cat 2>/dev/null || journalctl -u ssh -u sshd --since '24 hours ago' --no-pager -q -o cat 2>/dev/null; } | grep -E 'Failed password|Invalid user|authenticating user' | grep -oE 'from [0-9a-fA-F.:]+ port' | cut -d ' ' -f 2)"; ` +
	`else echo 'src file'; ` +
	`f="$({ tail -n 5000 /var/log/auth.log 2>/dev/null || tail -n 5000 /var/log/secure 2>/dev/null || sudo -n tail -n 5000 /var/log/auth.log 2>/dev/null || sudo -n tail -n 5000 /var/log/secure 2>/dev/null; } | grep -E 'sshd.*(Failed password|Invalid user|authenticating user)' | grep -oE 'from [0-9a-fA-F.:]+ port' | cut -d ' ' -f 2)"; fi; ` +
	`echo "total $(echo "$f" | grep -c .)"; echo "$f" | grep . | sort | uniq -c | sort -rn | head -n 10; ` +
	`echo '== sshd'; { sudo -n sshd -T 2>/dev/null || sshd -T 2>/dev/null; } | grep -iE '^(passwordauthentication|kbdinteractiveauthentication|permitrootlogin) '; ` +
	`echo '== f2b'; if command -v fail2ban-client >/dev/null 2>&1; then systemctl is-active fail2ban 2>/dev/null || echo inactive; else echo none; fi`

// Session 是一个登录着的会话。
type Session struct {
	User string `json:"user"`
	TTY  string `json:"tty"`
	From string `json:"from"` // 来源地址；本地终端为空
	At   string `json:"at"`   // 登录时间（主机自己的时区，原样）
	// Panel 表示来源地址就是 Hostower 连这台主机用的地址（多半是面板上开的终端）。
	Panel bool `json:"panel,omitempty"`
}

// Login 是一次登录。
type Login struct {
	User  string `json:"user"`
	TTY   string `json:"tty"`
	From  string `json:"from"`
	At    string `json:"at"`              // 登录时间（主机自己的时区）
	Still bool   `json:"still,omitempty"` // 还登录着
	Panel bool   `json:"panel,omitempty"`
	// New 表示这个来源最近才第一次出现（网关按登录来源检查的记录填）。
	New bool `json:"new,omitempty"`
}

// FailedFrom 是一个来源地址的失败记录条数。
type FailedFrom struct {
	IP    string `json:"ip"`
	Count int    `json:"count"`
}

// Logins 是一台主机的登录情况。
type Logins struct {
	Sessions []Session `json:"sessions"`
	Recent   []Login   `json:"recent"`
	// Failed 是 sshd 日志里的失败记录条数（一次尝试可能不止一条）；FailedSrc 说明是从哪读的：
	// journal（最近 24 小时）| file（登录日志的最后 5000 行）。
	Failed    int          `json:"failed"`
	FailedSrc string       `json:"failedSrc"`
	FailedTop []FailedFrom `json:"failedTop"`
	// SSH 是 sshd 实际生效的登录方式；读不到（登录账号没有免密 sudo）时为空。
	SSH *SSHAuth `json:"ssh,omitempty"`
	// Fail2ban：active（在运行）| inactive（装了没运行）| none（没装）；读不到时为空。
	Fail2ban string `json:"fail2ban,omitempty"`
}

// SSHAuth 是 sshd -T 里和“能不能猜密码进来”有关的三项。
type SSHAuth struct {
	Password    bool   `json:"password"`    // PasswordAuthentication
	Interactive bool   `json:"interactive"` // KbdInteractiveAuthentication（键盘交互，多半也是密码）
	RootLogin   string `json:"rootLogin"`   // PermitRootLogin：yes | prohibit-password | forced-commands-only | no
}

var (
	lastTimeRe = regexp.MustCompile(`[A-Z][a-z]{2} [A-Z][a-z]{2} [ \d]\d \d\d:\d\d:\d\d \d{4}`)
	whoTimeRe  = regexp.MustCompile(`\d{4}-\d\d-\d\d \d\d:\d\d`)
	ipLikeRe   = regexp.MustCompile(`^[0-9a-fA-F.:]{2,45}$`)
)

// ParseLogins 解析 LoginsCommand 的输出。主机上的内容不可信：字段只当文字用，长度有上限。
func ParseLogins(out string) Logins {
	l := Logins{Sessions: []Session{}, Recent: []Login{}, FailedTop: []FailedFrom{}}
	sec := map[string][]string{}
	cur := ""
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		if strings.HasPrefix(line, "== ") {
			cur = strings.TrimPrefix(line, "== ")
			continue
		}
		if cur != "" && strings.TrimSpace(line) != "" {
			sec[cur] = append(sec[cur], line)
		}
	}
	client := ""
	if c := sec["client"]; len(c) > 0 && ipLikeRe.MatchString(strings.TrimSpace(c[0])) {
		client = strings.TrimSpace(c[0])
	}
	for _, line := range sec["who"] {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		s := Session{User: clipField(f[0]), TTY: clipField(f[1]), At: whoTimeRe.FindString(line)}
		if i, j := strings.LastIndex(line, "("), strings.LastIndex(line, ")"); i >= 0 && j > i {
			if from := line[i+1 : j]; !strings.HasPrefix(from, ":") { // (:0) 这类是本地图形会话
				s.From = clipField(from)
			}
		}
		s.Panel = client != "" && s.From == client
		l.Sessions = append(l.Sessions, s)
	}
	for _, line := range sec["last"] {
		f := strings.Fields(line)
		if len(f) < 3 || f[0] == "reboot" || f[0] == "shutdown" || f[0] == "runlevel" || strings.HasPrefix(line, "wtmp ") || strings.HasPrefix(line, "btmp ") {
			continue
		}
		g := Login{User: clipField(f[0]), TTY: clipField(f[1]), Still: strings.Contains(line, "still logged in")}
		if ipLikeRe.MatchString(f[2]) && strings.ContainsAny(f[2], ".:") && f[2] != "0.0.0.0" && f[2] != "::" {
			g.From = f[2]
		}
		if m := lastTimeRe.FindString(line); m != "" {
			if t, err := time.Parse("Mon Jan _2 15:04:05 2006", m); err == nil {
				g.At = t.Format("2006-01-02 15:04:05")
			}
		}
		g.Panel = client != "" && g.From == client
		l.Recent = append(l.Recent, g)
	}
	for _, line := range sec["failed"] {
		f := strings.Fields(line)
		switch {
		case len(f) == 2 && f[0] == "src" && (f[1] == "journal" || f[1] == "file"):
			l.FailedSrc = f[1]
		case len(f) == 2 && f[0] == "total":
			if n, err := strconv.Atoi(f[1]); err == nil && n >= 0 {
				l.Failed = n
			}
		case len(f) == 2 && ipLikeRe.MatchString(f[1]) && len(l.FailedTop) < 10:
			if n, err := strconv.Atoi(f[0]); err == nil && n > 0 {
				l.FailedTop = append(l.FailedTop, FailedFrom{IP: f[1], Count: n})
			}
		}
	}
	if lines := sec["sshd"]; len(lines) > 0 {
		a, seen := SSHAuth{}, 0
		for _, line := range lines {
			f := strings.Fields(strings.ToLower(line))
			if len(f) != 2 {
				continue
			}
			switch f[0] {
			case "passwordauthentication":
				a.Password, seen = f[1] == "yes", seen+1
			case "kbdinteractiveauthentication":
				a.Interactive, seen = f[1] == "yes", seen+1
			case "permitrootlogin":
				// without-password 是 prohibit-password 的旧写法。
				switch f[1] {
				case "without-password", "prohibit-password":
					a.RootLogin = "prohibit-password"
				case "yes", "no", "forced-commands-only":
					a.RootLogin = f[1]
				}
				seen++
			}
		}
		if seen == 3 && a.RootLogin != "" {
			l.SSH = &a
		}
	}
	if f := sec["f2b"]; len(f) > 0 {
		switch v := strings.TrimSpace(f[0]); v {
		case "active", "none":
			l.Fail2ban = v
		default:
			// systemctl is-active 还会输出 failed、activating 这类状态，一律算没在运行。
			l.Fail2ban = "inactive"
		}
	}
	sort.SliceStable(l.FailedTop, func(i, j int) bool { return l.FailedTop[i].Count > l.FailedTop[j].Count })
	return l
}

func clipField(s string) string {
	if r := []rune(s); len(r) > 64 {
		return string(r[:64])
	}
	return s
}
