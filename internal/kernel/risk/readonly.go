package risk

import (
	"path"
	"regexp"
	"strings"
)

// 名义上只读的程序，多半也有能写文件、执行别的程序或改设置的选项。
// 这里逐个写明怎样才算只读；看不明白的写法按变更处理。

var (
	writesJudged = judged{L1, "builtin.change", "带了会写文件、执行命令或改设置的选项"}
	pipeJudged   = judged{L2, "script.exec", "脚本会把处理的内容当命令执行，无法静态判定"}
	netJudged    = judged{L2, "network.change", "修改网络配置"}
	fwJudged     = judged{L2, "firewall.change", "修改防火墙规则"}
	partJudged   = judged{L3, "blockdev.partition", "改写分区表"}
)

// readOnlyLimits 是 readOnly 表里那些“带了某些选项就不再只读”的程序：返回 true 表示这次不能算只读。
var readOnlyLimits = map[string]func(c *command) bool{
	"uniq": func(c *command) bool {
		p := parseArgs(c.args, uniqSpec, true)
		return !p.ok() && len(p.pos) > 0 || len(p.pos) > 1 // 第二个文件是输出
	},
	"xxd": func(c *command) bool {
		n := 0
		for i := 0; i < len(c.args); i++ {
			t := c.args[i].text
			if len(t) > 1 && t[0] == '-' {
				if xxdValued[t] {
					i++
				}
				continue
			}
			n++
		}
		return n > 1 // 第二个文件是输出
	},
	"yq":      func(c *command) bool { return c.has("is", "inplace", "in-place", "split-exp", "split-exp-file") },
	"tree":    func(c *command) bool { return c.has("oR", "output") },
	"sar":     func(c *command) bool { return c.has("o") },
	"pidstat": func(c *command) bool { return c.has("e") },
	"ss":      func(c *command) bool { return c.has("KD") || c.abbr("kill", "diag") },
	"lastlog": func(c *command) bool { return c.has("CS") || c.abbr("clear", "set") },
	"history": func(c *command) bool { return c.has("cdanrwps") },
	"file":    func(c *command) bool { return c.has("C") || c.abbr("compile") },
	"rg":      func(c *command) bool { return c.has("", "pre", "hostname-bin") },
	"alias":   func(c *command) bool { return strings.Contains(c.joined(), "=") },
	"less":    func(c *command) bool { return pagerWrites(c) },
	"more":    func(c *command) bool { return pagerWrites(c) },
	"apt-cache": func(c *command) bool {
		return c.has("oc") || c.abbr("option", "config-file") || c.sub() == "gencaches"
	},
	"smartctl": func(c *command) bool {
		p := parseArgs(c.args, smartctlSpec, true)
		return !p.ok()
	},
}

var (
	uniqSpec     = spec("cdDiuz", "fsw", "count repeated all-repeated unique ignore-case zero-terminated group version help", "skip-fields skip-chars check-chars")
	xxdValued    = set("-c -cols -g -groupsize -l -len -n -name -o -offset -s -seek -R")
	smartctlSpec = spec("aiHAcxhVj", "ldnqTfvFrbg", "info all xall health capabilities attributes json scan scan-open version help", "log device nocheck quietmode tolerance format vendorattribute firmwarebug report badsum get")
	dateSpec     = spec("uR", "dfr", "utc universal rfc-email debug resolution rfc-3339 iso-8601 version help", "date file reference").optional("I")
	sedSpec      = spec("nrEsuz", "efl", "quiet silent debug posix regexp-extended null-data separate unbuffered zero-terminated follow-symlinks sandbox version help", "expression file line-length").optional("i")
	awkSpec      = spec("bcnNOrStVhPM", "Fv", "posix traditional characters-as-bytes re-interval sandbox bignum use-lc-numeric non-decimal-data no-optimize version help", "field-separator assign")
	sysctlSpec   = spec("anNebqAXdVh", "r", "all names values ignore quiet binary deprecated dry-run version help", "pattern")
	mountSpec    = spec("lvVh", "", "show-labels verbose version help", "")
	crontabSpec  = spec("lresiT", "u", "", "")
	partedSpec   = spec("lsmfhv", "", "list script machine json fix help version", "")
	fdiskSpec    = spec("lxnBuhV", "bCHSLcot", "list list-details noauto-pt bytes help version", "sector-size cylinders heads sectors output")
	tarSpec      = spec("tvzjJaOpPBiRkh", "fCTXb", "list verbose gzip gunzip ungzip bzip2 xz lzma lzip lzop zstd auto-compress no-auto-compress wildcards no-wildcards anchored no-anchored "+
		"ignore-case no-ignore-case wildcards-match-slash no-wildcards-match-slash full-time numeric-owner utc show-stored-names show-transformed-names absolute-names block-number "+
		"occurrence force-local ignore-zeros read-full-records no-recursion recursion totals null verbatim-files-from version help",
		"file directory files-from exclude exclude-from strip-components quoting-style warning starting-file blocking-factor")
	curlSpec = spec("sSfLIkvi46gN#0123jaqGRJMphV", "mHAerbuxyYzwtPw",
		"silent show-error fail fail-with-body fail-early location location-trusted head insecure verbose include ipv4 ipv6 globoff no-buffer progress-bar compressed "+
			"http0.9 http1.0 http1.1 http2 http2-prior-knowledge http3 http3-only tlsv1 tlsv1.0 tlsv1.1 tlsv1.2 tlsv1.3 sslv2 sslv3 ssl ssl-reqd no-progress-meter no-keepalive "+
			"tcp-nodelay tcp-fastopen get styled-output no-styled-output path-as-is retry-connrefused retry-all-errors raw no-sessionid disable anyauth basic digest ntlm negotiate "+
			"junk-session-cookies haproxy-protocol suppress-connect-headers cert-status no-alpn tr-encoding parallel parallel-immediate version help manual",
		"max-time connect-timeout expect100-timeout retry retry-delay retry-max-time header user-agent referer range url interface resolve connect-to dns-servers cacert capath ciphers "+
			"tls13-ciphers curves noproxy proxy proxy-header proxy-user max-redirs max-filesize limit-rate local-port keepalive-time speed-limit speed-time cookie user oauth2-bearer "+
			"write-out proto proto-redir proto-default unix-socket abstract-unix-socket doh-url request-target tls-max time-cond pinnedpubkey happy-eyeballs-timeout-ms parallel-max")
)

