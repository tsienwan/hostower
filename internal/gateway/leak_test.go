package gateway

import (
	"encoding/binary"
	"net"
	"testing"
	"time"
)

func stunRequest(attrs int) []byte {
	b := make([]byte, 20+attrs)
	binary.BigEndian.PutUint16(b[0:2], 0x0001)
	binary.BigEndian.PutUint16(b[2:4], uint16(attrs))
	binary.BigEndian.PutUint32(b[4:8], stunMagic)
	for i := 8; i < 20; i++ {
		b[i] = byte(i)
	}
	return b
}

// xorAddr 从响应里解出 XOR-MAPPED-ADDRESS。
func xorAddr(t *testing.T, req, resp []byte) (net.IP, int) {
	t.Helper()
	if binary.BigEndian.Uint16(resp[0:2]) != 0x0101 || string(resp[4:20]) != string(req[4:20]) {
		t.Fatalf("响应头不对：%x", resp[:20])
	}
	if binary.BigEndian.Uint16(resp[20:22]) != 0x0020 {
		t.Fatalf("不是 XOR-MAPPED-ADDRESS")
	}
	a := resp[24:]
	port := int(binary.BigEndian.Uint16(a[2:4]) ^ uint16(stunMagic>>16))
	key := make([]byte, 16)
	binary.BigEndian.PutUint32(key, stunMagic)
	copy(key[4:], req[8:20])
	ip := make(net.IP, len(a)-4)
	for i := range ip {
		ip[i] = a[4+i] ^ key[i]
	}
	return ip, port
}

func TestStunReply(t *testing.T) {
	req := stunRequest(0)
	for _, from := range []*net.UDPAddr{
		{IP: net.ParseIP("203.0.113.7"), Port: 54321},
		{IP: net.ParseIP("2001:db8::7"), Port: 40000},
	} {
		resp := stunReply(req, from)
		if resp == nil {
			t.Fatalf("%v 没有回应", from)
		}
		ip, port := xorAddr(t, req, resp)
		if !ip.Equal(from.IP) || port != from.Port {
			t.Fatalf("解出 %v:%d，应为 %v", ip, port, from)
		}
		if len(resp)-len(req) > 24 {
			t.Fatalf("回应比请求大太多：%d 对 %d", len(resp), len(req))
		}
	}
	bad := stunRequest(0)
	bad[1] = 0x11 // 不是绑定请求
	if stunReply(bad, &net.UDPAddr{IP: net.ParseIP("203.0.113.7"), Port: 1}) != nil {
		t.Fatal("不该回应别的消息")
	}
	if stunReply(stunRequest(0)[:19], &net.UDPAddr{IP: net.ParseIP("203.0.113.7"), Port: 1}) != nil {
		t.Fatal("不该回应太短的包")
	}
	odd := stunRequest(4)
	if stunReply(odd[:22], &net.UDPAddr{IP: net.ParseIP("203.0.113.7"), Port: 1}) != nil {
		t.Fatal("长度字段对不上时不该回应")
	}
}

func TestStunServer(t *testing.T) {
	var st stunServer
	if err := st.open("127.0.0.1", 0, 2*time.Second); err != nil {
		t.Fatal(err)
	}
	st.mu.Lock()
	addr := st.conn.LocalAddr().(*net.UDPAddr)
	st.mu.Unlock()
	c, err := net.DialUDP("udp", nil, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: addr.Port})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	req := stunRequest(0)
	got := 0
	buf := make([]byte, 100)
	for i := 0; i < stunPerSource+5; i++ {
		c.Write(req)
		c.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
		if n, err := c.Read(buf); err == nil {
			ip, port := xorAddr(t, req, buf[:n])
			if !ip.Equal(net.IPv4(127, 0, 0, 1)) || port != c.LocalAddr().(*net.UDPAddr).Port {
				t.Fatalf("回应的地址不对：%v:%d", ip, port)
			}
			got++
		}
	}
	if got != stunPerSource {
		t.Fatalf("同一来源应该只回应 %d 次，回应了 %d 次", stunPerSource, got)
	}
	if src := st.sources(); len(src) != 1 || src[0] != "127.0.0.1" {
		t.Fatalf("来源记录不对：%v", src)
	}
	// 到时间自己关掉。
	deadline := time.Now().Add(5 * time.Second)
	for {
		st.mu.Lock()
		closed := st.conn == nil
		st.mu.Unlock()
		if closed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("窗口过了还没关")
		}
		time.Sleep(100 * time.Millisecond)
	}
}
