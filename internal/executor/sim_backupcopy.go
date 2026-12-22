package executor

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/tsienwan/hostower/internal/inventory"
)

// 模拟主机上“把备份复制到另一台主机”：认得检查、复制、取回和删除的命令，好在开发模式里把整个流程演示一遍。
// 一次性密钥那几步和迁移一样，在 sim_migrate.go 里。

// simCopy 是从别的主机复制来的一份备份。
type simCopy struct {
	from, inst string
	simBackup
}

const simBakDir = `~/\.hostower/app-backups(?:-from/([A-Za-z0-9._-]+))?/([a-z0-9-]+)`

var (
	simCopySrcRe = regexp.MustCompile(`^echo '== files'; stat -c '%s' ` + simBakDir + `/([A-Za-z0-9-]+)\.tar\.gz `)
	simCopyPutRe = regexp.MustCompile(`^umask 077\nmkdir -p ` + simBakDir + ` \|\| exit 1\nf=\S+/([A-Za-z0-9-]+)\n\[ ! -e `)
	simCopyDelRe = regexp.MustCompile(`^rm -f ~/\.hostower/app-backups-from/([A-Za-z0-9._-]+)/([a-z0-9-]+)/([A-Za-z0-9-]+)\.tar\.gz `)
	simMountRe   = regexp.MustCompile(`echo '?has (\S+?)'?; fi`)
	simCopyRefRe = regexp.MustCompile(`^` + simBakDir + `/([A-Za-z0-9-]+)\.tar\.gz$`)
)

// findBackup 找这台主机上的一份备份；from 非空表示从那台主机复制来的。
func (sh *simHost) findBackup(from, inst, name string) *simBackup {
	if from == "" {
		if a := sh.appMap()[inst]; a != nil {
			for i := range a.backups {
				if a.backups[i].name == name {
					return &a.backups[i]
				}
			}
		}
		return nil
	}
	for i := range sh.copies {
		if c := &sh.copies[i]; c.from == from && c.inst == inst && c.name == name {
			return &c.simBackup
		}
	}
	return nil
}

func (sh *simHost) hasCopy(path string) bool {
	m := simCopyRefRe.FindStringSubmatch(path)
	return m != nil && sh.findBackup(m[1], m[2], m[3]) != nil
}

// copyLines 是“已安装”列表后面从别的主机复制来的那两段。
func (sh *simHost) copyLines() []string {
	files, info := []string{"== copies"}, []string{"== copyinfo"}
	for _, c := range sh.copies {
		p := "/home/deploy/.hostower/app-backups-from/" + c.from + "/" + c.inst + "/" + c.name
		files = append(files, p+".tar.gz|"+itoa(c.bytes))
		for _, kv := range regexp.MustCompile(`"(app|version)":"[^"]*"`).FindAllString(c.record, 2) {
			info = append(info, p+".json:"+kv)
		}
	}
	return append(files, info...)
}

func (s *Sim) copyCommand(h inventory.Host, sh *simHost, cmd string) (lines []string, code int, ok bool) {
	if m := simCopySrcRe.FindStringSubmatch(cmd); m != nil {
		b := sh.findBackup(m[1], m[2], m[3])
		if b == nil {
			return []string{"== files", "== record", "== end"}, 0, true
		}
		return []string{"== files", itoa(b.bytes), "214", "602", "== record", `{"items":` + b.items + `,"record":` + b.record, "}",
			"== user", "deploy", "== hostkey", simHostKey(h.Addr) + " root@" + h.Name, "== ip", "ip=" + h.Addr, "== end"}, 0, true
	}
	if m := simCopyPutRe.FindStringSubmatch(cmd); m != nil {
		if sh.findBackup(m[1], m[2], m[3]) != nil {
			return []string{"hostower: 这台主机上已经有这份备份了"}, 4, true
		}
		var src *simBackup
		for _, o := range s.hosts {
			if b := o.findBackup("", m[2], m[3]); b != nil && o != sh {
				src = b
			}
			for i := range o.copies {
				if c := &o.copies[i]; c.inst == m[2] && c.name == m[3] {
					src = &c.simBackup
				}
			}
		}
		if src == nil {
			return []string{"hostower: 复制过来的和源主机上的对不上，已经删掉"}, 1, true
		}
		if m[1] != "" {
			sh.copies = append(sh.copies, simCopy{from: m[1], inst: m[2], simBackup: *src})
		} else if a := sh.appMap()[m[2]]; a != nil {
			a.backups = append(a.backups, *src)
			slices.SortFunc(a.backups, func(x, y simBackup) int { return strings.Compare(x.name, y.name) })
		}
		return []string{"hostower: 已复制，大小和 SHA-256 一致：" + strings.TrimPrefix(simImageID("backup "+m[3]+strconv.Itoa(src.bytes)), "sha256:")}, 0, true
	}
	if m := simCopyDelRe.FindStringSubmatch(cmd); m != nil {
		sh.copies = slices.DeleteFunc(sh.copies, func(c simCopy) bool { return c.from == m[1] && c.inst == m[2] && c.name == m[3] })
		return nil, 0, true
	}
	return nil, 0, false
}
