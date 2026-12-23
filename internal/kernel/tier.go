package kernel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

// ---------- 主机的档位 ----------
//
// 所有者可以给主机设档位，让 AI 发起的请求少等人批：
//   - 审批（出厂默认）：照常等人批；
//   - 自动：AI 发起的 L1 按策略放行；
//   - 完全放开：AI 发起的 L1、L2 按策略放行。
//
// 只作用于 AI 发起的请求；L3、人发起的请求、交互终端都不受影响。一次请求涉及的每台主机都允许才放行。
// 档位只能由所有者在网页上当场验证后修改（网关负责“所有者”和“当场验证”，这里再核对一遍是人、从网页来、等级上限到 L3），
// 每次改动都写审计；按策略放行写 approval.policy。面板自己所在的主机（local）没单独设过时固定按“审批”。
//
// 档位也可以按助手设（一个助手就是一个 MCP 令牌，按令牌名称认）：给它设默认，或者给它在某台主机上单独设。
// AI 发起的请求在每台主机上按“助手在这台主机上的设定 → 助手的默认 → 主机的档位 → 默认档位”取第一个设过的；
// local 不受助手默认的影响，只认单独设在它上面的。

// PolicyApprover 是按档位放行时批准记录和审计里的“批准人”。
const PolicyApprover = "策略批准"

// Tier 是主机的档位。
type Tier string

const (
	TierAsk  Tier = "ask"
	TierAuto Tier = "auto"
	TierFull Tier = "full"
)

func (t Tier) valid() bool { return t == TierAsk || t == TierAuto || t == TierFull }

// allows 是这一档按策略放行的最高等级（L0 表示不放行任何需要批准的请求）。
func (t Tier) allows() risk.Level {
	switch t {
	case TierAuto:
		return risk.L1
	case TierFull:
		return risk.L2
	}
	return risk.L0
}

// TierSetting 是一次档位设定：谁在什么时候设的。
type TierSetting struct {
	Tier Tier      `json:"tier"`
	By   string    `json:"by,omitempty"`
	At   time.Time `json:"at,omitempty"`
}

// HostTier 是一台主机实际生效的档位，以及它从哪来。
type HostTier struct {
	TierSetting
	// Source：agent-host（这个助手在这台主机上的设定）| agent（这个助手的默认）|
	// host（这台主机单独设的）| default（跟随默认）| local（面板所在的主机，没单独设过时固定按审批）
	Source string `json:"source"`
	// Agent 是按助手设定时的助手名称。
	Agent string `json:"agent,omitempty"`
}

var (
	ErrTierInvalid = errors.New("档位只能是审批、自动、完全放开之一")
	ErrTierOwner   = errors.New("档位只有所有者能在网页上修改")
)

const (
	tierDefaultKey  = "tier.default"
	tierHostPrefix  = "tier.host:"
	tierAgentPrefix = "tier.agent:"
)

