// Package apps 是应用市场：一份份声明式的应用清单，以及把清单渲染成安装、卸载命令的逻辑。
//
// 这里不碰主机。渲染出来的命令交给网关，由网关照常走 kernel.SubmitCommand：判级、审批、执行、审计。
// 应用能拿到多大的权限不由清单自报，而由判级引擎看实际写进 compose 文件的内容决定（见 risk.ComposeFindings）。
//
// 主机上的布局：
//
//	~/.hostower/apps/<实例>/compose.yaml  容器应用的 compose 文件
//	~/.hostower/apps/<实例>/.env          应用密钥（只有登录账号可读，内容从标准输入写进去）
//	~/.hostower/apps/<实例>/app.json      装的是哪个应用、哪个版本；“已安装”列表就读它
//	~/.hostower/npm/                      命令行工具（npm 包）装在这里，不用 sudo
//	~/.local/bin/<命令>                    命令行工具的启动脚本
package apps

import (
	"bytes"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"text/template"
	"unicode"

	"gopkg.in/yaml.v3"

	"github.com/tsienwan/hostower/internal/kernel/risk"
	"github.com/tsienwan/hostower/internal/snippet"
)

//go:embed catalog/*.yaml catalog/icons/*.svg
var catalogFS embed.FS

// 应用的种类。
const (
	TypeCompose = "compose" // 用 docker compose 跑的容器应用
	TypeNpm     = "npm"     // 装进当前账号目录的 npm 命令行工具
	TypeScript  = "script"  // 用上游自己的安装脚本装进当前账号目录的命令行工具（脚本固定到一个提交，内容校验过才运行）
	TypeBinary  = "binary"  // 上游发布的单个程序：按平台固定下载地址和 SHA-512，核对后放进 ~/.local/bin
)

// Categories 是应用分类，按显示顺序排列。
var Categories = []string{"AI 工具", "监控", "数据库", "网络", "存储", "运维"}

// Icons 是清单里能用的图标名（前端有对应的图标）。
var Icons = []string{"bot", "sparkles", "activity", "database", "network", "box", "shield", "terminal", "search"}

// App 是一份应用清单。
type App struct {
	APIVersion string `yaml:"apiVersion" json:"-"`
	Kind       string `yaml:"kind" json:"-"`
	Name       string `yaml:"name" json:"name"`
	Version    string `yaml:"version" json:"version"`
	Title      string `yaml:"title" json:"title"`
	Category   string `yaml:"category" json:"category"`
	Icon       string `yaml:"icon" json:"icon"` // 没有官方图标时用的通用图标
	// Logo 是官方图标（catalog/icons/<name>.svg），以 data: 地址给页面显示。
	Logo string `yaml:"-" json:"logo,omitempty"`
	// LogoFill 表示图标自带方形底图：页面上铺满整个方块，不垫白底、不留边。
	LogoFill    bool    `yaml:"logoFill" json:"logoFill,omitempty"`
	Summary     string  `yaml:"summary" json:"summary"`
	Description string  `yaml:"description" json:"description"`
	Preview     bool    `yaml:"preview" json:"preview,omitempty"` // 上游还是预览版
	Type        string  `yaml:"type" json:"type"`
	Params      []Param `yaml:"params" json:"params"`
	Compose     string  `yaml:"compose" json:"-"`
	Npm         *Npm    `yaml:"npm" json:"npm,omitempty"`
	Script      *Script `yaml:"script" json:"script,omitempty"`
	Binary      *Binary `yaml:"binary" json:"binary,omitempty"`
	// SSO 标出统一登录服务（Authelia）：它的“配置”管登录要求、Passkey 和接入的应用，见 sso.go。
	SSO bool `yaml:"sso" json:"sso,omitempty"`
	// Memory 标出长期记忆服务（Hindsight）：“已安装”里的“记忆”管人、密钥和接着的 Hermes，见 memory.go。
	Memory bool `yaml:"memory" json:"memory,omitempty"`
	// Upgrade 是升级说明：可以原地升级的给出提示，不能原地升级的（数据格式不兼容）列在 BlockFrom 里。
	Upgrade *Upgrade `yaml:"upgrade" json:"upgrade,omitempty"`
	// Configure 是 AI 命令行工具的配置方式（API Key、模型供应商、订阅登录），见 ai.go。
	Configure *Configure `yaml:"configure" json:"-"`
	AI        *AIView    `yaml:"-" json:"ai,omitempty"`
	// MCP 表示能在“已安装”里一键接入 Hostower 的 MCP 入口，见 mcp.go。
	MCP   bool   `yaml:"-" json:"mcp,omitempty"`
	Notes string `yaml:"notes" json:"notes,omitempty"`
	// Guide 是装好以后的上手指南（访问入口、初始账号、接下来几步），见 guide.go。
	Guide *Guide `yaml:"guide" json:"-"`
	// Homepage 是项目主页或文档地址，只在页面上给一个链接。
	Homepage string `yaml:"homepage" json:"homepage,omitempty"`
}

// Upgrade 是升级说明。
type Upgrade struct {
	Note string `yaml:"note" json:"note,omitempty"`
	// BlockFrom 是不能原地升级到目录版本的旧版本前缀（例如 PostgreSQL 的 "17-"）：这些实例不提供一键更新。
	BlockFrom []string `yaml:"blockFrom" json:"blockFrom,omitempty"`
}

// UpgradeBlocked 报告从 from 版本能不能原地升级到目录里的版本。
func (a *App) UpgradeBlocked(from string) bool {
	if a.Upgrade == nil || from == a.Version {
		return false
	}
	for _, p := range a.Upgrade.BlockFrom {
		if strings.HasPrefix(from, p) {
			return true
		}
	}
	return false
}

func (a *App) blockedErr(from string) error {
	note := ""
	if a.Upgrade != nil {
		note = a.Upgrade.Note
	}
	return fmt.Errorf("%s 不能从 %s 直接升级到 %s：%s", a.Title, from, a.Version, note)
}

// Npm 描述一个 npm 命令行工具。
type Npm struct {
	Package string   `yaml:"package" json:"package"`
	Version string   `yaml:"version" json:"version"` // 默认装的版本；安装时可以换
	Bins    []string `yaml:"bins" json:"bins"`
	Node    int      `yaml:"node" json:"node"` // 需要的 Node.js 主版本下限
	// 按主版本列出最低的 [主, 次, 补丁]。中间没列出的系列不兼容，最后一项也允许更高的主版本。
	NodeFloors [][3]uint16 `yaml:"node_floors,omitempty" json:"-"`
	MinNpm     uint16      `yaml:"min_npm,omitempty" json:"-"`
}

// Script 描述一个用上游安装脚本装的命令行工具：不是 npm 包、上游只支持自己的安装脚本时用。
// 脚本地址要固定到一个提交，下载后核对 SHA-256 才运行；装哪个版本由 args 里固定的提交决定，所以只能装目录里的版本。
type Script struct {
	URL    string   `yaml:"url" json:"-"`
	SHA256 string   `yaml:"sha256" json:"-"`
	Args   []string `yaml:"args" json:"-"`
	Bins   []string `yaml:"bins" json:"bins"`
	// Home 是装好以后程序所在的目录（相对家目录）：它已经在、而 Hostower 从没在这台主机上装过，就不动它。
	Home string `yaml:"home" json:"home"`
	// Libs 是安装脚本需要的系统运行库（libatomic.so.1 这样的文件名）：缺的时候先提示一句，脚本自己会试着用 sudo 装。
	Libs []string `yaml:"libs" json:"-"`
	// Uninstall 是卸载时交给第一个命令的参数（上游自己的卸载命令）。
	Uninstall []string `yaml:"uninstall" json:"-"`
}

// Binary 描述一个上游直接发布单个程序的命令行工具：每个平台一个固定版本的压缩包（tar.gz 或 zip），地址和 SHA-512 都写在目录里，
// 所以只能装目录里的版本。程序放进 ~/.local/bin/<bins[0]>；上游的程序自己会在后台更新时，那是它自己的行为。
// 清单里有 configure 的（要带访问令牌运行）：程序留在实例目录的 bin 里，~/.local/bin 里放读配置的启动脚本。
type Binary struct {
	Bins []string `yaml:"bins" json:"bins"`
	// Member 是压缩包里那个程序的文件名。
	Member string        `yaml:"member" json:"-"`
	Builds []BinaryBuild `yaml:"builds" json:"-"`
}

// BinaryBuild 是一个平台的发布包。
type BinaryBuild struct {
	// Platform 是 linux-amd64、linux-arm64、linux-amd64-musl、linux-arm64-musl 之一。
	Platform string `yaml:"platform"`
	URL      string `yaml:"url"`
	SHA512   string `yaml:"sha512"`
}

// binaryPlatforms 是 Binary 能写的平台。
var binaryPlatforms = map[string]bool{"linux-amd64": true, "linux-arm64": true, "linux-amd64-musl": true, "linux-arm64-musl": true}

// IsCLI 报告一种应用类型是不是装进当前账号目录的命令行工具（实例名就是应用名，没有容器）。
func IsCLI(typ string) bool { return typ == TypeNpm || typ == TypeScript || typ == TypeBinary }

// OwnUninstall 报告卸载这个应用要不要用它自己的卸载命令（PlanUninstall），而不是通用的 PlanAction。
func (a *App) OwnUninstall() bool { return a.Type == TypeScript || a.Type == TypeBinary }

// Bins 是命令行工具装出来的命令。
func (a *App) Bins() []string {
	switch {
	case a.Npm != nil:
		return a.Npm.Bins
	case a.Script != nil:
		return a.Script.Bins
	case a.Binary != nil:
		return a.Binary.Bins
	}
	return nil
}

// Param 是安装时要填的一项。
type Param struct {
	Name    string `yaml:"name" json:"name"`
	Title   string `yaml:"title" json:"title"`
	Type    string `yaml:"type" json:"type"` // port | string | enum | secret | bind
	Default string `yaml:"default" json:"default,omitempty"`
	Pattern string `yaml:"pattern" json:"-"`
	// Except 只用于 port：容器里已经有别的东西在用、不能再填的端口。
	Except  []string `yaml:"except" json:"-"`
	Options []string `yaml:"options" json:"options,omitempty"`
	Hint    string   `yaml:"hint" json:"hint,omitempty"`
	// Optional 用于 string 和 secret：可以不填。string 不填时值是空的（不按 pattern 校验）；
	// secret 不选时 .env 里没有这个变量，compose 文件里要写好缺省值（${Env:-…}）。
	Optional bool `yaml:"optional" json:"optional,omitempty"`
	// When 写成“参数名=值”：前面那个 enum 参数选了这个值，这一项才用得上，页面上才显示。只影响显示，不影响校验和渲染。
	When string `yaml:"when" json:"when,omitempty"`
	// AltOf 只用于可选的 string：值是一串备用地址（见 altURLs），AltOf 是写在它前面的那个对外地址参数的名字。
	AltOf string `yaml:"altOf" json:"-"`
	// Env 是 secret 写进 .env 的变量名，compose 文件里用 ${Env} 引用它。
	Env string `yaml:"env" json:"env,omitempty"`
	re  *regexp.Regexp
}

