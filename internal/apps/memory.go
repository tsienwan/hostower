package apps

import (
	_ "embed"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/tsienwan/hostower/internal/snippet"
)

// 长期记忆（Hindsight）的管理：谁能用、每个人的密钥、哪些 Hermes 接着。
//
// 这里只渲染命令和解析结果，不碰主机；命令由网关交给内核，照常判级、审批、写审计。
//   - 名单（人、密钥的引用名、接着的 Hermes）记在实例目录的 config.json 里，跟着实例走；
//   - 密钥本体只在凭据库、Hindsight 数据卷里的密钥文件和对应 Hermes 的设置里。命令里没有，执行时从标准输入送过去；
//   - 数字从 Docker 的健康检查结果里读（清单里的 health.py），只有条数、时间和大小，没有内容。
//
// Hermes 怎么连到 Hindsight：
//   - 在同一台主机上：让 Hindsight 的容器加入 Hermes 的容器网络，用容器名访问。不走宿主机的端口：
//     Docker 27 和更早的版本里，从别的容器网络访问宿主机的端口要过防火墙的入站规则，默认拒绝入站的主机上不通；
//   - 在另一台主机上：Hindsight 监听在两台主机之间隧道的地址上，用这个地址访问。

//go:embed memory_hermes.py
var memoryHermesPy string

//go:embed memory_retry.py
var memoryRetryPy string

const (
	// MemoryMaxPeople 是一个 Hindsight 最多几个人（包括移除了、记忆还在的）：健康检查的输出最长 4096 字节，放得下这么多人的数字。
	MemoryMaxPeople = 20
	// MemorySecretPrefix 是每个人的密钥在凭据库里的名字开头。
	MemorySecretPrefix = "memory/"
	// MemoryStaleURL 写在名单里表示这个 Hermes 要重新接上：它不等于任何实际的地址。
	MemoryStaleURL = "http://reconnect:1"
	// MemoryAnyone 用在断开命令里，表示不管现在接着谁。
	MemoryAnyone = "any"
)

// MemorySizes 是每轮对话最多带多少记忆（token）的三档：少、适中、多。
var MemorySizes = []int{600, 1000, 2000}

// 各类命令的超时：会重启 Hindsight 的、要装插件的、别的。
const (
	MemoryKeysTimeout    = 25 * time.Minute
	MemoryConnectTimeout = 40 * time.Minute
	MemoryStepTimeout    = 15 * time.Minute
)

var (
	memoryIDRe  = regexp.MustCompile(`^p[0-9a-f]{8}$`)
	memoryRefRe = regexp.MustCompile(`^memory/(p[0-9a-f]{8}-[0-9a-f]{8}|new)$`)
	memoryRevRe = regexp.MustCompile(`^[0-9a-f]{8}$`)
	memoryURLRe = regexp.MustCompile(`^http://[a-z0-9][a-z0-9.-]{0,80}:[0-9]{1,5}$`)
)

// MemoryPerson 是名单里的一个人。
type MemoryPerson struct {
	ID   string `json:"id"` // 数据库里那一份叫 user_<ID>
	Name string `json:"name"`
	// Key 是密钥在凭据库里的名字；Next 是正在换上的新密钥，换完才成为 Key，这期间两把都有效。
	Key  string `json:"key,omitempty"`
	Next string `json:"next,omitempty"`
	// Gone 表示已经移除：没有密钥，记忆还在。
	Gone bool `json:"gone,omitempty"`
}

// MemoryLink 是接着的一个 Hermes。
type MemoryLink struct {
	Host     string `json:"host"`
	Instance string `json:"instance"`
	Person   string `json:"person"`
	URL      string `json:"url"` // 写进这个 Hermes 的 Hindsight 地址
	Size     int    `json:"size"`
}

// Memory 是一个 Hindsight 的名单。
type Memory struct {
	People []MemoryPerson `json:"people"`
	Links  []MemoryLink   `json:"links"`
	// Keys 是现在这份密钥文件的编号，和容器里的不同就说明密钥对不上了；Rev 每改一次就换，防止旧页面盖掉新的改动。
	Keys string `json:"-"`
	Rev  string `json:"-"`
}

