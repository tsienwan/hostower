package risk

import (
	"path"
	"strings"
)

// 容器命令的判级。能让容器拿到宿主机级权限的写法一律 L2，和 compose 文件的检查（compose.go）用同一套挂载判断。

var (
	dockerGlobal  = spec("Dv", "cHl", "debug tls tlsverify version help", "context host log-level tlscacert tlscert tlskey")
	composeGlobal = spec("vh", "fp", "verbose compatibility dry-run all-resources version help", "file project-name profile project-directory env-file ansi parallel progress workdir")
	helpOnly      = spec("h", "", "help", "")
	dockerRun     = spec("ditPqT", "acehlmpuvw",
		"detach init interactive no-healthcheck oom-kill-disable privileged publish-all read-only rm sig-proxy tty disable-content-trust quiet use-api-socket help "+
			"build no-TTY no-deps quiet-build quiet-pull remove-orphans service-ports use-aliases",
		"add-host annotation attach blkio-weight blkio-weight-device cap-add cap-drop cgroup-parent cgroupns cidfile cpu-count cpu-percent cpu-period cpu-quota "+
			"cpu-rt-period cpu-rt-runtime cpu-shares cpus cpuset-cpus cpuset-mems detach-keys device device-cgroup-rule device-read-bps device-read-iops device-write-bps "+
			"device-write-iops dns dns-option dns-search domainname entrypoint env env-file env-from-file expose gpus group-add health-cmd health-interval health-retries "+
			"health-start-interval health-start-period health-timeout hostname index ip ip6 ipc isolation label label-file link link-local-ip log-driver log-opt mac-address "+
			"memory memory-reservation memory-swap memory-swappiness mount name net network net-alias network-alias oom-score-adj pid pids-limit platform publish pull "+
			"restart runtime security-opt shm-size stop-signal stop-timeout storage-opt sysctl tmpfs ulimit user userns uts volume volume-driver volumes-from workdir "+
			"mode replicas constraint limit-cpu limit-memory reserve-cpu reserve-memory config secret mount-add network-add host update-delay")
	volumeCreate = spec("", "do", "help", "driver label name opt availability group limit-bytes required-bytes scope secret sharing topology-preferred topology-required type")

	dockerRead       = set("ps images logs inspect stats version info top port diff history events search")
	dockerGroupRead  = set("ls list ps inspect logs stats top port diff history df info events show")
	composeRead      = set("ps images logs ls list top port version events stats config")
	dockerGroups     = set("container image network volume system context node service stack plugin secret config builder buildx manifest swarm trust")
	dockerHostScopes = set("pid net network ipc uts userns cgroupns network-add")
)

type judged struct {
	lvl          Level
	rule, reason string
}

func (a judged) max(b judged) judged {
	if b.lvl > a.lvl {
		return b
	}
	return a
}

var (
	readJudged    = judged{L0, "builtin.read", "只读"}
	unclearJudged = judged{L1, "args.unknown", "带了不认识的选项或看不全的参数，无法确认只读"}
	escapeJudged  = judged{L2, "container.escape", "容器获得宿主机级权限"}
)

func ruleDocker(e *Engine, c *command) judged {
	if c.name == "docker-compose" || c.name == "podman-compose" {
		return dockerCompose(e, c.args)
	}
	p := parseArgs(c.args, dockerGlobal, false)
	return sureOrBoth(&p, func(rest []word) judged { return dockerVerb(e, rest) })
}

// sureOrBoth 对子命令判级。前面有看不明白的选项时，分不清第一个词是选项的值还是子命令：两种都算一遍，取高的，并且不给只读。
func sureOrBoth(p *parsedArgs, judge func(rest []word) judged) judged {
	j := readJudged
	if len(p.pos) > 0 {
		j = judge(p.pos)
	}
	if p.ok() {
		return j
	}
	if len(p.pos) > 1 {
		j = j.max(judge(p.pos[1:]))
	}
	return unclearJudged.max(j)
}

