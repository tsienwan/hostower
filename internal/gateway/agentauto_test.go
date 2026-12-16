package gateway

import (
	"reflect"
	"testing"

	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/metrics"
)

// 只给在线、装着别的版本采集程序的真主机发起更新；模拟主机、内置脚本、已是新版、离线的都不动。
func TestOutdatedAgents(t *testing.T) {
	hosts := []inventory.Host{
		{Name: "web-2", Executor: "ssh"}, {Name: "web-1", Executor: "ssh"}, {Name: "db-1", Executor: "ssh"},
		{Name: "api-1", Executor: "ssh"}, {Name: "edge-1", Executor: "ssh"}, {Name: "sim-1", Executor: "sim"}, {Name: "gone", Executor: "ssh"},
	}
	all := map[string]metrics.Status{
		"web-1":  {Online: true, Agent: "v0.19.1"},
		"web-2":  {Online: true, Agent: "v0.18.0"},
		"db-1":   {Online: true, Agent: "v0.20.0"}, // 已经是新版
		"api-1":  {Online: true},                   // 内置脚本，没装
		"edge-1": {Online: false, Agent: "v0.19.1"},
		"sim-1":  {Online: true, Agent: "v0.19.1"},
	}
	if got := outdatedAgents(hosts, all, "v0.20.0"); !reflect.DeepEqual(got, []string{"web-1", "web-2"}) {
		t.Errorf("得到 %v", got)
	}
	if got := outdatedAgents(hosts, all, "dev"); got != nil {
		t.Errorf("开发构建不该发起：%v", got)
	}
}
