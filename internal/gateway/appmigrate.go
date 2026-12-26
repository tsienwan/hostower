package gateway

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

// 应用迁移：把一个容器应用连同选中的数据从一台主机搬到另一台。
//
// 这里和应用市场的其他操作一样没有自己的执行通道：检查是内核的只读查询（Query），
// 迁移本身渲染成一个分步请求交给内核（SubmitPlan）——判级、审批、执行、回滚、审计都在内核里。
// 每次预览和提交都重新检查两台主机，不信页面带回来的结果。

type appMigrateBody struct {
	From     string `json:"from"`
	Instance string `json:"instance"`
	To       string `json:"to"`
	// Addr 是新主机用来连旧主机的 SSH 地址（IP 或域名，可以带端口）；空表示用查到的公网地址。
	Addr string `json:"addr"`
	// Items 是选中要迁移的数据（volume:名字 / path:名字）；Mode 是 check 时不带它表示全选。
	Items []string `json:"items"`
	// Secrets 是“参数名 → 应用密钥名”：应用有密钥时，新主机上的 .env 从凭据库重新写，不从旧主机搬。
	Secrets map[string]string `json:"secrets"`
	// Ack 表示发起人已经看过“不会迁移”的那些内容。
	Ack  bool   `json:"ack"`
	Mode string `json:"mode"` // check | preview | submit
}

// migrateSecret 是迁移时要重新选择的一个应用密钥。
type migrateSecret struct {
	Name  string `json:"name"`
	Title string `json:"title"`
}

type migrateStepView struct {
	Title   string     `json:"title"`
	Host    string     `json:"host"`
	Command string     `json:"command"`
	Undo    string     `json:"undo,omitempty"`
	Level   risk.Level `json:"level"`
}

// migrateView 是检查结果。Blockers 是不能迁移的原因（代码，页面按语言显示）；Warnings 非空时要发起人确认看过。
type migrateView struct {
	App      string              `json:"app"`
	Version  string              `json:"version"`
	Source   *apps.MigrateSource `json:"source"`
	Target   *apps.MigrateTarget `json:"target"`
	Addr     string              `json:"addr"`
	Secrets  []migrateSecret     `json:"secrets"`
	Blockers []string            `json:"blockers"`
	Warnings []string            `json:"warnings"`
	// NeedKB 是选中的数据大概要占的空间（估算，查不到大小的不算）。
	NeedKB int64             `json:"needKB"`
	Level  risk.Level        `json:"level,omitempty"`
	Steps  []migrateStepView `json:"steps,omitempty"`
}

// sizeKB 把 docker 和 du 给人看的大小（20.97MB、8.0K、1.2G）换算成 KB；看不懂的算 0。
func sizeKB(s string) int64 {
	i := 0
	for i < len(s) && (s[i] >= '0' && s[i] <= '9' || s[i] == '.') {
		i++
	}
	n, err := strconv.ParseFloat(s[:i], 64)
	if err != nil {
		return 0
	}
	switch strings.ToUpper(strings.TrimSuffix(strings.TrimSuffix(s[i:], "B"), "i")) {
	case "", "B":
		return int64(n / 1024)
	case "K":
		return int64(n)
	case "M":
		return int64(n * 1024)
	case "G":
		return int64(n * 1024 * 1024)
	case "T":
		return int64(n * 1024 * 1024 * 1024)
	}
	return 0
}

// splitSSHAddr 把“地址[:端口]”拆开；没写端口就是 22。
func splitSSHAddr(s string) (string, int, error) {
	s = strings.TrimSpace(s)
	host, port := s, 22
	if h, p, err := net.SplitHostPort(s); err == nil {
		n, err := strconv.Atoi(p)
		if err != nil {
			return "", 0, errors.New("SSH 端口不对")
		}
		host, port = h, n
	}
	if net.ParseIP(host) == nil && strings.Contains(host, ":") {
		return "", 0, errors.New("SSH 地址不对：只写 IP 或域名，可以带端口")
	}
	return host, port, nil
}