func dockerVerb(e *Engine, rest []word) judged {
	if !rest[0].static {
		return unclearJudged
	}
	sub := rest[0].text
	args := rest[1:]
	switch sub {
	case "compose":
		return dockerCompose(e, args)
	case "run", "create", "exec":
		return containerRun(e, sub, args)
	}
	if dockerRead[sub] {
		return readJudged
	}
	if !dockerGroups[sub] {
		return judged{L1, "builtin.change", "变更容器"}
	}
	p := parseArgs(args, helpOnly, false)
	return sureOrBoth(&p, func(rest []word) judged {
		verb, args := rest[0].text, rest[1:]
		has := func(shorts string, longs ...string) bool { return (&command{args: args}).has(shorts, longs...) }
		switch {
		case verb == "prune", sub == "volume" && (verb == "rm" || verb == "remove"):
			return judged{L2, "data.delete", "删除容器数据卷或批量清理"}
		case sub == "container" && (verb == "run" || verb == "create" || verb == "exec"),
			sub == "service" && (verb == "create" || verb == "update"):
			return containerRun(e, verb, args)
		case sub == "volume" && verb == "create":
			q := parseArgs(args, volumeCreate, true)
			for _, o := range q.values("o", "opt") {
				if k, v, _ := strings.Cut(o.text, "="); k == "device" && mountRisk(v) != "" {
					return escapeJudged
				}
			}
			if q.dynamic {
				return escapeJudged
			}
		case sub == "plugin" && set("install enable set create upgrade")[verb]:
			return judged{L2, "container.escape", "Docker 插件在宿主机上以特权运行"}
		case sub == "buildx" && verb == "history":
			if len(args) > 0 && set("ls logs inspect")[args[0].text] {
				return readJudged
			}
		case sub == "buildx" && verb == "inspect" && has("", "bootstrap"):
		case sub == "buildx" && (verb == "du" || verb == "version"), dockerGroupRead[verb]:
			return readJudged
		}
		return judged{L1, "builtin.change", "变更容器资源"}
	})
}

func dockerCompose(e *Engine, args []word) judged {
	p := parseArgs(args, composeGlobal, false)
	return sureOrBoth(&p, func(rest []word) judged {
		verb, args := rest[0].text, rest[1:]
		sub := &command{args: args}
		switch {
		case !rest[0].static:
			return unclearJudged
		case verb == "down" && (sub.has("v", "volumes") || !allStatic(args)):
			return judged{L2, "data.delete", "删除容器数据卷或批量清理"}
		case verb == "run" || verb == "exec" || verb == "create":
			return containerRun(e, verb, args)
		case verb == "config" && (sub.has("o", "output") || !allStatic(args)):
			return judged{L1, "builtin.change", "写文件"}
		case composeRead[verb]:
			return readJudged
		}
		return judged{L1, "builtin.change", "变更容器资源"}
	})
}

// containerRun 检查 run / create / exec 的选项有没有把宿主机交给容器，再看在容器里跑的命令。
func containerRun(e *Engine, verb string, args []word) judged {
	p := parseArgs(args, dockerRun, false)
	scan := p
	if !p.ok() {
		// 看不清哪个参数是镜像名：把所有参数都当选项看一遍。
		scan = parseArgs(args, dockerRun, true)
		if p.dynamic {
			return judged{L2, "container.escape", "容器的参数用了变量，看不出有没有交出宿主机的权限"}
		}
	}
	mounted := false
	for _, o := range scan.opts {
		v := o.val.text
		switch o.name {
		case "privileged", "use-api-socket":
			if v != "false" {
				return escapeJudged
			}
		case "volumes-from", "device", "device-cgroup-rule", "cap-add":
			return escapeJudged
		case "v", "volume":
			src, _, bind := strings.Cut(v, ":")
			mounted = true
			if bind && mountRisk(src) != "" {
				return escapeJudged
			}
		case "mount", "mount-add":
			mounted = true
			if mountSpecRisk(v) {
				return escapeJudged
			}
		case "security-opt":
			if weakSecurityOpt(v) {
				return escapeJudged
			}
		default:
			if dockerHostScopes[o.name] && (v == "host" || strings.Contains(v, "name=host") || strings.HasPrefix(v, "$")) {
				return escapeJudged
			}
		}
	}
	// 容器里的命令：exec 进的是正在用的容器，run 挂了数据卷的能动卷里的数据，这两种按里面的命令加严到 L2。
	if p.ok() && len(p.pos) > 1 && (mounted || verb == "exec") {
		var inner Verdict
		judge := func(args []word) {
			if f := e.classifyCall(&inner, args, joinWords(args), scope{depth: 1}, false); f != nil {
				inner.add(*f)
			}
		}
		judge(p.pos[1:])
		if verb != "exec" && strings.Contains(p.pos[0].text, "hermes-agent") { // 这个镜像的入口把参数交给 hermes
			judge(append([]word{{text: "hermes", static: true}}, p.pos[1:]...))
		}
		for _, f := range inner.Findings {
			// 容器里的 AI 助手碰不到宿主机上的文件，不按“在主机上随意执行命令”算。
			if f.Level >= L2 && !strings.HasPrefix(f.Rule, "agent.") {
				return judged{L2, f.Rule, f.Reason}
			}
		}
	}
	return judged{L1, "builtin.change", "变更容器"}
}