// errMemoryList 是名单读不出来：不能当成空名单，否则会把已有的密钥和人都盖掉。
var errMemoryList = errors.New("名单读不出来")

// ParseMemory 从实例的记录里读出名单；还没有过名单时返回空名单（Rev 为空）。
func ParseMemory(rec Record) (*Memory, error) {
	m := &Memory{People: []MemoryPerson{}, Links: []MemoryLink{}}
	if rec.Config == nil {
		return m, nil
	}
	if json.Unmarshal([]byte(rec.Config["memory"]), m) != nil {
		return nil, errMemoryList
	}
	m.Keys, m.Rev = rec.Config["keys"], rec.Config["rev"]
	if m.check() != nil || slices.ContainsFunc(m.People, func(p MemoryPerson) bool {
		return p.Key == MemorySecretPrefix+"new" || p.Next == MemorySecretPrefix+"new"
	}) {
		return nil, errMemoryList
	}
	return m, nil
}

func (m *Memory) check() error {
	bad := errors.New("名单里有不合法的内容")
	if !memoryRevRe.MatchString(m.Rev) || !memoryRevRe.MatchString(m.Keys) || len(m.People) > MemoryMaxPeople {
		return bad
	}
	ids := map[string]bool{}
	names := map[string]bool{}
	for _, p := range m.People {
		// 被移除的人仍保有记忆，不能把他的编号分给别人。密钥引用必须属于本人。
		_, exists := ids[p.ID]
		name, err := MemoryName(p.Name)
		if !memoryIDRe.MatchString(p.ID) || exists || err != nil || name != p.Name || names[p.Name] {
			return bad
		}
		valid := func(ref string) bool {
			// 预览时还没有真正的引用，读回主机名单时另行拒绝占位符。
			return ref == MemorySecretPrefix+"new" || memoryRefRe.MatchString(ref) && strings.HasPrefix(ref, MemorySecretPrefix+p.ID+"-")
		}
		if p.Gone {
			if p.Key != "" || p.Next != "" {
				return bad
			}
		} else if !valid(p.Key) || p.Next != "" && (!valid(p.Next) || p.Next == p.Key) {
			return bad
		}
		ids[p.ID], names[p.Name] = !p.Gone, true
	}
	seen := map[string]bool{}
	for _, l := range m.Links {
		at := l.Host + "/" + l.Instance
		if l.Host == "" || !InstanceRe.MatchString(l.Instance) || seen[at] || !ids[l.Person] || !memoryURLRe.MatchString(l.URL) || !slices.Contains(MemorySizes, l.Size) {
			return bad
		}
		seen[at] = true
	}
	return nil
}

// Clone 复制一份名单，改它不影响原来的。
func (m *Memory) Clone() *Memory {
	c := *m
	c.People, c.Links = slices.Clone(m.People), slices.Clone(m.Links)
	return &c
}

// Person 按编号找人，没有时返回 nil。
func (m *Memory) Person(id string) *MemoryPerson {
	for i := range m.People {
		if m.People[i].ID == id {
			return &m.People[i]
		}
	}
	return nil
}

// Link 找一个 Hermes 的那一条，没有时返回 nil。
func (m *Memory) Link(host, inst string) *MemoryLink {
	for i := range m.Links {
		if m.Links[i].Host == host && m.Links[i].Instance == inst {
			return &m.Links[i]
		}
	}
	return nil
}

// LinksOf 是这个人名下的 Hermes。
func (m *Memory) LinksOf(id string) []MemoryLink {
	var out []MemoryLink
	for _, l := range m.Links {
		if l.Person == id {
			out = append(out, l)
		}
	}
	return out
}

// MemoryKey 是密钥文件里的一行：谁、哪一把（引用名）。
type MemoryKey struct{ ID, Ref string }

// KeyLines 是密钥文件应该有的各行；正在换密钥的人有两行。
func (m *Memory) KeyLines() []MemoryKey {
	var out []MemoryKey
	for _, p := range m.People {
		for _, ref := range []string{p.Key, p.Next} {
			if ref != "" {
				out = append(out, MemoryKey{p.ID, ref})
			}
		}
	}
	return out
}

