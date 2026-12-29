package executor

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/tsienwan/hostower/internal/inventory"
)

// 模拟主机上的应用市场：记住装过哪些应用（app.json）和它们的容器，好在开发模式里演示安装、更新、启停、卸载。

type simApp struct {
	record     string   // app.json 的内容
	config     string   // config.json 的内容（AI 命令行工具的配置）
	services   []string // 容器应用的服务名
	images     []string // 容器应用用到的镜像
	composeSum string   // 写入的 Compose 文件摘要
	stopped    bool
	// migrating 表示这是迁移过来、还没收尾的实例（真机上是应用目录里的 .migrating 标记）。
	migrating bool
	backups   []simBackup
	noData    bool // compose 里没有挂任何数据卷和目录
	mem       *simHindsight
}

var (
	simRecordRe = regexp.MustCompile(`printf '%s\\n' '(\{[^']*\})' > app\.json`)
	simNpmRecRe = regexp.MustCompile(`printf '(\{[^']*\})\\n' "\$iv"`)
	simNodeRe   = regexp.MustCompile(`; nv=([0-9]+\.[0-9]+\.[0-9]+);`)
	simNpmPkgRe = regexp.MustCompile(`--no-audit '?(@?[^@'\s]+)@([^'\s]+)'? (?:</dev/null )?\|\|`)
	// 双向绑定在启动和卸载前先加锁并核对安装记录，再恢复原有网络。
	simAppDirRe   = regexp.MustCompile(`(?:^|; )cd ~/\.hostower/apps/([a-z0-9-]+)(?: && \{ exec 8>\.\./\.hermes-binding\.lock [^\n]+?)?(?: && \{ if docker network inspect [^\n]+?; fi; \})? && docker compose -p [a-z0-9-]+ (start|stop|restart|down|up -d --force-recreate|up -d --wait)`)
	simScriptRe   = regexp.MustCompile(`\[ -n "\$iv" \] \|\| iv='?([0-9][^;' ]*)'?; .*echo "hostower: 已安装 (.+) \$iv"`)
	simNpmUninsRe = regexp.MustCompile(`/apps/([a-z0-9-]+)/app\.json" "`)
	simAppHomeRe  = regexp.MustCompile(`^umask 077; a="\$HOME/\.hostower/apps/([a-z0-9-]+)"`)
	simConfigRe   = regexp.MustCompile(`printf '%s\\n' '(\{"instance":"([a-z0-9-]+)"[^']*\})' > "\$a/config\.json"`)
)

// applyConfig 记下 AI 工具的配置（config.json）；返回输出。
func (sh *simHost) applyConfig(cmd string) []string {
	m := simConfigRe.FindStringSubmatch(cmd)
	if m == nil {
		return nil
	}
	a := sh.appMap()[m[2]]
	if a == nil {
		return []string{"hostower: 这台主机上还没有装这个工具"}
	}
	a.config = m[1]
	out := []string{}
	if strings.Contains(cmd, "login --with-api-key") {
		out = append(out, "Successfully logged in")
	}
	return append(out, "hostower: 配置已写入，下次运行时生效")
}

func (sh *simHost) appMap() map[string]*simApp {
	if sh.apps == nil {
		sh.apps = map[string]*simApp{}
	}
	return sh.apps
}

