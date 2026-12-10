package gateway

import (
	"encoding/binary"
	"net"
	"strconv"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/kernel/risk"
)

// dnsQuery 拼一个标准的 A 查询。
func dnsQuery(name string, qtype uint16) []byte {
	b := []byte{0xab, 0xcd, 0x01, 0x00, 0, 1, 0, 0, 0, 0, 0, 0}
	b = append(b, dnsName(name)...)
	b = binary.BigEndian.AppendUint16(b, qtype)
	return binary.BigEndian.AppendUint16(b, 1)
}

func TestLeakDNSReply(t *testing.T) {
	d := &dnsServer{zone: "dnscheck.example.com", count: map[string]int{}, ids: map[string][]string{"0123456789abcdef": nil}}
	from := net.ParseIP("203.0.113.9")

	// 子域名下的名字：回“没有记录”，不带任何地址；编号是面板发的，记下来源。解析器会把大小写打乱（0x20），照样认。
	q := dnsQuery("w-0123456789ABCDEF.DnsCheck.Example.COM", 1)
	resp := d.reply(q, from)
	if resp == nil {
		t.Fatal("子域名下的查询应该有回应")
	}
	if resp[0] != 0xab || resp[1] != 0xcd {
		t.Fatal("事务号要原样带回")
	}
	flags := binary.BigEndian.Uint16(resp[2:4])
	if flags&0x8000 == 0 || flags&0x0400 == 0 || flags&0x000f != 0 || flags&0x0100 == 0 {
		t.Fatalf("应该是权威的成功回应，RD 原样带回：%04x", flags)
	}
	if an, ns := binary.BigEndian.Uint16(resp[6:8]), binary.BigEndian.Uint16(resp[8:10]); an != 0 || ns != 1 {
		t.Fatalf("不该带回答，只带一条 SOA：%d %d", an, ns)
	}
	if !strings.Contains(string(resp), "DnsCheck") {
		t.Fatal("问题部分要原样带回（保留大小写）")
	}
	if len(resp) != len(q)+47 {
		t.Fatalf("回应只该比请求多一条压缩过的 SOA：%d → %d", len(q), len(resp))
	}
	// SOA 的名字是指回问题里那个子域名的压缩指针。
	if off := int(binary.BigEndian.Uint16(resp[len(q):len(q)+2]) &^ 0xc000); !strings.EqualFold(string(resp[off+1:off+9]), "dnscheck") {
		t.Fatalf("压缩指针应指向子域名：%d", off)
	}
	if got := d.ids["0123456789abcdef"]; len(got) != 1 || got[0] != "203.0.113.9" {
		t.Fatalf("应记下来问的解析器：%v", got)
	}
	// 同一个解析器再来问（AAAA）不重复记。
	d.reply(dnsQuery("w-0123456789abcdef.dnscheck.example.com", 28), from)
	if len(d.ids["0123456789abcdef"]) != 1 {
		t.Fatal("同一个来源只记一次")
	}
	// 不是面板发的编号：照样回“没有记录”，但不记。
	if d.reply(dnsQuery("w-ffffffffffffffff.dnscheck.example.com", 1), net.ParseIP("198.51.100.7")) == nil || len(d.ids) != 1 {
		t.Fatal("不认识的编号不该被记下")
	}
	// 别的域名、回应报文、不是 IN 类、带压缩指针的、太短的：一律不回。
	bad := [][]byte{
		dnsQuery("example.com", 1),
		dnsQuery("dnscheck.example.com.evil.example.net", 1),
		dnsQuery("xdnscheck.example.com", 1),
		append([]byte{0xab, 0xcd, 0x81, 0x00}, dnsQuery("a.dnscheck.example.com", 1)[4:]...),
		append(dnsQuery("a.dnscheck.example.com", 1)[:len(dnsQuery("a.dnscheck.example.com", 1))-1], 3),
		{0xab, 0xcd, 0x01, 0x00, 0, 1, 0, 0, 0, 0, 0, 0, 0xc0, 0x0c, 0, 1, 0, 1},
		{1, 2, 3},
	}
	for i, b := range bad {
		if d.reply(b, from) != nil {
			t.Errorf("第 %d 个不该有回应", i)
		}
	}
	// 同一个来源超过上限就不回了。
	for i := 0; i < dnsPerSource+5; i++ {
		d.reply(q, net.ParseIP("198.51.100.8"))
	}
	if d.reply(q, net.ParseIP("198.51.100.8")) != nil {
		t.Fatal("同一个来源超过上限应该不再回应")
	}
}

// 真的开一个端口走一遍：没设子域名时不开；设了以后查得到来源，窗口里的编号互不串。
func TestLeakDNSOpen(t *testing.T) {
	s, _ := chatSetup(t)
	s.Dev = true
	if s.leakDNSOpen() != nil {
		t.Fatal("没设子域名时不该开端口")
	}
	pc, err := net.ListenPacket("udp", "127.0.0.1:0") // 找一个空闲端口
	if err != nil {
		t.Fatal(err)
	}
	port := pc.LocalAddr().(*net.UDPAddr).Port
	pc.Close()
	c, err := leakDNSConfig{Zone: "DNSCheck.Example.com.", Port: port}.validate()
	if err != nil || c.Zone != "dnscheck.example.com" {
		t.Fatal(c, err)
	}
	id, err := s.dns.open("127.0.0.1", c, leakWindow)
	if err != nil {
		t.Fatal(err)
	}
	other, _ := s.dns.open("127.0.0.1", c, leakWindow)
	conn, err := net.Dial("udp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.Write(dnsQuery("w-"+id+".dnscheck.example.com", 1))
	buf := make([]byte, 512)
	n, err := conn.Read(buf)
	if err != nil || n < 12 {
		t.Fatal("应该收到回应", err)
	}
	if got := s.dns.resolvers(id); len(got) != 1 || got[0] != "127.0.0.1" {
		t.Fatalf("应记下来源：%v", got)
	}
	if got := s.dns.resolvers(other); len(got) != 0 {
		t.Fatalf("另一次检测不该看到：%v", got)
	}
	for _, bad := range []leakDNSConfig{{Zone: "example"}, {Zone: "a b.example.com"}, {Zone: "dnscheck.example.com", Port: 70000}, {Zone: "-x.example.com"}} {
		if _, err := bad.validate(); err == nil {
			t.Errorf("%+v 应该被拒绝", bad)
		}
	}
	// 让主机去解析名字的那条命令必须是只读的（L0），否则只读查询会拒绝它。
	if v := risk.New().Classify(LeakDNSHostCommand("h-" + id + ".dnscheck.example.com")); v.Level != risk.L0 {
		t.Fatalf("主机检测的命令应该是 L0：%v", v.Level)
	}
}
