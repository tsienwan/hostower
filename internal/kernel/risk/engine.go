package risk

import (
	"bytes"
	"path"
	"regexp"
	"strings"

	"mvdan.cc/sh/v3/expand"
	"mvdan.cc/sh/v3/syntax"
)

// Engine 是判级引擎。内置规则随版本发布；规则包只能在其上加严。
type Engine struct {
	packs []PackRule
}

// New 创建判级引擎。packs 中的规则只参与取最大值，因此无法放宽任何内置判定。
func New(packs ...PackRule) *Engine {
	return &Engine{packs: packs}
}

const maxNesting = 6

// scope 是判级时的上下文：嵌套了几层，之前的 cd 可能进到了哪些目录。
type scope struct {
	depth   int
	dirs    []string            // 相对路径要接在这些目录后面再看
	unknown bool                // 进过看不出是哪里的目录
	vars    map[string][]string // 脚本里只赋过固定值的变量，以及它可能的值；nil 值表示说不准
	loops   []loopVar           // for 循环：循环体里没再赋值的话，变量就是列出来的那几个值
}

type loopVar struct {
	name     string
	from, to syntax.Pos
	vals     []string
}

func (s scope) deeper() scope { s.depth++; s.loops = nil; return s }

// lookup 查一个变量在某个位置可能的值。
func (s scope) lookup(name string, at syntax.Pos) []string {
	for i := len(s.loops) - 1; i >= 0; i-- { // 后记的在里层
		if l := s.loops[i]; l.name == name && at.After(l.from) && l.to.After(at) {
			return l.vals
		}
	}
	return s.vars[name]
}

// variants 列出一个路径参数可能指向的位置：原样、把 $HOME 写成 ~、去掉 ..、接在 cd 进过的目录后面。
func (s scope) variants(p string) []string {
	out := []string{p}
	q := homeTilde(p)
	if q != p {
		out = append(out, q)
	}
	if strings.HasPrefix(q, "~/") && strings.Contains(q, "..") {
		q = path.Clean(q[2:])
	}
	if q == "" || strings.ContainsRune("/~$-", rune(q[0])) {
		return out
	}
	clean := path.Clean(q)
	up := false
	for clean == ".." || strings.HasPrefix(clean, "../") {
		clean, up = strings.TrimPrefix(strings.TrimPrefix(clean, ".."), "/"), true
	}
	if up {
		out = append(out, "/"+clean)
	}
	for _, d := range s.dirs {
		out = append(out, path.Join(d, q))
	}
	return out
}

// knownValues 把只含已知变量的单词展开成所有可能的值；有一处说不准就返回 false。
func (s scope) knownValues(w *syntax.Word) ([]string, bool) {
	out := []string{""}
	var walk func(parts []syntax.WordPart) bool
	walk = func(parts []syntax.WordPart) bool {
		for _, p := range parts {
			var vals []string
			switch x := p.(type) {
			case *syntax.Lit:
				vals = []string{unescape(x.Value)}
			case *syntax.SglQuoted:
				if x.Dollar {
					return false
				}
				vals = []string{x.Value}
			case *syntax.DblQuoted:
				if !walk(x.Parts) {
					return false
				}
				continue
			case *syntax.ParamExp:
				if x.Param == nil || x.Excl || x.Length || x.Width || x.Index != nil || x.Slice != nil || x.Repl != nil || x.Exp != nil {
					return false
				}
				if vals = s.lookup(x.Param.Value, x.Pos()); len(vals) == 0 {
					return false
				}
			default:
				return false
			}
			var next []string
			for _, a := range out {
				for _, b := range vals {
					next = append(next, a+b)
				}
			}
			if out = next; len(out) > 64 {
				return false
			}
		}
		return true
	}
	return out, walk(w.Parts)
}

// learn 收集脚本里的变量：只有全部赋值都是固定内容的才算已知。
func (s scope) learn(file syntax.Node) scope {
	vars := map[string][]string{}
	for k, v := range s.vars {
		vars[k] = v
	}
	var set []*syntax.Lit // 每一处赋值的变量名
	var loops []loopVar
	put := func(name string, w *syntax.Word) {
		old, seen := vars[name]
		if rw := renderWord(w); w != nil && rw.static && (!seen || old != nil) && len(old) < 32 {
			vars[name] = append(old[:len(old):len(old)], rw.text)
			return
		}
		vars[name] = nil
	}
	syntax.Walk(file, func(n syntax.Node) bool {
		switch x := n.(type) {
		case *syntax.Assign:
			if x.Name != nil && !x.Naked {
				set = append(set, x.Name)
				if x.Append || x.Index != nil || x.Array != nil {
					vars[x.Name.Value] = nil
				} else {
					put(x.Name.Value, x.Value)
				}
			}
		case *syntax.ForClause:
			it, ok := x.Loop.(*syntax.WordIter)
			if !ok || it.Name == nil {
				return true
			}
			l := loopVar{name: it.Name.Value, from: x.DoPos, to: x.DonePos}
			for _, w := range it.Items {
				put(it.Name.Value, w)
				rw := renderWord(w)
				if !rw.static || len(it.Items) > 64 {
					l.vals = nil
					break
				}
				l.vals = append(l.vals, rw.text)
			}
			if len(it.Items) == 0 {
				vars[it.Name.Value] = nil
			}
			loops = append(loops, l)
		case *syntax.CallExpr:
			// read、printf -v、getopts、mapfile 之类会给变量赋上运行时的值。
			if len(x.Args) > 0 && !readOnlyVars[x.Args[0].Lit()] {
				for _, a := range x.Args[1:] {
					if name := a.Lit(); name != "" && assignRe.MatchString(name+"=") {
						vars[name] = nil
						set = append(set, a.Parts[0].(*syntax.Lit))
					}
				}
			}
		}
		return true
	})
	s.vars, s.loops = vars, nil
	for _, l := range loops {
		for _, n := range set {
			if n.Value == l.name && n.Pos().After(l.from) && l.to.After(n.Pos()) {
				l.vals = nil // 循环体里又赋了值
			}
		}
		s.loops = append(s.loops, l)
	}
	return s
}

