package apps

import (
	"context"
	"strings"
)

// 上游新标签：容器应用的镜像用的是固定版本标签（比如 v1.0.3），上游在同一大版本里发了新版本（v1.0.4）、
// 目录还没收录时，更新可以直接换成新标签。换过的标签记在实例的 app.json 里（Record.Tags），
// 之后改设置、迁移都沿用；目录收录了同样新或更新的版本以后，下次更新或改设置时去掉，回到按目录走。
// 跨大版本的新版本不会这样换（可能有不兼容的改动），只提示。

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
	for i, img := range imgs {
		imgs[i] = withTag(img, rec.Tags)
	}
	return imgs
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
// 只看固定版本标签（x.y.z 写法）；预发布版本、跨大版本的不算。都查不到时返回第一个错误。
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
	return out, nil
}
