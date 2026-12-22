package executor

import (
	"fmt"
	"hash/fnv"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/tsienwan/hostower/internal/diskuse"
	"github.com/tsienwan/hostower/internal/inventory"
)

// 模拟主机的“磁盘”页（见 internal/diskuse）：一棵按比例分的目录树，加几样能清理的东西；清理过的再看就没了。

type simDir struct {
	name  string
	share float64 // 占上一层的比例；剩下的算直接放在这一层的文件
}

var simDirs = map[string][]simDir{
	"/":                          {{"var", 0.52}, {"usr", 0.17}, {"home", 0.14}, {"opt", 0.08}, {"srv", 0.05}, {"boot", 0.012}, {"root", 0.004}, {"etc", 0.0006}, {"tmp", 0.018}},
	"/var":                       {{"lib", 0.74}, {"log", 0.17}, {"cache", 0.07}, {"backups", 0.006}, {"tmp", 0.004}, {"spool", 0.0002}},
	"/var/lib":                   {{"docker", 0.83}, {"postgresql", 0.11}, {"apt", 0.03}, {"dpkg", 0.02}},
	"/var/lib/docker":            {{"overlay2", 0.66}, {"volumes", 0.21}, {"containers", 0.08}, {"buildkit", 0.04}, {"image", 0.004}},
	"/var/lib/docker/containers": {{"a41c9d0b77e2", 0.93}, {"5be2f0c4d1aa", 0.05}},
	"/var/log":                   {{"journal", 0.81}, {"nginx", 0.12}, {"apt", 0.01}},
	"/var/cache":                 {{"apt", 0.86}, {"debconf", 0.05}, {"man", 0.03}},
	"/usr":                       {{"lib", 0.58}, {"share", 0.2}, {"bin", 0.12}, {"local", 0.06}, {"src", 0.03}},
	"/home":                      {{"ops", 0.92}, {"deploy", 0.07}},
	"/data":                      {{"backups", 0.61}, {"media", 0.27}, {"exports", 0.08}, {"lost+found", 0.00001}},
}

// dirKB 是一个目录在模拟的分区里占多少；没登记过的目录按名字算出固定的几个子目录。
func (sh *simHost) dirKB(dir string) (kb int64, sub []simDir) {
	root, total := "/", float64(sh.diskKB)*sh.diskUse
	if dir == "/data" || strings.HasPrefix(dir, "/data/") {
		root, total = "/data", float64(sh.diskKB)/3
	}
	at := root
	for _, seg := range strings.Split(strings.Trim(strings.TrimPrefix(dir, root), "/"), "/") {
		if seg == "" {
			continue
		}
		share := 0.0
		for _, d := range simSub(at) {
			if d.name == seg {
				share = d.share
			}
		}
		total *= share
		at = path.Join(at, seg)
	}
	return int64(total), simSub(dir)
}

func simSub(dir string) []simDir {
	if l, ok := simDirs[dir]; ok {
		return l
	}
	h := fnv.New32a()
	h.Write([]byte(dir))
	n := h.Sum32()
	if strings.Count(dir, "/") > 4 || n%4 == 0 {
		return nil
	}
	names := []string{"current", "releases", "cache", "static", "archive", "2026-11", "2026-12", "shared"}
	return []simDir{{names[n%8], 0.55}, {names[(n+3)%8], 0.25}, {names[(n+5)%8], 0.08}}
}

var (
	simDiskUseRe   = regexp.MustCompile(` du -x -k -d 1 (\S+|'[^']+') 2>/dev/null`)
	simDiskFilesRe = regexp.MustCompile(` find (\S+|'[^']+') -xdev -type f -size `)
)