// readOnlyVars 是参数里出现变量名也不会给它赋值的常见命令。
var readOnlyVars = set("echo cat ls grep [ test ps ss df printenv true false")

// enter 记下脚本里 cd / pushd 会进到的目录。
func (s scope) enter(file syntax.Node) scope {
	dirs := append([]string(nil), s.dirs...)
	syntax.Walk(file, func(n syntax.Node) bool {
		c, ok := n.(*syntax.CallExpr)
		if !ok || len(c.Args) == 0 {
			return true
		}
		r := resolve(renderArgs(c.Args))
		if r.name != "cd" && r.name != "pushd" {
			return true
		}
		for _, a := range r.args {
			d := homeTilde(a.text)
			switch {
			case strings.HasPrefix(d, "-"):
				continue
			case !a.static && strings.Contains(d, "$"):
				s.unknown = true
			case len(dirs) < 32:
				next := []string{d}
				if !strings.HasPrefix(d, "/") && !strings.HasPrefix(d, "~") {
					for _, b := range dirs {
						next = append(next, path.Join(b, d))
					}
				}
				dirs = append(dirs, next...)
			}
			break
		}
		return true
	})
	s.dirs = dirs
	return s
}

// Classify 对一段 shell 文本判级：拆成单条命令逐条匹配，取最高等级。
// 解析失败或不认识的命令按 L1 处理，绝不降级。
func (e *Engine) Classify(src string) Verdict {
	return e.classify(src, scope{})
}

func (e *Engine) classify(src string, cx scope) Verdict {
	var v Verdict
	if strings.TrimSpace(src) == "" {
		v.add(Finding{Level: L0, Rule: "empty", Reason: "空命令"})
		return v
	}
	if cx.depth > maxNesting {
		v.add(Finding{Command: clip(src), Level: L2, Rule: "nesting.depth", Reason: "嵌套层数过深，无法可靠判定"})
		return v
	}
	parser := syntax.NewParser(syntax.Variant(syntax.LangBash))
	file, err := parser.Parse(strings.NewReader(src), "")
	if err != nil {
		v.add(Finding{Command: clip(src), Level: L1, Rule: "parse.error", Reason: "无法解析，按变更处理"})
		return v
	}
	cx = cx.learn(file).enter(file)
	syntax.Walk(file, func(n syntax.Node) bool {
		switch x := n.(type) {
		case *syntax.Stmt:
			e.stmt(&v, x, cx)
		case *syntax.CallExpr:
			e.call(&v, x, cx)
		case *syntax.Assign:
			assignment(&v, x)
		case *syntax.WordIter:
			if x.Name != nil && loaderEnvRe.MatchString(x.Name.Value) {
				v.add(loaderFinding(x.Name.Value))
			}
		case *syntax.ParamExp:
			if x.Param != nil && x.Exp != nil && (x.Exp.Op == syntax.AssignUnset || x.Exp.Op == syntax.AssignUnsetOrNull) && loaderEnvRe.MatchString(x.Param.Value) {
				v.add(loaderFinding(x.Param.Value))
			}
		case *syntax.BinaryCmd:
			e.pipe(&v, x)
		case *syntax.FuncDecl:
			if x.Name != nil && callsName(x.Body, x.Name.Value) {
				v.add(Finding{Command: clip(nodeText(x)), Level: L3, Rule: "fork.bomb", Reason: "自我递归的函数（fork 炸弹）"})
			}
		}
		return true
	})
	if len(v.Findings) == 0 {
		v.add(Finding{Level: L0, Rule: "empty", Reason: "没有可执行的命令"})
	}
	return v
}

func loaderFinding(name string) Finding {
	return Finding{Command: name, Level: L1, Rule: "env.override", Reason: "改了程序的查找路径或加载方式，运行的可能不是原来的程序"}
}

// assignment 看一条赋值（单独写的、命令前面的、export 的）会不会换掉后面要运行的程序，或者夹带命令。
func assignment(v *Verdict, a *syntax.Assign) {
	w := renderWord(a.Value)
	if a.Name == nil {
		if !w.static { // export "$x"：变量名都看不出来
			v.add(Finding{Command: clip(nodeText(a)), Level: L1, Rule: "env.dynamic", Reason: "改了程序的查找路径或加载方式，运行的可能不是原来的程序"})
		}
		return
	}
	name := a.Name.Value
	switch {
	case a.Naked && (name == "PATH" || name == "HOME"):
	case name == "PATH" && a.Value != nil && safePath(w):
	case loaderEnvRe.MatchString(name):
		v.add(loaderFinding(name))
	}
	if a.Value != nil && arithInjectionRe.MatchString(quotedText(a.Value)) {
		v.add(Finding{Command: clip(nodeText(a)), Level: L1, Rule: "arith.inject", Reason: "内容里夹带命令替换，可能在算术判断时被执行"})
	}
}

// quotedText 只取单词里原样写着的部分（引号里的、转义的）：正常的命令替换由语法树单独遍历，不算在内。
func quotedText(w *syntax.Word) string {
	var sb strings.Builder
	var walk func(parts []syntax.WordPart, quoted bool)
	walk = func(parts []syntax.WordPart, quoted bool) {
		for _, p := range parts {
			switch x := p.(type) {
			case *syntax.Lit:
				sb.WriteString(unescape(x.Value))
			case *syntax.SglQuoted:
				sb.WriteString(x.Value)
			case *syntax.DblQuoted:
				walk(x.Parts, true)
			default:
				sb.WriteString(" ")
			}
		}
	}
	walk(w.Parts, false)
	return sb.String()
}

