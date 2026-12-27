package gateway

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/risk"
	"github.com/tsienwan/hostower/internal/netcfg"
)

// 应用市场没有自己的执行通道：目录是编进可执行文件的清单，“已安装”是内核的只读查询，
// 安装、启停、卸载都渲染成每台主机上的一条命令，走和手敲命令完全相同的判级、审批、审计。
// 批量操作是一个请求（每台主机的命令可以不同，摘要覆盖每一条），一次审批。

const maxAppTargets = 50

type appView struct {
	*apps.App
	Permissions []risk.Finding `json:"permissions"`
	// Private 表示不适合对公网开放（清单的 guide.private）：表单里的监听地址不给 0.0.0.0。
	Private bool `json:"private,omitempty"`
}

func (s *Server) appCatalog(w http.ResponseWriter, r *http.Request) {
	list := []appView{}
	for _, a := range s.apps.List() {
		p := a.Permissions()
		if p == nil {
			p = []risk.Finding{}
		}
		list = append(list, appView{App: a, Permissions: p, Private: a.Guide != nil && a.Guide.Private})
	}
	writeJSON(w, 200, map[string]any{"apps": list, "categories": apps.Categories})
}

type hostApps struct {
	Host      string          `json:"host"`
	Installed []installedView `json:"installed"`
	// Copies 是从别的主机复制到这台主机上的应用备份。
	Copies []apps.BackupCopy `json:"copies,omitempty"`
	Error  string            `json:"error,omitempty"`
}

type installedView struct {
	apps.Installed
	// 清单追平时列表按等价版本展示，自动审批去重仍用主机记录里的版本。
	recordVersion string
	newTags       map[string]string // 自动更新按仓库核对，不能只比较第一个新标签
	tagErr        error
	// 只给界面用。原始清单和标签仍用于更新、审批、去重。
	ImageVersion string `json:"imageVersion,omitempty"`
	ImageUpdate  string `json:"imageUpdate,omitempty"`
	// 只在供所有者选择的候选列表中标明同机 Prowlarr 占用情况。
	SearchOwner string `json:"searchOwner,omitempty"`
	// Update 是可以更新到的版本；没有更新时为空。
	Update string `json:"update,omitempty"`
	// Known 表示目录里有这个应用（没有的不能更新，只能启停和卸载）。
	Known bool `json:"known"`
	// Memory 表示它是长期记忆服务：菜单里有“记忆”，停止、卸载、恢复备份前多说明一句。
	Memory bool `json:"memory,omitempty"`
	// Blocked 是有新版本、但不能原地升级过去（数据格式不兼容）时的那个版本；这时 Update 为空。
	Blocked string `json:"blocked,omitempty"`
	// Rebuilt 表示版本没变、但镜像标签在仓库里指向了新的构建（比如 :2 从 2.5.10 换成了 2.5.11）：更新就是重新拉取。
	Rebuilt bool `json:"rebuilt,omitempty"`
	// Remote 是仓库里的摘要（拼起来）：自动发起更新据此区分“同一个新构建”有没有提醒过。
	Remote string `json:"-"`
	// Upstream 是上游出现、但目录还没收录的大版本标签，只提示，不提供一键更新。
	Upstream string `json:"upstream,omitempty"`
	// Newer 是同一大版本里上游已经发布、但目录还没收录的版本（固定版本标签，比如 v3.11.0 → v3.12.0）：
	// 更新时换成这个标签（见 apps.Registry.UpstreamTags），自动发起更新也会发起。
	Newer string `json:"newer,omitempty"`
	// Guide 是按这个实例的参数渲染好的上手指南（访问入口、初始账号、接下来几步）。
	Guide *apps.GuideView `json:"guide,omitempty"`
	// Panel 是所有者给这个实例设的面板地址（没设时为空，按钮按清单和参数拼）。
	Panel *apps.PanelSetting `json:"panel,omitempty"`
	// Backup 是数据的备份概况；没有数据的应用没有这一项。
	Backup *appBackupBrief `json:"backup,omitempty"`
	// Backups 是主机上这个应用有几份备份，连恢复前自动另存的：卸载时据此决定要不要问“连备份一起删除”。
	Backups int `json:"backups,omitempty"`
	// BackupSchedule 表示它设过定时备份（停用的不算）：卸载不会停掉定时任务。
	BackupSchedule bool `json:"backupSchedule,omitempty"`
}

// appBackupBrief 是列表上显示的备份情况。
type appBackupBrief struct {
	At        *time.Time `json:"at,omitempty"` // 最近一份备份；没有备份时为空
	Scheduled bool       `json:"scheduled,omitempty"`
	// Problem 表示定时备份没有按时做成（notify.BackupFailed 这几种）。
	Problem string `json:"problem,omitempty"`
}

// installedOn 在几台主机上并行查询已安装的实例，并查各实例有没有更新（要访问 npm 和镜像仓库）。
func (s *Server) installedOn(ctx context.Context, a kernel.Actor, hosts []string) []hostApps {
	return s.installedOnOpts(ctx, a, hosts, true)
}

// installedRecords 只读主机上的记录，不查更新：启停、改设置、读初始账号只需要知道装了什么。
func (s *Server) installedRecords(ctx context.Context, a kernel.Actor, hosts []string) []hostApps {
	return s.installedOnOpts(ctx, a, hosts, false)
}

