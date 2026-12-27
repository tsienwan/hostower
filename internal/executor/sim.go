package executor

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"math"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/tsienwan/hostower/internal/inventory"
)

// Sim 是模拟主机执行器：不连接任何真实机器，只用于开发模式、演示和测试。
// 它只在 --dev 下注册。
type Sim struct {
	// Paced 让多行输出一行一行慢慢出来，像真主机那样（开发预览用）。测试里不开，免得干等。
	Paced bool

	mu    sync.Mutex
	hosts map[string]*simHost
	start time.Time
}

type simHost struct {
	seed            float64
	total, idle     float64
	last            time.Time
	files           map[string][]byte
	rx, tx, dr, dw  float64
	stopped         map[string]bool
	images          []string
	ncpu            int
	memKB, diskKB   int64
	diskUse, memUse float64
	os, kernel      string
	curlInstalled   bool                      // 测速时自动装过 curl
	traceInstalled  bool                      // 测速时自动装过 traceroute
	ooklaInstalled  bool                      // 测速时下载过 Ookla 的程序
	apps            map[string]*simApp        // 应用市场装过的实例
	leftBackups     map[string][]simBackup    // 应用卸载以后留在主机上的备份：实例 → 备份
	netState        *simNet                   // 防火墙和 Caddy
	services        []*simService             // systemd 服务
	cleaned         map[string]bool           // 磁盘清理过的几项
	removedVolumes  map[string]bool           // 删掉的数据卷
	copies          []simCopy                 // 从别的主机复制来的应用备份
	fallback        *simFallback              // Hermes 的备用模型
	hermesMemory    map[string]*simMemoryLink // 每个 Hermes 接着谁的记忆
}

// hasCurl：模拟一部分主机上没有 curl，用来演示“先安装再测速”。
func (sh *simHost) hasCurl() bool { return sh.seed < 0.7 || sh.curlInstalled }

// hasTrace：模拟一部分主机上没有 traceroute 和 tracepath，用来演示顺便安装。
func (sh *simHost) hasTrace() bool { return sh.seed < 0.4 || sh.traceInstalled }

// NewSim 创建模拟执行器。
func NewSim() *Sim {
	return &Sim{hosts: map[string]*simHost{}, start: time.Now().Add(-37 * 24 * time.Hour)}
}

func (s *Sim) host(h inventory.Host) *simHost {
	sh, ok := s.hosts[h.Name]
	if ok {
		return sh
	}
	hf := fnv.New32a()
	hf.Write([]byte(h.Name))
	seed := float64(hf.Sum32()%1000) / 1000
	oses := []string{"Debian GNU/Linux 12 (bookworm)", "Ubuntu 24.04.1 LTS", "Rocky Linux 9.4 (Blue Onyx)", "Alpine Linux v3.20"}
	kernels := []string{"6.1.0-26-amd64", "6.8.0-48-generic", "5.14.0-427.el9.x86_64", "6.6.58-0-lts"}
	idx := int(seed*1000) % len(oses)
	sh = &simHost{
		seed:    seed,
		last:    time.Now(),
		ncpu:    []int{2, 4, 8, 16}[int(seed*977)%4],
		memKB:   []int64{2, 4, 8, 16, 32}[int(seed*613)%5] * 1024 * 1024,
		diskKB:  []int64{40, 80, 160, 320}[int(seed*389)%4] * 1024 * 1024,
		diskUse: 0.18 + 0.6*math.Mod(seed*7.3, 1),
		memUse:  0.25 + 0.5*math.Mod(seed*3.7, 1),
		os:      oses[idx],
		kernel:  kernels[idx],
	}
	// sim_disk 把根分区的使用率固定成给定的百分比，用来演示磁盘告警。
	if v, err := strconv.ParseFloat(h.Vars["sim_disk"], 64); err == nil && v > 0 && v < 100 {
		sh.diskUse = v / 100
	}
	sh.files = map[string][]byte{
		"/etc/hostname":            []byte(h.Name + "\n"),
		"/etc/os-release":          []byte(fmt.Sprintf("PRETTY_NAME=%q\nID=linux\n", sh.os)),
		"/etc/hosts":               []byte("127.0.0.1 localhost\n::1 localhost\n"),
		"/etc/motd":                []byte("模拟主机：这里的一切都是假的。\n"),
		"/etc/nginx/nginx.conf":    []byte("worker_processes auto;\n\nevents {\n    worker_connections 1024;\n}\n\nhttp {\n    server {\n        listen 80;\n        server_name example.com;\n        root /var/www/html;\n    }\n}\n"),
		"/opt/stack/compose.yaml":  []byte("services:\n  web:\n    image: nginx:1.27\n    ports: [\"80:80\"]\n  app:\n    image: example/app:2.4.1\n    restart: unless-stopped\n"),
		"/opt/stack/.env.example":  []byte("APP_ENV=production\nLOG_LEVEL=info\n"),
		"/var/log/syslog":          []byte("Nov 13 09:00:01 " + h.Name + " CRON[812]: (root) CMD (run-parts /etc/cron.hourly)\nNov 13 09:17:42 " + h.Name + " systemd[1]: Started Daily apt download activities.\n"),
		"/var/www/html/index.html": []byte("<!doctype html>\n<title>example</title>\n<h1>It works</h1>\n"),
		"/home/ops/README":         []byte("ops 账号的家目录。\n"),
	}
	s.hosts[h.Name] = sh
	return sh
}

func (s *Sim) offline(h inventory.Host) error {
	if h.Vars["sim_state"] == "offline" {
		return fmt.Errorf("连接 %s 失败：连接超时", h.Addr)
	}
	return nil
}

// util 返回 0..1 的 CPU 利用率，随时间平滑波动。
func (sh *simHost) util(t time.Time) float64 {
	x := float64(t.UnixMilli()) / 1000
	u := 0.08 + 0.35*sh.seed +
		0.12*math.Sin(x/47+sh.seed*20) +
		0.08*math.Sin(x/11+sh.seed*50) +
		0.04*math.Sin(x/3.1+sh.seed*90)
	if sh.seed > 0.82 {
		u += 0.35
	}
	return math.Max(0.01, math.Min(0.99, u))
}

// simHome 是模拟主机上登录账号的家目录。
const simHome = "/home/hostower"

