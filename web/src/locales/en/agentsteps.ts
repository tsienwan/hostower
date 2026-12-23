// 英文词典：助手这一次是怎么做的（pages/AgentSteps.tsx）。
const dict: Record<string, string> = {
  "思考过程": "Thinking",
  "用了 {n} 次工具": "Tool calls: {n}",
  "过程": "Steps",
  "没有取到过程。": "Couldn't load the steps.",
  "这种助手只说用过哪些工具，不给更细的过程。": "This assistant only reports which tools it used, with no further detail.",
  "过程太长，中间省略了一部分。": "The steps are too long; part of the middle was left out.",
  "运行命令": "Ran command",
  "读取文件": "Read file",
  "查看目录": "Listed folder",
  "修改文件": "Edited file",
  "搜索内容": "Searched",
  "上网查": "Looked online",
  "交给子助手": "Handed to subagent",
  "列计划": "Planned",
  "看原始输出": "Show raw output",
  "收起原始输出": "Hide raw output",
  "思考": "Thinking",
  "结果": "Result",
};

export default dict;
