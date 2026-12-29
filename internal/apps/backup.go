package apps

import (
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/tsienwan/hostower/internal/snippet"
)

// 应用数据的备份和恢复：把一个容器应用的数据卷和应用目录里的文件打成一个压缩包，留在它所在的主机上。
//
// 和迁移一样，这里不碰主机，只渲染命令：
//   - 备份是一条固定的命令，可以马上提交，也可以存成一个普通的定时任务（所有者保存时验证身份，就是预先批准）；
//   - 恢复是一个分步请求：停应用 → 把现在的数据另存一份 → 换回备份 → 启动，哪一步失败就换回原来的数据。
//
// 压缩包在主机的 ~/.hostower/app-backups/<实例>/ 下，每份备份三个文件：
//   <名字>.tar.gz        数据：vol/<数据卷>/… 和 dir/<应用目录里的条目>/…
//   <名字>.json          这份备份包含哪些数据，以及当时的 app.json（版本、参数）
//   <名字>.compose.yaml  当时的 compose 文件：恢复时可以连版本一起换回去
// .env 里的密钥不进备份：恢复时用的是主机上现在的那一份。

// 备份和恢复各步的超时。
const (
	BackupTimeout      = 6 * time.Hour
	backupStartTimeout = 15 * time.Minute
)

// 可以选的保留份数。
const (
	BackupKeepMin = 1
	BackupKeepMax = 60
	// keepBefore 是“恢复之前自动另存的”保留几份。
	keepBefore = 2
)

// backupHead 是备份命令第一行的开头：后面跟着 JSON，写明这条命令备份的是什么。面板据此认出定时任务是哪个应用的备份。
const backupHead = "# hostower app-backup "

const backupStamp = "20060102T150405Z"

var backupNameRe = regexp.MustCompile(`^(before-)?([0-9]{8}T[0-9]{6}Z)$`)

// BackupSpec 是一次备份的内容；渲染成命令后就定死了。
type BackupSpec struct {
	Instance string `json:"instance"`
	// Items 是要备份的数据（volume:名字 / path:名字）。
	Items []string `json:"items"`
	// Volumes 是设置备份时这个应用的全部数据卷：执行时对不上（应用更新后多了一个）就报错，不会悄悄漏掉。
	Volumes []string `json:"volumes"`
	Keep    int      `json:"keep"`
	// KeepAll 表示只新增、不删旧的（这时 Keep 是 0）：更新之前的那次备份用它。
	KeepAll bool `json:"keepAll,omitempty"`
	// Pause 表示打包时把容器暂停：数据是同一时刻的，打完马上继续。
	Pause bool `json:"pause"`
}

// AppBackup 是主机上的一份备份。
type AppBackup struct {
	Name  string    `json:"name"`
	Path  string    `json:"path"` // 压缩包在主机上的绝对路径
	At    time.Time `json:"at"`
	Bytes int64     `json:"bytes"`
	// Before 表示它是恢复之前自动另存的那一份。
	Before  bool     `json:"before,omitempty"`
	Items   []string `json:"items"`
	Version string   `json:"version,omitempty"`
	Record  *Record  `json:"-"`
}

// BackupState 是主机上这个应用的数据和备份情况。
type BackupState struct {
	Data    *MigrateSource // 应用有哪些数据
	Backups []AppBackup
	Volumes []string // 这个应用现有的数据卷
	FreeKB  int64
}

func backupDir(inst string) string { return "~/.hostower/app-backups/" + inst }

// splitItems 校验并拆开“volume:名字 / path:名字”。
func splitItems(items []string) (volumes, paths []string, err error) {
	seen := map[string]bool{}
	for _, it := range items {
		if seen[it] {
			continue
		}
		seen[it] = true
		kind, name, _ := strings.Cut(it, ":")
		switch {
		case kind == "volume" && volumeNameRe.MatchString(name):
			volumes = append(volumes, name)
		case kind == "path" && migratePathRe.MatchString(name) && !migrateSkip[name]:
			paths = append(paths, name)
		default:
			return nil, nil, errors.New("要备份的数据不合法：" + it)
		}
	}
	sort.Strings(volumes)
	sort.Strings(paths)
	if len(volumes)+len(paths) == 0 {
		return nil, nil, errors.New("没有选中要备份的数据")
	}
	return volumes, paths, nil
}

func joinItems(volumes, paths []string) []string {
	out := []string{}
	for _, v := range volumes {
		out = append(out, "volume:"+v)
	}
	for _, p := range paths {
		out = append(out, "path:"+p)
	}
	return out
}