// word 是一个已渲染的 shell 单词。static 表示它不含任何运行时展开；split 表示展开后可能变成好几个参数（没加引号的变量、"$@"）。
type word struct {
	text   string
	static bool
	glob   bool
	split  bool
	node   *syntax.Word
}

func renderWord(w *syntax.Word) word {
	out := word{static: true, node: w}
	if w == nil {
		return out
	}
	var sb strings.Builder
	var walk func(parts []syntax.WordPart, quoted bool)
	walk = func(parts []syntax.WordPart, quoted bool) {
		for _, p := range parts {
			switch x := p.(type) {
			case *syntax.Lit:
				if quoted {
					sb.WriteString(x.Value)
				} else {
					val := unescape(x.Value)
					if strings.ContainsAny(x.Value, "*?[") {
						out.glob = true
					}
					sb.WriteString(val)
				}
			case *syntax.SglQuoted:
				val := x.Value
				if x.Dollar { // $'…'：里面的转义要还原；看不懂的转义当作看不出内容
					var ok bool
					if val, ok = ansiC(val); !ok {
						out.static = false
					}
				}
				sb.WriteString(val)
			case *syntax.DblQuoted:
				walk(x.Parts, true)
			case *syntax.ParamExp:
				out.static = false
				sb.WriteString("$")
				if x.Param != nil {
					sb.WriteString(x.Param.Value)
				}
				if !quoted || x.Index != nil || x.Param != nil && x.Param.Value == "@" {
					out.split = true
				}
			default:
				out.static = false
				out.split = out.split || !quoted
				sb.WriteString("$(…)")
			}
		}
	}
	walk(w.Parts, false)
	out.text = sb.String()
	return out
}

