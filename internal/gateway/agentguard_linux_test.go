package gateway

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// 假的 docker 和 hermes，放在 PATH 最前面。docker exec 开的进程自成一个会话：主机上的 docker 被杀，它收不到信号，
// 只会看到标准输入断开。hermes 按 MODE 决定怎么跑，跑命令时一条在自己的进程组里，一条另开会话；
// 还有一条另开会话的脚本，等 hermes 一退出就换到下一条命令。
var guardFakes = map[string]string{
	"docker": `#!/bin/sh
[ "$1" = inspect ] && { echo true; exit; }
shift
while :; do case "$1" in -i) shift;; -u) shift 2;; *) break;; esac; done
shift
exec setsid "$@"
`,
	"hermes": `#!/bin/sh
if [ "$MODE" = args ]; then
  for a in "$@"; do printf '[%s]\n' "$a"; done
  echo "标准输入 $(wc -c) 字节"; echo 出错的话 >&2; exit 7
fi
case $MODE in stubborn) trap '' TERM;; *) trap 'sleep 2; echo bye; exit' TERM;; esac
sleep 300 & setsid sleep 300 &
setsid sh -c "while kill -0 $$ 2>/dev/null; do sleep 0.1; done; sleep 300; :" &
echo ready
while :; do sleep 300; done
`,
}

// guardShells 是用来当 sh 的几种 shell：容器里和主机上可能是其中任何一种，这台机器上有哪些就试哪些。
// 每种给一个目录，里面是它（叫 sh）和假的 docker、hermes。要在用例并行起来之前写好：一边写一边有别的用例在启动进程的话，
// 那个进程会短暂地占着正在写的文件，这时运行它会报“文件正忙”。
func guardShells(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, name := range []string{"dash", "bash", "busybox"} {
		p, err := exec.LookPath(name)
		if err != nil {
			continue
		}
		dir := t.TempDir()
		for name, body := range guardFakes {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Symlink(p, filepath.Join(dir, "sh")); err != nil {
			t.Fatal(err)
		}
		out[name] = dir
	}
	if _, err := exec.LookPath("setsid"); err != nil || len(out) == 0 {
		t.Skip("没有 setsid 或认识的 shell")
	}
	return out
}

// guardRun 准备好一次运行：命令就是真的渲染出来的那一条，dir 是 guardShells 给的目录。left 数还剩几个由它开出来的进程（按环境变量里的记号认）。
func guardRun(t *testing.T, dir, mode, prompt string) (cmd *exec.Cmd, left func() int) {
	t.Helper()
	line, err := agentCommand(chatPeer{Kind: "hermes", Container: "hermes"}, prompt, false, false, agentTune{})
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 8)
	rand.Read(b)
	mark := "GUARD_TEST=" + hex.EncodeToString(b)
	cmd = exec.Command(filepath.Join(dir, "sh"), "-c", line)
	cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "HOME="+dir, "MODE="+mode, mark)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	left = func() (n int) {
		envs, _ := filepath.Glob("/proc/[0-9]*/environ")
		for _, p := range envs {
			if e, err := os.ReadFile(p); err == nil && bytes.Contains(e, []byte(mark)) {
				n++
			}
		}
		return n
	}
	return cmd, left
}

func gone(left func() int, within time.Duration) bool {
	for end := time.Now().Add(within); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if left() == 0 {
			return true
		}
	}
	return false
}

// 正常做完时，看护不改变参数、标准输入、输出和退出码，也不留下进程。
func TestAgentGuardKeepsRun(t *testing.T) {
	prompt := "第一行 \"双引号\" '单引号' $HOME `id` \\n *\n第二行"
	for name, dir := range guardShells(t) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cmd, left := guardRun(t, dir, "args", prompt)
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			start := time.Now()
			cmd.Run()
			if code := cmd.ProcessState.ExitCode(); code != 7 {
				t.Errorf("退出码应该是助手的 7：%d", code)
			}
			if out := stdout.String(); !strings.HasPrefix(out, "[chat]\n[--format]\n[stream-json]\n[-q]\n["+prompt+"]\n[--continue]\n") || !strings.HasSuffix(out, "\n标准输入 0 字节\n") {
				t.Errorf("参数或输出变了：%q", out)
			}
			if stderr.String() != "出错的话\n" {
				t.Errorf("标准错误变了：%q", stderr.String())
			}
			if d := time.Since(start); d > 10*time.Second {
				t.Errorf("做完以后等了太久：%v", d)
			}
			if !gone(left, 3*time.Second) {
				t.Errorf("还剩 %d 个进程", left())
			}
		})
	}
}