// dataMounts 拼出借来打包、解包的临时容器的挂载参数：数据卷挂在 /m/vol/<名字>，应用目录里的条目挂在 /m/dir/<名字>。
func dataMounts(inst string, volumes, paths []string, mode string) string {
	var b strings.Builder
	for _, v := range volumes {
		b.WriteString(" -v " + v + ":/m/vol/" + v + mode)
	}
	for _, p := range paths {
		b.WriteString(` -v "$HOME/.hostower/apps/` + inst + "/" + p + ":/m/dir/" + p + mode + `"`)
	}
	return b.String()
}

// pack 是把数据打成一份备份的几行命令：f 是备份的路径（不带扩展名），打完核对过才改成正式的名字。
// 套接字文件没有内容可备份，跳过。
// 没打完时不删文件：把半份清空，挪成固定的 .part（下次再失败就盖掉它）。这样“只新增”的备份里真的没有任何删除。
func pack(inst string, volumes, paths []string, pause bool) string {
	mounts := dataMounts(inst, volumes, paths, ":ro")
	items, _ := json.Marshal(joinItems(volumes, paths))
	run := "run=\n"
	if pause {
		run = `run="$(docker ps -q --filter label=` + composeProject + "=" + inst + ` --filter status=running)"` + "\n"
	}
	return `need="$(docker run --rm --network none` + mounts + " " + purgeHelperImage + ` du -sk /m | cut -f 1)"` + "\n" +
		`free="$(df -Pk ` + backupDir(inst) + ` | awk 'NR == 2 { print $4 }')"` + "\n" +
		`[ "${free:-0}" -gt "$((${need:-0} + 102400))" ] || { echo "hostower: 磁盘空间不够：数据有 $need KB，只剩 $free KB"; exit 5; }` + "\n" +
		run +
		`trap '[ -z "$run" ] || docker unpause $run >/dev/null 2>&1; [ ! -f "$f".part ] || { : > "$f".part; mv -f "$f".part ` + backupDir(inst) + `/.part; }' EXIT` + "\n" +
		`trap 'exit 1' HUP INT TERM` + "\n" +
		`[ -z "$run" ] || docker pause $run >/dev/null || exit 1` + "\n" +
		"docker run --rm --network none" + mounts + " " + purgeHelperImage + ` sh -c 'cd /m && find . -type s > /tmp/skip && exec tar -X /tmp/skip -czf - .' > "$f".part; c=$?` + "\n" +
		`[ -z "$run" ] || docker unpause $run >/dev/null; run=` + "\n" +
		`[ "$c" = 0 ] && gzip -t "$f".part && { printf '{"items":%s,"record":' ` + snippet.Quote(string(items)) + `; cat app.json; echo '}'; } > "$f".json && cp compose.yaml "$f".compose.yaml && mv "$f".part "$f".tar.gz || ` +
		`{ echo 'hostower: 备份没有成功'; exit 1; }` + "\n"
}

// prune 只留最近 keep 份名字符合 re 的备份。
func prune(inst, re string, keep int) string {
	return "ls -1 " + backupDir(inst) + " | grep -E '^" + re + `\.tar\.gz$' | sort -r | tail -n +` + strconv.Itoa(keep+1) +
		` | while IFS= read -r x; do n=` + backupDir(inst) + `/"${x%.tar.gz}"; rm -f "$n".tar.gz "$n".json "$n".compose.yaml; done` + "\n"
}

