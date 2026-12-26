package gateway

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

// ---------- “已安装 → 记忆”：加人、换密钥、移除、清空（接上和断开 Hermes 见 appmemorylink.go） ----------
//
// 每个操作渲染成一个分步请求交给内核，照常判级、审批、执行、审计；这里没有自己的执行通道，也没有放行途径。
// 每个人的密钥由这里生成，直接存进凭据库（memory/<人>-<随机>），不回给浏览器；请求里只有引用，执行时从标准输入送到主机。
// 只有所有者能用；会动到密钥、清空记忆的几种还要当场验证身份。聊天、MCP、会话入口都没有这些操作。

type appMemoryBody struct {
	Host     string `json:"host"`
	Instance string `json:"instance"`
	// Op：add、readd、rotate、remove、clear、repair、retry（人和密钥）；connect、disconnect、size、forget（Hermes）。
	Op     string `json:"op"`
	Person string `json:"person"`
	// Name 是新加的人的名字；清空时是手动输入的名字，要和名单里的一样。
	Name string `json:"name"`
	Link struct {
		Host     string `json:"host"`
		Instance string `json:"instance"`
	} `json:"link"`
	Size    int  `json:"size"`
	Preview bool `json:"preview"`
}

// memoryOps 是各种操作，值是要不要当场验证身份。
var memoryOps = map[string]bool{"add": true, "readd": true, "rotate": true, "remove": true, "clear": true, "repair": true, "connect": true,
	"retry": false, "disconnect": false, "size": false, "forget": false}

type memoryPreview struct {
	Level risk.Level        `json:"level"`
	Steps []migrateStepView `json:"steps"`
	// Bind 不为空表示会把 Hindsight 的监听地址改成它；Relink 是会一起重新接上、各重启一次的 Hermes 个数。
	Bind   string `json:"bind,omitempty"`
	Relink int    `json:"relink,omitempty"`
}

// memoryPlan 是正在拼的一次操作。list 是改过的名单，rev 是执行到这一步时主机上名单的编号。
type memoryPlan struct {
	*memoryState
	s       *Server
	ctx     context.Context
	a       kernel.Actor
	preview bool
	next    *apps.Memory
	rev     string
	steps   []kernel.PlanStep
	known   map[string]bool // 已有的密钥引用，网关不读取密钥本体
	fresh   []memoryFresh   // 这次要生成的密钥
	bindTo  string
	relink  int
	intent  string
}

type memoryFresh struct{ ref, name string }

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// appMemorySet 预览或提交一次改动。
func (s *Server) appMemorySet(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	var in appMemoryBody
	if !readJSON(w, r, &in) {
		return
	}
	verify, known := memoryOps[in.Op]
	if !known {
		writeErr(w, 400, "未知的操作")
		return
	}
	if verify && !in.Preview && !s.requireVerified(w, r) {
		return
	}
	if s.Secrets == nil || !s.Secrets.Available() {
		writeErr(w, http.StatusServiceUnavailable, "凭据存储不可用")
		return
	}
	// 从查名单到提交不能被另一次改动或清理旧密钥插进来。
	s.memoryMu.Lock()
	defer s.memoryMu.Unlock()
	a := actor(sessionOf(r))
	p, err := s.planMemory(r.Context(), a, in)
	if err != nil {
		if errors.Is(err, kernel.ErrNotFound) {
			fail(w, err)
			return
		}
		writeErr(w, 400, err.Error())
		return
	}
	source := memorySource + in.Instance + "@" + p.app.Version
	if in.Preview {
		v := memoryPreview{Bind: p.bindTo, Relink: p.relink}
		inv := s.Kernel.Inventory()
		for _, st := range p.steps {
			h, _ := inv.Host(st.Host)
			lvl, _ := s.Kernel.Assess(h, st.Command, risk.L0)
			if st.Undo != "" {
				ul, _ := s.Kernel.Assess(h, st.Undo, risk.L0)
				lvl = risk.Max(lvl, ul)
			}
			v.Level = risk.Max(v.Level, lvl)
			v.Steps = append(v.Steps, migrateStepView{Title: st.Title, Host: st.Host, Command: st.Command, Undo: st.Undo, Level: lvl})
		}
		writeJSON(w, 200, map[string]any{"check": v})
		return
	}
	drop := func() {
		for _, f := range p.fresh {
			s.dropMemoryKey(r, f.ref, in.Host, in.Instance, "submit-failed")
		}
	}
	for i, f := range p.fresh {
		err := s.auditErr(r, audit.Entry{Type: "memory.key.created", Message: "生成 " + f.name + " 的记忆密钥 " + f.ref, Detail: map[string]any{"ref": f.ref, "name": f.name, "host": in.Host, "instance": in.Instance}})
		if err == nil {
			err = s.Secrets.Put(f.ref, []byte(randomHex(32)))
		}
		if err != nil {
			p.fresh = p.fresh[:i]
			drop()
			writeErr(w, 500, "存不下新密钥，什么都没改")
			return
		}
	}
	req, err := s.Kernel.SubmitPlan(r.Context(), a, kernel.PlanSpec{Steps: p.steps, Intent: p.intent, Snippet: source})
	if err != nil {
		drop()
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"request": req})
}