// 助手做完，整条命令就结束，不等主机这头的心跳睡完那一秒。机器忙的时候会慢一点，跑几次看最快的。
func TestAgentGuardNoDelay(t *testing.T) {
	for name, dir := range guardShells(t) {
		t.Run(name, func(t *testing.T) {
			best := time.Hour
			for i := 0; i < 5 && best > 800*time.Millisecond; i++ {
				cmd, _ := guardRun(t, dir, "args", "x")
				var out bytes.Buffer // 不是文件：要等到没有人占着输出才算结束，和执行器一样
				cmd.Stdout, cmd.Stderr = &out, &out
				start := time.Now()
				cmd.Run()
				best = min(best, time.Since(start))
			}
			if best > 800*time.Millisecond {
				t.Errorf("做完以后还在等：最快 %v", best)
			}
		})
	}
}

// 助手一启动就退出时（比如容器里没有这个命令），整条命令也要马上结束，不能卡到超时。看护这时刚开出来，每种 shell 多试几次才碰得到。
func TestAgentGuardQuickExit(t *testing.T) {
	for name, dir := range guardShells(t) {
		if err := os.Remove(filepath.Join(dir, "hermes")); err != nil {
			t.Fatal(err)
		}
		for i := range 12 {
			t.Run(fmt.Sprintf("%s/%d", name, i), func(t *testing.T) {
				t.Parallel()
				cmd, left := guardRun(t, dir, "", "x")
				stuck := time.AfterFunc(10*time.Second, func() { syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) })
				cmd.Run()
				if !stuck.Stop() || cmd.ProcessState.ExitCode() != 127 {
					t.Errorf("应该马上退出，退出码 127：%v", cmd.ProcessState)
				}
				if !gone(left, 10*time.Second) {
					t.Errorf("还剩 %d 个进程", left())
				}
			})
		}
	}
}

// 主机上这头没了，容器里的助手和它开的命令都要停下，不管它理不理 TERM、命令在不在别的会话里。
// 理 TERM 的（polite）要两秒收尾，得等它做完。
func TestAgentGuardStops(t *testing.T) {
	stops := map[string]func(cmd *exec.Cmd){
		// 执行器取消、超时、暂停：整个进程组
		"整组": func(cmd *exec.Cmd) { syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) },
		// 有的 SSH 服务端只结束登录 shell
		"只有shell": func(cmd *exec.Cmd) { cmd.Process.Kill() },
	}
	for name, dir := range guardShells(t) {
		for _, mode := range []string{"polite", "stubborn"} {
			for how, stop := range stops {
				t.Run(name+"/"+mode+"/"+how, func(t *testing.T) {
					t.Parallel()
					cmd, left := guardRun(t, dir, mode, "x")
					out := guardReady(t, cmd, left)
					stop(cmd)
					cmd.Process.Wait()
					if !gone(left, 15*time.Second) {
						t.Fatalf("还剩 %d 个进程", left())
					}
					if last, _ := out.ReadString('\n'); (last == "bye\n") != (mode == "polite") {
						t.Errorf("停下以后最后一句是 %q", last)
					}
				})
			}
		}
	}
}

// 面板退出或者 SSH 断开时没有谁来发信号，只是父进程没了：也要停下。
// 面板更新、从页面重启是原地换成新进程，父进程的进程号还在，一样要停下。
func TestAgentGuardStopsWithoutParent(t *testing.T) {
	sleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("没有 sleep")
	}
	ends := map[string]string{
		"父进程没了":   "",
		"父进程原地换掉": "; exec env -i " + sleep + " 60", // 不带记号，不会数进剩下的进程里
	}
	for name, dir := range guardShells(t) {
		for how, end := range ends {
			t.Run(name+"/"+how, func(t *testing.T) {
				t.Parallel()
				cmd, left := guardRun(t, dir, "polite", "x")
				line := cmd.Args[2]
				cmd.Args = []string{"sh", "-c", `sh -c "$LINE" & read -r x` + end}
				cmd.Env = append(cmd.Env, "LINE="+line)
				in, err := cmd.StdinPipe()
				if err != nil {
					t.Fatal(err)
				}
				guardReady(t, cmd, left)
				in.Close()
				ok := gone(left, 15*time.Second)
				cmd.Process.Kill()
				cmd.Process.Wait()
				if !ok {
					t.Errorf("还剩 %d 个进程", left())
				}
			})
		}
	}
}

// guardReady 启动它，等到助手跑起来、几条命令也开了，再多看一会儿：没人停它的时候它不能自己停。返回它后面的输出。
func guardReady(t *testing.T, cmd *exec.Cmd, left func() int) *bufio.Reader {
	t.Helper()
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	r := bufio.NewReader(out)
	if line, err := r.ReadString('\n'); line != "ready\n" {
		t.Fatalf("助手没跑起来：%q %v", line, err)
	}
	time.Sleep(2500 * time.Millisecond)
	if n := left(); n < 6 {
		t.Fatalf("没人停它，应该还在跑：剩 %d 个进程", n)
	}
	return r
}
