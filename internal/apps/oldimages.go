package apps

import (
	"errors"
	"regexp"
	"sort"
	"strings"
)

// 应用更新后删除旧镜像：更新前先用只读查询读出实例各容器实际用的镜像（compose 里写的名称:标签和镜像编号），
// 再按新的 compose 算出要删的，拼在更新命令的最后（新容器起来之后才删，删不掉不算失败）。
// 要删的镜像是明文写进命令的，审批时看得到，也在摘要里。

// ImageInUse 是更新前一个容器实际用的镜像。
type ImageInUse struct {
	Ref string // compose 里写的镜像（容器的 Config.Image）
	ID  string // 镜像编号（sha256:…）
}

var (
	containerNameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)
	imageIDRe       = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	removeImageRe   = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_./:-]{0,254}$`)
	composeImageRe  = regexp.MustCompile(`(?m)^\s*image:\s*"?([^"\s]+)"?\s*$`)
)

// ImagesInUseCommand 是读这些容器所用镜像的只读查询，每个容器输出一行“名称:标签 镜像编号”。
func ImagesInUseCommand(containers []string) (string, error) {
	if len(containers) == 0 {
		return "", errors.New("没有容器")
	}
	for _, c := range containers {
		if !containerNameRe.MatchString(c) {
			return "", errors.New("容器名不合法")
		}
	}
	return "docker inspect --type container -f '{{.Config.Image}} {{.Image}}' " + strings.Join(containers, " "), nil
}

// ParseImagesInUse 解析 ImagesInUseCommand 的输出；看不懂的行跳过。
func ParseImagesInUse(out string) []ImageInUse {
	var list []ImageInUse
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && removeImageRe.MatchString(f[0]) && imageIDRe.MatchString(f[1]) {
			list = append(list, ImageInUse{Ref: f[0], ID: f[1]})
		}
	}
	return list
}

// normImage 把镜像名规范成同一种写法（redis:7 和 docker.io/library/redis:7 是同一个）；解析不了就原样比较。
func normImage(s string) string {
	if r, err := ParseImage(s); err == nil {
		if r.Registry == "docker.io" || r.Registry == "index.docker.io" {
			r.Registry = "registry-1.docker.io"
		}
		return r.Registry + "/" + r.Repo + ":" + r.Tag
	}
	return s
}

// OldImages 算出更新后要删的旧镜像：新 compose 里已经不用的标签删标签；
// 同一个标签重新拉取的，旧镜像已经没有标签，按编号删（没拉到新的时它还被新容器用着，Docker 会拒绝，不影响更新）。
func OldImages(old []ImageInUse, compose string) []string {
	keep := map[string]bool{}
	for _, m := range composeImageRe.FindAllStringSubmatch(compose, -1) {
		keep[normImage(m[1])] = true
	}
	seen := map[string]bool{}
	var out []string
	for _, o := range old {
		x := o.Ref
		if keep[normImage(o.Ref)] {
			x = o.ID
		}
		if !seen[x] && (imageIDRe.MatchString(x) || removeImageRe.MatchString(x)) {
			seen[x] = true
			out = append(out, x)
		}
	}
	sort.Strings(out)
	return out
}

// removeImagesSuffix 是拼在命令最后的删除：新容器起来之后才执行；旧镜像还被别的容器用着时 Docker 会拒绝，这不算失败。
func removeImagesSuffix(imgs []string) string {
	if len(imgs) == 0 {
		return ""
	}
	return " && { docker rmi " + strings.Join(imgs, " ") + " || true; }"
}

// PlanUpdateRemoveOld 和 PlanUpdate 一样，另外在更新成功后删除旧镜像（只对容器应用；old 是更新前各容器实际用的镜像）。
// upstream 是要换到的上游新标签（见 Registry.UpstreamTags），为空时只更新到目录里的版本。
func (a *App) PlanUpdateRemoveOld(rec Record, version string, upstream map[string]string, old []ImageInUse) (*Install, error) {
	return a.planUpdate(rec, version, upstream, old)
}
