package apps

import (
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

// profile 会转换成大写环境变量名，连字符变为下划线。可接受的名字不能因此重名。
func TestAlephProfileBoundaries(t *testing.T) {
	for _, op := range []string{"connect", "check", "disconnect", "recover"} {
		req := AlephResources{Instance: "hermes-a", Op: op}
		if op == "connect" {
			req.Local, req.Mode = "catalog", "search"
		}
		for _, name := range []string{"a_b", "a.b", "A-B", "-a", "a-b\n", "default", strings.Repeat("a", 41)} {
			req.Profile = name
			if cmd, err := req.Command(); err == nil || cmd != "" {
				t.Fatalf("%s 不应为 %q 生成命令", op, name)
			}
		}
		for _, name := range []string{"", "a-b", "a--b", "ab", "1-b", strings.Repeat("a", 40)} {
			req.Profile = name
			if _, err := req.Command(); err != nil {
				t.Fatalf("%s 应允许 %q：%v", op, name, err)
			}
		}
	}
}

func TestAlephProfileVariables(t *testing.T) {
	runAlephConfig(t, `
import secrets
inspect_grant = lambda url, key, mode: dict(version=1, url=url, mode=mode, grant=secrets.token_hex(8), limit=3)
base=Path.cwd()
for name, suffix in (("a-b", "A_B"), ("a--b", "A__B"), ("ab", "AB"), ("1-b", "1_B")):
    home=base/"profiles"/name
    home.mkdir(parents=True)
    token="aleph_res_"+secrets.token_urlsafe(32)
    sys.stdin=io.StringIO(token)
    url="https://catalog.example.com/agent-resources"
    apply_change(home,"connect","search",url)
    apply_change(home,"commit","","")
    variable=TOKEN+"_PROFILE_"+suffix
    assert (home/".env").read_text()==variable+"='"+token+"'\n"
    assert json.loads((home/"config.yaml").read_text())["mcp_servers"][SERVICE]==spec(url,variable)
`)
}

func TestAlephNetworksPerAssistant(t *testing.T) {
	names := map[string]bool{}
	pattern := regexp.MustCompile(`net=(hw-ar-[0-9a-f]{20});`)
	for _, id := range []string{"hermes-a", "hermes-b"} {
		for _, profile := range []string{"", "writer"} {
			x := AlephResources{Instance: id, Profile: profile, Op: "connect", Local: "catalog", Mode: "search"}
			cmd, err := x.Command()
			if err != nil {
				t.Fatal(err)
			}
			m := pattern.FindStringSubmatch(cmd)
			if len(m) != 2 || names[m[1]] || !strings.Contains(cmd, "http://catalog-"+m[1]+":8660/agent-resources") {
				t.Fatal("助手未使用独立的网络和别名")
			}
			names[m[1]] = true
			for _, op := range []string{"disconnect", "recover", "check"} {
				again, err := (AlephResources{Instance: id, Profile: profile, Op: op}).Command()
				if err != nil || !strings.Contains(again, m[0]) {
					t.Fatalf("操作 %s 未锁定同一位助手", op)
				}
			}
		}
	}
}

// 模拟一个 Aleph 与两个 Hermes 相连，另有同机独立实例和混入第三方容器的异常专网。
// 只使用 shell 函数模拟 Docker，验证完整补网与卸载命令，不使用真实容器。
func TestAlephResourceRejoinAndUninstall(t *testing.T) {
	sh, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("没有 bash")
	}
	const fake = `
set -e
a=hw-ar-aaaaaaaaaaaaaaaaaaaa
b=hw-ar-bbbbbbbbbbbbbbbbbbbb
unrelated=hw-ar-cccccccccccccccccccc
docker() {
 [ "$1" = network ] || return 5
 case "$2" in
  ls)
   printf '%s\n' "$a" "$unrelated" "$b"
   ;;
  inspect)
   case "$5" in
    "$a") peer=catalog; owner=hermes-a;;
    "$b") peer=catalog; owner=hermes-b;;
    "$unrelated") peer=second; owner=hermes-c;;
   esac
   case "$4" in
    *Internal*hermes*) echo "true $5 $owner";;
    *Internal*peer*) echo "true $5 $peer";;
    *Labels*hermes*) echo "$owner";;
    *Labels*peer*) echo "$peer";;
    *Containers*)
      if [ "$mode" = hermes ]; then echo "$peer"; else echo "$owner"; fi
      if [ "$extra" = 1 ] && [ "$5" = "$a" ]; then echo third; fi
      ;;
    *) return 1;;
   esac
   ;;
  connect|disconnect|rm) echo "$*" >&2;;
  *) return 1;;
 esac
}
`
	for _, tc := range []struct {
		app, inst, role string
		remove, extra   bool
		want            []string
	}{
		{"aleph", "catalog", "peer", false, false, []string{"connect --alias catalog-hw-ar-aaaa", "connect --alias catalog-hw-ar-bbbb"}},
		{"hermes-docker", "hermes-a", "hermes", false, false, []string{"connect --alias hermes-a-hw-ar-aaaa"}},
		{"aleph", "catalog", "peer", true, false, []string{"disconnect hw-ar-aaaaaaaaaaaaaaaaaaaa hermes-a", "disconnect hw-ar-bbbbbbbbbbbbbbbbbbbb hermes-b"}},
		{"hermes-docker", "hermes-a", "hermes", true, false, []string{"disconnect hw-ar-aaaaaaaaaaaaaaaaaaaa catalog"}},
		{"aleph", "catalog", "peer", false, true, []string{"connect --alias catalog-hw-ar-bbbb"}},
		{"aleph", "catalog", "peer", true, true, []string{"disconnect hw-ar-bbbbbbbbbbbbbbbbbbbb hermes-b"}},
	} {
		part := alephNetworks(Record{App: tc.app, Instance: tc.inst}, tc.remove)
		check := "extra=0"
		if tc.extra {
			check = "extra=1"
		}
		cmd := exec.Command(sh, "-s")
		cmd.Dir = t.TempDir()
		cmd.Stdin = strings.NewReader(fake + "mode=" + tc.role + "\n" + check + "\ntrue" + part + "\n")
		res, err := cmd.CombinedOutput()
		output := string(res)
		if (err != nil) != tc.extra || strings.Contains(output, "hw-ar-cccc") || tc.extra && strings.Contains(output, "hw-ar-aaaa") || tc.role == "hermes" && strings.Contains(output, "hw-ar-bbbb") {
			t.Fatalf("误操作其他专网 %v：%s", err, output)
		}
		for _, want := range tc.want {
			if !strings.Contains(output, want) {
				t.Fatalf("未恢复或释放网络 %s：%s", want, output)
			}
		}
		if tc.remove != strings.Contains(output, "network rm") {
			t.Fatalf("清理范围不符：%s", output)
		}
	}
}