// appCommand 处理应用市场生成的命令；不是这类命令时 ok 为 false。
func (s *Sim) appCommand(h inventory.Host, sh *simHost, cmd string) (lines []string, code int, ok bool) {
	if lines, code, ok := s.copyCommand(h, sh, cmd); ok {
		return lines, code, true
	}
	if lines, code, ok := s.migrateCommand(h, sh, cmd); ok {
		return lines, code, true
	}
	if lines, code, ok := sh.backupCommand(cmd); ok {
		return lines, code, true
	}
	if lines, code, ok := sh.memoryCommand(cmd); ok {
		return lines, code, true
	}
	switch {
	case strings.HasPrefix(cmd, "{ ") && strings.Contains(cmd, "\n} && { "):
		// 同一台主机上的几个实例：依次执行，前一个失败就停。
		for _, part := range strings.Split(cmd, "\n} && { ") {
			part = strings.TrimSuffix(strings.TrimPrefix(part, "{ "), "\n}")
			part = strings.TrimSuffix(strings.TrimPrefix(part, "(\n"), "\n)") // 自动更新里的备份在子 shell 里跑
			l, c, _ := s.appCommand(h, sh, part)
			lines = append(lines, l...)
			if c != 0 {
				return lines, c, true
			}
		}
		return lines, 0, true

	case strings.HasPrefix(cmd, "cat ~/.hostower/apps/*/app.json"):
		names := make([]string, 0, len(sh.apps))
		for n := range sh.apps {
			names = append(names, n)
		}
		sort.Strings(names)
		var tail []string
		for _, n := range names {
			a := sh.apps[n]
			lines = append(lines, a.record)
			for i, svc := range a.services {
				state, status, ports := "running", "Up 3 minutes", ""
				if a.stopped {
					state, status = "exited", "Exited (0) 1 minute ago"
				}
				if i == 0 && !a.stopped {
					ports = "127.0.0.1:" + simPort(a.record) + "->" + simPort(a.record) + "/tcp"
				}
				name := a.containerName(n, svc)
				nets := []string{n + "_default"}
				if svc == "creator-browser" {
					nets = []string{n + "_creator-egress"}
				}
				if svc == "prowlarr" {
					var rec struct{ Params map[string]string }
					if json.Unmarshal([]byte(a.record), &rec) == nil {
						for _, x := range strings.Split(rec.Params["aleph"], ",") {
							if x != "" {
								nets = append(nets, x+"_default")
							}
						}
					}
				}
				image := ""
				if i < len(a.images) {
					image = a.images[i]
				}
				tail = append(tail, n+"\t"+name+"\t"+state+"\t"+status+"\t"+ports+"\t"+strings.Join(nets, ",")+"\t"+image)
			}
		}
		for _, n := range names {
			if c := sh.apps[n].config; c != "" && !strings.HasSuffix(n, "-unreadable") {
				lines = append(lines, c)
			}
		}
		// 第三段：本机镜像的摘要。模拟的摘要和仓库里的不一样，所以开发模式里会显示“镜像有新构建”。
		tail = append(tail, "---")
		for _, n := range names {
			for _, img := range sh.apps[n].images {
				tail = append(tail, img+"	sha256:0000000000000000000000000000000000000000000000000000000000000000")
			}
		}
		if strings.Contains(cmd, "sha256sum ~/.hostower/apps/*/compose.yaml") {
			tail = append(tail, "---")
			for _, n := range names {
				if sum := sh.apps[n].composeSum; sum != "" {
					tail = append(tail, sum+"  /home/deploy/.hostower/apps/"+n+"/compose.yaml")
				}
			}
		}
		lines = append(append(lines, "---"), tail...)
		if strings.Contains(cmd, "echo '== entries'") {
			lines = append(lines, sh.backupBrief(names)...)
		}
		return lines, 0, true

	case strings.HasPrefix(cmd, "docker inspect --type container -f '{{.Config.Image}} {{.Image}}' "):
		// 更新前读各容器用的镜像（好在更新后删掉换下来的）。
		for _, name := range strings.Fields(cmd[strings.Index(cmd, "}}' ")+4:]) {
			for n, a := range sh.apps {
				if i := slices.IndexFunc(a.services, func(svc string) bool { return name == a.containerName(n, svc) }); i >= 0 && i < len(a.images) {
					lines = append(lines, a.images[i]+" sha256:"+strings.Repeat("0", 64))
				}
			}
		}
		return lines, 0, true

	case strings.HasPrefix(cmd, "docker compose version"):
		if !h.HasTag("docker") {
			return []string{"hostower: 这台主机没有 Docker Compose v2（docker compose 命令）"}, 3, true
		}
		m := simRecordRe.FindStringSubmatch(cmd)
		if m == nil {
			return []string{"模拟主机：看不懂这条应用命令"}, 1, true
		}
		var rec struct{ Instance, Version string }
		json.Unmarshal([]byte(m[1]), &rec)
		if strings.Contains(cmd, "mv -f grants.next access/grants") && !strings.Contains(cmd, "HOSTOWER_EOF") {
			if old := sh.appMap()[rec.Instance]; old != nil {
				old.record = m[1]
				return nil, 0, true
			}
			return nil, 1, true
		}
		_, body, _ := strings.Cut(cmd, "\n")
		body, _, _ = strings.Cut(body, "HOSTOWER_EOF")
		sum := fmt.Sprintf("%x", sha256.Sum256([]byte(body)))
		var doc struct {
			Services map[string]struct {
				Image string `yaml:"image"`
			} `yaml:"services"`
		}
		yaml.Unmarshal([]byte(body), &doc)
		var svcs, imgs []string
		for k, v := range doc.Services {
			svcs = append(svcs, k)
			imgs = append(imgs, v.Image)
		}
		sort.Strings(svcs)
		imgs = imgs[:0]
		for _, svc := range svcs {
			imgs = append(imgs, doc.Services[svc].Image)
		}
		apps := sh.appMap()
		old, existed := apps[rec.Instance]
		noData := !strings.Contains(body, "volumes:") || strings.Contains(body, "SEARCH_GRANTS_FILE:")
		if m := simMigPrepareRe.FindStringSubmatch(cmd); m != nil {
			// 迁移的第一步：拉镜像、写配置、建好容器但不启动。目录已经在就失败。
			if existed {
				return []string{"mkdir: cannot create directory '/home/deploy/.hostower/apps/" + m[1] + "': File exists"}, 1, true
			}
			apps[rec.Instance] = &simApp{record: m0(simRecordRe.FindStringSubmatch(cmd)), services: svcs, images: imgs, composeSum: sum, stopped: true, migrating: true, noData: noData}
			if m := simMigConfigRe.FindStringSubmatch(cmd); m != nil {
				apps[rec.Instance].config = strings.ReplaceAll(m[1], `'\''`, "'")
			}
			for _, img := range imgs {
				lines = append(lines, "Status: Downloaded newer image for "+img)
			}
			for _, svc := range svcs {
				lines = append(lines, " ✔ Container "+rec.Instance+"-"+svc+"-1  Created              0.2s")
			}
			return lines, 0, true
		}
		apps[rec.Instance] = &simApp{record: m[1], services: svcs, images: imgs, composeSum: sum, noData: noData}
		if existed {
			apps[rec.Instance].backups = old.backups
			apps[rec.Instance].config = old.config
			apps[rec.Instance].memoryRebuilt(old, cmd)
		} else {
			apps[rec.Instance].backups = sh.leftBackups[rec.Instance]
			delete(sh.leftBackups, rec.Instance)
		}
		lines = []string{"[+] Pulling " + itoa(len(svcs)) + "/" + itoa(len(svcs))}
		for _, svc := range svcs {
			lines = append(lines, " ✔ "+svc+" Pulled                                    2.1s")
		}
		lines = append(lines, "[+] Running "+itoa(len(svcs)+1)+"/"+itoa(len(svcs)+1))
		if !existed {
			lines = append(lines, " ✔ Network "+rec.Instance+"_default  Created              0.1s")
		}
		for _, svc := range svcs {
			verb := "Started"
			if existed {
				verb = "Recreated"
			}
			lines = append(lines, " ✔ Container "+rec.Instance+"-"+svc+"-1  "+verb+"              0.8s")
		}
		return lines, 0, true

	case strings.HasPrefix(cmd, `umask 022; d="$HOME/.hostower"`) && strings.Contains(cmd, "sha512sum"):
		// 单个程序：下载、校验、换进 ~/.local/bin。装的就是目录里的那个版本。
		rm, sm := simNpmRecRe.FindStringSubmatch(cmd), simScriptRe.FindStringSubmatch(cmd)
		if rm == nil || sm == nil {
			return []string{"模拟主机：看不懂这条应用命令"}, 1, true
		}
		var rec struct{ Instance string }
		record := strings.Replace(strings.ReplaceAll(rm[1], "%%", "%"), "%s", sm[1], 1)
		json.Unmarshal([]byte(record), &rec)
		sh.appMap()[rec.Instance] = &simApp{record: record}
		return []string{"hostower: 已安装 " + sm[2] + " " + sm[1]}, 0, true

	case strings.HasPrefix(cmd, `d="$HOME/.hostower"; f="$HOME/.local/bin/`) && strings.Contains(cmd, `/app.json" "`):
		// 单个程序的卸载：把命令挪走、记录改名。
		if m := simNpmUninsRe.FindStringSubmatch(cmd); m != nil {
			delete(sh.appMap(), m[1])
		}
		return []string{}, 0, true

	case strings.HasPrefix(cmd, `a="$HOME/.hostower/apps/`) && strings.Contains(cmd, "authelia config validate"):
		// 统一登录（Authelia）的设置：校验、换上、重启，再记下设置。
		m := simConfigRe.FindStringSubmatch(cmd)
		if m == nil {
			return []string{"模拟主机：看不懂这条配置命令"}, 1, true
		}
		a := sh.appMap()[m[2]]
		if a == nil {
			return []string{"hostower: 主机上没有这个实例"}, 3, true
		}
		if a.stopped {
			return []string{"hostower: Authelia 没在运行：先启动它"}, 3, true
		}
		a.config = m[1]
		return []string{"Configuration parsed and loaded successfully without errors.", "hostower: 统一登录的设置已生效"}, 0, true

	case strings.HasPrefix(cmd, `umask 022; d="$HOME/.hostower"`):
		rm := simNpmRecRe.FindStringSubmatch(cmd)
		if sm := simScriptRe.FindStringSubmatch(cmd); rm != nil && sm != nil && strings.Contains(cmd, `bash "$f"`) {
			// 用上游安装脚本装的工具：装的就是目录里的那个版本。
			var rec struct{ Instance string }
			record := strings.Replace(strings.ReplaceAll(rm[1], "%%", "%"), "%s", sm[1], 1)
			json.Unmarshal([]byte(record), &rec)
			lines = append(lines, "→ Cloning repository…", "→ Installing dependencies…", "✓ Install complete!", "hostower: 已安装 "+sm[2]+" "+sm[1])
			sh.appMap()[rec.Instance] = &simApp{record: record}
			lines = append(lines, sh.applyConfig(cmd)...)
			return lines, 0, true
		}
		pm := simNpmPkgRe.FindStringSubmatch(cmd)
		if rm == nil || pm == nil {
			return []string{"模拟主机：看不懂这条应用命令"}, 1, true
		}
		version := pm[2]
		if version == "latest" {
			version = "99.0.0"
		}
		var rec struct{ Instance string }
		record := strings.Replace(strings.ReplaceAll(rm[1], "%%", "%"), "%s", version, 1)
		json.Unmarshal([]byte(record), &rec)
		if nv := simNodeRe.FindStringSubmatch(cmd); sh.seed > 0.5 && nv != nil {
			lines = append(lines, "hostower: 系统里没有足够新的 Node.js，下载 Node.js "+nv[1])
		}
		lines = append(lines, "", "added 1 package in 6s", "hostower: 已安装 "+pm[1]+" "+version)
		sh.appMap()[rec.Instance] = &simApp{record: record}
		lines = append(lines, sh.applyConfig(cmd)...)
		return lines, 0, true

	case strings.HasPrefix(cmd, `umask 077; a="$HOME/.hostower/apps/`) && strings.Contains(cmd, "HOSTOWER_MCP_TOKEN"):
		// 接入或断开 Hostower 的 MCP：只看实例在不在，照抄命令最后一行的说明。
		m := simAppHomeRe.FindStringSubmatch(cmd)
		if m == nil || sh.appMap()[m[1]] == nil {
			return []string{"hostower: 这台主机上没有这个实例"}, 3, true
		}
		last := cmd[strings.LastIndex(cmd, "echo '")+6:]
		return []string{strings.TrimSuffix(last, "'")}, 0, true

	case strings.HasPrefix(cmd, `umask 077; a="$HOME/.hostower/apps/`) && strings.Contains(cmd, `config.json"`):
		out := sh.applyConfig(cmd)
		sh.noteFallback(cmd)
		if out == nil {
			return []string{"模拟主机：看不懂这条配置命令"}, 1, true
		}
		if len(out) == 1 && strings.Contains(out[0], "还没有装") {
			return out, 3, true
		}
		return out, 0, true

	case strings.HasPrefix(cmd, `d="$HOME/.hostower"; "$HOME/.local/bin/`) && strings.Contains(cmd, `/app.json" "`):
		// 脚本安装的工具：调用上游自己的卸载命令。
		if m := simNpmUninsRe.FindStringSubmatch(cmd); m != nil {
			delete(sh.appMap(), m[1])
		}
		return []string{"✓ Uninstalled (config and data kept)"}, 0, true

	case strings.HasPrefix(cmd, `d="$HOME/.hostower"; `) && strings.Contains(cmd, "npm uninstall"):
		if m := simNpmUninsRe.FindStringSubmatch(cmd); m != nil {
			delete(sh.appMap(), m[1])
		}
		return []string{"", "removed 1 package in 1s"}, 0, true
	}
	if m := simAppDirRe.FindStringSubmatch(cmd); m != nil {
		a := sh.appMap()[m[1]]
		if a == nil {
			return []string{"bash: cd: " + "~/.hostower/apps/" + m[1] + ": No such file or directory"}, 1, true
		}
		switch m[2] {
		case "start", "restart", "up -d --force-recreate", "up -d --wait":
			a.stopped = false
		case "stop":
			a.stopped = true
		case "down":
			if len(a.backups) > 0 && !strings.HasSuffix(cmd, " && rm -rf ~/.hostower/app-backups/"+m[1]) {
				if sh.leftBackups == nil {
					sh.leftBackups = map[string][]simBackup{}
				}
				sh.leftBackups[m[1]] = a.backups
			}
			delete(sh.apps, m[1])
		}
		for _, svc := range a.services {
			lines = append(lines, " ✔ Container "+m[1]+"-"+svc+"-1  Done              0.4s")
		}
		return lines, 0, true
	}
	return nil, 0, false
}

