package netcfg

import (
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/kernel/risk"
)

func TestPing(t *testing.T) {
	st := Parse("== ping\n1\n"+PingFile+"\n== end\n", 22)
	if !st.Ping.Ignored || !st.Ping.Managed {
		t.Fatalf("应识别出 Hostower 设的不回应：%+v", st.Ping)
	}
	if st := Parse("== ping\n0\n== end\n", 22); st.Ping.Ignored || st.Ping.Managed {
		t.Fatalf("回应 ping 的主机不该标成不回应：%+v", st.Ping)
	}
	// 没有 root 也没有 sudo：不生成命令。
	if _, err := PingCommand(Status{}, true); err == nil {
		t.Fatal("没有 root 权限时应拒绝")
	}
	root := Status{Root: true}
	on, err := PingCommand(root, true)
	if err != nil || !strings.Contains(on, PingFile) || !strings.Contains(on, "net.ipv4.icmp_echo_ignore_all=1") || !strings.Contains(on, "net.ipv6.icmp.echo_ignore_all=1") {
		t.Fatalf("开启的命令不对：%v %s", err, on)
	}
	root.Ping = Ping{Ignored: true, Managed: true}
	off, err := PingCommand(root, false)
	if err != nil || !strings.Contains(off, "rm -f "+PingFile) || !strings.Contains(off, "net.ipv4.icmp_echo_ignore_all=0") {
		t.Fatalf("关闭的命令不对：%v %s", err, off)
	}
	// 别人设的不回应：不去改。
	root.Ping = Ping{Ignored: true}
	if _, err := PingCommand(root, false); err == nil {
		t.Fatal("不是 Hostower 设的不回应，不应生成恢复的命令")
	}
	// 判级：开和关都不是只读，检测仍然是 L0（DetectCommand 的测试锁着）。
	e := risk.New()
	if e.Classify(on).Level < risk.L1 || e.Classify(off).Level < risk.L1 {
		t.Fatal("改内核参数不能是 L0")
	}
}
