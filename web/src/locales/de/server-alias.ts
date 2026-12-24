// 主机的别名：服务端返回的文字
const dict: Record<string, string> = {
  "别名里不能有换行、控制字符和看不见的字符": "Ein Alias darf keine Zeilenumbrüche, Steuerzeichen oder unsichtbaren Zeichen enthalten",
  "别名最长 {a} 个字": "Ein Alias darf höchstens {a} Zeichen lang sein",
  "已经有一台主机叫 {a}，换一个别名": "Es gibt bereits einen Host namens {a}; wählen Sie einen anderen Alias",
  "主机 {a} 已经用了这个别名，换一个": "Host {a} verwendet diesen Alias bereits; wählen Sie einen anderen",
  "主机 {a} 的别名就是 {b}，新主机换一个名字，或者先改掉那个别名": "{b} ist bereits der Alias von Host {a}; geben Sie dem neuen Host einen anderen Namen oder ändern Sie zuerst diesen Alias",
  "别名改成“{a}”": "Alias geändert in „{a}“",
  "去掉别名“{a}”": "Alias „{a}“ entfernt",
};

export default dict;