var (
	appNameRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,31}$`)
	paramNameRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
	envNameRe   = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,63}$`)
	// InstanceRe 是实例名：也是主机上的目录名和 compose 项目名。
	InstanceRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,30}$`)
	// SecretNameRe 和网关里应用密钥的名字规则一致。
	SecretNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,62}$`)
	npmPkgRe     = regexp.MustCompile(`^(@[a-z0-9][a-z0-9._-]*/)?[a-z0-9][a-z0-9._-]*$`)
	binRe        = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
	// 安装脚本的地址：固定到一个提交的 GitHub 原始文件。参数和目录只能是不需要引号的写法。
	scriptURLRe  = regexp.MustCompile(`^https://raw\.githubusercontent\.com/[A-Za-z0-9._-]+/[A-Za-z0-9._-]+/[0-9a-f]{40}/[A-Za-z0-9._/-]+$`)
	scriptArgRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._=-]*$|^--[a-z][a-z0-9-]*$`)
	scriptHomeRe = regexp.MustCompile(`^\.?[A-Za-z0-9_-]+(/[A-Za-z0-9._-]+)*$`)
	sha256Re     = regexp.MustCompile(`^[0-9a-f]{64}$`)
	sha512Re     = regexp.MustCompile(`^[0-9a-f]{128}$`)
	// 单个程序的发布包：https 地址、tar.gz 或 zip，只能是不需要引号的写法。
	binaryURLRe    = regexp.MustCompile(`^https://[A-Za-z0-9.-]+/[A-Za-z0-9._/-]+\.(tar\.gz|zip)$`)
	binaryMemberRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	scriptLibRe    = regexp.MustCompile(`^lib[a-z0-9_+-]+\.so(\.[0-9]+)*$`)
	// VersionRe 是 npm 工具能换成的版本：具体版本号或 latest。
	VersionRe  = regexp.MustCompile(`^(latest|[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?)$`)
	homepageRe = regexp.MustCompile(`^https://[A-Za-z0-9.-]+(/[A-Za-z0-9._~/#-]*)?$`)
	// 镜像必须带明确的标签：不接受隐含的 latest。
	imageTagRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._/-]*:[A-Za-z0-9._-]+$`)
)

// Catalog 是内置的应用目录，随版本发布（被发布签名覆盖）。
type Catalog struct {
	apps []*App
	by   map[string]*App
}

// Builtin 读出编进可执行文件的应用目录。清单有错就是发布前的 bug，测试会拦住。
func Builtin() (*Catalog, error) {
	c := &Catalog{by: map[string]*App{}}
	files, _ := fs.Glob(catalogFS, "catalog/*.yaml")
	for _, f := range files {
		data, err := catalogFS.ReadFile(f)
		if err != nil {
			return nil, err
		}
		a, err := Parse(data)
		if err != nil {
			return nil, fmt.Errorf("%s：%w", f, err)
		}
		if svg, err := catalogFS.ReadFile("catalog/icons/" + a.Name + ".svg"); err == nil {
			if err := checkSVG(svg); err != nil {
				return nil, fmt.Errorf("%s 的图标：%w", a.Name, err)
			}
			a.Logo = "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(svg)
		}
		a.AI = a.aiView()
		a.MCP = a.MCPCapable()
		if c.by[a.Name] != nil {
			return nil, fmt.Errorf("%s：应用 %s 重复", f, a.Name)
		}
		c.apps = append(c.apps, a)
		c.by[a.Name] = a
	}
	cat := map[string]int{}
	for i, x := range Categories {
		cat[x] = i
	}
	sort.SliceStable(c.apps, func(i, j int) bool {
		if cat[c.apps[i].Category] != cat[c.apps[j].Category] {
			return cat[c.apps[i].Category] < cat[c.apps[j].Category]
		}
		return c.apps[i].Name < c.apps[j].Name
	})
	return c, nil
}

// List 返回全部应用。
func (c *Catalog) List() []*App { return c.apps }

// Get 按名字找应用。
func (c *Catalog) Get(name string) (*App, bool) {
	a, ok := c.by[name]
	return a, ok
}

var svgEventRe = regexp.MustCompile(`\son[a-z]+\s*=`)

// checkSVG：图标只能是简单的矢量图，不能带脚本、外部引用或嵌入的 HTML。
func checkSVG(b []byte) error {
	s := strings.ToLower(string(b))
	if len(b) > 8<<10 || !strings.HasPrefix(s, "<svg ") {
		return errors.New("要是不超过 8 KB 的 SVG")
	}
	for _, bad := range []string{"<script", "href", "foreignobject", "javascript:", "<iframe", "<image", "@import", "url("} {
		if strings.Contains(s, bad) {
			return errors.New("不能含有 " + bad)
		}
	}
	if svgEventRe.MatchString(s) {
		return errors.New("不能含有事件属性")
	}
	return nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Parse 解析并校验一份应用清单。
func Parse(data []byte) (*App, error) {
	var a App
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&a); err != nil {
		return nil, err
	}
	if a.APIVersion != "hostower/v1" || a.Kind != "App" {
		return nil, errors.New("应用清单需要 apiVersion: hostower/v1 与 kind: App")
	}
	if !appNameRe.MatchString(a.Name) || a.Version == "" || a.Title == "" || a.Summary == "" {
		return nil, errors.New("应用清单需要 name、version、title、summary")
	}
	if !contains(Categories, a.Category) {
		return nil, fmt.Errorf("未知的分类 %q", a.Category)
	}
	if !contains(Icons, a.Icon) {
		return nil, fmt.Errorf("未知的图标 %q", a.Icon)
	}
	seen := map[string]bool{}
	for i := range a.Params {
		p := &a.Params[i]
		if !paramNameRe.MatchString(p.Name) || seen[p.Name] || p.Title == "" {
			return nil, fmt.Errorf("参数 %q 不合法或重复", p.Name)
		}
		seen[p.Name] = true
		if p.When != "" {
			name, val, _ := strings.Cut(p.When, "=")
			ok := false
			for _, q := range a.Params[:i] {
				ok = ok || q.Name == name && q.Type == "enum" && contains(q.Options, val)
			}
			if !ok {
				return nil, fmt.Errorf("参数 %s：when 要写成“参数名=值”，指向写在它前面的 enum 参数和它的一个选项", p.Name)
			}
		}
		if p.Optional && (p.Type != "string" && p.Type != "secret" || p.Default != "") {
			return nil, fmt.Errorf("参数 %s：只有没有默认值的 string 和 secret 能标成可选", p.Name)
		}
		if p.AltOf != "" {
			if !p.Optional || p.Pattern != "" || p.AltOf == p.Name || !seen[p.AltOf] {
				return nil, fmt.Errorf("参数 %s：altOf 只能用在可选、不带 pattern 的 string 上，并且指向写在它前面的参数", p.Name)
			}
			continue
		}
		switch p.Type {
		case "port":
			if p.Default != "" && !validPort(p.Default) || contains(p.Except, p.Default) {
				return nil, fmt.Errorf("参数 %s 的默认端口不合法", p.Name)
			}
		case "bind":
			if len(p.Options) > 0 || (p.Default != BindLocal && p.Default != BindAll) {
				return nil, fmt.Errorf("参数 %s：监听地址的默认值只能是 %s 或 %s，不能另写选项", p.Name, BindLocal, BindAll)
			}
		case "enum":
			if len(p.Options) == 0 || p.Default != "" && !contains(p.Options, p.Default) {
				return nil, fmt.Errorf("参数 %s 需要选项", p.Name)
			}
			for _, o := range p.Options {
				if !plainValue(o) {
					return nil, fmt.Errorf("参数 %s 的选项 %q 不合法", p.Name, o)
				}
			}
		case "string":
			if p.Pattern == "" {
				return nil, fmt.Errorf("参数 %s 需要 pattern", p.Name)
			}
			re, err := regexp.Compile("^(?:" + p.Pattern + ")$")
			if err != nil {
				return nil, fmt.Errorf("参数 %s：%w", p.Name, err)
			}
			p.re = re
		case "secret":
			if a.Type != TypeCompose || !envNameRe.MatchString(p.Env) || p.Default != "" {
				return nil, fmt.Errorf("密钥参数 %s 需要 env，不能有默认值，只能用在容器应用里", p.Name)
			}
			if p.Optional && (strings.Contains(a.Compose, "${"+p.Env+"}") || !strings.Contains(a.Compose, "${"+p.Env+":-")) {
				return nil, fmt.Errorf("可选的密钥参数 %s 在 compose 里要写成 ${%s:-缺省值}", p.Name, p.Env)
			}
		default:
			return nil, fmt.Errorf("参数 %s 的类型 %q 不认识", p.Name, p.Type)
		}
	}
	switch a.Type {
	case TypeCompose:
		if a.Compose == "" || a.Npm != nil {
			return nil, errors.New("容器应用需要 compose，不能有 npm")
		}
		if _, err := a.render(a.defaults(), "check"); err != nil {
			return nil, err
		}
	case TypeNpm:
		n := a.Npm
		if n == nil || a.Compose != "" || !npmPkgRe.MatchString(n.Package) || !VersionRe.MatchString(n.Version) || n.Version == "latest" || n.Node < 16 || n.Node > NodeMajor || len(n.Bins) == 0 {
			return nil, errors.New("命令行工具需要 npm.package、固定的 npm.version、npm.node（16 到内置 Node 的主版本）和 npm.bins")
		}
		for i, v := range n.NodeFloors {
			if (i == 0 && int(v[0]) != n.Node) || (i > 0 && v[0] <= n.NodeFloors[i-1][0]) {
				return nil, errors.New("npm.node_floors 应从 npm.node 开始，按主版本递增")
			}
		}
		for _, b := range n.Bins {
			if !binRe.MatchString(b) {
				return nil, fmt.Errorf("命令名 %q 不合法", b)
			}
		}
		if len(a.Params) > 0 {
			return nil, errors.New("命令行工具不接受参数")
		}
		if a.Configure != nil && aiProviders[a.Configure.Kind] == nil {
			return nil, fmt.Errorf("不认识的配置方式 %q", a.Configure.Kind)
		}
	case TypeScript:
		sc := a.Script
		if sc == nil || a.Compose != "" || a.Npm != nil || !scriptURLRe.MatchString(sc.URL) || !sha256Re.MatchString(sc.SHA256) ||
			!scriptHomeRe.MatchString(sc.Home) || strings.Contains(sc.Home, "..") || len(sc.Bins) == 0 || len(sc.Uninstall) == 0 {
			return nil, errors.New("脚本安装的工具需要 script.url（固定到提交的 GitHub 原始文件）、script.sha256、script.home、script.bins 和 script.uninstall")
		}
		if !VersionRe.MatchString(a.Version) || a.Version == "latest" {
			return nil, errors.New("脚本安装的工具要有固定的版本号")
		}
		for _, b := range sc.Bins {
			if !binRe.MatchString(b) {
				return nil, fmt.Errorf("命令名 %q 不合法", b)
			}
		}
		for _, l := range sc.Libs {
			if !scriptLibRe.MatchString(l) {
				return nil, fmt.Errorf("运行库名 %q 不合法", l)
			}
		}
		for _, x := range append(append([]string{}, sc.Args...), sc.Uninstall...) {
			if !scriptArgRe.MatchString(x) {
				return nil, fmt.Errorf("脚本参数 %q 不合法", x)
			}
		}
		if len(a.Params) > 0 {
			return nil, errors.New("命令行工具不接受参数")
		}
		if a.Configure != nil && aiProviders[a.Configure.Kind] == nil {
			return nil, fmt.Errorf("不认识的配置方式 %q", a.Configure.Kind)
		}
	case TypeBinary:
		bn := a.Binary
		if bn == nil || a.Compose != "" || a.Npm != nil || a.Script != nil || len(bn.Bins) != 1 || !binRe.MatchString(bn.Bins[0]) ||
			!binaryMemberRe.MatchString(bn.Member) || len(bn.Builds) == 0 {
			return nil, errors.New("单个程序的工具需要 binary.bins（一个命令）、binary.member 和 binary.builds")
		}
		if !VersionRe.MatchString(a.Version) || a.Version == "latest" {
			return nil, errors.New("单个程序的工具要有固定的版本号")
		}
		seen := map[string]bool{}
		for _, b := range bn.Builds {
			if !binaryPlatforms[b.Platform] || seen[b.Platform] || !binaryURLRe.MatchString(b.URL) || !sha512Re.MatchString(b.SHA512) {
				return nil, fmt.Errorf("平台 %q 的发布包要有不重复的平台名、https 的 tar.gz 或 zip 地址和 SHA-512", b.Platform)
			}
			seen[b.Platform] = true
		}
		if len(a.Params) > 0 {
			return nil, errors.New("命令行工具不接受参数")
		}
		if a.Configure != nil && aiProviders[a.Configure.Kind] == nil {
			return nil, fmt.Errorf("不认识的配置方式 %q", a.Configure.Kind)
		}
	default:
		return nil, fmt.Errorf("未知的应用类型 %q", a.Type)
	}
	if a.Homepage != "" && !homepageRe.MatchString(a.Homepage) {
		return nil, errors.New("homepage 要是 https:// 开头的地址")
	}
	if err := a.checkMemory(); err != nil {
		return nil, err
	}
	if err := a.checkGuide(); err != nil {
		return nil, err
	}
	return &a, nil
}

// checkMemory 校验清单里的长期记忆服务：命令和状态都按这几个名字找容器和参数。
func (a *App) checkMemory() error {
	if !a.Memory {
		return nil
	}
	have := map[string]string{}
	for _, p := range a.Params {
		have[p.Name] = p.Type
	}
	if a.Type != TypeCompose || have["bind"] != "bind" || have["port"] != "port" {
		return errors.New("memory 只用在有 bind、port 两个参数的容器应用上")
	}
	return nil
}

func validPort(s string) bool {
	n, err := strconv.Atoi(s)
	return err == nil && n >= 1 && n <= 65535 && strconv.Itoa(n) == s
}

// plainValue：能原样放进 YAML 而不改变结构的值。
var plainRe = regexp.MustCompile(`^[A-Za-z0-9._:/@+-]{1,128}$`)

func plainValue(s string) bool { return plainRe.MatchString(s) }

func (a *App) defaults() map[string]string {
	v := map[string]string{}
	for _, p := range a.Params {
		switch p.Type {
		case "secret":
			v[p.Name] = "${" + p.Env + "}"
		case "string":
			v[p.Name] = p.Default
			if v[p.Name] == "" && !p.Optional {
				v[p.Name] = "x"
			}
		default:
			v[p.Name] = p.Default
		}
	}
	return v
}

// 监听地址（type: bind）可以取的值：只在本机、所有网卡，或者一个具体的内网地址（隧道地址）。
const (
	BindLocal = "127.0.0.1"
	BindAll   = "0.0.0.0"
)

// bindNets 是可以单独监听的内网网段：Tailscale 用的 100.64.0.0/10，以及 WireGuard 常用的私有网段。 // hygiene:allow（标准的 CGNAT 网段）
// 公网地址不放行：要对公网开放就选 0.0.0.0，免得以为“只监听这一个地址”更安全。
var bindNets = func() []netip.Prefix {
	var out []netip.Prefix
	for _, c := range []string{"100.64.0.0/10", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"} { // hygiene:allow（标准的私有和 CGNAT 网段，不是真实主机）
		out = append(out, netip.MustParsePrefix(c))
	}
	return out
}()

// ValidBind 判断监听地址合不合法。
func ValidBind(v string) bool {
	if v == BindLocal || v == BindAll {
		return true
	}
	ip, err := netip.ParseAddr(v)
	if err != nil || !ip.Is4() || ip.String() != v {
		return false
	}
	for _, n := range bindNets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// tunnelBind 是不是监听在一个具体的内网地址上（而不是 127.0.0.1 或 0.0.0.0）。
func tunnelBind(v string) bool { return v != BindLocal && v != BindAll }

// nonlocalBind：监听在隧道地址上时，先打开 net.ipv4.ip_nonlocal_bind（写进 /etc/sysctl.d，重启后也在）。
// 开机时 Tailscale、WireGuard 的网卡往往比 Docker 晚起来，那时这个地址还不存在，
// Docker 绑不上端口，容器就起不来，而且不会再自动重试；打开以后可以先绑上，网卡起来就能收到连接。
// 已经打开了就什么都不做。要 root 或免密 sudo。
func (a *App) nonlocalBind(values map[string]string) string {
	need := false
	for _, p := range a.Params {
		if p.Type == "bind" && tunnelBind(values[p.Name]) {
			need = true
		}
	}
	if !need {
		return ""
	}
	const conf = "/etc/sysctl.d/60-hostower-nonlocal-bind.conf"
	line := snippet.Quote(`net.ipv4.ip_nonlocal_bind = 1\n`)
	return `if [ "$(cat /proc/sys/net/ipv4/ip_nonlocal_bind 2>/dev/null)" != 1 ]; then { if [ "$(id -u)" = 0 ]; then printf ` + line + ` > ` + conf +
		` && sysctl -q -w net.ipv4.ip_nonlocal_bind=1; else printf ` + line + ` | sudo -n tee ` + conf + ` >/dev/null && sudo -n sysctl -q -w net.ipv4.ip_nonlocal_bind=1; fi; } || { echo ` +
		snippet.Quote("hostower: 监听隧道地址要先打开 net.ipv4.ip_nonlocal_bind（开机时隧道网卡比 Docker 晚起来也能监听），需要 root 或免密 sudo") + `; exit 3; }; fi; `
}

// subpathGuard：只挂数据卷里一个子目录（volume.subpath）的应用，动手之前先看 Docker 和 Compose 够不够新。
// 旧版本不报错，而是把整个数据卷都挂进去：Compose 2.26 之前会丢掉这个字段，Docker 26（API 1.45）之前会忽略它。
// 那样别的应用的数据库和主密钥就露给了这个容器，所以不够新、或者看不出版本，就停在这里，什么都不改。
func subpathGuard(compose string) string {
	if !strings.Contains(compose, "subpath:") {
		return ""
	}
	return `v="$(docker version --format '{{.Server.APIVersion}} {{.Server.Version}}')" || exit 3; ` +
		`echo "$v $(docker compose version --short 2>/dev/null)" | awk '{ sub(/^v/, "", $3); split($1, a, "."); split($3, c, "."); ` +
		`if (a[1] == 1 && a[2] + 0 >= 45 && (c[1] + 0 > 2 || c[1] == 2 && c[2] + 0 >= 26)) exit 0; ` +
		`print "hostower: 这个应用只挂另一个应用数据卷里的一个目录，要 Docker 26 和 Docker Compose 2.26 以上，这台主机上是 Docker " $2 "、Compose " $3 "。旧版本会把整个数据卷都挂进去，所以没有继续，什么都没改。请先升级 Docker"; exit 1 }' || exit 3; `
}

