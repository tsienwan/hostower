// Dictionnaire français : notifications push (internal/notify/webpush.go) et erreurs du navigateur à l’activation (push.ts).
const dict: Record<string, string> = {
  "没有允许通知，推送没有打开。": "Les notifications n’ont pas été autorisées : elles restent désactivées.",
  "浏览器连不上它的推送服务。检查这台设备能不能访问（Chrome 用的是谷歌的服务），或者换个浏览器。": "Le navigateur ne parvient pas à joindre son service push. Vérifiez que cet appareil peut y accéder (Chrome utilise celui de Google) ou essayez un autre navigateur.",
  "不认识这个浏览器的推送服务": "Service push de ce navigateur inconnu",
  "浏览器给的推送密钥不对": "Les clés push fournies par le navigateur sont invalides",
  "推送用的签名密钥已损坏": "La clé de signature des notifications push est corrompue",
  "这台设备的推送已经失效（关了通知权限或清了网站数据）：在那台设备上重新添加一次，或者删掉这个渠道": "Les notifications vers cet appareil ne fonctionnent plus (autorisation retirée ou données du site effacées) : ajoutez-le de nouveau depuis l’appareil, ou supprimez ce canal",
};

export default dict;