// MemoryName 校验并整理一个人的名字：1 到 20 个字，不能有换行和控制字符。
func MemoryName(s string) (string, error) {
	s = strings.TrimSpace(s)
	n := utf8.RuneCountInString(s)
	if n == 0 || n > 20 || !utf8.ValidString(s) || strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return "", errors.New("名字要有 1 到 20 个字，不能换行")
	}
	return s, nil
}

// MemoryAPI 是 Hindsight 服务的容器名；MemoryLocalURL 是同一台主机上的 Hermes 访问它的地址（要先加入 Hermes 的容器网络）。
func MemoryAPI(inst string) string      { return inst + "-api" }
func MemoryLocalURL(inst string) string { return "http://" + MemoryAPI(inst) + ":8888" }

// MemoryNetwork 是一个 Hermes 实例的容器网络。
func MemoryNetwork(hermes string) string { return hermes + "_default" }

// configJSON 是写进 config.json 的内容。
func (m *Memory) configJSON(inst string) string {
	list, _ := json.Marshal(m)
	b, _ := json.Marshal(map[string]any{"instance": inst, "config": map[string]string{"memory": string(list), "keys": m.Keys, "rev": m.Rev}})
	return string(b)
}

func memoryHead(inst string) string {
	return `umask 077; a="$HOME/.hostower/apps/` + inst + `"; [ -r "$a/app.json" ] || { echo 'hostower: 这台主机上没有这个实例'; exit 3; }; `
}

func memoryUp(container string) string {
	return `[ "$(docker inspect -f '{{.State.Running}}' ` + container + ` 2>/dev/null)" = true ] || { echo 'hostower: 容器没在运行：先在“已安装”里启动它'; exit 3; }; `
}

// memoryRev 确认名单还是提交时看到的那一份；rev 为空表示那时还没有名单。
func memoryRev(rev string) string {
	const moved = `{ echo 'hostower: 设置刚在别处改过，关掉重新打开再提交'; exit 3; }; `
	if rev == "" {
		return `[ ! -e "$a/config.json" ] || ` + moved
	}
	return `grep -q '"rev":"` + rev + `"' "$a/config.json" 2>/dev/null || ` + moved
}

// memoryWait 定义 up：等 Hindsight 能用，最长约十分钟。
func memoryWait(inst string) string {
	return `up() { i=0; until docker exec ` + MemoryAPI(inst) + ` python3 -m hindsight_api.http_probe http://127.0.0.1:8888/health >/dev/null 2>&1; do i=$((i+1)); [ "$i" -lt 200 ] || return 1; sleep 3; done; }; `
}

func (m *Memory) put(inst string) string {
	return `printf '%s\n' ` + snippet.Quote(m.configJSON(inst)) + ` > "$a/config.json.new" && mv -f "$a/config.json.new" "$a/config.json" || exit 1; `
}

const (
	memoryKeyDir = "/home/hindsight/.pg0/hostower"
	// memoryWriteKeys 在容器里写密钥文件：先写成新文件，核对行数再换上，断线时旧的不动。参数是编号和行数。
	memoryWriteKeys = `umask 077; d=` + memoryKeyDir + `; mkdir -p "$d" && { printf "# %s\n" "$1"; cat; } > "$d/keys.new" && [ "$(grep -cE "^p[0-9a-f]{8}=[0-9a-f]{64}\$" "$d/keys.new")" = "$2" ] && mv -f "$d/keys.new" "$d/keys"`
)

