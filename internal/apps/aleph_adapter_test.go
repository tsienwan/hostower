package apps

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestAlephAdapterTargets(t *testing.T) {
	digest := strings.Repeat("7", 64)
	id := sha256.Sum256([]byte("hostower/search-relay/grant/" + digest))
	base := AlephResources{Instance: "hermes-a", Local: "catalog", AdapterHost: "web-1", Adapter: "catalog", Op: "connect", Mode: "search", GrantSHA256: digest}
	for _, change := range []func(*AlephResources){
		func(x *AlephResources) { x.Mode = "auto" },
		func(x *AlephResources) { x.Mode = "confirm" },
		func(x *AlephResources) { x.AdapterHost = "" },
		func(x *AlephResources) { x.Adapter = "" },
		func(x *AlephResources) { x.Local = "catalog-relay" },
		func(x *AlephResources) { x.Instance = "catalog-relay" },
		func(x *AlephResources) { x.Adapter = "abc;id" },
		func(x *AlephResources) { x.GrantSHA256 = "" },
		func(x *AlephResources) { x.GrantSHA256 += "\n" },
		func(x *AlephResources) { x.Mode, x.Local, x.Op = "", "", "check" },
	} {
		x := base
		change(&x)
		if cmd, err := x.Command(); err == nil || cmd != "" {
			t.Fatal("错误的适配器参数生成了命令")
		}
	}
	local, err := base.Command()
	if err != nil || !strings.Contains(local, "peer=catalog-relay;") || !strings.Contains(local, ".relay.invalid:8660/agent-resources") ||
		!strings.Contains(local, "com.hostower.aleph.adapter=relay") || !strings.Contains(local, fmt.Sprintf(" %x;", id[:8])) || strings.Contains(local, digest) {
		t.Fatal("未使用独立的适配器网络和授权编号")
	}
	shellOK(t, local)
	base.Local, base.Endpoint = "", "https://catalog.example.com/agent-resources"
	remote, err := base.Command()
	if err != nil || !strings.Contains(remote, base.Endpoint) || strings.Contains(remote, "docker network create") {
		t.Fatal("远程适配器不应建立同机网络")
	}
	shellOK(t, remote)
}

func TestAlephAdapterGrantBeforeContact(t *testing.T) {
	runAlephConfig(t, `
import secrets
home=Path.cwd()
key="aleph_res_"+secrets.token_urlsafe(32)
d=hashlib.sha256(key.encode()).hexdigest()
grant=hashlib.sha256(("hostower/search-relay/grant/"+d).encode()).hexdigest()[:16]
source="https://catalog.example.com/agent-resources"
calls=[]
reply=secrets.token_hex(8)
def inspect_grant(url, token, mode):
    calls.append(url)
    assert token == key and url == source and mode == "search"
    return dict(version=1, url=url, mode=mode, grant=reply, limit=10)
def reject(token,url=source,mode="search"):
    sys.stdin=io.StringIO(token)
    try:
        apply_change(home,"connect",mode,url,grant)
        raise AssertionError()
    except Refused:
        pass
reject("aleph_res_"+secrets.token_urlsafe(32))
reject(key,mode="auto")
assert not calls
reject(key)
assert calls==[source] and not (home/".env").exists()
reply=grant
sys.stdin=io.StringIO(key)
apply_change(home,"connect","search",source,grant)
apply_change(home,"commit","","")
reject(key,"https://other.example.com/agent-resources")
assert calls==[source,source]
apply_change(home,"disconnect","","")
apply_change(home,"commit","","")
assert key not in (home/".env").read_text()
`)
}

func TestAlephAdapterObservedPeers(t *testing.T) {
	record := func(app, name string) string { return recordJSON(Record{App: app, Type: TypeCompose, Instance: name}) }
	net := "hw-ar-" + strings.Repeat("a", 20)
	lines := []string{record(SearchAdapter, "lookup"), record("hermes-docker", "bot"), record("prowlarr", "index"), record("aleph", "lookup-relay"), "---",
		"lookup\tlookup-relay\trunning\tUp\t\tindex_default," + net,
		"lookup\tlookup-search\trunning\tUp\t\t",
		"bot\tbot\trunning\tUp\t\tbot_default," + net,
		"index\tindex\trunning\tUp\t\tindex_default,lookup_default",
		"lookup-relay\tlookup-relay\trunning\tUp\t\tlookup-relay_default", "---"}
	list := ParseList(strings.Join(lines, "\n"))
	if len(list) != 4 || !slices.Equal(list[1].SearchPeers, []string{"lookup"}) || len(list[2].SearchPeers) != 0 {
		t.Fatal("适配器专网应显示逻辑实例名，不能作为完整 Aleph 参与 Prowlarr 配对")
	}
	lines[9] += "," + net
	if got := ParseList(strings.Join(lines, "\n")); len(got[1].SearchPeers) != 0 {
		t.Fatal("存在冲突的专网不应显示为已连接")
	}
}

