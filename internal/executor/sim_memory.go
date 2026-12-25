package executor

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"
)

// 模拟主机上的“记忆”（Hindsight）：记住名单和接着的 Hermes，数字按人在名单里的次序给。
//
// 每种状态都能不接真容器看到，靠实例名的结尾区分：
//   - Hindsight：-starting 还在启动，-bad 不正常，-nodata 读不到数字，-mismatch 加了第一个人以后密钥对不上（再写一次就好），
//     -unreadable 名单读不出来；
//   - Hermes：-fail 总是接不上，-half 头一次能接上、之后重写密钥时第一次失败（换密钥换到一半），再来一次就好。

type simHindsight struct {
	nets    map[string]bool // 加入了哪些 Hermes 的容器网络
	sets    int             // 写过几次密钥
	used    map[string]bool // 接过 Hermes 的人才有记忆
	cleared map[string]bool
	retried map[string]bool
}

// simMemoryLink 是一个模拟的 Hermes 接着谁。
type simMemoryLink struct {
	person string
	failed bool
}

var (
	simMemStatusRe = regexp.MustCompile(`^docker inspect --type container -f '\{\{\.Name\}\} \{\{json \.State\}\} .*' ([a-z0-9-]+)-api [a-z0-9-]+-db 2>/dev/null; ls `)
	simMemListRe   = regexp.MustCompile(`printf '%s\\n' '((?:[^']|'\\'')*)' > "\$a/config\.json\.new"`)
	simMemRevRe    = regexp.MustCompile(`grep -q '"rev":"([0-9a-f]{8})"'`)
	simMemOnRe     = regexp.MustCompile(`' on (p[0-9a-f]{8}) \S+ [0-9]+( repair-plugin| reuse)? \|\| exit 1; `)
	simMemOffRe    = regexp.MustCompile(`' off (any|p[0-9a-f]{8}) </dev/null; `)
	simMemSizeRe   = regexp.MustCompile(`' size (p[0-9a-f]{8}) [0-9]+ </dev/null `)
	simMemRetryRe  = regexp.MustCompile(`-api python3 -I -c .*' (p[0-9a-f]{8}) </dev/null$`)
	simMemClearRe  = regexp.MustCompile(`DROP SCHEMA IF EXISTS user_(p[0-9a-f]{8}) CASCADE`)
	simMemJoinRe   = regexp.MustCompile(`docker network connect ([a-z0-9-]+_default) ([a-z0-9-]+)-api `)
	simMemLeaveRe  = regexp.MustCompile(`docker network disconnect ([a-z0-9-]+_default) ([a-z0-9-]+)-api `)
)

func (a *simApp) memory() *simHindsight {
	if a.mem == nil {
		a.mem = &simHindsight{nets: map[string]bool{}, used: map[string]bool{}, cleared: map[string]bool{}, retried: map[string]bool{}}
	}
	return a.mem
}

type simMemoryList struct {
	People []struct{ ID string }
	Links  []struct{ Person string }
}

// memoryList 读出名单和两个编号。
func (a *simApp) memoryList() (l simMemoryList, keys, rev string) {
	var c struct{ Config map[string]string }
	if json.Unmarshal([]byte(a.config), &c) != nil {
		return l, "", ""
	}
	json.Unmarshal([]byte(c.Config["memory"]), &l)
	return l, c.Config["keys"], c.Config["rev"]
}

// memoryCommand 处理“记忆”生成的命令；不是这类命令时 ok 为 false。
func (sh *simHost) memoryCommand(cmd string) (lines []string, code int, ok bool) {
	if m := simMemStatusRe.FindStringSubmatch(cmd); m != nil {
		return sh.memoryStatus(m[1]), 0, true
	}
	if m := simMemLeaveRe.FindStringSubmatch(cmd); m != nil && (strings.HasPrefix(cmd, m[0]) || strings.HasPrefix(cmd, "if docker network inspect ")) {
		if a := sh.apps[m[2]]; a != nil {
			delete(a.memory().nets, m[1])
		}
		return []string{}, 0, true
	}
	home := simAppHomeRe.FindStringSubmatch(cmd)
	if home == nil {
		return nil, 0, false
	}
	list := simMemListRe.FindStringSubmatch(cmd)
	on, off, size := simMemOnRe.FindStringSubmatch(cmd), simMemOffRe.FindStringSubmatch(cmd), simMemSizeRe.FindStringSubmatch(cmd)
	retry, clearing, join := simMemRetryRe.FindStringSubmatch(cmd), simMemClearRe.FindStringSubmatch(cmd), simMemJoinRe.FindStringSubmatch(cmd)
	if list == nil && on == nil && off == nil && size == nil && retry == nil && clearing == nil && join == nil {
		return nil, 0, false
	}
	inst := home[1]
	a := sh.apps[inst]
	if a == nil {
		return []string{"hostower: 这台主机上没有这个实例"}, 3, true
	}
	if a.stopped && strings.Contains(cmd, "{{.State.Running}}") {
		return []string{"hostower: 容器没在运行：先在“已安装”里启动它"}, 3, true
	}
	mem := a.memory()
	_, _, rev := a.memoryList()
	if m := simMemRevRe.FindStringSubmatch(cmd); m != nil && m[1] != rev || strings.Contains(cmd, `[ ! -e "$a/config.json" ]`) && a.config != "" {
		return []string{"hostower: 设置刚在别处改过，关掉重新打开再提交"}, 3, true
	}
	switch {
	case on != nil:
		if sh.hermesMemory == nil {
			sh.hermesMemory = map[string]*simMemoryLink{}
		}
		l := sh.hermesMemory[inst]
		if l != nil && l.person != on[1] {
			return []string{"hostower: 这个 Hermes 接着别人的记忆：先断开，再接"}, 1, true
		}
		if strings.HasSuffix(inst, "-fail") || strings.HasSuffix(inst, "-half") && l != nil && !l.failed {
			if l != nil {
				l.failed = true
			}
			return []string{"hostower: 记忆插件没装上：这台主机要能打开 github.com 和 pypi.org，确认后再试一次"}, 1, true
		}
		sh.hermesMemory[inst] = &simMemoryLink{person: on[1]}
		return []string{"hostower: 接上了，能连到 Hindsight"}, 0, true
	case off != nil:
		if l := sh.hermesMemory[inst]; l == nil || off[1] != "any" && off[1] != l.person {
			return []string{"hostower: 它本来就没接着"}, 0, true
		}
		delete(sh.hermesMemory, inst)
		return []string{"hostower: 断开了"}, 0, true
	case size != nil:
		if l := sh.hermesMemory[inst]; l == nil || size[1] != l.person {
			return []string{"hostower: 这个 Hermes 没接着他的记忆：先断开，再重新接"}, 1, true
		}
		return []string{"hostower: 改好了，新开的对话生效"}, 0, true
	case retry != nil:
		mem.retried[retry[1]] = true
		return []string{"hostower: 重新排上了，过一会儿回来看"}, 0, true
	case clearing != nil:
		mem.cleared[clearing[1]] = true
		return []string{"hostower: 已清空"}, 0, true
	case join != nil:
		if sh.apps[strings.TrimSuffix(join[1], "_default")] == nil {
			return []string{"hostower: 连不进 Hermes 的容器网络：在“已安装”里重新启动 Hermes，再试一次"}, 1, true
		}
		mem.nets[join[1]] = true
		return []string{"hostower: 好了"}, 0, true
	}
	a.config = strings.ReplaceAll(list[1], `'\''`, "'")
	l, _, _ := a.memoryList()
	for _, x := range l.Links {
		mem.used[x.Person] = true
	}
	for _, m := range simMemLeaveRe.FindAllStringSubmatch(cmd, -1) {
		delete(mem.nets, m[1])
	}
	if strings.Contains(cmd, "docker exec -i "+inst+"-api sh -c ") {
		mem.sets++
		return []string{"hostower: 好了"}, 0, true
	}
	return []string{"hostower: 记下了"}, 0, true
}