// linkGuard：要接到别的应用上的（compose 里有 external 的容器网络、数据卷），动手之前先看那个应用在不在。
// 不在时 Docker 只用英文说一句找不到，那时设置和记录已经写进去了：“已安装”里多出一个没有容器的实例，点“启动”也没用。
// 只挂对方一个子目录的，还要看那个目录建好没有（对方的版本太旧时没有）。
func linkGuard(compose string) string {
	return externalGuard(parseExternals(compose))
}

func externalGuard(ext externals) string {
	var b strings.Builder
	refuse := func(why string) string {
		return " || { echo " + snippet.Quote("hostower: "+why) + "; exit 3; }; "
	}
	for _, x := range []struct {
		kind  string
		names map[string]bool
	}{{"network", ext.networks}, {"volume", ext.volumes}} {
		for _, name := range slices.Sorted(maps.Keys(x.names)) {
			inst, _, _ := strings.Cut(name, "_")
			b.WriteString(`n="$(docker ` + x.kind + ` ls --format '{{.Name}}')" || exit 3; printf '%s\n' "$n" | grep -qxF ` + snippet.Quote(name) +
				refuse("这台主机上没有应用实例 "+inst+"：名字填错了（以“已安装”里的为准），或者它还没装、已经卸载。没有继续，什么都没改"))
		}
	}
	for _, s := range ext.subpaths {
		inst, _, _ := strings.Cut(s[0], "_")
		// 临时容器没起来时不在这里下结论，留给后面的 docker compose 报真正的原因。
		b.WriteString(`[ "$(docker run --rm --network none -v ` + snippet.Quote(s[0]+":/d:ro") + " " + purgeHelperImage + ` sh -c '[ -d "/d/$1" ] || echo no' x ` + snippet.Quote(s[1]) + ` </dev/null 2>/dev/null)" != no ]` +
			refuse("应用实例 "+inst+" 里还没有要共用的目录 "+s[1]+"：它的版本太旧。没有继续，什么都没改。先在“已安装”里更新它，再提交一次"))
	}
	return b.String()
}

