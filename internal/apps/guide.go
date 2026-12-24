package apps

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"text/template"
)

// 上手指南：应用装好以后，页面上直接告诉人“从哪里打开、初始账号是什么、接下来做哪几步”，
// 不用再登录主机翻日志。指南写在清单的 guide 里，和清单一起随版本发布。
//
// 有些应用的初始账号是第一次启动时随机生成、只在日志里出现一次的（比如 3x-ui）：
// 清单里可以给一条只读命令（reveal），页面上点一下就由内核的只读查询去读。
// 这条命令和别的查询一样要过判级，不是 L0 就拒绝（测试里也锁住每个内置应用的 reveal 都是 L0）。

// Guide 是清单里的上手指南。文字里可以引用安装参数（{{ .port }}）和实例名（{{ .instance }}）；
// 用反引号括起来的部分（命令、用户名、地址）页面上显示成代码，旁边带复制按钮。
type Guide struct {
	Open    []GuideLink  `yaml:"open"`
	Account string       `yaml:"account"`
	Steps   []string     `yaml:"steps"`
	Reveal  *GuideReveal `yaml:"reveal"`
	// Private 表示这个应用不适合对公网开放（里面是私人内容，又不限制试密码的次数）：面板不提示改成 0.0.0.0、
	// 配公网域名或放行端口，也不能监听在 0.0.0.0、不能一键公开到另一台主机的域名上；怎么打开写在步骤里。
	Private bool `yaml:"private"`
}

// GuideLink 是一个访问入口。
type GuideLink struct {
	Title  string `yaml:"title"`
	Scheme string `yaml:"scheme"` // http（默认）| https
	Port   string `yaml:"port"`   // 可以引用参数
	Path   string `yaml:"path"`
	// Bind 是监听地址（一般写 {{ .bind }}）；渲染出来是 127.0.0.1 时，页面提示只能在主机本机访问。
	Bind string `yaml:"bind"`
	// Panel 表示这是应用的网页面板：“已安装”列表上的“打开面板”按钮打开它。一个应用最多一个。
	Panel bool `yaml:"panel"`
	// InApp 说明端口或路径是在应用自己的页面里改的（Hostower 看不到）：页面提示改过以后在“面板地址”里填上。
	InApp string `yaml:"inApp"`
	// If 是可选的条件（比如 {{ eq .webapp "on" }}）：渲染出来不是 true 时不显示这个入口，用于安装时可以不开的端口。
	If string `yaml:"if"`
}

// GuideReveal 是一条从主机上读初始账号的只读命令。
type GuideReveal struct {
	Title   string `yaml:"title"`
	Command string `yaml:"command"`
	Hint    string `yaml:"hint"`
	// Auto 表示打开指南时就去读一次（读到的是一次性的初始化令牌这类东西，不用让人再点一下）；按钮仍然在，用来重读。
	Auto bool `yaml:"auto"`
	// Fields 从读到的内容里分别取出用户名、密码这类值，页面上一项一行、各自能复制；一项都没取到时显示原文。
	Fields []RevealField `yaml:"fields"`
}

// RevealField 是读到的内容里的一项：正则只能有一个捕获组，取第一处匹配。
type RevealField struct {
	Label   string `yaml:"label"`
	Pattern string `yaml:"pattern"`
}

// FieldValue 是取出来的一项。
type FieldValue struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// GuideView 是按一个实例的参数渲染好的指南，给页面用。
type GuideView struct {
	Open    []OpenView  `json:"open"`
	Account string      `json:"account,omitempty"`
	Steps   []string    `json:"steps"`
	Reveal  *RevealView `json:"reveal,omitempty"`
	// Private 表示不适合对公网开放：页面不提示、也不提供对公网开放的办法。
	Private bool `json:"private,omitempty"`
}

// OpenView 是一个渲染好的访问入口。主机地址由页面按清单里的主机补上。
type OpenView struct {
	Title  string `json:"title"`
	Scheme string `json:"scheme"`
	Port   string `json:"port"`
	Path   string `json:"path"`
	// Local 表示只在主机本机监听：要配反向代理或 SSH 隧道才能从外面打开。
	Local bool `json:"local,omitempty"`
	// Addr 是只监听在一个隧道地址上时的那个地址：浏览器要经隧道用它打开，不能用主机的公网地址。
	Addr string `json:"addr,omitempty"`
	// Panel 表示这是应用的网页面板（“打开面板”按钮用它）。
	Panel bool   `json:"panel,omitempty"`
	InApp string `json:"inApp,omitempty"`
}

// RevealView 是“读取初始账号”按钮上的文字；命令本身不给页面。
type RevealView struct {
	Title string `json:"title"`
	Hint  string `json:"hint,omitempty"`
	Auto  bool   `json:"auto,omitempty"`
}

var guidePathRe = regexp.MustCompile(`^/[A-Za-z0-9._~/-]{0,127}$`)

// guideValues 是渲染指南用的值：实例名加上重新校验过的参数（主机上记的参数不直接信）。
func (a *App) guideValues(rec Record) (map[string]string, error) {
	if !InstanceRe.MatchString(rec.Instance) {
		return nil, errors.New("实例名不合法")
	}
	vals, err := a.Values(rec.Params)
	if err != nil {
		return nil, err
	}
	vals["instance"] = rec.Instance
	return vals, nil
}

func guideText(name, text string, vals map[string]string) (string, error) {
	if !strings.Contains(text, "{{") {
		return text, nil
	}
	tpl, err := template.New(name).Option("missingkey=error").Parse(text)
	if err != nil {
		return "", fmt.Errorf("上手指南的模板：%w", err)
	}
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, vals); err != nil {
		return "", fmt.Errorf("上手指南的模板：%w", err)
	}
	return buf.String(), nil
}

