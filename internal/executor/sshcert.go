package executor

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/secrets"
	"github.com/tsienwan/hostower/internal/sshca"
)

// SSH 短期证书：开了的主机，每次登录时现场生成一对密钥、用 CA 签一张几分钟有效的证书，登录完就丢。
// CA 私钥和别的凭据一样只在这里取出。证书没通过时退回原来的密钥，所以开关本身不会把面板锁在主机外面。

// 证书登录的状态，存在 ssh_cert_hosts 里；没有记录就是没开。
const (
	CertOn = "on"
	// CertLeaving 是“正在停用”：仍然先试证书，等哪一次用密钥登录成功了才真正关掉。
	// 这样主机上的 CA 还没撤掉、或者原来的密钥已经不在了的时候，面板不会连不上。
	CertLeaving = "leaving"
)

// CertHost 是一台主机的证书登录设置。
type CertHost struct {
	State string    `json:"state"`
	At    time.Time `json:"at"`
	By    string    `json:"by"`
}

// AuthState 是到一台主机的最近一次登录用的是什么。只在内存里，重启后要等下一次登录。
type AuthState struct {
	// Method 是 cert 或 key；还没登录过是空。
	Method string `json:"method"`
	// CertError 是这次登录里证书没通过的原因（之后用密钥登录成功了）。
	CertError string    `json:"certError,omitempty"`
	At        time.Time `json:"at"`
}

// CertAdmin 是 SSH 执行器里管证书登录的那一部分。它不在主机上执行任何东西，
// 网关用它读状态、改开关；要在主机上做的事（写 CA、删密钥）照常提交给内核。
type CertAdmin interface {
	// CA 返回 CA 的公钥和指纹；还没生成时 ok 是 false。
	CA() (line, fingerprint string, ok bool, err error)
	// EnsureCA 没有 CA 时生成一把，返回它的公钥。
	EnsureCA() (line string, err error)
	// HostKeyLine 返回这台主机凭据里那把密钥的公钥（一行）。只有公钥，私钥不离开执行器。
	HostKeyLine(h inventory.Host) (string, error)
	// NewHostCredential 给新接入的主机生成一把密钥、存成凭据，返回公钥（见 onetime.go）。
	NewHostCredential(name, user string) (string, error)
	CertHost(host string) (CertHost, bool, error)
	SetCertHost(host, state, by string) error
	AuthState(host string) AuthState
}

func (s *SSH) CA() (string, string, bool, error) {
	raw, err := s.secrets.Get(sshca.SecretName)
	if errors.Is(err, secrets.ErrNotFound) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	line, fp, err := sshca.PublicLine(raw)
	return line, fp, err == nil, err
}

func (s *SSH) EnsureCA() (string, error) {
	s.caMu.Lock()
	defer s.caMu.Unlock()
	line, _, ok, err := s.CA()
	if err != nil || ok {
		return line, err
	}
	pem, err := sshca.Generate()
	if err != nil {
		return "", err
	}
	if err := s.secrets.Put(sshca.SecretName, pem); err != nil {
		return "", err
	}
	line, _, err = sshca.PublicLine(pem)
	return line, err
}

func (s *SSH) HostKeyLine(h inventory.Host) (string, error) {
	_, signer, err := s.credential(h)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey()))), nil
}

func (s *SSH) CertHost(host string) (CertHost, bool, error) {
	var c CertHost
	var at string
	err := s.db.QueryRow("SELECT state, at, who FROM ssh_cert_hosts WHERE host = ?", host).Scan(&c.State, &at, &c.By)
	if errors.Is(err, sql.ErrNoRows) {
		return c, false, nil
	}
	if err != nil {
		return c, false, err
	}
	c.At, _ = time.Parse(time.RFC3339, at)
	return c, true, nil
}

// SetCertHost 改一台主机的证书登录状态；state 为空是直接关掉。
func (s *SSH) SetCertHost(host, state, by string) error {
	if state == "" {
		_, err := s.db.Exec("DELETE FROM ssh_cert_hosts WHERE host = ?", host)
		return err
	}
	if state != CertOn && state != CertLeaving {
		return fmt.Errorf("不认识的状态 %q", state)
	}
	_, err := s.db.Exec("INSERT INTO ssh_cert_hosts (host, state, at, who) VALUES (?,?,?,?) ON CONFLICT(host) DO UPDATE SET state = excluded.state, at = excluded.at, who = excluded.who",
		host, state, time.Now().UTC().Format(time.RFC3339), by)
	return err
}

func (s *SSH) AuthState(host string) AuthState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.auth[host]
}

func (s *SSH) noteAuth(host, method, certErr string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.auth[host] = AuthState{Method: method, CertError: certErr, At: time.Now()}
}

// credential 取出主机的凭据并解析私钥。
func (s *SSH) credential(h inventory.Host) (SSHCredential, ssh.Signer, error) {
	var cred SSHCredential
	name, err := secrets.RefName(h.Credential)
	if err != nil {
		return cred, nil, fmt.Errorf("主机 %s：%w", h.Name, err)
	}
	raw, err := s.secrets.Get(name)
	if err != nil {
		return cred, nil, err
	}
	if err := json.Unmarshal(raw, &cred); err != nil {
		return cred, nil, fmt.Errorf("凭据 %s 的格式不是 SSH 凭据", name)
	}
	var signer ssh.Signer
	if cred.Passphrase != "" {
		signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(cred.PrivateKey), []byte(cred.Passphrase))
	} else {
		signer, err = ssh.ParsePrivateKey([]byte(cred.PrivateKey))
	}
	if err != nil {
		return cred, nil, fmt.Errorf("凭据 %s 里的私钥无法解析", name)
	}
	return cred, signer, nil
}

// certSigner 给这一次登录签一张证书。
func (s *SSH) certSigner(h inventory.Host, user string) (ssh.Signer, error) {
	raw, err := s.secrets.Get(sshca.SecretName)
	if errors.Is(err, secrets.ErrNotFound) {
		return nil, errors.New("面板还没有签发密钥")
	}
	if err != nil {
		return nil, err
	}
	now := time.Now()
	return sshca.Issue(raw, user, fmt.Sprintf("hostower:%s:%d", h.Name, now.Unix()), now)
}

// certErrText 把证书登录失败的原因写成人话。
func certErrText(err error) string {
	msg := err.Error()
	if strings.Contains(msg, "unable to authenticate") {
		return "主机没有接受证书：它还不信任面板的 CA，或者主机的时钟和面板差得太多（证书只有几分钟有效）"
	}
	return msg
}