func (s *Server) installedOnOpts(ctx context.Context, a kernel.Actor, hosts []string, checkUpdates bool) []hostApps {
	out := make([]hostApps, len(hosts))
	panels := s.appPanels()
	var scheds map[string]*backupSchedule
	if checkUpdates {
		scheds = s.backupSchedules()
	}
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i, h := range hosts {
		wg.Add(1)
		go func(i int, h string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			out[i] = hostApps{Host: h, Installed: []installedView{}}
			cmd := apps.DeploymentsCommand
			if checkUpdates {
				cmd += "; " + apps.BackupsCommand
			}
			res, _, err := s.Kernel.Query(ctx, a, h, cmd)
			if err != nil {
				out[i].Error = err.Error()
				return
			}
			list, digests := apps.ParseListDigests(res)
			apps.IndexMemoryPeers(list, h)
			briefs, copies, _ := apps.ParseBackups(res)
			out[i].Copies = copies
			for _, x := range list {
				v := installedView{Installed: x}
				if x.Type == apps.TypeCompose {
					v.Backups = briefs[x.Instance].Files
					sc := scheds[h+"/"+x.Instance]
					v.BackupSchedule = sc != nil && sc.Enabled
				}
				if b := briefs[x.Instance]; b.Data && x.Type == apps.TypeCompose && x.MovedTo == "" {
					v.Backup = &appBackupBrief{}
					if !b.Newest.IsZero() {
						v.Backup.At = &b.Newest
					}
					if sc := scheds[h+"/"+x.Instance]; sc != nil && sc.Enabled {
						v.Backup.Scheduled = true
						v.Backup.Problem, _ = s.backupProblem(sc, b.Newest, time.Now())
					}
				}
				if app, ok := s.apps.Get(x.App); ok && app.Type == x.Type {
					v.Known, v.Memory = true, app.Memory
					// 主机上记的参数不合法时渲染不出来：不显示指南，别的照常。
					v.Guide, _ = app.GuideFor(x.Record)
					if v.Guide != nil && hasPanel(v.Guide) {
						v.Panel = panels[h+"/"+x.Instance]
					}
					if !checkUpdates {
						out[i].Installed = append(out[i].Installed, v)
						continue
					}
					// 只在返回给列表和自动检查的副本上合并已收录的上游标签。
					v.recordVersion = x.Version
					v.Record = app.EffectiveRecord(x.Record)
					if t := s.appRegistry.Target(ctx, app); apps.Compare(t, v.Version) > 0 {
						if app.UpgradeBlocked(x.Version) {
							v.Blocked = t
						} else {
							v.Update = t
						}
					} else if v.Version == app.Version && app.Type == apps.TypeCompose {
						// 版本和目录一样：看镜像仓库里同一个标签有没有新构建、上游有没有新版本（同一大版本里的或新的大版本）。
						n := s.appRegistry.CheckImages(ctx, app.ImagesFor(v.Record), digests)
						v.Rebuilt, v.Remote, v.Upstream, v.Newer = n.Rebuilt, n.Remote, n.Major, n.Newer
						v.newTags, v.tagErr = n.NewTags, n.TagErr
					}
					v.ImageVersion, v.ImageUpdate = app.ImageVersions(v.Installed, v.Update, v.Newer)
				}
				out[i].Installed = append(out[i].Installed, v)
			}
		}(i, h)
	}
	wg.Wait()
	return out
}

func (s *Server) appInstalled(w http.ResponseWriter, r *http.Request) {
	var hosts []string
	seen := map[string]bool{}
	for _, h := range strings.Split(r.URL.Query().Get("hosts"), ",") {
		if h = strings.TrimSpace(h); h != "" && !seen[h] {
			seen[h] = true
			hosts = append(hosts, h)
		}
	}
	if len(hosts) == 0 {
		for _, h := range s.Kernel.Inventory().Hosts() {
			hosts = append(hosts, h.Name)
		}
	}
	if len(hosts) > maxAppTargets {
		writeErr(w, 400, "一次最多查询 "+strconv.Itoa(maxAppTargets)+" 台主机")
		return
	}
	if r.URL.Query().Get("peers") == "1" {
		if !ownerOnly(w, r) {
			return
		}
		rows := s.installedRecords(r.Context(), actor(sessionOf(r)), hosts)
		writeJSON(w, 200, map[string]any{"hosts": searchCandidates(rows)})
		return
	}
	list := s.installedOn(r.Context(), actor(sessionOf(r)), hosts)
	for _, ha := range list {
		for i := range ha.Installed {
			if sess := sessionOf(r); sess == nil || sess.User.Role != "owner" {
				ha.Installed[i].Binding = nil
			}
			// “记忆”的名单里有人名和密钥的引用：只经 appMemory 给所有者看。
			if app, ok := s.apps.Get(ha.Installed[i].App); ok && app.Memory {
				ha.Installed[i].Config = nil
			}
		}
	}
	writeJSON(w, 200, map[string]any{"hosts": list})
}

// appReveal 读一个实例的初始账号：清单里写好的一条只读命令（比如从容器日志里找第一次启动时生成的密码）。
// 实例是什么应用、什么参数，以主机上的 app.json 为准；命令照常过判级，不是 L0 就被内核拒绝。
func (s *Server) appReveal(w http.ResponseWriter, r *http.Request) {
	host, inst := r.URL.Query().Get("host"), r.URL.Query().Get("instance")
	if !apps.InstanceRe.MatchString(inst) {
		writeErr(w, 400, "实例名不合法")
		return
	}
	if _, ok := s.Kernel.Inventory().Host(host); !ok {
		writeErr(w, 404, "主机不存在")
		return
	}
	a := actor(sessionOf(r))
	ha := s.installedRecords(r.Context(), a, []string{host})[0]
	if ha.Error != "" {
		writeErr(w, 400, ha.Error)
		return
	}
	for _, x := range ha.Installed {
		if x.Instance != inst {
			continue
		}
		app, ok := s.apps.Get(x.App)
		if !ok || app.Type != x.Type {
			break
		}
		cmd, err := app.RevealCommand(x.Record)
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		out, _, err := s.Kernel.Query(r.Context(), a, host, cmd)
		if err != nil {
			fail(w, err)
			return
		}
		if len(out) > 4096 {
			out = out[len(out)-4096:]
		}
		out = strings.TrimSpace(out)
		writeSecret(w, 200, map[string]any{"output": out, "fields": app.RevealFields(out)})
		return
	}
	writeErr(w, 404, "这台主机上没有这个实例，或者它没有可以读取的初始信息")
}