func pagerWrites(c *command) bool {
	if c.has("oOkK") || c.abbr("log-file", "LOG-FILE", "lesskey-file", "lesskey-src", "lesskey-content") {
		return true
	}
	for _, a := range c.args {
		if strings.HasPrefix(a.text, "+") && strings.Trim(a.text[1:], "0123456789GF") != "" {
			return true // +!命令 会执行
		}
	}
	return false
}

// ---- 会递归读到凭据的目录 ----

var secretParentRe = regexp.MustCompile(`^(/|/etc|/etc/(ssh|ssl|letsencrypt(/.*)?)|/root|/home(/[^/]+)?|~[^/]*|/run|/var/run|/proc(/[^/]+)?)$`)

// scansSecrets 报告一条递归搜索是不是从装着私钥、凭据的目录开始搜。
func scansSecrets(c *command) bool {
	var paths []string
	switch c.name {
	case "grep", "egrep", "fgrep", "zgrep":
		if !(c.has("rR", "recursive", "dereference-recursive") || c.abbr("recursive", "dereference-recursive") || strings.Contains(c.joined(), "recurse")) {
			return false
		}
		if paths = c.pos(); len(paths) <= 1 {
			paths = append(paths, ".")
		}
	case "rg":
		if paths = c.pos(); len(paths) <= 1 {
			paths = append(paths, ".")
		}
		if c.stdinArgs {
			return true
		}
	case "diff":
		if !c.has("r", "recursive") && !c.abbr("recursive") {
			return false
		}
		paths = c.pos()
	default:
		return false
	}
	for _, p := range paths {
		if (p == "." || p == "./" || p == "..") && len(c.cx.dirs) == 0 {
			return true // 没有先进入别的目录：就在登录账号的家目录里
		}
		for _, v := range c.cx.variants(p) {
			if v != "/" {
				v = strings.TrimRight(v, "/")
			}
			if secretParentRe.MatchString(v) || strings.HasPrefix(v, "/") && secretParentRe.MatchString(path.Clean(v)) {
				return true
			}
		}
	}
	return false
}

// ---- 查找路径、别名之类会换掉程序的写法 ----

// loaderEnvRe 是能换掉要运行的程序、让它加载别的代码或读别的配置的环境变量。
var loaderEnvRe = regexp.MustCompile(`^(PATH|HOME|LD_.*|DYLD_.*|BASH_ENV|ENV|BASH_FUNC_.*|BASHOPTS|SHELLOPTS|PROMPT_COMMAND|PS4|CDPATH|GIT_.*|.*PAGER|.*EDITOR|VISUAL|LESS|LESSOPEN|LESSCLOSE|LESSKEY.*|` +
	`PYTHON.*|PERL.*|RUBY.*|NODE_.*|LUA_.*|AWKPATH|AWKLIBPATH|JAVA_TOOL_OPTIONS|TAR_OPTIONS|GREP_OPTIONS|RIPGREP_CONFIG_PATH|CURL_HOME|WGETRC|XDG_CONFIG_.*|GCONV_PATH|LOCPATH|NLSPATH|` +
	`TERMINFO.*|OPENSSL_.*|DOCKER_.*|COMPOSE_.*|CONTAINER_HOST|KUBECONFIG|SUDO_ASKPASS|SSH_ASKPASS|DBUS_.*|SYSTEMD_.*)$`)

