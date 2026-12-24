// 主机的别名：服务端返回的文字
const dict: Record<string, string> = {
  "别名里不能有换行、控制字符和看不见的字符": "An alias cannot contain line breaks, control characters or invisible characters",
  "别名最长 {a} 个字": "An alias can be up to {a} characters long",
  "已经有一台主机叫 {a}，换一个别名": "There is already a host called {a}; choose another alias",
  "主机 {a} 已经用了这个别名，换一个": "Host {a} already uses this alias; choose another one",
  "主机 {a} 的别名就是 {b}，新主机换一个名字，或者先改掉那个别名": "{b} is already the alias of host {a}; give the new host another name, or change that alias first",
  "别名改成“{a}”": "Alias changed to \"{a}\"",
  "去掉别名“{a}”": "Alias \"{a}\" removed",
};

export default dict;