func (sh *simHost) diskCommand(h inventory.Host, cmd string) ([]string, int, bool) {
	perms := []string{"user root", "root"}
	docker := h.HasTag("docker")
	const mark = "9999999999999 exit=0"
	switch {
	case strings.HasPrefix(cmd, "echo '== usage'; "):
		m := simDiskUseRe.FindStringSubmatch(cmd)
		if m == nil {
			return nil, 1, true
		}
		dir := strings.Trim(m[1], "'")
		kb, sub := sh.dirKB(dir)
		out := append(append([]string{"== usage"}, perms...), "mount /", "mount /proc", "mount /sys", "mount /dev", "mount /run", "mount /data")
		if kb == 0 {
			return []string{strings.Join(append(out, "missing", "== scan", "== sizes", "9999999999999 exit=1"), "\n")}, 0, true
		}
		out = append(out, "== scan")
		prefix := strings.TrimSuffix(dir, "/") + "/"
		if dir == "/" {
			out = append(out, "/proc", "/sys", "/dev", "/run", "/data")
		}
		for _, d := range sub {
			out = append(out, prefix+d.name)
		}
		out = append(out, "== sizes", mark, fmt.Sprintf("%d\t%s", kb, dir))
		sort.Slice(sub, func(i, j int) bool { return sub[i].share > sub[j].share })
		for _, d := range sub {
			out = append(out, fmt.Sprintf("%d\t%s", int64(float64(kb)*d.share), prefix+d.name))
		}
		return []string{strings.Join(out, "\n")}, 0, true
	case strings.HasPrefix(cmd, "echo '== files'; "):
		m := simDiskFilesRe.FindStringSubmatch(cmd)
		if m == nil {
			return nil, 1, true
		}
		dir := strings.Trim(m[1], "'")
		files := map[string]float64{
			"/var/lib/docker/containers/a41c9d0b77e2/a41c9d0b77e2-json.log": 0.9, "/var/lib/docker/overlay2/9f1b/diff/usr/lib/libtorch_cpu.so": 0.03,
			"/var/lib/postgresql/16/main/base/16384/24601": 0.4, "/var/log/journal/6f0a/system@0005f1.journal": 0.12, "/var/log/nginx/access.log": 0.6, "/home/ops/dump-2026-10.sql.gz": 0.5,
			"/usr/lib/locale/locale-archive": 0.02,
		}
		if dir == "/data" {
			files = map[string]float64{"/data/backups/web-2026-12-20.tar.zst": 0.3, "/data/backups/web-2026-12-13.tar.zst": 0.28, "/data/media/launch video.mp4": 0.2}
		}
		type file struct {
			blocks int64
			path   string
		}
		var l []file
		for p, share := range files {
			// 按所在的二三级目录估一个大小，和目录占用对得上就行。
			parts := strings.Split(p, "/")
			base, _ := sh.dirKB(strings.Join(parts[:min(4, len(parts)-1)], "/"))
			l = append(l, file{int64(float64(base) * share * 2 / 3), p})
		}
		sort.Slice(l, func(i, j int) bool { return l[i].blocks > l[j].blocks })
		out := append(append([]string{"== files"}, perms...), mark)
		for i, f := range l {
			out = append(out, fmt.Sprintf("%d %d.5 %s", f.blocks, time.Now().Add(-time.Duration(i*i*37)*time.Hour).Unix(), f.path))
		}
		return []string{strings.Join(out, "\n")}, 0, true
	case cmd == diskuse.CleanCommand:
		out := append([]string{"== clean"}, perms...)
		size := func(key string, gb float64) float64 {
			if sh.cleaned[key] {
				return 0
			}
			return gb * (0.4 + sh.seed)
		}
		if !strings.HasPrefix(sh.os, "Alpine") {
			pm, dir := "apt", "/var/cache/apt/archives"
			if strings.HasPrefix(sh.os, "Rocky") {
				pm, dir = "dnf", "/var/cache/dnf"
			}
			out = append(out, fmt.Sprintf("%s %d\t%s", pm, int(size(pm, 0.9)*1048576), dir), fmt.Sprintf("journal %d\t/var/log/journal", 180000+int(size("journal", 1.8)*1048576)),
				fmt.Sprintf("tmp %d %d", int(size("tmp", 0.3)*2097152), int(size("tmp", 140))))
		}
		if docker {
			out = append(out, "docker")
			if !sh.cleaned["images"] {
				out = append(out, fmt.Sprintf("dangling %.1fMB", 610*(0.4+sh.seed)), fmt.Sprintf("dangling %.1fMB", 480*(0.4+sh.seed)))
			}
			out = append(out, "df Images|3.1GB (58%)", "df Containers|0B (0%)", "df Local Volumes|1.2GB (30%)", fmt.Sprintf("df Build Cache|%.2fGB", size("build", 2.2)))
		}
		return []string{strings.Join(out, "\n")}, 0, true
	}
	// 清理命令是几条用 && 连起来的。
	var out []string
	clean := map[string][2]string{
		"apt-get clean": {"apt", ""}, "dnf clean all": {"dnf", "41 files removed"},
		"journalctl --vacuum-size=200M": {"journal", "Vacuuming done, freed 1.6G of archived journals from /var/log/journal/6f0a."},
		"docker image prune -f":         {"images", "Total reclaimed space: 982.4MB"},
		"docker builder prune -a -f":    {"build", "Total:\t1.94GB"},
	}
	for _, c := range strings.Split(cmd, " && ") {
		v, ok := clean[strings.TrimPrefix(c, "sudo -n ")]
		if !ok && strings.HasPrefix(c, "find /tmp /var/tmp ") && strings.HasSuffix(c, " -delete") {
			v, ok = [2]string{"tmp", ""}, true
		}
		if !ok {
			return nil, 0, false
		}
		if sh.cleaned == nil {
			sh.cleaned = map[string]bool{}
		}
		sh.cleaned[v[0]] = true
		if v[1] != "" {
			out = append(out, v[1])
		}
	}
	return out, 0, true
}