// agentNameRe 和 MCP 令牌的名称规则一致；不含 @，所以“助手@主机”拆得开。
var agentNameRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,40}$`)

// loadTiers 在启动时读出档位设定。
func (k *Kernel) loadTiers() error {
	k.tierMu.Lock()
	defer k.tierMu.Unlock()
	k.tierDefault = TierSetting{Tier: TierAsk}
	k.tierHosts = map[string]TierSetting{}
	k.tierAgents = map[string]TierSetting{}
	rows, err := k.db.Query(`SELECT key, value FROM settings WHERE key = ? OR key LIKE ? OR key LIKE ?`, tierDefaultKey, tierHostPrefix+"%", tierAgentPrefix+"%")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var key, val string
		if err := rows.Scan(&key, &val); err != nil {
			return err
		}
		var ts TierSetting
		if json.Unmarshal([]byte(val), &ts) != nil || !ts.Tier.valid() {
			continue // 看不懂的设定当作没设：落回更严的一边
		}
		switch {
		case key == tierDefaultKey:
			k.tierDefault = ts
		case strings.HasPrefix(key, tierAgentPrefix):
			k.tierAgents[strings.TrimPrefix(key, tierAgentPrefix)] = ts
		default:
			k.tierHosts[strings.TrimPrefix(key, tierHostPrefix)] = ts
		}
	}
	return rows.Err()
}

// Tiers 返回默认档位和单独设过的主机。
func (k *Kernel) Tiers() (TierSetting, map[string]TierSetting) {
	k.tierMu.RLock()
	defer k.tierMu.RUnlock()
	hosts := make(map[string]TierSetting, len(k.tierHosts))
	for h, ts := range k.tierHosts {
		hosts[h] = ts
	}
	return k.tierDefault, hosts
}

// TierOf 是一台主机实际生效的档位（不看助手）。
func (k *Kernel) TierOf(h inventory.Host) HostTier {
	return k.TierFor("", h)
}

// TierFor 是某个助手在一台主机上实际生效的档位；agent 为空时只看主机。
func (k *Kernel) TierFor(agent string, h inventory.Host) HostTier {
	k.tierMu.RLock()
	defer k.tierMu.RUnlock()
	if agent != "" {
		if ts, ok := k.tierAgents[agent+"@"+h.Name]; ok {
			return HostTier{TierSetting: ts, Source: "agent-host", Agent: agent}
		}
		if ts, ok := k.tierAgents[agent]; ok && h.Executor != "local" {
			return HostTier{TierSetting: ts, Source: "agent", Agent: agent}
		}
	}
	if ts, ok := k.tierHosts[h.Name]; ok {
		return HostTier{TierSetting: ts, Source: "host"}
	}
	if h.Executor == "local" {
		return HostTier{TierSetting: TierSetting{Tier: TierAsk}, Source: "local"}
	}
	return HostTier{TierSetting: k.tierDefault, Source: "default"}
}

func (k *Kernel) checkTierActor(by Actor) error {
	if by.Kind != Human || by.Entry != "web" || by.MaxLevel < risk.L3 {
		return ErrTierOwner
	}
	return nil
}

// SetDefaultTier 设默认档位（没单独设过的主机跟随它）。
func (k *Kernel) SetDefaultTier(ctx context.Context, by Actor, t Tier) error {
	if err := k.checkTierActor(by); err != nil {
		return err
	}
	if !t.valid() {
		return ErrTierInvalid
	}
	k.tierMu.Lock()
	defer k.tierMu.Unlock()
	prev := k.tierDefault.Tier
	if _, err := k.audit.Append(ctx, audit.Entry{Type: "system.tier", Actor: by.Name, Entry: by.Entry,
		Message: "默认档位：" + tierName(prev) + " → " + tierName(t), Detail: map[string]any{"scope": "default", "tier": t, "previous": prev}}); err != nil {
		return err
	}
	ts := TierSetting{Tier: t, By: by.Name, At: time.Now().UTC()}
	b, _ := json.Marshal(ts)
	if _, err := k.db.Exec(`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, tierDefaultKey, string(b)); err != nil {
		return err
	}
	k.tierDefault = ts
	k.Publish(Event{Type: "system", Data: map[string]any{"tiers": true}})
	return nil
}