// planMemory 按主机上现在的情况拼出步骤；不生成密钥、不提交。
func (s *Server) planMemory(ctx context.Context, a kernel.Actor, in appMemoryBody) (*memoryPlan, error) {
	ms, err := s.loadMemory(ctx, a, in.Host, in.Instance)
	if err != nil {
		return nil, err
	}
	switch {
	case ms.state == memoryOffline:
		return nil, errors.New("现在连不上 " + in.Host + "，等它恢复了再试")
	case ms.list == nil:
		return nil, errors.New("名单读不出来，先不要改：看看 " + in.Host + " 上这个应用目录里的 config.json")
	case s.memoryBusy(in.Host, in.Instance) != "":
		return nil, errors.New("上一个操作还没做完，等它做完再试")
	case ms.keysOff() && (in.Op == "connect" || in.Op == "rotate"):
		return nil, errors.New("Hindsight 不认这把密钥：在“记忆”里点“修好”，再接一次")
	}
	p := &memoryPlan{memoryState: ms, s: s, ctx: ctx, a: a, preview: in.Preview, next: ms.list.Clone(), rev: ms.list.Rev}
	metas, err := s.Secrets.List()
	if err != nil {
		return nil, errors.New("凭据存储不可用")
	}
	p.known = make(map[string]bool, len(metas))
	for _, m := range metas {
		p.known[m.Name] = true
	}
	if p.next.Rev == "" {
		p.next.Rev, p.next.Keys = randomHex(4), randomHex(4)
	}
	switch in.Op {
	case "add":
		err = p.add(in.Name)
	case "repair":
		err = p.repair()
	default:
		who := p.next.Person(in.Person)
		if who == nil {
			return nil, errors.New("名单里没有这个人了，关掉重新打开再试")
		}
		if who.Gone != (in.Op == "readd") && in.Op != "clear" {
			return nil, errors.New("这个人的情况已经变了，关掉重新打开再试")
		}
		switch in.Op {
		case "readd":
			err = p.readd(who)
		case "rotate":
			err = p.rotate(who)
		case "remove":
			err = p.remove(who)
		case "clear":
			err = p.clear(who, in.Name)
		case "retry":
			err = p.retry(who)
		default:
			err = p.link(who, in)
		}
	}
	if err != nil {
		return nil, err
	}
	if n := len(p.steps); n > kernel.MaxPlanSteps {
		return nil, fmt.Errorf("接着的 Hermes 太多，一次要做 %d 步，最多 %d 步：先断开几个再试", n, kernel.MaxPlanSteps)
	}
	return p, nil
}

// up 确认 Hindsight 的容器在运行：没在运行时命令也会停下，这里提前说清楚。
func (p *memoryPlan) up() error {
	if p.state == apps.MemoryStopped || p.state == apps.MemoryMissing {
		return errors.New("Hindsight 没在运行：先在“已安装”里启动它")
	}
	return nil
}

// healthy 确认 Hindsight 现在正常：接 Hermes 要真的连一次。
func (p *memoryPlan) healthy() error {
	if p.state != apps.MemoryOK {
		return errors.New("等 Hindsight 正常了再接")
	}
	return nil
}

