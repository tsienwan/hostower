package apps

import (
	"context"
	"crypto/sha256"
	"fmt"
	"maps"
	"strings"

	"gopkg.in/yaml.v3"
)

// 上游新标签：容器应用的镜像用的是固定版本标签（比如 v1.0.3），上游在同一大版本里发了新版本（v1.0.4）、
// 目录还没收录时，更新可以直接换成新标签。换过的标签记在实例的 app.json 里（Record.Tags），
// 之后改设置、迁移都沿用；目录收录了同样新或更新的版本以后，下次更新或改设置时去掉，回到按目录走。
// 跨大版本的新版本不会这样换（可能有不兼容的改动），只提示。

// deployment 是一个实例在主机上的 Compose 文件摘要和各容器实际使用的镜像。
type deployment struct {
	sum    string
	images map[string]string
}

// EffectiveRecord 只供展示和判断版本。先按上游标签更新过，目录后来才收录时，
// 如果更新会生成完全相同的部署，就按目录版本检查后续更新。操作仍用原记录做并发校验。
func (a *App) EffectiveRecord(rec Record) Record {
	if rec.deployed == nil || rec.App != a.Name || rec.Type != TypeCompose || a.Type != rec.Type ||
		rec.MovedTo != "" || len(rec.Tags) == 0 || a.UpgradeBlocked(rec.Version) {
		return rec
	}
	// 只认同一大版本内新收录的首版清单，保留单独的清单修订、跨大版本升级。
	from, _, _ := strings.Cut(rec.Version, "-")
	base := strings.TrimSuffix(a.Version, "-1")
	old, ok1 := parseSemverTag(from)
	next, ok2 := parseSemverTag(base)
	if !ok1 || !ok2 || old.major != next.major || !old.less(next) {
		return rec
	}
	tags := a.keepTags(rec.Tags)
	covered := false
	for _, img := range a.Images() {
		name, tag := splitImage(img)
		if strings.TrimPrefix(tag, "v") == base && (rec.Tags[name] == tag || tags[name] != "") {
			covered = true
			break
		}
	}
	if !covered {
		return rec
	}
	values, err := a.Values(rec.Params)
	if err != nil || !maps.Equal(values, rec.Params) {
		return rec
	}
	p, err := a.planCompose(rec, values, nil, true, tags, nil)
	if err != nil || !rec.deployed.matches(p.Compose) {
		return rec
	}
	rec.Version, rec.Tags = a.Version, tags
	return rec
}

// 有些安装命令先写配置再拉镜像，拉取失败时文件已经是新的，容器却还在用旧镜像。
// 按容器名逐一核对，不能只看主机上拉取过哪些镜像。
func (d *deployment) matches(compose string) bool {
	if fmt.Sprintf("%x", sha256.Sum256([]byte(compose))) != d.sum {
		return false
	}
	var doc struct {
		Services map[string]struct {
			Name  string `yaml:"container_name"`
			Image string `yaml:"image"`
		}
	}
	if yaml.Unmarshal([]byte(compose), &doc) != nil || len(doc.Services) == 0 || len(doc.Services) != len(d.images) {
		return false
	}
	for _, svc := range doc.Services {
		if normImage(d.images[svc.Name]) != normImage(svc.Image) {
			return false
		}
	}
	return true
}

// ImageVersions 仅用于展示。主镜像必须能和清单版本、同一次查询的容器一一对应。
// 多个可升级镜像、滚动标签或缺少镜像信息时，保留清单原值，不能猜哪个是应用版本。
func (a *App) ImageVersions(inst Installed, update, newer string) (current, target string) {
	if inst.Type != TypeCompose || a.Type != inst.Type || a.Name != inst.App {
		return "", ""
	}
	var primary string
	for _, img := range a.Images() {
		_, tag := splitImage(img)
		if _, ok := parseSemverTag(tag); !ok {
			continue
		}
		if primary != "" {
			return "", ""
		}
		primary = img
	}
	repo, tag := splitImage(primary)
	base, _, _ := strings.Cut(a.Version, "-")
	if primary == "" || strings.TrimPrefix(tag, "v") != base {
		return "", ""
	}
	want, _ := splitImage(normImage(primary))
	for _, c := range inst.Containers {
		name, actual := splitImage(normImage(c.image))
		if name != want {
			continue
		}
		if _, ok := parseSemverTag(actual); !ok || current != "" && current != actual {
			return "", ""
		}
		current = actual
	}
	if current == "" {
		return "", ""
	}
	if update != "" {
		// 清单升级会沿用更高的上游标签，不能预告降级。
		target = tag
		if kept := a.keepTags(inst.Tags)[repo]; kept != "" {
			target = kept
		}
	} else {
		target = newer
	}
	return strings.TrimPrefix(current, "v"), strings.TrimPrefix(target, "v")
}

// splitImage 把镜像拆成镜像名和标签。
func splitImage(img string) (name, tag string) {
	i := strings.LastIndex(img, ":")
	if i <= 0 || strings.Contains(img[i:], "/") {
		return img, ""
	}
	return img[:i], img[i+1:]
}

// withTag 把镜像换成 tags 里给这个镜像名记的标签；没有记的原样返回。
func withTag(img string, tags map[string]string) string {
	name, _ := splitImage(img)
	if t, ok := tags[name]; ok && t != "" {
		return name + ":" + t
	}
	return img
}

// ImagesFor 是一个实例实际用的镜像：目录里的镜像，按实例记下的上游新标签替换。
func (a *App) ImagesFor(rec Record) []string {
	imgs := a.Images()
	out := imgs[:0]
	for _, img := range imgs {
		if a.Name == "aleph" && !hasCreatorBrowser(rec) && strings.HasPrefix(img, "ghcr.io/tsienwan/hostower:aleph-browser-") {
			continue
		}
		out = append(out, withTag(img, rec.Tags))
	}
	return out
}

// keepTags 只留下还需要的上游新标签：目录里有这个镜像、两边都是 x.y.z 写法、同一个大版本、而且比目录里的新。
// 目录已经收录了同样新或更新的版本、镜像不在目录里了、或者写法对不上的，都去掉（回到目录里的标签）。
func (a *App) keepTags(tags map[string]string) map[string]string {
	if len(tags) == 0 {
		return nil
	}
	out := map[string]string{}
	for _, img := range a.Images() {
		name, tag := splitImage(img)
		t, ok := tags[name]
		if !ok {
			continue
		}
		cv, ok1 := parseSemverTag(tag)
		nv, ok2 := parseSemverTag(t)
		if ok1 && ok2 && nv.prefix == cv.prefix && nv.major == cv.major && nv.dated() == cv.dated() && cv.less(nv) {
			out[name] = t
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// UpstreamTags 查一个实例用的镜像在上游同一大版本里有没有更新的版本：返回 镜像名 → 新标签。
// 只看固定版本标签（x.y.z 写法）；预发布版本、跨大版本的不算。部分查询失败时也返回第一个错误。
func (r *Registry) UpstreamTags(ctx context.Context, images []string) (map[string]string, error) {
	out := map[string]string{}
	var firstErr error
	for _, img := range images {
		name, tag := splitImage(img)
		if _, ok := parseSemverTag(tag); !ok {
			continue
		}
		tags, err := r.Tags(ctx, img)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if same, _ := NewerTags(tag, tags); same != "" {
			out[name] = same
		}
	}
	if len(out) == 0 {
		return nil, firstErr
	}
	return out, firstErr
}
