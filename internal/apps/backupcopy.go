package apps

import (
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/tsienwan/hostower/internal/snippet"
)

// 把一份应用备份复制到另一台主机，和再取回来。
//
// 复制品放在目标主机的 ~/.hostower/app-backups-from/<来自哪台主机>/<实例>/ 下，和目标主机上自己的应用备份分开：
// 不会被它的定时备份清理掉，也不会和同名的实例混在一起。取回就是反过来：放进装着这个应用的那台主机的备份目录，之后照常恢复。
//
// 传输沿用迁移的办法（pullkey.go）：目标主机用一次性密钥直接从源主机拉，不经过面板。拉完核对大小和 SHA-256，对不上就删掉。

// BackupRef 指主机上的一份备份。
type BackupRef struct {
	// From 非空表示这是从那台主机复制过来的；空表示是这台主机上应用自己的备份。
	From     string
	Instance string
	Name     string
}

// hostNameRe 是面板里主机的名字（和主机清单的规则一样），这里拿来当目录名。
var hostNameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,62}$`)

func (r BackupRef) check() error {
	if !InstanceRe.MatchString(r.Instance) || !backupNameRe.MatchString(r.Name) || r.From != "" && !hostNameRe.MatchString(r.From) {
		return errors.New("备份的名字不合法")
	}
	return nil
}

func (r BackupRef) dir() string {
	if r.From != "" {
		return "~/.hostower/app-backups-from/" + r.From + "/" + r.Instance
	}
	return backupDir(r.Instance)
}

// BackupCopy 是主机上一份从别的主机复制来的备份。
type BackupCopy struct {
	From     string    `json:"from"`
	Instance string    `json:"instance"`
	Name     string    `json:"name"`
	App      string    `json:"app,omitempty"`
	Version  string    `json:"version,omitempty"`
	At       time.Time `json:"at"`
	Before   bool      `json:"before,omitempty"`
	Bytes    int64     `json:"bytes"`
}

// copiesCommand 列出这台主机上从别处复制来的备份，接在 BackupsCommand 里。
const copiesCommand = `echo '== copies'; stat -c '%n|%s' ~/.hostower/app-backups-from/*/*/*.tar.gz 2>/dev/null; ` +
	`echo '== copyinfo'; grep -EoH '"(app|version)":"[^"]*"' ~/.hostower/app-backups-from/*/*/*.json 2>/dev/null; `

func parseCopies(secs map[string][]string) []BackupCopy {
	info := map[string]string{} // “<去掉扩展名的路径> <app|version>” → 值；记录里靠前的那个才是应用自己的，后面的可能是参数
	for _, line := range secs["copyinfo"] {
		path, kv, ok := strings.Cut(line, ".json:")
		if k, v, ok2 := strings.Cut(kv, ":"); ok && ok2 {
			key := path + " " + strings.Trim(k, `"`)
			if _, dup := info[key]; !dup {
				info[key] = strings.Trim(v, `"`)
			}
		}
	}
	var out []BackupCopy
	for _, line := range secs["copies"] {
		path, size, _ := strings.Cut(line, "|")
		path = strings.TrimSuffix(path, ".tar.gz")
		p := strings.Split(path, "/")
		if len(p) < 4 {
			continue
		}
		ref := BackupRef{From: p[len(p)-3], Instance: p[len(p)-2], Name: p[len(p)-1]}
		if ref.From == "" || ref.check() != nil {
			continue
		}
		c := BackupCopy{From: ref.From, Instance: ref.Instance, Name: ref.Name, App: info[path+" app"], Version: info[path+" version"]}
		m := backupNameRe.FindStringSubmatch(ref.Name)
		c.Before = m[1] != ""
		c.At, _ = time.Parse(backupStamp, m[2])
		c.Bytes, _ = strconv.ParseInt(size, 10, 64)
		out = append(out, c)
	}
	return out
}

// BackupCopySource 是源主机上的检查结果。
type BackupCopySource struct {
	Bytes   int64
	Record  Record // 备份里的记录：是哪个应用
	User    string
	HostKey string
	IP      string
}

// BackupCopySourceCommand 是在备份现在所在的主机上运行的只读检查。
func BackupCopySourceCommand(ref BackupRef) (string, error) {
	if err := ref.check(); err != nil {
		return "", err
	}
	f := ref.dir() + "/" + ref.Name
	return "echo '== files'; stat -c '%s' " + f + ".tar.gz " + f + ".json " + f + ".compose.yaml 2>/dev/null; echo '== record'; cat " + f + ".json 2>/dev/null; " +
		sshSideCommand + "echo '== end'", nil
}

