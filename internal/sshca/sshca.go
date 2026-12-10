// Package sshca 是 SSH 短期证书用到的纯函数：生成签发密钥（CA）、签一张几分钟有效的用户证书，
// 以及渲染在主机上开启、停用证书登录的命令。
//
// 它不碰凭据库，也不连接主机：CA 私钥由 SSH 执行器从凭据库里取出来交给 Issue，用完即弃；
// 命令照常经内核判级、审批、执行。
package sshca

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/tsienwan/hostower/internal/snippet"
)

const (
	// SecretName 是 CA 私钥在凭据库里的名字。sshca/ 是系统保留的前缀，主机凭据不能引用它。
	SecretName = "sshca/user"
	// CAFile 是主机上放 CA 公钥的文件；ConfFile 是让 sshd 信任它的配置片段。
	CAFile   = "/etc/ssh/hostower_user_ca.pub"
	ConfFile = "/etc/ssh/sshd_config.d/60-hostower-ca.conf"
	// Validity 是证书的有效期：只要够完成一次登录。连接建立之后不受它影响。
	Validity = 5 * time.Minute
	// skew 是往前多留的时间：主机的时钟比面板慢一点时证书也已经生效。
	skew = time.Minute
	// comment 是写进主机文件里的公钥注释。
	comment = "hostower-ca"
)

// Generate 生成一把新的 CA 私钥（ed25519，OpenSSH 的 PEM 格式）。
func Generate() ([]byte, error) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	block, err := ssh.MarshalPrivateKey(priv, comment)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(block), nil
}

// PublicLine 返回 CA 的公钥（一行，authorized_keys 的写法）和它的指纹。
func PublicLine(caPEM []byte) (line, fingerprint string, err error) {
	signer, err := ssh.ParsePrivateKey(caPEM)
	if err != nil {
		return "", "", errors.New("签发密钥无法解析")
	}
	pub := signer.PublicKey()
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub))) + " " + comment, ssh.FingerprintSHA256(pub), nil
}

// Issue 现场生成一对密钥，用 CA 签一张只能以 user 登录、Validity 之后过期的证书，返回能直接用来登录的签名器。
// 证书只允许开终端（permit-pty），不允许端口转发、代理转发和 X11。keyID 会出现在主机的 sshd 日志里。
func Issue(caPEM []byte, user, keyID string, now time.Time) (ssh.Signer, error) {
	if user == "" {
		return nil, errors.New("凭据里没有登录账号")
	}
	ca, err := ssh.ParsePrivateKey(caPEM)
	if err != nil {
		return nil, errors.New("签发密钥无法解析")
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		return nil, err
	}
	cert := &ssh.Certificate{
		Key:             sshPub,
		Serial:          uint64(now.UnixNano()),
		CertType:        ssh.UserCert,
		KeyId:           keyID,
		ValidPrincipals: []string{user},
		ValidAfter:      uint64(now.Add(-skew).Unix()),
		ValidBefore:     uint64(now.Add(Validity).Unix()),
		Permissions:     ssh.Permissions{Extensions: map[string]string{"permit-pty": ""}},
	}
	if err := cert.SignCert(rand.Reader, ca); err != nil {
		return nil, err
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		return nil, err
	}
	return ssh.NewCertSigner(cert, signer)
}

// asRoot 以 root 身份运行一条命令：本来就是 root 就直接运行，否则用免密 sudo。
// 两个分支都写明完整的命令，判级引擎看得到实际要做什么。
func asRoot(cmd string) string {
	return `if [ "$(id -u)" = 0 ]; then ` + cmd + `; else sudo -n ` + cmd + `; fi`
}

func step(cmd, fail string) string {
	return "{ " + asRoot(cmd) + "; } || { echo " + snippet.Quote("hostower: "+fail) + "; exit 1; }; "
}

// 重新读配置：不同发行版的服务名不一样（ssh / sshd），没有 systemd 的用 service。已经登录的连接不受影响。
const reload = `sh -c "systemctl reload ssh 2>/dev/null || systemctl reload sshd 2>/dev/null || service ssh reload 2>/dev/null || service sshd reload"`

const path = `export PATH="$PATH:/usr/sbin:/sbin"; `

