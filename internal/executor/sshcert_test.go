package executor

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/secrets"
	"github.com/tsienwan/hostower/internal/sshca"
	"github.com/tsienwan/hostower/internal/store"
)

// testSSHD 是进程内的 SSH 服务端：按开关决定认不认密钥、信不信 CA，记下每次登录用的是什么。
type testSSHD struct {
	addr     string
	key      ssh.PublicKey // 认的密钥；nil 表示 authorized_keys 里没有
	ca       ssh.PublicKey // 信任的 CA；nil 表示不信任
	lastKind string
	lastID   string
}

func startSSHD(t *testing.T) *testSSHD {
	t.Helper()
	d := &testSSHD{}
	_, hostPriv, _ := ed25519.GenerateKey(rand.Reader)
	hostSigner, _ := ssh.NewSignerFromKey(hostPriv)
	cfg := &ssh.ServerConfig{PublicKeyCallback: func(c ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
		if cert, ok := k.(*ssh.Certificate); ok {
			if d.ca == nil {
				return nil, errors.New("不信任任何 CA")
			}
			if !bytes.Equal(cert.SignatureKey.Marshal(), d.ca.Marshal()) {
				return nil, errors.New("不是信任的 CA 签的")
			}
			if err := (&ssh.CertChecker{}).CheckCert(c.User(), cert); err != nil {
				return nil, err
			}
			d.lastKind, d.lastID = "cert", cert.KeyId
			return &ssh.Permissions{}, nil
		}
		if d.key != nil && bytes.Equal(k.Marshal(), d.key.Marshal()) {
			d.lastKind, d.lastID = "key", ""
			return &ssh.Permissions{}, nil
		}
		return nil, errors.New("不认识的密钥")
	}}
	cfg.AddHostKey(hostSigner)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	d.addr = ln.Addr().String()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				sc, chans, reqs, err := ssh.NewServerConn(c, cfg)
				if err != nil {
					c.Close()
					return
				}
				go ssh.DiscardRequests(reqs)
				for ch := range chans {
					ch.Reject(ssh.Prohibited, "测试服务端不开会话")
				}
				sc.Close()
			}()
		}
	}()
	return d
}

func newCertEnv(t *testing.T) (*SSH, *testSSHD, inventory.Host) {
	t.Helper()
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	master := make([]byte, 32)
	rand.Read(master)
	sec := secrets.New(db, master)
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	block, _ := ssh.MarshalPrivateKey(priv, "")
	raw, _ := json.Marshal(SSHCredential{User: "deploy", PrivateKey: string(pem.EncodeToMemory(block))})
	if err := sec.Put("ssh/web-1", raw); err != nil {
		t.Fatal(err)
	}
	d := startSSHD(t)
	signer, _ := ssh.NewSignerFromKey(priv)
	d.key = signer.PublicKey()
	return NewSSH(sec, db), d, inventory.Host{Name: "web-1", Addr: d.addr, Executor: "ssh", Credential: "ref:ssh/web-1"}
}

func (s *SSH) testLogin(t *testing.T, h inventory.Host) error {
	t.Helper()
	c, err := s.dial(context.Background(), h)
	if err == nil {
		c.Close()
	}
	return err
}

func trustCA(t *testing.T, s *SSH, d *testSSHD) {
	t.Helper()
	line, err := s.EnsureCA()
	if err != nil {
		t.Fatal(err)
	}
	pub, _, _, _, err := ssh.ParseAuthorizedKey([]byte(line))
	if err != nil {
		t.Fatal(err)
	}
	d.ca = pub
}

// 没开证书时照旧用密钥；开了、主机也信任 CA 之后用证书，证书上写着是哪台主机。
func TestCertLogin(t *testing.T) {
	s, d, h := newCertEnv(t)
	if err := s.testLogin(t, h); err != nil || d.lastKind != "key" {
		t.Fatalf("没开证书时应当用密钥: %v %s", err, d.lastKind)
	}
	if a := s.AuthState(h.Name); a.Method != "key" || a.CertError != "" {
		t.Fatalf("状态不对: %+v", a)
	}
	trustCA(t, s, d)
	if err := s.SetCertHost(h.Name, CertOn, "admin"); err != nil {
		t.Fatal(err)
	}
	if err := s.testLogin(t, h); err != nil || d.lastKind != "cert" {
		t.Fatalf("开了证书应当用证书: %v %s", err, d.lastKind)
	}
	if d.lastID == "" || d.lastID[:len("hostower:web-1:")] != "hostower:web-1:" {
		t.Fatalf("证书编号不对: %q", d.lastID)
	}
	if a := s.AuthState(h.Name); a.Method != "cert" {
		t.Fatalf("状态不对: %+v", a)
	}
	// 原来的密钥从主机上移除之后，证书照样能登录。
	d.key = nil
	if err := s.testLogin(t, h); err != nil || d.lastKind != "cert" {
		t.Fatalf("只剩证书时应当能登录: %v %s", err, d.lastKind)
	}
	// CA 只生成一把。
	l1, _ := s.EnsureCA()
	l2, _ := s.EnsureCA()
	if l1 != l2 {
		t.Fatal("签发密钥不应当重新生成")
	}
}