// newKey 定下一把新密钥的引用名；提交时才生成。
func (p *memoryPlan) newKey(who *apps.MemoryPerson) string {
	if p.preview {
		return memoryNewRef
	}
	ref := apps.MemorySecretPrefix + who.ID + "-" + randomHex(4)
	p.fresh = append(p.fresh, memoryFresh{ref, who.Name})
	return ref
}

// has 看一把密钥还在不在凭据库里；这次新生成的算在。
func (p *memoryPlan) has(ref string) bool {
	if ref == memoryNewRef || slices.ContainsFunc(p.fresh, func(f memoryFresh) bool { return f.ref == ref }) {
		return true
	}
	return p.known[ref]
}

func (p *memoryPlan) step(title, host, cmd, undo string, timeout time.Duration, in *kernel.Input) {
	p.steps = append(p.steps, kernel.PlanStep{Title: title, Host: host, Command: cmd, Undo: undo, Timeout: timeout, Input: in})
}

// setKeys 加一步：把现在的名单和整份密钥写到主机上，重启 Hindsight。
func (p *memoryPlan) setKeys(title string, leave ...string) error {
	lines := p.next.KeyLines()
	input := &kernel.Input{Kind: "envfile", Label: "每个人的记忆密钥"}
	for _, k := range lines {
		// 少一把整步都会失败，谁也改不了：先说清楚。
		if !p.has(k.Ref) {
			return errors.New(p.next.Person(k.ID).Name + " 的密钥在凭据库里找不到了：先点“修好”")
		}
		input.Env = append(input.Env, kernel.EnvRef{Env: k.ID, Ref: k.Ref})
	}
	if len(lines) == 0 {
		input = nil
	}
	p.next.Keys, p.next.Rev = randomHex(4), randomHex(4)
	cmd, err := p.next.SetKeys(p.rec.Instance, p.rev, leave...)
	if err != nil {
		return err
	}
	p.rev = p.next.Rev
	p.step(title, p.host, cmd, "", apps.MemoryKeysTimeout, input)
	return nil
}

// save 加一步：只写名单。leave 见 apps.Memory.Save。
func (p *memoryPlan) save(title, leave string) error {
	p.next.Rev = randomHex(4)
	cmd, err := p.next.Save(p.rec.Instance, p.rev, leave)
	if err != nil {
		return err
	}
	p.rev = p.next.Rev
	p.step(title, p.host, cmd, "", apps.MemoryStepTimeout, nil)
	return nil
}

func hermesTitle(host, inst string) string { return inst + " · " + host }

// reachable 确认一个 Hermes 现在能动：主机连得上、它在运行。
func (p *memoryPlan) reachable(l apps.MemoryLink) error {
	// 另一份名单可能也在等批准接这个 Hermes，读名单时还看不到这次关联。
	for _, req := range p.s.Kernel.List(0) {
		if memoryPending(req) && (req.State == kernel.StateRunning || strings.HasPrefix(req.Snippet, memorySource) || strings.HasPrefix(req.Snippet, alephResourcesSource) || strings.HasPrefix(req.Snippet, bindingSource)) && touchesApp(req, l.Host, l.Instance) {
			return errors.New("上一个操作还没做完，等它做完再试")
		}
	}
	name := hermesTitle(l.Host, l.Instance)
	switch p.linkState(l) {
	case linkOffline:
		return errors.New(name + " 现在连不上：先让它的主机开机，或者去掉它的记录")
	case linkMissing:
		return errors.New("找不到 " + name + " 了：先去掉它的记录")
	case linkStopped:
		return errors.New(name + " 没在运行：先在“已安装”里启动它")
	}
	return nil
}

// join 加一步：让 Hindsight 加入同一台主机上这个 Hermes 的容器网络；已经在里面就不用。
func (p *memoryPlan) join(l apps.MemoryLink) error {
	if l.Host != p.host || slices.Contains(p.st.Networks, apps.MemoryNetwork(l.Instance)) {
		return nil
	}
	cmd, undo, err := apps.MemoryJoin(p.rec.Instance, l.Instance)
	if err != nil {
		return err
	}
	p.step("让 Hindsight 加入 "+l.Instance+" 的容器网络", p.host, cmd, undo, 0, nil)
	return nil
}

