package apps

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNewerTags(t *testing.T) {
	tags := []string{"latest", "v3.9.0", "3.9.0", "v3.10.2", "v3.11.0", "3.11.0", "v3.12.0-rc1", "v4.0.1", "v4.1.0", "v2.9.9"}
	same, major := NewerTags("v3.9.0", tags)
	if same != "v3.11.0" || major != "v4.1.0" {
		t.Errorf("v3.9.0：得到 %q %q，期望 v3.11.0、v4.1.0", same, major)
	}
	if same, _ := NewerTags("3.9.0", tags); same != "3.11.0" {
		t.Errorf("不带 v 的写法只和不带 v 的比：得到 %q", same)
	}
	if same, major := NewerTags("v4.1.0", tags); same != "" || major != "" {
		t.Errorf("已经是最新：得到 %q %q", same, major)
	}
	// 仓库中途从日期版本换成语义化版本：旧的 v2026.9.24 不算 v1.0.3 的新大版本；日期版本之间照常比。
	mixed := []string{"v2026.9.24", "v2026.8.1", "v1.0.3", "v1.0.4", "v2.0.0"}
	if same, major := NewerTags("v1.0.3", mixed); same != "v1.0.4" || major != "v2.0.0" {
		t.Errorf("换过编号方式的仓库：%q %q", same, major)
	}
	if same, major := NewerTags("v2026.8.1", mixed); same != "v2026.9.24" || major != "" {
		t.Errorf("日期版本之间：%q %q", same, major)
	}
	if same, major := NewerTags("lts", tags); same != "" || major != "" {
		t.Error("不是 x.y.z 写法时不比较")
	}
	// LinuxServer 的仓库里同一个版本有好几种写法，还有另一套依赖和每日构建：只认干净的 x.y.z。
	lsio := []string{"latest", "nightly", "libtorrentv1", "5.3.1", "5.3.2-libtorrentv1", "libtorrentv1-5.3.2", "5.3.2-r0-ls500", "version-5.3.2-r0", "amd64-5.3.2", "arm64v8-5.3.2", "20.04.1"}
	if same, major := NewerTags("5.3.1", lsio); same != "" || major != "" {
		t.Errorf("LinuxServer 的标签：%q %q", same, major)
	}
	if same, _ := NewerTags("v3.9.0", []string{"v3.10.0", "v3.9.10"}); same != "v3.10.0" {
		t.Errorf("按数字比较而不是按字符：得到 %q", same)
	}
}

func TestTagsPaging(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			w.Write([]byte(`{"token":"t"}`))
			return
		}
		if r.Header.Get("Authorization") != "Bearer t" {
			w.Header().Set("WWW-Authenticate", `Bearer realm="`+srv.URL+`/token",service="s",scope="repository:mhsanaei/3x-ui:pull"`)
			w.WriteHeader(401)
			return
		}
		if r.URL.Query().Get("last") == "" {
			w.Header().Set("Link", `</v2/mhsanaei/3x-ui/tags/list?n=1000&last=v3.9.0>; rel="next"`)
			w.Write([]byte(`{"tags":["v3.8.5","v3.9.0"]}`))
			return
		}
		w.Write([]byte(`{"tags":["v3.10.2","v3.11.0"]}`))
	}))
	defer srv.Close()
	r := NewRegistry()
	r.RegistryBase = func(string) string { return srv.URL }
	tags, err := r.Tags(context.Background(), "ghcr.io/mhsanaei/3x-ui:v3.9.0")
	if err != nil || strings.Join(tags, ",") != "v3.8.5,v3.9.0,v3.10.2,v3.11.0" {
		t.Fatalf("翻页读标签不对：%v %v", tags, err)
	}
}

// 仓库里打错的标签写法和版本号一样，不去掉就会一直提示有新的大版本。
func TestTagsStray(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"tags":["14.3.9","20.04.1","5.2.4","5.3.0","5.3.1","nightly"]}`))
	}))
	defer srv.Close()
	r := NewRegistry()
	r.RegistryBase = func(string) string { return srv.URL }
	tags, err := r.Tags(context.Background(), "linuxserver/qbittorrent:5.3.0")
	if err != nil {
		t.Fatal(err)
	}
	if same, major := NewerTags("5.3.0", tags); same != "5.3.1" || major != "" {
		t.Errorf("得到 %q %q，期望 5.3.1，没有新的大版本", same, major)
	}
}

// 标签列表会缓存；Forget 之后要重新去仓库读，刚发布的版本才看得到。
func TestTagsForget(t *testing.T) {
	tags := `{"tags":["0.1.0","0.1.1"]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(tags))
	}))
	defer srv.Close()
	r := NewRegistry()
	r.RegistryBase = func(string) string { return srv.URL }
	img := "ghcr.io/example/app:0.1.1"
	if got, _ := r.Tags(context.Background(), img); strings.Join(got, ",") != "0.1.0,0.1.1" {
		t.Fatalf("第一次读标签不对：%v", got)
	}
	tags = `{"tags":["0.1.0","0.1.1","0.1.2"]}`
	if got, _ := r.Tags(context.Background(), img); strings.Join(got, ",") != "0.1.0,0.1.1" {
		t.Fatalf("缓存期内应该用缓存：%v", got)
	}
	r.Forget()
	got, _ := r.Tags(context.Background(), img)
	if same, _ := NewerTags("0.1.1", got); same != "0.1.2" {
		t.Fatalf("Forget 之后应该看到 0.1.2：%v %q", got, same)
	}
}
