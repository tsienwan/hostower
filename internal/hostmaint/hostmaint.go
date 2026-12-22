// Package hostmaint 是主机页上的“系统维护”：登录账号的权限、主机名能不能解析、系统有多少可升级的软件包、要不要重启。
//
// 检查是一条固定的只读命令（StatusCommand，L0，走只读查询）；升级、重启、修复主机名都按检查结果拼出命令，
// 作为普通请求提交，判级、审批、审计照常。命令在提交时就定死了（账号要不要 sudo、用哪个包管理器、主机名是什么），
// 审批时看到的就是实际要跑的命令。
package hostmaint

import (
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// StatusCommand 是检查用的固定只读命令。每行一项：
//
//	user <账号>、root 或 sudo（能不能以 root 运行）、in-docker-group、docker（装了 docker 命令）、
//	hostname <主机名>、resolves（主机名能解析）、reboot（系统要求重启）、reboot-pkg <要求重启的包>、
//	pm apt|dnf、lists <软件源信息的更新时间，Unix 秒>、up <一个可升级的包，原样一行>。
const StatusCommand = `printf 'user '; id -un; ` +
	`if [ "$(id -u)" = 0 ]; then echo root; elif sudo -n true 2>/dev/null; then echo sudo; fi; ` +
	`case " $(id -Gn) " in *" docker "*) echo in-docker-group;; esac; ` +
	`if command -v docker >/dev/null 2>&1; then echo docker; fi; ` +
	`h="$(hostname)"; echo "hostname $h"; if getent hosts "$h" >/dev/null 2>&1; then echo resolves; fi; ` +
	`if [ -f /run/reboot-required ]; then echo reboot; fi; ` +
	`if [ -f /run/reboot-required.pkgs ]; then while IFS= read -r l || [ -n "$l" ]; do echo "reboot-pkg $l"; done </run/reboot-required.pkgs; fi; ` +
	`if command -v apt-get >/dev/null 2>&1 && command -v apt >/dev/null 2>&1; then echo 'pm apt'; ` +
	`if [ -d /var/lib/apt/lists ]; then echo "lists $(stat -c %Y /var/lib/apt/lists)"; fi; ` +
	`apt list --upgradable 2>/dev/null | while IFS= read -r l; do case $l in *upgradable*) echo "up $l";; esac; done; ` +
	`elif command -v dnf >/dev/null 2>&1; then echo 'pm dnf'; ` +
	`dnf -q --cacheonly check-update 2>/dev/null | while IFS= read -r l; do case $l in ""|Obsoleting*|" "*) ;; *) echo "up $l";; esac; done; fi`

// Package 是一个可升级的软件包。
type Package struct {
	Name     string `json:"name"`
	Version  string `json:"version,omitempty"` // 新版本
	Security bool   `json:"security,omitempty"`
}

// Status 是 StatusCommand 的结果。
type Status struct {
	User    string `json:"user"`
	Root    bool   `json:"root"`
	Sudo    bool   `json:"sudo"`
	Docker  bool   `json:"docker"`
	InGroup bool   `json:"inGroup"`

	Hostname string `json:"hostname"`
	Resolves bool   `json:"resolves"`

	Reboot     bool     `json:"reboot"`
	RebootPkgs []string `json:"rebootPkgs,omitempty"`

	// PM 是认出来的包管理器（apt、dnf）；空表示不认识，不提供升级。
	PM string `json:"pm,omitempty"`
	// Lists 是软件源信息最后更新的时间（Unix 秒，只有 apt 有）：很久没更新时，可升级的数量会偏少。
	Lists    int64     `json:"lists,omitempty"`
	Upgrades []Package `json:"upgrades"`
	Security int       `json:"security"`
}

var (
	userRe     = regexp.MustCompile(`^[a-z_][a-z0-9_.-]{0,31}$`)
	hostnameRe = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,62})(\.[A-Za-z0-9]([A-Za-z0-9-]{0,62}))*$`)
	pkgRe      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9+._:-]{0,127}$`)
)

// maxUpgrades 限制列出的包数：数量照实算，列表只留前面这些给页面看。
const maxUpgrades = 500