// attach 加一步：新连接失败时断开；改动已有连接时必须先核对原授权。
func (p *memoryPlan) attach(l apps.MemoryLink, ref string, fresh, repairPlugin bool) error {
	var cmd string
	var err error
	if fresh {
		cmd, err = apps.MemoryConnect(l.Instance, l.Person, l.URL, l.Size)
	} else {
		cmd, err = apps.MemoryReconnect(l.Instance, l.Person, l.URL, l.Size, repairPlugin)
	}
	if err != nil {
		return err
	}
	back := ""
	if fresh {
		if back, err = apps.MemoryDisconnect(l.Instance, l.Person); err != nil {
			return err
		}
	}
	p.step("接上 "+hermesTitle(l.Host, l.Instance), l.Host, cmd, back, apps.MemoryConnectTimeout, &kernel.Input{Kind: "secret", Label: "这个人的记忆密钥", Ref: ref})
	return nil
}

func (p *memoryPlan) detach(l apps.MemoryLink, person string) error {
	cmd, err := apps.MemoryDisconnect(l.Instance, person)
	if err != nil {
		return err
	}
	title := "断开 " + hermesTitle(l.Host, l.Instance)
	if person == apps.MemoryAnyone {
		title = "清掉 " + hermesTitle(l.Host, l.Instance) + " 里留下的旧设置"
	}
	p.step(title, l.Host, cmd, "", apps.MemoryStepTimeout, nil)
	return nil
}

// relinkAll 给这个人接着的每个 Hermes 换上 ref 这把密钥。有一个现在动不了、或者地址变了，就先停下来说明是哪个：
// 接着换下去它会悄悄断掉。
func (p *memoryPlan) relinkAll(id, ref string) error {
	for i := range p.next.Links {
		l := &p.next.Links[i]
		if l.Person != id {
			continue
		}
		if err := p.reachable(*l); err != nil {
			return err
		}
		u, moved := p.url(*l)
		if moved && l.Host != p.host {
			return errors.New("Hindsight 的地址变了，" + hermesTitle(l.Host, l.Instance) + " 连不过来：先给它点“重新接上”")
		}
		l.URL = u
		if err := p.join(*l); err != nil {
			return err
		}
		if err := p.attach(*l, ref, false, false); err != nil {
			return err
		}
		p.relink++
	}
	return nil
}

func (p *memoryPlan) add(name string) error {
	name, err := apps.MemoryName(name)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(p.next.People, func(x apps.MemoryPerson) bool { return x.Name == name }) {
		return errors.New("换一个名字，这个已经有了")
	}
	if len(p.next.People) >= apps.MemoryMaxPeople {
		return errors.New("最多 " + strconv.Itoa(apps.MemoryMaxPeople) + " 个人（移除了的也算）：先清空一个已移除的人的记忆")
	}
	if err := p.up(); err != nil {
		return err
	}
	who := apps.MemoryPerson{ID: "p" + randomHex(4), Name: name}
	who.Key = p.newKey(&who)
	p.next.People = append(p.next.People, who)
	p.intent = "给 Hindsight 加一个人：" + name
	return p.setKeys("写入 " + name + " 的密钥，重启 Hindsight")
}

func (p *memoryPlan) readd(who *apps.MemoryPerson) error {
	if err := p.up(); err != nil {
		return err
	}
	who.Gone, who.Key = false, p.newKey(who)
	p.intent = "把 " + who.Name + " 加回 Hindsight"
	return p.setKeys("写入 " + who.Name + " 的密钥，重启 Hindsight")
}

// rotate 换密钥：先让新旧两把都有效，每个 Hermes 换好以后，再作废旧的。换到一半停下的，再来一次从头补齐。
func (p *memoryPlan) rotate(who *apps.MemoryPerson) error {
	if err := p.healthy(); err != nil {
		return errors.New("等 Hindsight 正常了再换密钥")
	}
	p.intent = "换掉 " + who.Name + " 的记忆密钥"
	if who.Next == "" || !p.has(who.Next) {
		who.Next = p.newKey(who)
	}
	if len(p.next.LinksOf(who.ID)) > 0 {
		if err := p.setKeys("写入新密钥，重启 Hindsight（旧的还能用）"); err != nil {
			return err
		}
		if err := p.relinkAll(who.ID, who.Next); err != nil {
			return err
		}
		who.Key, who.Next = who.Next, ""
		return p.setKeys("作废旧密钥，重启 Hindsight")
	}
	who.Key, who.Next = who.Next, ""
	return p.setKeys("换成新密钥，重启 Hindsight")
}

