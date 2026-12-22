// 主机页的“磁盘”（服务端文字）
const dict: Record<string, string> = {
  "目录要写绝对路径": "Le dossier doit être un chemin absolu",
  "这个目录放着密钥或凭据，不在这里查看": "Ce dossier contient des clés ou des identifiants et ne se consulte pas ici",
  "没有这个清理项": "Cet élément de nettoyage n'existe pas",
  "选中的几项现在没有可以清理的，刷新看看": "Il n'y a plus rien à nettoyer dans la sélection ; actualisez",
  "清理软件包缓存": "Nettoyer le cache des paquets",
  "清理旧的系统日志": "Nettoyer les anciens journaux système",
  "清理旧的临时文件": "Nettoyer les anciens fichiers temporaires",
  "清理 Docker 悬空镜像": "Nettoyer les images Docker orphelines",
  "清理 Docker 构建缓存": "Nettoyer le cache de build Docker",
  "清理磁盘空间（{a} 项）": "Libérer de l'espace disque ({a} éléments)",
};

export default dict;
