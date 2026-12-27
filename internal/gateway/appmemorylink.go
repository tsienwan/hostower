package gateway

import (
	"errors"
	"net"
	"slices"

	"github.com/tsienwan/hostower/internal/apps"
)

// ---------- “已安装 → 记忆”：接上、断开一个 Hermes，改每轮带多少 ----------
//
// 在同一台主机上的，让 Hindsight 加入它的容器网络；在另一台主机上的，走两台主机之间的隧道，需要时先把 Hindsight 的监听地址改成隧道地址。

// link 是对一个 Hermes 的操作。
func (p *memoryPlan) link(who *apps.MemoryPerson, in appMemoryBody) error {
	if !apps.InstanceRe.MatchString(in.Link.Instance) {
		return errors.New("实例名不合法")
	}
	name := hermesTitle(in.Link.Host, in.Link.Instance)
	old := p.next.Link(in.Link.Host, in.Link.Instance)
	if in.Op == "connect" {
		return p.connect(who, old, in)
	}
	if old == nil || old.Person != who.ID {
		return errors.New("名单里没有这个 Hermes 了，关掉重新打开再试")
	}
	l := *old
	leave := ""
	if l.Host == p.host {
		leave = l.Instance
	}
	drop := func() {
		p.next.Links = slices.DeleteFunc(p.next.Links, func(x apps.MemoryLink) bool { return x.Host == l.Host && x.Instance == l.Instance })
	}
	switch in.Op {
	case "disconnect":
		if err := p.reachable(l); err != nil {
			return err
		}
		if err := p.detach(l, who.ID); err != nil {
			return err
		}
		drop()
		p.intent = "断开 " + name + " 和 Hindsight"
		return p.save("记下已经断开", leave)
	case "size":
		if err := p.reachable(l); err != nil {
			return err
		}
		cmd, err := apps.MemoryResize(l.Instance, who.ID, in.Size)
		if err != nil {
			return err
		}
		p.intent = "改 " + name + " 每轮带多少记忆"
		p.step("改 "+name+" 每轮带多少", l.Host, cmd, "", apps.MemoryStepTimeout, nil)
		old.Size = in.Size
		return p.save("记下新的设置", "")
	default: // 仅在实例已经找不到或主机离线时才允许放弃本地记录。
		switch p.linkState(l) {
		case linkMissing, linkOffline:
		case linkStopped:
			return p.reachable(l)
		default:
			return errors.New(name + " 仍在运行，请先断开")
		}
		drop()
		p.intent = "从 Hindsight 的名单里去掉 " + name
		return p.save("从名单里去掉 "+name, leave)
	}
}

// connect 接上一个 Hermes；已经接着这个人的就是重新接上。
func (p *memoryPlan) connect(who *apps.MemoryPerson, old *apps.MemoryLink, in appMemoryBody) error {
	if err := p.healthy(); err != nil {
		return err
	}
	name := hermesTitle(in.Link.Host, in.Link.Instance)
	size := in.Size
	if old != nil && size == 0 {
		size = old.Size
	}
	l := apps.MemoryLink{Host: in.Link.Host, Instance: in.Link.Instance, Person: who.ID, Size: size}
	if _, ok := p.s.Kernel.Inventory().Host(l.Host); !ok {
		return errors.New("主机 " + l.Host + " 不存在")
	}
	// 每个 Hermes 只能接一个人的记忆：看所有 Hindsight 的名单，容器里的标记执行时再查一次。
	all := p.s.allInstalled(p.ctx, p.a)
	for _, ha := range all {
		p.hosts[ha.Host] = ha
	}
	if o, linked := p.s.memoryOwners(all)[l.Host+"/"+l.Instance]; linked {
		switch {
		case o.conflict || o.host != p.host || o.inst != p.rec.Instance:
			return errors.New(name + " 接着另一个 Hindsight（" + hermesTitle(o.host, o.inst) + "）：先在那边断开")
		case old == nil || old.Person != who.ID:
			return errors.New(name + " 接着 " + o.person + " 的记忆：先断开，再接")
		}
	}
	if old != nil && old.Person != who.ID {
		return errors.New("名单里没有这个 Hermes 了，关掉重新打开再试")
	}
	if err := p.reachable(l); err != nil {
		return err
	}
	if !p.has(who.Key) {
		return errors.New(who.Name + " 的密钥在凭据库里找不到了：先点“修好”")
	}
	if l.Host == p.host {
		l.URL = apps.MemoryLocalURL(p.rec.Instance)
	} else if err := p.tunnel(&l); err != nil {
		return err
	}
	if err := p.join(l); err != nil {
		return err
	}
	if old == nil {
		p.intent = "把 " + name + " 接到 " + who.Name + " 的记忆"
		// 记录没了、容器里还接着的（恢复过备份、去掉过记录）：先断开，把没发出去的对话收好，免得补发到这个人名下。
		if err := p.detach(l, apps.MemoryAnyone); err != nil {
			return err
		}
		p.next.Links = append(p.next.Links, l)
	} else {
		p.intent = "重新接上 " + name
		*old = l
	}
	if err := p.attach(l, who.Key, old == nil, old != nil); err != nil {
		return err
	}
	return p.save("记下接着的 Hermes", "")
}

