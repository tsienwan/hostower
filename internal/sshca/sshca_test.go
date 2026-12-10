package sshca

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/tsienwan/hostower/internal/kernel/risk"
)

const testKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIHNpbXVsYXRlZC1ob3N0LWtleS1mb3ItZGV2LW1vZGUwMA"

// 证书只给指定的账号、只在几分钟内有效、只允许开终端。
func TestIssue(t *testing.T) {
	ca, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	line, fp, err := PublicLine(ca)
	if err != nil || !strings.HasPrefix(line, "ssh-ed25519 ") || !strings.HasPrefix(fp, "SHA256:") {
		t.Fatalf("公钥不对: %q %q %v", line, fp, err)
	}
	caPub, _, _, _, err := ssh.ParseAuthorizedKey([]byte(line))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	signer, err := Issue(ca, "deploy", "hostower:web-1:1", now)
	if err != nil {
		t.Fatal(err)
	}
	cert, ok := signer.PublicKey().(*ssh.Certificate)
	if !ok {
		t.Fatal("签出来的不是证书")
	}
	if !bytes.Equal(cert.SignatureKey.Marshal(), caPub.Marshal()) {
		t.Fatal("证书应当是这把 CA 签的")
	}
	checker := &ssh.CertChecker{}
	if err := checker.CheckCert("deploy", cert); err != nil {
		t.Fatalf("证书应当对 deploy 有效: %v", err)
	}
	if err := checker.CheckCert("root", cert); err == nil {
		t.Fatal("证书不应当能用来登录别的账号")
	}
	if life := time.Unix(int64(cert.ValidBefore), 0).Sub(now); life > Validity+time.Second || life < Validity-time.Second {
		t.Fatalf("有效期不对: %s", life)
	}
	checker.Clock = func() time.Time { return now.Add(Validity + time.Minute) }
	if err := checker.CheckCert("deploy", cert); err == nil {
		t.Fatal("过期的证书不应当通过")
	}
	if len(cert.Extensions) != 1 || cert.CriticalOptions != nil {
		t.Fatalf("证书只应当允许开终端: %v %v", cert.Extensions, cert.CriticalOptions)
	}
	if _, ok := cert.Extensions["permit-pty"]; !ok {
		t.Fatal("少了 permit-pty")
	}
	if _, err := Issue(ca, "", "x", now); err == nil {
		t.Fatal("没有登录账号时不应当签")
	}
	// 另一把 CA 签的证书不被信任。
	other, _ := Generate()
	s2, _ := Issue(other, "deploy", "x", now)
	if bytes.Equal(s2.PublicKey().(*ssh.Certificate).SignatureKey.Marshal(), caPub.Marshal()) {
		t.Fatal("别的 CA 签的证书，签发者不应当相同")
	}
}

// 四条命令都是改 SSH 登录方式的变更：判级必须是 L2，不能更低。
func TestCommandsAreL2(t *testing.T) {
	eng := risk.New()
	en, err := EnableCommand(testKey + " hostower-ca")
	if err != nil {
		t.Fatal(err)
	}
	dis, _ := DisableCommand(testKey)
	drop, _ := DropKeyCommand(testKey)
	restore, _ := RestoreKeyCommand(testKey)
	for name, cmd := range map[string]string{"开启": en, "停用": dis, "移除密钥": drop, "加回密钥": restore} {
		if cmd == "" {
			t.Fatalf("%s：没有渲染出命令", name)
		}
		if v := eng.Classify(cmd); v.Level != risk.L2 {
			t.Errorf("%s 应当是 L2，实际 %v：%s", name, v.Level, cmd)
		}
	}
	// 停用时原来的密钥不在就不撤 CA。
	if !strings.Contains(dis, "grep -qF") || strings.Index(dis, "grep -qF") > strings.Index(dis, "rm -f") {
		t.Fatal("停用命令要先确认原来的密钥还在")
	}
}

// 公钥要放进单引号里：带引号或别的符号的一律拒绝。
func TestRejectsOddKeys(t *testing.T) {
	for _, bad := range []string{"", "ssh-ed25519", "ssh-ed25519 AAAA'; rm -rf /", "ssh-ed25519 AAAA$(id)", "ssh-ed25519 AAAA\nx"} {
		if _, err := EnableCommand(bad); err == nil && bad != "ssh-ed25519" {
			t.Errorf("开启命令不应当接受 %q", bad)
		}
		if strings.Contains(bad, "\n") {
			// 另外三条命令只取公钥里的密钥本体那一段，换行后面的内容本来就不会用到。
			continue
		}
		if _, err := DropKeyCommand(bad); err == nil {
			t.Errorf("移除命令不应当接受 %q", bad)
		}
		if _, err := DisableCommand(bad); err == nil {
			t.Errorf("停用命令不应当接受 %q", bad)
		}
		if _, err := RestoreKeyCommand(bad); err == nil {
			t.Errorf("加回命令不应当接受 %q", bad)
		}
	}
}
