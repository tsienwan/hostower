package diskuse

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

// 能清理的几项。每一项都说得清删的是什么、删了会怎样，而且删完系统和应用照常用。
const (
	ItemApt     = "apt"     // 下载过的 deb 安装包
	ItemDnf     = "dnf"     // dnf 的缓存
	ItemJournal = "journal" // systemd 日志，留最近 200 MB
	ItemImages  = "images"  // Docker 的悬空镜像：没有标签、也没有容器在用
	ItemBuild   = "build"   // Docker 的构建缓存
	ItemTmp     = "tmp"     // /tmp、/var/tmp 里 30 天没动过的文件
)

// journalKeepKB 是清理 systemd 日志时留下的大小。
const journalKeepKB = 200 * 1024

// oldTmp 选出旧的临时文件：30 天没改过、没读过、属性也没变过的普通文件。
// 隐藏文件和锁文件、进程号文件不动：X、数据库的锁长期开着也不会更新时间。
const oldTmp = `find /tmp /var/tmp -xdev -type f -mtime +30 -atime +30 -ctime +30 ! -path '*/.*' ! -name '*.lock' ! -name '*.pid'`

// CleanCommand 看几样能清理的东西各占多少。
var CleanCommand = `echo '== clean'; ` + permsCommand +
	`if command -v apt-get >/dev/null 2>&1; then echo "apt $(du -sk /var/cache/apt/archives 2>/dev/null)"; ` +
	`elif command -v dnf >/dev/null 2>&1; then echo "dnf $(du -sk /var/cache/dnf 2>/dev/null)"; echo "dnf $(du -sk /var/cache/libdnf5 2>/dev/null)"; fi; ` +
	`if command -v journalctl >/dev/null 2>&1 && [ -d /var/log/journal ]; then echo "journal $(du -sk /var/log/journal 2>/dev/null)"; fi; ` +
	`if find / -maxdepth 0 -printf '' >/dev/null 2>&1; then ` + asRoot(func(sudo string) string {
	return sudo + oldTmp + ` -printf '%b\n' 2>/dev/null | awk '{ n++; s += $1 } END { print "tmp", s+0, n+0 }'`
}) + `; fi; ` +
	`if command -v docker >/dev/null 2>&1; then if timeout 5 docker info >/dev/null 2>&1; then echo docker; ` + dockerSizes("") +
	`; elif sudo -n timeout 5 docker info >/dev/null 2>&1; then echo sudo-docker; ` + dockerSizes("sudo -n ") + `; fi; fi`

func dockerSizes(sudo string) string {
	return sudo + `docker images -f dangling=true --format 'dangling {{.Size}}'; ` + sudo + `timeout 12 docker system df --format 'df {{.Type}}|{{.Reclaimable}}'`
}

// Item 是一项能清理的东西。
type Item struct {
	Key   string `json:"key"`
	Bytes int64  `json:"bytes"` // 大约能腾出多少
	Count int    `json:"count,omitempty"`
}

// Clean 是 CleanCommand 的结果。
type Clean struct {
	Perms
	Items []Item `json:"items"`
	// Unused 是没有容器在用的镜像一共多大（不在这里清：可能是自己构建的、删了找不回来，去容器页逐个挑）。
	Unused int64 `json:"unused,omitempty"`
	docker string
}

// minItem 以下的不列：清了也腾不出什么。
const minItem = 1 << 20

var sizeRe = regexp.MustCompile(`^([0-9.]+)\s*([kKMGTP]?)B`)

// DockerSize 解析 Docker 打印的大小（十进制单位）："1.2GB"、"340MB (12%)"、"0B"。
func DockerSize(s string) int64 {
	m := sizeRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0
	}
	f, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0
	}
	for _, u := range []string{"", "k", "M", "G", "T", "P"} {
		if strings.EqualFold(u, m[2]) {
			break
		}
		f *= 1000
	}
	return int64(f)
}

// ParseClean 解析 CleanCommand 的输出。
func ParseClean(out string) Clean {
	c := Clean{Items: []Item{}}
	kb := map[string]int64{}
	bytes := map[string]int64{}
	count := map[string]int{}
	for _, l := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		k, v, _ := strings.Cut(l, " ")
		f := strings.Fields(v)
		switch k {
		case "apt", "dnf", "journal":
			if len(f) > 0 {
				n, _ := strconv.ParseInt(f[0], 10, 64)
				kb[k] += max(0, n)
			}
		case "tmp":
			if len(f) == 2 {
				b, _ := strconv.ParseInt(f[0], 10, 64)
				bytes["tmp"] = max(0, b) * 512
				count["tmp"], _ = strconv.Atoi(f[1])
			}
		case "docker", "sudo-docker":
			c.docker = k
		case "dangling":
			bytes["images"] += DockerSize(v)
			count["images"]++
		case "df":
			switch typ, size, _ := strings.Cut(v, "|"); typ {
			case "Images":
				c.Unused = DockerSize(size)
			case "Build Cache":
				bytes["build"] = DockerSize(size)
			}
		default:
			c.line(l)
		}
	}
	bytes["apt"], bytes["dnf"] = kb["apt"]*1024, kb["dnf"]*1024
	bytes["journal"] = max(0, kb["journal"]-journalKeepKB) * 1024
	for _, k := range []string{ItemApt, ItemDnf, ItemJournal, ItemTmp, ItemImages, ItemBuild} {
		if bytes[k] >= minItem && c.can(k) {
			c.Items = append(c.Items, Item{Key: k, Bytes: bytes[k], Count: count[k]})
		}
	}
	return c
}

// can 报告登录账号清不清得了这一项。
func (c Clean) can(item string) bool {
	if item == ItemImages || item == ItemBuild {
		return c.docker != ""
	}
	return c.full()
}

var itemNames = map[string]string{
	ItemApt: "清理软件包缓存", ItemDnf: "清理软件包缓存", ItemJournal: "清理旧的系统日志", ItemTmp: "清理旧的临时文件",
	ItemImages: "清理 Docker 悬空镜像", ItemBuild: "清理 Docker 构建缓存",
}

// ActionCommand 按检查结果拼出清理命令，intent 是给人看的说明。只认检查出来的那几项，顺序固定。
func ActionCommand(c Clean, keys []string) (cmd, intent string, err error) {
	want := map[string]bool{}
	for _, k := range keys {
		if itemNames[k] == "" {
			return "", "", errors.New("没有这个清理项")
		}
		want[k] = true
	}
	sudo := ""
	if !c.Root {
		sudo = "sudo -n "
	}
	docker := "docker "
	if c.docker == "sudo-docker" {
		docker = "sudo -n docker "
	}
	var cmds []string
	for _, it := range c.Items {
		if !want[it.Key] {
			continue
		}
		intent = itemNames[it.Key]
		switch it.Key {
		case ItemApt:
			cmds = append(cmds, sudo+"apt-get clean")
		case ItemDnf:
			cmds = append(cmds, sudo+"dnf clean all")
		case ItemJournal:
			cmds = append(cmds, sudo+"journalctl --vacuum-size=200M")
		case ItemTmp:
			cmds = append(cmds, sudo+oldTmp+" -delete")
		case ItemImages:
			cmds = append(cmds, docker+"image prune -f")
		case ItemBuild:
			cmds = append(cmds, docker+"builder prune -a -f")
		}
	}
	if len(cmds) == 0 {
		return "", "", errors.New("选中的几项现在没有可以清理的，刷新看看")
	}
	if len(cmds) > 1 {
		intent = "清理磁盘空间（" + strconv.Itoa(len(cmds)) + " 项）"
	}
	return strings.Join(cmds, " && "), intent, nil
}
