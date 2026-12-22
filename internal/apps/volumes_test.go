package apps

import (
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/kernel/risk"
)

// 照 Docker 29 的真实输出写的，名字换成了示例。
const volumesOut = `volume {"CreatedAt":"2026-12-22T18:01:36Z","Driver":"local","Labels":null,"Mountpoint":"/var/lib/docker/volumes/lonely/_data","Name":"lonely","Options":null,"Scope":"local"}
volume {"CreatedAt":"2026-12-22T18:11:37Z","Driver":"local","Labels":{"com.docker.volume.anonymous":""},"Mountpoint":"/x","Name":"b732263d79e1e3913c2779a76e96d85f7941e548f47e406d2ca9d2ca6c70dd1c","Options":null,"Scope":"local"}
volume {"CreatedAt":"2026-12-22T18:11:35Z","Driver":"local","Labels":{"com.docker.compose.project":"blog","com.docker.compose.volume":"data"},"Mountpoint":"/x","Name":"blog_data","Options":null,"Scope":"local"}
volume {"CreatedAt":"2026-12-22T18:11:35Z","Driver":"local","Labels":{"com.docker.compose.project":"blog"},"Mountpoint":"/x","Name":"blog_cache","Options":null,"Scope":"local"}
volume {"CreatedAt":"2026-12-22T18:11:35Z","Driver":"local","Labels":{"com.docker.compose.project":"gitea"},"Mountpoint":"/x","Name":"gitea_data","Options":null,"Scope":"local"}
volume {"CreatedAt":"","Driver":"local","Labels":null,"Mountpoint":"/x","Name":"media","Options":{"device":":/export/media","o":"addr=192.0.2.60","type":"nfs"},"Scope":"local"}
volume {"Name":"--bad","Driver":"local"}
volume 坏掉的一行
container web-1|running|/srv,b732263d79e1e3913c2779a76e96d85f7941e548f47e406d2ca9d2ca6c70dd1c
container blog-db|exited|blog_data
container blog|running|blog_data
container plain|running|
app /home/ops/.hostower/apps/blog/app.json
app /home/ops/.hostower/apps/blog/removed.json
app /home/ops/.hostower/apps/gitea/removed.json
`

func TestVolumes(t *testing.T) {
	e := risk.New()
	for _, c := range []string{VolumesCommand, VolumeSizesCommand} {
		if v := e.Classify(c); v.Level != risk.L0 {
			t.Errorf("查询必须是只读的：%s %+v", c, v)
		}
	}
	list := ParseVolumes(volumesOut)
	var names []string
	by := map[string]Volume{}
	for _, v := range list {
		names = append(names, v.Name[:min(len(v.Name), 10)])
		by[v.Name] = v
	}
	if got := strings.Join(names, " "); got != "blog_cache blog_data gitea_data lonely media b732263d79" {
		t.Fatalf("顺序：%s", got)
	}
	if v := by["blog_data"]; v.App != "installed" || v.Project != "blog" || len(v.UsedBy) != 2 || v.UsedBy[0].Running || !v.UsedBy[1].Running || v.Created != 1797963095 {
		t.Errorf("应用的卷：%+v", v)
	}
	if v := by["gitea_data"]; v.App != "removed" || v.UsedBy == nil || len(v.UsedBy) != 0 {
		t.Errorf("卸载后留下的卷：%+v", v)
	}
	if v := by["media"]; v.Device != ":/export/media" || v.Created != 0 {
		t.Errorf("网络盘的卷：%+v", v)
	}
	if v := list[5]; !v.Anonymous || len(v.UsedBy) != 1 {
		t.Errorf("匿名卷：%+v", v)
	}
	if v := by["lonely"]; v.App != "" || v.Anonymous || len(v.UsedBy) != 0 {
		t.Errorf("没人用的卷：%+v", v)
	}

	cmd, intent, err := RemoveVolumesCommand(list, []string{"lonely", "gitea_data", "lonely"})
	if err != nil || cmd != "docker volume rm lonely gitea_data" || intent != "删除 2 个数据卷：lonely gitea_data" {
		t.Errorf("删除命令：%q %q %v", cmd, intent, err)
	}
	if v := e.Classify(cmd); v.Level != risk.L2 {
		t.Errorf("删数据卷应是 L2：%s", v.Level)
	}
	b := strings.Replace(volumesOut, "container web-1|running|/srv,b732263d", "container web-1|running|/srv,", 1)
	if cmd, intent, err = RemoveVolumesCommand(ParseVolumes(b), []string{list[5].Name}); err != nil || cmd != "docker volume rm "+list[5].Name || intent != "删除数据卷 b732263d79e1" {
		t.Errorf("匿名卷：%q %q %v", cmd, intent, err)
	}
	for _, bad := range [][]string{nil, {"blog_data"}, {"blog_cache"}, {"nope"}, {"lonely", "blog_data"}, {"-f"}, make([]string, 101)} {
		if cmd, _, err := RemoveVolumesCommand(list, bad); err == nil {
			t.Errorf("%v 不该通过：%s", bad, cmd)
		}
	}
	if l := ParseVolumes("Cannot connect to the Docker daemon\n"); l == nil || len(l) != 0 {
		t.Errorf("Docker 没在跑：%+v", l)
	}
}

func TestVolumeSizes(t *testing.T) {
	got := ParseVolumeSizes(`WARNING: something
[{"Name":"a","Size":"12.58MB"},{"Name":"b","Size":"0B"},{"Name":"nfs","Size":"N/A"}]`)
	if len(got) != 2 || got["a"] != 12580000 || got["b"] != 0 {
		t.Errorf("大小：%+v", got)
	}
	if got = ParseVolumeSizes("Terminated"); got == nil || len(got) != 0 {
		t.Errorf("限时没算完：%+v", got)
	}
}