// GuideFor 按一个实例的参数渲染上手指南；清单里没有指南时返回 nil。
func (a *App) GuideFor(rec Record) (*GuideView, error) {
	g := a.Guide
	if g == nil {
		return nil, nil
	}
	vals, err := a.guideValues(rec)
	if err != nil {
		return nil, err
	}
	v := &GuideView{Open: []OpenView{}, Steps: []string{}, Private: g.Private}
	for _, l := range g.Open {
		if l.If != "" {
			on, err := guideText(a.Name, l.If, vals)
			if err != nil {
				return nil, err
			}
			if strings.TrimSpace(on) != "true" {
				continue
			}
		}
		port, err := guideText(a.Name, l.Port, vals)
		if err != nil {
			return nil, err
		}
		bind, err := guideText(a.Name, l.Bind, vals)
		if err != nil {
			return nil, err
		}
		if !validPort(port) {
			return nil, errors.New("上手指南里的端口不合法")
		}
		scheme := l.Scheme
		if scheme == "" {
			scheme = "http"
		}
		path := l.Path
		if path == "" {
			path = "/"
		}
		v.Open = append(v.Open, OpenView{Title: l.Title, Scheme: scheme, Port: port, Path: path,
			Local: bind == "127.0.0.1" || bind == "localhost" || bind == "::1", Addr: tunnelAddr(bind), Panel: l.Panel, InApp: l.InApp})
	}
	if v.Account, err = guideText(a.Name, g.Account, vals); err != nil {
		return nil, err
	}
	for _, s := range g.Steps {
		t, err := guideText(a.Name, s, vals)
		if err != nil {
			return nil, err
		}
		// 步骤里可以用 {{ if }} 按安装参数取舍；整条渲染成空的就不显示。
		if strings.TrimSpace(t) == "" {
			continue
		}
		v.Steps = append(v.Steps, t)
	}
	if g.Reveal != nil {
		hint, err := guideText(a.Name, g.Reveal.Hint, vals)
		if err != nil {
			return nil, err
		}
		v.Reveal = &RevealView{Title: g.Reveal.Title, Hint: hint, Auto: g.Reveal.Auto}
	}
	return v, nil
}

// RevealFields 按清单从读到的内容里取出各项；没取到的项不返回。
func (a *App) RevealFields(out string) []FieldValue {
	vs := []FieldValue{}
	if a.Guide == nil || a.Guide.Reveal == nil {
		return vs
	}
	for _, f := range a.Guide.Reveal.Fields {
		re, err := regexp.Compile(f.Pattern)
		if err != nil {
			continue
		}
		if m := re.FindStringSubmatch(out); len(m) == 2 && strings.TrimSpace(m[1]) != "" {
			vs = append(vs, FieldValue{Label: f.Label, Value: strings.TrimSpace(m[1])})
		}
	}
	return vs
}

// RevealCommand 渲染“读取初始账号”的只读命令。
func (a *App) RevealCommand(rec Record) (string, error) {
	if a.Guide == nil || a.Guide.Reveal == nil {
		return "", errors.New("这个应用没有可以读取的初始信息")
	}
	vals, err := a.guideValues(rec)
	if err != nil {
		return "", err
	}
	return guideText(a.Name, a.Guide.Reveal.Command, vals)
}

// checkGuide 在加载清单时校验指南：按默认参数能渲染出来，入口的端口、路径、协议合法。
func (a *App) checkGuide() error {
	g := a.Guide
	if g == nil {
		return nil
	}
	if len(g.Open) == 0 && g.Account == "" && len(g.Steps) == 0 && g.Reveal == nil {
		return errors.New("上手指南是空的")
	}
	if a.Type != TypeCompose && len(g.Open) > 0 {
		return errors.New("只有容器应用的上手指南能写访问入口")
	}
	panels := 0
	for _, l := range g.Open {
		if l.Panel {
			panels++
		}
		if l.Title == "" || l.Port == "" {
			return errors.New("上手指南的访问入口需要 title 和 port")
		}
		if l.Scheme != "" && l.Scheme != "http" && l.Scheme != "https" {
			return fmt.Errorf("上手指南的协议 %q 不认识", l.Scheme)
		}
		if l.Path != "" && !guidePathRe.MatchString(l.Path) {
			return fmt.Errorf("上手指南的路径 %q 不合法", l.Path)
		}
	}
	if panels > 1 {
		return errors.New("上手指南里最多一个网页面板（panel）")
	}
	if r := g.Reveal; r != nil && (r.Title == "" || strings.TrimSpace(r.Command) == "" || strings.ContainsAny(r.Command, "\n\r")) {
		return errors.New("上手指南的 reveal 需要 title 和单行的 command")
	}
	if g.Reveal != nil {
		for _, f := range g.Reveal.Fields {
			re, err := regexp.Compile(f.Pattern)
			if f.Label == "" || err != nil || re.NumSubexp() != 1 {
				return fmt.Errorf("上手指南的 reveal 字段 %q 需要 label 和只有一个捕获组的正则", f.Label)
			}
		}
	}
	vals := a.defaults()
	for _, p := range a.Params {
		if p.Type == "secret" {
			delete(vals, p.Name)
		}
	}
	rec := Record{Instance: a.Name, Params: vals}
	if _, err := a.GuideFor(rec); err != nil {
		return err
	}
	if g.Reveal != nil {
		if _, err := a.RevealCommand(rec); err != nil {
			return err
		}
	}
	return nil
}

// tunnelAddr：监听地址是一个具体的内网地址时返回它，否则返回空。
func tunnelAddr(bind string) string {
	if bind != "" && bind != BindLocal && bind != BindAll && ValidBind(bind) {
		return bind
	}
	return ""
}