// Values 校验安装时填的参数（不含密钥）。缺省的用默认值。
func (a *App) Values(in map[string]string) (map[string]string, error) {
	out := map[string]string{}
	for _, p := range a.Params {
		if p.Type == "secret" {
			continue
		}
		v := strings.TrimSpace(in[p.Name])
		if v == "" {
			v = p.Default
		}
		switch p.Type {
		case "port":
			if !validPort(v) {
				return nil, fmt.Errorf("%s：端口要在 1 到 65535 之间", p.Title)
			}
			if contains(p.Except, v) {
				return nil, fmt.Errorf("%s：不能用 %s，这个应用自己在用，换一个端口", p.Title, v)
			}
		case "enum":
			if !contains(p.Options, v) {
				return nil, fmt.Errorf("%s：不是可选的值", p.Title)
			}
		case "bind":
			if !ValidBind(v) {
				return nil, fmt.Errorf("%s：只能是 127.0.0.1、0.0.0.0，或者这台主机在 Tailscale / WireGuard 里的内网 IPv4 地址", p.Title)
			}
			if v == BindAll && a.Guide != nil && a.Guide.Private {
				return nil, fmt.Errorf("%s：里面是私人的内容，不能监听在 0.0.0.0，只能选 127.0.0.1 或这台主机在 Tailscale / WireGuard 里的内网 IPv4 地址", p.Title)
			}
		case "string":
			if v == "" && p.Optional {
				break
			}
			if p.AltOf != "" {
				alt, err := altURLs(out[p.AltOf], v)
				if err != nil {
					return nil, fmt.Errorf("%s：%w", p.Title, err)
				}
				v = alt
				break
			}
			if a.Name == "prowlarr" && (p.Name == "aleph" || p.Name == "remote_aleph") {
				peers, err := searchPeers(v, p.Name == "remote_aleph")
				if err != nil {
					return nil, err
				}
				v = strings.Join(peers, ",")
				break
			}
			if a.Name == SearchAdapter && p.Name == "grants" {
				if _, err := SearchGrants(v); err != nil {
					return nil, err
				}
				break
			}
			// 仅 HTTPS 接入地址可包含 IPv6 方括号，不放宽其他清单参数的字符集。
			ipv6 := ((a.Name == "aleph" && p.Name == "public_url") || (a.Name == "hermes-docker" && p.Name == "aleph_url")) &&
				strings.HasPrefix(v, "https://[") && AlephPublicEndpoint(v)
			if !p.re.MatchString(v) || (!plainValue(v) && !ipv6) {
				return nil, fmt.Errorf("%s：格式不对", p.Title)
			}
		}
		out[p.Name] = v
	}
	if a.Name == "prowlarr" {
		if err := checkSearchTargets(out); err != nil {
			return nil, err
		}
	}
	if a.Name == SearchAdapter && out["public_url"] != "" && !AlephPublicEndpoint(out["public_url"]) {
		return nil, errors.New("请填写适配器的 HTTPS 地址，不带路径、账号或参数")
	}
	if a.Name == "hermes-docker" && out["aleph_url"] != "" && !AlephPublicEndpoint(out["aleph_url"]) {
		return nil, errors.New("请填写 Aleph 的 HTTPS 地址，不带路径、账号或参数")
	}
	return out, nil
}

// maxAltURLs 是备用地址的上限。
const maxAltURLs = 10

// altURLRe 是一个备用地址：https://域名，可以带端口，不带路径。
var altURLRe = regexp.MustCompile(`^https://((?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)*[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)(?::([0-9]{1,5}))?$`)

// altURLs 校验一串备用地址（空格或逗号分隔），规整成逗号分隔的写法：小写、去掉 :443、去掉重复的和对外地址本身。
// 每个都要是 https，域名和对外地址相同或者是它的子域名（这样 Passkey 在每个地址上都能用）。
// 不合要求时应用会启动不了、容器一直重启，所以在提交之前就拦住。
func altURLs(public, raw string) (string, error) {
	fields := strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == '，' || unicode.IsSpace(r) })
	if len(fields) == 0 {
		return "", nil
	}
	if public == "" {
		return "", errors.New("要先填对外地址")
	}
	pub, err := url.Parse(strings.ToLower(public))
	if err != nil {
		return "", errors.New("对外地址不对")
	}
	base := pub.Hostname()
	if net.ParseIP(base) != nil {
		return "", errors.New("对外地址是 IP 时不能用，先给对外地址配一个域名")
	}
	seen := map[string]bool{strings.TrimSuffix(pub.String(), ":443"): true}
	var out []string
	for _, f := range fields {
		u := strings.ToLower(f)
		m := altURLRe.FindStringSubmatch(u)
		if m == nil || len(m[1]) > 253 || (m[2] != "" && !validPort(m[2])) {
			return "", fmt.Errorf("%s 不对，要写成 https:// 加域名，可以带端口，不带路径", f)
		}
		if m[1] != base && !strings.HasSuffix(m[1], "."+base) {
			return "", fmt.Errorf("%s 不是 %s 的子域名", f, base)
		}
		if u = strings.TrimSuffix(u, ":443"); !seen[u] {
			seen[u] = true
			out = append(out, u)
		}
	}
	if len(out) > maxAltURLs {
		return "", fmt.Errorf("最多 %d 个", maxAltURLs)
	}
	return strings.Join(out, ","), nil
}

// render 把 compose 模板渲染成最终的文件：填参数、给每个服务打上 com.hostower.app 标签、定好容器名。
// 容器名不用 compose 默认的“项目名-服务名-序号”（实例名和服务名常常一样，会变成 3x-ui-3x-ui-1）：
// 只有一个服务时就叫实例名，多个服务时叫“实例名-服务名”。
func (a *App) render(values map[string]string, instance string) (string, error) {
	return a.renderTags(values, instance, nil)
}

// renderTags 和 render 一样，另外把 tags 里记的镜像换成对应的标签（见 Record.Tags）。
func (a *App) renderTags(values map[string]string, instance string, tags map[string]string) (string, error) {
	return a.renderManaged(values, instance, tags, nil)
}

func (a *App) renderManaged(values map[string]string, instance string, tags map[string]string, binding *HermesBinding) (string, error) {
	tpl, err := template.New(a.Name).Option("missingkey=error").Funcs(template.FuncMap{
		"parent": ParentDomain, "alephPeers": alephNetworksForSearch, "alephLink": alephLinkSetup,
	}).Parse(a.Compose)
	if err != nil {
		return "", fmt.Errorf("compose 模板：%w", err)
	}
	vals := map[string]string{"instance": instance, "hostower_image": PanelImage}
	for k, v := range values {
		vals[k] = v
	}
	if binding != nil {
		if err := binding.validate(a.Name, instance, values); err != nil {
			return "", err
		}
		if a.Name == "hermes-docker" {
			vals["aleph_url"] = binding.AlephURL
		}
	}
	for _, p := range a.Params {
		if p.Type == "secret" {
			vals[p.Name] = "${" + p.Env + "}"
		}
	}
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, vals); err != nil {
		return "", fmt.Errorf("compose 模板：%w", err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(buf.Bytes(), &doc); err != nil || len(doc.Content) == 0 {
		return "", errors.New("compose 模板渲染后不是合法的 YAML")
	}
	root := doc.Content[0]
	services := mapGet(root, "services")
	if services == nil || services.Kind != yaml.MappingNode || len(services.Content) == 0 {
		return "", errors.New("compose 文件里没有服务")
	}
	single := len(services.Content) == 2
	for i := 0; i+1 < len(services.Content); i += 2 {
		svc := services.Content[i+1]
		name := services.Content[i].Value
		if mapGet(svc, "build") != nil {
			return "", fmt.Errorf("服务 %s：只能用现成的镜像，不能现场构建", name)
		}
		img := mapGet(svc, "image")
		if img == nil || !imageTagRe.MatchString(img.Value) || strings.HasSuffix(img.Value, ":latest") {
			return "", fmt.Errorf("服务 %s：镜像要写明版本标签", name)
		}
		if t := withTag(img.Value, tags); t != img.Value {
			if !imageTagRe.MatchString(t) || strings.HasSuffix(t, ":latest") {
				return "", fmt.Errorf("服务 %s：换过的镜像标签不合法", name)
			}
			img.Value = t
		}
		if mapGet(svc, "labels") != nil || mapGet(svc, "container_name") != nil {
			return "", fmt.Errorf("服务 %s：labels 和 container_name 由 Hostower 管理，清单里不要写", name)
		}
		ctr := instance
		// Aleph 的日志、资源搜索和 Hermes 绑定都按原实例名定位主容器。
		if !single && !(a.Name == "aleph" && name == "aleph") {
			ctr = instance + "-" + name
		}
		svc.Content = append(svc.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Value: "container_name"},
			&yaml.Node{Kind: yaml.ScalarNode, Value: ctr, Style: yaml.DoubleQuotedStyle},
			&yaml.Node{Kind: yaml.ScalarNode, Value: "labels"},
			&yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{
				{Kind: yaml.ScalarNode, Value: LabelKey},
				{Kind: yaml.ScalarNode, Value: instance, Style: yaml.DoubleQuotedStyle},
			}})
	}
	if binding != nil {
		if err := binding.configure(root, a.Name, instance, values); err != nil {
			return "", err
		}
	}
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return "", err
	}
	s := out.String()
	if strings.Contains(s, heredocTag) {
		return "", errors.New("compose 文件里不能出现结束标记")
	}
	return s, nil
}

// PanelImage 是统一登录界面（hostower portal）用的 Hostower 镜像：启动时按自己的版本设好（开发版用大版本标签）。
var PanelImage = "ghcr.io/tsienwan/hostower:0"

// SetPanelVersion 按 Hostower 自己的版本设定 PanelImage：正式版本用同一个版本的镜像，界面和面板一起发布。
func SetPanelVersion(v string) {
	v = strings.TrimPrefix(v, "v")
	if VersionRe.MatchString(v) && v != "latest" {
		PanelImage = "ghcr.io/tsienwan/hostower:" + v
	}
}

// ParentDomain 是一个域名的上一级（auth.example.com → example.com）；没有上一级时原样返回。
func ParentDomain(d string) string {
	if _, rest, ok := strings.Cut(d, "."); ok && strings.Contains(rest, ".") {
		return rest
	}
	return d
}

func mapGet(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}

// Permissions 是这个应用（按默认参数）会拿到的宿主机级权限，给目录页提前展示。
// 真正的判级在提交时由判级引擎对实际内容再做一次。
func (a *App) Permissions() []risk.Finding {
	if a.Type != TypeCompose {
		return nil
	}
	s, err := a.render(a.defaults(), a.Name)
	if err != nil {
		return []risk.Finding{{Level: risk.L2, Rule: "compose.escape", Reason: err.Error()}}
	}
	return risk.ComposeFindings(s)
}

// ---------- 渲染成命令 ----------

// LabelKey 是打在每个容器上的标签，值是实例名。
const LabelKey = "com.hostower.app"

const heredocTag = "HOSTOWER_EOF"

// 命令行工具缺 Node.js 时装的固定版本（官方发布包，校验 SHA-256）。
const (
	NodeVersion = "24.24.0"
	NodeMajor   = 24
)

