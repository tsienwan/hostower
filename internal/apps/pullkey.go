package apps

import (
	"errors"
	"net"
	"strconv"
	"strings"

	"github.com/tsienwan/hostower/internal/snippet"
)

// 两台主机之间直接传数据用的一次性密钥：迁移和“把备份复制到另一台主机”共用。
//
// 收的那台生成密钥，公钥经面板带到出的那台；出的那台只允许这把密钥运行一个固定的只读脚本，只接受从收的那台的地址连过来，
// 带过期时间，用完就删。私钥不离开收的那台，数据不经过面板。

// pullKeyHours 是一次性密钥的有效期：比传数据的超时长一点。正常情况下它传完就被删掉了，过期时间只是清理没做成时的兜底。
const pullKeyHours = 7

type pullKey struct {
	tag string // 公钥的注释，删除时靠它认
	dir string // 两台主机上放密钥、脚本的目录（~/.hostower/ 下）
	// 出数据的那台主机：SSH 地址、端口、账号和主机公钥（只连公钥对得上的那一台）。
	addr    string
	port    int
	user    string
	hostKey string
	from    string // 收数据的那台的地址；非空时密钥只接受从这里连过来
	src     string // 错误信息里怎么称呼出数据的那台
}

func (k *pullKey) check() error {
	if err := checkSSHAddr(k.addr, k.port); err != nil {
		return err
	}
	if !migrateUserRe.MatchString(k.user) {
		return errors.New(k.src + "上的账号名不合法")
	}
	if !hostKeyRe.MatchString(k.hostKey) {
		return errors.New("没有读到" + k.src + "的 SSH 主机公钥（ed25519），没法确认连上的是不是它")
	}
	if k.from != "" {
		if ip := net.ParseIP(k.from); ip == nil || ip.To4() == nil {
			return errors.New("收数据的主机的地址不合法")
		}
	}
	return nil
}

// homeDir 是能放进双引号里的目录写法。
func (k *pullKey) homeDir() string { return "$HOME/" + strings.TrimPrefix(k.dir, "~/") }

// drop 从 authorized_keys 里删掉这把密钥。
func (k *pullKey) drop() string {
	return "sed -i '/ " + k.tag + "$/d' ~/.ssh/authorized_keys 2>/dev/null"
}

// keygen 在收的那台生成密钥，输出公钥。
func (k *pullKey) keygen() string {
	known := k.addr
	if k.port != 22 {
		known = "[" + k.addr + "]:" + strconv.Itoa(k.port)
	}
	return "command -v ssh >/dev/null 2>&1 && command -v ssh-keygen >/dev/null 2>&1 || { echo 'hostower: 这台主机没有 ssh 或 ssh-keygen 命令'; exit 3; }; " +
		"umask 077; rm -rf " + k.dir + " && mkdir -p " + k.dir + " && ssh-keygen -q -t ed25519 -N '' -C " + k.tag + " -f " + k.dir + "/key >/dev/null && " +
		"printf '%s\\n' " + snippet.Quote(known+" "+k.hostKey) + " > " + k.dir + "/known_hosts && cat " + k.dir + "/key.pub"
}

// allow 在出的那台放行这把密钥：公钥从标准输入来，只能运行 script（按 $SSH_ORIGINAL_COMMAND 分支；ping 固定有）。
func (k *pullKey) allow(cases string) string {
	opts := "restrict,"
	if k.from != "" {
		opts += `from=\"` + k.from + `\",`
	}
	return `IFS= read -r k; printf '%s\n' "$k" | grep -Eq '^ssh-ed25519 [A-Za-z0-9+/]{40,120}={0,2} ` + k.tag + `$' || { echo 'hostower: 收到的公钥格式不对'; exit 1; }; ` +
		"umask 077; mkdir -p " + k.dir + " ~/.ssh && cat > " + k.dir + "/send <<'" + heredocTag + "' && " +
		`e="$(date -d "@$(( $(date +%s) + ` + strconv.Itoa(pullKeyHours*3600) + ` ))" +%Y%m%d%H%M)" && { ` + k.drop() + "; true; } && " +
		`printf '%s\n' "` + opts + `expiry-time=\"$e\",command=\"sh ` + k.homeDir() + `/send\" $k" >> ~/.ssh/authorized_keys` + "\n" +
		`case "$SSH_ORIGINAL_COMMAND" in` + "\n" +
		"ping) echo " + pingReply + " ;;\n" + cases +
		"*) echo 'hostower: 不认识的请求' >&2; exit 2 ;;\n" +
		"esac\n" + heredocTag
}

const pingReply = "hostower-ok"

// revoke 在出的那台收回密钥、删掉脚本。
func (k *pullKey) revoke() string { return k.drop() + "; rm -rf " + k.dir }

// ssh 是收的那台连过去的命令，后面接要什么。
func (k *pullKey) ssh() string {
	d := k.homeDir()
	return `ssh -F /dev/null -i "` + d + `/key" -o UserKnownHostsFile="` + d + `/known_hosts" -o GlobalKnownHostsFile=/dev/null ` +
		"-o StrictHostKeyChecking=yes -o HostKeyAlgorithms=ssh-ed25519 -o BatchMode=yes -o IdentitiesOnly=yes -o ConnectTimeout=15 -p " + strconv.Itoa(k.port) + " " + k.user + "@" + k.addr
}

// try 在收的那台试连一次。
func (k *pullKey) try() string {
	hint := "连不上" + k.src + " " + k.addr + "，或者" + k.src + "没有接受这把密钥"
	if k.from != "" {
		hint += "（它只接受从 " + k.from + " 连过来）"
	}
	return `[ "$(` + k.ssh() + ` ping)" = ` + pingReply + ` ] || { echo 'hostower: ` + hint + `'; exit 1; }`
}
