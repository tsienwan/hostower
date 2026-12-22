// Package diskuse 是主机页的“磁盘”：看一个目录里谁占了空间、最大的几个文件，以及几样有把握能清的东西。
//
// 查看都是固定写法的只读命令（L0，走只读查询）：du 只看一层、限时、不跨文件系统，用最低的优先级跑。
// 清理只有这里列出的几项（软件包缓存、systemd 日志、Docker 的悬空镜像和构建缓存、很久没动过的临时文件），
// 命令由面板拼出来，作为普通请求提交；没有“删任意文件”的入口。
package diskuse

import (
	"errors"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/tsienwan/hostower/internal/snippet"
)

// 只读查询最多 30 秒：留几秒给连接，先到时间就用已经算出来的部分。
const scanSeconds = "22"

const (
	maxDirs  = 300 // 一层里最多列出多少个目录（按大小）
	maxFiles = 30
)

// permsCommand 报告登录账号能不能以 root 运行命令：能的话 du 看得到所有目录。
const permsCommand = `printf 'user '; id -un; if [ "$(id -u)" = 0 ]; then echo root; elif sudo -n true 2>/dev/null; then echo sudo; fi; `

// asRoot 把一段命令写成两个完整的分支：账号能免密 sudo 就用 sudo 跑，否则（root 或普通账号）直接跑。
func asRoot(render func(sudo string) string) string {
	return `if [ "$(id -u)" != 0 ] && sudo -n true 2>/dev/null; then ` + render("sudo -n ") + `; else ` + render("") + `; fi`
}

// exitLine 把扫描命令的退出码当成最大的一行混进去排序，永远排在第一行：超时（124）说明没算完。
const exitLine = `; echo "9999999999999 exit=$?"; } | sort -rn | head -n `

// CleanPath 检查并整理一个要看的目录。
func CleanPath(p string) (string, error) {
	if !strings.HasPrefix(p, "/") || len(p) > 1024 || strings.IndexFunc(p, unicode.IsControl) >= 0 {
		return "", errors.New("目录要写绝对路径")
	}
	return path.Clean(p), nil
}

// UsageCommand 看一个目录里每个子目录占多少。
func UsageCommand(dir string) string {
	d := snippet.Quote(dir)
	return `echo '== usage'; ` + permsCommand + `if [ ! -d ` + d + ` ]; then echo missing; fi; ` +
		`awk '{ print "mount " $2 }' /proc/mounts; echo '== scan'; ` +
		asRoot(func(sudo string) string {
			// 先列出有哪些子目录：没算完的时候，没有大小的那些往往正是最大的，要能点进去看。
			return sudo + `find ` + d + ` -mindepth 1 -maxdepth 1 -type d 2>/dev/null | head -n 2000; echo '== sizes'; { ` +
				sudo + `nice -n 19 timeout ` + scanSeconds + ` du -x -k -d 1 ` + d + ` 2>/dev/null` + exitLine + strconv.Itoa(maxDirs+2)
		})
}

// FilesCommand 找出一个分区里最大的文件（50 MB 以上）。按实际占的块算，稀疏文件不会虚高。
func FilesCommand(dir string) string {
	d := snippet.Quote(dir)
	return `echo '== files'; ` + permsCommand + `if find / -maxdepth 0 -printf '' >/dev/null 2>&1; then ` +
		asRoot(func(sudo string) string {
			return `{ ` + sudo + `nice -n 19 timeout ` + scanSeconds + ` find ` + d + ` -xdev -type f -size +51200k -printf '%b %T@ %p\n' 2>/dev/null` + exitLine + strconv.Itoa(maxFiles+1)
		}) + `; else ` + // busybox 的 find 没有 -printf
		asRoot(func(sudo string) string {
			return `{ ` + sudo + `nice -n 19 timeout ` + scanSeconds + ` find ` + d + ` -xdev -type f -size +51200k 2>/dev/null | while IFS= read -r f; do ` + sudo + `stat -c '%b %Y %n' "$f"; done 2>/dev/null` + exitLine + strconv.Itoa(maxFiles+1)
		}) + `; fi`
}

// Perms 是登录账号的权限。
type Perms struct {
	User string `json:"user"`
	Root bool   `json:"root"`
	Sudo bool   `json:"sudo"`
}

func (p Perms) full() bool { return p.Root || p.Sudo }

func (p *Perms) line(l string) {
	switch k, v, _ := strings.Cut(l, " "); k {
	case "user":
		p.User = strings.TrimSpace(v)
	case "root":
		p.Root = true
	case "sudo":
		p.Sudo = true
	}
}

// Dir 是一层里的一个子目录。
type Dir struct {
	Name string `json:"name"`
	KB   int64  `json:"kb"`
	// Pending 表示时间到了还没算到它；Mount 表示它是另一个文件系统，没有算进来。
	Pending bool `json:"pending,omitempty"`
	Mount   bool `json:"mount,omitempty"`
}

// Usage 是一个目录的占用。
type Usage struct {
	Perms
	Path    string `json:"path"`
	Missing bool   `json:"missing,omitempty"`
	TotalKB int64  `json:"totalKB"` // 没算完时是已经算出来的部分
	FilesKB int64  `json:"filesKB"` // 直接放在这一层的文件
	Dirs    []Dir  `json:"dirs"`
	More    int    `json:"more,omitempty"` // 太小没列出来的目录有几个
	Partial bool   `json:"partial,omitempty"`
	// Denied 表示有些目录没有权限看，数字会偏小。
	Denied bool `json:"denied,omitempty"`
}

