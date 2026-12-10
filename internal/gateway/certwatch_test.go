package gateway

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/netcfg"
)

func TestCertsOf(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	st := netcfg.Status{
		Certs: []netcfg.Cert{{Name: "example.com", Domains: []string{"example.com", "www.example.com"}, Expiry: "2026-12-06 10:00:00+00:00", Days: 5, Valid: true}},
		Sites: []netcfg.Site{
			{Address: "www.example.com", TLS: "le"},        // certbot 已经报过：不连
			{Address: "app.example.com:8443", TLS: "auto"}, // 连
			{Address: "app.example.com:8443", TLS: "auto"}, // 重复：只连一次
			{Address: "down.example.com", TLS: "custom"},   // 连不上：不报
			{Address: "192.0.2.10:8443", TLS: "custom"},    // IP：不连
			{Address: "plain.example.com", TLS: "http"},    // 没有 HTTPS
			{Address: "self.example.com", TLS: "internal"}, // 自签：不看
			{Address: "localhost", TLS: "auto"},            // 不是域名
		},
	}
	var dialed []string
	dial := func(_ context.Context, host, port string) (time.Time, error) {
		dialed = append(dialed, host+":"+port)
		if host == "down.example.com" {
			return time.Time{}, errors.New("连不上")
		}
		return now.Add(36 * time.Hour), nil
	}
	got := certsOf(context.Background(), st, now, dial)
	if len(dialed) != 2 || dialed[0] != "app.example.com:8443" || dialed[1] != "down.example.com:443" {
		t.Fatalf("连了不该连的地址：%v", dialed)
	}
	if len(got) != 2 || got[0].Name != "example.com" || got[0].Days != 5 ||
		got[1].Name != "app.example.com:8443" || got[1].Days != 1 || got[1].Expiry != "2026-12-02 12:00:00 UTC" {
		t.Fatalf("结果不对：%+v", got)
	}
}

func TestDaysLeft(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		d    time.Duration
		want int
	}{{15 * 24 * time.Hour, 15}, {47 * time.Hour, 1}, {time.Hour, 0}, {-time.Hour, -1}, {-25 * time.Hour, -2}} {
		if got := daysLeft(now.Add(c.d), now); got != c.want {
			t.Errorf("%v：得到 %d，应该是 %d", c.d, got, c.want)
		}
	}
}

func TestPublicAddr(t *testing.T) {
	for addr, want := range map[string]bool{
		"8.8.8.8": true, "2001:4860:4860::8888": true, // hygiene:allow
		"127.0.0.1": false, "10.0.0.1": false, "192.168.1.1": false, "169.254.169.254": false, // hygiene:allow
		"100.64.0.1": false, "::1": false, "fd00::1": false, "::ffff:10.0.0.1": false, "0.0.0.0": false, // hygiene:allow
	} {
		if got := publicAddr(netip.MustParseAddr(addr)); got != want {
			t.Errorf("%s：得到 %v，应该是 %v", addr, got, want)
		}
	}
}