func (s *Sim) Exec(ctx context.Context, h inventory.Host, command string, out io.Writer) (int, error) {
	if err := s.offline(h); err != nil {
		return -1, err
	}
	if a := oneTimeAuth(ctx); a != nil || strings.Contains(command, "/etc/sudoers.d/90-hostower") {
		// 新主机接入：模拟主机上只核对确实带着一次性凭据（真的 SSH 执行器会用它单独登录一次）。
		if a == nil || a.Validate() != nil {
			return -1, fmt.Errorf("连接 %s 失败：接入要用一次性凭据登录", h.Addr)
		}
		fmt.Fprintf(out, "[sim] 用一次性凭据（%s）以 %s 登录 %s\nhostower: 专用账号 hostower 已经准备好\n", a.Kind(), a.User, h.Name)
		return 0, nil
	}
	s.mu.Lock()
	sh := s.host(h)
	s.mu.Unlock()

	if rest, ok := strings.CutPrefix(command, `cd "$HOME" 2>/dev/null && ls -1dt -- `); ok {
		// 列助手的记忆文件（面板的“记忆”）：模拟主机的家目录是 /home/hostower，没有时先放一份示例。
		globs := strings.Fields(strings.SplitN(rest, " 2>/dev/null", 2)[0])
		s.mu.Lock()
		defer s.mu.Unlock()
		var hits []string
		match := func() {
			hits = hits[:0]
			for f := range sh.files {
				rel, ok := strings.CutPrefix(f, simHome+"/")
				if !ok {
					continue
				}
				for _, g := range globs {
					if m, _ := path.Match(g, rel); m {
						hits = append(hits, rel)
						break
					}
				}
			}
		}
		match()
		if len(hits) == 0 && len(globs) > 0 {
			sample := strings.ReplaceAll(globs[0], "*", "MEMORY")
			sh.files[simHome+"/"+sample] = []byte("# 记忆（模拟）\n\n- 面板在 /srv/panel，改完跑 npm run build。\n- 所有者喜欢先说计划再动手。\n")
			match()
		}
		sort.Strings(hits)
		for _, f := range hits {
			fmt.Fprintln(out, f)
		}
		fmt.Fprintln(out, "@home "+simHome)
		return 0, nil
	}
	s.mu.Lock()
	code, ok := simDockerCp(command, sh.files, out)
	s.mu.Unlock()
	if ok {
		return code, nil
	}
	if command == StreamProbeCommand {
		// 持续采样：每个间隔输出一轮，直到被取消。
		for {
			if _, err := s.Exec(ctx, h, ProbeCommand, out); err != nil {
				return -1, err
			}
			io.WriteString(out, "\n"+StreamProbeEnd+"\n")
			select {
			case <-ctx.Done():
				return -1, ctx.Err()
			case <-time.After(StreamProbeInterval):
			}
		}
	}
	if command == ProbeCommand {
		s.mu.Lock()
		defer s.mu.Unlock()
		now := time.Now()
		dt := now.Sub(sh.last).Seconds()
		sh.last = now
		u := sh.util(now)
		sh.total += dt * 100 * float64(sh.ncpu)
		sh.idle += dt * 100 * float64(sh.ncpu) * (1 - u)
		load := u * float64(sh.ncpu)
		mem := sh.memUse + 0.04*math.Sin(float64(now.Unix())/90+sh.seed*10)
		used := int64(float64(sh.diskKB) * sh.diskUse)
		fmt.Fprintf(out, "%.2f %.2f %.2f 2/312 4711\n---\n", load, load*0.9, load*0.8)
		fmt.Fprintf(out, "MemTotal: %d kB\nMemAvailable: %d kB\nBuffers: %d kB\nCached: %d kB\nSReclaimable: %d kB\n---\n", sh.memKB, int64(float64(sh.memKB)*(1-mem)), sh.memKB/50, int64(float64(sh.memKB)*0.22), sh.memKB/40)
		fmt.Fprintf(out, "cpu  %d 0 0 %d 0 0 0 0 0 0\n---\n", int64(sh.total-sh.idle), int64(sh.idle))
		fmt.Fprintf(out, "Filesystem 1024-blocks Used Available Capacity Mounted on\n/dev/vda1 %d %d %d %d%% /\ntmpfs 1024000 0 1024000 0%% /dev/shm\n/dev/vda15 126710 11800 114910 10%% /boot/efi\n/dev/vdb1 %d %d %d %d%% /data\n---\n", sh.diskKB, used, sh.diskKB-used, int(sh.diskUse*100), sh.diskKB*2, sh.diskKB/3, sh.diskKB*2-sh.diskKB/3, 16)
		fmt.Fprintf(out, "%.2f 0.00\n---\nLinux %s\n---\nPRETTY_NAME=%q\n---\n%d\n---\n", now.Sub(s.start).Seconds()*(0.3+sh.seed), sh.kernel, sh.os, sh.ncpu)
		sh.rx += dt * (40e3 + 9e6*u*sh.seed)
		sh.tx += dt * (25e3 + 4e6*u*(1-sh.seed))
		fmt.Fprintf(out, "Inter-|   Receive  |  Transmit\n face |bytes packets|bytes packets\n    lo: 1000 10 0 0 0 0 0 0 1000 10 0 0 0 0 0 0\n  eth0: %d 100 0 0 0 0 0 0 %d 100 0 0 0 0 0 0\n---\n", int64(sh.rx), int64(sh.tx))
		fmt.Fprintf(out, "SwapTotal: %d kB\nSwapFree: %d kB\n---\n", sh.memKB/4, int64(float64(sh.memKB/4)*(1-0.3*sh.seed)))
		for i := 0; i < 90+int(sh.seed*140); i++ {
			fmt.Fprintf(out, "%d\n", 1+i*37)
		}
		fmt.Fprint(out, "cpuinfo\nmeminfo\nstat\n---\n")
		sh.dr += dt * (2e3 + 3e6*u*sh.seed) / 512
		sh.dw += dt * (40e3 + 9e6*u*(1-sh.seed)) / 512
		fmt.Fprintf(out, " 254 0 vda 1000 0 %d 100 2000 0 %d 300 0 400 400\n 254 1 vda1 900 0 1 90 1900 0 1 290 0 380 380\n   7 0 loop0 5 0 40 1 0 0 0 0 0 1 1\n---\n", int64(sh.dr), int64(sh.dw))
		if sh.seed > 0.35 {
			fmt.Fprintf(out, "%d\n%d\n", int(38000+22000*u), int(34000+15000*u))
		}
		return 0, nil
	}

	if command == HardwareProbeCommand {
		// 模拟几种常见的机器：云主机（KVM）、物理服务器、ARM 小机器。
		cpus := []struct {
			vendor, model, hyper, sys, product string
			mhz                                float64
			l3                                 string
		}{
			{"AuthenticAMD", "AMD EPYC 7B13", "KVM", "Google", "Google Compute Engine", 0, "32 MiB (1 instance)"},
			{"GenuineIntel", "Intel(R) Xeon(R) Platinum 8259CL CPU @ 2.50GHz", "KVM", "Amazon EC2", "c5.xlarge", 3500, "35.8 MiB (1 instance)"},
			{"GenuineIntel", "Intel(R) Xeon(R) Gold 6338 CPU @ 2.00GHz", "", "Dell Inc.", "PowerEdge R650", 3200, "48 MiB (1 instance)"},
			{"ARM", "Neoverse-N1", "KVM", "QEMU", "KVM Virtual Machine", 0, ""},
		}
		c := cpus[int(sh.seed*float64(len(cpus)))%len(cpus)]
		threads := 1
		if c.hyper == "" && sh.ncpu >= 4 {
			threads = 2
		}
		fmt.Fprintf(out, "Architecture:            %s\nCPU(s):                  %d\nVendor ID:               %s\nModel name:              %s\nThread(s) per core:      %d\nCore(s) per socket:      %d\nSocket(s):               1\n",
			map[bool]string{true: "aarch64", false: "x86_64"}[c.vendor == "ARM"], sh.ncpu, c.vendor, c.model, threads, sh.ncpu/threads)
		if c.mhz > 0 {
			fmt.Fprintf(out, "CPU max MHz:             %.4f\n", c.mhz)
		}
		if c.l3 != "" {
			fmt.Fprintf(out, "L3 cache:                %s\n", c.l3)
		}
		if c.hyper != "" {
			fmt.Fprintf(out, "Hypervisor vendor:       %s\nVirtualization type:     full\n", c.hyper)
		}
		fmt.Fprintf(out, "---\nmodel name\t: %s\n---\nsys_vendor=%s\nproduct_name=%s\n---\nvda %d 1 \n", c.model, c.sys, c.product, sh.diskKB*2)
		if c.hyper == "" {
			fmt.Fprintf(out, "nvme0n1 %d 0 SAMSUNG MZQL2960HCJR-00A07\nsda %d 1 ST8000NM000A-2KE101\n", int64(1920383410), int64(15628053168))
		} else {
			fmt.Fprintf(out, "vdb %d 1 \n", sh.diskKB*4)
		}
		return 0, nil
	}

	s.mu.Lock()
	lines, code := s.canned(h, sh, command)
	if command == ContainerProbeCommand {
		lines, code = nil, 1
		if h.HasTag("docker") {
			u, code0 := sh.util(time.Now()), 0
			for i, c := range []string{"stack-web-1", "stack-app-1", "stack-cache-1"} {
				if sh.stopped[c] {
					continue
				}
				cpu := u * 100 * []float64{0.18, 0.55, 0.07}[i]
				mem := []float64{24, 310, 46}[i] * (1 + 0.1*u)
				lines = append(lines, fmt.Sprintf("%s|%.2f%%|%.1fMiB / %.2fGiB|%.2f%%|%.1fMB / %.1fMB", c, cpu, mem, float64(sh.memKB)/1048576, mem*1024*100/float64(sh.memKB), 120+40*float64(i), 60+25*float64(i)))
			}
			code = code0
		}
	}
	s.mu.Unlock()
	for i, line := range lines {
		if s.Paced && i > 0 && len(lines) > 3 {
			select {
			case <-ctx.Done():
				return -1, ctx.Err()
			case <-time.After(simLineDelay(command, line)):
			}
		}
		io.WriteString(out, line+"\n")
	}
	return code, nil
}

var (
	// 路径和规则只有带特殊字符时才加引号（snippet.Quote），两种写法都认。
	simCatRe  = regexp.MustCompile(`^mkdir -p '?[^' ]+'? && cat > '?([^' ]+)'?$`)
	simFindRe = regexp.MustCompile(`^\{ find '?([^' ]+)'? -xdev -maxdepth \d+ -type f -name '?([^' ]+)'? -printf`)
)