// Command 渲染备份命令。
func (b BackupSpec) Command() (string, error) {
	if !InstanceRe.MatchString(b.Instance) {
		return "", errors.New("实例名不合法")
	}
	if b.KeepAll && b.Keep != 0 || !b.KeepAll && (b.Keep < BackupKeepMin || b.Keep > BackupKeepMax) {
		return "", errors.New("保留的份数要在 1 到 60 之间")
	}
	volumes, paths, err := splitItems(b.Items)
	if err != nil {
		return "", err
	}
	all := append([]string{}, b.Volumes...)
	sort.Strings(all)
	want := ""
	for _, v := range all {
		if !volumeNameRe.MatchString(v) {
			return "", errors.New("数据卷的名字不合法")
		}
		want += v + " "
	}
	b.Items, b.Volumes = joinItems(volumes, paths), all
	head, err := json.Marshal(b)
	if err != nil {
		return "", err
	}
	dir, drop := backupDir(b.Instance), ""
	if !b.KeepAll {
		drop = prune(b.Instance, "[0-9]{8}T[0-9]{6}Z", b.Keep)
	}
	return backupHead + string(head) + "\n" +
		"umask 077\n" +
		"cd " + instanceDir(b.Instance) + " && mkdir -p " + dir + " || exit 1\n" +
		`have="$(docker volume ls -q --filter label=` + composeProject + "=" + b.Instance + ` | LC_ALL=C sort | tr '\n' ' ')"` + "\n" +
		`[ "$have" = '` + want + `' ] || { echo "hostower: 这个应用的数据卷和设置备份时不一样了（现在是：$have），到应用页重新设置一次备份"; exit 4; }` + "\n" +
		`t="$(date -u +%Y%m%dT%H%M%SZ)"; f=` + dir + `/"$t"` + "\n" +
		pack(b.Instance, volumes, paths, b.Pause) +
		drop +
		`echo "hostower: 已备份 $t，$(du -h "$f".tar.gz | cut -f 1)"`, nil
}

// ParseBackupCommand 认出一条命令是不是应用备份，是的话返回它的内容。只认和 Command 渲染出来一字不差的。
func ParseBackupCommand(cmd string) (BackupSpec, bool) {
	line, _, _ := strings.Cut(cmd, "\n")
	raw, ok := strings.CutPrefix(line, backupHead)
	if !ok {
		return BackupSpec{}, false
	}
	var b BackupSpec
	if json.Unmarshal([]byte(raw), &b) != nil {
		return BackupSpec{}, false
	}
	want, err := b.Command()
	return b, err == nil && want == strings.TrimSpace(cmd)
}

// BackupCheckCommand 是查看应用有哪些数据、主机上有哪些备份的只读命令。containers 是这个实例的容器名。
func BackupCheckCommand(inst string, containers []string) (string, error) {
	if !InstanceRe.MatchString(inst) {
		return "", errors.New("实例名不合法")
	}
	for _, c := range containers {
		if !containerNameRe.MatchString(c) {
			return "", errors.New("容器名不合法")
		}
	}
	dir := backupDir(inst)
	return appDataCommand(inst, containers) + "echo '== files'; stat -c '%n|%s' " + dir + "/*.tar.gz 2>/dev/null; " +
		"echo '== records'; grep -H '' " + dir + "/*.json 2>/dev/null; " +
		"echo '== volumes'; docker volume ls -q --filter label=" + composeProject + "=" + inst + "; " +
		`echo '== free'; df -Pk "$HOME" | tail -n 1; echo '== end'`, nil
}

// ParseBackupCheck 解析 BackupCheckCommand 的输出，备份新的在前。
func ParseBackupCheck(inst, out string) (*BackupState, error) {
	secs := sections(out)
	if _, ok := secs["end"]; !ok {
		return nil, errors.New("主机上的检查没有跑完")
	}
	data, err := parseAppData(inst, secs)
	if err != nil {
		return nil, err
	}
	st := &BackupState{Data: data, Backups: []AppBackup{}}
	records := map[string]string{}
	for _, line := range secs["records"] {
		path, body, ok := strings.Cut(line, ".json:")
		if ok {
			name := path[strings.LastIndex(path, "/")+1:]
			records[name] += body + "\n"
		}
	}
	for _, line := range secs["files"] {
		path, size, ok := strings.Cut(line, "|")
		if !ok {
			continue
		}
		name := strings.TrimSuffix(path[strings.LastIndex(path, "/")+1:], ".tar.gz")
		m := backupNameRe.FindStringSubmatch(name)
		if m == nil {
			continue
		}
		b := AppBackup{Name: name, Path: path, Before: m[1] != "", Items: []string{}}
		b.At, _ = time.Parse(backupStamp, m[2])
		b.Bytes, _ = strconv.ParseInt(size, 10, 64)
		var meta struct {
			Items  []string `json:"items"`
			Record Record   `json:"record"`
		}
		if json.Unmarshal([]byte(records[name]), &meta) == nil && meta.Items != nil {
			b.Items, b.Version, b.Record = meta.Items, meta.Record.Version, &meta.Record
		}
		st.Backups = append(st.Backups, b)
	}
	sort.Slice(st.Backups, func(i, j int) bool { return st.Backups[i].At.After(st.Backups[j].At) })
	for _, v := range secs["volumes"] {
		if v = strings.TrimSpace(v); volumeNameRe.MatchString(v) {
			st.Volumes = append(st.Volumes, v)
			// 容器没在（比如刚被删掉）时挂载清单里看不到数据卷，按归属补上。
			known := false
			for _, it := range data.Items {
				known = known || it.Kind == "volume" && it.Name == v
			}
			if !known {
				data.Items = append(data.Items, MigrateItem{Kind: "volume", Name: v})
			}
		}
	}
	if f := strings.Fields(first(secs["free"])); len(f) >= 4 {
		st.FreeKB, _ = strconv.ParseInt(f[3], 10, 64)
	}
	return st, nil
}