// SetHostTier 给一台主机单独设档位；t 为空表示改回跟随默认。
func (k *Kernel) SetHostTier(ctx context.Context, by Actor, host string, t Tier) error {
	if err := k.checkTierActor(by); err != nil {
		return err
	}
	if t != "" && !t.valid() {
		return ErrTierInvalid
	}
	if _, ok := k.Inventory().Host(host); !ok {
		return errors.New("主机 " + host + " 不存在")
	}
	k.tierMu.Lock()
	defer k.tierMu.Unlock()
	prev, had := k.tierHosts[host]
	from := "跟随默认"
	if had {
		from = tierName(prev.Tier)
	}
	to := "跟随默认"
	if t != "" {
		to = tierName(t)
	}
	if _, err := k.audit.Append(ctx, audit.Entry{Type: "system.tier", Actor: by.Name, Entry: by.Entry,
		Message: "主机 " + host + " 的档位：" + from + " → " + to, Detail: map[string]any{"scope": "host", "host": host, "tier": t, "previous": prev.Tier}}); err != nil {
		return err
	}
	key := tierHostPrefix + host
	if t == "" {
		if _, err := k.db.Exec(`DELETE FROM settings WHERE key = ?`, key); err != nil {
			return err
		}
		delete(k.tierHosts, host)
	} else {
		ts := TierSetting{Tier: t, By: by.Name, At: time.Now().UTC()}
		b, _ := json.Marshal(ts)
		if _, err := k.db.Exec(`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, string(b)); err != nil {
			return err
		}
		k.tierHosts[host] = ts
	}
	k.Publish(Event{Type: "system", Data: map[string]any{"tiers": true}})
	return nil
}

func tierName(t Tier) string {
	switch t {
	case TierAuto:
		return "自动"
	case TierFull:
		return "完全放开"
	}
	return "审批"
}

// policyFor 看一个刚提交的请求能不能按档位放行。能放行时返回每台主机的依据（写进审计和批准记录）。
func (k *Kernel) policyFor(r *Request) (map[string]HostTier, bool) {
	if r.Actor.Kind != AI || r.Level <= risk.L0 || r.Level >= risk.L3 || r.Kind == "terminal" || k.paused.Load() {
		return nil, false
	}
	inv := k.Inventory()
	basis := map[string]HostTier{}
	agent := agentOf(r.Actor)
	for _, t := range r.Targets {
		h, ok := inv.Host(t.Host)
		if !ok {
			return nil, false
		}
		ht := k.TierFor(agent, h)
		if t.Level > ht.Tier.allows() {
			return nil, false
		}
		basis[t.Host] = ht
	}
	return basis, len(basis) > 0
}

// policyText 把放行依据写成一句话（显示在批准记录里）。
func policyText(basis map[string]HostTier) string {
	hosts := make([]string, 0, len(basis))
	for h := range basis {
		hosts = append(hosts, h)
	}
	sort.Strings(hosts)
	var parts []string
	for _, h := range hosts {
		ht := basis[h]
		s := h + "：" + tierName(ht.Tier)
		switch {
		case ht.Source == "agent-host":
			s += "（助手 " + ht.Agent + " 在这台主机上的设定，" + ht.By + " 于 " + ht.At.Format("2006-01-02 15:04") + " UTC 设定）"
		case ht.Source == "agent":
			s += "（助手 " + ht.Agent + " 的默认档位，" + ht.By + " 于 " + ht.At.Format("2006-01-02 15:04") + " UTC 设定）"
		case ht.Source == "default" && ht.By == "":
			s += "（默认档位）"
		case ht.Source == "default":
			s += "（默认档位，" + ht.By + " 于 " + ht.At.Format("2006-01-02 15:04") + " UTC 设定）"
		case ht.By != "":
			s += "（" + ht.By + " 于 " + ht.At.Format("2006-01-02 15:04") + " UTC 设定）"
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, "；")
}

// ForgetHostTier 清除一台已经删掉的主机的档位设定，免得以后同名的新主机接着用旧主机的档位。
// 只对已经不在清单里的主机有效，所以它改不了任何现有主机的档位；清除也写审计。没设过时什么也不做。
func (k *Kernel) ForgetHostTier(ctx context.Context, by Actor, host string) (bool, error) {
	if err := k.checkTierActor(by); err != nil {
		return false, err
	}
	if _, ok := k.Inventory().Host(host); ok {
		return false, errors.New("主机 " + host + " 还在清单里")
	}
	k.tierMu.Lock()
	defer k.tierMu.Unlock()
	var agentKeys []string
	for key := range k.tierAgents {
		if strings.HasSuffix(key, "@"+host) {
			agentKeys = append(agentKeys, key)
		}
	}
	sort.Strings(agentKeys)
	if len(agentKeys) > 0 {
		if _, err := k.audit.Append(ctx, audit.Entry{Type: "system.tier", Actor: by.Name, Entry: by.Entry,
			Message: "主机 " + host + " 已删除，清除助手在它上面的档位", Detail: map[string]any{"scope": "agent", "host": host, "cleared": agentKeys, "deleted": true}}); err != nil {
			return false, err
		}
		for _, key := range agentKeys {
			if _, err := k.db.Exec(`DELETE FROM settings WHERE key = ?`, tierAgentPrefix+key); err != nil {
				return false, err
			}
			delete(k.tierAgents, key)
		}
	}
	prev, had := k.tierHosts[host]
	if !had {
		if len(agentKeys) > 0 {
			k.Publish(Event{Type: "system", Data: map[string]any{"tiers": true}})
		}
		return len(agentKeys) > 0, nil
	}
	if _, err := k.audit.Append(ctx, audit.Entry{Type: "system.tier", Actor: by.Name, Entry: by.Entry,
		Message: "主机 " + host + " 已删除，清除它的档位（" + tierName(prev.Tier) + "）", Detail: map[string]any{"scope": "host", "host": host, "tier": "", "previous": prev.Tier, "deleted": true}}); err != nil {
		return false, err
	}
	if _, err := k.db.Exec(`DELETE FROM settings WHERE key = ?`, tierHostPrefix+host); err != nil {
		return false, err
	}
	delete(k.tierHosts, host)
	k.Publish(Event{Type: "system", Data: map[string]any{"tiers": true}})
	return true, nil
}

// agentOf 是发起人对应的助手：只有 MCP 入口和会话入口的 AI 才算，名称就是令牌名称（网关在核对令牌之后构造，两种令牌的名称不会重复）。
func agentOf(a Actor) string {
	if a.Kind == AI && (a.Entry == "mcp" || a.Entry == "chatlink") {
		return a.Name
	}
	return ""
}

// AgentTierChange 是按助手设档位的一项：Host 为空表示这个助手的默认；Tier 为空表示清掉（改回跟随）。
type AgentTierChange struct {
	Agent string `json:"agent"`
	Host  string `json:"host,omitempty"`
	Tier  Tier   `json:"tier"`
}

// AgentTiers 返回按助手设过的档位，键是“助手”或“助手@主机”。
func (k *Kernel) AgentTiers() map[string]TierSetting {
	k.tierMu.RLock()
	defer k.tierMu.RUnlock()
	out := make(map[string]TierSetting, len(k.tierAgents))
	for key, ts := range k.tierAgents {
		out[key] = ts
	}
	return out
}

// SetAgentTiers 一次改若干项按助手的档位（批量修改写一条审计，列出每一项）。
// 助手是不是有效的令牌由网关核对；这里只核对名称、主机和档位。
func (k *Kernel) SetAgentTiers(ctx context.Context, by Actor, changes []AgentTierChange) error {
	if err := k.checkTierActor(by); err != nil {
		return err
	}
	if len(changes) == 0 || len(changes) > 1000 {
		return errors.New("一次最多改 1000 项，至少一项")
	}
	inv := k.Inventory()
	seen := map[string]bool{}
	for _, c := range changes {
		if !agentNameRe.MatchString(c.Agent) {
			return errors.New("助手名称不对：" + c.Agent)
		}
		if c.Tier != "" && !c.Tier.valid() {
			return ErrTierInvalid
		}
		if c.Host != "" {
			if _, ok := inv.Host(c.Host); !ok {
				return errors.New("主机 " + c.Host + " 不存在")
			}
		}
		key := tierAgentKey(c.Agent, c.Host)
		if seen[key] {
			return errors.New("同一项改了两次：" + key)
		}
		seen[key] = true
	}
	k.tierMu.Lock()
	defer k.tierMu.Unlock()
	var items []map[string]any
	var lines []string
	for _, c := range changes {
		key := tierAgentKey(c.Agent, c.Host)
		prev, had := k.tierAgents[key]
		from, to := "跟随", "跟随"
		if had {
			from = tierName(prev.Tier)
		}
		if c.Tier != "" {
			to = tierName(c.Tier)
		}
		if from == to {
			continue
		}
		where := "默认"
		if c.Host != "" {
			where = c.Host
		}
		items = append(items, map[string]any{"agent": c.Agent, "host": c.Host, "tier": c.Tier, "previous": prev.Tier})
		lines = append(lines, c.Agent+"（"+where+"）："+from+" → "+to)
	}
	if len(items) == 0 {
		return nil
	}
	msg := "助手的档位：" + strings.Join(lines, "；")
	if len(lines) > 5 {
		msg = fmt.Sprintf("批量修改助手的档位：%d 项", len(lines)) // 每一项在详情里
	}
	if _, err := k.audit.Append(ctx, audit.Entry{Type: "system.tier", Actor: by.Name, Entry: by.Entry,
		Message: msg, Detail: map[string]any{"scope": "agent", "changes": items}}); err != nil {
		return err
	}
	now := time.Now().UTC()
	for _, c := range changes {
		key := tierAgentKey(c.Agent, c.Host)
		if c.Tier == "" {
			if _, err := k.db.Exec(`DELETE FROM settings WHERE key = ?`, tierAgentPrefix+key); err != nil {
				return err
			}
			delete(k.tierAgents, key)
			continue
		}
		if prev, ok := k.tierAgents[key]; ok && prev.Tier == c.Tier {
			continue
		}
		ts := TierSetting{Tier: c.Tier, By: by.Name, At: now}
		b, _ := json.Marshal(ts)
		if _, err := k.db.Exec(`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, tierAgentPrefix+key, string(b)); err != nil {
			return err
		}
		k.tierAgents[key] = ts
	}
	k.Publish(Event{Type: "system", Data: map[string]any{"tiers": true}})
	return nil
}

