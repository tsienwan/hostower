package executor

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"
)

// 模拟主机上的应用备份：记住每个应用有哪些备份，好在开发模式里演示备份、定时备份、恢复和删除。

type simBackup struct {
	name, items, record string
	bytes               int
}

var (
	simBakTakeRe    = regexp.MustCompile(`^# hostower app-backup (\{[^\n]*\})\n`)
	simBakBeforeRe  = regexp.MustCompile(`^umask 077\ncd ~/\.hostower/apps/([a-z0-9-]+) \|\| exit 1\nf=~/\.hostower/app-backups/[a-z0-9-]+/(before-[0-9TZ]+)\n`)
	simBakItemsRe   = regexp.MustCompile(`"record":' '(\[[^']*\])'`)
	simBakStopRe    = regexp.MustCompile(`^gzip -t ~/\.hostower/app-backups/([a-z0-9-]+)/`)
	simBakUpRe      = regexp.MustCompile(`^cd ~/\.hostower/apps/([a-z0-9-]+) && docker compose -p [a-z0-9-]+ up -d$`)
	simBakWriteRe   = regexp.MustCompile(`^umask 077 && cd ~/\.hostower/apps/([a-z0-9-]+) && printf '%s\\n' '(\{[^']*\})' > app\.json && cat > compose\.yaml`)
	simBakUnpackRe  = regexp.MustCompile(`^docker run --rm -i --network none .* < ~/\.hostower/app-backups/[a-z0-9-]+/`)
	simBakRemoveRe  = regexp.MustCompile(`^rm -f ~/\.hostower/app-backups/([a-z0-9-]+)/([a-z0-9TZ-]+)\.tar\.gz `)
	simBakComposeRe = regexp.MustCompile(`^cat ~/\.hostower/app-backups/([a-z0-9-]+)/[a-zA-Z0-9-]+\.compose\.yaml$`)
)

// composeText 是模拟主机上一个应用的 compose.yaml。
func (a *simApp) composeText() []string {
	lines := []string{"services:"}
	for i, svc := range a.services {
		lines = append(lines, "  "+svc+":", "    image: "+a.images[i], "    volumes:", "      - data:/data")
	}
	return append(lines, "volumes:", "  data: {}")
}

// backupSections 是应用备份的检查命令里多出来的几段。
func (a *simApp) backupSections(sh *simHost, inst string) []string {
	dir := "/home/deploy/.hostower/app-backups/" + inst + "/"
	lines := []string{"== files"}
	for _, b := range a.backups {
		lines = append(lines, dir+b.name+".tar.gz|"+itoa(b.bytes))
	}
	lines = append(lines, "== records")
	for _, b := range a.backups {
		lines = append(lines, dir+b.name+`.json:{"items":`+b.items+`,"record":`+b.record, dir+b.name+".json:}")
	}
	free := int(float64(sh.diskKB) * (1 - sh.diskUse))
	if lines = append(lines, "== volumes"); !a.noData {
		lines = append(lines, inst+"_data")
	}
	return append(lines, "== free", "/dev/vda1 "+itoa(int(sh.diskKB))+" "+itoa(int(sh.diskKB)-free)+" "+itoa(free)+" 40% /", "== end")
}

// backupBrief 是一次看完所有应用的备份那几段（接在“已安装”列表后面）。
func (sh *simHost) backupBrief(names []string) []string {
	volumes, entries, files := []string{"== volumes"}, []string{"== entries"}, []string{"== files"}
	for _, n := range names {
		a := sh.apps[n]
		if len(a.services) > 0 && !a.noData {
			volumes = append(volumes, n+"/"+n+"_data")
		}
		entries = append(entries, "/home/deploy/.hostower/apps/"+n+"/app.json")
		for _, b := range a.backups {
			files = append(files, "/home/deploy/.hostower/app-backups/"+n+"/"+b.name+".tar.gz")
		}
	}
	return append(append(append(append(volumes, entries...), files...), sh.copyLines()...), "== end")
}