// BackupsCommand 是一次看完这台主机上所有应用的数据、备份，以及从别的主机复制来的备份的只读命令：“已安装”列表接在 ListCommand 后面一起跑，后台检查单独跑。
const BackupsCommand = `echo '== volumes'; docker volume ls --filter label=` + composeProject + ` --format '{{.Label "` + composeProject + `"}}/{{.Name}}' 2>/dev/null; ` +
	`echo '== entries'; ls -1d ~/.hostower/apps/*/* 2>/dev/null; echo '== files'; ls -1d ~/.hostower/app-backups/*/*.tar.gz 2>/dev/null; ` + copiesCommand + `echo '== end'`

// BackupBrief 是一个应用的备份概况。
type BackupBrief struct {
	Data   bool      // 有数据卷，或者应用目录里有面板自己的文件之外的东西
	Newest time.Time // 最近一份备份的时间，恢复前自动另存的不算；没有备份时是零值
	Files  int       // 备份的份数，连恢复前自动另存的
}

// ParseBackups 解析 BackupsCommand 的输出：实例 → 概况，和从别的主机复制来的备份。命令没跑完时 ok 为 false。
func ParseBackups(out string) (briefs map[string]BackupBrief, copies []BackupCopy, ok bool) {
	secs := sections(out)
	if _, ok := secs["end"]; !ok {
		return nil, nil, false
	}
	briefs = map[string]BackupBrief{}
	for _, line := range secs["volumes"] {
		if inst, name, _ := strings.Cut(line, "/"); volumeNameRe.MatchString(name) {
			b := briefs[inst]
			b.Data = true
			briefs[inst] = b
		}
	}
	// 后两段每行是 …/<实例>/<名字>。
	each := func(sec string, f func(b *BackupBrief, name string)) {
		for _, line := range secs[sec] {
			p := strings.Split(line, "/")
			if len(p) < 3 {
				continue
			}
			b := briefs[p[len(p)-2]]
			f(&b, p[len(p)-1])
			briefs[p[len(p)-2]] = b
		}
	}
	each("entries", func(b *BackupBrief, name string) {
		b.Data = b.Data || migratePathRe.MatchString(name) && !migrateSkip[name] && !strings.HasSuffix(name, ".removed")
	})
	each("files", func(b *BackupBrief, name string) {
		m := backupNameRe.FindStringSubmatch(strings.TrimSuffix(name, ".tar.gz"))
		if m == nil {
			return
		}
		if b.Files++; m[1] != "" {
			return
		}
		if at, err := time.Parse(backupStamp, m[2]); err == nil && at.After(b.Newest) {
			b.Newest = at
		}
	})
	return briefs, parseCopies(secs), true
}

// BackupComposeCommand 是读出一份备份里的 compose 文件的只读命令。
func BackupComposeCommand(inst, name string) (string, error) {
	if !InstanceRe.MatchString(inst) || !backupNameRe.MatchString(name) {
		return "", errors.New("备份的名字不合法")
	}
	return "cat " + backupDir(inst) + "/" + name + ".compose.yaml", nil
}

// BackupDeleteCommand 删除一份或几份备份，每一份都写出名字。
func BackupDeleteCommand(inst string, names ...string) (string, error) {
	if !InstanceRe.MatchString(inst) || len(names) == 0 {
		return "", errors.New("备份的名字不合法")
	}
	cmd := "rm -f"
	for _, name := range names {
		if !backupNameRe.MatchString(name) {
			return "", errors.New("备份的名字不合法")
		}
		p := backupDir(inst) + "/" + name
		cmd += " " + p + ".tar.gz " + p + ".json " + p + ".compose.yaml"
	}
	return cmd, nil
}

// Extra 返回只留最近 keep 份时多出来的那些备份的名字。恢复前自动另存的不算，它另有份数（见 keepBefore）。
func (st *BackupState) Extra(keep int) []string {
	var names []string
	n := 0
	for _, b := range st.Backups { // 新的在前
		if b.Before {
			continue
		}
		if n++; n > keep {
			names = append(names, b.Name)
		}
	}
	return names
}

