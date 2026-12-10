package backup

import (
	"bytes"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, p string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRoundTrip(t *testing.T) {
	src := t.TempDir()
	big := make([]byte, 3*chunkSize+123) // 跨好几块，压不动的随机数据
	rand.Read(big)
	write(t, filepath.Join(src, "hostower.db"), big)
	write(t, filepath.Join(src, "master_key"), []byte("not-a-real-key\n"))
	write(t, filepath.Join(src, "recordings", "a", "b.cast"), []byte("hello"))
	write(t, filepath.Join(src, "recordings", "empty.cast"), nil)
	sources := []Source{
		{"hostower.db", filepath.Join(src, "hostower.db")},
		{"master_key", filepath.Join(src, "master_key")},
		{"recordings", filepath.Join(src, "recordings")},
		{"audit.jsonl", filepath.Join(src, "missing")}, // 不存在的跳过
	}
	pass := []byte("correct horse battery")
	var buf bytes.Buffer
	m, err := Create(&buf, pass, "1.2.3", 21, sources)
	if err != nil || len(m.Files) != 4 {
		t.Fatalf("备份：%v %+v", err, m)
	}
	if bytes.Contains(buf.Bytes(), []byte("not-a-real-key")) || bytes.Contains(buf.Bytes(), []byte("master_key")) {
		t.Fatal("备份文件里不该有明文")
	}
	all := func(string) bool { return true }

	dst := t.TempDir()
	got, err := Extract(bytes.NewReader(buf.Bytes()), pass, dst, all)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != "1.2.3" || got.Schema != 21 || len(got.Files) != 4 {
		t.Fatalf("清单不对：%+v", got)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "hostower.db")); !bytes.Equal(b, big) {
		t.Fatal("数据库内容对不上")
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "recordings", "a", "b.cast")); string(b) != "hello" {
		t.Fatal("子目录里的文件没恢复出来")
	}

	// 口令不对。
	if _, err := Extract(bytes.NewReader(buf.Bytes()), []byte("wrong passphrase"), t.TempDir(), all); !errors.Is(err, ErrPassphrase) {
		t.Fatalf("口令不对应该报 ErrPassphrase：%v", err)
	}
	// 被截断：少了最后一块，或者截在块中间。
	for _, cut := range []int{buf.Len() - 1, buf.Len() - 40, buf.Len() / 2, 30} {
		if _, err := Extract(bytes.NewReader(buf.Bytes()[:cut]), pass, t.TempDir(), all); err == nil {
			t.Fatalf("截到 %d 字节应该报错", cut)
		}
	}
	// 改了一个字节。
	bad := append([]byte{}, buf.Bytes()...)
	bad[len(bad)/2] ^= 1
	if _, err := Extract(bytes.NewReader(bad), pass, t.TempDir(), all); err == nil {
		t.Fatal("被改过的备份应该报错")
	}
	// 不是备份文件。
	if _, err := Extract(strings.NewReader("PK\x03\x04 这是别的文件，足够长足够长足够长"), pass, t.TempDir(), all); err == nil || errors.Is(err, ErrPassphrase) {
		t.Fatalf("别的文件应该说不是备份：%v", err)
	}
	// 白名单之外的名字不写。
	only := func(n string) bool { return n == "hostower.db" }
	if _, err := Extract(bytes.NewReader(buf.Bytes()), pass, t.TempDir(), only); err == nil {
		t.Fatal("白名单之外的文件应该被拒绝")
	}
}

// 备份里的名字不能逃出目标目录。
func TestExtractRejectsEscape(t *testing.T) {
	src := t.TempDir()
	write(t, filepath.Join(src, "x"), []byte("x"))
	pass := []byte("correct horse battery")
	for _, name := range []string{"../evil", "/etc/evil", "a/../../evil", `a\..\evil`, "./x"} {
		var buf bytes.Buffer
		if _, err := Create(&buf, pass, "v", 1, []Source{{name, filepath.Join(src, "x")}}); err != nil {
			t.Fatal(err)
		}
		dst := filepath.Join(t.TempDir(), "in")
		os.Mkdir(dst, 0o700)
		if _, err := Extract(&buf, pass, dst, func(string) bool { return true }); err == nil {
			t.Fatalf("%q 应该被拒绝", name)
		}
		if _, err := os.Stat(filepath.Join(filepath.Dir(dst), "evil")); err == nil {
			t.Fatalf("%q 写到了目录外面", name)
		}
	}
}