// ---------- 安装 ----------

type appInstallTarget struct {
	Host     string            `json:"host"`
	Instance string            `json:"instance"`
	Params   map[string]string `json:"params"`
	Secrets  map[string]string `json:"secrets"` // 参数名 → 应用密钥名
	Version  string            `json:"version"`
	// AI 是 AI 命令行工具装完顺带做的配置（API Key、供应商、模型）；为空表示只装不配。
	AI *apps.AIConfig `json:"ai"`
}

type appInstallBody struct {
	App      string             `json:"app"`
	Targets  []appInstallTarget `json:"targets"`
	Preview  bool               `json:"preview"`
	Strategy kernel.Strategy    `json:"strategy"`
}

// plannedTarget 是一台主机上渲染好的命令。
type plannedTarget struct {
	updates                []kernel.AppUpdateTarget // 只有系统自动更新会在生成计划后填写
	host, command, compose string
	input                  *kernel.Input
	group                  string // 同一组的主机用同一份标准输入，可以并成一个请求
	// declared 是提交时声明的最低等级（判级只升不降：实际等级取它和判级结果里高的那个）。
	declared risk.Level
	timeout  time.Duration // 0 表示用默认的
}

func (s *Server) appInstall(w http.ResponseWriter, r *http.Request) {
	var in appInstallBody
	if !readJSON(w, r, &in) {
		return
	}
	a, ok := s.apps.Get(in.App)
	if !ok {
		writeErr(w, 404, "应用不存在")
		return
	}
	if len(in.Targets) == 0 || len(in.Targets) > maxAppTargets {
		writeErr(w, 400, "请选择 1 到 "+strconv.Itoa(maxAppTargets)+" 台主机")
		return
	}
	if a.Name == apps.SearchAdapter {
		if !ownerOnly(w, r) || !in.Preview && !s.requireVerified(w, r) {
			return
		}
		if len(in.Targets) != 1 {
			writeErr(w, 400, "每次只能在一台主机上部署独立搜索适配器")
			return
		}
	}
	var plan []plannedTarget
	seen := map[string]bool{}
	version := ""
	for _, t := range in.Targets {
		if seen[t.Host] {
			writeErr(w, 400, "主机 "+t.Host+" 选了两次")
			return
		}
		seen[t.Host] = true
		inst := t.Instance
		if apps.IsCLI(a.Type) || inst == "" {
			inst = a.Name
		}
		values, err := a.Values(t.Params)
		if err != nil {
			writeErr(w, 400, t.Host+"："+err.Error())
			return
		}
		if a.Name == "prowlarr" && !s.checkSearchPeers(w, r, nil, t.Host, inst, nil, values) {
			return
		}
		if a.Name == apps.SearchAdapter {
			ha := s.installedRecords(r.Context(), actor(sessionOf(r)), []string{t.Host})[0]
			if err := validateAdapterSource(ha, values["prowlarr"], false); err != nil {
				writeErr(w, 400, err.Error())
				return
			}
		}
		p, err := a.PlanInstall(inst, values, t.Secrets, t.Version)
		if err != nil {
			writeErr(w, 400, t.Host+"："+err.Error())
			return
		}
		version = p.Version
		pt := plannedTarget{host: t.Host, command: p.Command, compose: p.Compose}
		if err := s.attachSecrets(&pt, inst, p.Secrets); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		if t.AI != nil && a.Configure != nil {
			if !apps.IsCLI(a.Type) {
				writeErr(w, 400, t.Host+"：容器应用装好后再在“已安装”里配置模型和 API Key")
				return
			}
			// 装完接着配置：安装脚本失败会直接退出，配置不会执行。
			rec := apps.Record{App: a.Name, Type: a.Type, Instance: inst, Version: p.Version, Bins: a.Bins()}
			ap, err := a.PlanAIConfig(rec, *t.AI)
			if err != nil {
				writeErr(w, 400, t.Host+"："+err.Error())
				return
			}
			pt.command += "; " + ap.Command
			if err := s.attachAIKey(&pt, inst, ap); err != nil {
				writeErr(w, 400, err.Error())
				return
			}
		}
		plan = append(plan, pt)
	}
	intent := func(n int) string {
		if n == 1 {
			return "安装应用 " + a.Title + "（" + version + "）"
		}
		return "在 " + strconv.Itoa(n) + " 台主机上安装应用 " + a.Title + "（" + version + "）"
	}
	// 来源标记“app:”只用在安装上（修改设置是 app-config:，统一登录是 app-sso:），页面靠它认出刚装好的应用、带人去上手指南。
	s.submitPlan(w, r, plan, in.Preview, in.Strategy, intent, "app:"+a.Name+"@"+a.Version)
}

// submitPlan 预览或提交渲染好的命令。标准输入相同的主机并成一个请求。
func (s *Server) submitPlan(w http.ResponseWriter, r *http.Request, plan []plannedTarget, preview bool, st kernel.Strategy, intent func(n int) string, source string) {
	s.submitPlanNotes(w, r, plan, preview, st, intent, source, nil)
}

