package risk

import (
	"io"
	"path"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// compose 文件只是“写一个文件”，但 docker compose up 会照着它给容器开权限。
// 所以用 heredoc 写进 compose 文件的内容也要判级：能让容器拿到宿主机级权限的设置一律 L2。
// 这里只会加严：认不出、解析不了、看不全的内容都按 L2 处理。

var composeNameRe = regexp.MustCompile(`^(docker-)?compose(\.[a-z0-9_-]+)?\.ya?ml$`)

// isComposeFile 判断一个路径是不是 compose 文件（compose.yaml、docker-compose.yml、compose.prod.yaml……）。
func isComposeFile(p string) bool { return composeNameRe.MatchString(strings.ToLower(path.Base(p))) }

func isYAMLFile(p string) bool {
	p = strings.ToLower(p)
	return strings.HasSuffix(p, ".yaml") || strings.HasSuffix(p, ".yml")
}

var composeKeysRe = regexp.MustCompile(`(?m)^\s*["']?(image|build|provider|extends)["']?\s*:`)

// composeLike 报告一段 YAML 看起来是不是 compose 的内容：文件叫什么名字都能用 docker compose -f 跑起来。
func composeLike(body string) bool {
	return strings.Contains(body, "services") && (composeKeysRe.MatchString(body) || strings.Contains(body, "image:"))
}

// 挂进容器后等同交出宿主机的目录。
var sensitiveMountRes = compileAll(
	`^/$`, `^/(etc|root|boot|proc|sys|dev|usr|bin|sbin|lib|lib32|lib64|run|var/run|var/lib/docker|var/lib/containerd|var/lib/kubelet|var/spool|home)(/|$)`,
	`^/(var|var/lib|opt)$`, `docker\.sock$`, `containerd\.sock$`, `podman\.sock$`, `crio\.sock$`, `^~/?$`, `^~/\.(ssh|aws|kube|docker|gnupg)(/|$)`,
)

// namespace 类设置：值是 host 就和宿主机共用。
var composeHostNS = []string{"network_mode", "pid", "ipc", "uts", "userns_mode", "cgroup"}

var composeHostNSReason = map[string]string{
	"network_mode": "容器直接使用宿主机的网络（能监听主机的任意端口）",
	"pid":          "容器能看到并操作宿主机的进程",
	"ipc":          "容器和宿主机共用进程间通信",
	"uts":          "容器能改宿主机的主机名",
	"userns_mode":  "容器不做用户隔离",
	"cgroup":       "容器和宿主机共用 cgroup",
}

func composeL2(cmd, reason string) Finding {
	return Finding{Command: cmd, Level: L2, Rule: "compose.escape", Reason: reason}
}

const (
	composeUnclear = "安全相关的设置用了变量或无法识别的值，无法静态判定"
	composeOutside = "引用了宿主机上的敏感文件"
)

// ComposeFindings 检查一份 compose 文件的内容，返回会让容器拿到宿主机级权限的设置。
// 没有问题时返回空。只读，不会执行任何东西。
func ComposeFindings(body string) []Finding {
	var out []Finding
	// 一个文件里可以有几份文档（用 --- 隔开），compose 会把它们合在一起。
	dec := yaml.NewDecoder(strings.NewReader(body))
	for i := 0; ; i++ {
		var doc map[string]any
		err := dec.Decode(&doc)
		if err == io.EOF {
			return out
		}
		if err != nil || i > 32 {
			return append(out, composeL2("compose", "compose 文件无法解析，无法判定"))
		}
		out = append(out, composeDocFindings(doc)...)
	}
}

func composeDocFindings(doc map[string]any) []Finding {
	l2 := composeL2
	var out []Finding
	if _, ok := doc["include"]; ok {
		out = append(out, l2("include", "compose 文件引用了别的文件，看不到全部内容"))
	}
	// 命名卷可以绑到宿主机的任意目录；密钥、配置可以是宿主机上的文件；网络可以就是宿主机的网络。
	for name, raw := range children(doc, "volumes") {
		opts, _ := raw["driver_opts"].(map[string]any)
		if d, ok := opts["device"]; ok {
			if s, isStr := d.(string); !isStr || mountRisk(s) != "" {
				out = append(out, l2("volumes."+name, "把宿主机的敏感目录或 Docker 套接字挂进容器（等同 root）"))
			}
		}
	}
	for _, k := range []string{"secrets", "configs"} {
		for name, raw := range children(doc, k) {
			if f, ok := raw["file"]; ok && riskyFile(f) {
				out = append(out, l2(k+"."+name, composeOutside))
			}
		}
	}
	for name, raw := range children(doc, "networks") {
		if n, _ := raw["name"].(string); n == "host" || raw["driver"] == "host" {
			out = append(out, l2("networks."+name, composeHostNSReason["network_mode"]))
		}
	}
	services, _ := doc["services"].(map[string]any)
	if s, ok := doc["services"]; ok && services == nil && s != nil {
		return append(out, l2("services", "compose 文件的格式无法识别"))
	}
	for name, raw := range services {
		svc, ok := raw.(map[string]any)
		if !ok {
			if raw != nil {
				out = append(out, l2(name, "compose 文件的格式无法识别"))
			}
			continue
		}
		at := func(k string) string { return name + "." + k }
		if _, ok := svc["extends"]; ok {
			out = append(out, l2(at("extends"), "compose 文件引用了别的文件，看不到全部内容"))
		}
		switch v := svc["privileged"].(type) {
		case nil:
		case bool:
			if v {
				out = append(out, l2(at("privileged"), "容器以特权模式运行（等同 root）"))
			}
		default:
			out = append(out, l2(at("privileged"), composeUnclear))
		}
		if v, ok := svc["use_api_socket"]; ok && v != false {
			out = append(out, l2(at("use_api_socket"), "把宿主机的敏感目录或 Docker 套接字挂进容器（等同 root）"))
		}
		if _, ok := svc["provider"]; ok {
			out = append(out, l2(at("provider"), "由宿主机上的外部程序来启动，等于在宿主机上执行命令"))
		}
		if v, ok := svc["volumes_from"]; ok && !emptyList(v) {
			out = append(out, l2(at("volumes_from"), "沿用别的容器的挂载，看不到挂了什么"))
		}
		if v, ok := svc["device_cgroup_rules"]; ok && !emptyList(v) {
			out = append(out, l2(at("device_cgroup_rules"), "容器直接访问宿主机设备"))
		}
		if v, ok := svc["env_file"]; ok {
			for _, f := range list(v) {
				if m, ok := f.(map[string]any); ok {
					f = m["path"]
				}
				if riskyFile(f) {
					out = append(out, l2(at("env_file"), composeOutside))
				}
			}
		}
		for _, k := range []string{"post_start", "pre_stop"} {
			for _, h := range list(svc[k]) {
				if m, ok := h.(map[string]any); ok && m["privileged"] != nil && m["privileged"] != false {
					out = append(out, l2(at(k), "容器以特权模式运行（等同 root）"))
				}
			}
		}
		if b, ok := svc["build"].(map[string]any); ok {
			if p, ok := b["privileged"]; ok && p != false {
				out = append(out, l2(at("build.privileged"), "容器以特权模式运行（等同 root）"))
			}
			if v, ok := b["entitlements"]; ok && !emptyList(v) {
				out = append(out, l2(at("build.entitlements"), "容器以特权模式运行（等同 root）"))
			}
		}
		for _, k := range composeHostNS {
			v, ok := svc[k]
			if !ok {
				continue
			}
			s, isStr := v.(string)
			switch {
			case !isStr || strings.Contains(s, "$"):
				out = append(out, l2(at(k), composeUnclear))
			case s == "host":
				out = append(out, l2(at(k)+": host", composeHostNSReason[k]))
			case strings.HasPrefix(s, "container:") || strings.HasPrefix(s, "service:"):
				// 加入别的容器的命名空间：权限不超过那个容器本身。
			}
		}
		if v, ok := svc["cap_add"]; ok && !emptyList(v) {
			out = append(out, l2(at("cap_add"), "给容器增加了内核能力"))
		}
		if v, ok := svc["devices"]; ok && !emptyList(v) {
			out = append(out, l2(at("devices"), "容器直接访问宿主机设备"))
		}
		if v, ok := svc["security_opt"]; ok {
			for _, o := range list(v) {
				s, _ := o.(string)
				if weakSecurityOpt(s) {
					out = append(out, l2(at("security_opt"), "关闭了容器的安全隔离"))
					break
				}
			}
		}
		if v, ok := svc["volumes"]; ok {
			for _, m := range list(v) {
				src, ok := mountSource(m)
				if !ok {
					out = append(out, l2(at("volumes"), "挂载的写法无法识别，无法静态判定"))
				} else if reason := mountRisk(src); reason != "" {
					out = append(out, l2(at("volumes")+" "+src, reason))
				}
			}
		}
	}
	return out
}

// children 取顶层某一段（volumes、secrets……）下面写成映射的条目。
func children(doc map[string]any, key string) map[string]map[string]any {
	m, _ := doc[key].(map[string]any)
	out := map[string]map[string]any{}
	for name, raw := range m {
		if x, ok := raw.(map[string]any); ok {
			out[name] = x
		}
	}
	return out
}

// riskyFile 报告一个引用的文件是不是宿主机上的敏感文件，或者看不出是哪个文件。
func riskyFile(v any) bool {
	s, ok := v.(string)
	return !ok || isSecretPath(path.Clean(s)) || mountRisk(s) != ""
}

func list(v any) []any {
	if l, ok := v.([]any); ok {
		return l
	}
	return []any{v}
}

func emptyList(v any) bool {
	l, ok := v.([]any)
	return v == nil || ok && len(l) == 0
}

// mountSource 取出一条挂载的宿主机一侧：短格式 "src:dst[:mode]"，长格式 {type, source, target}。
// 命名卷和相对路径原样返回。
func mountSource(m any) (string, bool) {
	switch x := m.(type) {
	case string:
		src, _, found := strings.Cut(x, ":")
		if !found {
			return "", true // 只写容器内路径：匿名卷
		}
		return src, true
	case map[string]any:
		if t, _ := x["type"].(string); t != "" && t != "bind" && t != "volume" && t != "tmpfs" && t != "npipe" && t != "cluster" {
			return "", false
		}
		src, _ := x["source"].(string)
		if _, ok := x["source"]; ok && src == "" {
			return "", false
		}
		return src, true
	}
	return "", false
}
