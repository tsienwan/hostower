package apps

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckUpdateRecord(t *testing.T) {
	line := `{"instance":"cache","type":"compose","app":"redis","version":"1"}`
	list := ParseList(line)
	if len(list) != 1 {
		t.Fatal("测试记录未解析")
	}
	cmd := CheckUpdateRecord(list[0].Record)
	if strings.Contains(cmd, line) {
		t.Fatal("不应在命令中复制实例配置")
	}
	home := t.TempDir()
	dir := filepath.Join(home, ".hostower", "apps", "cache")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, actual := range []string{line, strings.Replace(line, "redis", "other", 1), strings.Replace(line, "1", "2", 1)} {
		if err := os.WriteFile(filepath.Join(dir, "app.json"), []byte(actual+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		c := exec.Command("sh", "-c", cmd+" && echo proceed")
		c.Env = append(os.Environ(), "HOME="+filepath.ToSlash(home))
		out, err := c.CombinedOutput()
		if (err == nil) != (line == actual) || strings.Contains(string(out), "proceed") != (line == actual) {
			t.Fatalf("只应接受生成计划时读取的原始安装记录 %v %s", err, out)
		}
	}
}