// submitPlanNotes 同 submitPlan；预览时把 notes（提交之前要知道的事，比如改完会连不上的站点）一起给页面。
func (s *Server) submitPlanNotes(w http.ResponseWriter, r *http.Request, plan []plannedTarget, preview bool, st kernel.Strategy, intent func(n int) string, source string, notes []string) {
	if preview {
		type target struct {
			Host     string         `json:"host"`
			Command  string         `json:"command"`
			Compose  string         `json:"compose,omitempty"`
			Level    risk.Level     `json:"level"`
			Findings []risk.Finding `json:"findings"`
		}
		inv := s.Kernel.Inventory()
		lvl := risk.L0
		var out []target
		for _, p := range plan {
			h, ok := inv.Host(p.host)
			if !ok {
				writeErr(w, 400, "主机 "+p.host+" 不存在")
				return
			}
			l, fs := s.Kernel.Assess(h, p.command, p.declared)
			lvl = risk.Max(lvl, l)
			out = append(out, target{Host: p.host, Command: p.command, Compose: p.compose, Level: l, Findings: fs})
		}
		resp := map[string]any{"level": lvl, "targets": out, "requests": len(groups(plan))}
		if len(notes) > 0 {
			resp["notes"] = notes
		}
		writeJSON(w, 200, resp)
		return
	}
	reqs, err := s.submitPlanned(r.Context(), actor(sessionOf(r)), plan, st, intent, source)
	switch {
	case err != nil && len(reqs) == 0:
		fail(w, err)
	case err != nil:
		// 前面的请求已经提交了：把它们和这次的错误一起告诉页面。
		writeJSON(w, 200, map[string]any{"requests": reqs, "error": err.Error()})
	default:
		writeJSON(w, 200, map[string]any{"requests": reqs})
	}
}

// submitPlanned 把渲染好的命令提交给内核：标准输入相同的主机并成一个请求。出错时返回已经提交的那些。
func (s *Server) submitPlanned(ctx context.Context, a kernel.Actor, plan []plannedTarget, st kernel.Strategy, intent func(n int) string, source string) ([]*kernel.Request, error) {
	if st.Concurrency <= 0 {
		st.Concurrency = 4
	}
	var reqs []*kernel.Request
	for _, g := range groups(plan) {
		spec := kernel.CommandSpec{Commands: map[string]string{}, Intent: intent(len(g)), Snippet: source, Strategy: st}
		for _, p := range g {
			spec.Hosts = append(spec.Hosts, p.host)
			spec.Commands[p.host] = p.command
			spec.AppUpdates = append(spec.AppUpdates, p.updates...)
			spec.Input = p.input
			spec.Declared = risk.Max(spec.Declared, p.declared)
			spec.Timeout = max(spec.Timeout, p.timeout)
		}
		req, err := s.Kernel.SubmitCommand(ctx, a, spec)
		if err != nil {
			return reqs, err
		}
		reqs = append(reqs, req)
	}
	return reqs, nil
}

func groups(plan []plannedTarget) [][]plannedTarget {
	var order []string
	by := map[string][]plannedTarget{}
	for _, p := range plan {
		if _, ok := by[p.group]; !ok {
			order = append(order, p.group)
		}
		by[p.group] = append(by[p.group], p)
	}
	out := make([][]plannedTarget, 0, len(order))
	for _, k := range order {
		out = append(out, by[k])
	}
	return out
}

// ---------- 启停、更新、卸载 ----------

type appTarget struct {
	Host     string `json:"host"`
	Instance string `json:"instance"`
}

type appActionBody struct {
	Action   string          `json:"action"`
	Version  string          `json:"version"` // 只对更新命令行工具有效：空表示更新到最新
	Targets  []appTarget     `json:"targets"`
	Preview  bool            `json:"preview"`
	Strategy kernel.Strategy `json:"strategy"`
	// RemoveOld 只对更新容器应用有效：新容器起来之后删掉不再用的旧镜像（删不掉不算失败）。
	RemoveOld bool `json:"removeOld"`
	// Backup 只对更新有效：有数据的容器应用先备份数据再更新，备份没成功就不更新（见 appupdate.go）。
	Backup bool `json:"backup"`
	// BackupKeep 只在 Backup 时有效：更新成功后每个应用只留最近几份备份，0 表示都留着。设过定时备份的按它自己的份数，不管这里。
	BackupKeep int `json:"backupKeep"`
	// DropBackups 只对卸载容器应用有效：卸载成功后把主机上这个应用的备份也删掉。
	DropBackups bool `json:"dropBackups"`
}

const actUpdate = "update"

var appActionNames = map[string]string{
	apps.ActStart: "启动", apps.ActStop: "停止", apps.ActRestart: "重启", actUpdate: "更新",
	apps.ActUninstall: "卸载", apps.ActPurge: "卸载并删除数据：",
}

// dropBackupNames 是连备份一起删时的说法。
var dropBackupNames = map[string]string{apps.ActUninstall: "卸载并删除备份：", apps.ActPurge: "卸载并删除数据和备份："}

// actionPlan 是一次对若干实例的操作，渲染好了每台主机上的命令。
type actionPlan struct {
	plan   []plannedTarget
	intent func(n int) string
	items  []actionItem
}

// actionItem 是其中一个实例的那一份：先备份再更新时按实例拆成步骤。
type actionItem struct {
	host, instance string
	name           string            // 说明里的写法：更新时带着新版本
	version        string            // 实际的更新目标，供自动更新核对
	newTags        map[string]string // 这次确实换上的新标签
	command        string
	removing       bool // 成功后会删掉旧镜像
	rec            apps.Record
	containers     []string
}

func updateLabel(version string, tags map[string]string) string {
	if len(tags) > 0 {
		return strings.Join(sortedValues(tags), ", ")
	}
	return version
}