func (s *Sim) canned(h inventory.Host, sh *simHost, command string) ([]string, int) {
	cmd := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(command), "sudo "))
	gb := func(kb int64) string { return fmt.Sprintf("%.0fG", float64(kb)/1024/1024) }
	if lines, code, ok := sh.simServicesCommand(h.HasTag("docker"), s.start, cmd); ok {
		return lines, code
	}
	if lines, code, ok := sh.diskCommand(h, cmd); ok {
		return lines, code
	}
	if h.HasTag("docker") {
		if lines, code, ok := sh.volumeCommand(cmd); ok {
			return lines, code
		}
	}
	if lines, code, ok := s.netCommand(h, sh, cmd); ok {
		return lines, code
	}
	if lines, code, ok := s.appCommand(h, sh, cmd); ok {
		return lines, code
	}
	switch {
	case strings.HasPrefix(cmd, "printf 'user '; id -un; "):
		// 系统维护检查（hostmaint.StatusCommand）：一部分模拟主机有可升级的包、要求重启，个别主机名解析不了。
		out := []string{"user root", "root", "hostname " + h.Name, "pm apt", "lists " + strconv.FormatInt(time.Now().Add(-26*time.Hour).Unix(), 10)}
		if h.HasTag("docker") {
			out = append(out, "docker")
		}
		if sh.seed > 0.15 {
			out = append(out, "resolves")
		}
		if sh.seed > 0.5 {
			out = append(out, "reboot", "reboot-pkg linux-image-amd64", "reboot-pkg dbus")
		}
		if sh.seed > 0.3 {
			out = append(out,
				"up openssl/trixie-security 3.5.4-1~deb13u2 amd64 [upgradable from: 3.5.4-1~deb13u1]",
				"up libssl3t64/trixie-security 3.5.4-1~deb13u2 amd64 [upgradable from: 3.5.4-1~deb13u1]",
				"up curl/trixie-updates 8.14.1-2+deb13u2 amd64 [upgradable from: 8.14.1-2+deb13u1]",
				"up tzdata/trixie-updates 2026c-0+deb13u1 all [upgradable from: 2026a-0+deb13u1]")
		}
		return out, 0
	case strings.HasPrefix(cmd, "if command -v docker >/dev/null 2>&1; then echo docker; fi;"):
		// Docker 检查（apps.DockerStatusCommand）：带 docker 标签的模拟主机算装好了；其余是一台能装的 Debian。
		out := []string{"root", "user root", "has apt-get", "has systemctl", "has curl", "arch amd64", "os ID=debian", "os VERSION_CODENAME=bookworm"}
		if h.HasTag("docker") {
			out = append([]string{"docker", "compose"}, out...)
		}
		return out, 0
	case strings.HasPrefix(cmd, "echo '== tools'; for c in "):
		// 主机环境检测（hostenv.ToolsCommand）：每台模拟主机装的东西不一样。
		out := []string{"== tools"}
		if sh.seed < 0.6 {
			out = append(out, "claude	/home/deploy/.local/bin/claude")
		}
		if sh.seed > 0.3 {
			out = append(out, "codex	/home/deploy/.local/bin/codex")
		}
		if h.HasTag("docker") {
			out = append(out, "docker	/usr/bin/docker")
		}
		out = append(out, "node	/usr/bin/node", "npm	/usr/bin/npm", "python3	/usr/bin/python3", "git	/usr/bin/git", "curl	/usr/bin/curl",
			"== versions",
			`/home/deploy/.hostower/npm/lib/node_modules/@anthropic-ai/claude-code/package.json:  "version": "2.1.30",`,
			`/home/deploy/.hostower/npm/lib/node_modules/@openai/codex/package.json:  "version": "0.169.0",`,
			"== claude-native", "== auth")
		if sh.seed < 0.45 {
			out = append(out, "/home/deploy/.claude/.credentials.json")
		}
		return append(out, "== end"), 0
	case strings.HasPrefix(cmd, `echo "egress4 $(curl -4 -s -m 8 `):
		// 网络检测（hostenv.NetCommand）：每台模拟主机的出口、IP 类型和能打开的网站不一样。
		locs := [][3]string{{"SG", "SIN", "Singapore"}, {"US", "LAX", "United States"}, {"JP", "NRT", "Japan"}, {"HK", "HKG", "Hong Kong"}, {"DE", "FRA", "Germany"}}
		l := locs[int(sh.seed*811)%len(locs)]
		hk := l[0] == "HK"
		kind, risk := "Hosting", int(sh.seed*100)%70
		if sh.seed < 0.25 {
			kind, risk = "Residential", 0
		}
		out := []string{
			"egress4 ip=" + h.Addr + " loc=" + l[0] + " colo=" + l[1] + " warp=off ",
			fmt.Sprintf(`ipinfo4 {"status":"ok","%s":{"asn":"AS64500","provider":"Example Cloud Ltd","country":"%s","city":"%s","proxy":"no","type":"%s","risk":%d}}`, h.Addr, l[2], l[2], kind, risk),
		}
		// 一半的模拟主机有 IPv6 出口（文档保留网段 2001:db8::/32）。
		if sh.seed > 0.5 {
			v6 := fmt.Sprintf("2001:db8:%x::1", int(sh.seed*4000))
			out = append(out, "egress6 ip="+v6+" loc="+l[0]+" colo="+l[1]+" warp=off ",
				fmt.Sprintf(`ipinfo6 {"status":"ok","%s":{"asn":"AS64500","provider":"Example Cloud Ltd","country":"%s","city":"%s","proxy":"no","type":"Hosting","risk":%d}}`, v6, l[2], l[2], risk/2))
		}
		// AI 服务看到的区：日本的那几台被 ChatGPT 当成香港（“送中”），机房地址风险分高的被要求人机验证。
		seen := l[0]
		if l[0] == "JP" {
			seen = "HK"
		}
		out = append(out, "seen chatgpt loc="+seen, "seen claude loc="+l[0])
		if kind == "Hosting" && risk > 40 {
			out = append(out, "risk chatgpt HTTP/2 403 cf-mitigated: challenge ", "risk google |429|")
		} else {
			out = append(out, "risk chatgpt HTTP/2 200 ", "risk google |200|")
		}
		for _, id := range []string{"openai", "anthropic", "gemini", "xai", "deepseek"} {
			switch {
			case hk && id == "openai":
				out = append(out, `svc openai {"error":{"code":"unsupported_country_region_territory"}}|code=403`)
			case hk && id == "anthropic":
				out = append(out, `svc anthropic {"error":{"type":"forbidden","message":"Request not allowed"}}|code=403`)
			case id == "gemini" && sh.seed > 0.85:
				out = append(out, "svc gemini |code=000")
			case id == "gemini":
				out = append(out, `svc gemini "message": "API key not valid. Please pass a valid API key."|code=400`)
			default:
				out = append(out, "svc "+id+` {"error":{"message":"missing credentials"}}|code=401`)
			}
		}
		for _, id := range []string{"google", "youtube", "disney", "primevideo", "spotify", "tiktok", "facebook", "instagram", "x", "telegram", "discord", "reddit", "chatgpt", "gemini-web", "github", "dockerhub", "npm", "wikipedia"} {
			switch {
			case hk && id == "chatgpt":
				out = append(out, "site chatgpt |403|")
			case id == "disney" && l[0] == "DE":
				out = append(out, "site disney |302|https://www.disneyplus.com/unavailable") // hygiene:allow 模拟检测结果
			case id == "tiktok" && sh.seed > 0.8:
				out = append(out, "site tiktok |000|")
			default:
				out = append(out, "site "+id+" |200|")
			}
		}
		nf := "200"
		if kind == "Hosting" && risk > 40 {
			nf = "404"
		}
		out = append(out, "site netflix x|"+nf+"|https://www.netflix.com/"+strings.ToLower(l[0])+"/title/81280792", `region youtube "countryCode":"`+l[0]+`"`, "== end") // hygiene:allow 模拟检测结果
		return out, 0
	case strings.HasPrefix(cmd, "docker logs ") && strings.Contains(cmd, "grep -a 'Username:'"):
		// 应用上手指南里“读取初始账号”（3x-ui 第一次启动时打印的那一行）。
		return []string{"2026/11/13 09:00:01 No panel user existed, so one was generated. Username: demoUser01  Password: demo-Pass-0000  (shown once; change it in Panel Settings)"}, 0
	case strings.HasPrefix(cmd, "docker logs ") && strings.Contains(cmd, "grep -a '初始化令牌：'"):
		// Lumibox 第一次启动时打印的初始化令牌（读取命令只留下令牌本身）。
		return []string{"demoSetupToken_0000000000000000"}, 0
	case strings.HasPrefix(cmd, "docker logs ") && strings.Contains(cmd, "grep -a '设置码：'"):
		// Aleph 完成首次设置之前打印的设置码（读取命令只留下设置码本身）。
		return []string{"demoCode0000"}, 0
	case strings.HasPrefix(cmd, "{ find "):
		// 文件收集（gateway 的 collectCommand）：在模拟主机的文件里按目录和文件名规则找。
		m := simFindRe.FindStringSubmatch(cmd)
		if m == nil {
			return nil, 0
		}
		dir := strings.TrimSuffix(m[1], "/") + "/"
		var out []string
		for p, data := range sh.files {
			if ok, _ := path.Match(m[2], path.Base(p)); ok && strings.HasPrefix(p, dir) {
				out = append(out, fmt.Sprintf("%d\t%s", len(data), p))
			}
		}
		sort.Strings(out)
		return out, 0
	case isSimBotCommand(cmd):
		sh.noteFallback(cmd)
		return simBotCommand(cmd)
	case strings.HasPrefix(cmd, "dmesg"):
		// 普通账号读不了内核日志：看得到页面上“权限不够”的说明和加 sudo 重试的按钮。
		return []string{"dmesg: read kernel buffer failed: Operation not permitted"}, 1
	case strings.HasPrefix(cmd, "sudo -n dmesg"):
		return []string{"[二 12月 23 08:12:04 2025] EXT4-fs (sda1): warning: mounting unchecked fs, running e2fsck is recommended"}, 0
	case sh.simAgentModels(cmd) != nil:
		return sh.simAgentModels(cmd), 0
	case sh.noteFallback(cmd):
		return []string{"hostower: 备用模型已保存"}, 0
	case simAgentRun(cmd) && (strings.Contains(cmd, `PATH="$HOME/.local/bin:$PATH" `) || strings.Contains(cmd, "docker exec ")):
		// Agent 任务（gateway 的 agentCommand）：模拟助手想一会儿再回答，每台主机的结论不太一样。
		if strings.HasPrefix(cmd, "cd ") && sh.seed > 0.9 {
			return []string{"bash: line 1: claude: command not found"}, 127
		}
		return simAgentAnswer(h.Name, cmd, sh.seed, sh.files), 0
	case cmd == "command -v curl":
		if sh.hasCurl() {
			return []string{"/usr/bin/curl"}, 0
		}
		return nil, 1
	case strings.HasPrefix(cmd, "for c in curl traceroute tracepath;"):
		var out []string
		if sh.hasCurl() {
			out = append(out, "/usr/bin/curl")
		}
		if sh.hasTrace() {
			out = append(out, "/usr/sbin/traceroute")
		}
		if len(out) == 0 {
			return nil, 1
		}
		return out, 0
	case strings.Contains(cmd, "echo 'speedtest direct port="):
		// 直连测速：模拟主机开不了真的测速服务，直接给出一份像样的结果（好像有一台设备连上来测过了）。
		var out []string
		if !sh.hasTrace() && strings.Contains(cmd, "speedtest installing traceroute") {
			sh.traceInstalled = true
			out = append(out, "speedtest installing traceroute", "Setting up traceroute (1:2.1.2-1) ...")
		}
		m := regexp.MustCompile(`echo 'speedtest direct port=(\d+) size=(\d+)'`).FindStringSubmatch(cmd)
		if m == nil {
			return nil, 1
		}
		t, ping := "203.0.113.24", 30+sh.seed*150
		var pings []string
		for i := 0; i < 20; i++ {
			pings = append(pings, fmt.Sprintf("%.2f", ping*(1+0.04*float64(i%5))))
		}
		size, _ := strconv.ParseFloat(m[2], 64)
		down, up := 40+sh.seed*400, 10+sh.seed*60 // Mbps
		out = append(out, "speedtest direct port="+m[1]+" size="+m[2], "speedtest listen port="+m[1], "speedtest client ip="+t,
			"speedtest direct pings="+strings.Join(pings, ",")+" lost=0 proto=http/1.1 conn=wifi",
			fmt.Sprintf("speedtest direct down bytes=%.0f ms=%.0f conns=4", size*1e6, size*8/down*1000),
			fmt.Sprintf("speedtest direct up bytes=%.0f ms=%.0f conns=2", size*250e3, size*2/up*1000),
			fmt.Sprintf("speedtest direct loaded down=%.2f up=%.2f", ping*1.35, ping*1.15),
			fmt.Sprintf("speedtest direct tcp segs=%.0f retrans=%.0f rtt=%.2f", size*700, size*700*sh.seed*0.02, ping*0.98))
		if !sh.hasTrace() {
			out = append(out, "speedtest route "+t+" error=no-traceroute")
		} else {
			hops := []string{"10.0.0.1", "192.0.2.1", "198.51.100.33", "59.43.182.1", "59.43.180.6", "202.97.12.9", "*", t} // 内网网关和公开的运营商骨干网段 hygiene:allow
			out = append(out, "speedtest route "+t+" traceroute to "+t+", 30 hops max, 60 byte packets")
			for n, h := range hops {
				if h == "*" {
					out = append(out, fmt.Sprintf("speedtest route %s %2d  * * * * *", t, n+1))
					continue
				}
				ms := 0.4 + ping*float64(n)/float64(len(hops)-1)
				// 每跳探五次；第四跳演示“这一跳丢了几次、后面不丢”（多半是路由器限制回应）。
				if n == 3 {
					out = append(out, fmt.Sprintf("speedtest route %s %2d  %s  %.3f ms * %.3f ms * %.3f ms", t, n+1, h, ms, ms*1.02, ms*1.05))
				} else {
					out = append(out, fmt.Sprintf("speedtest route %s %2d  %s  %.3f ms  %.3f ms  %.3f ms  %.3f ms  %.3f ms", t, n+1, h, ms, ms*1.03, ms*0.98, ms*1.01, ms*1.06))
				}
			}
		}
		out = append(out, "speedtest back 10 packets transmitted, 0 received, 100% packet loss, time 9210ms")
		return out, 0
	case strings.Contains(cmd, "echo 'speedtest client ip="):
		// “这台设备”测速的回程路由：从主机追踪到来源地址，再 ping 十次。
		var out []string
		if !sh.hasTrace() && strings.Contains(cmd, "speedtest installing traceroute") {
			sh.traceInstalled = true
			out = append(out, "speedtest installing traceroute", "Setting up traceroute (1:2.1.2-1) ...")
		}
		m := regexp.MustCompile(`echo 'speedtest client ip=([0-9a-f.:]+)'`).FindStringSubmatch(cmd)
		if m == nil {
			return nil, 1
		}
		t, ping := m[1], 30+sh.seed*150
		out = append(out, "speedtest client ip="+t)
		if !sh.hasTrace() {
			out = append(out, "speedtest route "+t+" error=no-traceroute")
		} else {
			hops := []string{"10.0.0.1", "192.0.2.1", "198.51.100.33", "59.43.182.1", "59.43.180.6", "202.97.12.9", "*", t} // 内网网关和公开的运营商骨干网段 hygiene:allow
			out = append(out, "speedtest route "+t+" traceroute to "+t+", 30 hops max, 60 byte packets")
			for n, h := range hops {
				if h == "*" {
					out = append(out, fmt.Sprintf("speedtest route %s %2d  * * * * *", t, n+1))
					continue
				}
				ms := 0.4 + ping*float64(n)/float64(len(hops)-1)
				// 每跳探五次；第四跳演示“这一跳丢了几次、后面不丢”（多半是路由器限制回应）。
				if n == 3 {
					out = append(out, fmt.Sprintf("speedtest route %s %2d  %s  %.3f ms * %.3f ms * %.3f ms", t, n+1, h, ms, ms*1.02, ms*1.05))
				} else {
					out = append(out, fmt.Sprintf("speedtest route %s %2d  %s  %.3f ms  %.3f ms  %.3f ms  %.3f ms  %.3f ms", t, n+1, h, ms, ms*1.03, ms*0.98, ms*1.01, ms*1.06))
				}
			}
		}
		if sh.seed < 0.7 {
			out = append(out, "speedtest back 10 packets transmitted, 10 received, 0% packet loss, time 1811ms",
				fmt.Sprintf("speedtest back rtt min/avg/max/mdev = %.3f/%.3f/%.3f/%.3f ms", ping*0.97, ping, ping*1.12, ping*0.03))
		} else {
			out = append(out, "speedtest back 10 packets transmitted, 0 received, 100% packet loss, time 9210ms")
		}
		return out, 0
	case (strings.HasPrefix(cmd, "if ! curl --version") || strings.HasPrefix(cmd, "if ! command -v curl") || strings.Contains(cmd, "ookla-speedtest-")) && strings.Contains(cmd, "speedtest "):
		var pre []string
		ookla := strings.Contains(cmd, "ookla-speedtest-")
		if !sh.hasCurl() && !(ookla && (sh.ooklaInstalled || sh.seed > 0.8)) {
			if !strings.HasPrefix(cmd, "if ! command -v curl") {
				return []string{"speedtest error=no-curl"}, 0
			}
			sh.curlInstalled = true
			pre = []string{"speedtest installing curl", "Reading package lists...", "Setting up curl (7.88.1-10+deb12u8) ..."}
		}
		if !sh.hasTrace() && strings.Contains(cmd, "speedtest installing traceroute") {
			sh.traceInstalled = true
			pre = append(pre, "speedtest installing traceroute", "Setting up traceroute (1:2.1.2-1) ...")
		}
		// 测速：按主机给出一组稳定但各不相同的数字。
		ping := 8 + sh.seed*180
		down := (20 + (1-sh.seed)*900) * 1e6 / 8
		out := pre
		if !ookla {
			out = append(out, "speedtest trace ip=203.0.113."+strconv.Itoa(10+int(sh.seed*200)), "speedtest trace colo=SJC",
				"speedtest trace loc=US", "speedtest trace tls=TLSv1.3")
			for i, k := range []float64{1.1, 1, 1.05, 1.02, 1.08} {
				c := 0.001 + ping/1000*k
				out = append(out, fmt.Sprintf("speedtest ping dns=0.00%d connect=%.4f tls=%.4f ttfb=%.4f", 1+i%2, c, c+ping/1000*1.02, c+ping/1000*1.4))
			}
		}
		// 路由追踪：命令里有几个目标就给几条。第二个起演示经过骨干网段的回程（这些是公开的骨干网段，用来演示线路识别）。
		demo := [][]string{
			{"59.43.182.1", "59.43.180.6"},  // CN2 GIA hygiene:allow
			{"218.105.2.1", "218.105.9.33"}, // 联通 9929 hygiene:allow
			{"223.120.6.1", "221.183.55.2"}, // 移动 CMI hygiene:allow
		}
		if m := regexp.MustCompile(`for t in((?: '[^']*')+); do`).FindStringSubmatch(cmd); m != nil {
			for j, f := range strings.Fields(m[1]) {
				t := strings.Trim(f, "'")
				if !sh.hasTrace() {
					out = append(out, "speedtest route "+t+" error=no-traceroute")
					continue
				}
				hops := []string{"10.0.0.1", "192.0.2.1", "198.51.100.33"} // 内网网关（私有地址） hygiene:allow
				if j > 0 {
					hops = append(hops, demo[(j-1)%len(demo)]...)
					hops = append(hops, "*")
				}
				// traceroute -n 打印的是地址：目标是域名时最后一跳给一个示例地址。
				last := t
				if strings.Trim(t, "0123456789.:") != "" {
					last = "203.0.113.5"
				}
				hops = append(hops, last)
				out = append(out, "speedtest route "+t+" traceroute to "+t+", 30 hops max, 60 byte packets")
				for n, h := range hops {
					if h == "*" {
						out = append(out, fmt.Sprintf("speedtest route %s %2d  *", t, n+1))
						continue
					}
					out = append(out, fmt.Sprintf("speedtest route %s %2d  %s  %.3f ms", t, n+1, h, 0.4+ping*float64(n)/float64(len(hops))))
				}
			}
		}
		up := down * (0.3 + sh.seed*0.5)
		// 一部分主机演示“没有 IPv6”：Ookla 找不到 IPv6 出口地址，Cloudflare 连不上（没有下载和上传的结果）。
		if (strings.Contains(cmd, "ip -6 route get") || strings.Contains(cmd, "curl -6 ")) && sh.seed > 0.5 {
			if ookla {
				return append(out, "speedtest error=no-ipv6"), 0
			}
			return out, 0
		}
		if ookla {
			// Ookla 的程序：第一次先“下载”，然后给一行 JSON 结果（数据量随带宽变）。
			// 一部分主机演示“系统里已经装了官方的 speedtest”。
			if sh.seed > 0.8 {
				out = append(out, "speedtest version Speedtest by Ookla 1.2.0.84 (5ed00a8b2d) Linux/x86_64-linux-musl 6.1.0 x86_64", "speedtest using=system") // 版本号，不是地址 hygiene:allow
			} else {
				if !sh.ooklaInstalled {
					sh.ooklaInstalled = true
					out = append(out, "speedtest installing ookla")
				}
				out = append(out, "speedtest using=pinned")
			}
			server, name, loc := 0, "Example Networks", "San Jose, CA"
			if m := regexp.MustCompile(`-f json -p no -s ([0-9]+) `).FindStringSubmatch(cmd); m != nil {
				server, _ = strconv.Atoi(m[1])
				name, loc = "Example Telecom", "Shanghai"
			}
			if server == 0 {
				server = 10000 + int(sh.seed*5000)
			}
			loss := 0.0
			if sh.seed > 0.6 {
				loss = 0.4
			}
			out = append(out, fmt.Sprintf(`speedtest ookla {"type":"result","timestamp":"%s","ping":{"jitter":%.3f,"latency":%.3f,"low":%.3f,"high":%.3f},`+
				`"download":{"bandwidth":%.0f,"bytes":%.0f,"elapsed":10012,"latency":{"iqm":%.3f,"low":%.3f,"high":%.3f,"jitter":2.1}},`+
				`"upload":{"bandwidth":%.0f,"bytes":%.0f,"elapsed":9010,"latency":{"iqm":%.3f,"low":%.3f,"high":%.3f,"jitter":3.4}},"packetLoss":%.1f,"isp":"Example Hosting",`+
				`"interface":{"internalIp":"192.0.2.10","name":"eth0","macAddr":"02:00:00:00:00:01","isVpn":false,"externalIp":"203.0.113.%d"},`+
				`"server":{"id":%d,"host":"speedtest.example.com","port":8080,"name":"%s","location":"%s","country":"Example","ip":"198.51.100.%d"},`+
				`"result":{"id":"00000000-0000-4000-8000-%012d","url":"https://www.speedtest.net/result/c/00000000-0000-4000-8000-%012d","persisted":true}}`,
				time.Now().UTC().Format(time.RFC3339), ping*0.04, ping, ping*0.95, ping*1.2,
				down, down*10, ping*2.5, ping, ping*4, up, up*9, ping*3, ping, ping*5, loss,
				10+int(sh.seed*200), server, name, loc, 20+int(sh.seed*100), server, server))
			return out, 0
		}
		// 多线程：四条连接各传四分之一，合起来比单条连接快一些。
		if strings.Contains(cmd, "& done; wait") {
			for i := 0; i < 4; i++ {
				d := down * 0.3 * (1 + float64(i)*0.05)
				out = append(out, fmt.Sprintf("speedtest down speed=%.0f bytes=6250000 time=%.3f ttfb=%.4f ip=203.0.113.5 http=2", d, 6250000/d, ping/1000*1.5))
			}
			for i := 0; i < 4; i++ {
				u := up * 0.3 * (1 + float64(i)*0.05)
				out = append(out, fmt.Sprintf("speedtest up speed=%.0f bytes=1562500 time=%.3f", u, 1562500/u))
			}
			return out, 0
		}
		return append(out,
			fmt.Sprintf("speedtest down speed=%.0f bytes=25000000 time=%.3f ttfb=%.4f ip=203.0.113.5 http=2", down, 25000000/down, ping/1000*1.5),
			fmt.Sprintf("speedtest up speed=%.0f bytes=6250000 time=%.3f", up, 6250000/up),
		), 0
	case strings.HasPrefix(cmd, "df"):
		used := int64(float64(sh.diskKB) * sh.diskUse)
		return []string{
			"Filesystem      Size  Used Avail Use% Mounted on",
			fmt.Sprintf("/dev/vda1       %4s  %4s  %4s  %2d%% /", gb(sh.diskKB), gb(used), gb(sh.diskKB-used), int(sh.diskUse*100)),
			"tmpfs           1.0G     0  1.0G   0% /dev/shm",
			"/dev/vda15      124M   12M  113M  10% /boot/efi",
		}, 0
	case strings.HasPrefix(cmd, "uptime"):
		u := sh.util(time.Now()) * float64(sh.ncpu)
		return []string{fmt.Sprintf(" %s up 37 days,  4:12,  1 user,  load average: %.2f, %.2f, %.2f", time.Now().Format("15:04:05"), u, u*0.9, u*0.8)}, 0
	case strings.HasPrefix(cmd, "free"):
		t := sh.memKB / 1024
		used := int64(float64(t) * sh.memUse)
		return []string{
			"               total        used        free      shared  buff/cache   available",
			fmt.Sprintf("Mem:        %8d    %8d    %8d          12    %8d    %8d", t, used, (t-used)/3, (t-used)*2/3, t-used),
			"Swap:              0           0           0",
		}, 0
	case strings.HasPrefix(cmd, "docker ") && !h.HasTag("docker"):
		return []string{"bash: docker: command not found"}, 127
	case strings.HasPrefix(cmd, "docker ps -a --format '{{.Names}}	{{.Image}}"):
		// 容器页的更新检测：容器和镜像，再加本机镜像的摘要（模拟的摘要和仓库里的不一样）。
		out := []string{"stack-web-1	nginx:1.27	", "stack-app-1	example/app:2.4.1	", "stack-cache-1	redis:7-alpine	stack"}
		var digests []string
		for _, n := range sortedKeys(sh.apps) {
			for i, img := range sh.apps[n].images {
				out = append(out, sh.apps[n].containerName(n, sh.apps[n].services[i])+"	"+img+"	"+n)
				digests = append(digests, img+"	sha256:"+strings.Repeat("0", 64))
			}
		}
		out = append(out, "---", "nginx:1.27	sha256:"+strings.Repeat("1", 64), "redis:7-alpine	sha256:"+strings.Repeat("2", 64))
		return append(out, digests...), 0
	case strings.HasPrefix(cmd, "docker ps -a --no-trunc --format"):
		var out []string
		for _, c := range [][4]string{{"3f2a9c1d7b10", "nginx:1.27", "stack-web-1", "0.0.0.0:80->80/tcp"}, {"a81c04e5f2d3", "example/app:2.4.1", "stack-app-1", "8080/tcp"}, {"c7d9e0b1a234", "redis:7-alpine", "stack-cache-1", "6379/tcp"}} {
			state, status := "running", "Up 12 days"
			if sh.stopped[c[2]] {
				state, status = "exited", "Exited (0) 2 minutes ago"
			}
			out = append(out, fmt.Sprintf(`{"ID":%q,"Image":%q,"Names":%q,"Ports":%q,"State":%q,"Status":%q,"CreatedAt":"2026-10-07 09:12:44 +0000 UTC"}`, c[0], c[1], c[2], c[3], state, status))
		}
		return append(out, sh.appContainers()...), 0
	case strings.HasPrefix(cmd, "docker images --format"):
		out := []string{
			`{"ID":"sha256:7f553e8bbc89","Repository":"nginx","Tag":"1.27","Size":"192MB","CreatedSince":"5 weeks ago"}`,
			`{"ID":"sha256:b1c2d3e4f5a6","Repository":"example/app","Tag":"2.4.1","Size":"84.3MB","CreatedSince":"2 weeks ago"}`,
			`{"ID":"sha256:9a8b7c6d5e4f","Repository":"redis","Tag":"7-alpine","Size":"41.2MB","CreatedSince":"3 months ago"}`,
		}
		for _, img := range sh.images {
			repo, tag, _ := strings.Cut(img, ":")
			if tag == "" {
				tag = "latest"
			}
			out = append(out, fmt.Sprintf(`{"ID":"sha256:0123456789ab","Repository":%q,"Tag":%q,"Size":"120MB","CreatedSince":"刚刚"}`, repo, tag))
		}
		return out, 0
	case strings.HasPrefix(cmd, "docker logs"):
		return []string{"2026/11/13 09:00:01 [notice] 1#1: start worker processes", "192.0.2.1 - - [13/Nov/2026:09:17:42 +0000] \"GET / HTTP/1.1\" 200 612", "192.0.2.1 - - [13/Nov/2026:09:17:44 +0000] \"GET /health HTTP/1.1\" 200 2"}, 0
	case strings.HasPrefix(cmd, "docker stop "), strings.HasPrefix(cmd, "docker start "), strings.HasPrefix(cmd, "docker restart "), strings.HasPrefix(cmd, "docker rm -f "):
		f := strings.Fields(cmd)
		name := f[len(f)-1]
		if sh.stopped == nil {
			sh.stopped = map[string]bool{}
		}
		sh.stopped[name] = f[1] == "stop"
		return []string{name}, 0
	case strings.HasPrefix(cmd, "docker pull "):
		img := strings.Trim(strings.Fields(cmd)[2], "'")
		sh.images = append(sh.images, img)
		return []string{"latest: Pulling from " + img, "a2abf6c4d29d: Pull complete", "f3409a9a9e73: Pull complete", "Digest: sha256:0f2d3c4b5a69788796a5b4c3d2e1f00112233445566778899aabbccddeeff001", "Status: Downloaded newer image for " + img}, 0
	case strings.HasPrefix(cmd, "docker login"):
		return []string{"Login Succeeded"}, 0
	case strings.HasPrefix(cmd, "docker rmi "):
		return []string{"Untagged: " + strings.Fields(cmd)[2]}, 0
	case strings.HasPrefix(cmd, "docker ps") || strings.HasPrefix(cmd, "docker compose ps"):
		if !h.HasTag("docker") {
			return []string{"bash: docker: command not found"}, 127
		}
		return []string{
			"CONTAINER ID   IMAGE               STATUS        PORTS                NAMES",
			"3f2a9c1d7b10   nginx:1.27          Up 12 days    0.0.0.0:80->80/tcp   stack-web-1",
			"a81c04e5f2d3   example/app:2.4.1   Up 12 days    8080/tcp             stack-app-1",
			"c7d9e0b1a234   redis:7-alpine      Up 37 days    6379/tcp             stack-cache-1",
		}, 0
	case strings.HasPrefix(cmd, "docker compose pull"), strings.HasPrefix(cmd, "docker compose up"):
		return []string{
			"[+] Pulling 3/3",
			" ✔ web Pulled                                              1.2s",
			" ✔ app Pulled                                              3.8s",
			" ✔ cache Pulled                                            0.9s",
			"[+] Running 3/3",
			" ✔ Container stack-cache-1  Running                        0.0s",
			" ✔ Container stack-app-1    Started                        1.4s",
			" ✔ Container stack-web-1    Started                        0.6s",
		}, 0
	case strings.HasPrefix(cmd, "uname"):
		return []string{fmt.Sprintf("Linux %s %s #1 SMP x86_64 GNU/Linux", h.Name, sh.kernel)}, 0
	case cmd == "hostname":
		return []string{h.Name}, 0
	case cmd == "whoami":
		return []string{"ops"}, 0
	case strings.HasPrefix(cmd, "systemctl status"):
		unit := strings.TrimSpace(strings.TrimPrefix(cmd, "systemctl status"))
		return []string{
			"● " + unit + ".service - " + unit,
			"     Loaded: loaded (/lib/systemd/system/" + unit + ".service; enabled)",
			"     Active: active (running) since Mon 2026-10-07 09:12:44 UTC; 1 month 6 days ago",
			"   Main PID: 812 (" + unit + ")",
			"      Tasks: 5 (limit: 4657)",
			"     Memory: 18.4M",
		}, 0
	case strings.HasPrefix(cmd, "systemctl restart"), strings.HasPrefix(cmd, "systemctl reload"):
		return nil, 0
	case strings.HasPrefix(cmd, "apt"):
		return []string{
			"Hit:1 http://mirror.example.com/debian bookworm InRelease",
			"Get:2 http://mirror.example.com/debian bookworm-updates InRelease [55.4 kB]",
			"Get:3 http://mirror.example.com/debian-security bookworm-security InRelease [48.0 kB]",
			"Fetched 103 kB in 1s (148 kB/s)",
			"Reading package lists... Done",
			"Building dependency tree... Done",
			"3 packages can be upgraded. Run 'apt list --upgradable' to see them.",
		}, 0
	case strings.HasPrefix(cmd, "cat "):
		p := strings.TrimSpace(strings.TrimPrefix(cmd, "cat "))
		if data, ok := sh.files[p]; ok {
			return strings.Split(strings.TrimRight(string(data), "\n"), "\n"), 0
		}
		return []string{"cat: " + p + ": No such file or directory"}, 1
	case strings.HasPrefix(cmd, "echo "):
		return []string{strings.Trim(strings.TrimPrefix(cmd, "echo "), `"'`)}, 0
	case cmd == "false" || strings.HasPrefix(cmd, "exit 1"):
		return []string{"command failed"}, 1
	}
	return []string{"[sim] 已在模拟主机 " + h.Name + " 上执行：" + command}, 0
}