func ParseBackupCopySource(out string) (*BackupCopySource, error) {
	secs := sections(out)
	if _, ok := secs["end"]; !ok {
		return nil, errors.New("源主机上的检查没有跑完")
	}
	src := &BackupCopySource{}
	n := 0
	for _, l := range secs["files"] {
		if v, err := strconv.ParseInt(strings.TrimSpace(l), 10, 64); err == nil {
			if n++; n == 1 {
				src.Bytes = v
			}
		}
	}
	var meta struct {
		Record Record `json:"record"`
	}
	json.Unmarshal([]byte(strings.Join(secs["record"], "\n")), &meta)
	if n != 3 || meta.Record.App == "" {
		return nil, errors.New("主机上没有这份备份，或者它不完整")
	}
	src.Record = meta.Record
	src.User, src.HostKey, src.IP = parseSSHSide(secs)
	return src, nil
}

// BackupCopyTargetCommand 是在目标主机上运行的只读检查：和迁移用同一条，把“这份备份在不在”当成要看的路径。
func BackupCopyTargetCommand(ref BackupRef, addr string, port int) (string, error) {
	if err := ref.check(); err != nil {
		return "", err
	}
	return MigrateTargetCommand(ref.Instance, []string{ref.dir() + "/" + ref.Name + ".tar.gz"}, addr, port)
}

// ParseBackupCopyTarget 解析它的输出；exists 表示目标主机上已经有这份备份。
func ParseBackupCopyTarget(ref BackupRef, out, hostKey string) (tg *MigrateTarget, exists bool, err error) {
	if tg, err = ParseMigrateTarget(out, []string{ref.dir() + "/" + ref.Name + ".tar.gz"}, hostKey); err != nil {
		return nil, false, errors.New("目标主机上的检查没有跑完")
	}
	return tg, len(tg.Missing) == 0, nil
}

// BackupTransfer 是一次复制的全部内容。
type BackupTransfer struct {
	Src, Dst BackupRef
	To       string // 目标主机的名字
	Bytes    int64
	// 源主机的 SSH 地址等；两边是同一台主机时不用。
	SrcAddr, SrcUser, SrcHostKey string
	SrcPort                      int
	TargetIP                     string
}

// backupParts 是一份备份的三个文件；压缩包最后才改成正式的名字，有了它这份备份才算数。
var backupParts = []string{"json", "compose.yaml", "tar.gz"}

// receive 是目标主机上放好一份备份的命令：get(扩展名) 是输出那个文件的命令，sums 是输出源文件大小和 SHA-256 的命令。
func (t *BackupTransfer) receive(get func(part string) string, sums string) string {
	dir := t.Dst.dir()
	need := t.Bytes/1024 + 102400
	c := "umask 077\nmkdir -p " + dir + " || exit 1\nf=" + dir + "/" + t.Dst.Name + "\n" +
		`[ ! -e "$f".tar.gz ] || { echo 'hostower: 这台主机上已经有这份备份了'; exit 4; }` + "\n" +
		`free="$(df -Pk ` + dir + ` | awk 'NR == 2 { print $4 }')"` + "\n" +
		`[ "${free:-0}" -gt ` + strconv.FormatInt(need, 10) + ` ] || { echo "hostower: 磁盘空间不够：备份有 ` + strconv.FormatInt(t.Bytes/1024, 10) + ` KB，只剩 $free KB"; exit 5; }` + "\n" +
		"find " + dir + " -name '*.part' -mmin +1440 -delete\n" + // 以前断在半路、没来得及清掉的
		`trap 'rm -f "$f".tar.gz.part "$f".json.part "$f".compose.yaml.part' EXIT` + "\ntrap 'exit 1' HUP INT TERM\n"
	for _, p := range backupParts {
		// 源主机多发多少都不收：压缩包最多收提交时看到的大小，说明文件最多 1 MB（多收一个字节，对不上就会发现）。
		limit := int64(1 << 20)
		if p == "tar.gz" {
			limit = t.Bytes
		}
		c += get(p) + " | head -c " + strconv.FormatInt(limit+1, 10) + ` > "$f".` + p + ".part\n"
	}
	return c + `want="$(` + sums + `)"` + "\n" +
		`have="$(for x in ` + strings.Join(backupParts, " ") + `; do wc -c < "$f".$x.part; sha256sum < "$f".$x.part; done)"` + "\n" +
		`[ -n "$want" ] && [ "$want" = "$have" ] || { echo 'hostower: 复制过来的和源主机上的对不上，已经删掉'; exit 1; }` + "\n" +
		`mv "$f".json.part "$f".json && mv "$f".compose.yaml.part "$f".compose.yaml && mv "$f".tar.gz.part "$f".tar.gz && ` +
		`echo "hostower: 已复制，大小和 SHA-256 一致：$(sha256sum < "$f".tar.gz | cut -c 1-64)"`
}