// trustedDirs 是系统自己的程序目录：带路径的写法只有落在这里才按名字判级。
var trustedDirs = set("/bin /sbin /usr/bin /usr/sbin /usr/local/bin /usr/local/sbin")

// safePath 报告给 PATH 赋的值是不是只在原来的基础上加了系统目录。
func safePath(v word) bool {
	parts := strings.Split(v.text, ":")
	for _, d := range parts {
		if d != "$PATH" && !trustedDirs[d] {
			return false
		}
	}
	return len(parts) > 0
}

// arithInjection 认 'a[$(命令)]' 这种内容：放进 [[ -eq ]]、test -v、(( )) 里时，下标里的命令会被执行。
var arithInjectionRe = regexp.MustCompile("\\[[^\\]]*(\\$\\(|`)")

// ---- sed ----

func ruleSed(e *Engine, v *Verdict, c *command) judged {
	p := parseArgs(c.args, sedSpec, true)
	j := readJudged
	if c.has("i", "in-place") || c.abbr("in-place") {
		j = judged{L1, "builtin.change", "原地修改文件"}
	}
	var scripts []string
	for _, o := range p.opts {
		switch o.name {
		case "e", "expression":
			scripts = append(scripts, o.val.text)
		case "f", "file", "i", "in-place":
			j = j.max(writesJudged)
			if o.name == "f" || o.name == "file" {
				scripts = append(scripts, "")
			}
		}
	}
	if len(scripts) == 0 && len(p.pos) > 0 {
		scripts = append(scripts, p.pos[0].text)
	}
	if p.unknown && !c.abbr("in-place") {
		j = j.max(unclearJudged)
	}
	s := scanSed(strings.Join(scripts, "\n"))
	if !s.ok && allStatic(c.args) {
		j = j.max(unclearJudged)
	}
	for _, w := range s.writes {
		if !harmlessSink(w) {
			for _, cand := range c.cx.variants(w) {
				lvl, reason := WritePathLevel(cand)
				j = j.max(judged{lvl, "script.write", reason})
			}
		}
	}
	if s.execSpace {
		j = j.max(pipeJudged)
	}
	for _, cmd := range s.execs {
		j = j.max(judged{L1, "script.exec", "脚本里执行了别的命令"})
		e.mergeNested(v, cmd, c.cx)
	}
	return j
}

type sedScript struct {
	ok        bool
	execs     []string // e 命令
	execSpace bool     // s///e 或不带内容的 e：执行正在处理的文本
	writes    []string // w、W 写的文件
}