// ExecStdin 读完标准输入再执行；docker load 会报告收到了多少字节。
func (s *Sim) ExecStdin(ctx context.Context, h inventory.Host, command string, stdin io.Reader, out io.Writer) (int, error) {
	if err := s.offline(h); err != nil {
		return -1, err
	}
	// 文件分发（mkdir -p 目录 && cat > '目标'）：把内容记下来，之后在这台模拟主机上读得到、找得到。
	if m := simCatRe.FindStringSubmatch(command); m != nil {
		data, _ := io.ReadAll(io.LimitReader(stdin, 8<<20))
		s.mu.Lock()
		s.host(h).files[path.Clean(m[1])] = data
		s.mu.Unlock()
		fmt.Fprintf(out, "[sim] 已写入 %s（%d 字节）\n", m[1], len(data))
		return 0, nil
	}
	n, _ := io.Copy(io.Discard, stdin)
	if strings.HasPrefix(command, "docker load") {
		if !h.HasTag("docker") {
			io.WriteString(out, "bash: docker: command not found\n")
			return 127, nil
		}
		s.mu.Lock()
		sh := s.host(h)
		sh.images = append(sh.images, "uploaded/image:latest")
		s.mu.Unlock()
		fmt.Fprintf(out, "Loaded image: uploaded/image:latest（收到 %d 字节）\n", n)
		return 0, nil
	}
	return s.Exec(ctx, h, command, out)
}

