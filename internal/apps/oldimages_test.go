package apps

import (
	"regexp"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/kernel/risk"
)

func TestImagesInUse(t *testing.T) {
	cmd, err := ImagesInUseCommand([]string{"cache-redis-1", "cache-web-1"})
	if err != nil {
		t.Fatal(err)
	}
	if got := risk.New().Classify(cmd).Level; got != risk.L0 {
		t.Errorf("读镜像的查询应是 L0，得到 %s：%s", got, cmd)
	}
	if _, err := ImagesInUseCommand([]string{"x; rm -rf /"}); err == nil {
		t.Error("容器名不合法时应拒绝")
	}
	id := "sha256:" + strings.Repeat("ab", 32)
	got := ParseImagesInUse("redis:7 " + id + "\n乱码\nx;y " + id + "\nredis:7 1234\n")
	if len(got) != 1 || got[0] != (ImageInUse{Ref: "redis:7", ID: id}) {
		t.Errorf("解析结果不对：%+v", got)
	}
}

func TestUpdateRemoveOld(t *testing.T) {
	c := catalog(t)
	r, _ := c.Get("redis")
	rec := Record{App: "redis", Type: TypeCompose, Instance: "cache", Version: "7.4-0", Params: map[string]string{"port": "6380", "bind": "127.0.0.1"}, Envs: []string{"REDIS_PASSWORD"}}
	plain, err := r.PlanUpdate(rec, "")
	if err != nil {
		t.Fatal(err)
	}
	newImg := regexp.MustCompile(`(?m)^\s*image:\s*"?([^"\s]+)"?\s*$`).FindStringSubmatch(plain.Compose)[1]
	idSame, idOld := "sha256:"+strings.Repeat("1", 64), "sha256:"+strings.Repeat("2", 64)
	old := []ImageInUse{
		{Ref: "docker.io/library/" + newImg, ID: idSame}, // 同一个标签重新拉取：按旧编号删
		{Ref: "redis:6.2-alpine", ID: idOld},             // 换了标签：删旧标签
		{Ref: "redis:6.2-alpine", ID: idOld},             // 重复的只删一次
	}
	up, err := r.PlanUpdateRemoveOld(rec, "", nil, old)
	if err != nil {
		t.Fatal(err)
	}
	line := strings.SplitN(up.Command, "\n", 2)[0]
	want := "-p cache pull && docker compose -p cache up -d && { docker rmi redis:6.2-alpine " + idSame + " || true; }"
	if !strings.HasSuffix(line, want) {
		t.Errorf("删除旧镜像要在新容器起来之后、删不掉不算失败：\n%s", line)
	}
	if strings.Contains(line, " "+newImg+" ") || strings.Contains(line, idOld) {
		t.Errorf("不能删新镜像，换了标签的不按编号删：\n%s", line)
	}
	if up.Command[len(line):] != plain.Command[strings.Index(plain.Command, "\n"):] {
		t.Error("除了最后的删除，命令应和普通更新一样")
	}
	if got := risk.New().Classify(up.Command).Level; got != risk.L1 {
		t.Errorf("更新并删除旧镜像应是 L1，得到 %s", got)
	}
	if same, _ := r.PlanUpdateRemoveOld(rec, "", nil, nil); same.Command != plain.Command {
		t.Error("没有旧镜像时命令应和普通更新一样")
	}
}