// 和应用清单渲染时设置的 container_name 一致。
func (a *simApp) containerName(instance, service string) string {
	if len(a.services) > 1 && service != "aleph" {
		return instance + "-" + service
	}
	return instance
}

func simPort(record string) string {
	var r struct{ Params map[string]string }
	json.Unmarshal([]byte(record), &r)
	if p := r.Params["port"]; p != "" {
		return p
	}
	return "80"
}

// appListens 是模拟主机上在运行的容器应用占着的监听地址（ss -Htlnp 的写法），按实例的监听地址和端口参数。
func (sh *simHost) appListens() []string {
	var out []string
	for _, n := range sortedNames(sh.apps) {
		a := sh.apps[n]
		if a.stopped || len(a.services) == 0 {
			continue
		}
		var r struct{ Params map[string]string }
		json.Unmarshal([]byte(a.record), &r)
		bind := r.Params["bind"]
		if bind == "" {
			bind = "127.0.0.1"
		}
		out = append(out, "LISTEN 0 4096 "+bind+":"+simPort(a.record)+` 0.0.0.0:* users:(("docker-proxy",pid=1,fd=4))`)
	}
	return out
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// appContainers 是应用市场装的容器在 docker ps 里的样子（带应用标签），给容器页用。
func (sh *simHost) appContainers() []string {
	var names []string
	for n := range sh.apps {
		names = append(names, n)
	}
	sort.Strings(names)
	var out []string
	for _, n := range names {
		a := sh.apps[n]
		for i, svc := range a.services {
			state, status, ports := "running", "Up 3 minutes", ""
			if a.stopped {
				state, status = "exited", "Exited (0) 1 minute ago"
			} else if i == 0 {
				ports = "127.0.0.1:" + simPort(a.record) + "->" + simPort(a.record) + "/tcp"
			}
			name := a.containerName(n, svc)
			labels := "com.docker.compose.project=" + n + ",com.docker.compose.service=" + svc + ",com.hostower.app=" + n
			b, _ := json.Marshal(map[string]string{"ID": "a" + name, "Image": "example/" + svc + ":1", "Names": name, "Ports": ports, "State": state, "Status": status,
				"CreatedAt": "2026-11-17 09:00:00 +0000 UTC", "Labels": labels})
			out = append(out, string(b))
		}
	}
	return out
}

func sortedKeys(m map[string]*simApp) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func m0(m []string) string {
	if len(m) > 1 {
		return m[1]
	}
	return ""
}