var nodeBuilds = []struct{ uname, arch, sha256 string }{
	{"x86_64|amd64", "x64", "dde10a3a9dc4b3a942ecd0aef322dd9ed3ad869eebe7988cfba8101efd6ea937"},
	{"aarch64|arm64", "arm64", "b6f6681e3560e4d61ffbcd6686e25640624276f4b6b28015647bbeee0fb9a5a8"},
}

// Install 是渲染好的安装请求。
type Install struct {
	Instance      string
	Command       string
	Compose       string            // 容器应用最终写进主机的 compose 文件
	Secrets       map[string]string // 变量名 → 应用密钥名
	Version       string            // 实际装的版本
	Tags          map[string]string // 容器应用换过的上游新标签（见 Record.Tags）
	BindingRecord *Record           `json:"-"` // 双向绑定生效后的记录，供网关按精确版本生成撤销步骤
}

// Record 是写在主机上的 app.json。
type Record struct {
	App      string            `json:"app"`
	Version  string            `json:"version"`
	Type     string            `json:"type"`
	Instance string            `json:"instance"`
	Params   map[string]string `json:"params,omitempty"`
	Bins     []string          `json:"bins,omitempty"`
	// Envs 是写进 .env 的变量名（只有名字）。更新时据此知道主机上已经有哪些密钥。
	Envs []string `json:"envs,omitempty"`
	// Config 是 AI 命令行工具的配置（供应商、接口地址、模型、用的哪个应用密钥），记在实例目录的 config.json 里。
	Config map[string]string `json:"config,omitempty"`
	// Tags 是按上游新版本换过的镜像标签（镜像名 → 标签，比如 nousresearch/hermes-agent → v1.0.4）：
	// 目录还没收录的、同一大版本里的新版本。目录收录了同样新或更新的版本以后就不再需要，下次更新或改设置时去掉。
	Tags map[string]string `json:"tags,omitempty"`
	// MovedTo 非空表示这个实例已经迁到了另一台主机（面板里那台主机的名字）：这里的容器停着、数据原样留着，等人确认后清理。
	MovedTo string         `json:"movedTo,omitempty"`
	Binding *HermesBinding `json:"binding,omitempty"`
	// memoryPeers 仅由同一轮主机查询生成。不能从 app.json 传入，也不写进备份。
	memoryPeers    []memoryPeer
	searchRevision string
	memoryConflict bool
	// 只取自同一次主机查询，不从 app.json 读取，也不写进备份。
	deployed *deployment
}

// CheckUpdateRecord 在更新前核对生成计划时的原始安装记录，在子进程中切目录。
func CheckUpdateRecord(rec Record) string {
	if !InstanceRe.MatchString(rec.Instance) || rec.searchRevision == "" {
		return "exit 3"
	}
	return "(cd " + instanceDir(rec.Instance) + " && " + revisionUnchanged("应用", rec) + "true)"
}

func instanceDir(inst string) string { return "~/.hostower/apps/" + inst }

// purgeHelperImage 是删除实例目录时借用的临时容器镜像（只在当前账号和 sudo 都删不掉时才用）。
const purgeHelperImage = "busybox:1.37"

// PlanInstall 渲染安装命令。values 是 Values 校验过的参数，secrets 是“参数名 → 应用密钥名”，
// version 只对命令行工具有效（空表示清单里的默认版本）。
func (a *App) PlanInstall(instance string, values, secrets map[string]string, version string) (*Install, error) {
	if !InstanceRe.MatchString(instance) {
		return nil, errors.New("实例名只能用小写字母、数字和连字符，最长 31 个字符")
	}
	in := &Install{Instance: instance, Secrets: map[string]string{}}
	rec := Record{App: a.Name, Type: a.Type, Instance: instance}
	switch a.Type {
	case TypeCompose:
		for _, p := range a.Params {
			if p.Type != "secret" {
				continue
			}
			s := secrets[p.Name]
			if s == "" && p.Optional {
				continue
			}
			if !SecretNameRe.MatchString(s) {
				return nil, fmt.Errorf("%s：请选择一个应用密钥", p.Title)
			}
			in.Secrets[p.Env] = s
			rec.Envs = append(rec.Envs, p.Env)
		}
		compose, err := a.render(values, instance)
		if err != nil {
			return nil, err
		}
		in.Compose, in.Version = compose, a.Version
		rec.Version, rec.Params = a.Version, values
		if a.Name == SearchAdapter {
			return planSearchAdapter(in, Record{}, rec, false, nil)
		}
		guard, err := prowlarrGuard(rec)
		if err != nil {
			return nil, err
		}
		dir := instanceDir(instance)
		var b strings.Builder
		b.WriteString("docker compose version </dev/null >/dev/null 2>&1 || { echo 'hostower: 这台主机没有 Docker Compose v2（docker compose 命令）'; exit 3; }; ")
		b.WriteString(subpathGuard(compose))
		b.WriteString(linkGuard(compose))
		b.WriteString(a.nonlocalBind(values))
		b.WriteString("umask 077 && mkdir -p " + dir + " && cd " + dir + " && ")
		if hasCreatorBrowser(rec) {
			b.WriteString(bindingLock + `{ [ ! -e app.json ] || { echo 'hostower: 已有实例请在“修改设置”中启用 VPS 浏览器'; exit 3; }; } && `)
			// 首装失败需要清理本次创建的容器，先排除同名项目。保留卸载时留下的数据卷。
			b.WriteString(`old="$(docker ps -aq --filter label=` + composeProject + "=" + instance + ` </dev/null)" && { [ -z "$old" ] || { echo 'hostower: 已有同名的容器项目，请检查应用状态'; exit 3; }; } && `)
			b.WriteString(writeCreatorPolicy(rec))
		} else {
			b.WriteString("{ " + bindingInstallGuard(instance) + "} && ")
		}
		if a.Name == "prowlarr" {
			b.WriteString(searchLock + "{ " + guard + "true; } && " + `{ [ ! -e app.json ] || { echo 'hostower: Prowlarr 实例已存在，请刷新后重试'; exit 3; }; } && `)
		}
		if len(in.Secrets) > 0 {
			b.WriteString("cat > .env && ")
		}
		if a.Name == "aleph" {
			b.WriteString(alephKeyGuard)
		}
		record := "printf '%s\\n' " + snippet.Quote(recordJSON(rec)) + " > app.json"
		if hasCreatorBrowser(rec) {
			// 首装必须先通过沙箱、主服务探活。失败可直接重试，不删除登录和应用数据。
			project := "docker compose -p " + instance
			up := project + " up -d --wait --wait-timeout 90"
			b.WriteString("cat > compose.yaml <<'" + heredocTag + "' && ( " + up + " creator-browser </dev/null && " +
				up + " </dev/null && " + record + ".pending && mv -f app.json.pending app.json || { " +
				project + " down </dev/null || echo 'hostower: 请检查未清理的 Aleph 容器'; exit 3; } )\n")
		} else {
			b.WriteString(record + " && cat > compose.yaml <<'" + heredocTag + "' && docker compose -p " + instance + " up -d\n")
		}
		b.WriteString(compose)
		b.WriteString(heredocTag)
		in.Command = b.String()
	case TypeNpm:
		if instance != a.Name {
			return nil, errors.New("命令行工具的实例名就是应用名")
		}
		v := version
		if v == "" {
			v = a.Npm.Version
		}
		if !VersionRe.MatchString(v) {
			return nil, errors.New("版本号的格式不对（例如 1.2.3 或 latest）")
		}
		in.Version = v
		rec.Version, rec.Bins = v, a.Npm.Bins
		in.Command = npmInstall(a, instance, v, rec)
	case TypeScript:
		if instance != a.Name {
			return nil, errors.New("命令行工具的实例名就是应用名")
		}
		if version != "" && version != a.Version {
			return nil, errors.New("这个工具只能装目录里的版本（安装脚本固定在那个版本上）")
		}
		in.Version = a.Version
		rec.Version, rec.Bins = a.Version, a.Script.Bins
		in.Command = scriptInstall(a, instance, rec)
	case TypeBinary:
		if instance != a.Name {
			return nil, errors.New("命令行工具的实例名就是应用名")
		}
		if version != "" && version != a.Version {
			return nil, errors.New("这个工具只能装目录里的版本（下载地址和校验值固定在那个版本上）")
		}
		in.Version = a.Version
		rec.Version, rec.Bins = a.Version, a.Binary.Bins
		in.Command = binaryInstall(a, instance, rec)
	}
	return in, nil
}

// PlanUpdate 把一个已安装的实例更新到目录里的版本（命令行工具可以指定版本）。
// 容器应用沿用主机上记下的参数重新生成 compose 文件，拉取新镜像后重建容器；.env 里的密钥不动。
func (a *App) PlanUpdate(rec Record, version string) (*Install, error) {
	return a.planUpdate(rec, version, nil, nil)
}

// planUpdate 里的 upstream 是容器应用要换到的上游新标签（镜像名 → 标签，见 Registry.UpstreamTags）；
// 为空时只更新到目录里的版本、重新拉取同一个标签。
func (a *App) planUpdate(rec Record, version string, upstream map[string]string, removeOld []ImageInUse) (*Install, error) {
	if rec.App != a.Name || rec.Type != a.Type {
		return nil, errors.New("实例和应用对不上")
	}
	if a.Type == TypeNpm {
		return a.PlanInstall(rec.Instance, nil, nil, version)
	}
	if a.Type == TypeScript || a.Type == TypeBinary {
		return a.PlanInstall(rec.Instance, nil, nil, "")
	}
	if a.UpgradeBlocked(rec.Version) {
		return nil, a.blockedErr(rec.Version)
	}
	values, err := a.Values(rec.Params)
	if err != nil {
		return nil, fmt.Errorf("主机上记下的参数在新版本里不合法（%w），请重新安装", err)
	}
	tags := map[string]string{}
	for k, v := range rec.Tags {
		tags[k] = v
	}
	for k, v := range upstream {
		tags[k] = v
	}
	return a.planCompose(rec, values, nil, true, a.keepTags(tags), removeOld)
}

// PlanConfigure 修改一个容器应用实例的设置：按新的参数重新生成 compose 文件，再 docker compose up -d
// （只有设置变了的容器会被重建，数据目录不动）。secrets 里只写要换的（或者补设的可选密钥），
// 没写的沿用主机上 .env 里原来的那一行：主机上只记了变量名、没记用的是哪个应用密钥，面板没法重新写。
// 目录里的版本比实例新时，会顺带更新到目录里的版本（先拉取新镜像）。
func (a *App) PlanConfigure(rec Record, params, secrets map[string]string) (*Install, error) {
	if rec.App != a.Name || rec.Type != a.Type {
		return nil, errors.New("实例和应用对不上")
	}
	if a.Type != TypeCompose {
		return nil, errors.New("这个应用没有可以修改的设置")
	}
	// 改设置会按目录里的版本重新生成 compose 文件；不能原地升级的旧实例就不能这样改。
	if a.UpgradeBlocked(rec.Version) {
		return nil, a.blockedErr(rec.Version)
	}
	merged := map[string]string{}
	for k, v := range rec.Params {
		merged[k] = v
	}
	for k, v := range params {
		merged[k] = v
	}
	values, err := a.Values(merged)
	if err != nil {
		return nil, err
	}
	return a.planCompose(rec, values, secrets, a.Version != a.EffectiveRecord(rec).Version, a.keepTags(rec.Tags), nil)
}

