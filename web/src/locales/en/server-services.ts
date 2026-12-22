// 主机页的“服务”（服务端文字）
const dict: Record<string, string> = {
  "面板自己的服务：停掉或重启后面板会打不开": "The panel's own service: stopping or restarting it makes the panel unreachable",
  "停掉容器引擎：这台主机上的容器都会停": "Stops the container engine: every container on this host stops",
  "主机上没有这个服务": "This service does not exist on the host",
  "服务名不合法": "Invalid service name",
  "这个服务被屏蔽了（systemctl mask），要先在主机上解除屏蔽才能启动": "This service is masked (systemctl mask); unmask it on the host before starting it",
  "这个服务没有开机启动这一项：它由别的服务、定时器或套接字带起": "This service has no start-at-boot setting: another service, timer or socket starts it",
  "启动服务 {a}": "Start service {a}",
  "停止服务 {a}": "Stop service {a}",
  "重启服务 {a}": "Restart service {a}",
  "让服务 {a} 开机启动": "Start service {a} at boot",
  "让服务 {a} 不再开机启动": "No longer start service {a} at boot",
};

export default dict;