// planAppAction 渲染对若干实例的操作。实例是什么应用、什么类型，以主机上的 app.json 为准（只读查询），不信调用方传来的。
// 选项各只对一种操作有效：RemoveOld 只对更新，先用只读查询读出各容器现在用的镜像，把要删的旧镜像明文拼进更新命令的最后；
// DropBackups 只对卸载容器应用，在卸载命令的最后删掉主机上这个应用的备份。
func (s *Server) planAppAction(ctx context.Context, a kernel.Actor, in appActionBody) (*actionPlan, error) {
	action, targets := in.Action, in.Targets
	verb, ok := appActionNames[action]
	if !ok {
		return nil, errors.New("未知的操作")
	}
	if in.DropBackups {
		if verb, ok = dropBackupNames[action]; !ok {
			return nil, errors.New("只有卸载时才能连备份一起删除")
		}
	}
	if len(targets) == 0 || len(targets) > maxAppTargets {
		return nil, errors.New("请选择 1 到 " + strconv.Itoa(maxAppTargets) + " 个实例")
	}
	var hosts []string
	want := map[string][]string{}
	for _, t := range targets {
		if !apps.InstanceRe.MatchString(t.Instance) {
			return nil, errors.New("实例名不合法")
		}
		if _, ok := want[t.Host]; !ok {
			hosts = append(hosts, t.Host)
		}
		want[t.Host] = append(want[t.Host], t.Instance)
	}
	if in.RemoveOld && action != actUpdate {
		return nil, errors.New("只有更新时才能删除旧镜像")
	}
	var plan []plannedTarget
	var items []actionItem
	for _, ha := range s.installedRecords(ctx, a, hosts) {
		if ha.Error != "" {
			return nil, errors.New(ha.Host + "：" + ha.Error)
		}
		var cmds []string
		for _, inst := range want[ha.Host] {
			var rec *apps.Record
			var containers []apps.Container
			for i := range ha.Installed {
				if ha.Installed[i].Instance == inst {
					rec, containers = &ha.Installed[i].Record, ha.Installed[i].Containers
				}
			}
			if rec == nil {
				return nil, fmt.Errorf("%s 上没有实例 %s", ha.Host, inst)
			}
			if _, removing := dropBackupNames[action]; removing && (rec.App == "aleph" || rec.App == "prowlarr") {
				if err := linkedSearch(ha, inst); err != nil {
					return nil, err
				}
			}
			if _, removing := dropBackupNames[action]; removing && s.mainInstance(ha, inst, rec.App) {
				return nil, errors.New(inst + "：主 Agent 在这里，先在“助手”里替换成别的才能卸载")
			}
			if rec.MovedTo != "" && (action == apps.ActStart || action == apps.ActRestart || action == actUpdate) {
				// 两边同时跑同一份数据会各写各的：迁出的实例只能停着，确认新的没问题后清理。
				return nil, errors.New(inst + "：这个实例已经迁到 " + rec.MovedTo + "，这里的不能再启动或更新")
			}
			app, known := s.apps.Get(rec.App)
			var c string
			item := actionItem{host: ha.Host, instance: inst, name: inst, rec: *rec}
			for _, x := range containers {
				item.containers = append(item.containers, x.Name)
			}
			if action == actUpdate {
				if !known || app.Type != rec.Type {
					return nil, errors.New(inst + "：目录里没有这个应用，不能更新")
				}
				v := in.Version
				if v == "" {
					v = s.appRegistry.Target(ctx, app)
				}
				var old []apps.ImageInUse
				if in.RemoveOld && rec.Type == apps.TypeCompose && len(containers) > 0 {
					var err error
					if old, err = s.imagesInUse(ctx, a, ha.Host, containers); err != nil {
						return nil, errors.New(inst + "：" + err.Error())
					}
				}
				// 容器应用已经是目录里的版本时，看上游同一大版本里有没有新标签：有就换过去。
				// 仓库查询失败时手动更新沿用已查到的结果，自动更新要等下次检查。
				var upstream map[string]string
				var images []string
				current := app.EffectiveRecord(*rec)
				if rec.Type == apps.TypeCompose && apps.Compare(app.Version, current.Version) <= 0 {
					images = app.ImagesFor(current)
					var err error
					upstream, err = s.appRegistry.UpstreamTags(ctx, images)
					if err != nil && a.Kind == kernel.System && a.ID == kernel.AppUpdateActorID {
						return nil, err
					}
				}
				p, err := app.PlanUpdateRemoveOld(*rec, v, upstream, old)
				if err != nil {
					return nil, errors.New(inst + "：" + err.Error())
				}
				item.removing = len(apps.OldImages(old, p.Compose)) > 0
				c = p.Command
				label := updateLabel(p.Version, p.Tags)
				item.version = p.Version
				if current.Version == p.Version {
					item.version = label
				} else if len(p.Tags) > 0 {
					// 更新清单但保留较新的上游镜像，同时写明清单修订号和镜像。
					var kept []string
					for name, tag := range p.Tags {
						kept = append(kept, name+":"+tag)
					}
					sort.Strings(kept)
					label = p.Version + " (" + strings.Join(kept, ", ") + ")"
				}
				// 与 CheckImages 一样，按清单顺序显示首个新标签，同时核对其余镜像。
				for _, image := range images {
					i := strings.LastIndexByte(image, ':')
					if i < 0 {
						continue
					}
					if tag := p.Tags[image[:i]]; tag != "" && tag != image[i+1:] {
						if item.newTags == nil {
							item.newTags = map[string]string{}
							item.version = tag
						}
						item.newTags[image[:i]] = tag
					}
				}
				item.name = inst + " → " + label
			} else {
				pkg := ""
				if known && app.Npm != nil {
					pkg = app.Npm.Package
				}
				var err error
				if known && app.OwnUninstall() && action == apps.ActUninstall {
					c, err = app.PlanUninstall(*rec)
				} else {
					c, err = apps.PlanAction(*rec, pkg, action)
				}
				if err != nil {
					return nil, errors.New(inst + "：" + err.Error())
				}
				if in.DropBackups {
					if rec.Type != apps.TypeCompose {
						return nil, errors.New(inst + "：这个应用没有备份")
					}
					drop, err := apps.BackupsDropCommand(inst)
					if err != nil {
						return nil, errors.New(inst + "：" + err.Error())
					}
					c += " && " + drop
				}
			}
			item.command = c
			items = append(items, item)
			cmds = append(cmds, c)
		}
		plan = append(plan, plannedTarget{host: ha.Host, command: inOrder(cmds)})
	}
	return &actionPlan{plan: plan, items: items, intent: func(n int) string { return actionIntent(verb, items, n, "") }}, nil
}