// ansiC 还原 $'…' 里的常见转义。遇到按编码写字符的转义（\x2f、\057、\u…）返回 false：那多半是在藏东西。
func ansiC(s string) (string, bool) {
	if !strings.Contains(s, `\`) {
		return s, true
	}
	var sb strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 >= len(s) {
			sb.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 'n':
			sb.WriteByte('\n')
		case 't':
			sb.WriteByte('\t')
		case 'r':
			sb.WriteByte('\r')
		case '\\', '\'', '"', '?':
			sb.WriteByte(s[i])
		default:
			return s, false
		}
	}
	return sb.String(), true
}

func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var sb strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
		}
		sb.WriteByte(s[i])
	}
	return sb.String()
}

func nodeText(n syntax.Node) string {
	var buf bytes.Buffer
	_ = syntax.NewPrinter().Print(&buf, n)
	return strings.TrimSpace(buf.String())
}

func clip(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 200 {
		return s[:200] + "…"
	}
	return s
}

func callsName(n syntax.Node, name string) bool {
	found := false
	if n == nil {
		return false
	}
	syntax.Walk(n, func(n syntax.Node) bool {
		if c, ok := n.(*syntax.CallExpr); ok && len(c.Args) > 0 {
			if w := renderWord(c.Args[0]); w.static && w.text == name {
				found = true
			}
		}
		return !found
	})
	return found
}

// resolved 是剥掉 sudo / env / xargs 等包装之后真正要执行的命令。
type resolved struct {
	name string
	// full 是命令名的原样写法（带路径）。绝大多数规则只看去掉路径的名字，个别规则要认准某个固定位置。
	full      string
	args      []word
	dynamic   bool // 命令名由运行时决定
	bare      bool // 只有包装、没有内层命令
	wrapper   string
	wrapOpts  []option
	stdinArgs bool // 参数来自标准输入（xargs、find -exec）

	script *word    // 整串交给 shell 的内容（watch、env -S、flock -c）
	alt    []word   // 包装带了不认识的选项时，另一种可能的内层命令
	min    judged   // 至少按这个等级
	dirs   []string // 包装指定的工作目录
	out    []word   // 包装会写的文件（time -o）
}

type wrapSpec struct {
	*optSpec
	positional int    // 选项之后要跳过的位置参数个数
	assigns    bool   // 跳过 NAME=VALUE
	min        judged // 换了运行环境的包装：里面的命令至少按这个等级
	dir        string // 指定工作目录的选项
}

var otherEnv = judged{L1, "wrapper.env", "换了运行环境执行命令，按变更处理"}

var wrappers = map[string]wrapSpec{
	"sudo": {optSpec: spec("AbBEeHiKklnNPSsVv", "ughpCDrtUTR",
		"askpass background bell edit set-home help login remove-timestamp reset-timestamp list no-update non-interactive preserve-groups preserve-env stdin shell version validate",
		"user group host prompt close-from chdir role type other-user command-timeout chroot login-class"), assigns: true, dir: "D chdir"},
	"doas": {optSpec: spec("nsL", "uCa", "", "")},
	"env": {optSpec: spec("i0v", "uCS", "ignore-environment null debug block-signal default-signal ignore-signal list-signal-handling version help", "unset chdir split-string"),
		assigns: true, dir: "C chdir"},
	"nohup":   {optSpec: spec("", "", "version help", "")},
	"setsid":  {optSpec: spec("cfwVh", "", "ctty fork wait version help", "")},
	"exec":    {optSpec: spec("cl", "a", "", "")},
	"builtin": {optSpec: spec("", "", "", "")},
	"command": {optSpec: spec("p", "", "", "")},
	"nice":    {optSpec: spec("0123456789", "n", "version help", "adjustment")},
	"ionice":  {optSpec: spec("tVh", "cnpPu", "ignore version help", "class classdata pid pgid uid")},
	"time":    {optSpec: spec("pavqV", "fo", "portability append verbose quiet version help", "format output")},
	"timeout": {optSpec: spec("v", "sk", "preserve-status foreground verbose version help", "signal kill-after"), positional: 1},
	"stdbuf":  {optSpec: spec("", "ioe", "version help", "input output error")},
	"watch":   {optSpec: spec("bcCegprtwxfvh", "nqs", "beep color no-color errexit chgexit precise no-rerun no-title no-wrap exec follow differences version help", "interval equexit shotsdir").optional("d")},
	"xargs": {optSpec: spec("0rtpxo", "InPLdEsa", "null no-run-if-empty verbose interactive exit open-tty show-limits replace eof max-lines version help",
		"max-args max-procs delimiter max-chars arg-file process-slot-var").optional("iel")},

	"busybox":     {optSpec: spec("", "", "list list-full help", ""), min: otherEnv},
	"toybox":      {optSpec: spec("", "", "long help version", ""), min: otherEnv},
	"runuser":     {optSpec: spec("lmpfPTVh", "ugGcsw", "login preserve-environment fast pty no-pty version help", "user group supp-group command session-command shell whitelist-environment"), min: otherEnv},
	"flock":       {optSpec: spec("sxeunoFvVh", "wE", "shared exclusive unlock nonblock nb close no-fork verbose version help", "wait timeout conflict-exit-code"), positional: 1, min: otherEnv},
	"chroot":      {optSpec: spec("", "", "skip-chdir version help", "userspec groups"), positional: 1, min: otherEnv},
	"nsenter":     {optSpec: spec("aFeZcVh", "tSG", "all no-fork preserve-credentials follow-context env join-cgroup version help mount uts ipc net pid user cgroup time root wd wdns", "target setuid setgid").optional("muinpUCTrwW"), min: otherEnv},
	"unshare":     {optSpec: spec("frcVh", "SGRw", "fork map-root-user map-current-user mount-proc keep-caps kill-child setgroups propagation version help mount uts ipc net pid user cgroup time", "setuid setgid root wd map-user map-group").optional("muinpUCT"), min: otherEnv},
	"setpriv":     {optSpec: spec("dVh", "", "dump no-new-privs nnp init-groups clear-groups keep-groups reset-env version help", "reuid regid groups inh-caps ambient-caps bounding-set securebits pdeathsig selinux-label apparmor-profile"), min: otherEnv},
	"systemd-run": {optSpec: spec("rtPqGSdh", "upEMH", "no-ask-password scope user system remain-after-exit send-sighup same-dir pty pipe quiet collect shell wait no-block slice-inherit version help", "unit property description slice service-type uid gid nice working-directory setenv on-active on-boot on-startup on-unit-active on-unit-inactive on-calendar path-property socket-property timer-property machine host"), min: otherEnv},
}

func resolve(args []word) resolved {
	var r resolved
	r.min = readJudged
	for i := 0; i < 8; i++ {
		if len(args) == 0 {
			r.bare = true
			return r
		}
		if !args[0].static {
			r.dynamic = true
			r.args = args
			return r
		}
		name := path.Base(args[0].text)
		// command -v / -V 是查命令在哪（只读），交给规则表；command [-p] 程序 … 等于直接运行那个程序。
		if name == "command" && len(args) > 1 && args[1].static && (args[1].text == "-v" || args[1].text == "-V") {
			r.name, r.full, r.args = name, args[0].text, args[1:]
			return r
		}
		w, ok := wrappers[name]
		if !ok {
			r.name, r.full, r.args = name, args[0].text, args[1:]
			return r
		}
		r.wrapper = name
		if name == "xargs" {
			r.stdinArgs = true
		}
		if !trustedProgram(args[0].text) {
			r.min = r.min.max(untrustedJudged)
		}
		r.min = r.min.max(w.min)
		p := parseArgs(args[1:], w.optSpec, false)
		if name == "env" { // 单独一个 - 等于 -i
			for len(p.pos) > 0 && p.pos[0].static && p.pos[0].text == "-" {
				p.pos = p.pos[1:]
			}
		}
		r.wrapOpts = p.opts
		rest := p.pos
		if p.unknown {
			r.min = r.min.max(unclearJudged)
			if len(rest) > 1 {
				r.alt = rest[1:]
			}
		}
		for _, o := range p.opts {
			switch {
			case w.dir != "" && hasField(w.dir, o.name):
				r.dirs = append(r.dirs, o.val.text)
			case name == "sudo" && (o.name == "R" || o.name == "chroot"):
				r.min = r.min.max(otherEnv)
			case name == "sudo" && (o.name == "e" || o.name == "edit"):
				r.name, r.full, r.args = "sudoedit", "sudoedit", rest
				return r
			case name == "runuser" && (o.name == "c" || o.name == "session-command"):
				r.script = &o.val
				return r
			case name == "time" && (o.name == "o" || o.name == "output"):
				r.out = append(r.out, o.val)
			case name == "env" && (o.name == "S" || o.name == "split-string"):
				s := word{text: strings.TrimSpace(o.val.text + " " + joinWords(rest)), static: o.val.static && allStatic(rest)}
				r.script = &s
				return r
			}
		}
		for w.assigns && len(rest) > 0 && rest[0].static && isAssign(rest[0].text) {
			key, val, _ := strings.Cut(rest[0].text, "=")
			if loaderEnvRe.MatchString(key) && !(key == "PATH" && safePath(word{text: val})) {
				r.min = r.min.max(judged{L1, "env.override", "改了程序的查找路径或加载方式，运行的可能不是原来的程序"})
			}
			rest = rest[1:]
		}
		for k := 0; k < w.positional && len(rest) > 0; k++ {
			rest = rest[1:]
		}
		switch {
		case name == "runuser" && !p.has("u", "user"): // runuser [-] 用户 [-c 命令]：和 su 一样
			r.name, r.full, r.args = "su", "su", args[1:]
			return r
		case name == "watch" && len(rest) > 0 && !p.has("x", "exec"):
			// watch 把参数拼成一串交给 sh -c。
			s := word{text: joinWords(rest), static: allStatic(rest)}
			r.script = &s
			return r
		case name == "flock" && len(rest) > 1 && (rest[0].text == "-c" || rest[0].text == "--command"):
			r.script = &rest[1]
			return r
		}
		args = rest
	}
	r.dynamic = true
	return r
}

var untrustedJudged = judged{L1, "command.path", "运行的不是系统目录里的程序，按变更处理"}

// trustedProgram 报告命令名的写法是不是在说系统里的那个程序：不带路径，或者就在系统的程序目录里。
func trustedProgram(full string) bool {
	return !strings.Contains(full, "/") || trustedDirs[path.Dir(full)] && path.Clean(full) == full
}

func hasField(fields, s string) bool {
	for _, f := range strings.Fields(fields) {
		if f == s {
			return true
		}
	}
	return false
}

var assignRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

func isAssign(s string) bool { return assignRe.MatchString(s) }

// renderArgs 渲染一条命令的参数。花括号展开（{shadow,passwd}）在这里做掉，后面的规则看到的就是展开后的参数。
func renderArgs(ws []*syntax.Word) []word {
	out := make([]word, 0, len(ws))
	for _, w := range ws {
		braces := *w
		if !syntax.SplitBraces(&braces) {
			out = append(out, renderWord(w))
			continue
		}
		n := 0
		for x, err := range expand.BracesSeq(nil, &braces) {
			if n++; err != nil || n > 256 {
				out = append(out, word{text: "$(…)", split: true, node: w})
				break
			}
			rw := renderWord(x)
			rw.node = w
			out = append(out, rw)
		}
	}
	return out
}

var shells = set("sh bash zsh dash ksh ash fish su")
var interpreters = set("python python2 python3 perl ruby node nodejs php lua")
var fetchers = set("curl wget nc ncat netcat fetch aria2c socat")

func set(s string) map[string]bool {
	m := map[string]bool{}
	for _, f := range strings.Fields(s) {
		m[f] = true
	}
	return m
}

// containsFetch 报告节点里是否有从网络取内容的命令。
func containsFetch(n syntax.Node) bool {
	found := false
	if n == nil {
		return false
	}
	syntax.Walk(n, func(n syntax.Node) bool {
		if c, ok := n.(*syntax.CallExpr); ok && len(c.Args) > 0 {
			if r := resolve(renderArgs(c.Args)); fetchers[r.name] {
				found = true
			}
		}
		return !found
	})
	return found
}

// scriptArg 找出 `sh -c <脚本>` 里的脚本和它后面的参数；ok=false 表示没有 -c。
func scriptArg(args []word) (script word, rest []word, ok bool, hasFile bool) {
	for i, a := range args {
		if !a.static {
			hasFile = true
			continue
		}
		if strings.HasPrefix(a.text, "-") && !strings.HasPrefix(a.text, "--") && strings.Contains(a.text, "c") {
			// -c 后面还可以接别的选项，第一个不是选项的才是脚本。
			j := i + 1
			for j < len(args) && args[j].static && len(args[j].text) > 1 && (args[j].text[0] == '-' || args[j].text[0] == '+') {
				j++
			}
			if j < len(args) {
				return args[j], args[j+1:], true, false
			}
			return word{}, nil, false, false
		}
		if a.text == "--command" && i+1 < len(args) {
			return args[i+1], args[i+2:], true, false
		}
		if !strings.HasPrefix(a.text, "-") {
			hasFile = true
		}
	}
	return word{}, nil, false, hasFile
}

// shellSetup 认 shell 启动时会先读别的文件、先跑别的命令的写法（bash --rcfile、fish -C）。
func shellSetup(args []word) bool {
	for _, a := range args {
		t := a.text
		if !strings.HasPrefix(t, "-") {
			return false
		}
		if strings.HasPrefix(t, "--rcfile") || strings.HasPrefix(t, "--init") || !strings.HasPrefix(t, "--") && strings.Contains(t, "C") {
			return true
		}
	}
	return false
}

func (e *Engine) stmt(v *Verdict, s *syntax.Stmt, cx scope) {
	var target resolved
	if c, ok := s.Cmd.(*syntax.CallExpr); ok && len(c.Args) > 0 {
		target = resolve(renderArgs(c.Args))
	}
	// 这条命令是不是在写 compose 文件：重定向到 compose 文件，或者 tee compose 文件。
	compose, yaml := false, false
	for _, r := range s.Redirs {
		switch r.Op {
		case syntax.RdrOut, syntax.AppOut, syntax.RdrClob, syntax.AppClob, syntax.RdrAll, syntax.AppAll, syntax.RdrAllClob, syntax.AppAllClob:
			if w := renderWord(r.Word); isComposeFile(w.text) {
				compose = true
			} else if isYAMLFile(w.text) {
				yaml = true
			}
		}
	}
	if target.name == "tee" {
		for _, a := range target.args {
			if isComposeFile(a.text) {
				compose = true
			} else if isYAMLFile(a.text) {
				yaml = true
			}
		}
	}
	for _, r := range s.Redirs {
		switch r.Op {
		case syntax.RdrOut, syntax.AppOut, syntax.RdrClob, syntax.AppClob,
			syntax.RdrAll, syntax.AppAll, syntax.RdrAllClob, syntax.AppAllClob, syntax.RdrInOut:
			w := renderWord(r.Word)
			text := ">" + " " + w.text
			if harmlessSink(w.text) {
				continue
			}
			j := judged{L1, "redirect.write", "写文件"}
			if !w.static {
				j = judged{L1, "redirect.dynamic", "重定向到运行时才确定的路径"}
			}
			for _, p := range cx.variants(w.text) {
				if lvl, reason := WritePathLevel(p); lvl == L3 {
					j = j.max(judged{lvl, "redirect.blockdev", reason})
				} else {
					j = j.max(judged{lvl, "redirect.write", reason})
				}
			}
			if w.glob && globHits(w.text, criticalSamples) {
				j = j.max(judged{L2, "redirect.write", "修改登录、提权或防火墙相关配置"})
			}
			if r.Op == syntax.RdrInOut && secretWord(cx, w) {
				j = judged{L3, "secret.read", "读取私钥或凭据文件"}
			}
			v.add(Finding{Command: text, Level: j.lvl, Rule: j.rule, Reason: j.reason})
		case syntax.RdrIn:
			w := renderWord(r.Word)
			switch {
			case secretWord(cx, w):
				v.add(Finding{Command: "< " + w.text, Level: L3, Rule: "secret.read", Reason: "读取私钥或凭据文件"})
			case w.static:
			default:
				vals, known := cx.knownValues(r.Word)
				for _, val := range vals {
					switch glob := strings.ContainsAny(val, "*?["); {
					case !known:
					case secretWord(cx, word{text: val, static: true, glob: glob}):
						v.add(Finding{Command: "< " + w.text, Level: L3, Rule: "secret.read", Reason: "读取私钥或凭据文件"})
					case glob && globHits(val, secretSamples):
						v.add(Finding{Command: "< " + w.text, Level: L1, Rule: scanJudged.rule, Reason: scanJudged.reason})
					}
				}
				if !known && !plainTail(w.text) {
					v.add(Finding{Command: "< " + w.text, Level: L1, Rule: "args.dynamic", Reason: "读取的路径由运行时决定，无法静态判定"})
				}
			}
		case syntax.Hdoc, syntax.DashHdoc, syntax.WordHdoc:
			if compose {
				body := r.Hdoc
				if r.Op == syntax.WordHdoc {
					body = r.Word
				}
				if w := renderWord(body); !w.static {
					v.add(Finding{Command: clip(nodeText(s)), Level: L2, Rule: "compose.dynamic", Reason: "写进 compose 文件的内容有运行时展开，无法静态判定"})
				} else {
					for _, f := range ComposeFindings(w.text) {
						v.add(f)
					}
				}
				continue
			}
			if yaml {
				body := r.Hdoc
				if r.Op == syntax.WordHdoc {
					body = r.Word
				}
				if w := renderWord(body); composeLike(w.text) {
					if !w.static {
						v.add(Finding{Command: clip(nodeText(s)), Level: L2, Rule: "compose.dynamic", Reason: "写进 compose 文件的内容有运行时展开，无法静态判定"})
					}
					for _, f := range ComposeFindings(w.text) {
						v.add(f)
					}
				}
			}
			inside := containerShell(target)
			if !shells[target.name] && !interpreters[target.name] && !inside {
				continue
			}
			body := r.Hdoc
			if r.Op == syntax.WordHdoc {
				body = r.Word
			}
			w := renderWord(body)
			if inside && w.static {
				// 和 docker exec 容器 sh -c '…' 一样：只把高危的带出来，容器里的 AI 助手不算。
				inner := e.classify(w.text, cx.deeper())
				for _, f := range inner.Findings {
					if f.Level >= L2 && !strings.HasPrefix(f.Rule, "agent.") {
						f.Level = L2
						v.add(f)
					}
				}
			} else if shells[target.name] && w.static {
				inner := e.classify(w.text, cx.deeper())
				for _, f := range inner.Findings {
					v.add(f)
				}
			} else {
				v.add(Finding{Command: clip(nodeText(s)), Level: L2, Rule: "shell.stdin", Reason: "交给解释器执行的内容无法静态判定"})
			}
		}
	}
}

func (e *Engine) pipe(v *Verdict, b *syntax.BinaryCmd) {
	if b.Op != syntax.Pipe && b.Op != syntax.PipeAll {
		return
	}
	c, ok := b.Y.Cmd.(*syntax.CallExpr)
	if !ok || len(c.Args) == 0 {
		return
	}
	r := resolve(renderArgs(c.Args))
	text := clip(nodeText(b))
	if containerShell(r) {
		v.add(Finding{Command: text, Level: L2, Rule: "pipe.shell", Reason: "管道内容交给解释器执行，无法静态判定"})
		return
	}
	if !shells[r.name] && !interpreters[r.name] {
		return
	}
	if _, _, hasScript, hasFile := scriptArg(r.args); hasScript || hasFile {
		return
	}
	if containsFetch(b.X) {
		v.add(Finding{Command: text, Level: L3, Rule: "pipe.remote-shell", Reason: "把下载的内容直接交给解释器执行（先下载成文件、看过再执行，一般按 L1 处理）"})
		return
	}
	v.add(Finding{Command: text, Level: L2, Rule: "pipe.shell", Reason: "管道内容交给解释器执行，无法静态判定"})
}

func (e *Engine) call(v *Verdict, c *syntax.CallExpr, cx scope) {
	if len(c.Args) == 0 {
		return // 只有赋值；右侧的命令替换会被单独遍历
	}
	args := renderArgs(c.Args)
	text := clip(nodeText(c))
	f := e.classifyCall(v, args, text, cx, false)
	if f != nil {
		v.add(*f)
	}
}

// classifyCall 判定一条简单命令。可能直接向 v 追加（递归脚本），也可能返回一条 Finding。
func (e *Engine) classifyCall(v *Verdict, args []word, text string, cx scope, stdinArgs bool) *Finding {
	if cx.depth > maxNesting {
		return &Finding{Command: text, Level: L2, Rule: "nesting.depth", Reason: "嵌套层数过深，无法可靠判定"}
	}
	r := resolve(args)
	r.stdinArgs = r.stdinArgs || stdinArgs
	cx.dirs = append(cx.dirs[:len(cx.dirs):len(cx.dirs)], r.dirs...)
	// 包装带了不认识的选项时，第一个词可能只是那个选项的值：把后一个词当命令再判一遍，只取高危的。
	if len(r.alt) > 0 {
		if f := e.classifyCall(v, r.alt, text, cx.deeper(), stdinArgs); f != nil && f.Level >= L2 {
			v.add(*f)
		}
	}
	for _, o := range r.wrapOpts { // xargs -a /etc/shadow echo
		if secretWord(cx, o.val) {
			return &Finding{Command: text, Level: L3, Rule: "secret.read", Reason: "读取或外传私钥、凭据文件"}
		}
	}
	for _, w := range r.out {
		lvl, reason := WritePathLevel(w.text)
		r.min = r.min.max(judged{lvl, "redirect.write", reason})
	}
	f := e.classifyResolved(v, r, text, cx)
	if r.min.lvl > L0 && (f == nil || f.Level < r.min.lvl) {
		f = &Finding{Command: text, Level: r.min.lvl, Rule: r.min.rule, Reason: r.min.reason}
	}
	return f
}

func (e *Engine) classifyResolved(v *Verdict, r resolved, text string, cx scope) *Finding {
	switch {
	case r.script != nil:
		if !r.script.static {
			return &Finding{Command: text, Level: L2, Rule: "shell.dynamic", Reason: "交给 shell 的脚本无法静态判定"}
		}
		e.mergeNested(v, r.script.text, cx)
		return nil
	case r.dynamic:
		return &Finding{Command: text, Level: L1, Rule: "command.dynamic", Reason: "命令名由运行时决定，按变更处理"}
	case r.bare:
		if r.stdinArgs && r.wrapper != "xargs" {
			return &Finding{Command: text, Level: L1, Rule: "command.dynamic", Reason: "命令名由运行时决定，按变更处理"}
		}
		return bareWrapper(r, text)
	}

	// shell / eval：能看到脚本就递归判级，看不到就按高危处理。
	if shells[r.name] || r.name == "eval" {
		for _, a := range r.args {
			if a.node != nil && containsFetch(a.node) {
				return &Finding{Command: text, Level: L3, Rule: "shell.remote", Reason: "把下载的内容直接交给解释器执行（先下载成文件、看过再执行，一般按 L1 处理）"}
			}
		}
		if r.name == "eval" {
			if allStatic(r.args) {
				e.mergeNested(v, joinWords(r.args), cx)
				return nil
			}
			return &Finding{Command: text, Level: L2, Rule: "eval.dynamic", Reason: "eval 的内容无法静态判定"}
		}
		script, rest, ok, _ := scriptArg(r.args)
		if ok {
			if !script.static {
				return &Finding{Command: text, Level: L2, Rule: "shell.dynamic", Reason: "交给 shell 的脚本无法静态判定"}
			}
			e.mergeNested(v, script.text, cx)
			// 脚本后面的参数在脚本里是 $0、$1……：里面有凭据路径或高危命令时不能放过。
			for _, a := range rest {
				if secretWord(cx, a) {
					return &Finding{Command: text, Level: L3, Rule: "secret.read", Reason: "读取或外传私钥、凭据文件"}
				}
			}
			if len(rest) > 1 && strings.Contains(script.text, "$") {
				if f := e.classifyCall(v, rest[1:], text, cx.deeper(), false); f != nil && f.Level >= L2 {
					return f
				}
			}
			if shellSetup(r.args) {
				return &Finding{Command: text, Level: L1, Rule: "shell.script", Reason: "运行脚本文件或交互 shell，内容未知"}
			}
			if !trustedProgram(r.full) {
				return &Finding{Command: text, Level: untrustedJudged.lvl, Rule: untrustedJudged.rule, Reason: untrustedJudged.reason}
			}
			return nil
		}
		return &Finding{Command: text, Level: L1, Rule: "shell.script", Reason: "运行脚本文件或交互 shell，内容未知"}
	}

	// trap '脚本' 信号…：脚本在收到信号或退出时执行，和直接写出来一样判级。
	if r.name == "trap" {
		args := r.args
		for len(args) > 0 && args[0].static && args[0].text == "--" {
			args = args[1:]
		}
		if len(args) > 1 {
			if !args[0].static {
				return &Finding{Command: text, Level: L2, Rule: "shell.dynamic", Reason: "交给 shell 的脚本无法静态判定"}
			}
			if s := args[0].text; s != "" && !strings.HasPrefix(s, "-") {
				e.mergeNested(v, s, cx)
			}
		}
	}

	// script -c '命令' 记录文件：在伪终端里执行那条命令，并把输出写进文件。
	if r.name == "script" {
		if s, _, ok, _ := scriptArg(r.args); ok {
			if !s.static {
				return &Finding{Command: text, Level: L2, Rule: "shell.dynamic", Reason: "交给 shell 的脚本无法静态判定"}
			}
			e.mergeNested(v, s.text, cx)
		}
	}

	cmd := &command{name: r.name, full: r.full, args: r.args, stdinArgs: r.stdinArgs, cx: cx}
	// tar -C、git -C、make -C：后面的相对路径在那个目录里。
	for i, a := range cmd.args {
		if d := strings.TrimPrefix(a.text, "--directory="); d != a.text {
			cmd.cx.dirs = append(cmd.cx.dirs, d)
		} else if (a.text == "-C" || a.text == "--directory") && i+1 < len(cmd.args) {
			cmd.cx.dirs = append(cmd.cx.dirs, cmd.args[i+1].text)
		}
	}
	j := builtin(e, v, cmd)
	f := &Finding{Command: text, Level: j.lvl, Rule: j.rule, Reason: j.reason}
	raise := func(j judged) {
		if j.lvl > f.Level {
			f.Level, f.Rule, f.Reason = j.lvl, j.rule, j.reason
		}
	}
	changes := f.Level == L1
	if cmd.full != AgentPath && !trustedProgram(cmd.full) {
		raise(untrustedJudged)
	}

	// 私钥与凭据文件：除了只看元数据的命令，任何引用都禁止。
	if !metadataOnly(cmd) {
		for i, a := range cmd.args {
			if i > 0 && cmd.args[i-1].text == "-i" && usesIdentity[cmd.name] {
				continue
			}
			if secretWord(cmd.cx, a) || scriptedReaders[cmd.name] && mentionsSecret(a.text) {
				return &Finding{Command: text, Level: L3, Rule: "secret.read", Reason: "读取或外传私钥、凭据文件"}
			}
			if contentReaders[cmd.name] && (a.glob && globHits(a.text, secretSamples) || rawMemory(a.text)) {
				raise(scanJudged)
			}
		}
		if scansSecrets(cmd) {
			raise(scanJudged)
		}
	}
	// 修改登录、提权、防火墙相关配置，或者和 Docker 的控制套接字打交道：变更升为高危。
	if changes {
		for _, a := range cmd.args {
			if criticalWord(cmd.cx, a) {
				raise(judged{L2, "config.critical", "修改登录、提权或防火墙相关配置"})
			}
			if hostSocketRe.MatchString(a.text) {
				raise(judged{L2, "container.escape", "经由 Docker 的控制套接字操作（等同 root）"})
			}
		}
	}
	if f.Level == L0 {
		switch {
		// 读内容的命令如果参数要到运行时才确定，无法保证它不读敏感文件。
		case contentReaders[cmd.name] && (cmd.stdinArgs || !allStatic(cmd.args) || cx.unknown && len(cmd.pos()) > 0 && relativeArgs(cmd)):
			raise(judged{L1, "args.dynamic", "读取的路径由运行时决定，无法静态判定"})
		// 参数还要从标准输入里来：带子命令的程序到时候做什么说不准。
		case cmd.stdinArgs && !readOnly[cmd.name] && len(cmd.pos()) == 0:
			raise(judged{L1, "args.dynamic", "参数由运行时决定，无法静态判定"})
		case evaluatesArith[cmd.name]:
			for _, a := range cmd.args {
				if a.node != nil && arithInjectionRe.MatchString(quotedText(a.node)) {
					raise(judged{L1, "arith.inject", "内容里夹带命令替换，可能在算术判断时被执行"})
				}
				if setsVariables[cmd.name] && loaderEnvRe.MatchString(a.text) {
					raise(judged{L1, "env.override", "改了程序的查找路径或加载方式，运行的可能不是原来的程序"})
				}
			}
		}
	}
	// 规则包：只能加严。
	joined := joinWords(cmd.args)
	for _, p := range e.packs {
		if p.Level > f.Level && p.matches(cmd.name, joined) {
			f.Level, f.Rule, f.Reason = p.Level, "pack."+p.ID, p.Reason
		}
	}
	return f
}

var scanJudged = judged{L1, "secret.scan", "可能读到这个目录里的私钥或凭据"}

// evaluatesArith 是会把参数当算术算、或者给变量赋值的内建命令。
var evaluatesArith = set("test [ let printf read getopts unset wait")
var setsVariables = set("printf read getopts let")

// relativeArgs 报告有没有相对路径的参数。
func relativeArgs(c *command) bool {
	for _, p := range c.pos() {
		if p != "" && p[0] != '/' && p[0] != '~' {
			return true
		}
	}
	return false
}

func (e *Engine) mergeNested(v *Verdict, script string, cx scope) {
	inner := e.classify(script, cx.deeper())
	for _, f := range inner.Findings {
		v.add(f)
	}
}

func bareWrapper(r resolved, text string) *Finding {
	if r.wrapper == "sudo" || r.wrapper == "doas" {
		for _, o := range r.wrapOpts {
			if set("l v k V list validate version reset-timestamp h help")[o.name] {
				return &Finding{Command: text, Level: L0, Rule: "sudo.query", Reason: "只读"}
			}
		}
		return &Finding{Command: text, Level: L1, Rule: "sudo.shell", Reason: "提权 shell，内容未知"}
	}
	return &Finding{Command: text, Level: L0, Rule: "wrapper.bare", Reason: "只读"}
}

func allStatic(ws []word) bool {
	for _, w := range ws {
		if !w.static {
			return false
		}
	}
	return true
}

func joinWords(ws []word) string {
	parts := make([]string, len(ws))
	for i, w := range ws {
		parts[i] = w.text
	}
	return strings.Join(parts, " ")
}

// pathCandidates 把 `of=/dev/sda`、`--file=/etc/shadow`、`-f/etc/shadow`、`@/etc/shadow`、`file:///etc/shadow` 这类参数拆出路径部分。
func pathCandidates(s string) []string {
	out := []string{s}
	add := func(p string) {
		if p != "" {
			out = append(out, p)
		}
	}
	strip := func(p string) {
		if len(p) > 1 && (p[0] == '@' || p[0] == '<') { // curl -d @文件、-F 名字=<文件
			p, _, _ = strings.Cut(p[1:], ";")
			add(p)
		}
		if len(p) > 7 && strings.EqualFold(p[:7], "file://") {
			if i := strings.IndexByte(p[7:], '/'); i >= 0 {
				add(p[7+i:])
			}
		}
	}
	strip(s)
	if i := strings.IndexByte(s, '='); i >= 0 && i+1 < len(s) {
		add(s[i+1:])
		strip(s[i+1:])
	}
	if len(s) > 2 && s[0] == '-' && s[1] != '-' {
		if i := strings.IndexAny(s, "/~"); i > 0 {
			add(s[i:])
		}
		strip(s[2:])
	}
	return out
}
