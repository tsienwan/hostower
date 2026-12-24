package gateway

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/metrics"
)

// Prometheus 指标端点：GET /metrics，给 Prometheus / Grafana 这类监控系统抓取。
//
// 它是网关的一个只读入口：用所有者在网页上签发的指标令牌认证（apiMetrics），只认 Authorization 头、不认 Cookie。
// 这个令牌只能读 /metrics，别的接口都用不了；它不构造 kernel.Actor，也不触达主机——输出的全是采样器内存里已有的数字。
// 同一时间只有一个令牌：重新签发就替换掉旧的，停用就删掉。默认没有令牌，端点一律回 401。
// 只存令牌的 SHA-256 摘要；签发和停用都写审计，抓取本身不逐次写（和采样一样，否则每 15 秒一条）。

const (
	promTokenKey    = "metrics.token"
	promTokenPrefix = "htm_"
	promPerMinute   = 30
)

// promToken 是存下来的指标令牌（只有摘要）。
type promToken struct {
	Hash      string `json:"hash"`
	CreatedAt string `json:"createdAt"`
	CreatedBy string `json:"createdBy"`
}

func (s *Server) promLoad() *promToken {
	if s.DB == nil {
		return nil
	}
	var v string
	if s.DB.QueryRow("SELECT value FROM settings WHERE key = ?", promTokenKey).Scan(&v) != nil {
		return nil
	}
	var t promToken
	if json.Unmarshal([]byte(v), &t) != nil || len(t.Hash) != sha256.Size*2 {
		return nil
	}
	return &t
}

// promIssue 生成一个新的指标令牌并存下它的摘要，替换掉原来的。返回令牌本体（只此一次）。
func (s *Server) promIssue(by string) (string, *promToken, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, err
	}
	token := promTokenPrefix + base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(token))
	t := &promToken{Hash: hex.EncodeToString(sum[:]), CreatedAt: time.Now().UTC().Format(time.RFC3339), CreatedBy: by}
	body, _ := json.Marshal(t)
	return token, t, s.saveSetting(promTokenKey, string(body))
}

func (s *Server) promRevoke() error {
	if s.DB == nil {
		return nil
	}
	_, err := s.DB.Exec("DELETE FROM settings WHERE key = ?", promTokenKey)
	return err
}

// promAuthorized 核对请求头里的令牌。没有签发过令牌时一律不通过。
func (s *Server) promAuthorized(r *http.Request) bool {
	t := s.promLoad()
	tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if t == nil || !ok {
		return false
	}
	sum := sha256.Sum256([]byte(strings.TrimSpace(tok)))
	return subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(t.Hash)) == 1
}

func (s *Server) promTokenView() map[string]any {
	out := map[string]any{"enabled": false, "endpoint": s.PublicURL + "/metrics"}
	if t := s.promLoad(); t != nil {
		out["enabled"], out["createdAt"], out["createdBy"] = true, t.CreatedAt, t.CreatedBy
	}
	return out
}

func (s *Server) promTokenGet(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	writeJSON(w, 200, s.promTokenView())
}

// promTokenCreate 签发（或重新签发）指标令牌。要先验证身份；令牌本体只在这一次响应里出现。
func (s *Server) promTokenCreate(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) || !s.requireVerified(w, r) {
		return
	}
	old := s.promLoad()
	token, _, err := s.promIssue(sessionOf(r).User.Name)
	if err != nil {
		writeErr(w, 500, "签发失败")
		return
	}
	if err := s.auditErr(r, audit.Entry{Type: "metrics.token.created", Message: "签发指标令牌", Detail: map[string]any{"replaced": old != nil}}); err != nil {
		// 写不进审计就不留这个令牌（原来的也一并作废：它已经被替换掉了）。
		s.promRevoke()
		writeErr(w, 500, "写审计失败，没有签发")
		return
	}
	out := s.promTokenView()
	out["token"] = token
	writeSecret(w, 200, out)
}

func (s *Server) promTokenDelete(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	if s.promLoad() == nil {
		writeJSON(w, 200, s.promTokenView())
		return
	}
	if err := s.promRevoke(); err != nil {
		writeErr(w, 500, "停用失败")
		return
	}
	s.audit(r, audit.Entry{Type: "metrics.token.revoked", Message: "停用指标令牌"})
	writeJSON(w, 200, s.promTokenView())
}

// promServe 输出 Prometheus 的文本格式（0.0.4）。
func (s *Server) promServe(w http.ResponseWriter, r *http.Request) {
	var all map[string]metrics.Status
	if s.Sampler != nil {
		all = s.Sampler.All(false)
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.Write([]byte(promText(s.Version, all)))
}

// promLabel 转义标签值。主机名、别名、挂载点、容器名都是不可信内容：只按格式转义，不解释。
var promLabel = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)

type promFamily struct {
	name, help string
	lines      []string
}

type promOut struct {
	order []string
	fam   map[string]*promFamily
}