// Local 渲染两边在同一台主机上时的命令（从复制来的备份放进这台主机上的应用）。
func (t *BackupTransfer) Local() (string, error) {
	if err := t.check(); err != nil {
		return "", err
	}
	s := t.Src.dir() + "/" + t.Src.Name
	return t.receive(func(p string) string { return "cat " + s + "." + p },
		"for x in "+strings.Join(backupParts, " ")+"; do wc -c < "+s+".$x; sha256sum < "+s+".$x; done"), nil
}

func (t *BackupTransfer) check() error {
	if err := t.Src.check(); err != nil {
		return err
	}
	if err := t.Dst.check(); err != nil {
		return err
	}
	if t.Src.Instance != t.Dst.Instance || t.Src.Name != t.Dst.Name || t.Src == t.Dst || t.Bytes <= 0 {
		return errors.New("备份的名字不合法")
	}
	return nil
}

// Steps 把两台主机之间的复制渲染成按顺序执行的步骤。拉下来并核对过的备份不回滚：之后哪怕收尾没做成，它也是好的。
func (t *BackupTransfer) Steps() ([]MigrateStep, error) {
	if err := t.check(); err != nil {
		return nil, err
	}
	if !hostNameRe.MatchString(t.To) {
		return nil, errors.New("主机的名字不合法")
	}
	// 每次复制用自己的密钥和目录：同时复制好几份、复制到好几台主机时互不影响。
	id := t.Src.Instance + "-" + t.Src.Name + "-" + t.To
	key := &pullKey{tag: "hostower-backup-copy-" + id, dir: "~/.hostower/backup-copy/" + id, addr: t.SrcAddr, port: t.SrcPort,
		user: t.SrcUser, hostKey: t.SrcHostKey, from: t.TargetIP, src: "源主机"}
	if err := key.check(); err != nil {
		return nil, err
	}
	s := snippet.Quote(strings.TrimPrefix(t.Src.dir(), "~/") + "/" + t.Src.Name)
	send := strings.Join(backupParts, "|") + `) exec cat "$HOME"/` + s + `."$SSH_ORIGINAL_COMMAND" ;;` + "\n" +
		"sum) for x in " + strings.Join(backupParts, " ") + `; do wc -c < "$HOME"/` + s + `.$x; sha256sum < "$HOME"/` + s + ".$x; done ;;\n"
	ssh := key.ssh()
	return []MigrateStep{
		{Title: "目标主机：生成一次性密钥", On: "dst", Command: key.keygen(), Undo: "rm -rf " + key.dir},
		{Title: "源主机：让这把密钥只能读取这份备份", On: "src", Command: key.allow(send), Undo: key.revoke(), StdinFrom: 1},
		{Title: "目标主机：试连源主机", On: "dst", Command: key.try()},
		{Title: "目标主机：直接拉取备份，核对大小和 SHA-256", On: "dst", Timeout: BackupTimeout,
			Command: t.receive(func(p string) string { return ssh + " " + p + " </dev/null" }, ssh+" sum </dev/null")},
		{Title: "源主机：收回密钥", On: "src", Command: "{ " + key.drop() + "; true; }; rm -rf " + key.dir},
		{Title: "目标主机：收尾", On: "dst", Command: "rm -rf " + key.dir},
	}, nil
}

// BackupCopyDeleteCommand 删除一份从别的主机复制来的备份，连同空下来的目录。
func BackupCopyDeleteCommand(ref BackupRef) (string, error) {
	if err := ref.check(); err != nil || ref.From == "" {
		return "", errors.New("备份的名字不合法")
	}
	f := ref.dir() + "/" + ref.Name
	return "rm -f " + f + ".tar.gz " + f + ".json " + f + ".compose.yaml; rmdir " + ref.dir() + " ~/.hostower/app-backups-from/" + ref.From + " 2>/dev/null; true", nil
}