func (s *Sim) ReadFile(ctx context.Context, h inventory.Host, p string, limit int64) ([]byte, error) {
	if err := s.offline(h); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	data, ok := s.host(h).files[path.Clean(p)]
	if !ok {
		return nil, ErrNotExist
	}
	if limit > 0 && int64(len(data)) > limit {
		data = data[:limit]
	}
	return append([]byte(nil), data...), nil
}

func (s *Sim) WriteFile(ctx context.Context, h inventory.Host, p string, data []byte) error {
	if err := s.offline(h); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.host(h).files[path.Clean(p)] = append([]byte(nil), data...)
	return nil
}

func (s *Sim) ListDir(ctx context.Context, h inventory.Host, dir string) ([]FileInfo, error) {
	if err := s.offline(h); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	dir = path.Clean(dir)
	prefix := dir
	if prefix != "/" {
		prefix += "/"
	}
	seen := map[string]FileInfo{}
	mod := time.Now().Add(-72 * time.Hour).Truncate(time.Minute)
	for p, data := range s.host(h).files {
		if !strings.HasPrefix(p, prefix) {
			continue
		}
		rest := strings.TrimPrefix(p, prefix)
		name, _, nested := strings.Cut(rest, "/")
		if nested {
			seen[name] = FileInfo{Name: name, Dir: true, Mode: "drwxr-xr-x", Size: 4096, ModTime: mod}
		} else {
			seen[name] = FileInfo{Name: name, Mode: "-rw-r--r--", Size: int64(len(data)), ModTime: mod}
		}
	}
	if len(seen) == 0 && dir != "/" {
		return nil, ErrNotExist
	}
	out := make([]FileInfo, 0, len(seen))
	for _, fi := range seen {
		out = append(out, fi)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// simAgentDelay 是模拟的 AI 编程助手每输出一行前“想”多久。
const simAgentDelay = 1100 * time.Millisecond

// simAgentRun 报告一条命令是不是在非交互地运行某个 AI 编程助手（gateway 的 agentSpecs 渲染的那几种写法）。
func simAgentRun(cmd string) bool {
	for _, m := range []string{" claude -p ", " codex exec ", " agy -p ", " openclaw agent exec ", " hermes chat "} {
		if strings.Contains(cmd, m) {
			return true
		}
	}
	return simBotChatRe.MatchString(cmd)
}

// simAgentAnswer 是模拟助手的一次回答：输出的样子和真的一样，带着思考和用工具的过程。
// 用英文问就用英文答；带着前文接着聊时答得短一些。
func simAgentAnswer(host, cmd string, seed float64, files map[string][]byte) []string {
	ask := cmd
	for _, mark := range []string{"我现在说：\n", "任务：\n"} {
		if i := strings.LastIndex(ask, mark); i >= 0 {
			ask = ask[i+len(mark):]
			break
		}
	}
	zh := strings.IndexFunc(ask, func(r rune) bool { return unicode.Is(unicode.Han, r) }) >= 0
	n := int(seed*977) % 3
	out := simAskFiles(ask, files)
	switch {
	case out != nil:
	case simTeammate(cmd, ask) != nil:
		out = []string{simTeamAnswer(simTeammate(cmd, ask)[0], zh)}
	case simBotChatRe.MatchString(cmd):
		_, _, a := simBotAnswer(zh)
		out = []string{a}
	case strings.Contains(cmd, "任务原文：") && zh:
		out = []string{
			"**一致的地方**：nginx 配置语法都正确，最近的系统日志里没有新的错误。",
			"",
			"**不一致的地方**：有的主机负载偏高，有的 `/var` 快满了。",
			"",
			"建议先清理磁盘用到 85% 以上的主机，确认没问题再处理其他的。",
		}
	case strings.Contains(cmd, "任务原文："):
		out = []string{
			"**In common**: the nginx configuration is valid everywhere and recent logs show no new errors.",
			"",
			"**Different**: some hosts are under higher load, and on some `/var` is nearly full.",
			"",
			"Clean up the hosts above 85% disk use first, then look at the rest.",
		}
	case strings.Contains(cmd, "之前的对话，请接着往下聊") && zh:
		out = []string{
			"可以。`/var/log` 里 30 天以前的日志一共 3.2 GB，删掉以后 `/var` 会降到 61%：",
			"",
			"```sh",
			"find /var/log -name '*.gz' -mtime +30 -delete",
			"```",
			"",
			"我只有只读权限，没有执行。要我来做的话，把权限改成“可改文件”再说一声。",
		}
	case strings.Contains(cmd, "之前的对话，请接着往下聊"):
		out = []string{
			"Yes. Logs older than 30 days in `/var/log` add up to 3.2 GB; removing them brings `/var` down to 61%:",
			"",
			"```sh",
			"find /var/log -name '*.gz' -mtime +30 -delete",
			"```",
			"",
			"I only have read access, so I didn't run it. If you want me to, switch the access to “Can edit files” and let me know.",
		}
	case zh:
		out = []string{
			"**" + host + " 整体正常**，" + []string{"没有要处理的。", "负载偏高，要留意。", "`/var` 快满了，要清理。"}[n],
			"",
			"- 负载：" + []string{"0.32，很空闲", "3.10，主要是 node 进程", "0.58，正常"}[n],
			"- 磁盘：" + []string{"`/` 用了 41%", "`/` 用了 52%", "`/var` 用了 87%，大头是旧日志"}[n],
			"- nginx：配置语法正确，2 个站点",
			"- 最近 200 行系统日志：没有新的错误",
		}
	default:
		out = []string{
			"**" + host + " looks healthy**" + []string{", nothing to fix.", ", but the load is on the high side.", ", but `/var` is nearly full."}[n],
			"",
			"- Load: " + []string{"0.32, mostly idle", "3.10, mainly node processes", "0.58, normal"}[n],
			"- Disk: " + []string{"`/` at 41%", "`/` at 52%", "`/var` at 87%, mostly old logs"}[n],
			"- nginx: configuration is valid, 2 sites",
			"- Last 200 lines of the system log: no new errors",
		}
	}
	return simAgentEvents(cmd, zh, strings.Join(out, "\n"))
}

// simAgentEvents 把一次回答写成各种助手自己的输出格式（gateway 的 agentsteps.go 照这些格式读）：
// 先想一想，用两三次工具，再给出回答。一行一个事件；OpenClaw 只在最后给一整份。
func simAgentEvents(cmd string, zh bool, answer string) []string {
	say := func(cn, en string) string {
		if zh {
			return cn
		}
		return en
	}
	think1 := say("用户要的是这台主机的整体情况。先看负载和磁盘，再确认 nginx 的配置有没有问题。\n\n只读就够了，不需要改任何文件。",
		"The user wants an overall picture of this host. I'll check load and disk first, then make sure the nginx configuration is valid.\n\nRead-only access is enough; nothing needs to change.")
	think2 := say("负载不高，磁盘也有数了。再确认一下 nginx 配置和最近的日志，然后就可以下结论。",
		"Load is fine and I have the disk numbers. One more look at the nginx configuration and recent logs, then I can wrap up.")
	note := say("先看负载和磁盘。", "Checking load and disk first.")
	const run, runOut = "uptime && df -h / /var", " 09:30:12 up 42 days,  3:17,  1 user,  load average: 0.32, 0.41, 0.38\nFilesystem      Size  Used Avail Use% Mounted on\n/dev/vda1        40G   16G   22G  41% /\n/dev/vdb1        20G   12G  7.2G  61% /var"
	const conf, confOut = "/etc/nginx/nginx.conf", "user www-data;\nworker_processes auto;\n\nevents { worker_connections 1024; }\n\nhttp {\n  include /etc/nginx/sites-enabled/*;\n}"
	const find, findOut = "error|crit", "/var/log/nginx/error.log: 0\n/var/log/syslog: 0"
	j := func(v map[string]any) string {
		b, _ := json.Marshal(v)
		return string(b)
	}
	type m = map[string]any
	switch {
	case strings.Contains(cmd, " codex exec "):
		item := func(kind string, it m) string { return j(m{"type": "item." + kind, "item": it}) }
		sh := func(id, c, out string) []string {
			c = `/bin/bash -lc "` + c + `"`
			return []string{item("started", m{"id": id, "type": "command_execution", "command": c, "aggregated_output": "", "exit_code": nil, "status": "in_progress"}),
				item("completed", m{"id": id, "type": "command_execution", "command": c, "aggregated_output": out + "\n", "exit_code": 0, "status": "completed"})}
		}
		ev := []string{j(m{"type": "thread.started", "thread_id": "sim"}), item("completed", m{"id": "0", "type": "reasoning", "text": think1}), item("completed", m{"id": "1", "type": "agent_message", "text": note})}
		ev = append(append(ev, sh("2", run, runOut)...), sh("3", "sed -n 1,40p "+conf, confOut)...)
		ev = append(append(ev, item("completed", m{"id": "4", "type": "reasoning", "text": think2})), sh("5", "grep -rcE '"+find+"' /var/log/nginx /var/log/syslog", findOut)...)
		return append(ev, item("completed", m{"id": "6", "type": "agent_message", "text": answer}), j(m{"type": "turn.completed"}))
	case strings.Contains(cmd, " hermes chat ") || simBotChatRe.MatchString(cmd):
		use := func(id, name string, in m, out string, ms int) []string {
			return []string{j(m{"type": "tool_use", "name": name, "tool_call_id": id, "input": in}),
				j(m{"type": "tool_result", "name": name, "tool_call_id": id, "output": j(m{"output": out}), "duration_ms": ms, "is_error": false})}
		}
		said := cmd[max(0, strings.LastIndex(cmd, "我现在说：\n")):]
		if mate := simTeammate(cmd, said); mate != nil {
			ev := append([]string{j(m{"type": "system", "subtype": "init"}), j(m{"type": "text", "text": say("这个她更拿手，我去问一声。", "That's their area. Let me ask.")})},
				use("a", "terminal", m{"command": simTeamCommand(mate[1], zh), "timeout": 600}, simTeamReply(zh), 6400)...)
			return append(ev, j(m{"type": "result", "exit_code": 0, "text": answer}), "session_id: 20260110_093000_1a2b3c",
				j(m{"type": "reasoning", "ids": []string{"a"}, "text": say("这件事队友更清楚，把背景带上，让对方给一份能直接用的。", "A teammate knows this better. I'll pass on the context and ask for something ready to use.")}))
		}
		if simBotChatRe.MatchString(cmd) {
			note, think, _ := simBotAnswer(zh)
			ev := append([]string{j(m{"type": "system", "subtype": "init"}), j(m{"type": "text", "text": note})},
				use("a", "web_search", m{"query": say("本周 热门话题 生活", "trending lifestyle topics this week")}, say("早餐、收纳、周末短途", "breakfast, storage, weekend trips"), 1860)...)
			ev = append(ev, j(m{"type": "result", "exit_code": 0, "text": answer}), "session_id: 20260110_093000_1a2b3c", j(m{"type": "reasoning", "ids": []string{"a"}, "text": think}))
			return append(ev, simSwitch(said)...)
		}
		ev := []string{j(m{"type": "system", "subtype": "init"}), j(m{"type": "text", "text": note})}
		ev = append(append(ev, use("a", "terminal", m{"command": run}, runOut, 320)...), use("b", "read_file", m{"path": conf}, confOut, 90)...)
		ev = append(ev, use("c", "search_files", m{"pattern": find, "path": "/var/log"}, findOut, 1240)...)
		ev = append(ev, j(m{"type": "result", "exit_code": 0, "text": answer}), "session_id: 20260110_093000_1a2b3c",
			j(m{"type": "reasoning", "ids": []string{"a"}, "text": think1}), j(m{"type": "reasoning", "ids": []string{"c"}, "text": think2}))
		return append(ev, simSwitch(said)...)
	case strings.Contains(cmd, " agy -p "):
		step := func(i int, st m) string {
			st["step_index"] = i
			return j(m{"event": "step_update", "step_update": st})
		}
		use := func(i int, name string, in m, out string, sec float64) []string {
			return []string{step(i, m{"state": "ACTIVE", "step_type": "tool", "tool_name": name, "tool_info": m{"name": name, "parameters": in}}),
				step(i, m{"state": "DONE", "step_type": "tool", "tool_name": name, "duration_seconds": sec, "tool_info": m{"name": name, "parameters": in, "output": out}})}
		}
		ev := []string{step(1, m{"state": "DONE", "step_type": "agent_response", "text_delta": note})}
		ev = append(append(ev, use(2, "run_command", m{"CommandLine": run}, runOut, 0.4)...), use(3, "read_file", m{"Path": conf}, confOut, 0.1)...)
		ev = append(ev, use(4, "grep_search", m{"Query": find, "SearchPath": "/var/log"}, findOut, 1.2)...)
		return append(ev, j(m{"event": "result", "result": m{"status": "SUCCESS", "response": answer}}))
	case strings.Contains(cmd, " openclaw agent exec "):
		b, _ := json.MarshalIndent(m{"ok": true, "status": "ok", "final": answer, "toolSummary": m{"calls": 3, "tools": []string{"read", "web_search"}, "totalToolTimeMs": 1620}}, "", "  ")
		return []string{"[agent] run started", "[agent] tools: read, web_search", "[agent] run finished", string(b)}
	}
	block := func(who string, c m) string { return j(m{"type": who, "message": m{"role": who, "content": []m{c}}}) }
	use := func(id, name string, in m, out string) []string {
		return []string{block("assistant", m{"type": "tool_use", "id": id, "name": name, "input": in}), block("user", m{"type": "tool_result", "tool_use_id": id, "content": out})}
	}
	ev := []string{j(m{"type": "system", "subtype": "init"}), block("assistant", m{"type": "thinking", "thinking": think1}), block("assistant", m{"type": "text", "text": note})}
	ev = append(append(ev, use("a", "Bash", m{"command": run, "description": "Check load and disk"}, runOut)...), use("b", "Read", m{"file_path": conf}, confOut)...)
	ev = append(append(ev, block("assistant", m{"type": "thinking", "thinking": think2})), use("c", "Grep", m{"pattern": find, "path": "/var/log", "output_mode": "count"}, findOut)...)
	return append(ev, block("assistant", m{"type": "text", "text": answer}), j(m{"type": "result", "subtype": "success", "result": answer}))
}

// simLineDelay 是模拟输出两行之间的停顿。AI 编程助手“想”得慢一些（每行一秒多），页面上才看得到它在思考。
func simLineDelay(command, line string) time.Duration {
	if simAgentRun(command) {
		return simAgentDelay
	}
	if isSimBotCommand(command) {
		return simBotDelay
	}
	return time.Duration(40+len(line)%120) * time.Millisecond
}