// 开了证书但主机还不信任 CA（请求没批准、被拒绝、执行失败）：退回密钥，并写明证书为什么没通过。
func TestCertFallsBackToKey(t *testing.T) {
	s, d, h := newCertEnv(t)
	if err := s.SetCertHost(h.Name, CertOn, "admin"); err != nil {
		t.Fatal(err)
	}
	// 连 CA 都还没生成。
	if err := s.testLogin(t, h); err != nil || d.lastKind != "key" {
		t.Fatalf("没有 CA 时应当退回密钥: %v %s", err, d.lastKind)
	}
	if a := s.AuthState(h.Name); a.Method != "key" || a.CertError == "" {
		t.Fatalf("应当记下证书没通过: %+v", a)
	}
	// 有 CA 但主机不信任。
	if _, err := s.EnsureCA(); err != nil {
		t.Fatal(err)
	}
	if err := s.testLogin(t, h); err != nil || d.lastKind != "key" {
		t.Fatalf("主机不信任 CA 时应当退回密钥: %v %s", err, d.lastKind)
	}
	if a := s.AuthState(h.Name); a.CertError == "" {
		t.Fatalf("应当记下证书没通过: %+v", a)
	}
	if c, ok, _ := s.CertHost(h.Name); !ok || c.State != CertOn {
		t.Fatal("退回密钥不应当改掉开关")
	}
	// 两条路都不通才算失败。
	d.key = nil
	if err := s.testLogin(t, h); err == nil {
		t.Fatal("证书和密钥都不认时应当登录失败")
	}
}

// 停用是“正在停用”：证书还能用就继续用，等用密钥登录成功才真正关掉——不会把面板锁在外面。
func TestCertLeaving(t *testing.T) {
	s, d, h := newCertEnv(t)
	trustCA(t, s, d)
	if err := s.SetCertHost(h.Name, CertLeaving, "admin"); err != nil {
		t.Fatal(err)
	}
	// 主机上的 CA 还没撤（请求还没执行）：照样用证书，状态不变。
	if err := s.testLogin(t, h); err != nil || d.lastKind != "cert" {
		t.Fatalf("CA 还在时应当继续用证书: %v %s", err, d.lastKind)
	}
	if c, ok, _ := s.CertHost(h.Name); !ok || c.State != CertLeaving {
		t.Fatalf("还没用密钥登录成功，不应当关掉: %+v %v", c, ok)
	}
	// 原来的密钥不在、CA 也还在：仍然连得上。
	d.key = nil
	if err := s.testLogin(t, h); err != nil {
		t.Fatalf("不应当被锁在外面: %v", err)
	}
	// CA 撤掉了，密钥在：用密钥登录成功，这才关掉。
	key, err := s.HostKeyLine(h)
	if err != nil {
		t.Fatal(err)
	}
	pub, _, _, _, _ := ssh.ParseAuthorizedKey([]byte(key))
	d.key, d.ca = pub, nil
	if err := s.testLogin(t, h); err != nil || d.lastKind != "key" {
		t.Fatalf("CA 撤掉后应当用密钥: %v %s", err, d.lastKind)
	}
	if _, ok, _ := s.CertHost(h.Name); ok {
		t.Fatal("用密钥登录成功后应当真正关掉")
	}
	if err := s.SetCertHost(h.Name, "bogus", "admin"); err == nil {
		t.Fatal("不认识的状态应当被拒绝")
	}
}

// 签发密钥是系统保留的名字：主机凭据不能引用它。
func TestCASecretReserved(t *testing.T) {
	if !secrets.Reserved(sshca.SecretName) {
		t.Fatal("sshca/ 应当是保留前缀")
	}
	s, _, h := newCertEnv(t)
	h.Credential = "ref:" + sshca.SecretName
	if _, err := s.HostKeyLine(h); err == nil {
		t.Fatal("主机凭据不应当能引用签发密钥")
	}
}

// 主机信任的是另一把 CA：面板签的证书不被接受，退回密钥。
func TestCertWrongCA(t *testing.T) {
	s, d, h := newCertEnv(t)
	trustCA(t, s, d)
	other, _ := sshca.Generate()
	line, _, _ := sshca.PublicLine(other)
	pub, _, _, _, _ := ssh.ParseAuthorizedKey([]byte(line))
	d.ca = pub
	s.SetCertHost(h.Name, CertOn, "admin")
	if err := s.testLogin(t, h); err != nil || d.lastKind != "key" {
		t.Fatalf("别的 CA 应当不认面板的证书: %v %s", err, d.lastKind)
	}
}