// sshAddrOf 定下另一台主机用哪个地址连 h：页面填的优先；没填就用查到的公网地址，端口取面板连它用的那个。
// shown 是页面上显示的写法，没有地址时为空。
func sshAddrOf(h inventory.Host, ip, override string) (addr string, port int, shown string, err error) {
	addr, port = ip, 22
	if _, p, err := net.SplitHostPort(h.Addr); err == nil {
		if n, err := strconv.Atoi(p); err == nil {
			port = n
		}
	}
	if strings.TrimSpace(override) != "" {
		if addr, port, err = splitSSHAddr(override); err != nil {
			return "", 0, "", err
		}
	}
	if shown = addr; addr != "" && port != 22 {
		shown = net.JoinHostPort(addr, strconv.Itoa(port))
	}
	return addr, port, shown, nil
}

// planSteps 把渲染好的步骤变成分步请求里的步骤和页面上的预览；hosts 是“src / dst”各是哪台主机，env 是要写 .env 的那一步的标准输入。
// 每一步的等级取命令和回滚命令里高的那个，和提交后内核判的一样。
func (s *Server) planSteps(steps []apps.MigrateStep, hosts map[string]string, env *kernel.Input) (out []kernel.PlanStep, view []migrateStepView, level risk.Level) {
	inv := s.Kernel.Inventory()
	for _, st := range steps {
		ps := kernel.PlanStep{Title: st.Title, Host: hosts[st.On], Command: st.Command, Undo: st.Undo, Timeout: st.Timeout, StdinFrom: st.StdinFrom}
		if st.Env {
			ps.Input = env
		}
		h, _ := inv.Host(ps.Host)
		lvl, _ := s.Kernel.Assess(h, ps.Command, risk.L0)
		if ps.Undo != "" {
			ul, _ := s.Kernel.Assess(h, ps.Undo, risk.L0)
			lvl = risk.Max(lvl, ul)
		}
		level = risk.Max(level, lvl)
		out = append(out, ps)
		view = append(view, migrateStepView{Title: ps.Title, Host: ps.Host, Command: ps.Command, Undo: ps.Undo, Level: lvl})
	}
	return out, view, level
}

// composeInstance 从主机上的记录里找一个容器应用的实例，连同它的容器名。迁移和备份都从这里开始。
func (s *Server) composeInstance(ctx context.Context, a kernel.Actor, host, instance string) (*installedView, []string, error) {
	var inst *installedView
	for _, ha := range s.installedRecords(ctx, a, []string{host}) {
		if ha.Error != "" {
			return nil, nil, errors.New(ha.Host + "：" + ha.Error)
		}
		for i := range ha.Installed {
			if ha.Installed[i].Instance == instance {
				inst = &ha.Installed[i]
			}
		}
	}
	switch {
	case inst == nil:
		return nil, nil, errors.New(host + " 上没有实例 " + instance)
	case inst.Type != apps.TypeCompose:
		return nil, nil, errors.New("只有容器应用能迁移和备份")
	case inst.MovedTo != "":
		return nil, nil, errors.New("这个实例已经迁到 " + inst.MovedTo + " 了")
	}
	names := make([]string, len(inst.Containers))
	for i, c := range inst.Containers {
		names[i] = c.Name
	}
	return inst, names, nil
}

