// 主机页的“服务”（服务端文字）
const dict: Record<string, string> = {
  "面板自己的服务：停掉或重启后面板会打不开": "Service du panneau lui-même : l'arrêter ou le redémarrer rend le panneau inaccessible",
  "停掉容器引擎：这台主机上的容器都会停": "Arrête le moteur de conteneurs : tous les conteneurs de cet hôte s'arrêtent",
  "主机上没有这个服务": "Ce service n'existe pas sur l'hôte",
  "服务名不合法": "Nom de service non valide",
  "这个服务被屏蔽了（systemctl mask），要先在主机上解除屏蔽才能启动": "Ce service est masqué (systemctl mask) ; démasquez-le sur l'hôte avant de le démarrer",
  "这个服务没有开机启动这一项：它由别的服务、定时器或套接字带起": "Ce service n'a pas de réglage au démarrage : un autre service, une minuterie ou un socket le lance",
  "启动服务 {a}": "Démarrer le service {a}",
  "停止服务 {a}": "Arrêter le service {a}",
  "重启服务 {a}": "Redémarrer le service {a}",
  "让服务 {a} 开机启动": "Lancer le service {a} au démarrage",
  "让服务 {a} 不再开机启动": "Ne plus lancer le service {a} au démarrage",
};

export default dict;