// planCompose 重新生成一个容器应用实例的 compose 文件并让它生效。
// removeOld 不为空时，新容器起来之后按新的 compose 删掉不再用的旧镜像（见 OldImages）。
// tags 是这个实例要用的上游新标签（已经按目录筛过，见 keepTags），记进 app.json。
func (a *App) planCompose(rec Record, values, secrets map[string]string, pull bool, tags map[string]string, removeOld []ImageInUse) (*Install, error) {
	return a.planManaged(rec, values, secrets, pull, tags, removeOld, rec.Binding)
}

func (a *App) planManaged(rec Record, values, secrets map[string]string, pull bool, tags map[string]string, removeOld []ImageInUse, binding *HermesBinding) (*Install, error) {
	if !InstanceRe.MatchString(rec.Instance) {
		return nil, errors.New("实例名不合法")
	}
	in := &Install{Instance: rec.Instance, Version: a.Version, Secrets: map[string]string{}}
	nrec := Record{App: a.Name, Type: a.Type, Instance: rec.Instance, Version: a.Version, Params: values, Tags: tags, Binding: binding}
	in.Tags = tags
	var keep []string // 不换的密钥：沿用 .env 里原来的那一行
	for _, p := range a.Params {
		if p.Type != "secret" {
			continue
		}
		switch s := secrets[p.Name]; {
		case s != "":
			if !SecretNameRe.MatchString(s) {
				return nil, fmt.Errorf("%s：请选择一个应用密钥", p.Title)
			}
			in.Secrets[p.Env] = s
		case contains(rec.Envs, p.Env):
			keep = append(keep, p.Env)
		case p.Optional:
			continue
		case len(secrets) > 0:
			return nil, fmt.Errorf("%s：请选择一个应用密钥", p.Title)
		default:
			return nil, fmt.Errorf("新版本需要新的密钥（%s），请重新安装", p.Title)
		}
		nrec.Envs = append(nrec.Envs, p.Env)
	}
	compose, err := a.renderManaged(values, rec.Instance, tags, binding)
	if err != nil {
		return nil, err
	}
	in.Compose = compose
	// 改变服务组成时和绑定一样需要验证、回滚。日常更新仍走原来的更新计划。
	if rec.Binding != nil || binding != nil || hasCreatorBrowser(rec) != hasCreatorBrowser(nrec) || rec.App == "aleph" && len(in.Secrets) > 0 {
		return a.planLinkedCompose(in, rec, nrec, keep, pull, removeOld)
	}
	if a.Name == SearchAdapter {
		return planSearchAdapter(in, rec, nrec, pull, removeOld)
	}
	guard, err := prowlarrGuard(nrec)
	if err != nil {
		return nil, err
	}
	dir, p := instanceDir(rec.Instance), " -p "+rec.Instance
	var b strings.Builder
	b.WriteString("docker compose version </dev/null >/dev/null 2>&1 || { echo 'hostower: 这台主机没有 Docker Compose v2（docker compose 命令）'; exit 3; }; ")
	b.WriteString(subpathGuard(compose))
	b.WriteString(linkGuard(compose))
	b.WriteString(a.nonlocalBind(values))
	b.WriteString("umask 077 && cd " + dir + " && ")
	if bindingApp(rec.App) {
		b.WriteString(bindingLock + bindingUnchanged(rec))
	}
	if len(in.Secrets) > 0 {
		b.WriteString(writeEnv(keep))
	}
	if rec.App == "aleph" {
		b.WriteString(alephKeyGuard + writeCreatorPolicy(nrec))
	}
	record := "printf '%s\\n' " + snippet.Quote(recordJSON(nrec)) + " > app.json"
	file := "compose.yaml"
	if rec.App == "prowlarr" {
		// 等 Compose 成功应用新网络再替换配置，拉取或启动失败时保留原关联记录。
		b.WriteString(searchLock + searchUnchanged(rec) + "{ " + guard + "true; } && ")
		file += ".pending"
		p += " -f " + file
	} else if rec.App == "aleph" {
		file += ".pending"
		p += " -f " + file
	} else {
		b.WriteString(record + " && ")
	}
	b.WriteString("cat > " + file + " <<'" + heredocTag + "' && ")
	if pull {
		b.WriteString("docker compose" + p + " pull && ")
	}
	if rec.App == "aleph" {
		// 日常更新只在探活和原连接恢复后提交清单。失败时按旧清单重新启动。
		wait := " up -d --wait --wait-timeout 90 </dev/null"
		b.WriteString(record + ".pending && ( ab_join() { true" + memoryRejoin(rec) + alephRejoin(rec) + "; }; " +
			"docker compose" + p + wait + " && ab_join && mv -f " + file + " compose.yaml && mv -f app.json.pending app.json || { " +
			"docker compose -p " + rec.Instance + wait + " && ab_join || echo 'hostower: 未能恢复原容器，请检查应用状态'; exit 3; } )")
	} else {
		b.WriteString("docker compose" + p + " up -d")
		// 单选从 A 改到 B 时外部网络引用的键仍为 aleph，强制重建以移除 A。
		if rec.App == "prowlarr" && rec.Params["aleph"] != values["aleph"] {
			b.WriteString(" --force-recreate")
		}
		if file != "compose.yaml" {
			b.WriteString(" && mv -f " + file + " compose.yaml && " + record + ".pending && mv -f app.json.pending app.json")
		}
		b.WriteString(memoryRejoin(rec))
		b.WriteString(alephRejoin(rec))
	}
	if len(removeOld) > 0 {
		b.WriteString(removeImagesSuffix(OldImages(removeOld, compose)))
	}
	b.WriteString("\n")
	b.WriteString(compose)
	b.WriteString(heredocTag)
	in.Command = b.String()
	return in, nil
}

// writeEnv 把标准输入里的新密钥写进 .env，keep 里的变量沿用原来的那一行。
// 先把要沿用的读出来，写好新的一份再整个换过去；少了哪一个都停下，不动原来的文件。
// 密钥的值只在 shell 变量里经过，不进命令和输出。
func writeEnv(keep []string) string {
	if len(keep) == 0 {
		return "cat > .env && "
	}
	var read, vars []string
	for i, env := range keep {
		v := "k" + strconv.Itoa(i)
		read = append(read, v+`="$(grep '^`+env+`=' .env)"`)
		vars = append(vars, `"$`+v+`"`)
	}
	return "{ " + strings.Join(read, " && ") + " || { echo 'hostower: 主机上的 .env 里没有找到要沿用的密钥，请把每个密钥都重新选一次'; exit 3; }; } && " +
		"{ cat && printf '%s\\n' " + strings.Join(vars, " ") + "; } > .env.new && mv -f .env.new .env && "
}

func recordJSON(r Record) string {
	b, _ := json.Marshal(r)
	return string(b)
}

// 只把清单中的整数拼进比较式。探测不能消耗可能存有应用密钥的标准输入。
func (n *Npm) runtimeCheck() string {
	allowed := fmt.Sprintf("$1 >= %d", n.Node)
	if len(n.NodeFloors) != 0 {
		var terms []string
		for _, v := range n.NodeFloors {
			terms = append(terms, fmt.Sprintf("($1 == %d && ($2 > %d || ($2 == %d && $3 >= %d)))", v[0], v[1], v[1], v[2]))
		}
		terms = append(terms, fmt.Sprintf("$1 > %d", n.NodeFloors[len(n.NodeFloors)-1][0]))
		allowed = strings.Join(terms, " || ")
	}
	check := func(cmd, expr string) string {
		return `v="$(` + cmd + ` </dev/null 2>/dev/null)" && printf '%s\n' "$v" | awk -F. '/^[0-9]+[.][0-9]+[.][0-9]+$/ { ok = (` + expr + `) } END { exit !(NR == 1 && ok) }'`
	}
	// 路径上可能只剩失效的 npm 启动脚本。没有最低版本要求时也要确认它能运行。
	return check(`node -p 'process.versions.node'`, allowed) + " && " + check("npm --version", fmt.Sprintf("$1 >= %d", n.MinNpm))
}

func npmInstall(a *App, inst, version string, rec Record) string {
	var b strings.Builder
	w := func(s string) { b.WriteString(s) }
	w(`umask 022; d="$HOME/.hostower"; nv=` + NodeVersion + `; nb=; `)
	w(bindingInstallGuard(inst))
	// 系统里的 Node.js 够新就用它；不够就用（必要时下载）固定版本的官方发布包。
	w(`if ! { ` + a.Npm.runtimeCheck() + `; }; then `)
	w(`case "$(uname -m)" in `)
	for _, nb := range nodeBuilds {
		w(nb.uname + `) a=` + nb.arch + `; h=` + nb.sha256 + `;; `)
	}
	w(`*) echo 'hostower: 不支持这种 CPU 架构'; exit 3;; esac; `)
	w(`nb="$d/node-v$nv-linux-$a/bin"; `)
	w(`if [ ! -x "$nb/node" ] || [ ! -x "$nb/npm" ]; then `)
	w(`command -v curl >/dev/null 2>&1 || { echo 'hostower: 需要 curl 来下载 Node.js'; exit 3; }; `)
	w(`command -v sha256sum >/dev/null 2>&1 || { echo 'hostower: 需要 sha256sum 来校验 Node.js'; exit 3; }; `)
	w(`echo "hostower: 系统中的 Node.js 或 npm 不符合应用要求，下载 Node.js $nv"; `)
	w(`mkdir -p "$d/cache" && f="$d/cache/node-v$nv-linux-$a.tar.gz" && `)
	w(`curl -fsSL -m 600 -o "$f" "https://nodejs.org/dist/v$nv/node-v$nv-linux-$a.tar.gz" || { echo 'hostower: 下载 Node.js 失败'; exit 3; }; `)
	w(`[ "$(sha256sum "$f" | cut -d ' ' -f 1)" = "$h" ] || { echo 'hostower: Node.js 安装包校验失败'; exit 3; }; `)
	w(`tar -xzf "$f" -C "$d" || exit 3; : > "$f"; fi; fi; `)
	w(`P="$PATH"; [ -z "$nb" ] || P="$nb:$PATH"; `)
	// 标准输入可能带着 API Key（安装时顺带配置）：npm 和它的安装脚本一律不读标准输入。
	w(`PATH="$P" npm install -g --prefix "$d/npm" --no-fund --no-audit ` + snippet.Quote(a.Npm.Package+"@"+version) + ` </dev/null || exit 1; `)
	w(`mkdir -p "$d/apps/` + inst + `" || exit 1; printf '%s\n' "$nb" > "$d/apps/` + inst + `/nodebin"; `)
	w(wrapperScript(inst, a.Npm.Bins, npmBinDir))
	// 记下实际装上的版本（装的是 latest 时尤其要紧：检测更新靠它）。
	rec.Version = "@@VERSION@@"
	format := strings.ReplaceAll(strings.ReplaceAll(recordJSON(rec), "%", "%%"), "@@VERSION@@", "%s") + `\n`
	w(`iv="$(PATH="$P" node -p 'require(process.argv[1]).version' "$d/npm/lib/node_modules/` + a.Npm.Package + `/package.json" 2>/dev/null </dev/null)"; `)
	w(`[ -n "$iv" ] || iv=` + snippet.Quote(version) + `; `)
	w(`printf ` + snippet.Quote(format) + ` "$iv" > "$d/apps/` + inst + `/app.json"; `)
	w(`echo "hostower: 已安装 ` + a.Npm.Package + ` $iv"; `)
	w(`case ":$PATH:" in *":$HOME/.local/bin:"*) ;; *) echo 'hostower: ~/.local/bin 不在 PATH 里：重新登录，或执行 export PATH="$HOME/.local/bin:$PATH"';; esac`)
	return b.String()
}