func (a *simApp) addBackup(sh *simHost, name, items string) {
	a.backups = append(a.backups, simBackup{name: name, items: items, record: a.record, bytes: 180<<20 + int(sh.seed*float64(200<<20)) + len(a.backups)*3<<20})
}

func (sh *simHost) backupCommand(cmd string) (lines []string, code int, ok bool) {
	apps := sh.appMap()
	missing := func(inst string) ([]string, int, bool) {
		return []string{"bash: cd: ~/.hostower/apps/" + inst + ": No such file or directory"}, 1, true
	}
	if m := simBakTakeRe.FindStringSubmatch(cmd); m != nil {
		var spec struct {
			Instance string
			Items    json.RawMessage
			Keep     int
			KeepAll  bool
		}
		json.Unmarshal([]byte(m[1]), &spec)
		a := apps[spec.Instance]
		if a == nil {
			return missing(spec.Instance)
		}
		// 模拟的备份一眨眼就做完：同一秒里做了几份时往后错一秒，免得重名。
		at := time.Now().UTC()
		name := at.Format("20060102T150405Z")
		for slices.ContainsFunc(a.backups, func(b simBackup) bool { return b.name == name }) {
			at = at.Add(time.Second)
			name = at.Format("20060102T150405Z")
		}
		a.addBackup(sh, name, string(spec.Items))
		var kept []simBackup
		n := 0
		for _, b := range slices.Backward(a.backups) {
			if !spec.KeepAll && !strings.HasPrefix(b.name, "before-") {
				if n++; n > spec.Keep {
					continue
				}
			}
			kept = append(kept, b)
		}
		slices.Reverse(kept)
		a.backups = kept
		return []string{"hostower: 已备份 " + name + "，184.2M"}, 0, true
	}
	if m := simBakBeforeRe.FindStringSubmatch(cmd); m != nil {
		a := apps[m[1]]
		if a == nil {
			return missing(m[1])
		}
		items := "[]"
		if im := simBakItemsRe.FindStringSubmatch(cmd); im != nil {
			items = im[1]
		}
		a.addBackup(sh, m[2], items)
		return []string{"hostower: 现在的数据另存为 " + m[2] + "，184.2M"}, 0, true
	}
	if m := simBakStopRe.FindStringSubmatch(cmd); m != nil {
		a := apps[m[1]]
		if a == nil {
			return missing(m[1])
		}
		a.stopped = true
		for _, svc := range a.services {
			lines = append(lines, " ✔ Container "+m[1]+"-"+svc+"-1  Stopped              0.4s")
		}
		return lines, 0, true
	}
	if m := simBakUpRe.FindStringSubmatch(cmd); m != nil {
		a := apps[m[1]]
		if a == nil {
			return missing(m[1])
		}
		a.stopped = false
		return []string{" ✔ Container " + m[1] + "  Started"}, 0, true
	}
	if m := simBakWriteRe.FindStringSubmatch(cmd); m != nil {
		a := apps[m[1]]
		if a == nil {
			return missing(m[1])
		}
		a.record = m[2]
		return nil, 0, true
	}
	if m := simBakComposeRe.FindStringSubmatch(cmd); m != nil {
		a := apps[m[1]]
		if a == nil {
			return []string{"cat: No such file or directory"}, 1, true
		}
		return a.composeText(), 0, true
	}
	if m := simBakRemoveRe.FindStringSubmatch(cmd); m != nil {
		if a := apps[m[1]]; a != nil {
			a.backups = slices.DeleteFunc(a.backups, func(b simBackup) bool { return strings.Contains(cmd, "/"+b.name+".tar.gz") })
		}
		return nil, 0, true
	}
	if simBakUnpackRe.MatchString(cmd) {
		return nil, 0, true
	}
	return nil, 0, false
}
