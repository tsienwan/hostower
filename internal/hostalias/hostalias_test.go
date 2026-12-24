package hostalias

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/store"
)

func TestClean(t *testing.T) {
	for in, want := range map[string]string{
		"  法兰克福  ":                  "法兰克福",
		"":                          "",
		"   ":                       "",
		"主力  出口":                    "主力 出口",
		"a　b":                       "a b", // 全角空格
		"🇩🇪 Frankfurt":              "🇩🇪 Frankfurt",
		"🖥\ufe0f 主站":                "🖥\ufe0f 主站", // 图标里的变体选择符要留着，不然画成黑白的
		strings.Repeat("长", MaxLen): strings.Repeat("长", MaxLen),
	} {
		if got, err := Clean(in); err != nil || got != want {
			t.Errorf("%q：%q %v，应该是 %q", in, got, err, want)
		}
	}
	for _, in := range []string{
		strings.Repeat("长", MaxLen+1), "两\n行", "a\tb", "a\x00b", "a\u007fb", "a\u0085b",
		"a\u200bb", "a\u200db", "a\ufeffb", "a\u2060b", "a\u00adb", // 零宽、软连字符
		"a\u202eb", "a\u200fb", "a\u2066b", // 方向控制
		"a\u2028b", "a\u2029b", "a\u3164b", "a\u115fb", // 行、段分隔，填充字
		"a\u2800b", "\u2800", "\ufe0f", "\ufe0f \ufe0f", // 盲文空白；只剩变体选择符，等于什么都没写
	} {
		if got, err := Clean(in); err == nil {
			t.Errorf("%q 应该拒绝，得到 %q", in, got)
		}
	}
}

