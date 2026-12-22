// 主机页的“磁盘”（服务端文字）
const dict: Record<string, string> = {
  "目录要写绝对路径": "The directory must be an absolute path",
  "这个目录放着密钥或凭据，不在这里查看": "This directory holds keys or credentials and cannot be viewed here",
  "没有这个清理项": "No such cleanup item",
  "选中的几项现在没有可以清理的，刷新看看": "Nothing left to clean in the selected items; refresh to check",
  "清理软件包缓存": "Clean the package cache",
  "清理旧的系统日志": "Clean old system logs",
  "清理旧的临时文件": "Clean old temporary files",
  "清理 Docker 悬空镜像": "Clean dangling Docker images",
  "清理 Docker 构建缓存": "Clean the Docker build cache",
  "清理磁盘空间（{a} 项）": "Free up disk space ({a} items)",
};

export default dict;