// SetKeys 是写整份密钥和名单、再重启 Hindsight 的命令；标准输入是 KeyLines 的各行，每行“编号=密钥”。rev 是现在的名单的编号。
func (m *Memory) SetKeys(inst, rev string, leave ...string) (string, error) {
	if err := m.ready(inst, rev); err != nil {
		return "", err
	}
	api := MemoryAPI(inst)
	n := len(m.KeyLines())
	stdin := ""
	if n == 0 {
		stdin = " </dev/null"
	}
	first := ""
	if rev == "" {
		// 面板没有名单、容器里却有密钥：多半是名单丢了，盖上去会让原来的人都连不上。
		first = "docker exec " + api + ` sh -c '! grep -q "^p" ` + memoryKeyDir + `/keys 2>/dev/null' </dev/null || { echo 'hostower: 这里已经有密钥了，但面板没有名单：换一个实例名重装，或者先把原来的 config.json 放回去'; exit 3; }; `
	}
	out := ""
	for _, h := range leave {
		if !InstanceRe.MatchString(h) || h == inst {
			return "", errors.New("实例名不合法")
		}
		out += memoryLeave(inst, h)
	}
	return memoryHead(inst) + memoryRev(rev) + memoryUp(api) + memoryService(inst, "api") + first + out + memoryWait(inst) +
		"docker exec -i " + api + " sh -c " + snippet.Quote(memoryWriteKeys) + " sh " + m.Keys + " " + strconv.Itoa(n) + stdin + " || { echo 'hostower: 写不了密钥，什么都没改'; exit 1; }; " +
		m.put(inst) + "docker restart -t 75 " + api + " >/dev/null && up || { echo 'hostower: 已经写好，但 Hindsight 十分钟内没有起来：到“已安装”里看它的状态'; exit 1; }; echo 'hostower: 好了'", nil
}

func (m *Memory) ready(inst, rev string) error {
	if !InstanceRe.MatchString(inst) || rev != "" && !memoryRevRe.MatchString(rev) {
		return errors.New("实例名不合法")
	}
	return m.check()
}

// Save 是只改名单的命令。leave 不为空时顺带退出这个 Hermes 的容器网络（同一台主机上断开以后）。
func (m *Memory) Save(inst, rev, leave string) (string, error) {
	if err := m.ready(inst, rev); err != nil {
		return "", err
	}
	out := ""
	if leave != "" {
		if !InstanceRe.MatchString(leave) || leave == inst {
			return "", errors.New("实例名不合法")
		}
		out = memoryLeave(inst, leave)
	}
	return memoryHead(inst) + memoryRev(rev) + out + m.put(inst) + "echo 'hostower: 记下了'", nil
}

// memoryPy 是在 Hermes 容器里跑一次 memory_hermes.py 的命令。
func memoryPy(hermes, args string, stdin bool) string {
	in, null := "", " </dev/null"
	if stdin {
		in, null = "-i ", ""
	}
	return "docker exec " + in + "-u hermes " + hermes + " python3 -I -c " + snippet.Quote(strings.TrimSpace(memoryHermesPy)) + " " + args + null
}

func memoryRestart(hermes string) string {
	return "docker restart -t 60 " + hermes + " >/dev/null || exit 1; "
}

// MemoryConnect 把一个新的 Hermes 接到这个人的记忆。标准输入是密钥（一行）。
func MemoryConnect(hermes, person, url string, size int) (string, error) {
	return memoryConnect(hermes, person, url, size, false, false)
}

// MemoryReconnect 给已有连接换地址、修复或换密钥。旧名单不能让同名新实例拿到密钥。
func MemoryReconnect(hermes, person, url string, size int, repairPlugin bool) (string, error) {
	return memoryConnect(hermes, person, url, size, true, repairPlugin)
}

func memoryConnect(hermes, person, url string, size int, existing, repairPlugin bool) (string, error) {
	if !InstanceRe.MatchString(hermes) || !memoryIDRe.MatchString(person) || !memoryURLRe.MatchString(url) || !slices.Contains(MemorySizes, size) {
		return "", errors.New("要接的 Hermes 不合法")
	}
	guard := memoryService(hermes, "hermes")
	if existing {
		guard += memoryOwned(hermes, person) + " || { echo 'hostower: 这个 Hermes 没接着他的记忆：先断开，再重新接'; exit 1; }; "
	}
	if prefix, local := strings.CutSuffix(url, "-api:8888"); local {
		inst := strings.TrimPrefix(prefix, "http://")
		if !InstanceRe.MatchString(inst) || inst == hermes {
			return "", errors.New("要接的 Hermes 不合法")
		}
		guard += memoryService(inst, "api") + memoryNetworkOK(inst, hermes) + " && " + memoryPresent(inst, hermes) + " || " + memoryNetworkError
	}
	args := "on " + person + " " + url + " " + strconv.Itoa(size)
	if repairPlugin {
		args += " repair-plugin"
	} else if existing {
		args += " reuse"
	}
	return memoryHead(hermes) + memoryUp(hermes) + guard + memoryPy(hermes, args, true) + " || exit 1; " + memoryRestart(hermes) +
		memoryPy(hermes, "test "+person+" "+url, false) + " || exit 1; echo 'hostower: 接上了，能连到 Hindsight'", nil
}