func (o *promOut) add(name, help string, v float64, labels ...string) {
	f := o.fam[name]
	if f == nil {
		f = &promFamily{name: name, help: help}
		o.fam[name] = f
		o.order = append(o.order, name)
	}
	var b strings.Builder
	b.WriteString(name)
	if len(labels) > 0 {
		b.WriteByte('{')
		for i := 0; i+1 < len(labels); i += 2 {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(labels[i] + `="` + promLabel.Replace(labels[i+1]) + `"`)
		}
		b.WriteByte('}')
	}
	fmt.Fprintf(&b, " %g", v)
	f.lines = append(f.lines, b.String())
}

func promText(version string, all map[string]metrics.Status) string {
	o := &promOut{fam: map[string]*promFamily{}}
	o.add("hostower_build_info", "Hostower version.", 1, "version", version)
	names := make([]string, 0, len(all))
	for n := range all {
		names = append(names, n)
	}
	sort.Strings(names)
	o.add("hostower_hosts", "Number of hosts in the inventory.", float64(len(names)))
	for _, n := range names {
		st := all[n]
		up := 0.0
		if st.Online {
			up = 1
		}
		o.add("hostower_host_up", "1 if the host is reachable, 0 otherwise.", up, "host", n)
		if st.Alias != "" {
			o.add("hostower_host_alias", "Display name the owner gave the host; the value is always 1.", 1, "host", n, "alias", st.Alias)
		}
		if q := st.Quota; q != nil && q.Limit > 0 {
			o.add("hostower_host_traffic_used_bytes", "Traffic used in the current billing period.", q.Used, "host", n)
			o.add("hostower_host_traffic_limit_bytes", "Traffic quota of the current billing period.", q.Limit, "host", n)
		}
		if st.Known && (st.OS != "" || st.Kernel != "") {
			// 系统版本来自主机上的 /etc/os-release 和 uname，是不可信内容：只按格式转义成标签值。
			arch := ""
			if st.Hardware != nil {
				arch = st.Hardware.Arch
			}
			o.add("hostower_host_info", "Operating system of the host; the value is always 1.", 1, "host", n, "os", st.OS, "kernel", st.Kernel, "arch", arch)
		}
		l := st.Latest
		if !st.Online || l == nil {
			continue
		}
		o.add("hostower_host_cpu_percent", "CPU utilisation averaged over all cores.", l.CPU, "host", n)
		o.add("hostower_host_memory_percent", "Memory in use, excluding buffers and cache.", l.Mem, "host", n)
		o.add("hostower_host_memory_cache_percent", "Memory used by buffers and cache.", l.Cache, "host", n)
		o.add("hostower_host_swap_percent", "Swap in use.", l.Swap, "host", n)
		o.add("hostower_host_load1", "1-minute load average.", l.Load, "host", n)
		o.add("hostower_host_load5", "5-minute load average.", l.Load5, "host", n)
		o.add("hostower_host_load15", "15-minute load average.", l.Load15, "host", n)
		o.add("hostower_host_network_receive_bytes_per_second", "Inbound network rate.", l.Rx, "host", n)
		o.add("hostower_host_network_transmit_bytes_per_second", "Outbound network rate.", l.Tx, "host", n)
		o.add("hostower_host_disk_read_bytes_per_second", "Disk read rate, all disks.", l.DR, "host", n)
		o.add("hostower_host_disk_write_bytes_per_second", "Disk write rate, all disks.", l.DW, "host", n)
		if l.Temp > 0 {
			o.add("hostower_host_temperature_celsius", "Highest sensor temperature.", l.Temp, "host", n)
		}
		o.add("hostower_host_uptime_seconds", "Time since boot.", st.UptimeSec, "host", n)
		o.add("hostower_host_processes", "Number of processes.", float64(st.Procs), "host", n)
		o.add("hostower_host_cpu_count", "Number of logical CPUs.", float64(st.NCPU), "host", n)
		o.add("hostower_host_memory_total_bytes", "Total memory.", float64(st.MemKB)*1024, "host", n)
		for _, d := range st.Disks {
			o.add("hostower_host_filesystem_used_percent", "Filesystem space in use.", d.Used, "host", n, "mount", d.Mount, "device", d.Device)
			o.add("hostower_host_filesystem_size_bytes", "Filesystem size.", float64(d.TotalKB)*1024, "host", n, "mount", d.Mount, "device", d.Device)
		}
		for _, c := range st.Containers {
			o.add("hostower_container_cpu_percent", "Container CPU usage (100 = one core).", c.CPU, "host", n, "container", c.Name)
			o.add("hostower_container_memory_bytes", "Container memory in use.", c.MemBytes, "host", n, "container", c.Name)
		}
	}
	var b strings.Builder
	for _, name := range o.order {
		f := o.fam[name]
		b.WriteString("# HELP " + f.name + " " + f.help + "\n# TYPE " + f.name + " gauge\n")
		for _, l := range f.lines {
			b.WriteString(l + "\n")
		}
	}
	return b.String()
}
