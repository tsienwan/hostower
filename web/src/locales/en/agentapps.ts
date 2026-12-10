// en 词典：OpenClaw 和 Hermes Agent（应用页、协作页上的说明）。
const dict: Record<string, string> = {
  "{name} 没有只读模式：它拿到的是读写文件和联网查询的工具（不给终端），能改登录账号够得着的任何文件。这类任务固定按 L2 审批。":
    "{name} has no read-only mode: it gets tools to read and write files and to look things up online (no terminal), and can change any file the login account can reach. These tasks always require L2 approval.",
  "作为默认模型，合并进它自己的配置里，别的设置不动。":
    "Used as the default model and merged into the tool's own configuration; other settings are left alone.",
  "下载上游发布的程序（固定在这个版本上，核对 SHA-512 后才放进去），不用 sudo：":
    "Downloads the program the upstream project publishes (pinned to this version and put in place only after its SHA-512 checks out), no sudo: ",
  "用上游自己的安装脚本（固定在这个版本上，核对内容后才运行）装进登录账号的目录：":
    "Installed with the upstream installer script (pinned to this version and checked before it runs) into the login account's directory: ",
  "必填，例如 {name}": "Required, for example {name}",
  "列表里是常用的几个，随 Hostower 的版本更新；没有你要的就直接输入模型名，以供应商的文档为准。": "The list holds a few common ones and is updated with Hostower releases. If yours is missing, just type the model name as given in the provider's documentation.",
  "直接输入模型名，以供应商的文档为准。": "Type the model name as given in the provider's documentation.",
  "列表来自公开的模型目录（{at} 更新），前面几个是常用的；没有你要的就直接输入模型名，以供应商的文档为准。": "The list comes from a public model catalog (updated {at}); the first few are the common ones. If yours is missing, just type the model name as given in the provider's documentation.",
};

export default dict;
