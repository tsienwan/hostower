// 主机的别名：服务端返回的文字
const dict: Record<string, string> = {
  "别名里不能有换行、控制字符和看不见的字符": "Un alias ne peut pas contenir de saut de ligne, de caractère de contrôle ni de caractère invisible",
  "别名最长 {a} 个字": "Un alias compte au plus {a} caractères",
  "已经有一台主机叫 {a}，换一个别名": "Un hôte s'appelle déjà {a} ; choisissez un autre alias",
  "主机 {a} 已经用了这个别名，换一个": "L'hôte {a} utilise déjà cet alias ; choisissez-en un autre",
  "主机 {a} 的别名就是 {b}，新主机换一个名字，或者先改掉那个别名": "{b} est déjà l'alias de l'hôte {a} ; donnez un autre nom au nouvel hôte ou modifiez d'abord cet alias",
  "别名改成“{a}”": "Alias remplacé par « {a} »",
  "去掉别名“{a}”": "Alias « {a} » retiré",
};

export default dict;
