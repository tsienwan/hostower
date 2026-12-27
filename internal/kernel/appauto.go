package kernel

import (
	"context"
	"encoding/json"
	"time"

	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

// ---------- 应用更新自动执行 ----------
//
// 所有者打开“应用更新自动执行”以后，“应用自动更新”发起的更新请求不用再等人批准。
// 这是一种很窄的按策略放行，条件一个都不能少（appRelease）：
//   - 开关是所有者在网页上当场验证后打开的（网关负责“当场验证”，这里再核对是人、从网页来、等级上限到 L3），默认关闭；
//   - 请求是系统身份 AppUpdateActorID 提交的普通命令，等级是 L1 或所有目标已单独授权的 L2，没有暂停；
//   - 不带一次性凭据、不是定时任务；
//   - 目标都不是模拟主机。
// L2 须核对服务器构造的实例清单；L3、人发起的请求、别的系统身份都照常等人批。放行写 approval.app_update，写不进审计就照常等人批。

// AppUpdateActorID 是“应用自动更新”发起人的身份。只有网关的自动发起更新用它。
const AppUpdateActorID = "system:app-updates"

// AppApprover 是按“应用更新自动执行”放行时批准记录和审计里的“批准人”。
const AppApprover = "应用更新自动执行"

const appAutoKey = "apps.auto"

// AppAutoSetting 是“应用更新自动执行”开关：谁在什么时候改的。
type AppAutoSetting struct {
	On bool      `json:"on"`
	By string    `json:"by,omitempty"`
	At time.Time `json:"at,omitempty"`
}

func (k *Kernel) loadAppAuto() {
	var val string
	var s AppAutoSetting
	if err := k.db.QueryRow("SELECT value FROM settings WHERE key = ?", appAutoKey).Scan(&val); err == nil && json.Unmarshal([]byte(val), &s) == nil {
		k.appAuto.Store(&s)
		return
	}
	k.appAuto.Store(&AppAutoSetting{})
}

// AppAuto 返回“应用更新自动执行”开关的当前状态。
func (k *Kernel) AppAuto() AppAutoSetting {
	if s := k.appAuto.Load(); s != nil {
		return *s
	}
	return AppAutoSetting{}
}

// SetAppAuto 打开或关闭“应用更新自动执行”。只有所有者能在网页上改，每次改动都写审计，写不进就不改。
func (k *Kernel) SetAppAuto(ctx context.Context, by Actor, on bool) error {
	if err := k.checkTierActor(by); err != nil {
		return err
	}
	k.appAutoMu.Lock()
	defer k.appAutoMu.Unlock()
	msg := "关闭应用更新自动执行"
	if on {
		msg = "打开应用更新自动执行：应用自动更新发起的 L1 更新请求不再等人批准"
	}
	if _, err := k.audit.Append(ctx, audit.Entry{Type: "system.app_auto", Actor: by.Name, Entry: by.Entry,
		Message: msg, Detail: map[string]any{"on": on, "previous": k.AppAuto().On}}); err != nil {
		return err
	}
	s := AppAutoSetting{On: on, By: by.Name, At: time.Now().UTC()}
	b, _ := json.Marshal(s)
	if _, err := k.db.Exec(`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, appAutoKey, string(b)); err != nil {
		return err
	}
	k.appAuto.Store(&s)
	k.Publish(Event{Type: "system", Data: map[string]any{"appAuto": on}})
	return nil
}

// appRelease 看一个刚提交的请求能不能按“应用更新自动执行”放行。能放行时返回依据（写进审计和批准记录）。
func (k *Kernel) appRelease(r *Request) (string, bool) {
	s := k.AppAuto()
	if !s.On || r.Kind != "command" || r.Actor.Kind != System || r.Actor.ID != AppUpdateActorID || r.Actor.Entry != "schedule" || (r.Level != risk.L1 && r.Level != risk.L2) ||
		r.OneTime != "" || r.Schedule != "" || k.paused.Load() || len(r.Targets) == 0 {
		return "", false
	}
	inv := k.Inventory()
	for _, t := range r.Targets {
		h, ok := inv.Host(t.Host)
		if !ok || h.Executor == "sim" {
			return "", false
		}
	}
	if r.Level == risk.L2 {
		return k.appL2Release(r)
	}
	return "应用更新自动执行由 " + s.By + " 于 " + s.At.Format("2006-01-02 15:04") + " UTC 打开", true
}