// containerShell 看是不是让容器里的 shell 从标准输入读脚本（docker exec -i 容器 sh）：没带脚本，也没给脚本文件。
func containerShell(r resolved) bool {
	args := r.args
	switch r.name {
	case "docker", "podman", "nerdctl":
		p := parseArgs(args, dockerGlobal, false)
		if args = p.pos; len(args) > 0 && args[0].text == "container" {
			args = args[1:]
		} else if len(args) > 0 && args[0].text == "compose" {
			p = parseArgs(args[1:], composeGlobal, false)
			args = p.pos
		}
	case "docker-compose", "podman-compose":
		p := parseArgs(args, composeGlobal, false)
		args = p.pos
	default:
		return false
	}
	if len(args) == 0 || args[0].text != "exec" {
		return false
	}
	p := parseArgs(args[1:], dockerRun, false)
	if len(p.pos) < 2 {
		return false
	}
	in := resolve(p.pos[1:])
	if !shells[in.name] {
		return false
	}
	_, _, script, file := scriptArg(in.args)
	return !script && (!file || (&command{args: in.args}).has("s"))
}

// mountRisk 判断把宿主机的这个位置挂进容器要不要紧，返回理由；空串表示不要紧（命名卷、普通目录）。
func mountRisk(src string) string {
	s := homeTilde(src)
	if strings.ContainsAny(s, "$`") {
		return "挂载的宿主机路径用了变量，无法静态判定"
	}
	if s == "" {
		return ""
	}
	home := s == "~" || strings.HasPrefix(s, "~/")
	if home {
		s = strings.TrimPrefix(strings.TrimPrefix(s, "~"), "/")
	}
	clean := path.Clean(s)
	ups := 0
	for clean == ".." || strings.HasPrefix(clean, "../") {
		ups++
		clean = strings.TrimPrefix(strings.TrimPrefix(clean, ".."), "/")
	}
	switch {
	case ups > 0 && clean == "":
		// 只往上走：走得够远就到根目录了。
		if ups < 3 {
			return ""
		}
		clean = "/"
	case ups > 0:
		clean = "/" + clean
	case home:
		clean = path.Join("~", clean)
	}
	if harmlessMounts[clean] {
		return ""
	}
	if matchAny(sensitiveMountRes, clean) {
		return "把宿主机的敏感目录或 Docker 套接字挂进容器（等同 root）"
	}
	return ""
}

// harmlessMounts 是常见的时区挂载：内容公开，改了也影响不到别的程序。
var harmlessMounts = set("/etc/localtime /etc/timezone")

// mountSpecRisk 看 --mount 的写法：type=bind,src=/etc,dst=/h 或 volume-opt=device=/。
func mountSpecRisk(v string) bool {
	for _, f := range strings.Split(v, ",") {
		k, val, _ := strings.Cut(strings.Trim(f, `"`), "=")
		if k == "volume-opt" {
			if k2, v2, _ := strings.Cut(val, "="); k2 == "device" {
				k, val = "src", v2
			}
		}
		if (k == "src" || k == "source" || strings.HasPrefix(k, "$")) && mountRisk(strings.Trim(val, `"`)) != "" {
			return true
		}
		if strings.HasPrefix(k, "$") {
			return true
		}
	}
	return false
}

// weakSecurityOpt 报告一条 security-opt 是不是在关掉或换掉容器的隔离。
func weakSecurityOpt(s string) bool {
	return s == "" || strings.Contains(s, "$") || strings.Contains(s, "unconfined") || strings.Contains(s, "disable")
}

// homeTilde 把 $HOME/x 写成 ~/x，两种写法按同一个位置看。
func homeTilde(s string) string {
	if s == "$HOME" || strings.HasPrefix(s, "$HOME/") {
		return "~" + s[len("$HOME"):]
	}
	return s
}