// ForgetAgentTiers 清掉一个助手的全部档位设定（吊销它的令牌时调用），写审计。没设过时什么也不做。
func (k *Kernel) ForgetAgentTiers(ctx context.Context, by Actor, agent string) error {
	if err := k.checkTierActor(by); err != nil {
		return err
	}
	k.tierMu.Lock()
	defer k.tierMu.Unlock()
	var keys []string
	for key := range k.tierAgents {
		if key == agent || strings.HasPrefix(key, agent+"@") {
			keys = append(keys, key)
		}
	}
	if len(keys) == 0 {
		return nil
	}
	sort.Strings(keys)
	if _, err := k.audit.Append(ctx, audit.Entry{Type: "system.tier", Actor: by.Name, Entry: by.Entry,
		Message: "助手 " + agent + " 的令牌已吊销，清除它的档位", Detail: map[string]any{"scope": "agent", "agent": agent, "cleared": keys}}); err != nil {
		return err
	}
	for _, key := range keys {
		if _, err := k.db.Exec(`DELETE FROM settings WHERE key = ?`, tierAgentPrefix+key); err != nil {
			return err
		}
		delete(k.tierAgents, key)
	}
	k.Publish(Event{Type: "system", Data: map[string]any{"tiers": true}})
	return nil
}

func tierAgentKey(agent, host string) string {
	if host == "" {
		return agent
	}
	return agent + "@" + host
}