func (p *memoryPlan) remove(who *apps.MemoryPerson) error {
	if err := p.up(); err != nil {
		return err
	}
	var leave []string
	for _, l := range p.next.LinksOf(who.ID) {
		if err := p.reachable(l); err != nil {
			return err
		}
		if err := p.detach(l, who.ID); err != nil {
			return err
		}
		if l.Host == p.host {
			leave = append(leave, l.Instance)
		}
	}
	id := who.ID
	p.next.Links = slices.DeleteFunc(p.next.Links, func(l apps.MemoryLink) bool { return l.Person == id })
	who.Gone, who.Key, who.Next = true, "", ""
	p.intent = "从 Hindsight 移除 " + who.Name + "（记忆还留着）"
	return p.setKeys("作废 "+who.Name+" 的密钥，重启 Hindsight", leave...)
}

func (p *memoryPlan) clear(who *apps.MemoryPerson, typed string) error {
	if typed, err := apps.MemoryName(typed); !p.preview && (err != nil || typed != who.Name) {
		return errors.New("输入的名字不对")
	}
	if err := p.up(); err != nil {
		return err
	}
	cmd, err := apps.MemoryClear(p.rec.Instance, p.rev, who.ID)
	if err != nil {
		return err
	}
	p.intent = "清空 " + who.Name + " 的全部记忆"
	p.step("停下 Hindsight，删掉 "+who.Name+" 的记忆，再启动", p.host, cmd, "", apps.MemoryKeysTimeout, nil)
	if !who.Gone {
		return nil
	}
	name, id := who.Name, who.ID
	p.next.People = slices.DeleteFunc(p.next.People, func(x apps.MemoryPerson) bool { return x.ID == id })
	return p.save("从名单里去掉 "+name, "")
}

// repair 用凭据库里的整份密钥重写一遍，再给每个 Hermes 重新写一遍；凭据库里找不到的换成新的。
// 现在动不了的 Hermes 不挡着别人：在名单里标成要重新接上；动得了的都写好以后，再一起记成接好了。
func (p *memoryPlan) repair() error {
	if err := p.up(); err != nil {
		return err
	}
	for i := range p.next.People {
		x := &p.next.People[i]
		if x.Gone {
			continue
		}
		if !p.has(x.Key) {
			x.Key = p.newKey(x)
		}
		if x.Next != "" && !p.has(x.Next) {
			x.Next = ""
		}
	}
	p.intent = "把 Hindsight 的密钥写回去"
	done := p.next.Clone()
	var links []*apps.MemoryLink
	for i := range p.next.Links {
		l := done.Links[i]
		u, moved := p.url(l)
		p.next.Links[i].URL, done.Links[i].URL = apps.MemoryStaleURL, apps.MemoryStaleURL
		if p.reachable(l) == nil && (!moved || l.Host == p.host) {
			done.Links[i].URL = u
			links = append(links, &done.Links[i])
		}
	}
	if err := p.setKeys("重写每个人的密钥，重启 Hindsight"); err != nil {
		return err
	}
	if len(links) == 0 {
		return nil
	}
	for _, l := range links {
		if err := p.join(*l); err != nil {
			return err
		}
		if err := p.attach(*l, p.next.Person(l.Person).Key, false, false); err != nil {
			return err
		}
		p.relink++
	}
	p.next.Links = done.Links
	return p.save("记下接着的 Hermes", "")
}

func (p *memoryPlan) retry(who *apps.MemoryPerson) error {
	if p.state != apps.MemoryOK {
		return errors.New("等 Hindsight 正常了再重新整理")
	}
	cmd, err := apps.MemoryRetry(p.rec.Instance, who.ID)
	if err != nil {
		return err
	}
	p.intent = "重新整理 " + who.Name + " 没记住的对话"
	p.step("把没记住、没整理好的重新排上", p.host, cmd, "", apps.MemoryStepTimeout, nil)
	return nil
}