// mainInstance 看这个应用实例是不是主 Agent。一键接入的令牌名写着是哪个实例，这台主机上有对得上的就只认它；
// 都对不上（令牌是自己起的名字）时，容器版的按主机和种类对。
func (s *Server) mainInstance(ha hostApps, inst, app string) bool {
	m := s.crewMainNow()
	if m == nil {
		return false
	}
	if m.Profile != "" { // 主 Agent 是住在里面的一个智能体
		c, err := s.crewCard(m.Host, m.Kind, m.Profile)
		return err == nil && c != nil && c.Host == ha.Host && c.Container == inst
	}
	for _, x := range ha.Installed {
		if mcpTokenNameFor(ha.Host, x.Instance) == m.Name {
			return x.Instance == inst
		}
	}
	return boxedAgents[app] != "" && m.is(ha.Host, boxedAgents[app], "", inst)
}

// inOrder 把同一台主机上的几条命令接成一条：依次执行，前一条失败就停。
// 右括号单独一行：命令里可能有 heredoc，结束标记那一行后面不能再接别的。
func inOrder(cmds []string) string {
	if len(cmds) == 1 {
		return cmds[0]
	}
	parts := make([]string, len(cmds))
	for i, c := range cmds {
		parts[i] = "{ " + c + "\n}"
	}
	return strings.Join(parts, " && ")
}

// actionIntent 是一次操作的说明：动作、实例（同名的只写一次）、几台主机；note 是接在后面的补充。
func actionIntent(verb string, items []actionItem, hosts int, note string) string {
	names := make([]string, len(items))
	removing := false
	for i, it := range items {
		names[i] = it.name
		removing = removing || it.removing
	}
	sort.Strings(names)
	s := verb + "应用实例 " + strings.Join(slices.Compact(names), "、")
	if hosts > 1 {
		s += "（" + strconv.Itoa(hosts) + " 台主机）"
	}
	s += note
	if removing {
		s += "，成功后删除旧镜像"
	}
	return s
}

func (s *Server) appAction(w http.ResponseWriter, r *http.Request) {
	var in appActionBody
	if !readJSON(w, r, &in) {
		return
	}
	p, err := s.planAppAction(r.Context(), actor(sessionOf(r)), in)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	var targets []appTarget
	for _, it := range p.items {
		if it.rec.App == apps.SearchAdapter || it.rec.App == "hermes-docker" || it.rec.App == "aleph" {
			targets = append(targets, appTarget{Host: it.host, Instance: it.instance})
		}
	}
	release := s.reserveResources(w, targets, false)
	if release == nil {
		return
	}
	defer release()
	if in.Backup && in.Action == actUpdate {
		s.updateWithBackup(w, r, p, in.BackupKeep, in.Preview, in.Strategy)
		return
	}
	s.submitPlan(w, r, p.plan, in.Preview, in.Strategy, p.intent, "")
}

// imagesInUse 用只读查询读出这些容器现在用的镜像（compose 里写的名称:标签和镜像编号）。
func (s *Server) imagesInUse(ctx context.Context, a kernel.Actor, host string, containers []apps.Container) ([]apps.ImageInUse, error) {
	names := make([]string, len(containers))
	for i, c := range containers {
		names[i] = c.Name
	}
	cmd, err := apps.ImagesInUseCommand(names)
	if err != nil {
		return nil, err
	}
	out, _, err := s.Kernel.Query(ctx, a, host, cmd)
	if err != nil {
		return nil, errors.New("读不出现在用的镜像：" + err.Error())
	}
	return apps.ParseImagesInUse(out), nil
}

// attachSecrets 把“变量名 → 应用密钥名”变成送进标准输入的 .env（只有引用，没有值），并按密钥分组。
func (s *Server) attachSecrets(pt *plannedTarget, inst string, secrets map[string]string) error {
	if len(secrets) == 0 {
		return nil
	}
	input := &kernel.Input{Kind: "dotenv", Label: inst + "/.env"}
	envs := make([]string, 0, len(secrets))
	for env := range secrets {
		envs = append(envs, env)
	}
	sort.Strings(envs)
	for _, env := range envs {
		name := secrets[env]
		if _, err := s.Secrets.Get("app/" + name); err != nil {
			return errors.New("应用密钥 " + name + " 不存在或读不出来")
		}
		input.Env = append(input.Env, kernel.EnvRef{Env: env, Ref: "app/" + name})
		pt.group += env + "=" + name + ";"
	}
	pt.input = input
	return nil
}

// ---------- 修改实例设置 ----------

type appConfigureBody struct {
	Host     string            `json:"host"`
	Instance string            `json:"instance"`
	Params   map[string]string `json:"params"`
	Secrets  map[string]string `json:"secrets"` // 参数名 → 应用密钥名；为空表示密钥不变
	// AI 是 AI 命令行工具的配置（命令行工具用这个，不用 Params）。
	AI *apps.AIConfig `json:"ai"`
	// Fallback 是 Hermes Agent 自己的备用模型（fallback.go），按顺序；不带表示不改。可以和 AI 一起带，也可以单独带。
	Fallback *[]modelRef `json:"fallback"`
	Preview  bool        `json:"preview"`
}