func TestAlephAdapterNetworkLifecycle(t *testing.T) {
	sh, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("没有 bash")
	}
	// 四个相邻实例分别为适配器、同名 Aleph、以 -relay 结尾的 Aleph 和另一份 Hermes。
	const fake = `
set -e
n=hw-ar-aaaaaaaaaaaaaaaaaaaa
docker() {
 if [ "$1" = inspect ]; then
   case "$6" in
     lookup-relay) if [ "$spoof" = 1 ]; then echo 'lookup-relay lookup-relay aleph'; else echo 'lookup lookup relay'; fi;;
     bot) echo 'bot bot hermes';;
     *) return 4;;
   esac
   return
 fi
 [ "$1" = network ] || return 5
 case "$2" in
  ls) echo "$n";;
  inspect) case "$4" in
   *Internal*hermes*) echo "true $n bot";;
   *Internal*peer*) echo "true $n $peer";;
   *Labels*hermes*) echo bot;;
   *Labels*peer*) echo "$peer";;
   *Containers*) echo "$members";;
   *) return 6;;
  esac;;
  connect|disconnect|rm) echo "$*" >&2;;
  *) return 7;;
 esac
}
`
	for _, tc := range []struct {
		app, inst, peer, members string
		remove, spoof, fail      bool
		want                     string
	}{
		{SearchAdapter, "lookup", "lookup/relay", "bot", false, false, false, "connect --alias lookup-hw-ar-aaaaaaaaaaaaaaaaaaaa.relay.invalid hw-ar-aaaaaaaaaaaaaaaaaaaa lookup-relay"},
		{SearchAdapter, "lookup", "lookup/relay", "bot", true, false, false, "disconnect hw-ar-aaaaaaaaaaaaaaaaaaaa bot"},
		{"hermes-docker", "bot", "lookup/relay", "lookup-relay", false, false, false, "connect --alias bot-hw-ar-aaaaaaaaaaaaaaaaaaaa"},
		{"hermes-docker", "bot", "lookup/relay", "lookup-relay", true, false, false, "disconnect hw-ar-aaaaaaaaaaaaaaaaaaaa lookup-relay"},
		{SearchAdapter, "lookup", "lookup/relay", "bot", false, true, true, ""},
		{"hermes-docker", "bot", "lookup/relay", "lookup-relay", false, true, true, ""},
		{"hermes-docker", "bot", "lookup/relay", "lookup-relay", true, true, true, ""},
		{SearchAdapter, "lookup", "lookup/relay", "bot third", false, false, true, ""},
		{SearchAdapter, "lookup", "lookup", "bot", false, false, false, ""},
		{SearchAdapter, "lookup", "lookup", "bot", true, false, false, ""},
		{"aleph", "lookup", "lookup/relay", "bot", false, false, false, ""},
		{"aleph", "lookup-relay", "lookup/relay", "bot", true, false, false, ""},
	} {
		part := alephNetworks(Record{App: tc.app, Instance: tc.inst}, tc.remove)
		cmd := exec.Command(sh, "-s")
		cmd.Dir = t.TempDir()
		spoof := "0"
		if tc.spoof {
			spoof = "1"
		}
		cmd.Stdin = strings.NewReader(fake + "peer=" + tc.peer + "\nmembers='" + tc.members + "'\nspoof=" + spoof + "\ntrue" + part + "\n")
		raw, err := cmd.CombinedOutput()
		out := string(raw)
		if (err != nil) != tc.fail || tc.want == "" && out != "" || !strings.Contains(out, tc.want) || tc.remove && tc.want != "" && !strings.Contains(out, "network rm") {
			t.Fatalf("补网或卸载不符合预期 %+v %v：%s", tc, err, out)
		}
	}
}

func TestAlephAdapterLocalChecks(t *testing.T) {
	sh, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("没有 bash")
	}
	dir := t.TempDir()
	for _, name := range []string{"bot", "lookup"} {
		d := filepath.Join(dir, ".hostower", "apps", name)
		if err := os.MkdirAll(d, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "app.json"), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	link := AlephResources{Instance: "bot", Local: "lookup", Adapter: "lookup", AdapterHost: "web-1", Op: "connect", Mode: "search", GrantSHA256: strings.Repeat("a", 64)}
	connect, err := link.Command()
	if err != nil {
		t.Fatal(err)
	}
	const fake = `
export HOME="$PWD"
flock(){ return 0; }
docker(){
 case "$1" in
  inspect)
   if [ "$2" = -f ];then echo true;return;fi
   if [ "$#" -eq 7 ];then printf 'true\ntrue\n';return;fi
   case "$6" in
    bot) case "$5" in *project*) echo 'bot bot hermes';;*) echo 'bot hermes';;esac;;
    lookup-relay) if [ "$bad" = 1 ];then echo 'lookup-relay lookup-relay aleph';else echo 'lookup lookup relay';fi;;
    lookup-search) echo 'lookup lookup search';;
    *) return 1;;
   esac;;
  exec) case "${10}" in status) echo empty;;connect) echo submitted >&2;;esac;;
  restart) return 0;;
  network) case "$2" in
   create) echo created >&2;touch "$HOME/exists";;
   inspect)
     [ -e "$HOME/exists" ] || return 1
     case "$4" in
      *Internal*) echo "true $net bot";;
      *peer*) echo "lookup/relay";;
      *Containers*) return 0;;
     esac;;
   connect) echo "attached:$5:$6" >&2;;
   *) return 1;;
  esac;;
 esac
}
`
	for _, bad := range []string{"1", "0"} {
		cmd := exec.Command(sh, "-s")
		cmd.Dir = dir
		cmd.Stdin = strings.NewReader(fake + "bad=" + bad + "\n" + connect + "\n")
		raw, err := cmd.CombinedOutput()
		result := string(raw)
		if bad == "1" {
			if err == nil || strings.Contains(result, "created") || strings.Contains(result, "submitted") {
				t.Fatalf("容器冒名时应在创建网络前拒绝：%s", result)
			}
		} else if err != nil || !strings.Contains(result, "submitted") || !strings.Contains(result, ":lookup-relay") || !strings.Contains(result, ":bot") || strings.Contains(result, ":lookup-search") {
			t.Fatalf("只应接入 relay 与 Hermes：%v %s", err, result)
		}
	}
}
