package executor

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"golang.org/x/crypto/ssh"

	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/secrets"
)

// 新主机接入时的一次性凭据（见 AGENTS.md 第 7 条）：所有者在网页上当场填的 root 密码或私钥，
// 只给一个接入请求用。它只在内存里，由内核放进这一次执行的 context 交给 SSH 执行器；
// 执行器用它单独登录一次、跑完就关，不进连接缓存，也不退回主机平时的凭据。

// OneTimeAuth 是一次性的登录凭据。Password 和 PrivateKey 只能有一个。
type OneTimeAuth struct {
	User       string
	Password   string
	PrivateKey string
	Passphrase string
}

// 不让它被打印或序列化出去：日志、审计、接口响应里最多只出现这几个字。
func (OneTimeAuth) String() string   { return "[一次性凭据]" }
func (OneTimeAuth) GoString() string { return "[一次性凭据]" }
func (OneTimeAuth) MarshalJSON() ([]byte, error) {
	return nil, errors.New("一次性凭据不能序列化")
}
func (OneTimeAuth) MarshalText() ([]byte, error) {
	return nil, errors.New("一次性凭据不能序列化")
}
func (a *OneTimeAuth) Format(f fmt.State, _ rune) { io.WriteString(f, "[一次性凭据]") }

var loginUserRe = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)

// Kind 是凭据的类型（password 或 key），审计里只记这个。
func (a *OneTimeAuth) Kind() string {
	if a.PrivateKey != "" {
		return "key"
	}
	return "password"
}

// Validate 检查格式：登录用户名合法，密码和私钥正好填了一个，私钥能解析。
func (a *OneTimeAuth) Validate() error {
	if !loginUserRe.MatchString(a.User) {
		return errors.New("登录用户名不合法")
	}
	if (a.Password == "") == (a.PrivateKey == "") {
		return errors.New("密码和私钥填一个")
	}
	if len(a.Password) > 1024 || len(a.PrivateKey) > 16<<10 {
		return errors.New("密码或私钥太长")
	}
	if a.PrivateKey != "" {
		if _, err := a.signer(); err != nil {
			return errors.New("私钥无法解析（需要 PEM 或 OpenSSH 格式；有口令的要一起填上）")
		}
	}
	return nil
}

func (a *OneTimeAuth) signer() (ssh.Signer, error) {
	if a.Passphrase != "" {
		return ssh.ParsePrivateKeyWithPassphrase([]byte(a.PrivateKey), []byte(a.Passphrase))
	}
	return ssh.ParsePrivateKey([]byte(a.PrivateKey))
}

func (a *OneTimeAuth) methods() ([]ssh.AuthMethod, error) {
	if a.PrivateKey != "" {
		s, err := a.signer()
		if err != nil {
			return nil, errors.New("一次性凭据里的私钥无法解析")
		}
		return []ssh.AuthMethod{ssh.PublicKeys(s)}, nil
	}
	pw := a.Password
	// 有的 sshd 只开了 keyboard-interactive：每个问题都答这个密码。
	ki := ssh.KeyboardInteractive(func(_, _ string, qs []string, _ []bool) ([]string, error) {
		ans := make([]string, len(qs))
		for i := range ans {
			ans[i] = pw
		}
		return ans, nil
	})
	return []ssh.AuthMethod{ssh.Password(pw), ki}, nil
}

type oneTimeKey struct{}

// WithOneTimeAuth 把一次性凭据挂到这一次执行的 context 上。只有内核的接入请求会调用它。
func WithOneTimeAuth(ctx context.Context, a *OneTimeAuth) context.Context {
	return context.WithValue(ctx, oneTimeKey{}, a)
}

func oneTimeAuth(ctx context.Context) *OneTimeAuth {
	a, _ := ctx.Value(oneTimeKey{}).(*OneTimeAuth)
	return a
}

// execOneTime 用一次性凭据单独登录一次执行命令，跑完就断开。主机公钥照样按“首次信任、之后固定”核对。
func (s *SSH) execOneTime(ctx context.Context, h inventory.Host, a *OneTimeAuth, command string, stdin io.Reader, out io.Writer) (int, error) {
	methods, err := a.methods()
	if err != nil {
		return -1, err
	}
	client, err := s.handshakeAuth(ctx, h, a.User, methods...)
	if err != nil {
		return -1, fmt.Errorf("用一次性凭据登录失败：%w", err)
	}
	defer client.Close()
	sess, err := client.NewSession()
	if err != nil {
		return -1, err
	}
	defer sess.Close()
	return runSession(ctx, sess, command, stdin, out)
}

// NewHostCredential 给接入的主机生成一把新的 ed25519 密钥，存成凭据 name（登录用户 user），返回公钥（一行）。
// 私钥只在这里生成、存进凭据存储，不离开执行器。凭据已经存在且是同一个用户时直接用它（重新接入）。
func (s *SSH) NewHostCredential(name, user string) (string, error) {
	if !loginUserRe.MatchString(user) || user == "root" {
		return "", errors.New("专用账号的名字不合法")
	}
	if secrets.Reserved(name) {
		return "", errors.New("这个凭据名是系统自己用的")
	}
	raw, err := s.secrets.Get(name)
	switch {
	case err == nil:
		var cred SSHCredential
		if json.Unmarshal(raw, &cred) != nil || cred.User != user {
			return "", fmt.Errorf("凭据 %s 已经存在：换一个主机名，或者先在凭据页删掉它", name)
		}
		return s.HostKeyLine(inventory.Host{Name: name, Credential: "ref:" + name})
	case !errors.Is(err, secrets.ErrNotFound):
		return "", err
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	block, err := ssh.MarshalPrivateKey(priv, "hostower "+name)
	if err != nil {
		return "", err
	}
	body, _ := json.Marshal(SSHCredential{User: user, PrivateKey: string(pem.EncodeToMemory(block))})
	if err := s.secrets.Put(name, body); err != nil {
		return "", err
	}
	sp, err := ssh.NewPublicKey(pub)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sp))), nil
}