// appConfigure 修改一个容器应用实例的设置：按新参数重新生成 compose 文件，docker compose up -d 让它生效。
// 实例的现状以主机上的 app.json 为准（只读查询）；改动照常走判级和审批。
func (s *Server) appConfigure(w http.ResponseWriter, r *http.Request) {
	var in appConfigureBody
	if !readJSON(w, r, &in) {
		return
	}
	if !apps.InstanceRe.MatchString(in.Instance) {
		writeErr(w, 400, "实例名不合法")
		return
	}
	ha := s.installedRecords(r.Context(), actor(sessionOf(r)), []string{in.Host})[0]
	if ha.Error != "" {
		writeErr(w, 400, ha.Host+"："+ha.Error)
		return
	}
	var rec *apps.Record
	for i := range ha.Installed {
		if ha.Installed[i].Instance == in.Instance {
			rec = &ha.Installed[i].Record
		}
	}
	if rec == nil {
		writeErr(w, 400, fmt.Sprintf("%s 上没有实例 %s", in.Host, in.Instance))
		return
	}
	a, ok := s.apps.Get(rec.App)
	if !ok {
		writeErr(w, 400, in.Instance+"：目录里没有这个应用，不能修改设置")
		return
	}
	container := in.Instance
	if apps.IsCLI(rec.Type) {
		container = "" // 直接装在主机上的
	}
	if in.Fallback != nil {
		// 和改智能体的一样：只有所有者能改，还要当场验证。
		if !ownerOnly(w, r) || !in.Preview && !s.requireVerified(w, r) {
			return
		}
		if err := s.appFallback(r.Context(), a, container, &in); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
	}
	var pt plannedTarget
	// 带着 AI 配置来的：命令行工具只有这一种设置；容器版的 Agent 另有端口这些参数，没带 AI 配置时改的是那些。
	model := apps.IsCLI(rec.Type) || (in.AI != nil && a.Configure != nil)
	switch {
	case in.AI == nil && in.Fallback != nil: // 只改备用模型
		pt = plannedTarget{host: in.Host}
		if container != "" {
			pt.command = containerUp(container)
		}
	case model:
		if in.AI == nil {
			writeErr(w, 400, "缺少配置")
			return
		}
		ap, err := a.PlanAIConfig(*rec, *in.AI)
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		pt = plannedTarget{host: in.Host, command: ap.Command}
		if err := s.attachAIKey(&pt, in.Instance, ap); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
	}
	var notes []string
	if !model && in.Fallback == nil {
		if a.Name == apps.SearchAdapter && (!ownerOnly(w, r) || !in.Preview && !s.requireVerified(w, r)) {
			return
		}
		if a.Name == "prowlarr" || a.Name == apps.SearchAdapter {
			merged := map[string]string{}
			for k, v := range rec.Params {
				merged[k] = v
			}
			for k, v := range in.Params {
				merged[k] = v
			}
			values, err := a.Values(merged)
			if err != nil {
				writeErr(w, 400, err.Error())
				return
			}
			if a.Name == apps.SearchAdapter {
				onlyRevoke := apps.OnlyRevokesSearch(rec.Params, values, in.Secrets["key"] != "")
				if err := validateAdapterSource(ha, values["prowlarr"], onlyRevoke); err != nil {
					writeErr(w, 400, err.Error())
					return
				}
			} else if !s.checkSearchPeers(w, r, &ha, in.Host, rec.Instance, rec.Params, values) {
				return
			}
		}
		p, err := a.PlanConfigure(*rec, in.Params, in.Secrets)
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		pt = plannedTarget{host: in.Host, command: p.Command, compose: p.Compose}
		if err := s.attachSecrets(&pt, in.Instance, p.Secrets); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		if in.Preview {
			notes = s.configureSiteNotes(r.Context(), actor(sessionOf(r)), in.Host, a, *rec, in.Params)
		}
	}
	if (in.AI != nil || in.Fallback != nil) && !in.Preview {
		s.capsForget(in.Host, a.Configure.Kind) // 换了供应商或模型，能用的模型要重新读
	}
	if boxedAgents[a.Name] == "hermes" && (in.AI != nil || in.Fallback == nil) {
		pt.command += s.botSync(in.Host, in.Instance, in.AI != nil) // 这个 Hermes 里的智能体跟着换
	}
	more := ""
	if a.Configure != nil && a.Configure.Kind == "hermes" {
		if cmd := s.fallbackSync(in.Host, container, in.Fallback, fallbackMoved(*rec, in.AI)); cmd != "" {
			done, bad := "备用模型已保存", "备用模型没写进去"
			if in.AI != nil {
				bad = "模型设置已经生效，但备用模型没写进去：再存一次"
				pt.command += "\nc=$?; [ $c -eq 0 ] || exit $c; "
			}
			pt.command += cmd + " || { echo 'hostower: " + bad + "'; exit 1; }; echo 'hostower: " + done + "'"
		}
		if in.Fallback != nil {
			f := botFallback{Mode: "own", List: *in.Fallback}
			if len(f.List) == 0 {
				f.Mode = "off"
			}
			more = "，备用模型：" + f.text()
		}
	}
	intent := func(int) string { return "修改应用实例 " + in.Instance + " 的设置" + more }
	if a.Name == apps.SearchAdapter || a.Name == "hermes-docker" || a.Name == "aleph" {
		release := s.reserveResources(w, []appTarget{{Host: in.Host, Instance: in.Instance}}, false)
		if release == nil {
			return
		}
		defer release()
	}
	s.submitPlanNotes(w, r, []plannedTarget{pt}, in.Preview, kernel.Strategy{}, intent, "app-config:"+a.Name+"@"+a.Version, notes)
}

