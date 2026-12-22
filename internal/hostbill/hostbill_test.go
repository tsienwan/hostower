package hostbill

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/store"
)

func at(s string) time.Time {
	t, err := time.ParseInLocation(layout+" 15:04", s, time.Local)
	if err != nil {
		panic(err)
	}
	return t
}

func TestClean(t *testing.T) {
	ok := Info{Provider: " Example Cloud ", Expires: "2026-12-31", Cycle: "year", Price: "19.9", Currency: "USD", Note: "第一行\n第二行", URL: "https://example.com/renew?id=1"}
	got, err := ok.Clean()
	if err != nil || got.Provider != "Example Cloud" {
		t.Fatalf("%+v %v", got, err)
	}
	for name, f := range map[string]func(*Info){
		"日期":      func(i *Info) { i.Expires = "2026-02-30" },
		"日期太远":    func(i *Info) { i.Expires = "9999-01-01" },
		"周期":      func(i *Info) { i.Cycle = "week" },
		"没填周期":    func(i *Info) { i.Cycle = "" },
		"价格不是数字":  func(i *Info) { i.Price = "1e3" },
		"价格是负数":   func(i *Info) { i.Price = "-1" },
		"三位小数":    func(i *Info) { i.Price = "1.234" },
		"币种":      func(i *Info) { i.Currency = "usd" },
		"http 链接": func(i *Info) { i.URL = "http://example.com" },
		"脚本链接":    func(i *Info) { i.URL = "javascript:alert(1)" },
		"链接带账号":   func(i *Info) { i.URL = "https://user:pass@example.com" },
		"链接没有域名":  func(i *Info) { i.URL = "https:///renew" },
		"服务商换行":   func(i *Info) { i.Provider = "a\nb" },
	} {
		bad := ok
		f(&bad)
		if _, err := bad.Clean(); err == nil {
			t.Errorf("%s：应该报错", name)
		}
	}
	// 没填价格时不留币种。
	if got, err := (Info{Cycle: "month", Currency: "USD"}).Clean(); err != nil || got.Currency != "" {
		t.Errorf("%+v %v", got, err)
	}
}

func TestNext(t *testing.T) {
	for _, c := range []struct {
		expires, cycle string
		day            int
		now, want      string
	}{
		{"2026-12-25", "month", 25, "2026-12-23 10:00", "2027-01-25"},
		{"2026-12-25", "quarter", 25, "2026-12-23 10:00", "2027-03-25"},
		{"2026-12-25", "half", 25, "2026-12-23 10:00", "2027-06-25"},
		{"2026-12-25", "year", 25, "2026-12-23 10:00", "2027-12-25"},
		{"2027-01-31", "month", 31, "2027-01-30 10:00", "2027-02-28"}, // 2 月没有 31 号
		{"2027-02-28", "month", 31, "2027-02-27 10:00", "2027-03-31"}, // 再续回到 31 号
		{"2028-02-29", "year", 29, "2028-02-01 10:00", "2029-02-28"},
		{"2026-09-10", "month", 10, "2026-12-23 10:00", "2027-01-10"}, // 早就过期：推到今天之后
		{"2026-11-23", "month", 23, "2026-12-23 10:00", "2027-01-23"}, // 不会停在今天
	} {
		got, err := Info{Expires: c.expires, Cycle: c.cycle, day: c.day}.next(at(c.now))
		if err != nil || got != c.want {
			t.Errorf("%s 按 %s 续：%s（要 %s）%v", c.expires, c.cycle, got, c.want, err)
		}
	}
	if _, err := (Info{Expires: "2026-12-25", Cycle: "none"}).next(at("2026-12-23 10:00")); err == nil {
		t.Error("不续费的不能续")
	}
	if _, err := (Info{Cycle: "month"}).next(at("2026-12-23 10:00")); err == nil {
		t.Error("没填到期日不能续")
	}
}

func TestSaveAndRenew(t *testing.T) {
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, now := context.Background(), at("2027-01-29 23:30")
	get := func() Info {
		all, err := All(ctx, db, now)
		if err != nil {
			t.Fatal(err)
		}
		return all["web-1"]
	}
	in := Info{Provider: "Example Cloud", Expires: "2027-01-31", Cycle: "month", Price: "5.5", Currency: "USD", URL: "https://example.com/renew"}
	if err := Save(ctx, db, "web-1", in); err != nil {
		t.Fatal(err)
	}
	if got := get(); got.Price != "5.50" || got.Days == nil || *got.Days != 2 || !got.Soon {
		t.Fatalf("%+v", got)
	}
	if next, err := Renew(ctx, db, "web-1", "2027-01-31", now); err != nil || next != "2027-02-28" {
		t.Fatal(next, err)
	}
	// 又点了一次（页面上还是旧的到期日）：不再推。
	if _, err := Renew(ctx, db, "web-1", "2027-01-31", now); !errors.Is(err, ErrChanged) {
		t.Fatalf("应该拒绝：%v", err)
	}
	// 按月续费的剩 30 天不算快到期；同样的日子，按年的算。
	if got := get(); *got.Days != 30 || got.Soon {
		t.Fatalf("%+v", got)
	}
	// 只改备注，不影响“原来是 31 号”。
	in.Expires, in.Note = "2027-02-28", "备注"
	if err := Save(ctx, db, "web-1", in); err != nil {
		t.Fatal(err)
	}
	if next, err := Renew(ctx, db, "web-1", "2027-02-28", now); err != nil || next != "2027-03-31" {
		t.Fatal(next, err)
	}
	in.Expires, in.Cycle, in.Price = "2027-02-28", "year", "12"
	if err := Save(ctx, db, "web-1", in); err != nil {
		t.Fatal(err)
	}
	if got := get(); !got.Soon || got.Price != "12" {
		t.Fatalf("%+v", got)
	}
	// 全清空就是删掉。
	if err := Save(ctx, db, "web-1", Info{Cycle: "month"}); err != nil {
		t.Fatal(err)
	}
	if all, _ := All(ctx, db, now); len(all) != 0 {
		t.Fatalf("%+v", all)
	}
}