// memoryRebuilt 接在重建容器以后：新容器只在自己的网络里，命令里写了要加入的才加回去。
func (a *simApp) memoryRebuilt(old *simApp, cmd string) {
	if old.mem == nil {
		return
	}
	a.mem = old.mem
	a.mem.nets = map[string]bool{}
	for _, m := range simMemJoinRe.FindAllStringSubmatch(cmd, -1) {
		a.mem.nets[m[1]] = true
	}
}

type simMemoryCount struct {
	N     int64 `json:"n"`
	Last  int64 `json:"last"`
	Todo  int64 `json:"todo"`
	Queue int64 `json:"queue"`
	Bad   int64 `json:"bad"`
	Bytes int64 `json:"bytes"`
}

func (sh *simHost) memoryStatus(inst string) []string {
	a := sh.apps[inst]
	if a == nil {
		return []string{}
	}
	now := time.Now()
	list, keys, _ := a.memoryList()
	mem := a.memory()
	if strings.HasSuffix(inst, "-mismatch") && mem.sets == 1 {
		keys = "00000000"
	}
	people, total := map[string]simMemoryCount{}, int64(52<<20)
	kinds := []simMemoryCount{
		{N: 1284, Last: now.Add(-3 * time.Minute).Unix(), Bytes: 41 << 20},
		{N: 356, Last: now.Add(-20 * time.Second).Unix(), Todo: 12, Queue: 2, Bytes: 13 << 20},
		{N: 48, Last: now.Add(-26 * time.Hour).Unix(), Todo: 3, Bad: 3, Bytes: 5 << 20},
	}
	for i, p := range list.People {
		c := simMemoryCount{Bytes: 1 << 20}
		if mem.used[p.ID] && !mem.cleared[p.ID] {
			c = kinds[i%len(kinds)]
			if mem.retried[p.ID] {
				c.Todo, c.Bad = 0, 0
			}
		}
		people[p.ID] = c
		total += c.Bytes
	}
	status, health := "running", "healthy"
	out := map[string]any{"v": 1, "keys": keys, "bytes": total, "people": people}
	switch {
	case a.stopped:
		status, health = "exited", "unhealthy"
	case strings.HasSuffix(inst, "-starting"):
		health, out = "starting", nil
	case strings.HasSuffix(inst, "-bad"):
		health, out = "unhealthy", nil
	case strings.HasSuffix(inst, "-nodata"):
		out = map[string]any{"v": 1, "keys": keys}
	}
	log := []any{}
	if out != nil {
		b, _ := json.Marshal(out)
		log = append(log, map[string]any{"Start": now.Add(-41 * time.Second), "End": now.Add(-40 * time.Second), "ExitCode": 0, "Output": string(b)})
	}
	state := func(health string, log []any) string {
		b, _ := json.Marshal(map[string]any{"Status": status, "Running": !a.stopped, "Health": map[string]any{"Status": health, "Log": log}})
		return string(b)
	}
	lines := []string{"/" + inst + "-api " + state(health, log) + " " + inst + "_default", "/" + inst + "-db " + state("healthy", []any{}) + " " + inst + "_default "}
	for n := range mem.nets {
		lines[0] += " " + n
	}
	if a.config != "" || strings.HasSuffix(inst, "-unreadable") {
		lines = append(lines, "/home/deploy/.hostower/apps/"+inst+"/config.json")
	}
	return lines
}
