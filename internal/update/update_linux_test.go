//go:build linux

package update

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

// 用一个假的发布页走完整个流程：检查 → 下载 → 验签 → 核对版本 → 就位。
// “新版本”是一段只会打印版本号的脚本。
func TestApply(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	_, wrong, _ := ed25519.GenerateKey(rand.Reader)
	key := base64.StdEncoding.EncodeToString(pub)
	script := func(v string) []byte { return []byte("#!/bin/sh\necho hostower " + v + " schema 5\n") }

	var tag string
	var bin []byte
	var sig string
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/owner/hostower/releases/latest":
			fmt.Fprintf(w, `{"tag_name":%q,"html_url":"https://example.com/r","assets":[{"name":%q,"browser_download_url":%q},{"name":%q,"browser_download_url":%q}]}`,
				tag, AssetName(), srv.URL+"/bin", AssetName()+".sig", srv.URL+"/sig")
		case "/bin":
			w.Write(bin)
		case "/sig":
			w.Write([]byte(sig))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	run := func() (*Updater, string, string, error) {
		dir := t.TempDir()
		restarted := ""
		u := New(Config{Version: "v1.0.0", Repo: "owner/hostower", PubKey: key, API: srv.URL, DataDir: dir,
			Restart: func(p string) { restarted = p }})
		if !u.Status().Supported {
			t.Fatalf("应该支持更新：%s", u.Status().Reason)
		}
		return u, dir, restarted, u.Apply(context.Background())
	}

	// 正常的新版本：就位并请求重启。
	tag, bin = "v1.1.0", script("v1.1.0")
	sig = Sign(priv, bin)
	u, dir, _, err := run()
	if err != nil {
		t.Fatal(err)
	}
	if st := u.Status(); st.State != "restarting" || st.Latest != "v1.1.0" || !st.Newer {
		t.Fatalf("状态不对：%+v", st)
	}
	if p, v, ok := Staged(dir, "v1.0.0", key); !ok || v != "v1.1.0" || p == "" {
		t.Fatalf("就位的版本不对：%s %s %v", p, v, ok)
	}
	// 上次切换没成功（标记还在）：放弃这份更新。
	MarkPending(dir)
	if _, _, ok := Staged(dir, "v1.0.0", key); ok {
		t.Fatal("切换失败过的版本不应该再接力")
	}
	if _, err := os.Stat(stagedPath(dir)); err == nil {
		t.Fatal("失败的版本应该被删掉")
	}

	// 没有更新：什么都不做。
	tag, bin = "v1.0.0", script("v1.0.0")
	sig = Sign(priv, bin)
	if u, dir, _, err = run(); err != nil || u.Status().State != "idle" {
		t.Fatalf("没有新版本时不应该动：%v %+v", err, u.Status())
	}
	if _, _, ok := Staged(dir, "v1.0.0", key); ok {
		t.Fatal("不应该有就位的版本")
	}

	// 别人签的：拒绝。
	tag, bin = "v1.2.0", script("v1.2.0")
	sig = Sign(wrong, bin)
	if u, dir, _, err = run(); err == nil {
		t.Fatal("签名不对应该失败")
	}
	if _, _, ok := Staged(dir, "v1.0.0", key); ok || u.Status().Error == "" {
		t.Fatal("签名不对时不应该留下任何东西")
	}

	// 签名是真的，但文件其实是旧版本（拿旧版本冒充新版本）：拒绝。
	tag, bin = "v1.3.0", script("v0.9.0")
	sig = Sign(priv, bin)
	if _, dir, _, err = run(); err == nil {
		t.Fatal("版本对不上应该失败")
	}
	if _, _, ok := Staged(dir, "v1.0.0", key); ok {
		t.Fatal("版本对不上时不应该留下任何东西")
	}
}