// Parse 解析 StatusCommand 的输出。看不懂的行跳过；名字不合法的账号、主机名、包名不收。
func Parse(out string) Status {
	s := Status{Upgrades: []Package{}}
	seen := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		k, v, _ := strings.Cut(line, " ")
		v = strings.TrimSpace(v)
		switch k {
		case "user":
			if userRe.MatchString(v) {
				s.User = v
			}
		case "root":
			s.Root = true
		case "sudo":
			s.Sudo = true
		case "in-docker-group":
			s.InGroup = true
		case "docker":
			s.Docker = true
		case "hostname":
			if hostnameRe.MatchString(v) && len(v) <= 253 {
				s.Hostname = v
			}
		case "resolves":
			s.Resolves = true
		case "reboot":
			s.Reboot = true
		case "reboot-pkg":
			if pkgRe.MatchString(v) && !seen["r:"+v] && len(s.RebootPkgs) < 100 {
				seen["r:"+v] = true
				s.RebootPkgs = append(s.RebootPkgs, v)
			}
		case "pm":
			if v == "apt" || v == "dnf" {
				s.PM = v
			}
		case "lists":
			if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
				s.Lists = n
			}
		case "up":
			p, ok := parseUpgrade(s.PM, v)
			if !ok || seen["u:"+p.Name] {
				continue
			}
			seen["u:"+p.Name] = true
			if p.Security {
				s.Security++
			}
			if len(s.Upgrades) < maxUpgrades {
				s.Upgrades = append(s.Upgrades, p)
			}
		}
	}
	sort.SliceStable(s.Upgrades, func(i, j int) bool {
		if s.Upgrades[i].Security != s.Upgrades[j].Security {
			return s.Upgrades[i].Security
		}
		return s.Upgrades[i].Name < s.Upgrades[j].Name
	})
	return s
}

// parseUpgrade 解析一行可升级的包。
// apt：nginx/trixie-security 1.26.3-3+deb13u1 amd64 [upgradable from: 1.26.3-3]
// dnf：nginx.x86_64  1:1.26.3-1.el9  appstream
func parseUpgrade(pm, line string) (Package, bool) {
	f := strings.Fields(line)
	if len(f) < 2 {
		return Package{}, false
	}
	var p Package
	switch pm {
	case "apt":
		name, suite, _ := strings.Cut(f[0], "/")
		p = Package{Name: name, Version: f[1], Security: strings.Contains(suite, "security")}
	case "dnf":
		name := f[0]
		if i := strings.LastIndex(name, "."); i > 0 {
			name = name[:i]
		}
		p = Package{Name: name, Version: f[1]}
	default:
		return Package{}, false
	}
	if !pkgRe.MatchString(p.Name) {
		return Package{}, false
	}
	if !pkgRe.MatchString(p.Version) {
		p.Version = ""
	}
	return p, true
}

// sudo 是以 root 运行时命令前面要加的东西。
func (s Status) sudo() (string, error) {
	if s.Root {
		return "", nil
	}
	if s.Sudo {
		return "sudo -n ", nil
	}
	return "", errors.New("登录账号不是 root，也不能免密 sudo")
}

// UpgradeCommand 刷新软件源并升级所有软件包。配置文件有改动时保留主机上现在的那份，不会停下来问。
func UpgradeCommand(s Status) (string, error) {
	S, err := s.sudo()
	if err != nil {
		return "", err
	}
	switch s.PM {
	case "apt":
		apt := S + "env DEBIAN_FRONTEND=noninteractive apt-get"
		return apt + " update -q && " + apt + " -y -q -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold full-upgrade", nil
	case "dnf":
		return S + "dnf -y -q upgrade", nil
	}
	return "", errors.New("不认识这台主机的包管理器，请在主机上手动升级")
}

// RebootCommand 一分钟后重启：命令马上返回，请求能正常结束，之后连接断开、主机重启。
func RebootCommand(s Status) (string, error) {
	S, err := s.sudo()
	if err != nil {
		return "", err
	}
	return S + "shutdown -r +1 'Hostower: 系统维护重启'", nil
}

// rebootRe 认出命令位置上的重启命令：reboot、shutdown -r、systemctl reboot、init 6，前面可以有 sudo 和路径。
var rebootRe = regexp.MustCompile(`(?:^|[;&|(\n])\s*(?:sudo\s+(?:-\S+\s+)*)?(?:/(?:usr/)?s?bin/)?` +
	`(?:reboot(?:\s|;|&|$)|shutdown\s+(?:-\S+\s+)*(?:-r|--reboot)(?:\s|$)|systemctl\s+(?:-\S+\s+)*reboot(?:\s|;|&|$)|init\s+6(?:\s|;|&|$))`)

// IsReboot 报告一条命令会不会重启主机。只用来决定要不要自动进入维护，不参与判级。
func IsReboot(cmd string) bool { return rebootRe.MatchString(cmd) }

// HostnameFixCommand 把主机名加进 /etc/hosts（127.0.1.1），让它能解析（sudo 不再提示 unable to resolve host）。
func HostnameFixCommand(s Status) (string, error) {
	if s.Resolves {
		return "", errors.New("主机名已经能解析了")
	}
	if s.Hostname == "" {
		return "", errors.New("查不到主机名")
	}
	S, err := s.sudo()
	if err != nil {
		return "", err
	}
	return "printf '127.0.1.1 %s\\n' '" + s.Hostname + "' | " + S + "tee -a /etc/hosts >/dev/null", nil
}
