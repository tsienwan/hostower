package apps

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/tsienwan/hostower/internal/diskuse"
	"github.com/tsienwan/hostower/internal/snippet"
)

// 容器页的“数据卷”：每个卷什么时候建的、哪些容器在用、属于哪个应用；没人用的可以删（docker volume rm，L2）。

// VolumesCommand 是只读查询：每个卷的详情、每个容器挂了哪些卷，以及面板装过的应用（还装着的，和卸载后留着数据的）。
const VolumesCommand = `docker volume ls -q | xargs -r docker volume inspect --format 'volume {{json .}}'; ` +
	`docker ps -a --no-trunc --format 'container {{.Names}}|{{.State}}|{{.Mounts}}'; ` +
	`for f in ~/.hostower/apps/*/app.json ~/.hostower/apps/*/removed.json; do if [ -f "$f" ]; then echo "app $f"; fi; done`

// VolumeSizesCommand 查每个卷多大。Docker 要把每个卷数一遍，数据多时很慢，所以单独查、限时。
const VolumeSizesCommand = `timeout 25 docker system df -v --format '{{json .Volumes}}'`

// VolumeUser 是一个挂着这个卷的容器。
type VolumeUser struct {
	Name    string `json:"name"`
	Running bool   `json:"running"`
}

// Volume 是一个数据卷。
type Volume struct {
	Name      string `json:"name"`
	Anonymous bool   `json:"anonymous,omitempty"` // 没起名字，随容器一起建的
	Driver    string `json:"driver"`
	// Device 是卷实际指向的地方（NFS、另一个目录）；普通的本地卷没有。
	Device string `json:"device,omitempty"`
	// Created 是创建时间（Unix 秒）；有的驱动不报。
	Created int64        `json:"created,omitempty"`
	Project string       `json:"project,omitempty"` // Compose 项目名
	App     string       `json:"app,omitempty"`     // installed：属于还装着的应用；removed：应用卸载后留下的数据
	UsedBy  []VolumeUser `json:"usedBy"`
}

var (
	anonRe    = regexp.MustCompile(`^[0-9a-f]{64}$`)
	appFileRe = regexp.MustCompile(`/apps/([a-z0-9][a-z0-9-]*)/(app|removed)\.json$`)
)

// ParseVolumes 解析 VolumesCommand 的输出。
func ParseVolumes(out string) []Volume {
	list := []Volume{}
	users, state := map[string][]VolumeUser{}, map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		k, v, _ := strings.Cut(strings.TrimRight(l, "\r"), " ")
		switch k {
		case "volume":
			var x struct {
				Name, Driver, CreatedAt string
				Labels, Options         map[string]string
			}
			if json.Unmarshal([]byte(v), &x) != nil || !volumeNameRe.MatchString(x.Name) {
				continue
			}
			vol := Volume{Name: x.Name, Driver: x.Driver, Device: x.Options["device"], Project: x.Labels[composeProject], Anonymous: anonRe.MatchString(x.Name)}
			if t, err := time.Parse(time.RFC3339, x.CreatedAt); err == nil {
				vol.Created = t.Unix()
			}
			list = append(list, vol)
		case "container":
			f := strings.SplitN(v, "|", 3)
			if len(f) < 3 {
				continue
			}
			for _, m := range strings.Split(f[2], ",") {
				users[m] = append(users[m], VolumeUser{Name: f[0], Running: f[1] == "running"})
			}
		case "app":
			// 同一个名字卸载后又装过时两个文件都在：以还装着的为准。
			if m := appFileRe.FindStringSubmatch(v); m != nil && state[m[1]] != "installed" {
				state[m[1]] = map[string]string{"app": "installed", "removed": "removed"}[m[2]]
			}
		}
	}
	for i := range list {
		v := &list[i]
		v.UsedBy = append([]VolumeUser{}, users[v.Name]...)
		if v.Project != "" {
			v.App = state[v.Project]
		}
	}
	// 起了名字的在前，匿名的在后；同类按名字。
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Anonymous != list[j].Anonymous {
			return list[j].Anonymous
		}
		return list[i].Name < list[j].Name
	})
	return list
}

// ParseVolumeSizes 解析 VolumeSizesCommand 的输出，返回每个卷的字节数；查不到大小的（远程的卷）不在里面。
func ParseVolumeSizes(out string) map[string]int64 {
	sizes := map[string]int64{}
	var list []struct{ Name, Size string }
	if i := strings.Index(out, "["); i < 0 || json.Unmarshal([]byte(out[i:]), &list) != nil {
		return sizes
	}
	for _, v := range list {
		if v.Size != "" && v.Size != "N/A" {
			sizes[v.Name] = diskuse.DockerSize(v.Size)
		}
	}
	return sizes
}

// RemoveVolumesCommand 拼出删除数据卷的命令。只删主机上确实有、没有容器在用、也不属于还装着的应用的卷；
// 提交之后又被用上的，Docker 自己会拒绝。
func RemoveVolumesCommand(list []Volume, names []string) (cmd, intent string, err error) {
	if len(names) == 0 || len(names) > 100 {
		return "", "", errors.New("一次删除 1 到 100 个数据卷")
	}
	byName := map[string]Volume{}
	for _, v := range list {
		byName[v.Name] = v
	}
	seen := map[string]bool{}
	var quoted, shown []string
	for _, n := range names {
		v, ok := byName[n]
		switch {
		case !ok:
			return "", "", fmt.Errorf("主机上没有数据卷 %s", n)
		case len(v.UsedBy) > 0:
			return "", "", fmt.Errorf("数据卷 %s 正在被容器 %s 使用", n, v.UsedBy[0].Name)
		case v.App == "installed":
			return "", "", fmt.Errorf("数据卷 %s 属于应用 %s：要连数据一起删，在“应用”页卸载并删除数据", n, v.Project)
		}
		if !seen[n] {
			seen[n] = true
			quoted = append(quoted, snippet.Quote(n))
			if v.Anonymous {
				n = n[:12] // 标题里写短一点，命令里是全名
			}
			shown = append(shown, n)
		}
	}
	intent = "删除数据卷 " + shown[0]
	if len(shown) > 1 {
		first := strings.Join(shown[:min(len(shown), 6)], " ")
		if len(shown) > 6 {
			first += " …"
		}
		intent = fmt.Sprintf("删除 %d 个数据卷：%s", len(shown), first)
	}
	return "docker volume rm " + strings.Join(quoted, " "), intent, nil
}