// configureSiteNotes 在“修改设置”改了应用的监听地址或端口时，查这台主机上转发到它的站点：改完以后连不上的列出来，
// 告诉人去网络页改成转发到哪里。只是提醒，不改站点（要一起改，用“用另一台主机的域名公开”这类会排进同一个请求的操作）。
func (s *Server) configureSiteNotes(ctx context.Context, a kernel.Actor, host string, app *apps.App, rec apps.Record, params map[string]string) []string {
	next := rec
	next.Params = map[string]string{}
	for k, v := range rec.Params {
		next.Params[k] = v
	}
	changed := false
	for k, v := range params {
		if next.Params[k] != v {
			next.Params[k], changed = v, true
		}
	}
	if !changed {
		return nil
	}
	og, err1 := app.GuideFor(rec)
	ng, err2 := app.GuideFor(next)
	if err1 != nil || err2 != nil || og == nil || ng == nil || len(og.Open) != len(ng.Open) {
		return nil
	}
	var st *netcfg.Status
	var notes []string
	for i, o := range og.Open {
		n := ng.Open[i]
		op, _ := strconv.Atoi(o.Port)
		np, _ := strconv.Atoi(n.Port)
		ob, nb := openBind(o), openBind(n)
		if op <= 0 || (ob == nb && op == np) {
			continue
		}
		if st == nil {
			_, got, err := s.detect(ctx, a, host)
			if err != nil {
				return nil
			}
			st = &got
		}
		to := nb
		if to == apps.BindAll {
			to = apps.BindLocal
		}
		for _, site := range st.Unreachable(op, nb, np) {
			notes = append(notes, "站点 "+site.Address+" 转发到 "+site.Target+"，改完以后连不上：到“网络”页把它改成转发到 "+net.JoinHostPort(to, strconv.Itoa(np)))
		}
	}
	return notes
}

// openBind 是上手指南里一个地址的监听地址：只听本机、只听一个隧道地址，或者所有地址。
func openBind(o apps.OpenView) string {
	switch {
	case o.Local:
		return apps.BindLocal
	case o.Addr != "":
		return o.Addr
	}
	return apps.BindAll
}

// ---------- 统一登录（Authelia）的设置 ----------

type appSSOBody struct {
	Host     string         `json:"host"`
	Instance string         `json:"instance"`
	Config   apps.SSOConfig `json:"config"`
	Preview  bool           `json:"preview"`
}

// appSSO 改统一登录的设置：登录要求、Passkey、接入的应用。它决定谁能登录哪些站点和应用，
// 所以固定按高危（L2）提交：批准时要当场验证身份。客户端密钥只以应用密钥的引用送进标准输入。
func (s *Server) appSSO(w http.ResponseWriter, r *http.Request) {
	var in appSSOBody
	if !readJSON(w, r, &in) {
		return
	}
	if !apps.InstanceRe.MatchString(in.Instance) {
		writeErr(w, 400, "实例名不合法")
		return
	}
	ha := s.installedRecords(r.Context(), actor(sessionOf(r)), []string{in.Host})[0]
	if ha.Error != "" {
		writeErr(w, 400, ha.Host+"："+ha.Error)
		return
	}
	var rec *apps.Record
	for i := range ha.Installed {
		if ha.Installed[i].Instance == in.Instance {
			rec = &ha.Installed[i].Record
		}
	}
	if rec == nil {
		writeErr(w, 400, fmt.Sprintf("%s 上没有实例 %s", in.Host, in.Instance))
		return
	}
	a, ok := s.apps.Get(rec.App)
	if !ok || !a.SSO {
		writeErr(w, 400, in.Instance+"：不是统一登录服务")
		return
	}
	p, err := a.PlanSSO(*rec, in.Config)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	pt := plannedTarget{host: in.Host, command: p.Command, declared: risk.L2}
	if len(p.Secrets) > 0 {
		input := &kernel.Input{Kind: "envfile", Label: in.Instance + " 接入应用的客户端密钥"}
		envs := make([]string, 0, len(p.Secrets))
		for env := range p.Secrets {
			envs = append(envs, env)
		}
		sort.Strings(envs)
		for _, env := range envs {
			name := p.Secrets[env]
			if _, err := s.Secrets.Get("app/" + name); err != nil {
				writeErr(w, 400, "应用密钥 "+name+" 不存在或读不出来")
				return
			}
			input.Env = append(input.Env, kernel.EnvRef{Env: env, Ref: "app/" + name})
			pt.group += env + "=" + name + ";"
		}
		pt.input = input
	}
	intent := func(int) string { return "修改统一登录 " + in.Instance + " 的设置" }
	s.submitPlan(w, r, []plannedTarget{pt}, in.Preview, kernel.Strategy{}, intent, "app-sso:"+a.Name+"@"+a.Version)
}

// attachAIKey 把 AI 工具的 API Key 接到标准输入上：写进 secret.env 的一行，或者原样交给 codex login。只有引用，没有值。
func (s *Server) attachAIKey(pt *plannedTarget, inst string, ap *apps.AIPlan) error {
	if ap.KeyRef == "" {
		return nil
	}
	if _, err := s.Secrets.Get(ap.KeyRef); err != nil {
		return errors.New("应用密钥 " + strings.TrimPrefix(ap.KeyRef, "app/") + " 不存在或读不出来")
	}
	if ap.Dotenv {
		pt.input = &kernel.Input{Kind: "dotenv", Label: inst + "/secret.env", Env: []kernel.EnvRef{{Env: ap.KeyEnv, Ref: ap.KeyRef}}}
	} else {
		pt.input = &kernel.Input{Kind: "secret", Label: inst + " 的 API Key", Ref: ap.KeyRef}
	}
	pt.group += "ai:" + ap.KeyEnv + "=" + ap.KeyRef + ";"
	return nil
}

// sortedValues 按键排序后返回 map 的值（给请求说明用，顺序固定）。
func sortedValues(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = m[k]
	}
	return out
}
