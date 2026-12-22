package executor

import (
	"fmt"
	"strings"
	"time"

	"github.com/tsienwan/hostower/internal/apps"
)

// 模拟主机的数据卷：在用的、没人用的、匿名的、应用卸载后留下的；删掉的不再出现。

type simVolume struct {
	name, project, device, size string
	users                       []string
	days                        int // 多少天前建的
}

func (sh *simHost) volumes() []simVolume {
	l := []simVolume{
		{name: "stack_cache-data", project: "stack", size: "186.4MB", users: []string{"stack-cache-1"}, days: 77},
		{name: "stack_uploads", project: "stack", size: "2.31GB", users: []string{"stack-app-1", "stack-web-1"}, days: 77},
		{name: "old-blog_db", project: "old-blog", size: "412.7MB", days: 211},
		{name: "gitea_data", project: "gitea", size: "1.08GB", days: 134},
		{name: "media", device: ":/export/media", size: "N/A", users: []string{"stack-app-1"}, days: 40},
		{name: "5f0c2d9be1a7436f8f0de5b1c94a70d2e6b8135fa9c0d7e24b61f3a85c9d0e17", size: "48.2MB", days: 63},
		{name: "b80e6f1d2c3a49578e6d0fb1a2c4e5967d8f90b1a3c5e7092b4d6f8091a3c5e7", size: "0B", days: 12},
	}
	for _, n := range sortedNames(sh.apps) {
		a := sh.apps[n]
		v := simVolume{name: n + "_data", project: n, size: "96.5MB", days: 3}
		for _, svc := range a.services {
			c := n
			if len(a.services) > 1 {
				c = n + "-" + svc
			}
			v.users = append(v.users, c)
		}
		l = append(l, v)
	}
	out := l[:0]
	for _, v := range l {
		if !sh.removedVolumes[v.name] {
			out = append(out, v)
		}
	}
	return out
}

func (sh *simHost) volumeCommand(cmd string) ([]string, int, bool) {
	switch {
	case cmd == apps.VolumesCommand:
		var out []string
		mounts := map[string][]string{}
		var ctrs []string
		for _, v := range sh.volumes() {
			opts := "null"
			if v.device != "" {
				opts = fmt.Sprintf(`{"type":"nfs","o":"addr=192.0.2.60,rw","device":%q}`, v.device)
			}
			labels := "null"
			if v.project != "" {
				labels = fmt.Sprintf(`{"com.docker.compose.project":%q}`, v.project)
			}
			out = append(out, fmt.Sprintf(`volume {"CreatedAt":%q,"Driver":"local","Labels":%s,"Mountpoint":"/var/lib/docker/volumes/%s/_data","Name":%q,"Options":%s,"Scope":"local"}`,
				time.Now().AddDate(0, 0, -v.days).UTC().Format(time.RFC3339), labels, v.name, v.name, opts))
			for _, u := range v.users {
				if mounts[u] == nil {
					ctrs = append(ctrs, u)
				}
				mounts[u] = append(mounts[u], v.name)
			}
		}
		for _, c := range ctrs {
			state := "running"
			if sh.stopped[c] {
				state = "exited"
			}
			out = append(out, "container "+c+"|"+state+"|"+strings.Join(mounts[c], ","))
		}
		for _, n := range sortedNames(sh.apps) {
			out = append(out, "app /home/ops/.hostower/apps/"+n+"/app.json")
		}
		return []string{strings.Join(append(out, "app /home/ops/.hostower/apps/gitea/removed.json"), "\n")}, 0, true
	case cmd == apps.VolumeSizesCommand:
		var l []string
		for _, v := range sh.volumes() {
			l = append(l, fmt.Sprintf(`{"Name":%q,"Size":%q,"Links":"%d"}`, v.name, v.size, len(v.users)))
		}
		return []string{"[" + strings.Join(l, ",") + "]"}, 0, true
	}
	if names, ok := strings.CutPrefix(cmd, "docker volume rm "); ok {
		var out []string
		for _, n := range strings.Fields(names) {
			if sh.removedVolumes == nil {
				sh.removedVolumes = map[string]bool{}
			}
			sh.removedVolumes[n] = true
			out = append(out, n)
		}
		return out, 0, true
	}
	return nil, 0, false
}
