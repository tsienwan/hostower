package apps

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"net"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/tsienwan/hostower/internal/snippet"
)

// 应用迁移：把一台主机上的容器应用连同容器里的数据搬到另一台主机，搬完自动启动，两边跑同一个镜像。
//
// 这里不碰主机，只负责两件事：
//   - 生成只读的检查命令并解析结果（旧主机上装的是什么、用的哪些镜像、有哪些数据；新主机能不能装）；
//   - 把一次迁移渲染成若干步命令和各自的回滚命令。
//
// 步骤交给网关，由网关作为一个分步请求提交给内核（kernel.SubmitPlan）：照常判级、审批、执行、审计。
//
// 数据不经过面板：新主机用一把只给这一次用的密钥，经 SSH 直接从旧主机拉。那把密钥在旧主机上只能执行一个固定的脚本
// （打包输出选中的数据、算校验值），只接受从新主机的地址连过来，带过期时间，用完就删。

// 迁移各步的超时。
const (
	migratePrepareTimeout = 30 * time.Minute // 拉镜像
	migrateDataTimeout    = 6 * time.Hour    // 搬数据
	migrateStartTimeout   = 15 * time.Minute // 启动并等健康检查
)

var (
	volumeNameRe  = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)
	migratePathRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,127}$`)
	migrateHostRe = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)
	migrateUserRe = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)
	hostKeyRe     = regexp.MustCompile(`^ssh-ed25519 [A-Za-z0-9+/]{40,120}={0,2}$`)
	repoDigestRe  = regexp.MustCompile(`^([a-zA-Z0-9][a-zA-Z0-9_./:-]{0,254})@(sha256:[0-9a-f]{64})$`)
	migrateSizeRe = regexp.MustCompile(`^[0-9][0-9.]*[A-Za-z]{0,3}$`)
	migrateArchRe = regexp.MustCompile(`^[a-z0-9_]{1,20}$`)
)

// composeProject 是 Docker Compose 给容器和数据卷打的项目标签；项目名就是实例名。
const composeProject = "com.docker.compose.project"

// 应用目录里这些文件不算数据：配置由面板重新写到新主机，.env 里的密钥从凭据库重新取，不从旧主机搬。
var migrateSkip = map[string]bool{"compose.yaml": true, "app.json": true, ".env": true, "config.json": true, "removed.json": true, ".migrating": true}

// 每台主机上都有、不需要提醒的系统路径。
var systemMounts = []string{"/var/run/docker.sock", "/run/docker.sock", "/etc/localtime", "/etc/timezone", "/proc", "/sys", "/dev", "/lib/modules", "/etc/machine-id"}

// MigrateItem 是可以选择迁移的一项数据。
type MigrateItem struct {
	Kind string `json:"kind"` // volume（数据卷）| path（应用目录里的文件或子目录）
	Name string `json:"name"`
	Size string `json:"size,omitempty"` // 给人看的大小，查不到时为空
}

// MigrateImage 是旧主机上一个容器实际用的镜像。
type MigrateImage struct {
	Ref string `json:"ref"` // compose 里写的镜像（名称:标签）
	ID  string `json:"id"`  // 镜像编号
	// Pull 是按内容摘要拉取用的地址（仓库@sha256:…）。本地构建的镜像没有，迁移不了。
	Pull string `json:"pull,omitempty"`
}

// MigrateMount 是旧主机上一个容器实际挂载的一项（来自 docker inspect，不是从 compose 文件里猜的）。
// 每一项都有去向，确认单里全部列出来，不会有哪一项被悄悄略过。
type MigrateMount struct {
	Container string `json:"container"`
	Type      string `json:"type"` // volume | bind | tmpfs …
	Source    string `json:"source"`
	Dest      string `json:"dest"`
	// Class 是这一项的去向：item（可以选择迁移，对应 Item 那一项数据）| host（主机上的路径，不迁移，要自己处理）|
	// shared（别的应用的数据卷，这个应用只是借来挂一下，不归它管）|
	// anon（匿名数据卷，不能自动迁移）| system（每台主机都有的系统路径）| other（临时文件系统之类，没有要搬的东西）。
	Class string `json:"class"`
	Item  string `json:"item,omitempty"`
}

// MigrateSource 是旧主机上的检查结果。
type MigrateSource struct {
	Compose string         `json:"-"`
	Images  []MigrateImage `json:"images"`
	Items   []MigrateItem  `json:"items"`
	// Skipped 是应用目录里名字不规范、没法迁移的条目。
	Skipped []string `json:"skipped,omitempty"`
	Arch    string   `json:"arch"`
	User    string   `json:"user"`
	HostKey string   `json:"-"`
	IP      string   `json:"ip,omitempty"` // 查到的公网地址
	// Mounts 是各容器实际挂载的全部条目。
	Mounts []MigrateMount `json:"mounts"`
	// HostMounts 是其中挂进容器的主机路径（不在应用目录里的）：不迁移，只提醒。
	HostMounts []string `json:"hostMounts"`
	// Loose 是容器里写在挂载之外的文件（docker diff；不含临时目录），最多列几条，LooseCount 是总数。
	// 这些文件在重建容器时本来就会丢，迁移也不会带过去。
	Loose      []string `json:"loose,omitempty"`
	LooseCount int      `json:"looseCount,omitempty"`
}

// MigrateSourceCommand 是在旧主机上运行的只读检查。containers 是这个实例的容器名（来自“已安装”列表）。
func MigrateSourceCommand(inst string, containers []string) (string, error) {
	if !InstanceRe.MatchString(inst) {
		return "", errors.New("实例名不合法")
	}
	for _, c := range containers {
		if !containerNameRe.MatchString(c) {
			return "", errors.New("容器名不合法")
		}
	}
	return appDataCommand(inst, containers) + "echo '== arch'; uname -m; " + sshSideCommand + "echo '== end'", nil
}

// sshSideCommand 查出别的主机要连过来时需要的东西：账号、SSH 主机公钥、公网地址。
const sshSideCommand = "echo '== user'; id -un; " +
	"echo '== hostkey'; cat /etc/ssh/ssh_host_ed25519_key.pub; " +
	"echo '== ip'; curl -4 -s -m 8 https://www.cloudflare.com/cdn-cgi/trace 2>/dev/null | grep '^ip='; "

// parseSSHSide 解析 sshSideCommand 的几段；读不出主机公钥、地址时留空，由调用方提示。
func parseSSHSide(secs map[string][]string) (user, hostKey, ip string) {
	if u := first(secs["user"]); migrateUserRe.MatchString(u) {
		user = u
	}
	if f := strings.Fields(first(secs["hostkey"])); len(f) >= 2 && hostKeyRe.MatchString(f[0]+" "+f[1]) {
		hostKey = f[0] + " " + f[1]
	}
	if a := net.ParseIP(strings.TrimPrefix(first(secs["ip"]), "ip=")); a != nil && a.To4() != nil {
		ip = a.String()
	}
	return user, hostKey, ip
}

// appDataCommand 是查清一个容器应用有哪些数据的只读命令：迁移和备份共用。名字由调用方校验过。
func appDataCommand(inst string, containers []string) string {
	dir := instanceDir(inst)
	c := "echo '== compose'; cat " + dir + "/compose.yaml; echo; echo '== images'; "
	if len(containers) > 0 {
		c += "docker inspect --type container -f '{{.Config.Image}} {{.Image}}' " + strings.Join(containers, " ") + "; "
		// 每个容器实际挂载了什么，以及它在挂载之外写了哪些文件。
		c += "echo '== mounts'; docker inspect --type container -f '{{$n := .Name}}{{range .Mounts}}{{$n}}|{{.Type}}|{{.Name}}|{{.Source}}|{{.Destination}}{{println}}{{end}}' " + strings.Join(containers, " ") + "; echo '== diff'; "
		for _, n := range containers {
			c += "docker diff " + n + " 2>/dev/null | head -n 400; "
		}
	}
	return c + "echo '== digests'; docker image ls --no-trunc --digests --format '{{.ID}} {{.Repository}}@{{.Digest}}'; " +
		"echo '== home'; echo \"$HOME\"; " +
		"echo '== sizes'; docker system df -v --format '{{range .Volumes}}{{.Name}} {{.Size}}{{println}}{{end}}' 2>/dev/null; " +
		"if grep -qF 'ALEPH_MANAGED_BY: hostower' " + dir + "/compose.yaml; then echo '== creator profiles'; docker volume ls -q --filter label=" + composeProject + "=" + inst + " --filter label=com.docker.compose.volume=creator-profiles; fi; " +
		"echo '== entries'; ls -A1 " + dir + "; " +
		"echo '== du'; du -sh " + dir + "/* " + dir + "/.[!.]* 2>/dev/null; "
}

// sections 把“== 名字”分段的输出拆开。
func sections(out string) map[string][]string {
	secs := map[string][]string{}
	cur := ""
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		if strings.HasPrefix(line, "== ") {
			cur = strings.TrimPrefix(line, "== ")
			secs[cur] = []string{}
			continue
		}
		if cur != "" {
			secs[cur] = append(secs[cur], line)
		}
	}
	return secs
}

func first(lines []string) string {
	for _, l := range lines {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return ""
}

// ParseMigrateSource 解析 MigrateSourceCommand 的输出。
func ParseMigrateSource(inst, out string) (*MigrateSource, error) {
	secs := sections(out)
	if _, ok := secs["end"]; !ok {
		return nil, errors.New("旧主机上的检查没有跑完")
	}
	src, err := parseAppData(inst, secs)
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(src.Compose, "\n") {
		if strings.TrimSpace(line) == heredocTag {
			return nil, errors.New("这个应用的 compose.yaml 里有一行和面板用的分隔标记相同，没法迁移")
		}
	}
	if len(src.Images) == 0 {
		return nil, errors.New("旧主机上没有找到这个应用的容器，没法确定它用的是哪些镜像")
	}
	if src.Arch = first(secs["arch"]); !migrateArchRe.MatchString(src.Arch) {
		return nil, errors.New("读不出旧主机的处理器架构")
	}
	if src.User, src.HostKey, src.IP = parseSSHSide(secs); src.User == "" {
		return nil, errors.New("读不出旧主机上执行命令的账号")
	}
	return src, nil
}

// parseAppData 解析 appDataCommand 的输出。
func parseAppData(inst string, secs map[string][]string) (*MigrateSource, error) {
	src := &MigrateSource{Compose: strings.TrimRight(strings.Join(secs["compose"], "\n"), "\n") + "\n", HostMounts: []string{}, Items: []MigrateItem{}, Mounts: []MigrateMount{}}
	if strings.TrimSpace(src.Compose) == "" || strings.Contains(src.Compose, "No such file") {
		return nil, errors.New("主机上读不到这个应用的 compose.yaml")
	}
	// 镜像编号 → 能按摘要拉取的地址。
	pulls := map[string][]string{}
	for _, line := range secs["digests"] {
		f := strings.Fields(line)
		if len(f) == 2 && imageIDRe.MatchString(f[0]) && repoDigestRe.MatchString(f[1]) {
			pulls[f[0]] = append(pulls[f[0]], f[1])
		}
	}
	seen := map[string]bool{}
	for _, u := range ParseImagesInUse(strings.Join(secs["images"], "\n")) {
		if seen[u.Ref+" "+u.ID] {
			continue
		}
		seen[u.Ref+" "+u.ID] = true
		img := MigrateImage{Ref: u.Ref, ID: u.ID}
		// 优先用和 compose 里同一个仓库的那条摘要。
		want := strings.SplitN(normImage(u.Ref), ":", 2)[0]
		for _, p := range pulls[u.ID] {
			repo := repoDigestRe.FindStringSubmatch(p)[1]
			if img.Pull == "" || strings.SplitN(normImage(repo+":x"), ":", 2)[0] == want {
				img.Pull = p
			}
		}
		src.Images = append(src.Images, img)
	}
	sizes := map[string]string{}
	for _, line := range secs["sizes"] {
		if f := strings.Fields(line); len(f) == 2 && migrateSizeRe.MatchString(f[1]) {
			sizes[f[0]] = f[1]
		}
	}
	for _, line := range secs["du"] {
		if f := strings.Fields(line); len(f) == 2 && migrateSizeRe.MatchString(f[0]) {
			sizes["path:"+f[1][strings.LastIndex(f[1], "/")+1:]] = f[0]
		}
	}
	// 挂载清单：数据卷和应用目录里的条目可以迁移；别的主机路径只提醒。
	appDir := strings.TrimRight(first(secs["home"]), "/") + "/.hostower/apps/" + inst + "/"
	isAleph := strings.Contains(src.Compose, "ALEPH_MANAGED_BY: hostower")
	external := parseExternals(src.Compose).volumes
	added := map[string]bool{}
	var dests []string
	for _, line := range secs["mounts"] {
		f := strings.Split(line, "|")
		if len(f) != 5 {
			continue
		}
		mt := MigrateMount{Container: strings.TrimPrefix(f[0], "/"), Type: f[1], Source: f[3], Dest: f[4], Class: "other"}
		dests = append(dests, strings.TrimRight(mt.Dest, "/"))
		switch {
		case isAleph && mt.Type == "volume" && f[2] == inst+"_creator-bridge" && mt.Dest == "/run/aleph-browser":
			// 套接字与待投递的临时素材由新主机重建，不进入备份。
			mt.Class, mt.Source = "system", f[2]
		case mt.Type == "volume" && anonVolumeRe.MatchString(f[2]):
			mt.Class, mt.Source = "anon", f[2][:12]
		case mt.Type == "volume" && external[f[2]]:
			mt.Class, mt.Source = "shared", f[2]
		case mt.Type == "volume" && volumeNameRe.MatchString(f[2]):
			mt.Class, mt.Item, mt.Source = "item", "volume:"+f[2], f[2]
			if !added[mt.Item] {
				added[mt.Item] = true
				src.Items = append(src.Items, MigrateItem{Kind: "volume", Name: f[2], Size: sizes[f[2]]})
			}
		case mt.Type == "bind" && strings.HasPrefix(mt.Source, appDir):
			top := strings.SplitN(strings.TrimPrefix(mt.Source, appDir), "/", 2)[0]
			if migratePathRe.MatchString(top) && !migrateSkip[top] {
				mt.Class, mt.Item = "item", "path:"+top
			}
		case mt.Type == "bind" && isSystemMount(mt.Source):
			mt.Class = "system"
		case mt.Type == "bind":
			mt.Class = "host"
			if !added["host:"+mt.Source] {
				added["host:"+mt.Source] = true
				src.HostMounts = append(src.HostMounts, mt.Source)
			}
		}
		src.Mounts = append(src.Mounts, mt)
	}
	sort.Strings(src.HostMounts)
	// 写在挂载之外的文件：只算新增和改动的普通路径，临时目录不算。
	for _, line := range secs["diff"] {
		kind, path, ok := strings.Cut(strings.TrimSpace(line), " ")
		if !ok || (kind != "A" && kind != "C") || !strings.HasPrefix(path, "/") || isScratch(path) {
			continue
		}
		covered := false
		for _, d := range dests {
			// 挂载点本身和它的上级目录会出现在 diff 里，不算。
			if path == d || strings.HasPrefix(path, d+"/") || strings.HasPrefix(d, path+"/") {
				covered = true
				break
			}
		}
		if covered || kind == "C" && !strings.Contains(strings.TrimPrefix(path, "/"), "/") {
			continue
		}
		src.LooseCount++
		if len(src.Loose) < 8 {
			src.Loose = append(src.Loose, path)
		}
	}
	// 开关关闭后没有挂载登录卷，仍允许用户选择它参与备份或搬迁。
	profile := inst + "_creator-profiles"
	if isAleph && !added["volume:"+profile] && slices.Contains(secs["creator profiles"], profile) {
		src.Items = append(src.Items, MigrateItem{Kind: "volume", Name: profile, Size: sizes[profile]})
	}
	for _, e := range secs["entries"] {
		e = strings.TrimSpace(e)
		switch {
		case isAleph && (e == creatorPolicy || e == creatorPolicy+".pending"):
		case e == "" || migrateSkip[e] || strings.HasSuffix(e, ".removed"):
		case !migratePathRe.MatchString(e):
			src.Skipped = append(src.Skipped, e)
		default:
			src.Items = append(src.Items, MigrateItem{Kind: "path", Name: e, Size: sizes["path:"+e]})
		}
	}
	return src, nil
}

// externals 是 compose 里写成 external 的东西：它们是别的应用的，这个应用只是借来用。
type externals struct {
	networks, volumes map[string]bool
	subpaths          [][2]string // 只挂别的应用的数据卷里一个子目录的：{数据卷, 子目录}
}

// parseExternals 找出 compose 里借用的容器网络和数据卷。
// 数据卷不能算成这个应用的数据：不然备份会连别的应用的数据库、密钥一起带走，恢复和迁移会先清空那个卷。
func parseExternals(compose string) externals {
	type res struct {
		Name     string `yaml:"name"`
		External bool   `yaml:"external"`
	}
	var doc struct {
		Services map[string]struct {
			Volumes []yaml.Node `yaml:"volumes"`
		} `yaml:"services"`
		Networks map[string]res `yaml:"networks"`
		Volumes  map[string]res `yaml:"volumes"`
	}
	if yaml.Unmarshal([]byte(compose), &doc) != nil {
		return externals{}
	}
	pick := func(in map[string]res) map[string]bool {
		out := map[string]bool{}
		for key, r := range in {
			if r.External {
				out[cmp.Or(r.Name, key)] = true
			}
		}
		return out
	}
	x := externals{networks: pick(doc.Networks), volumes: pick(doc.Volumes)}
	for _, svc := range slices.Sorted(maps.Keys(doc.Services)) {
		for _, n := range doc.Services[svc].Volumes {
			var m struct {
				Source string `yaml:"source"`
				Volume struct {
					Subpath string `yaml:"subpath"`
				} `yaml:"volume"`
			}
			if n.Kind != yaml.MappingNode || n.Decode(&m) != nil || m.Volume.Subpath == "" {
				continue
			}
			if v, ok := doc.Volumes[m.Source]; ok && v.External {
				x.subpaths = append(x.subpaths, [2]string{cmp.Or(v.Name, m.Source), m.Volume.Subpath})
			}
		}
	}
	return x
}

var anonVolumeRe = regexp.MustCompile(`^[0-9a-f]{64}$`)

func isSystemMount(p string) bool {
	for _, s := range systemMounts {
		if p == s || strings.HasPrefix(p, s+"/") {
			return true
		}
	}
	return false
}

// isScratch 报告容器里的一个路径是不是临时性质的（写在这里的东西本来就不指望留下）。
func isScratch(p string) bool {
	for _, s := range []string{"/tmp", "/run", "/var/run", "/var/tmp", "/var/cache", "/var/lock", "/dev", "/proc", "/sys", "/root/.cache", "/var/log"} {
		if p == s || strings.HasPrefix(p, s+"/") {
			return true
		}
	}
	return false
}

// MigrateTarget 是新主机上的检查结果。
type MigrateTarget struct {
	Docker  bool   `json:"docker"`
	Compose bool   `json:"compose"`
	SSH     bool   `json:"ssh"` // 有 ssh 和 ssh-keygen
	Arch    string `json:"arch"`
	// Exists 表示新主机上已经有同名的应用目录；Volumes 是同名应用留下的数据卷。两样有一样就不能迁移。
	Exists  bool     `json:"exists"`
	Volumes []string `json:"volumes,omitempty"`
	FreeKB  int64    `json:"freeKB"`
	IP      string   `json:"ip,omitempty"`
	// From 是旧主机会看到的新主机地址：走公网时是公网地址；连的是内网或隧道地址时，是新主机去那里的出口地址。查不到时为空。
	From string `json:"from,omitempty"`
	// Missing 是旧主机挂进容器、而新主机上没有的主机路径。
	Missing []string `json:"missing"`
	// Reach 是新主机到旧主机 SSH 端口的连通情况：ok | unreachable | mismatch（连上了，但不是那台主机）| unknown。
	Reach string `json:"reach"`
}

// MigrateTargetCommand 是在新主机上运行的只读检查。mounts 是要看在不在的主机路径；addr、port 是旧主机的 SSH 地址。
func MigrateTargetCommand(inst string, mounts []string, addr string, port int) (string, error) {
	if !InstanceRe.MatchString(inst) {
		return "", errors.New("实例名不合法")
	}
	dir := instanceDir(inst)
	c := "echo '== docker'; if command -v docker >/dev/null 2>&1; then echo docker; fi; if docker compose version >/dev/null 2>&1; then echo compose; fi; " +
		"if command -v ssh >/dev/null 2>&1 && command -v ssh-keygen >/dev/null 2>&1; then echo ssh; fi; " +
		"echo '== arch'; uname -m; " +
		"echo '== exists'; if [ -e " + dir + " ]; then echo yes; fi; " +
		"echo '== volumes'; docker volume ls -q --filter label=" + composeProject + "=" + inst + " 2>/dev/null; " +
		"echo '== free'; df -Pk \"$HOME\" | tail -n 1; " +
		"echo '== ip'; curl -4 -s -m 8 https://www.cloudflare.com/cdn-cgi/trace 2>/dev/null | grep '^ip='; " +
		"echo '== mounts'; "
	for _, m := range mounts {
		q := snippet.Quote(m)
		if strings.HasPrefix(m, "~/") {
			q = `"$HOME"/` + snippet.Quote(strings.TrimPrefix(m, "~/"))
		}
		c += "if [ -e " + q + " ]; then echo " + snippet.Quote("has "+m) + "; fi; "
	}
	c += "echo '== keyscan'; "
	if addr != "" {
		if err := checkSSHAddr(addr, port); err != nil {
			return "", err
		}
		c += "ssh-keyscan -T 8 -t ed25519 -p " + strconv.Itoa(port) + " " + addr + " 2>/dev/null; "
		if privateAddr(addr) {
			c += "echo '== route'; ip -4 route get " + addr + " 2>/dev/null; "
		}
	}
	return c + "echo '== end'", nil
}

// privateAddr 报告一个地址是不是内网或隧道地址（写的是域名时算不是）。
func privateAddr(addr string) bool {
	ip := net.ParseIP(addr)
	if ip = ip.To4(); ip == nil {
		return false
	}
	return ip.IsPrivate() || ip[0] == 100 && ip[1]&0xc0 == 64
}

var routeSrcRe = regexp.MustCompile(` src ([0-9.]+)`)

func checkSSHAddr(addr string, port int) error {
	if !migrateHostRe.MatchString(addr) {
		return errors.New("SSH 地址不对：只写 IP 或域名")
	}
	if port < 1 || port > 65535 {
		return errors.New("SSH 端口不对")
	}
	return nil
}

// ParseMigrateTarget 解析 MigrateTargetCommand 的输出。mounts 是当时查的那些路径，hostKey 是直接从旧主机读到的主机公钥。
func ParseMigrateTarget(out string, mounts []string, hostKey string) (*MigrateTarget, error) {
	secs := sections(out)
	if _, ok := secs["end"]; !ok {
		return nil, errors.New("新主机上的检查没有跑完")
	}
	t := &MigrateTarget{Missing: []string{}, Reach: "unknown"}
	for _, l := range secs["docker"] {
		switch strings.TrimSpace(l) {
		case "docker":
			t.Docker = true
		case "compose":
			t.Compose = true
		case "ssh":
			t.SSH = true
		}
	}
	t.Arch = first(secs["arch"])
	t.Exists = first(secs["exists"]) == "yes"
	for _, v := range secs["volumes"] {
		if v = strings.TrimSpace(v); volumeNameRe.MatchString(v) {
			t.Volumes = append(t.Volumes, v)
		}
	}
	if f := strings.Fields(first(secs["free"])); len(f) >= 4 {
		t.FreeKB, _ = strconv.ParseInt(f[3], 10, 64)
	}
	if ip := net.ParseIP(strings.TrimPrefix(first(secs["ip"]), "ip=")); ip != nil && ip.To4() != nil {
		t.IP = ip.String()
	}
	t.From = t.IP
	if route, ok := secs["route"]; ok {
		t.From = ""
		if m := routeSrcRe.FindStringSubmatch(strings.Join(route, " ")); m != nil && net.ParseIP(m[1]) != nil {
			t.From = m[1]
		}
	}
	has := map[string]bool{}
	for _, l := range secs["mounts"] {
		if p, ok := strings.CutPrefix(l, "has "); ok {
			has[p] = true
		}
	}
	for _, m := range mounts {
		if !has[m] {
			t.Missing = append(t.Missing, m)
		}
	}
	if hostKey != "" {
		t.Reach = "unreachable"
		for _, l := range secs["keyscan"] {
			if f := strings.Fields(l); len(f) == 3 && f[1] == "ssh-ed25519" {
				if f[1]+" "+f[2] == hostKey {
					t.Reach = "ok"
					break
				}
				t.Reach = "mismatch"
			}
		}
	}
	return t, nil
}

// SameArch 比较两台主机的处理器架构（uname -m 的输出；x86_64 和 amd64、aarch64 和 arm64 算同一种）。
func SameArch(a, b string) bool {
	norm := func(s string) string {
		switch s {
		case "amd64":
			return "x86_64"
		case "arm64":
			return "aarch64"
		}
		return s
	}
	return a != "" && norm(a) == norm(b)
}

// Migration 是一次迁移的全部内容：渲染步骤所需的一切都在这里，提交之后不再变。
type Migration struct {
	Rec     Record
	Compose string
	// Memory 是长期记忆的名单（记在 config.json 里，不在 app.json 里），跟着迁到新主机；别的应用为 nil。
	Memory *Memory
	Images []MigrateImage
	// Volumes、Paths 是选中要迁移的数据卷和应用目录里的条目；都为空表示只迁配置、不搬数据。
	Volumes []string
	Paths   []string
	// HasEnv 表示新主机的 .env 由标准输入写入（密钥从凭据库取，见网关）。
	HasEnv bool
	// 旧主机的 SSH 地址、端口、执行命令的账号和主机公钥（新主机只连公钥对得上的那一台）。
	SrcAddr    string
	SrcPort    int
	SrcUser    string
	SrcHostKey string
	// TargetIP 是旧主机会看到的新主机地址：非空时那把密钥只接受从这个地址连过来。
	TargetIP string
	// To 是新主机在面板里的名字，记进旧主机的 app.json（“已迁到 …”）。
	To string
}

// MigrateStep 是迁移的一步。On 是 src（旧主机）或 dst（新主机）。
type MigrateStep struct {
	Title   string
	On      string
	Command string
	Undo    string
	Timeout time.Duration
	// Env 表示这一步的标准输入是 .env 的内容（只有新主机的准备那一步）。
	Env bool
	// StdinFrom 非零表示这一步的标准输入来自前面第几步的输出（传一次性密钥的公钥）。
	StdinFrom int
}

func (m *Migration) check() error {
	if m.Rec.Binding != nil {
		return errBindingInUse
	}
	if m.Rec.App == SearchAdapter {
		return errors.New("请在目标主机重新安装独立搜索适配器并按助手重新授权")
	}
	if m.Rec.App == "prowlarr" && (m.Rec.Params["aleph"] != "" || m.Rec.Params["remote_aleph"] != "" || m.Rec.Params["search_url"] != "" || len(parseExternals(m.Compose).networks) != 0) {
		return errors.New("迁移 Prowlarr 前请先解除 Aleph 关联，到目标主机后重新选择")
	}
	if m.Rec.Type != TypeCompose || !InstanceRe.MatchString(m.Rec.Instance) {
		return errors.New("只有容器应用能迁移")
	}
	if strings.TrimSpace(m.Compose) == "" {
		return errors.New("没有 compose 文件")
	}
	for _, line := range strings.Split(m.Compose, "\n") {
		if strings.TrimSpace(line) == heredocTag {
			return errors.New("compose 文件里有一行和面板用的分隔标记相同")
		}
	}
	if len(m.Images) == 0 {
		return errors.New("不知道这个应用用的是哪些镜像")
	}
	for _, img := range m.Images {
		if !removeImageRe.MatchString(img.Ref) || !imageIDRe.MatchString(img.ID) {
			return errors.New("镜像信息不合法")
		}
		if !repoDigestRe.MatchString(img.Pull) {
			return fmt.Errorf("镜像 %s 没有内容摘要（多半是在主机上现场构建的），没法保证新主机上是同一个版本", img.Ref)
		}
	}
	for _, v := range m.Volumes {
		if !volumeNameRe.MatchString(v) {
			return errors.New("数据卷的名字不合法")
		}
	}
	for _, p := range m.Paths {
		if !migratePathRe.MatchString(p) || migrateSkip[p] {
			return errors.New("应用目录里的条目名不合法")
		}
	}
	if !m.hasData() {
		return nil
	}
	return m.key().check()
}

func (m *Migration) key() *pullKey {
	return &pullKey{tag: "hostower-migrate-" + m.Rec.Instance, dir: "~/.hostower/migrate/" + m.Rec.Instance, addr: m.SrcAddr, port: m.SrcPort,
		user: m.SrcUser, hostKey: m.SrcHostKey, from: m.TargetIP, src: "旧主机"}
}

func (m *Migration) hasData() bool { return len(m.Volumes)+len(m.Paths) > 0 }

func (m *Migration) mounts(mode string) string {
	return dataMounts(m.Rec.Instance, m.Volumes, m.Paths, mode)
}

// sumScript 在临时容器里给选中的数据算一个校验值：每个文件的 SHA-256，按路径排序后再算一次。两边一样才算搬对了。
const sumScript = `cd /m && find . -type f -exec sha256sum {} + | sort -k 2 | sha256sum`

// Steps 把迁移渲染成按顺序执行的步骤。回滚命令都能重复执行。
func (m *Migration) Steps() ([]MigrateStep, error) {
	if err := m.check(); err != nil {
		return nil, err
	}
	inst := m.Rec.Instance
	dir := instanceDir(inst)
	key := m.key()
	p := " -p " + inst
	helper := purgeHelperImage

	// ---- 新主机：拉取同一份镜像，写好配置，建好容器和数据卷，但不启动 ----
	var prep strings.Builder
	prep.WriteString("docker compose version </dev/null >/dev/null 2>&1 || { echo 'hostower: 这台主机没有 Docker Compose v2（docker compose 命令）'; exit 3; }; ")
	prep.WriteString(subpathGuard(m.Compose))
	prep.WriteString(linkGuard(m.Compose))
	prep.WriteString(`volumes="$(docker volume ls -q --filter label=` + composeProject + "=" + inst + ` </dev/null)" && [ -z "$volumes" ] || { echo 'hostower: 这台主机上留有同名应用的数据卷，先清理掉再迁移'; exit 4; }; `)
	prep.WriteString("umask 077 && mkdir -p ~/.hostower/apps && mkdir " + dir + " && cd " + dir + " && : > .migrating && ")
	if m.HasEnv {
		prep.WriteString("cat > .env && ")
	}
	if m.Rec.App == "aleph" {
		prep.WriteString(alephKeyGuard)
	}
	prep.WriteString("printf '%s\\n' " + snippet.Quote(recordJSON(m.Rec)) + " > app.json && ")
	if m.Memory != nil && m.Memory.Rev != "" {
		prep.WriteString("printf '%s\\n' " + snippet.Quote(m.Memory.configJSON(inst)) + " > config.json && ")
	}
	prep.WriteString(writeCreatorPolicy(m.Rec))
	if m.Rec.App == "aleph" && !hasCreatorBrowser(m.Rec) && slices.Contains(m.Volumes, inst+"_creator-profiles") {
		// 关闭状态的 Compose 不会代建这个卷，显式保留归属，便于重开和清理。
		prep.WriteString(ensureCreatorProfile(inst))
	}
	prep.WriteString("cat > compose.yaml <<'" + heredocTag + "' && ")
	for _, img := range m.Images {
		prep.WriteString("docker pull " + img.Pull + " && docker tag " + img.Pull + " " + img.Ref + " && ")
	}
	prep.WriteString("docker compose" + p + " create\n")
	prep.WriteString(strings.TrimRight(m.Compose, "\n") + "\n")
	prep.WriteString(heredocTag)
	// 只收拾这次迁移建出来的东西：目录里有 .migrating 标记才动手。
	abs := `"$HOME/.hostower/apps/` + inst + `:/d"`
	undoPrep := "[ -e " + dir + "/.migrating ] || exit 0; cd " + dir + " && { [ ! -f compose.yaml ] || docker compose" + p + " down -v; }" + purgeCreatorVolumes(m.Rec) + " && cd && { rm -rf " + dir + " 2>/dev/null || sudo -n rm -rf " + dir + " 2>/dev/null || " +
		"{ docker run --rm -v " + abs + " " + helper + " sh -c 'rm -rf /d/* /d/.[!.]* /d/..?*' && rm -rf " + dir + "; }; }"
	steps := []MigrateStep{{Title: "新主机：拉取同一份镜像，写好配置", On: "dst", Command: prep.String(), Undo: undoPrep, Timeout: migratePrepareTimeout, Env: m.HasEnv}}

	// 旧主机上的记录：迁移成功后记下迁到了哪里。
	moved := m.Rec
	moved.MovedTo = m.To
	mark := "cd " + dir + " && printf '%s\\n' " + snippet.Quote(recordJSON(moved)) + " > app.json"
	unmark := "cd " + dir + " && printf '%s\\n' " + snippet.Quote(recordJSON(m.Rec)) + " > app.json"
	stop := MigrateStep{Title: "旧主机：停止应用", On: "src", Command: "cd " + dir + " && docker compose" + p + " stop", Undo: "cd " + dir + " && docker compose" + p + " start"}

	// 启动后核对：新主机上各容器用的镜像编号要和旧主机上的一样。
	ids := map[string]bool{}
	for _, img := range m.Images {
		ids[img.ID] = true
	}
	var want []string
	for id := range ids {
		want = append(want, id)
	}
	sort.Strings(want)
	start := MigrateStep{Title: "新主机：启动应用，核对镜像", On: "dst", Timeout: migrateStartTimeout,
		Command: "cd " + dir + " && docker compose" + p + " up -d --wait && " +
			`got="$(docker ps -a -q --filter label=` + composeProject + "=" + inst + ` | xargs docker inspect --type container -f '{{.Image}}' | sort -u | tr '\n' ' ')" && ` +
			`[ "$got" = '` + strings.Join(want, " ") + ` ' ] || { echo 'hostower: 新应用没有正常启动，或者它用的镜像和旧主机上的不一样'; exit 1; }`}

	if !m.hasData() {
		return append(steps, stop, start,
			MigrateStep{Title: "旧主机：标记为已迁出", On: "src", Command: mark, Undo: unmark},
			MigrateStep{Title: "新主机：收尾", On: "dst", Command: "rm -f " + dir + "/.migrating"}), nil
	}

	// ---- 一次性密钥：新主机生成，公钥经面板带到旧主机，私钥不离开新主机 ----
	steps = append(steps, MigrateStep{Title: "新主机：生成一次性密钥", On: "dst", Command: key.keygen(), Undo: "rm -rf " + key.dir})
	// 旧主机上那把密钥只能执行这个脚本：打包输出选中的数据、算校验值。
	send := "data) exec docker run --rm --network none" + m.mounts(":ro") + " " + helper + " tar -C /m -cf - . ;;\n" +
		"sum) exec docker run --rm --network none" + m.mounts(":ro") + " " + helper + " sh -c '" + sumScript + "' ;;\n"
	steps = append(steps, MigrateStep{Title: "旧主机：让这把密钥只能读取选中的数据", On: "src", Command: key.allow(send), Undo: key.revoke(), StdinFrom: len(steps)})
	steps = append(steps, MigrateStep{Title: "新主机：试连旧主机", On: "dst", Command: key.try()})
	steps = append(steps, stop)

	// 新建容器时 Docker 会把镜像里自带的文件拷进空数据卷：先清空，免得和旧主机的数据混在一起。
	// 接收时把整个应用目录挂进去（条目可能是单个文件，新主机上还不存在，没法逐个挂）。
	recv := ""
	for _, v := range m.Volumes {
		recv += " -v " + v + ":/m/vol/" + v
	}
	if len(m.Paths) > 0 {
		recv += ` -v "$HOME/.hostower/apps/` + inst + `:/m/dir"`
	}
	ssh := key.ssh()
	pull := ssh + " data | docker run --rm -i --network none" + recv + " " + helper + " sh -c 'find /m/vol -mindepth 2 -delete 2>/dev/null; exec tar -C /m -xf -' || { echo 'hostower: 数据没有传完'; exit 1; }; " +
		`a="$(` + ssh + ` sum)"; b="$(docker run --rm --network none` + m.mounts(":ro") + " " + helper + " sh -c '" + sumScript + `')"; ` +
		`[ -n "$a" ] && [ "$a" = "$b" ] || { echo 'hostower: 两边的数据对不上'; exit 1; }; echo "hostower: 数据已核对一致 $a"`
	steps = append(steps, MigrateStep{Title: "新主机：从旧主机直接拉取数据并核对", On: "dst", Command: pull, Timeout: migrateDataTimeout})
	steps = append(steps, start)
	steps = append(steps, MigrateStep{Title: "旧主机：收回密钥，标记为已迁出", On: "src", Command: "{ " + key.drop() + "; true; }; rm -rf " + key.dir + "; " + mark, Undo: unmark})
	steps = append(steps, MigrateStep{Title: "新主机：收尾", On: "dst", Command: "rm -rf " + key.dir + "; rm -f " + dir + "/.migrating"})
	return steps, nil
}