// EnableCommand 渲染“让这台主机信任 CA”的命令：写 CA 公钥、加一个 sshd 配置片段、检查配置、重新读配置。
// 它只多开一条登录的路，不动原来的密钥登录；配置检查不过就把写的两个文件删掉，不重载。
func EnableCommand(caLine string) (string, error) {
	if !plainKeyLine(caLine) {
		return "", errors.New("CA 公钥的格式不对")
	}
	return path +
		// sshd 要读 sshd_config.d 才行（OpenSSH 8.2 起的发行版默认配置都有这一句 Include）。
		`{ [ -d /etc/ssh/sshd_config.d ] && grep -Eqi '^[[:space:]]*Include[[:space:]]+.*sshd_config\.d' /etc/ssh/sshd_config; } || { echo ` +
		snippet.Quote("hostower: 这台主机的 sshd 不读 /etc/ssh/sshd_config.d 里的配置（版本太旧，或主配置里没有 Include），不能自动开启证书登录") + `; exit 1; }; ` +
		// 已经信任了别的 CA 的主机不去动：TrustedUserCAKeys 只有第一处生效，加了也没用，还会让人误以为开了。
		`if grep -rihE '^[[:space:]]*TrustedUserCAKeys' /etc/ssh/sshd_config /etc/ssh/sshd_config.d 2>/dev/null | grep -v hostower_user_ca | grep -q .; then echo ` +
		snippet.Quote("hostower: 这台主机的 sshd 已经设了别的 TrustedUserCAKeys，不去改它") + `; exit 1; fi; ` +
		step(`sh -c "printf '%s\n' '`+caLine+`' > `+CAFile+` && chmod 644 `+CAFile+`"`, "写入 CA 公钥失败（登录账号要是 root 或有免密 sudo）") +
		step(`sh -c "printf '%s\n' 'TrustedUserCAKeys `+CAFile+`' > `+ConfFile+`"`, "写入 sshd 配置片段失败") +
		`{ ` + asRoot("sshd -t") + `; } || { ` + asRoot("rm -f "+ConfFile+" "+CAFile) + `; echo ` +
		snippet.Quote("hostower: sshd 配置检查没通过，已经撤掉刚写的文件，没有重载") + `; exit 1; }; ` +
		step(reload, "重新读 sshd 配置失败") +
		"echo 'hostower: 这台主机已经信任面板的 CA，可以用短期证书登录'", nil
}

// DisableCommand 渲染“不再信任 CA”的命令。hostKeyLine 是这台主机凭据里那把密钥的公钥：
// 它不在 authorized_keys 里时命令直接失败、什么都不改——否则撤掉 CA 之后面板就再也连不上这台主机了。
func DisableCommand(hostKeyLine string) (string, error) {
	blob, err := keyBlob(hostKeyLine)
	if err != nil {
		return "", err
	}
	return path +
		`grep -qF '` + blob + `' ~/.ssh/authorized_keys 2>/dev/null || { echo ` +
		snippet.Quote("hostower: 原来的密钥不在 ~/.ssh/authorized_keys 里，撤掉 CA 之后面板就连不上了：先把密钥加回去") + `; exit 1; }; ` +
		step("rm -f "+ConfFile+" "+CAFile, "删除 CA 文件失败") +
		step("sshd -t", "sshd 配置检查没通过") +
		step(reload, "重新读 sshd 配置失败") +
		"echo 'hostower: 这台主机不再信任面板的 CA'", nil
}

// DropKeyCommand 渲染“从 authorized_keys 里去掉原来那把密钥”的命令。只删这一把，别的公钥不动。
func DropKeyCommand(hostKeyLine string) (string, error) {
	blob, err := keyBlob(hostKeyLine)
	if err != nil {
		return "", err
	}
	return `grep -qF '` + blob + `' ~/.ssh/authorized_keys 2>/dev/null || { echo 'hostower: ~/.ssh/authorized_keys 里没有这把密钥，不用移除'; exit 0; }; ` +
		`grep -vF '` + blob + `' ~/.ssh/authorized_keys > ~/.ssh/authorized_keys.hostower-new; ` +
		`cat ~/.ssh/authorized_keys.hostower-new > ~/.ssh/authorized_keys && rm -f ~/.ssh/authorized_keys.hostower-new && ` +
		`echo 'hostower: 已经从 ~/.ssh/authorized_keys 里移除原来的密钥，这台主机现在只能用短期证书登录'`, nil
}

// RestoreKeyCommand 渲染“把原来那把密钥加回 authorized_keys”的命令。已经在里面就不重复加。
func RestoreKeyCommand(hostKeyLine string) (string, error) {
	blob, err := keyBlob(hostKeyLine)
	if err != nil {
		return "", err
	}
	typ := strings.Fields(hostKeyLine)[0]
	return `mkdir -p ~/.ssh && chmod 700 ~/.ssh && { grep -qF '` + blob + `' ~/.ssh/authorized_keys 2>/dev/null || echo '` + typ + " " + blob + ` hostower' >> ~/.ssh/authorized_keys; } && ` +
		`chmod 600 ~/.ssh/authorized_keys && echo 'hostower: 原来的密钥已经在 ~/.ssh/authorized_keys 里'`, nil
}

// plainKeyLine 确认一行公钥里只有公钥该有的字符：它要放进单引号里。
func plainKeyLine(line string) bool {
	if line == "" {
		return false
	}
	for _, r := range line {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '+', r == '/', r == '=', r == '-', r == ' ', r == '@', r == '.', r == '_':
		default:
			return false
		}
	}
	return true
}

// keyBlob 取出一行公钥里的密钥本体（base64 那一段）。
func keyBlob(line string) (string, error) {
	f := strings.Fields(line)
	if len(f) < 2 || !plainKeyLine(f[0]+" "+f[1]) {
		return "", fmt.Errorf("公钥的格式不对")
	}
	return f[1], nil
}