// MemoryDisconnect 断开一个 Hermes；person 写成 MemoryAnyone 表示不管接着谁。没接着时不重启，也不算失败。
func MemoryDisconnect(hermes, person string) (string, error) {
	if !InstanceRe.MatchString(hermes) || person != MemoryAnyone && !memoryIDRe.MatchString(person) {
		return "", errors.New("要断开的 Hermes 不合法")
	}
	return memoryHead(hermes) + memoryUp(hermes) + memoryService(hermes, "hermes") + memoryPy(hermes, "off "+person, false) + `; c=$?; [ "$c" != 9 ] || { echo 'hostower: 它本来就没接着'; exit 0; }; [ "$c" = 0 ] || exit 1; ` +
		memoryRestart(hermes) + memoryPy(hermes, "clean "+person, false) + " || exit 1; echo 'hostower: 断开了'", nil
}

// MemoryResize 改一个 Hermes 每轮带多少，不用重启。
func MemoryResize(hermes, person string, size int) (string, error) {
	if !InstanceRe.MatchString(hermes) || !memoryIDRe.MatchString(person) || !slices.Contains(MemorySizes, size) {
		return "", errors.New("每轮带多少只能选少、适中、多")
	}
	return memoryHead(hermes) + memoryUp(hermes) + memoryService(hermes, "hermes") + memoryPy(hermes, "size "+person+" "+strconv.Itoa(size), false) + " || exit 1; echo 'hostower: 改好了，新开的对话生效'", nil
}

// MemoryClear 清空一个人的记忆（L2）：停下 Hindsight，删掉数据库里他的那一份，再启动。还在名单里的人启动时会重建空的一份。
func MemoryClear(inst, rev, person string) (string, error) {
	if !InstanceRe.MatchString(inst) || !memoryIDRe.MatchString(person) || !memoryRevRe.MatchString(rev) {
		return "", errors.New("要清空的人不合法")
	}
	api, db := MemoryAPI(inst), inst+"-db"
	// 扩展要是装在这一份里，删掉会连累所有人：先确认没有。
	sql := "SET client_min_messages TO warning; DO $h$ BEGIN IF EXISTS (SELECT 1 FROM pg_extension e JOIN pg_namespace n ON n.oid = e.extnamespace WHERE n.nspname = 'user_" + person +
		"') THEN RAISE EXCEPTION 'extension'; END IF; END $h$; DROP SCHEMA IF EXISTS user_" + person + " CASCADE"
	return memoryHead(inst) + memoryRev(rev) + memoryUp(db) + memoryService(inst, "db") + memoryService(inst, "api") + memoryWait(inst) + "docker stop -t 75 " + api + " >/dev/null || exit 1; docker exec " + db +
		" psql -q -U hindsight -d hindsight -v ON_ERROR_STOP=1 -c " + snippet.Quote(sql) + " </dev/null; c=$?; docker start " + api +
		" >/dev/null && up || { echo 'hostower: Hindsight 没有重新起来：到“已安装”里重启它'; exit 1; }; [ \"$c\" = 0 ] || { echo 'hostower: 没清掉，记忆还在'; exit 1; }; echo 'hostower: 已清空'", nil
}

// MemoryRetry 把一个人没记住、没整理好的重新排上。
func MemoryRetry(inst, person string) (string, error) {
	if !InstanceRe.MatchString(inst) || !memoryIDRe.MatchString(person) {
		return "", errors.New("要重新整理的人不合法")
	}
	api := MemoryAPI(inst)
	return memoryHead(inst) + memoryUp(api) + memoryService(inst, "api") + "docker exec " + api + " python3 -I -c " + snippet.Quote(strings.TrimSpace(memoryRetryPy)) + " " + person + " </dev/null", nil
}

// ---------- 状态 ----------

// 状态行的几种状态。
const (
	MemoryOK        = "ok"
	MemoryStarting  = "starting"
	MemoryUnhealthy = "unhealthy"
	MemoryStopped   = "stopped"
	MemoryMissing   = "missing" // 没找到容器
)