// tunnel 定下另一台主机上的 Hermes 用哪个地址，需要时先改 Hindsight 的监听地址，并把已经接着的别的主机上的一起改好。
func (p *memoryPlan) tunnel(l *apps.MemoryLink) error {
	var others []*apps.MemoryLink
	hosts := []string{p.host, l.Host}
	for i := range p.next.Links {
		x := &p.next.Links[i]
		if x.Host == p.host || x.Host == l.Host && x.Instance == l.Instance {
			continue
		}
		others = append(others, x)
		if !slices.Contains(hosts, x.Host) {
			hosts = append(hosts, x.Host)
		}
	}
	bind, port := p.bind()
	nets := p.s.detectAll(p.ctx, p.a, hosts)
	addr := func(host, prefer string) (string, error) {
		mine, theirs := nets[p.host], nets[host]
		if mine == nil || theirs == nil {
			return "", errors.New("现在读不出 " + p.host + " 和 " + host + " 的网络情况，等一下再试")
		}
		t := appTunnel(*mine, *theirs, prefer)
		if t == "" {
			return "", errors.New(p.host + " 和 " + host + " 之间还没有隧道：先在“网络”页用 WireGuard 或 Tailscale 把两台主机连起来")
		}
		return t, nil
	}
	to, err := addr(l.Host, bind)
	if err != nil {
		return err
	}
	l.URL = "http://" + net.JoinHostPort(to, port)
	if bind == to {
		return nil
	}
	if p.app.Version != p.app.EffectiveRecord(p.rec).Version {
		return errors.New(p.rec.Instance + " 有新版本 " + p.app.Version + "：先更新，再接别的主机上的 Hermes")
	}
	for _, x := range others {
		if err := p.reachable(*x); err != nil {
			return err
		}
		t, err := addr(x.Host, to)
		if err != nil {
			return err
		}
		// Hindsight 只能监听一个隧道地址：换过去会让走另一条隧道的断掉。
		if t != to {
			return errors.New(x.Host + " 和 " + l.Host + " 到 " + p.host + " 走的不是同一条隧道，Hindsight 不能同时给两边用：先把它们连进同一个网络，或者断开 " + hermesTitle(x.Host, x.Instance))
		}
	}
	set, err := p.app.PlanConfigure(p.rec, map[string]string{"bind": to}, nil)
	if err != nil {
		return err
	}
	undo := ""
	if len(others) == 0 {
		// 有别的 Hermes 一起改时不退回：退回去同样会让已经改好的连不上。
		back, err := p.app.PlanConfigure(p.rec, map[string]string{"bind": bind}, nil)
		if err != nil {
			return err
		}
		undo = back.Command
	}
	p.bindTo = to
	p.step("把 Hindsight 的监听地址改成隧道地址 "+to, p.host, set.Command, undo, apps.MemoryStepTimeout, nil)
	for _, x := range others {
		x.URL = "http://" + net.JoinHostPort(to, port)
		who := p.next.Person(x.Person)
		if !p.has(who.Key) {
			return errors.New(who.Name + " 的密钥在凭据库里找不到了：先点“修好”")
		}
		if err := p.attach(*x, who.Key, false, false); err != nil {
			return err
		}
		p.relink++
	}
	return nil
}
