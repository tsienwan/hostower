package gateway

import (
	"cmp"
	"context"
	"slices"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/kernel"
)

// 资源连接按主机、容器、助手定位，不能用聊天的 peerKey 合并同一主机上的多个默认助手。
// 字段逐项挑选，不把工作目录、应用参数、凭据引用或模型配置交给会话令牌。
type linkResourceTarget struct {
	Host     string `json:"host"`
	Alias    string `json:"alias,omitempty"`
	Instance string `json:"instance"`
	Profile  string `json:"profile"`
	Name     string `json:"name"`
	Face     string `json:"face,omitempty"`
	Online   bool   `json:"online"`
	Binding  string `json:"binding,omitempty"` // 绑定编号的 SHA-256 摘要，只供直连助手匹配头像
}

type linkResourceBox struct {
	online  bool
	binding string
}

// 复用同一轮安装清单，只有两端的记录完全一致才附带摘要。单边残留、
// 迁移中的实例或暂时离线的主机不参与匹配，不拿名称或地址猜测归属。
func linkResourceBoxes(records []hostApps) map[appTarget]linkResourceBox {
	boxes := map[appTarget]linkResourceBox{}
	aleph := map[apps.HermesBinding]bool{}
	for _, h := range records {
		if h.Error != "" {
			continue
		}
		for i := range h.Installed {
			x := &h.Installed[i]
			if x.Known && x.App == "aleph" && x.BindingFingerprint(h.Host) != "" {
				aleph[*x.Binding] = true
			}
		}
	}
	for _, h := range records {
		if h.Error != "" {
			continue
		}
		for i := range h.Installed {
			x := &h.Installed[i]
			if !managedHermes(x) {
				continue
			}
			box := linkResourceBox{online: usableHermes(x)}
			if box.online && x.Binding != nil && aleph[*x.Binding] {
				box.binding = x.BindingFingerprint(h.Host)
			}
			boxes[appTarget{h.Host, x.Instance}] = box
		}
	}
	return boxes
}

func managedHermes(x *installedView) bool {
	return x != nil && x.Known && x.Type == apps.TypeCompose && isHermes(x) && apps.InstanceRe.MatchString(x.Instance)
}

// Hermes 的单服务容器和实例同名，不能把同一项目里的别的运行中容器当成它。
func usableHermes(x *installedView) bool {
	return managedHermes(x) && len(x.Containers) == 1 && x.Containers[0].Name == x.Instance &&
		running(x) && !searchUnready.MatchString(x.Containers[0].Status)
}

func (s *Server) linkResourceTargets(agents []linkAgent, boxes map[appTarget]linkResourceBox) []linkResourceTarget {
	status, inv := s.mcpStatus(), s.Kernel.Inventory()
	out := make([]linkResourceTarget, 0, len(boxes))
	defaults := make(map[appTarget]int, len(boxes))
	for t, box := range boxes {
		if _, ok := inv.Host(t.Host); !ok {
			continue
		}
		st := status[t.Host]
		defaults[t] = len(out)
		target := linkResourceTarget{Host: t.Host, Alias: s.Aliases.Of(t.Host), Instance: t.Instance, Name: "Hermes", Online: box.online && (!st.Known || st.Online)}
		if target.Online {
			target.Binding = box.binding
		}
		out = append(out, target)
	}
	// 聊天名单只含已建成的智能体。默认卡片可能属于另一容器，甚至是宿主机版，不能串用名称。
	for _, g := range agents {
		if g.Kind != "hermes" || g.peer.Container == "" {
			continue
		}
		i, ok := defaults[appTarget{Host: g.Host, Instance: g.peer.Container}]
		if !ok {
			continue
		}
		if g.Profile == "" {
			out[i].Name = cmp.Or(g.Name, out[i].Name)
		} else if g.Profile != "default" && profileRe.MatchString(g.Profile) {
			t := out[i]
			t.Profile, t.Name, t.Face = g.Profile, g.Name, g.Face
			out = append(out, t)
		}
	}
	slices.SortFunc(out, func(a, b linkResourceTarget) int {
		return cmp.Or(cmp.Compare(a.Host, b.Host), cmp.Compare(a.Instance, b.Instance), cmp.Compare(a.Profile, b.Profile))
	})
	return out
}

// 显式选择时只查目标主机。列表里缓存的名称和状态不能用作新建依据。
func (s *Server) linkHermesOnline(ctx context.Context, a kernel.Actor, host, instance string) bool {
	if _, ok := s.Kernel.Inventory().Host(host); !ok || !apps.InstanceRe.MatchString(instance) {
		return false
	}
	if st := s.mcpStatus()[host]; st.Known && !st.Online {
		return false
	}
	ha := s.installedRecords(ctx, a, []string{host})[0]
	return ha.Error == "" && usableHermes(findInstalled(ha, instance))
}
