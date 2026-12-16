package kernel

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/tsienwan/hostower/internal/executor"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

// 新主机接入（见 AGENTS.md 第 7 条）：所有者在网页上填一次 root 的密码或私钥，
// 面板用它登录一次，建好专用账号、写入面板新生成的公钥、设好免密 sudo，之后就用专用账号连接。
// 一次性凭据只在 k.onetime 里，跟着这一个请求；请求一结束（执行完、拒绝、取消、过期）就删掉。

// OnboardUser 是接入时建的专用账号。
const OnboardUser = "hostower"

// OnboardTTL 是接入请求等待批准的时限：过了就作废，一次性凭据跟着丢掉。
const OnboardTTL = 10 * time.Minute

// OnboardCommandPrefix 是接入命令的开头（开发模式的模拟主机靠它认出这条命令）。
const OnboardCommandPrefix = "export PATH=\"$PATH:/usr/sbin:/sbin\"; [ \"$(id -u)\" = 0 ] || { echo 'hostower: 接入要用 root 登录'; exit 1; }; "

var pubLineRe = regexp.MustCompile(`^ssh-ed25519 [A-Za-z0-9+/]+={0,2}$`)

// OnboardCommand 渲染接入命令：内容固定，只有面板新生成的那把公钥是变的。
// 账号已经存在时不重建；公钥已经在 authorized_keys 里时不重复加；sudo 规则先用 visudo 检查再放进去；
// 顺带把主机名加进 /etc/hosts（解析不了时 sudo 每次都报 unable to resolve host），有 docker 组时把账号加进去。
func OnboardCommand(pubLine string) (string, error) {
	if !pubLineRe.MatchString(pubLine) {
		return "", errors.New("公钥格式不对")
	}
	u := OnboardUser
	return OnboardCommandPrefix +
		"id -u " + u + " >/dev/null 2>&1 || useradd -m -s /bin/bash " + u + " || { echo 'hostower: 建账号失败'; exit 1; }; " +
		"d=$(getent passwd " + u + " | cut -d: -f6); [ -n \"$d\" ] || { echo 'hostower: 找不到账号的主目录'; exit 1; }; " +
		"mkdir -p -m 700 \"$d/.ssh\" && chown " + u + ":" + u + " \"$d/.ssh\" && chmod 700 \"$d/.ssh\" && touch \"$d/.ssh/authorized_keys\" && " +
		"{ grep -qxF '" + pubLine + " hostower' \"$d/.ssh/authorized_keys\" || printf '%s\\n' '" + pubLine + " hostower' >> \"$d/.ssh/authorized_keys\"; } && " +
		"chown " + u + ":" + u + " \"$d/.ssh/authorized_keys\" && chmod 600 \"$d/.ssh/authorized_keys\" || { echo 'hostower: 写入公钥失败'; exit 1; }; " +
		"printf '%s\\n' '" + u + " ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/90-hostower.new && chmod 440 /etc/sudoers.d/90-hostower.new && " +
		"visudo -cf /etc/sudoers.d/90-hostower.new >/dev/null && mv -f /etc/sudoers.d/90-hostower.new /etc/sudoers.d/90-hostower || " +
		"{ rm -f /etc/sudoers.d/90-hostower.new; echo 'hostower: 设置 sudo 失败（主机上要有 sudo 和 visudo）'; exit 1; }; " +
		"n=$(hostname); getent hosts \"$n\" >/dev/null 2>&1 || printf '127.0.1.1 %s\\n' \"$n\" >> /etc/hosts; " +
		"getent group docker >/dev/null 2>&1 && usermod -aG docker " + u + "; " +
		"echo 'hostower: 专用账号 " + u + " 已经准备好'", nil
}

// SubmitOnboard 提交接入请求。只有所有者在网页上能用；命令由内核按公钥渲染，等级不低于 L2。
// auth 只放在内存里，执行这个请求时交给执行器，请求结束就丢掉。
func (k *Kernel) SubmitOnboard(ctx context.Context, actor Actor, host, pubLine string, auth *executor.OneTimeAuth) (*Request, error) {
	if err := k.refusePaused(ctx, actor, "接入主机"); err != nil {
		return nil, err
	}
	if actor.Kind != Human || actor.Entry != "web" || actor.MaxLevel < risk.L3 || !actor.CanApprove {
		return nil, fmt.Errorf("%w：只有所有者能在网页上接入主机", ErrNotAllowed)
	}
	if auth == nil {
		return nil, errors.New("没有登录凭据")
	}
	if err := auth.Validate(); err != nil {
		return nil, err
	}
	h, ok := k.Inventory().Host(host)
	if !ok {
		return nil, fmt.Errorf("主机 %s 不存在", host)
	}
	if h.Executor != "ssh" && h.Executor != "sim" {
		return nil, errors.New("只有用 SSH 连接的主机能这样接入")
	}
	cmd, err := OnboardCommand(pubLine)
	if err != nil {
		return nil, err
	}
	lvl, fs := k.Assess(h, cmd, risk.L2)
	r := &Request{
		ID: newID(), Kind: "command", Intent: "接入 " + host + "：建专用账号 " + OnboardUser, Actor: actor,
		Declared: risk.L2, Level: lvl, OneTime: auth.Kind(), CreatedAt: time.Now(), ttl: OnboardTTL,
		Targets: []*Target{{Host: host, Sensitivity: h.Sensitivity, Command: cmd, Level: lvl, Findings: fs, State: "waiting"}},
		Digest:  digest("onboard", host, cmd),
	}
	k.mu.Lock()
	k.onetime[r.ID] = auth
	k.mu.Unlock()
	out, err := k.admit(ctx, r)
	if err != nil {
		k.mu.Lock()
		delete(k.onetime, r.ID)
		k.mu.Unlock()
	}
	return out, err
}

// oneTimeFor 取出这个请求的一次性凭据；调用方不持有 k.mu。
func (k *Kernel) oneTimeFor(id string) *executor.OneTimeAuth {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.onetime[id]
}
