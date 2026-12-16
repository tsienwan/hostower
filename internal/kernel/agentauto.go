package kernel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"time"

	"github.com/tsienwan/hostower/internal/agentbin"
	"github.com/tsienwan/hostower/internal/executor"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

// ---------- 增强采集程序的自动更新 ----------
//
// 所有者打开“增强采集自动更新”以后，面板把主机上的采集程序换成自己带着的版本时不用再等人批准。
// 这是一种很窄的按策略放行，条件一个都不能少（agentRelease）：
//   - 开关是所有者在网页上当场验证后打开的（网关负责“当场验证”，这里再核对是人、从网页来、等级上限到 L3），默认关闭；
//   - 请求是系统身份提交的、是普通命令、等级是 L1，没有暂停；
//   - 每台主机上的命令完全等于 executor.AgentUpdateCommand（没装采集程序的主机上它什么也不做）；
//   - 标准输入是这个构建自带的采集程序：内核自己重新算暂存文件的 SHA-256，必须等于 agentbin 里某个架构的那一份；
//   - 目标都不是模拟主机。
// 放行写 approval.agent，写不进审计就照常等人批。

// AgentApprover 是按“增强采集自动更新”放行时批准记录和审计里的“批准人”。
const AgentApprover = "增强采集自动更新"

const agentAutoKey = "agent.auto"

// AgentAutoSetting 是“增强采集自动更新”开关：谁在什么时候改的。
type AgentAutoSetting struct {
	On bool      `json:"on"`
	By string    `json:"by,omitempty"`
	At time.Time `json:"at,omitempty"`
}

func (k *Kernel) loadAgentAuto() {
	var val string
	var s AgentAutoSetting
	if err := k.db.QueryRow("SELECT value FROM settings WHERE key = ?", agentAutoKey).Scan(&val); err == nil && json.Unmarshal([]byte(val), &s) == nil {
		k.agentAuto.Store(&s)
		return
	}
	k.agentAuto.Store(&AgentAutoSetting{})
}

// AgentAuto 返回“增强采集自动更新”开关的当前状态。
func (k *Kernel) AgentAuto() AgentAutoSetting {
	if s := k.agentAuto.Load(); s != nil {
		return *s
	}
	return AgentAutoSetting{}
}

// SetAgentAuto 打开或关闭“增强采集自动更新”。只有所有者能在网页上改，每次改动都写审计，写不进就不改。
func (k *Kernel) SetAgentAuto(ctx context.Context, by Actor, on bool) error {
	if err := k.checkTierActor(by); err != nil {
		return err
	}
	k.agentAutoMu.Lock()
	defer k.agentAutoMu.Unlock()
	msg := "关闭增强采集自动更新"
	if on {
		msg = "打开增强采集自动更新：面板更新采集程序时不再等人批准"
	}
	if _, err := k.audit.Append(ctx, audit.Entry{Type: "system.agent_auto", Actor: by.Name, Entry: by.Entry,
		Message: msg, Detail: map[string]any{"on": on, "previous": k.AgentAuto().On}}); err != nil {
		return err
	}
	s := AgentAutoSetting{On: on, By: by.Name, At: time.Now().UTC()}
	b, _ := json.Marshal(s)
	if _, err := k.db.Exec(`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, agentAutoKey, string(b)); err != nil {
		return err
	}
	k.agentAuto.Store(&s)
	k.Publish(Event{Type: "system", Data: map[string]any{"agentAuto": on}})
	return nil
}

// agentRelease 看一个刚提交的请求能不能按“增强采集自动更新”放行。能放行时返回依据（写进审计和批准记录）。
func (k *Kernel) agentRelease(r *Request) (string, bool) {
	s := k.AgentAuto()
	if !s.On || r.Kind != "command" || r.Actor.Kind != System || r.Level != risk.L1 || k.paused.Load() || len(r.Targets) == 0 {
		return "", false
	}
	inv := k.Inventory()
	for _, t := range r.Targets {
		if t.Command != executor.AgentUpdateCommand {
			return "", false
		}
		h, ok := inv.Host(t.Host)
		if !ok || h.Executor == "sim" {
			return "", false
		}
	}
	if !k.isBundledAgent(r.Input) {
		return "", false
	}
	return "增强采集自动更新由 " + s.By + " 于 " + s.At.Format("2006-01-02 15:04") + " UTC 打开", true
}

// isBundledAgent 核对标准输入是不是这个构建自带的采集程序：只信自己重新算出来的摘要。
func (k *Kernel) isBundledAgent(in *Input) bool {
	if in == nil || in.Kind != "upload" {
		return false
	}
	want := map[string]bool{}
	for _, arch := range agentbin.Arches {
		if _, sum, ok := agentbin.Get(arch); ok {
			want[sum] = true
		}
	}
	if !want[in.SHA256] {
		return false
	}
	sum, err := k.uploadSum(in.Upload)
	return err == nil && sum == in.SHA256
}

func (k *Kernel) uploadSum(id string) (string, error) {
	p, err := k.UploadPath(id)
	if err != nil {
		return "", err
	}
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