// BackupsDropCommand 删掉一个应用在这台主机上的全部备份，包括恢复之前自动另存的；接在卸载命令后面，卸载成功了才删。
// 目录是面板建的，里面只有备份。复制到别的主机上的不动。
func BackupsDropCommand(inst string) (string, error) {
	if !InstanceRe.MatchString(inst) {
		return "", errors.New("实例名不合法")
	}
	return "rm -rf " + backupDir(inst), nil
}

// AppRestore 是一次恢复的内容。
type AppRestore struct {
	Rec    Record // 现在的记录
	Backup AppBackup
	// Compose、OldCompose 都不为空时连版本和设置一起换回去：OldCompose 是备份里的，Compose 是现在的（失败时写回）。
	Compose    string
	OldCompose string
	At         time.Time // 给“现在的数据”另存一份时用的时间
}

// Steps 把恢复渲染成按顺序执行的步骤（都在同一台主机上）。
func (r *AppRestore) Steps() ([]MigrateStep, error) {
	// 不把备份中已撤销或属于另一组实例的授权带回来。
	var prior *HermesBinding
	if r.Backup.Record != nil {
		prior = r.Backup.Record.Binding
	}
	if current := r.Rec.Binding; current != nil || prior != nil {
		if r.OldCompose != "" || current == nil || prior == nil || *current != *prior ||
			r.Rec.App != r.Backup.Record.App || r.Rec.Instance != r.Backup.Record.Instance {
			return nil, errBindingRestore
		}
	}
	if r.Rec.App == SearchAdapter {
		return nil, errors.New("独立搜索适配器不保存业务数据，请重新安装并授权")
	}
	inst := r.Rec.Instance
	if err := checkProwlarrRestore(r.Rec, r.Backup.Record, r.OldCompose); err != nil {
		return nil, err
	}
	peersGuard, err := prowlarrGuard(r.Rec)
	if err != nil {
		return nil, err
	}
	if r.Rec.Type != TypeCompose || !InstanceRe.MatchString(inst) {
		return nil, errors.New("只有容器应用能恢复")
	}
	if !backupNameRe.MatchString(r.Backup.Name) {
		return nil, errors.New("备份的名字不合法")
	}
	volumes, paths, err := splitItems(r.Backup.Items)
	if err != nil {
		return nil, err
	}
	dir, bdir := instanceDir(inst), backupDir(inst)
	compose := "docker compose -p " + inst
	before := "before-" + r.At.UTC().Format(backupStamp)

	unpack := func(name string) string {
		mounts, clean, members := "", "", ""
		for _, v := range volumes {
			mounts += " -v " + v + ":/m/vol/" + v
			members += " ./vol/" + v
		}
		if len(volumes) > 0 {
			clean = "find /m/vol -mindepth 2 -delete && "
		}
		if len(paths) > 0 {
			mounts += ` -v "$HOME/.hostower/apps/` + inst + `:/m/dir"`
			clean += "cd /m/dir && rm -rf"
			for _, p := range paths {
				clean += " " + p
				members += " ./dir/" + p
			}
			clean += " && "
		}
		return "docker run --rm -i --network none" + mounts + " " + purgeHelperImage + " sh -c '" + clean + "exec tar -C /m -xzf -" + members + "' < " + bdir + "/" + name + ".tar.gz"
	}

	steps := []MigrateStep{
		{Title: "停止应用", Command: "gzip -t " + bdir + "/" + r.Backup.Name + ".tar.gz && cd " + dir + " && " + compose + " stop", Undo: "cd " + dir + " && " + compose + " up -d" + memoryRejoin(r.Rec), Timeout: backupStartTimeout},
		{Title: "把现在的数据另存一份", Timeout: BackupTimeout, Command: "umask 077\ncd " + dir + " || exit 1\nf=" + bdir + "/" + before + "\n" + pack(inst, volumes, paths, false) +
			prune(inst, "before-[0-9]{8}T[0-9]{6}Z", keepBefore) + `echo "hostower: 现在的数据另存为 ` + before + `，$(du -h "$f".tar.gz | cut -f 1)"`},
	}
	if r.OldCompose != "" {
		if r.Backup.Record == nil || r.Backup.Record.Instance != inst || r.Backup.Record.App != r.Rec.App {
			return nil, errors.New("这份备份里没有当时的版本信息，只能恢复数据")
		}
		write := func(rec Record, text string) (string, error) {
			text = strings.TrimRight(text, "\n") + "\n"
			for _, line := range strings.Split(text, "\n") {
				if strings.TrimSpace(line) == heredocTag {
					return "", errors.New("compose 文件里有一行和面板用的分隔标记相同")
				}
			}
			if rec.App == "prowlarr" || bindingApp(rec.App) {
				// 避免磁盘满等写入失败把 app.json 截空，让回滚仍有完整的版本可比对。
				return "umask 077 && " + writeCreatorPolicy(rec) + "printf '%s\\n' " + snippet.Quote(recordJSON(rec)) + " > app.json.pending && cat > compose.yaml.pending <<'" + heredocTag + "' && mv -f app.json.pending app.json && mv -f compose.yaml.pending compose.yaml\n" + text + heredocTag, nil
			}
			return "umask 077 && cd " + dir + " && printf '%s\\n' " + snippet.Quote(recordJSON(rec)) + " > app.json && cat > compose.yaml <<'" + heredocTag + "'\n" + text + heredocTag, nil
		}
		to, err := write(*r.Backup.Record, r.OldCompose)
		if err != nil {
			return nil, err
		}
		back, err := write(r.Rec, r.Compose)
		if err != nil {
			return nil, err
		}
		steps = append(steps, MigrateStep{Title: "换回当时的版本和设置", Command: to, Undo: back})
	}
	up, stop := compose+" up -d --wait --remove-orphans", compose+" stop"
	if r.Rec.App == "aleph" {
		// 不清理同一项目的其他容器。关闭浏览器时，趁原清单仍在，只移除它的服务和网络。
		up = alephKeyGuard + compose + " up -d --wait --wait-timeout 90"
		prepare := alephKeyGuard
		if contains(volumes, inst+"_creator-profiles") {
			prepare += ensureCreatorProfile(inst)
		}
		steps[0].Command = prepare + steps[0].Command
		steps[0].Undo = alephKeyGuard + steps[0].Undo + alephRejoin(r.Rec)
		if r.OldCompose != "" {
			if hasCreatorBrowser(r.Rec) && !hasCreatorBrowser(*r.Backup.Record) {
				steps[2].Command = removeCreatorBrowser(inst, "compose.yaml") + steps[2].Command
			} else if !hasCreatorBrowser(r.Rec) && hasCreatorBrowser(*r.Backup.Record) {
				// 启动步骤即使失败也会执行回滚，此时尚未切回旧清单。
				stop += " && " + removeCreatorBrowser(inst, "compose.yaml") + "true"
			}
		}
	}
	steps = append(steps,
		MigrateStep{Title: "换回备份里的数据", Command: unpack(r.Backup.Name), Undo: unpack(before), Timeout: BackupTimeout},
		// 起不来时先停下，再把数据换回去。
		MigrateStep{Title: "启动应用", Command: "cd " + dir + " && " + up + memoryRejoin(r.Rec) + alephRejoin(r.Rec), Undo: "cd " + dir + " && " + stop, Timeout: backupStartTimeout})
	if r.Rec.App == "prowlarr" || bindingApp(r.Rec.App) {
		// 执行失败的当前步骤也会回滚。每次都核对预期版本，不能用旧审批覆盖之后的解绑。
		current := r.Rec
		guard := func(rec Record, cmd string, alternatives ...Record) string {
			if cmd == "" {
				return ""
			}
			if bindingApp(rec.App) {
				return "cd " + dir + " && " + bindingLock + revisionUnchanged("Aleph / Hermes", rec, alternatives...) + cmd
			}
			return "cd " + dir + " && " + searchLock + searchUnchanged(rec, alternatives...) + "{ " + peersGuard + "true; } && " + cmd
		}
		canonical := r.Rec
		canonical.searchRevision = ""
		for i := range steps {
			steps[i].Command = guard(current, steps[i].Command)
			// 回滚前可能未写入，回滚后可能是相同配置的规范 JSON，不能因旧字段顺序拒绝重启。
			if i == 2 && r.OldCompose != "" {
				current = *r.Backup.Record
				current.searchRevision = ""
				steps[i].Undo = guard(current, steps[i].Undo, r.Rec, canonical)
			} else if i == 0 && r.OldCompose != "" {
				steps[i].Undo = guard(r.Rec, steps[i].Undo, canonical)
			} else {
				steps[i].Undo = guard(current, steps[i].Undo)
			}
		}
	}
	return steps, nil
}
