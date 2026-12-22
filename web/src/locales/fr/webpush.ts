// Dictionnaire français : notifications push, téléphone et navigateur (push.ts, pages/Notify.tsx).
const dict: Record<string, string> = {
  "手机和浏览器推送": "Notifications push (téléphone, navigateur)",
  "这台设备": "Cet appareil",
  "打开推送": "Activer les notifications",
  "推送已打开，这台设备上应该会弹出一条测试通知": "Notifications activées : une notification de test devrait apparaître sur cet appareil",
  "通知直接弹在这台手机或电脑上，不用装别的软件；内容在面板上加密，推送服务看不到。要在几台设备上收，就在每台设备上各添加一次。": "Les notifications s’affichent directement sur ce téléphone ou cet ordinateur, sans autre application. Leur contenu est chiffré sur le panneau : le service push ne peut pas le lire. Pour les recevoir sur plusieurs appareils, ajoutez chacun depuis l’appareil lui-même.",
  "推送只能在 HTTPS 地址上用。": "Les notifications push ne fonctionnent qu’avec une adresse HTTPS.",
  "iPhone 和 iPad 要先把 Hostower 加到主屏幕：在 Safari 里点“分享 → 添加到主屏幕”，再从主屏幕打开它，回到这里添加。需要 iOS 16.4 或更新的版本。": "Sur iPhone et iPad, ajoutez d’abord Hostower à l’écran d’accueil : dans Safari, touchez « Partager → Sur l’écran d’accueil », ouvrez-le depuis l’écran d’accueil, puis revenez ici. iOS 16.4 ou plus récent est requis.",
  "这个浏览器不支持推送，换 Chrome、Edge、Firefox 或 Safari 试试。": "Ce navigateur ne prend pas en charge les notifications push. Essayez Chrome, Edge, Firefox ou Safari.",
  "浏览器里已经禁止了 Hostower 发通知。到浏览器的网站设置里把“通知”改成允许，再回来添加。": "Les notifications de Hostower sont bloquées dans ce navigateur. Autorisez « Notifications » dans les réglages du site, puis revenez ici.",
};

export default dict;