// scriptInstall 渲染用上游安装脚本安装的命令：下载固定提交的脚本、核对 SHA-256、运行（不读标准输入），再记下装上的版本。
// 上游的脚本自己把命令放进 ~/.local/bin，这里不包启动脚本：它的更新和网关进程都直接调用那个命令。
func scriptInstall(a *App, inst string, rec Record) string {
	sc := a.Script
	var b strings.Builder
	w := func(s string) { b.WriteString(s) }
	w(`umask 022; d="$HOME/.hostower"; a="$d/apps/` + inst + `"; `)
	w(bindingInstallGuard(inst))
	w(`for c in bash curl git tar sha256sum; do command -v "$c" >/dev/null 2>&1 || { echo "hostower: 需要 $c 才能安装"; exit 3; }; done; `)
	// 程序目录已经在、而 Hostower 从没在这台主机上装过它（实例目录不存在）：那是别人装的，不动。
	// 装到一半失败时实例目录已经建好，所以重试不会被挡住。
	w(`if [ -e "$HOME/` + sc.Home + `" ] && [ ! -d "$a" ]; then echo 'hostower: 这台主机上已经有一份不是 Hostower 装的 ` + a.Title + `（~/` + sc.Home + `），没有动它'; exit 3; fi; `)
	if len(sc.Libs) > 0 {
		w(`for l in ` + strings.Join(sc.Libs, " ") + `; do [ ! -x /sbin/ldconfig ] || /sbin/ldconfig -p 2>/dev/null | grep -q "$l" || echo "hostower: 系统里缺少运行库 $l：安装脚本会试着用 sudo 装它，装不上时请先用 root 装好（Debian、Ubuntu 上是 libatomic1 这样的包）再重试"; done; `)
	}
	w(`mkdir -p "$d/cache" "$a" || exit 1; f="$d/cache/` + inst + `-install.sh"; `)
	w(`curl -fsSL -m 120 -o "$f" ` + snippet.Quote(sc.URL) + ` || { echo 'hostower: 下载安装脚本失败'; exit 3; }; `)
	w(`[ "$(sha256sum "$f" | cut -d ' ' -f 1)" = ` + sc.SHA256 + ` ] || { echo 'hostower: 安装脚本校验失败'; exit 3; }; `)
	// 标准输入可能带着 API Key（安装时顺带配置）：安装脚本一律不读标准输入。
	w(`bash "$f"`)
	for _, x := range sc.Args {
		w(" " + x)
	}
	w(` </dev/null || exit 1; : > "$f"; `)
	rec.Version = "@@VERSION@@"
	format := strings.ReplaceAll(strings.ReplaceAll(recordJSON(rec), "%", "%%"), "@@VERSION@@", "%s") + `\n`
	w(`iv="$("$HOME/.local/bin/` + sc.Bins[0] + `" --version 2>/dev/null </dev/null | grep -o '[0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*' | head -n 1)"; `)
	w(`[ -n "$iv" ] || iv=` + snippet.Quote(a.Version) + `; `)
	w(`printf ` + snippet.Quote(format) + ` "$iv" > "$a/app.json"; `)
	w(`echo "hostower: 已安装 ` + a.Title + ` $iv"; `)
	w(`case ":$PATH:" in *":$HOME/.local/bin:"*) ;; *) echo 'hostower: ~/.local/bin 不在 PATH 里：重新登录，或执行 export PATH="$HOME/.local/bin:$PATH"';; esac`)
	return b.String()
}

// binaryInstall 渲染安装单个程序的命令：按 CPU 架构和 C 库选出目录里固定的发布包，下载、核对 SHA-512、解出程序，
// 再换进 ~/.local/bin。命令已经在、而 Hostower 从没在这台主机上装过它时不动它。
func binaryInstall(a *App, inst string, rec Record) string {
	bn := a.Binary
	var b strings.Builder
	w := func(s string) { b.WriteString(s) }
	w(`umask 022; d="$HOME/.hostower"; a="$d/apps/` + inst + `"; b="$HOME/.local/bin/` + bn.Bins[0] + `"; `)
	w(bindingInstallGuard(inst))
	w(`for c in curl sha512sum; do command -v "$c" >/dev/null 2>&1 || { echo "hostower: 需要 $c 才能安装"; exit 3; }; done; `)
	w(`if [ -e "$b" ] && [ ! -d "$a" ]; then echo 'hostower: 这台主机上已经有一份不是 Hostower 装的 ` + a.Title + `（~/.local/bin/` + bn.Bins[0] + `），没有动它'; exit 3; fi; `)
	w(`case "$(uname -m)" in x86_64|amd64) m=linux-amd64;; aarch64|arm64) m=linux-arm64;; *) echo 'hostower: 不支持这种 CPU 架构'; exit 3;; esac; `)
	w(`if [ -e /lib/ld-musl-x86_64.so.1 ] || [ -e /lib/ld-musl-aarch64.so.1 ]; then m="$m-musl"; fi; `)
	w(`case "$m" in `)
	for _, x := range bn.Builds {
		w(x.Platform + `) u=` + x.URL + `; h=` + x.SHA512 + `;; `)
	}
	w(`*) echo "hostower: ` + a.Title + ` 没有 $m 平台的版本"; exit 3;; esac; `)
	w(`mkdir -p "$d/cache" "$a" "$HOME/.local/bin" || exit 1; f="$d/cache/` + inst + `.pkg"; `)
	w(`curl -fsSL -m 600 -o "$f" "$u" || { echo 'hostower: 下载失败'; exit 3; }; `)
	w(`[ "$(sha512sum "$f" | cut -d ' ' -f 1)" = "$h" ] || { echo 'hostower: 发布包校验失败'; exit 3; }; `)
	// 按地址的后缀解包：只解出那一个程序。
	w(`case "$u" in *.zip) command -v unzip >/dev/null 2>&1 || { echo 'hostower: 需要 unzip 才能安装'; exit 3; }; unzip -o -q "$f" ` + bn.Member + ` -d "$a" || exit 3;; `)
	w(`*) command -v tar >/dev/null 2>&1 || { echo 'hostower: 需要 tar 才能安装'; exit 3; }; tar -xzf "$f" -C "$a" ` + bn.Member + ` || exit 3;; esac; : > "$f"; `)
	run := `"$b"`
	if a.Configure != nil {
		// 要带访问令牌运行的工具：程序留在实例目录里，~/.local/bin 里是读 config.env、secret.env 的启动脚本。
		run = `"$a/bin/` + bn.Bins[0] + `"`
		w(`mkdir -p "$a/bin" && chmod 755 "$a/` + bn.Member + `" && mv -f "$a/` + bn.Member + `" ` + run + ` || exit 1; `)
		w(wrapperScript(inst, bn.Bins, `$a/bin`))
	} else {
		w(`chmod 755 "$a/` + bn.Member + `" && mv -f "$a/` + bn.Member + `" "$b" || exit 1; `)
	}
	rec.Version = "@@VERSION@@"
	format := strings.ReplaceAll(strings.ReplaceAll(recordJSON(rec), "%", "%%"), "@@VERSION@@", "%s") + `\n`
	w(`iv="$(` + run + ` --version 2>/dev/null </dev/null | grep -o '[0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*' | head -n 1)"; `)
	w(`[ -n "$iv" ] || iv=` + snippet.Quote(a.Version) + `; `)
	w(`printf ` + snippet.Quote(format) + ` "$iv" > "$a/app.json"; `)
	w(`echo "hostower: 已安装 ` + a.Title + ` $iv"; `)
	w(`case ":$PATH:" in *":$HOME/.local/bin:"*) ;; *) echo 'hostower: ~/.local/bin 不在 PATH 里：重新登录，或执行 export PATH="$HOME/.local/bin:$PATH"';; esac`)
	return b.String()
}

// PlanUninstall 渲染卸载一个用自己的方式装的工具的命令，再把记录改名：
// 脚本安装的调用上游自己的卸载命令（不读标准输入）；单个程序把那个命令清空后挪进实例目录（程序有几百 MB，清空才省得下空间；它自己的设置不动）。
func (a *App) PlanUninstall(rec Record) (string, error) {
	if !a.OwnUninstall() || rec.App != a.Name || rec.Type != a.Type || !InstanceRe.MatchString(rec.Instance) {
		return "", errors.New("这个应用不支持这个操作")
	}
	if a.Type == TypeBinary {
		bin := a.Binary.Bins[0]
		c := `d="$HOME/.hostower"; f="$HOME/.local/bin/` + bin + `"; [ ! -e "$f" ] || { : > "$f"; mv -f "$f" "$d/apps/` + rec.Instance + `/` + bin + `.removed"; }; `
		if a.Configure != nil {
			// 程序在实例目录里，访问令牌在 secret.env 里：一起清空。
			c += `for x in "$d/apps/` + rec.Instance + `/bin/` + bin + `" "$d/apps/` + rec.Instance + `/secret.env"; do [ ! -e "$x" ] || : > "$x"; done; `
		}
		c += `mv -f "$d/apps/` + rec.Instance + `/app.json" "$d/apps/` + rec.Instance + `/removed.json"`
		return c, nil
	}
	bin := `"$HOME/.local/bin/` + a.Script.Bins[0] + `"`
	c := `d="$HOME/.hostower"; ` + bin + ` ` + strings.Join(a.Script.Uninstall, " ") + ` </dev/null || echo 'hostower: 上游的卸载命令失败，程序文件可能还留在 ~/` + a.Script.Home + `'; `
	c += `mv -f "$d/apps/` + rec.Instance + `/app.json" "$d/apps/` + rec.Instance + `/removed.json"`
	return c, nil
}