// MemoryStatusCommand 是读状态的只读查询：两个容器的状态（里面有健康检查的输出）、Hindsight 在哪些容器网络里，以及有没有名单文件。
func MemoryStatusCommand(inst string) (string, error) {
	if !InstanceRe.MatchString(inst) {
		return "", errors.New("实例名不合法")
	}
	return "docker inspect --type container -f '{{.Name}} {{json .State}} {{range $k, $v := .NetworkSettings.Networks}}{{$k}} {{end}}' " + MemoryAPI(inst) + " " + inst + "-db 2>/dev/null; ls ~/.hostower/apps/" + inst + "/config.json 2>/dev/null", nil
}

// MemoryCount 是一个人的几个数字。
type MemoryCount struct {
	N     int64 `json:"n"`     // 记住了几条
	Last  int64 `json:"last"`  // 最近一条的时间（Unix 秒），没有时是 0
	Todo  int64 `json:"todo"`  // 还没整理的
	Queue int64 `json:"queue"` // 排着队、正在做的
	Bad   int64 `json:"bad"`   // 没记住或没整理好的
	Bytes int64 `json:"bytes"` // 占用的空间
}

// MemoryStatus 是解析好的状态。
type MemoryStatus struct {
	State string
	// Keys 是容器里那份密钥文件的编号，没读到时为空；People 为 nil 表示这次没有数字。
	// KeysRead 表示读到过编号（读到的是空的也算：密钥文件不在了）。
	Keys     string
	KeysRead bool
	At       time.Time // 数字是什么时候的
	Bytes    int64
	People   map[string]MemoryCount
	// Networks 是 Hindsight 的容器现在在的网络；HasList 表示实例目录里有名单文件。
	Networks []string
	HasList  bool
}

// ParseMemoryStatus 解析 MemoryStatusCommand 的输出。看不懂的部分丢掉，原文不往外传。
func ParseMemoryStatus(inst, out string) MemoryStatus {
	type log struct {
		End    time.Time
		Output string
	}
	type state struct {
		Status  string
		Running bool
		Health  *struct {
			Status string
			Log    []log
		}
	}
	st := MemoryStatus{State: MemoryMissing}
	found := map[string]state{}
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		if strings.HasSuffix(line, "/.hostower/apps/"+inst+"/config.json") {
			st.HasList = true
			continue
		}
		name, rest, ok := strings.Cut(line, " ")
		if !ok || !strings.HasPrefix(name, "/") {
			continue
		}
		var s state
		dec := json.NewDecoder(strings.NewReader(rest))
		if dec.Decode(&s) != nil {
			continue
		}
		found[name[1:]] = s
		if name[1:] == MemoryAPI(inst) {
			st.Networks = strings.Fields(rest[dec.InputOffset():])
		}
	}
	api, ok1 := found[MemoryAPI(inst)]
	db, ok2 := found[inst+"-db"]
	switch {
	case !ok1 || !ok2:
		return st
	case api.Status == "restarting" || db.Status == "restarting":
		st.State = MemoryUnhealthy
	case !api.Running || !db.Running:
		st.State = MemoryStopped
	case api.Health != nil && api.Health.Status == "starting":
		st.State = MemoryStarting
	case api.Health != nil && api.Health.Status == "unhealthy":
		st.State = MemoryUnhealthy
	default:
		st.State = MemoryOK
	}
	if api.Health == nil {
		return st
	}
	for _, l := range slices.Backward(api.Health.Log) {
		var o struct {
			V      int
			Keys   string
			Bytes  int64
			People map[string]MemoryCount
		}
		if json.Unmarshal([]byte(strings.TrimSpace(l.Output)), &o) != nil || o.V != 1 {
			continue
		}
		if !st.KeysRead {
			st.KeysRead = true
			if memoryRevRe.MatchString(o.Keys) {
				st.Keys = o.Keys
			}
		}
		if o.People == nil {
			continue
		}
		st.At, st.Bytes, st.People = l.End, max(o.Bytes, 0), map[string]MemoryCount{}
		for id, c := range o.People {
			if memoryIDRe.MatchString(id) {
				st.People[id] = c
			}
		}
		break
	}
	return st
}