func book(t *testing.T, hosts *[]string) (*Book, func() *Book) {
	t.Helper()
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	open := func() *Book {
		b, err := New(db, func() []string { return *hosts })
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	return open(), open
}

func TestBook(t *testing.T) {
	hosts := []string{"web-1", "web-2", "db-1"}
	b, open := book(t, &hosts)
	ctx := context.Background()
	var log []string
	record := func(old, now string) error { log = append(log, old+">"+now); return nil }
	set := func(host, alias string) error { _, err := b.Set(ctx, host, alias, record); return err }

	if b.Show("web-1") != "web-1" || b.Of("web-1") != "" {
		t.Fatal("没设过别名时应该是真名")
	}
	if err := set("web-1", " Frankfurt "); err != nil {
		t.Fatal(err)
	}
	if b.Show("web-1") != "Frankfurt" || b.Full("zh-CN", "web-1") != "Frankfurt（web-1）" || b.Full("en", "web-1") != "Frankfurt (web-1)" || b.Full("en", "web-2") != "web-2" {
		t.Fatal(b.Show("web-1"), b.Full("zh-CN", "web-1"), b.Full("en", "web-1"))
	}
	// 和别的主机的真名、别名一样都不行，不分大小写；自己的可以。
	for _, a := range []string{"db-1", "DB-1", "frankfurt", "FRANKFURT"} {
		if err := set("web-2", a); err == nil {
			t.Errorf("web-2 不应该能叫 %s", a)
		}
	}
	if err := b.Free("FRANKfurt"); err == nil || b.Free("web-9") != nil {
		t.Fatal("新主机不能和已有的别名重名")
	}
	if err := set("web-1", "FRANKFURT"); err != nil {
		t.Fatal(err)
	}
	// 没有变化就什么都不做；写不进审计就不改。
	n := len(log)
	if err := set("web-1", "FRANKFURT"); err != nil || len(log) != n {
		t.Fatal("没有变化时不应该再记", err, log)
	}
	refuse := errors.New("写不进去")
	if _, err := b.Set(ctx, "web-1", "别的", func(string, string) error { return refuse }); !errors.Is(err, refuse) || b.Of("web-1") != "FRANKFURT" || open().Of("web-1") != "FRANKFURT" {
		t.Fatal("审计写不进去时不应该改", err, b.Of("web-1"))
	}
	if got := b.Pick([]string{"web-1", "web-2", "没有的"}); len(got) != 1 || got["web-1"] != "FRANKFURT" {
		t.Fatal(got)
	}
	if got := b.Pick(nil); got == nil || len(got) != 0 {
		t.Fatal("没有别名时应该是空的，不是 nil")
	}
	// 重新打开还在；填自己的真名、填空都是去掉。
	if open().Of("web-1") != "FRANKFURT" {
		t.Fatal("没存下来")
	}
	if err := set("web-1", "web-1"); err != nil || b.Of("web-1") != "" || open().Of("web-1") != "" {
		t.Fatal("填真名等于没有别名", err)
	}
	if log[len(log)-1] != "FRANKFURT>" {
		t.Fatal(log)
	}

	// 配置文件里后来加了一台和别名同名的主机：别名不作数，两台不能显示成同一个名字。
	if err := set("web-2", "edge"); err != nil {
		t.Fatal(err)
	}
	hosts = append(hosts, "Edge")
	if b.Of("web-2") != "" || b.Show("web-2") != "web-2" || set("web-2", "edge") == nil {
		t.Fatal("和真名撞上的别名不应该再用")
	}
	hosts = hosts[:3]
	// 从清单里去掉的主机不占名字，被别人用了以后再回来也不会重名。
	hosts = []string{"web-1", "db-1"}
	if err := set("db-1", "EDGE"); err != nil {
		t.Fatal(err)
	}
	hosts = []string{"web-1", "web-2", "db-1"}
	if b.Of("web-2") != "" || open().Of("web-2") != "" || b.Of("db-1") != "EDGE" {
		t.Fatal("别名应该让给了 db-1")
	}
	b.Drop("db-1")
	if b.Of("db-1") != "" {
		t.Fatal("删掉的主机不应该还有别名")
	}

	var none *Book
	if none.Show("web-1") != "web-1" || none.Free("x") != nil || len(none.Pick([]string{"web-1"})) != 0 {
		t.Fatal("空的别名簿也要能用")
	}
	none.Drop("web-1")
}

// 看上去一样的写法都算重名：变体选择符、全角、各种横线。
func TestLookalike(t *testing.T) {
	hosts := []string{"db-1", "web-1", "web-2"}
	b, _ := book(t, &hosts)
	ctx := context.Background()
	ok := func(string, string) error { return nil }
	if _, err := b.Set(ctx, "web-1", "🖥\ufe0f 主-站", ok); err != nil {
		t.Fatal(err)
	}
	for _, a := range []string{
		"db-1\ufe0f", "d\ufe0eb-1", "db-1\u180b", "db-1\U000e0100", "db-1 \ufe0f", // 变体选择符
		"ｄｂ－１", "DＢ-1", // 全角
		"db\u20101", "db\u20111", "db\u20121", "db\u20131", "db\u20141", "db\u20151", "db\u22121", "db\ufe631", // 横线
		"🖥 主-站", "🖥\ufe0f 主\u2013站", "🖥\ufe0e 主－站", // 和别的主机的别名
	} {
		if got, err := b.Set(ctx, "web-2", a, ok); err == nil {
			t.Errorf("web-2 不应该能叫 %q，得到 %q", a, got)
		}
		if strings.ContainsRune(a, '主') && b.Free(a) == nil {
			t.Errorf("新主机不应该能叫 %q", a)
		}
	}
	// 自己的可以换个写法；存下来的是填的样子，不是比较用的样子。
	if got, err := b.Set(ctx, "web-1", "主\u2013站 ＃１", ok); err != nil || got != "主\u2013站 ＃１" || b.Show("web-1") != got {
		t.Fatal(got, err)
	}
	if _, err := b.Set(ctx, "web-2", "db-10", ok); err != nil {
		t.Fatal("看得出不同的应该能用", err)
	}
	// 配置文件里后来加的主机和别名看上去一样：别名不再显示。
	hosts = append(hosts, "主-站 #1")
	if b.Of("web-1") != "" {
		t.Fatal("和真名看上去一样的别名不应该再用", b.Of("web-1"))
	}
	// 从清单里去掉的主机让出看上去一样的别名。
	hosts = []string{"db-1", "web-1"}
	if _, err := b.Set(ctx, "db-1", "db\u201310", ok); err != nil {
		t.Fatal(err)
	}
	hosts = []string{"db-1", "web-1", "web-2"}
	if b.Of("web-2") != "" || b.Of("db-1") != "db\u201310" {
		t.Fatal("别名应该让给了 db-1", b.Of("web-2"), b.Of("db-1"))
	}
}

func TestCut(t *testing.T) {
	hosts := []string{"web-1", "web-2", "db-1"}
	b, _ := book(t, &hosts)
	ok := func(string, string) error { return nil }
	for h, a := range map[string]string{"web-1": "Frankfurt", "web-2": "Frankfurt 2 号", "db-1": "数据库, 主"} {
		if _, err := b.Set(context.Background(), h, a, ok); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct{ in, host, rest string }{
		{"web-1 df -h", "web-1", " df -h"},
		{"frankfurt df -h", "web-1", " df -h"},
		{"Frankfurt 2 号 df -h", "web-2", " df -h"},
		{"Frankfurt,web-2 id", "web-1", ",web-2 id"},
		{"数据库, 主 id", "db-1", " id"},
		{"数据库, 主", "db-1", ""},
		{"Frankfurter id", "", "Frankfurter id"},
		{"WEB-1 id", "", "WEB-1 id"}, // 真名区分大小写
		{"", "", ""},
	} {
		host, rest, found := b.Cut(c.in)
		if host != c.host || rest != c.rest || found != (c.host != "") {
			t.Errorf("%q：%q %q %v", c.in, host, rest, found)
		}
	}
}