// planMigrate 检查两台主机，算出这次迁移能不能做、要提醒什么；mode 不是 check 时还渲染出步骤。
func (s *Server) planMigrate(ctx context.Context, a kernel.Actor, in appMigrateBody) (*migrateView, *kernel.PlanSpec, error) {
	if !apps.InstanceRe.MatchString(in.Instance) {
		return nil, nil, errors.New("实例名不合法")
	}
	if in.From == in.To {
		return nil, nil, errors.New("新主机和旧主机不能是同一台")
	}
	inv := s.Kernel.Inventory()
	fromHost, ok := inv.Host(in.From)
	if !ok {
		return nil, nil, errors.New("主机 " + in.From + " 不存在")
	}
	if _, ok := inv.Host(in.To); !ok {
		return nil, nil, errors.New("主机 " + in.To + " 不存在")
	}
	// 实例是什么应用、有哪些容器，以旧主机上的记录为准。
	inst, names, err := s.composeInstance(ctx, a, in.From, in.Instance)
	if err != nil {
		return nil, nil, err
	}
	if inst.Binding != nil {
		return nil, nil, errors.New(bindingConflict)
	}
	if inst.App == "aleph" || inst.App == "prowlarr" {
		ha := s.installedRecords(ctx, a, []string{in.From})[0]
		if ha.Error != "" {
			return nil, nil, errors.New(ha.Error)
		}
		if err := linkedSearch(ha, in.Instance); err != nil {
			return nil, nil, err
		}
	}
	cmd, err := apps.MigrateSourceCommand(in.Instance, names)
	if err != nil {
		return nil, nil, err
	}
	out, _, err := s.Kernel.Query(ctx, a, in.From, cmd)
	if err != nil {
		return nil, nil, errors.New(in.From + "：" + err.Error())
	}
	src, err := apps.ParseMigrateSource(in.Instance, out)
	if err != nil {
		return nil, nil, err
	}

	view := &migrateView{App: inst.App, Version: inst.Version, Source: src, Secrets: []migrateSecret{}, Blockers: []string{}, Warnings: []string{}}
	addr, port, shown, err := sshAddrOf(fromHost, src.IP, in.Addr)
	if err != nil {
		return nil, nil, err
	}
	view.Addr = shown
	tcmd, err := apps.MigrateTargetCommand(in.Instance, src.HostMounts, addr, port)
	if err != nil {
		return nil, nil, err
	}
	tout, _, err := s.Kernel.Query(ctx, a, in.To, tcmd)
	if err != nil {
		return nil, nil, errors.New(in.To + "：" + err.Error())
	}
	tg, err := apps.ParseMigrateTarget(tout, src.HostMounts, src.HostKey)
	if err != nil {
		return nil, nil, err
	}
	view.Target = tg

	// 选中的数据：检查时没带选择就是全选。
	avail := map[string]apps.MigrateItem{}
	for _, it := range src.Items {
		avail[it.Kind+":"+it.Name] = it
	}
	chosen := in.Items
	if in.Mode == "check" && in.Items == nil {
		for _, it := range src.Items {
			chosen = append(chosen, it.Kind+":"+it.Name)
		}
	}
	m := &apps.Migration{Rec: inst.Record, Compose: src.Compose, Images: src.Images, SrcAddr: addr, SrcPort: port, SrcUser: src.User,
		SrcHostKey: src.HostKey, TargetIP: tg.From, To: in.To}
	if app, ok := s.apps.Get(inst.App); ok && app.Memory {
		if m.Memory, err = apps.ParseMemory(inst.Record); err != nil {
			return nil, nil, errors.New(in.Instance + " 的“记忆”名单读不出来，先不要迁移：看看 " + in.From + " 上这个应用目录里的 config.json")
		}
		m.Rec.Config = nil
	}
	seen := map[string]bool{}
	for _, key := range chosen {
		it, ok := avail[key]
		if !ok {
			return nil, nil, errors.New("旧主机上没有这一项数据：" + key)
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		view.NeedKB += sizeKB(it.Size)
		if it.Kind == "volume" {
			m.Volumes = append(m.Volumes, it.Name)
		} else {
			m.Paths = append(m.Paths, it.Name)
		}
	}
	hasData := len(m.Volumes)+len(m.Paths) > 0

	// 应用的密钥：主机上只记了变量名，用的是哪条应用密钥要重新选。
	var input *kernel.Input
	if len(inst.Envs) > 0 {
		app, known := s.apps.Get(inst.App)
		if !known || app.Type != inst.Type {
			view.Blockers = append(view.Blockers, "unknown-app")
		} else {
			secrets := map[string]string{}
			for _, p := range app.Params {
				if p.Type != "secret" {
					continue
				}
				has := false
				for _, e := range inst.Envs {
					has = has || e == p.Env
				}
				if !has {
					continue
				}
				view.Secrets = append(view.Secrets, migrateSecret{Name: p.Name, Title: p.Title})
				if in.Mode == "preview" || in.Mode == "submit" {
					name := in.Secrets[p.Name]
					if !apps.SecretNameRe.MatchString(name) {
						return nil, nil, errors.New(p.Title + "：请选择一个应用密钥")
					}
					secrets[p.Env] = name
				}
			}
			if len(view.Secrets) != len(inst.Envs) {
				view.Blockers = append(view.Blockers, "unknown-app")
			} else if len(secrets) > 0 {
				pt := plannedTarget{}
				if err := s.attachSecrets(&pt, in.Instance, secrets); err != nil {
					return nil, nil, err
				}
				input = pt.input
			}
		}
		m.HasEnv = true
	}

	// 不能迁移的原因。
	block := func(cond bool, code string) {
		if cond {
			view.Blockers = append(view.Blockers, code)
		}
	}
	block(!tg.Docker || !tg.Compose, "no-docker")
	block(!apps.SameArch(src.Arch, tg.Arch), "arch")
	block(tg.Exists, "exists")
	block(len(tg.Volumes) > 0, "stale-volumes")
	for _, img := range src.Images {
		if img.Pull == "" {
			block(true, "no-digest")
			break
		}
	}
	if hasData {
		block(!tg.SSH, "no-ssh")
		block(src.HostKey == "", "no-hostkey")
		block(addr == "", "no-addr")
		if addr != "" && src.HostKey != "" {
			block(tg.Reach == "unreachable", "unreachable")
			block(tg.Reach == "mismatch", "mismatch")
		}
		block(tg.FreeKB > 0 && view.NeedKB*2 > tg.FreeKB, "disk")
	}
	// 要确认看过的：不会迁移的东西。
	warn := func(cond bool, code string) {
		if cond {
			view.Warnings = append(view.Warnings, code)
		}
	}
	anon := false
	for _, mt := range src.Mounts {
		anon = anon || mt.Class == "anon"
	}
	warn(len(src.HostMounts) > 0, "host-mounts")
	warn(anon, "anon")
	warn(src.LooseCount > 0, "loose")
	warn(len(src.Skipped) > 0, "skipped")
	warn(len(chosen) < len(src.Items), "partial")
	sort.Strings(view.Warnings)

	if in.Mode != "preview" && in.Mode != "submit" {
		return view, nil, nil
	}
	if len(view.Blockers) > 0 {
		return view, nil, nil
	}
	steps, err := m.Steps()
	if err != nil {
		return nil, nil, err
	}
	title := inst.App
	if app, ok := s.apps.Get(inst.App); ok {
		title = app.Title
	}
	spec := &kernel.PlanSpec{Intent: "把应用 " + title + "（" + inst.Version + "）从 " + in.From + " 迁到 " + in.To, Snippet: "app-migrate:" + inst.App + "@" + inst.Version}
	spec.Steps, view.Steps, view.Level = s.planSteps(steps, map[string]string{"src": in.From, "dst": in.To}, input)
	return view, spec, nil
}

// appMigrate 检查、预览或提交一次迁移。
func (s *Server) appMigrate(w http.ResponseWriter, r *http.Request) {
	var in appMigrateBody
	if !readJSON(w, r, &in) {
		return
	}
	switch in.Mode {
	case "check", "preview", "submit":
	default:
		writeErr(w, 400, "未知的操作")
		return
	}
	a := actor(sessionOf(r))
	view, spec, err := s.planMigrate(r.Context(), a, in)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if in.Mode != "submit" {
		writeJSON(w, 200, map[string]any{"check": view})
		return
	}
	switch {
	case len(view.Blockers) > 0:
		writeErr(w, 400, "现在不能迁移：检查没有通过，请重新检查")
		return
	case len(view.Warnings) > 0 && !in.Ack:
		writeErr(w, 400, "请先确认已经看过不会迁移的内容")
		return
	}
	req, err := s.Kernel.SubmitPlan(r.Context(), a, *spec)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"request": req})
}
