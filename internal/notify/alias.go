package notify

import "strings"

// 通知里的主机名在这里统一换成对外显示的名字，发通知的各处都只写真名。
// 只有登录来源后面带的主机名例外：它夹在一段文字里，由网关先换好（loginViews）。
// 换名放在去重、挑渠道之后：这些和链接一样按真名来。

const (
	hostField   = "主机"
	failedField = "失败的主机"
)

// named 把一条通知里的主机名（标题里的 {host}、“主机”和“失败的主机”两栏）换成别名；没设过别名的不变。
// 等人批准的写成“别名（真名）”：批准的人要认得清是哪一台。
func (h *Hub) named(lang string, m Message) Message {
	if h.Aliases == nil {
		return m
	}
	show := h.Aliases.Show
	if m.Event == "approval.pending" {
		show = func(host string) string { return h.Aliases.Full(lang, host) }
	}
	args := append([]any(nil), m.Title.Args...)
	for i := 0; i+1 < len(args); i += 2 {
		if host, ok := args[i+1].(string); ok && args[i] == "host" {
			args[i+1] = show(host)
		}
	}
	m.Title.Args = args
	fields := append([]Field(nil), m.Fields...)
	for i, f := range fields {
		if f.Name.Key != hostField && f.Name.Key != failedField {
			continue
		}
		list, more, cut := strings.Cut(f.Value, " … ") // 主机太多时后面跟着“ … (+3)”，见 hostList
		hosts := strings.Split(list, ", ")
		for j, host := range hosts {
			hosts[j] = show(host)
		}
		fields[i].Value = strings.Join(hosts, ", ")
		if cut {
			fields[i].Value += " … " + more
		}
	}
	m.Fields = fields
	return m
}