// scanSed 走一遍 GNU sed 脚本，找出会执行命令、写文件的地方。读不懂就 ok=false。
func scanSed(s string) sedScript {
	out := sedScript{ok: true}
	i := 0
	line := func() string { // 取到行尾
		j := strings.IndexByte(s[i:], '\n')
		if j < 0 {
			j = len(s) - i
		}
		t := s[i : i+j]
		i += j
		return strings.TrimSpace(t)
	}
	until := func(delim byte) bool { // 走过一段以 delim 结束的内容
		for ; i < len(s); i++ {
			switch s[i] {
			case '\\':
				i++
			case delim:
				i++
				return true
			}
		}
		return false
	}
	skip := func(chars string) {
		for i < len(s) && strings.IndexByte(chars, s[i]) >= 0 {
			i++
		}
	}
	address := func() bool {
		if i >= len(s) {
			return true
		}
		switch {
		case s[i] == '$':
			i++
		case s[i] >= '0' && s[i] <= '9':
			skip("0123456789")
		case s[i] == '/':
			i++
			if !until('/') {
				return false
			}
			skip("IM")
		case s[i] == '\\' && i+1 < len(s):
			d := s[i+1]
			i += 2
			if !until(d) {
				return false
			}
			skip("IM")
		}
		return true
	}
	for {
		skip(" \t\n;")
		if i >= len(s) {
			return out
		}
		if !address() {
			out.ok = false
			return out
		}
		skip(" \t")
		if i < len(s) && (s[i] == ',' || s[i] == '~') {
			i++
			skip(" \t+~")
			if !address() {
				out.ok = false
				return out
			}
		}
		skip(" \t!")
		if i >= len(s) {
			out.ok = false
			return out
		}
		cmd := s[i]
		i++
		switch cmd {
		case '{', '}', '=', 'd', 'D', 'g', 'G', 'h', 'H', 'n', 'N', 'p', 'P', 'x', 'z', 'F':
		case 'l', 'L', 'q', 'Q':
			skip(" \t0123456789")
		case '#':
			line()
		case 'a', 'i', 'c':
			for {
				t := line()
				if !strings.HasSuffix(t, `\`) || i >= len(s) {
					break
				}
				i++
			}
		case ':', 'b', 't', 'T', 'v':
			for i < len(s) && s[i] != '\n' && s[i] != ';' && s[i] != '}' {
				i++
			}
		case 'r', 'R':
			line()
		case 'w', 'W':
			out.writes = append(out.writes, line())
		case 'e':
			if t := line(); t == "" {
				out.execSpace = true
			} else {
				out.execs = append(out.execs, t)
			}
		case 'y', 's':
			if i >= len(s) {
				out.ok = false
				return out
			}
			d := s[i]
			i++
			if d == '\n' || d == '\\' || !until(d) || !until(d) {
				out.ok = false
				return out
			}
			if cmd == 'y' {
				break
			}
		flags:
			for i < len(s) {
				switch s[i] {
				case 'g', 'p', 'i', 'I', 'm', 'M', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
					i++
				case 'e':
					out.execSpace = true
					i++
				case 'w':
					i++
					out.writes = append(out.writes, line())
					break flags
				default:
					break flags
				}
			}
		default:
			out.ok = false
			return out
		}
		// 命令之后只能是空白、分号、换行、右花括号或注释；别的说明没看懂。
		skip(" \t")
		if cmd != '{' && i < len(s) && strings.IndexByte(";\n}#", s[i]) < 0 {
			out.ok = false
			return out
		}
	}
}

// ---- awk ----

var awkExecRe = regexp.MustCompile(`(^|[^A-Za-z0-9_])(system|getline)([^A-Za-z0-9_]|$)`)

func ruleAwk(c *command) judged {
	change := judged{L1, "builtin.change", "awk 脚本可能写文件或执行命令"}
	p := parseArgs(c.args, awkSpec, false)
	if p.unknown {
		return change
	}
	prog := p.text(0)
	if strings.Contains(c.joined(), "system(") || strings.Contains(c.joined(), ">") || awkExecRe.MatchString(prog) || awkPipes(prog) {
		return change
	}
	return readJudged
}

// awkPipes 找字符串和正则之外的 |（管道）和 @（加载扩展、按名字调用函数）。
// 正则和除号分不清时按除号算：这样只会多报，不会漏掉。
func awkPipes(s string) bool {
	prev := byte('\n') // 上一个有意义的字符
	for i := 0; i < len(s); i++ {
		switch ch := s[i]; {
		case ch == '"':
			for i++; i < len(s) && s[i] != '"'; i++ {
				if s[i] == '\\' {
					i++
				}
			}
		case ch == '/' && strings.IndexByte("(,~!&|{};\n", prev) >= 0:
			for i++; i < len(s) && s[i] != '/' && s[i] != '\n'; i++ {
				if s[i] == '\\' {
					i++
				} else if s[i] == '[' { // 方括号里的 / 不结束正则
					for i += 2; i < len(s) && s[i] != ']' && s[i] != '\n'; i++ {
					}
				}
			}
		case ch == '#':
			for i < len(s) && s[i] != '\n' {
				i++
			}
			i--
		case ch == '@':
			return true
		case ch == '|':
			if i+1 < len(s) && s[i+1] == '|' {
				i++
				prev = '|'
				continue
			}
			return true
		case ch == ' ' || ch == '\t':
			continue
		}
		if i < len(s) {
			prev = s[i]
		}
	}
	return false
}

// ---- curl ----

var curlURLRe = regexp.MustCompile(`(?i)^(https?|ftps?|file)://`)
var curlGuessRe = regexp.MustCompile(`(?i)^(dict|ldap|imap|smtp|pop3|gopher|telnet|scp|sftp|smb|tftp|rtsp|mqtt|ws)[^/:]*[.:]`)

func ruleCurl(c *command) judged {
	change := judged{L1, "builtin.change", "写文件或发送非只读请求"}
	p := parseArgs(c.args, curlSpec, true)
	if p.dynamic {
		return unclearJudged
	}
	if p.unknown {
		return change
	}
	for _, w := range p.values("w", "write-out") {
		if strings.Contains(w.text, "%output{") {
			return change
		}
	}
	if p.has("unix-socket", "abstract-unix-socket") && hostSocketRe.MatchString(c.joined()) {
		return change
	}
	for _, u := range append(p.values("url"), p.pos...) {
		if strings.Contains(u.text, "://") && !curlURLRe.MatchString(u.text) || curlGuessRe.MatchString(u.text) || !u.static && !curlURLRe.MatchString(u.text) {
			return change
		}
	}
	return judged{L0, "builtin.read", "只读请求"}
}

// hostSocketRe 是容器运行时的控制套接字：能和它说话就等于有 root。
var hostSocketRe = regexp.MustCompile(`(docker|containerd|podman|crio)\.sock`)

// ---- tar ----

func ruleTar(c *command) judged {
	change := judged{L1, "builtin.change", "打包或解包"}
	args := c.args
	// 老写法：第一个参数是一串不带 - 的字母，要用的值按字母的顺序排在后面。
	if len(args) > 0 && args[0].static && args[0].text != "" && args[0].text[0] != '-' {
		rest := args[1:]
		var out []word
		for _, ch := range args[0].text {
			w := word{text: "-" + string(ch), static: true}
			if strings.ContainsRune(tarSpec.vals, ch) {
				if len(rest) == 0 {
					return change
				}
				w = word{text: w.text + rest[0].text, static: rest[0].static}
				rest = rest[1:]
			}
			out = append(out, w)
		}
		args = append(out, rest...)
	}
	p := parseArgs(args, tarSpec, true)
	if p.unknown || !p.has("t", "list") {
		return change
	}
	for _, f := range p.values("f", "file") {
		// 主机名:路径 会经 rsh / ssh 去别的主机上取。
		if i := strings.IndexByte(f.text, ':'); i >= 0 && !strings.Contains(f.text[:i], "/") {
			return change
		}
	}
	return readJudged
}

// ---- 磁盘分区 ----

var partedWordRe = regexp.MustCompile(`^(p|print|unit|free|all|devices|list|quit|align-check|opt|optimal|min|minimal|[0-9]+|[sB%]|[kKMGT]i?B|cyl|chs|compact)$`)

func rulePartition(c *command) judged {
	if c.name == "parted" {
		p := parseArgs(c.args, partedSpec, true)
		if !p.ok() {
			return partJudged
		}
		if p.has("l", "list") && len(p.pos) == 0 {
			return readJudged
		}
		if len(p.pos) < 2 {
			return partJudged
		}
		for _, w := range p.pos[1:] {
			if !w.static || !partedWordRe.MatchString(w.text) {
				return partJudged
			}
		}
		return readJudged
	}
	p := parseArgs(c.args, fdiskSpec, true)
	if p.ok() && p.has("l", "list") {
		return readJudged
	}
	return partJudged
}

// ---- 网络 ----

var ethtoolRead = set("-i -k -c -g -a -l -S -n -u -x -T -P -m -h --driver --show-features --show-offload --show-coalesce --show-ring --show-pause --show-channels --statistics " +
	"--show-ntuple --show-nfc --show-rxfh --show-rxfh-indir --show-time-stamping --show-permaddr --module-info --show-eee --show-fec --show-priv-flags --version --help")

func ruleEthtool(c *command) judged {
	if len(c.args) == 0 {
		return readJudged
	}
	first := c.args[0]
	if len(c.args) == 1 && !strings.HasPrefix(first.text, "-") && !maybeOption(first) || first.static && ethtoolRead[first.text] {
		return readJudged
	}
	return netJudged
}

var (
	ipFlags  = set("4 6 0 B o oneline s stats statistics d details br brief j json p pretty c color h human human-readable r resolve t timestamp ts tshort a all iec N Numeric V Version")
	ipValued = set("f family l loops rc rcvbuf n netns")
	ipRead   = set("show list lst ls get help sho sh lis li l")
)

func ruleIP(e *Engine, c *command) judged {
	i := 0
	for ; i < len(c.args); i++ {
		a := c.args[i]
		if !strings.HasPrefix(a.text, "-") || !a.static {
			break
		}
		name, _, _ := strings.Cut(strings.TrimLeft(a.text, "-"), "=")
		switch {
		case ipFlags[name]:
		case ipValued[name]:
			i++
		default:
			return netJudged // -batch 从文件里读命令；别的不认识
		}
	}
	if i >= len(c.args) {
		return readJudged
	}
	rest := c.args[i:]
	object := rest[0]
	if !object.static {
		return netJudged
	}
	if len(rest) == 1 || object.text == "monitor" || object.text == "help" {
		return readJudged
	}
	verb := rest[1]
	if (object.text == "netns" || object.text == "vrf") && strings.HasPrefix("exec", verb.text) && len(rest) > 3 {
		var inner Verdict
		if f := e.classifyCall(&inner, rest[3:], joinWords(rest[3:]), c.cx.deeper(), false); f != nil {
			inner.add(*f)
		}
		j := judged{L1, "builtin.change", "在网络命名空间里执行命令"}
		for _, f := range inner.Findings {
			j = j.max(judged{f.Level, f.Rule, f.Reason})
		}
		return j
	}
	switch {
	case !verb.static:
		return netJudged
	case ipRead[verb.text],
		verb.text == "s" && !strings.HasPrefix("link", object.text), // ip link s 是 set，别的 s 是 show
		object.text == "netns" && (verb.text == "identify" || verb.text == "pids"):
		return readJudged
	}
	return netJudged
}

var (
	nmcliSpec = spec("otpahv", "mcfgew", "overview terse pretty ask version help", "mode colors color fields get-values escape wait")
	nmcliRead = set("sh sho show s st sta stat statu status list monitor connectivity")
)

func ruleNmcli(c *command) judged {
	p := parseArgs(c.args, nmcliSpec, false)
	if !p.ok() {
		return netJudged
	}
	switch {
	case len(p.pos) <= 1:
		return readJudged
	case nmcliRead[p.text(1)]:
		return readJudged
	case p.text(1) == "wifi" && (len(p.pos) == 2 || p.text(2) == "list"):
		return readJudged
	}
	return netJudged
}

var iptablesSpec = spec("LSVnvxh46", "tM", "list list-rules numeric verbose exact line-numbers version help ipv4 ipv6", "table").optional("w")

// firewalld 只读的写法：--list-*、--get-*、--query-*、--info-*、--path-*，加上选区域之类的修饰。
var firewalldReadRe = regexp.MustCompile(`^--(list-.*|get-.*|query-.*|info-.*|path-.*|state|version|help|quiet|direct|(zone|policy|ipset|service|icmptype|helper)=.*)$`)

func ruleFirewallCmd(c *command) judged {
	for i, a := range c.args {
		if !strings.HasPrefix(a.text, "-") && i > 0 && strings.HasPrefix(c.args[i-1].text, "--") {
			continue // 上一个选项的值
		}
		if !firewalldReadRe.MatchString(a.text) && a.text != "--zone" {
			return fwJudged
		}
	}
	return readJudged
}

var nftSpec = spec("nasjySNpTthvVu", "I", "numeric handle stateless json numeric-priority numeric-protocol numeric-time service reversedns terse guid version help", "includepath")

func ruleNft(c *command) judged {
	p := parseArgs(c.args, nftSpec, false)
	if !p.ok() || len(p.pos) == 0 || !allStatic(p.pos) {
		return fwJudged
	}
	// nft 把所有参数拼成一段脚本：分号、换行后面可以再跟别的命令。
	joined := joinWords(p.pos)
	if f := strings.Fields(joined); len(f) == 0 || f[0] != "list" || strings.ContainsAny(joined, ";\n{") {
		return fwJudged
	}
	return readJudged
}

// ---- 带子命令的管理程序 ----

// subSpecs 是子命令前面可以出现的选项。
var subSpecs = map[string]*optSpec{
	"systemctl": spec("alrqfihT", "tpHMnoPs",
		"all full recursive quiet force no-pager no-legend plain failed user system global runtime now no-block no-wall no-ask-password no-reload wait value show-types reverse after before "+
			"with-dependencies version help no-warn dry-run marked read-only legend",
		"type state property host machine lines output signal kill-whom kill-who job-mode what when timestamp preset-mode message"),
	"hostnamectl": spec("hj", "HM", "no-ask-password static transient pretty version help", "host machine json"),
	"timedatectl": spec("ah", "HMpP", "no-pager no-ask-password adjust-system-clock monitor all value version help", "host machine property"),
	"localectl":   spec("lh", "HM", "full no-pager no-ask-password no-convert version help", "host machine"),
	"loginctl":    spec("alh", "HMpPnos", "no-pager no-legend no-ask-password all value full version help", "host machine property lines output signal kill-whom"),
	"resolvectl":  spec("46h", "iptcM", "legend cname validate synthesize cache zone trust-anchor network service-address service-txt search raw no-pager no-ask-password version help", "interface protocol type class json"),
	"networkctl":  spec("aslh", "n", "all stats full no-pager no-legend no-ask-password version help", "lines json"),
	"kubectl": spec("h", "nsv", "insecure-skip-tls-verify match-server-version warnings-as-errors help",
		"namespace context cluster user server token as as-group as-uid cache-dir certificate-authority client-certificate client-key request-timeout tls-server-name v vmodule kubeconfig"),
	"git": spec("pPvh", "C", "paginate no-pager no-replace-objects bare literal-pathspecs glob-pathspecs noglob-pathspecs icase-pathspecs no-optional-locks no-lazy-fetch version help", ""),
	"apt": spec("qysdfmuVh", "ta", "quiet yes assume-yes assume-no simulate dry-run no-act just-print download-only no-install-recommends allow-unauthenticated show-progress version help",
		"target-release default-release host-architecture"),
	"dnf": spec("qvyCbh", "xde", "quiet verbose assumeyes assumeno cacheonly best nobest refresh nogpgcheck showduplicates installed available all updates upgrades security version help",
		"enablerepo disablerepo repo repoid releasever exclude forcearch color"),
	"zypper":  spec("nqvh", "", "non-interactive quiet verbose no-gpg-checks no-refresh no-color version help", ""),
	"apk":     spec("qvhV", "", "quiet verbose no-cache no-network no-progress version help", ""),
	"snap":    spec("h", "", "version help", ""),
	"flatpak": spec("vh", "", "verbose version help", ""),
	"fail2ban-client": spec("qvhV", "csp", "version help",
		"conf socket pidfile pname loglevel logtarget syslogsocket timeout"),
	"tailscale": spec("h", "", "version help", "socket"),
	"certbot": spec("nvqh", "dmcwia", "non-interactive verbose quiet text dry-run staging test-cert agree-tos version help",
		"domain domains email cert-name webroot-path config-dir work-dir logs-dir config server preferred-challenges"),
	"ufw":     spec("h", "", "dry-run force version help", ""),
	"netplan": spec("h", "", "debug help", ""),
}

// subcommand 拆出真正的子命令。看不清前面选项的时候 sure=false：第一个词可能只是某个选项的值，调用方要把后一个词也当子命令看一遍，并且不能给只读。
func subcommand(c *command, name string) (p parsedArgs, sure bool) {
	p = parseArgs(c.args, subSpecs[name], false)
	return p, p.ok()
}

var powerUnitRe = regexp.MustCompile(`^(reboot|poweroff|halt|kexec|shutdown|rescue|emergency|suspend|hibernate|hybrid-sleep|suspend-then-hibernate|soft-reboot|ctrl-alt-del|runlevel[016])\.target$|^systemd-(reboot|poweroff|halt|kexec|suspend|hibernate)\.service$`)

var criticalUnitNames = strings.Fields("ssh.service sshd.service ssh.socket sshd.socket firewalld.service ufw.service nftables.service iptables.service netfilter-persistent.service " +
	"fail2ban.service networking.service network.service NetworkManager.service systemd-networkd.service systemd-resolved.service tailscaled.service wg-quick@wg0.service " +
	"dropbear.service dhcpcd.service wpa_supplicant.service ifup@eth0.service cloudflared.service zerotier-one.service dbus.service dbus-broker.service systemd-logind.service")

// panelUnitRe 是面板自己的服务；engineUnitRe 是容器引擎（停掉后容器全停，面板可能就在其中一个容器里）。
var (
	panelUnitRe  = regexp.MustCompile(`^hostower(\.service)?$`)
	engineUnitRe = regexp.MustCompile(`^(docker|containerd|podman)(\.service|\.socket)?$`)
)

// criticalUnit 报告一个服务名（可以带通配符）会不会碰到远程连接、防火墙相关的服务。
func criticalUnit(u string) bool { return unitHits(u, criticalUnitRe, criticalUnitNames...) }

// criticalService 看对一个服务的操作会不会让人连不上主机或面板。stops 表示这个操作会让服务停下（或以后不再自动启动）。
func criticalService(u string, stops bool) judged {
	switch {
	case criticalUnit(u):
		return judged{L2, "service.critical", "影响远程连接或防火墙的服务"}
	case unitHits(u, panelUnitRe, "hostower.service"):
		return judged{L2, "service.critical", "面板自己的服务：停掉或重启后面板会打不开"}
	case stops && unitHits(u, engineUnitRe, "docker.service", "docker.socket", "containerd.service", "podman.service", "podman.socket"):
		return judged{L2, "service.critical", "停掉容器引擎：这台主机上的容器都会停"}
	}
	return judged{lvl: L1}
}

// unitHits 报告一个服务名是不是 re 认得的那些；带通配符时看它匹配不匹配得到 names 里的任何一个。
func unitHits(u string, re *regexp.Regexp, names ...string) bool {
	if re.MatchString(u) {
		return true
	}
	if !strings.ContainsAny(u, "*?[") {
		return false
	}
	for _, n := range names {
		for _, pat := range []string{u, u + ".service"} {
			if ok, err := path.Match(pat, n); ok || err != nil {
				return true
			}
		}
	}
	return false
}

func ruleSystemctl(c *command) judged {
	p, _ := subcommand(c, "systemctl")
	return sureOrBoth(&p, func(rest []word) judged {
		sub := rest[0].text
		switch {
		case !rest[0].static:
			return unclearJudged
		case systemctlRead[sub]:
			return readJudged
		case systemctlPower[sub]:
			return judged{L2, "builtin.high", "重启或关闭主机"}
		}
		for _, u := range rest[1:] {
			if j := criticalService(u.text, systemctlStops[sub]); j.lvl > L1 {
				return j
			}
			if powerUnitRe.MatchString(u.text) {
				return judged{L2, "builtin.high", "重启或关闭主机"}
			}
		}
		return judged{L1, "builtin.change", "变更服务状态"}
	})
}

var (
	systemctlRead = set("status show is-active is-enabled is-failed list-units list-unit-files list-timers list-sockets list-dependencies list-jobs cat " +
		"get-default show-environment is-system-running")
	systemctlPower = set("reboot poweroff halt kexec suspend hibernate hybrid-sleep suspend-then-hibernate rescue emergency isolate soft-reboot")
	systemctlStops = set("stop disable mask kill clean freeze")
	gitRead        = set("status log diff show rev-parse describe ls-files blame shortlog reflog version")
	kubectlRead    = set("get describe logs top version cluster-info api-resources api-versions explain")
	pkgRead        = set("list show search policy info depends rdepends madison showpkg check-update repolist provides version changelog")
)

func ruleGit(c *command) judged {
	p, _ := subcommand(c, "git")
	return sureOrBoth(&p, func(rest []word) judged {
		s, args := rest[0].text, &command{args: rest[1:]}
		change := judged{L1, "builtin.change", "变更仓库"}
		switch {
		case !rest[0].static:
			return unclearJudged
		case s == "clean", s == "reset" && args.abbr("hard"), s == "push" && (args.has("f") || args.abbr("force")):
			return judged{L2, "data.delete", "丢弃未保存的改动或强制覆盖"}
		case s == "reflog" && set("expire delete drop write")[args.sub()]:
			return change
		case gitRead[s] && (args.abbr("output", "ext-diff", "textconv") || args.anyArgPrefix("-O")):
			return writesJudged
		case gitRead[s]:
			return readJudged
		}
		return change
	})
}

func ruleKubectl(c *command) judged {
	p, _ := subcommand(c, "kubectl")
	for _, w := range p.values("kubeconfig") {
		if !strings.HasPrefix(path.Clean(w.text), "/etc/") {
			p.unknown = true // kubeconfig 里可以写要执行的登录程序
		}
	}
	return sureOrBoth(&p, func(rest []word) judged {
		switch s := rest[0].text; {
		case kubectlRead[s]:
			return readJudged
		case s == "delete" || s == "drain":
			return judged{L2, "data.delete", "删除集群资源"}
		}
		return judged{L1, "builtin.change", "变更集群"}
	})
}

func rulePackages(c *command) judged {
	change := judged{L1, "builtin.change", "变更软件包"}
	name := c.name
	switch name {
	case "apt-get":
		name = "apt"
	case "yum":
		name = "dnf"
	}
	p, sure := subcommand(c, name)
	if len(p.pos) == 0 {
		return change
	}
	// apt 的 -o / -c 能指定要执行的程序和配置，写在子命令后面也生效。
	args := &command{args: c.args}
	if name == "apt" && (args.has("oc") || args.abbr("option", "config-file")) || args.has("", "setopt", "config", "installroot") {
		return change
	}
	if !sure {
		return unclearJudged
	}
	if pkgRead[p.text(0)] {
		return readJudged
	}
	return change
}

// ruleReadSubs 用于“某几个子命令只读，别的都算 other”的程序。
func ruleReadSubs(c *command, name string, read func(rest []word) bool, other judged) judged {
	p, sure := subcommand(c, name)
	if len(p.pos) > 0 && sure && p.pos[0].static && read(p.pos) {
		return readJudged
	}
	return other
}

// ---- rpm / dpkg ----

func ruleRpm(c *command) judged {
	if len(c.args) > 0 && c.has("q", "query", "verify") &&
		!c.has("eiUFED", "erase", "install", "upgrade", "freshen", "reinstall", "import", "rebuilddb", "initdb", "restore", "setperms", "setugids",
			"pipe", "eval", "define", "undefine", "macros", "rcfile", "specfile", "load") {
		return readJudged
	}
	return judged{L1, "builtin.change", "变更软件包"}
}

var dpkgRead = set("-l -L -s -S -p -c --list --listfiles --status --search --contents --get-selections --print-architecture")

func ruleDpkg(c *command) judged {
	args := c.args
	if len(args) > 0 && args[0].text == "--no-pager" {
		args = args[1:]
	}
	if len(args) > 0 && dpkgRead[args[0].text] {
		return readJudged
	}
	return judged{L1, "builtin.change", "变更软件包"}
}
