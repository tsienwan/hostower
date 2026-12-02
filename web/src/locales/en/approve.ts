// en 词典：自己发起的操作就地批准（quick.tsx）和设置页里的开关。
const dict: Record<string, string> = {
  "已开始执行。进度和结果在“活动”里也能看到":
    "Started. Progress and results are also in “Activity”",
  "请求留在“审批”里，过期之前都可以去批准":
    "The request stays in “Approvals”; you can approve it there until it expires",
  "确认高危操作":
    "Confirm high-risk operation",
  "确认执行":
    "Confirm",
  "稍后再批":
    "Approve later",
  "验证身份并执行":
    "Verify and run",
  "这是高危操作：输入主机名确认，再用 Passkey 或动态码验证身份，就会开始执行。实际命令和判定理由可以在详情里核对。":
    "This is a high-risk operation: type the host name to confirm, then verify with your passkey or authenticator code and it starts. The actual commands and risk reasons can be checked in the details.",
  "确认后开始执行。实际命令和判定理由可以在详情里核对。":
    "It starts once you confirm. The actual commands and risk reasons can be checked in the details.",
  "查看实际命令和判定理由":
    "View the actual commands and risk reasons",
  "L1 操作提交后会直接执行":
    "L1 operations will run as soon as you submit them",
  "L1 操作提交后会先请你确认":
    "L1 operations will ask you to confirm after you submit them",
  "自己发起的操作":
    "Your own operations",
  "只影响这台设备":
    "Only affects this device",
  "在页面上提交操作以后不用再去请求页批准：L1（变更）可以提交后直接执行；L2（高危）就地弹出确认框，输入主机名、用 Passkey 或动态码验证身份后执行；L3 仍要到请求页逐项核对。审计里照常记下是谁批准的。AI 提交的请求不受影响，它们看下面主机的档位。":
    "After you submit an operation on a page, you no longer go to the request page to approve it: L1 (changes) can run as soon as you submit; L2 (high risk) opens a confirmation right there, where you type the host name and verify with your passkey or authenticator code; L3 is still reviewed item by item on the request page. The audit log still records who approved. Requests submitted by AI are not affected; they follow the host tiers below.",
  "L1 操作提交后直接执行":
    "Run L1 operations as soon as they are submitted",
  "关掉时，L1 操作也会先弹出确认框。":
    "When off, L1 operations also show a confirmation first.",
};

export default dict;
