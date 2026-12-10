package netcfg

// PingFile 是“不回应 ping”写的内核参数文件：重启后仍然生效。
const PingFile = "/etc/sysctl.d/90-hostower-ping.conf"

// pingDetect 是检测脚本里的一节：两个内核参数的当前值，以及参数文件在不在。
const pingDetect = `echo '== ping'; sysctl -n net.ipv4.icmp_echo_ignore_all 2>/dev/null; ls ` + PingFile + ` 2>/dev/null; `

// Ping 是主机对 ping 的态度。
type Ping struct {
	// Ignored 表示内核现在不回应 ping（net.ipv4.icmp_echo_ignore_all = 1）。
	Ignored bool `json:"ignored"`
	// Managed 表示这是 Hostower 设的（参数文件在）。别人设的不回应，这里只显示、不去改。
	Managed bool `json:"managed"`
}

func parsePing(lines []string) Ping {
	var p Ping
	for _, l := range lines {
		switch l {
		case "1":
			p.Ignored = true
		case PingFile:
			p.Managed = true
		}
	}
	return p
}

// PingCommand 渲染“不回应 ping”的开和关。只改内核参数（IPv4 和 IPv6 的 echo 请求一律不回），不动防火墙规则；
// 从这台主机往外 ping 不受影响。
func PingCommand(st Status, hide bool) (string, error) {
	if !st.CanRoot() {
		return "", st.rootErr("改不了内核参数")
	}
	// 没有 IPv6 或内核太旧时第二个参数不存在：不算失败。
	v6 := func(v string) string {
		return "{ " + asRoot("sysctl -q -w net.ipv6.icmp.echo_ignore_all="+v) + "; } 2>/dev/null || true; "
	}
	if hide {
		return step(`sh -c "printf '%s\n' 'net.ipv4.icmp_echo_ignore_all = 1' 'net.ipv6.icmp.echo_ignore_all = 1' > `+PingFile+`"`, "写入内核参数文件失败") +
			step("sysctl -q -w net.ipv4.icmp_echo_ignore_all=1", "修改内核参数失败") + v6("1") +
			"echo 'hostower: 这台主机不再回应 ping'", nil
	}
	if st.Ping.Ignored && !st.Ping.Managed {
		return "", errStr("这台主机的不回应 ping 不是 Hostower 设的：请在主机上找到设置它的地方（/etc/sysctl.conf 或 /etc/sysctl.d）改回去")
	}
	return step("rm -f "+PingFile, "删除内核参数文件失败") +
		step("sysctl -q -w net.ipv4.icmp_echo_ignore_all=0", "修改内核参数失败") + v6("0") +
		"echo 'hostower: 这台主机恢复回应 ping'", nil
}

type errStr string

func (e errStr) Error() string { return string(e) }