// 换上新版本之前就位的那一份要留作退路：新版本没起来就换回它，而不是直接退到镜像里更老的版本。
func TestFailedSwitchFallsBack(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	key := base64.StdEncoding.EncodeToString(pub)
	dir := t.TempDir()
	put := func(v string) {
		t.Helper()
		bin := []byte("#!/bin/sh\necho hostower " + v + " schema 5\n")
		if _, err := receive(dir, bin, []byte(Sign(priv, bin))); err != nil {
			t.Fatal(err)
		}
		if _, err := promote(dir); err != nil {
			t.Fatal(err)
		}
	}
	staged := func(want string) {
		t.Helper()
		if _, v, ok := Staged(dir, "v1.0.0", key); v != want || ok != (want != "") {
			t.Fatalf("就位的应该是 %q，现在是 %q", want, v)
		}
	}

	put("v1.1.0")
	MarkPending(dir)
	MarkHealthy(dir, "v1.1.0")
	if !Proven(dir, "v1.1.0") || Proven(dir, "v1.2.0") {
		t.Fatal("启动成功过的版本要记下来")
	}
	if _, failed := FailedSwitch(dir, key); failed {
		t.Fatal("启动成功了就不算失败")
	}
	staged("v1.1.0")

	put("v1.2.0")
	staged("v1.2.0")
	MarkPending(dir)
	f, failed := FailedSwitch(dir, key)
	if !failed || f.Version != "v1.2.0" || f.At == 0 {
		t.Fatalf("应该认出没起来的版本：%+v", f)
	}
	if err := RecordFailure(dir, f); err != nil {
		t.Fatal(err)
	}
	staged("v1.1.0")
	if got := LastFailure(dir); got == nil || got.Version != "v1.2.0" || got.Noted {
		t.Fatalf("应该记下失败的版本：%+v", got)
	}

	// 就位的文件坏了：换它之前的那一份。
	put("v1.3.0")
	os.WriteFile(stagedPath(dir), []byte("坏了"), 0o700)
	staged("v1.1.0")

	// 都用不了时什么都不留。
	Discard(dir)
	staged("")

	// 已经在用更新的版本：失败记录作废；还没有就留着。
	if u := New(Config{Version: "v1.0.0", Repo: "o/r", PubKey: key, DataDir: dir}); u.Status().Failed == nil {
		t.Fatal("页面上应该说明上次更新失败了")
	}
	if u := New(Config{Version: "v1.2.0", Repo: "o/r", PubKey: key, DataDir: dir}); u.Status().Failed != nil || LastFailure(dir) != nil {
		t.Fatal("已经在用这个版本时失败记录应该清掉")
	}
}

// 自动更新不再反复换到起不来的版本；手动更新可以再试。
func TestAutoSkipsFailedVersion(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	bin := []byte("#!/bin/sh\necho hostower v1.1.0 schema 5\n")
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/bin":
			w.Write(bin)
		case "/sig":
			w.Write([]byte(Sign(priv, bin)))
		default:
			fmt.Fprintf(w, `{"tag_name":"v1.1.0","assets":[{"name":%q,"browser_download_url":%q},{"name":%q,"browser_download_url":%q}]}`,
				AssetName(), srv.URL+"/bin", AssetName()+".sig", srv.URL+"/sig")
		}
	}))
	defer srv.Close()
	dir := t.TempDir()
	os.MkdirAll(dir+"/update", 0o700)
	writeFailure(dir, Failure{Version: "v1.1.0", At: 1})
	restarted := 0
	u := New(Config{Version: "v1.0.0", Repo: "o/r", PubKey: base64.StdEncoding.EncodeToString(pub), API: srv.URL, DataDir: dir, Restart: func(string) { restarted++ }})
	if err := u.apply(context.Background(), true); err != nil || restarted != 0 || !u.Status().Newer {
		t.Fatalf("自动更新应该跳过它：%v %d", err, restarted)
	}
	if err := u.apply(context.Background(), false); err != nil || restarted != 1 {
		t.Fatalf("手动更新应该能再试：%v %d", err, restarted)
	}
}
