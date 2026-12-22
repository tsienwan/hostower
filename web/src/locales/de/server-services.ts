// 主机页的“服务”（服务端文字）
const dict: Record<string, string> = {
  "面板自己的服务：停掉或重启后面板会打不开": "Dienst des Panels selbst: Nach Stopp oder Neustart ist das Panel nicht erreichbar",
  "停掉容器引擎：这台主机上的容器都会停": "Stoppt die Container-Engine: Alle Container auf diesem Host halten an",
  "主机上没有这个服务": "Diesen Dienst gibt es auf dem Host nicht",
  "服务名不合法": "Ungültiger Dienstname",
  "这个服务被屏蔽了（systemctl mask），要先在主机上解除屏蔽才能启动": "Dieser Dienst ist maskiert (systemctl mask); heben Sie das auf dem Host auf, bevor Sie ihn starten",
  "这个服务没有开机启动这一项：它由别的服务、定时器或套接字带起": "Dieser Dienst hat keine Boot-Einstellung: Ein anderer Dienst, Timer oder Socket startet ihn",
  "启动服务 {a}": "Dienst {a} starten",
  "停止服务 {a}": "Dienst {a} stoppen",
  "重启服务 {a}": "Dienst {a} neu starten",
  "让服务 {a} 开机启动": "Dienst {a} beim Booten starten",
  "让服务 {a} 不再开机启动": "Dienst {a} nicht mehr beim Booten starten",
};

export default dict;
