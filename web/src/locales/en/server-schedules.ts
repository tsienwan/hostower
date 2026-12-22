// 英文词典：定时任务的执行记录（internal/kernel/schedruns.go）。
const dict: Record<string, string> = {
  "马上跑一次定时任务：{a}": "Run scheduled task now: {a}",
  "被拒绝 {a}": "Denied: {a}",
  "没有人批准，已过期": "Nobody approved it; expired",
  "被取消": "Cancelled",
  "面板重启，中断了": "Interrupted by a panel restart",
  "退出码 {a}": "Exit code {a}",
  "这个任务正在执行，等它做完再跑": "This task is running. Wait for it to finish",
};

export default dict;