// Action 是对已安装实例的操作。
const (
	ActStart     = "start"
	ActStop      = "stop"
	ActRestart   = "restart"
	ActUninstall = "uninstall" // 停掉并移除，数据留在主机上
	ActPurge     = "purge"     // 连数据一起删（L2）
)

// PlanAction 渲染对一个实例的操作。typ 和 bins 来自主机上的 app.json，pkg 是清单里的 npm 包名。
func PlanAction(rec Record, pkg, action string) (string, error) {
	if !InstanceRe.MatchString(rec.Instance) {
		return "", errors.New("实例名不合法")
	}
	if rec.memoryConflict && (action == ActUninstall || action == ActPurge) {
		return "", errors.New("多个 Hindsight 关联了此 Hermes，请先在记忆中解除冲突")
	}
	if rec.Binding != nil && (action == ActUninstall || action == ActPurge) {
		return "", errBindingInUse
	}
	dir := instanceDir(rec.Instance)
	p := " -p " + rec.Instance
	switch rec.Type {
	case TypeCompose:
		if rec.Binding != nil && (action == ActStart || action == ActRestart) {
			return startBinding(rec, action)
		}
		enter := "cd " + dir
		if bindingApp(rec.App) && (action == ActUninstall || action == ActPurge) {
			enter += " && " + bindingLock + bindingUnchanged(rec) + "true"
		}
		switch action {
		case ActStart, ActRestart:
			guard, err := prowlarrGuard(rec)
			if rec.App == SearchAdapter {
				guard, err = adapterGuard(rec)
				// 上次部署可能没有通过探活。只从最后成功的清单重建，避免重新启用失败的授权。
				action = "up -d --force-recreate --wait --wait-timeout 90"
			}
			if err != nil {
				return "", err
			}
			if rec.App == "aleph" {
				guard += "cd " + dir + " && " + bindingLock + bindingUnchanged(rec) + alephKeyGuard
			}
			return guard + "cd " + dir + " && docker compose" + p + " " + action + memoryRejoin(rec) + alephRejoin(rec), nil
		case ActStop:
			return "cd " + dir + " && docker compose" + p + " " + action, nil
		case ActUninstall:
			return enter + memoryBeforeDown(rec) + " && docker compose" + p + " down" + alephNetworks(rec, true) + " && mv -f app.json removed.json", nil
		case ActPurge:
			// 容器写出来的数据常常属于 root：当前账号删不掉时先试 sudo；sudo 也用不了时
			// （没配 sudo，或者塔台的服务设置了 NoNewPrivileges），借一个临时容器把目录里的东西删掉。
			// 能跑 docker compose 就能跑 docker，所以最后这一步总能成功。整条命令仍是 L2。
			abs := `"$HOME/.hostower/apps/` + rec.Instance + `:/d"`
			// 别的应用还挂着它的数据卷（比如 qBittorrent 挂着 Lumibox 的下载目录）时那个卷删不掉，docker compose 却照样算成功，
			// 数据库和密钥就悄悄留在主机上。所以先看有没有别的容器在用，有就停在这里，什么都不改。
			inUse := `for v in $(docker volume ls -q --filter label=` + composeProject + "=" + rec.Instance + `); do ` +
				`u="$(docker ps -a --filter volume="$v" --format '{{.Label "` + composeProject + `"}} {{.Names}}' | awk '$1 != "` + rec.Instance + `" { printf "%s%s", s, $NF; s = "、" }')"; ` +
				`[ -z "$u" ] || { echo "hostower: 别的容器还在用它的数据卷 ${v}，删不掉：${u}。没有继续，什么都没改。先卸载它们，或者在它们的“修改设置”里清空要连接的实例名，再来删"; exit 3; }; done; `
			return inUse + enter + memoryBeforeDown(rec) + " && docker compose" + p + " down -v" + purgeCreatorVolumes(rec) + alephNetworks(rec, true) + " && cd && { rm -rf " + dir + " 2>/dev/null || sudo -n rm -rf " + dir + " 2>/dev/null || " +
				"{ docker run --rm -v " + abs + " " + purgeHelperImage + " sh -c 'rm -rf /d/* /d/.[!.]* /d/..?*' && rm -rf " + dir + "; }; }", nil
		}
	case TypeNpm:
		if action != ActUninstall || !npmPkgRe.MatchString(pkg) {
			break
		}
		for _, b := range rec.Bins {
			if !binRe.MatchString(b) {
				return "", errors.New("命令名不合法")
			}
		}
		var b strings.Builder
		b.WriteString(`d="$HOME/.hostower"; `)
		if len(rec.Bins) > 0 {
			b.WriteString(`for b in ` + strings.Join(rec.Bins, " ") + `; do f="$HOME/.local/bin/$b"; if grep -q 'hostower-app ` + rec.Instance + `' "$f" 2>/dev/null; then mv -f "$f" "$d/apps/` + rec.Instance + `/$b.removed"; fi; done; `)
		}
		b.WriteString(`n="$(ls -d "$d"/node-v*/bin 2>/dev/null | head -n 1)"; P="$PATH"; [ -z "$n" ] || P="$n:$PATH"; `)
		b.WriteString(`PATH="$P" npm uninstall -g --prefix "$d/npm" ` + snippet.Quote(pkg) + ` || echo 'hostower: npm uninstall 失败，程序文件还留在 ~/.hostower/npm'; `)
		b.WriteString(`mv -f "$d/apps/` + rec.Instance + `/app.json" "$d/apps/` + rec.Instance + `/removed.json"`)
		return b.String(), nil
	}
	return "", errors.New("这个应用不支持这个操作")
}

// ListCommand 是“已安装”列表的只读查询：读每个实例的 app.json，再列出带应用标签的容器。
// 第三段是本机镜像的摘要（仓库:标签 → 摘要），用来和镜像仓库比对，看同一个标签有没有新构建。
const ListCommand = `cat ~/.hostower/apps/*/app.json 2>/dev/null; cat ~/.hostower/apps/*/config.json 2>/dev/null; echo '---'; docker ps -a --filter label=` + LabelKey +
	` --format '{{.Label "` + LabelKey + `"}}	{{.Names}}	{{.State}}	{{.Status}}	{{.Ports}}	{{.Networks}}	{{.Image}}' 2>/dev/null; echo '---'; docker images --digests --format '{{.Repository}}:{{.Tag}}	{{.Digest}}' 2>/dev/null`

// DeploymentsCommand 额外核对落盘的 Compose，只取摘要。健康检查、备份巡检不用读这些文件。
const DeploymentsCommand = ListCommand + `; echo '---'; sha256sum ~/.hostower/apps/*/compose.yaml 2>/dev/null || true`

// Container 是实例里的一个容器。
type Container struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	Status string `json:"status"`
	Ports  string `json:"ports"`
	image  string // 仅用于在同一实例内核对实际镜像，不下发仓库地址。
}

// Installed 是主机上的一个实例。
type Installed struct {
	Record
	Containers []Container `json:"containers"`
	// SearchPeers 只表示观测到的同机容器网络，不能据此判定密钥或授予权限。
	SearchPeers []string `json:"searchPeers,omitempty"`
}

// ParseList 解析 ListCommand 的输出。
func ParseList(out string) []Installed {
	list, _ := ParseListDigests(out)
	return list
}

// ParseListDigests 解析 ListCommand 的输出，另外返回本机镜像的摘要（“仓库:标签” → sha256:…）。
func ParseListDigests(out string) ([]Installed, map[string]string) {
	var secs [4][]string
	n := 0
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		if line == "---" {
			if n < len(secs)-1 {
				n++
			}
			continue
		}
		secs[n] = append(secs[n], line)
	}
	head, tail := strings.Join(secs[0], "\n"), strings.Join(secs[1], "\n")
	digests := map[string]string{}
	for _, line := range secs[2] {
		img, d, ok := strings.Cut(line, "\t")
		if ok && strings.HasPrefix(d, "sha256:") && !strings.Contains(img, "<none>") {
			digests[img] = d
		}
	}
	var list []Installed
	idx := map[string]int{}
	for _, line := range strings.Split(head, "\n") {
		var r Record
		if json.Unmarshal([]byte(strings.TrimSpace(line)), &r) != nil || !InstanceRe.MatchString(r.Instance) {
			continue
		}
		if r.App == "" {
			// config.json 的一行：只有实例名和配置，并进 app.json 那一项（app.json 都排在前面）。
			if i := idx[r.Instance]; i > 0 && r.Config != nil {
				list[i-1].Config = r.Config
			}
			continue
		}
		if idx[r.Instance] > 0 {
			continue
		}
		r.Config = nil
		// 自动更新在执行前核对所有实例，保留读取时原始字段和顺序。
		r.searchRevision = searchRevision(line)
		list = append(list, Installed{Record: r, Containers: []Container{}})
		idx[r.Instance] = len(list)
	}
	nets := map[string][]string{}
	for _, line := range secs[3] {
		sum, file, ok := strings.Cut(line, "  ")
		if !ok || len(sum) != 64 || !strings.HasSuffix(file, "/compose.yaml") {
			continue
		}
		_, inst, ok := strings.Cut(strings.TrimSuffix(file, "/compose.yaml"), "/.hostower/apps/")
		if i := idx[inst]; ok && i > 0 && len(list[i-1].Tags) > 0 {
			list[i-1].deployed = &deployment{sum: sum, images: map[string]string{}}
		}
	}
	for _, line := range strings.Split(tail, "\n") {
		f := strings.Split(strings.TrimRight(line, "\r"), "\t")
		if len(f) < 4 {
			continue
		}
		i := idx[f[0]]
		if i == 0 {
			continue
		}
		c := Container{Name: f[1], State: f[2], Status: f[3]}
		if len(f) > 4 {
			c.Ports = f[4]
		}
		if len(f) > 5 && (f[0] == f[1] || list[i-1].App == SearchAdapter && f[1] == f[0]+"-relay") {
			nets[f[0]] = strings.Split(f[5], ",")
		}
		if len(f) > 6 {
			c.image = f[6]
			if d := list[i-1].deployed; d != nil {
				d.images[c.Name] = c.image
			}
		}
		list[i-1].Containers = append(list[i-1].Containers, c)
		// 已安装列表取首个容器的端口，浏览器可能比主服务更晚重建。
		if cs := list[i-1].Containers; list[i-1].App == "aleph" && c.Name == f[0] && len(cs) > 1 {
			cs[0], cs[len(cs)-1] = c, cs[0]
		}
	}
	indexSearchPeers(list, nets)
	return list, digests
}