func scanExit(l string) (code int, ok bool) {
	v, ok := strings.CutPrefix(l, "9999999999999 exit=")
	if !ok {
		return 0, false
	}
	code, _ = strconv.Atoi(strings.TrimSpace(v))
	return code, true
}

// timedOut 报告退出码是不是“到时间了”：124 是 timeout 自己的，137、143 是被信号结束。
func timedOut(code int) bool { return code == 124 || code == 137 || code == 143 }

var octRe = regexp.MustCompile(`\\([0-7]{3})`)

// unescapeMount 还原 /proc/mounts 里的写法：空格写成 \040。
func unescapeMount(s string) string {
	return octRe.ReplaceAllStringFunc(s, func(m string) string {
		n, _ := strconv.ParseUint(m[1:], 8, 8)
		return string([]byte{byte(n)})
	})
}

// child 报告 p 是不是 dir 的直接子目录，返回它的名字。
func child(dir, p string) (string, bool) {
	name, ok := strings.CutPrefix(p, strings.TrimSuffix(dir, "/")+"/")
	return name, ok && name != "" && !strings.Contains(name, "/")
}

// ParseUsage 解析 UsageCommand 的输出。
func ParseUsage(dir, out string) Usage {
	u := Usage{Path: dir, Dirs: []Dir{}}
	sec, code, total := "", 0, int64(-1)
	size, mount := map[string]int64{}, map[string]bool{}
	var names []string
	for _, l := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		if v, ok := strings.CutPrefix(l, "== "); ok {
			sec = v
			continue
		}
		switch sec {
		case "usage":
			if v, ok := strings.CutPrefix(l, "mount "); ok {
				if n, ok := child(dir, unescapeMount(v)); ok {
					mount[n] = true
				}
				continue
			}
			u.Missing = u.Missing || l == "missing"
			u.line(l)
		case "scan":
			if n, ok := child(dir, l); ok {
				names = append(names, n)
			}
		case "sizes":
			if c, ok := scanExit(l); ok {
				code = c
				continue
			}
			f, p, ok := strings.Cut(l, "\t")
			kb, err := strconv.ParseInt(f, 10, 64)
			if !ok || err != nil || kb < 0 {
				continue
			}
			if p == dir {
				total = kb
			} else if n, ok := child(dir, p); ok {
				size[n] = kb
			}
		}
	}
	u.Partial = timedOut(code) || total < 0 && !u.Missing
	u.Denied = code == 1 && !u.full()
	seen := map[string]bool{}
	var sum int64
	for n, kb := range size {
		seen[n] = true
		sum += kb
		u.Dirs = append(u.Dirs, Dir{Name: n, KB: kb})
	}
	sort.Slice(u.Dirs, func(i, j int) bool {
		if u.Dirs[i].KB != u.Dirs[j].KB {
			return u.Dirs[i].KB > u.Dirs[j].KB
		}
		return u.Dirs[i].Name < u.Dirs[j].Name
	})
	if len(u.Dirs) > maxDirs {
		u.Dirs = u.Dirs[:maxDirs]
	}
	sort.Strings(names)
	var pending, others []Dir
	for _, n := range names {
		switch {
		case seen[n]:
		case mount[n]:
			others = append(others, Dir{Name: n, Mount: true})
		case u.Partial:
			pending = append(pending, Dir{Name: n, Pending: true})
		default:
			u.More++
		}
	}
	u.Dirs = append(append(append([]Dir{}, pending...), u.Dirs...), others...)
	if u.TotalKB = total; total < 0 {
		u.TotalKB = sum
	} else if u.More == 0 {
		u.FilesKB = max(0, total-sum)
	}
	return u
}

// File 是一个大文件。
type File struct {
	Path  string `json:"path"`
	Bytes int64  `json:"bytes"`
	MTime int64  `json:"mtime"`
}

// Files 是一个分区里最大的文件。
type Files struct {
	Files   []File `json:"files"`
	Partial bool   `json:"partial,omitempty"`
	Denied  bool   `json:"denied,omitempty"`
}

// ParseFiles 解析 FilesCommand 的输出。
func ParseFiles(out string) Files {
	r := Files{Files: []File{}}
	var p Perms
	for _, l := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		if c, ok := scanExit(l); ok {
			r.Partial = timedOut(c)
			continue
		}
		f := strings.SplitN(l, " ", 3)
		if len(f) < 3 || !strings.HasPrefix(f[2], "/") {
			p.line(l)
			continue
		}
		blocks, err := strconv.ParseInt(f[0], 10, 64)
		sec, _, _ := strings.Cut(f[1], ".")
		at, err2 := strconv.ParseInt(sec, 10, 64)
		if err != nil || err2 != nil || blocks <= 0 || len(r.Files) >= maxFiles {
			continue
		}
		r.Files = append(r.Files, File{Path: f[2], Bytes: blocks * 512, MTime: at})
	}
	r.Denied = !p.full()
	return r
}
