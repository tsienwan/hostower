package gateway

import (
	"strings"
	"testing"
)

func TestDeployCommandRemoveOld(t *testing.T) {
	d := &deployBody{Name: "web", Image: "nginx:1.28", Replace: true, RemoveOld: "nginx:1.27"}
	cmd, err := deployCommand(d)
	if err != nil {
		t.Fatal(err)
	}
	// 旧镜像只能在新容器跑起来之后删，删不掉也不算更新失败。
	if !strings.HasSuffix(cmd, "docker run -d --name web --restart unless-stopped nginx:1.28 && { docker rmi nginx:1.27 || true; }") {
		t.Fatalf("命令不对：%s", cmd)
	}

	for _, bad := range []*deployBody{
		{Name: "web", Image: "nginx:1.28", RemoveOld: "nginx:1.27"},                 // 没有替换容器
		{Name: "web", Image: "nginx:1.28", Replace: true, RemoveOld: "nginx:1.28"},  // 删的是新镜像
		{Name: "web", Image: "nginx:1.28", Replace: true, RemoveOld: "x; rm -rf /"}, // 不合法
	} {
		if _, err := deployCommand(bad); err == nil {
			t.Fatalf("应该拒绝：%+v", bad)
		}
	}
}

func TestSelfContainerFrom(t *testing.T) {
	id := strings.Repeat("ab", 32)
	info := "1 0 0:1 / / rw - overlay overlay rw\n" +
		"2 1 8:1 /var/lib/docker/containers/" + id + "/hostname /etc/hostname rw - ext4 /dev/sda1 rw\n"
	if got := selfContainerFrom(info); got != id {
		t.Fatalf("got %q", got)
	}
	if got := selfContainerFrom("1 0 0:1 / / rw - ext4 /dev/sda1 rw\n"); got != "" {
		t.Fatalf("不在容器里时应为空，得到 %q", got)
	}
}
