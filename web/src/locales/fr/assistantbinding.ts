// Aleph 与 Hermes 的双向绑定。
const dict: Record<string, string> = {
  "双向绑定期间不能更换此密钥。": "Ce secret ne peut pas être modifié tant que la liaison bidirectionnelle est active.",
  "手填时，HTTPS 地址和接口密钥必须与 Aleph 里已保存的 Hermes 连接一致。": "Pour une liaison manuelle, utilisez l’adresse HTTPS et la clé API déjà enregistrées dans Aleph pour cette connexion Hermes.",
  "地址由双向绑定管理。要改用手填地址，请先解除绑定。": "La liaison bidirectionnelle gère cette adresse. Dissociez les instances avant de la saisir manuellement.",
  "请先在 Aleph 撤销相关助手授权。解除绑定后会恢复原有地址设置。": "Révoquez d’abord les autorisations des assistants concernés dans Aleph. La dissociation rétablit les adresses précédentes.",
  "绑定 Aleph": "Lier Aleph",
  "绑定 Hermes": "Lier Hermes",
  "双向绑定": "Liaison bidirectionnelle",
  "已绑定": "Lié",
  "选择 Aleph 实例": "Choisir une instance Aleph",
  "选择实例": "Choisir",
  "同机容器可留空。安装后在“已安装”里点“绑定 Aleph”，通过 Docker 专网连接。": "Sur le même hôte, laissez ce champ vide. Après installation, choisissez « Lier Aleph » dans les apps installées pour utiliser un réseau Docker privé.",
  "同机 Docker 专网": "Réseau Docker privé sur cet hôte",
  "跨主机隧道": "Tunnel entre les hôtes",
  "需填写 Hermes 的 HTTPS 地址": "Adresse HTTPS de Hermes requise",
  "选择对方实例，预览双向绑定。资源权限仍需在 Aleph 中按助手授权。": "Choisissez une instance pour prévisualiser la liaison bidirectionnelle. Dans Aleph, accordez ensuite l’accès aux ressources à chaque assistant séparément.",
  "Hermes 接口地址": "Adresse de l’API Hermes",
  "Hermes 接口密钥": "Clé API Hermes",
  "填写 HTTPS 根地址，不含路径、参数或末尾的斜杠。": "Saisissez l’URL HTTPS de base sans chemin, paramètres ni barre oblique finale.",
  "请先在“凭据”中保存此 Hermes 的接口密钥。": "Enregistrez d’abord la clé API de cette instance Hermes dans les identifiants.",
  "我确认此地址属于选中的 Hermes 实例。": "Je confirme que cette adresse appartient à l’instance Hermes sélectionnée.",
  "将重建 Aleph 和 Hermes 两个容器，请等助手完成回复。": "Les conteneurs Aleph et Hermes seront recréés. Attendez la fin des réponses en cours.",
  "未取得绑定预览，请返回重试。": "Aperçu indisponible. Revenez en arrière et réessayez.",
  "未收到审批请求，请检查活动记录。": "Aucune demande d’approbation reçue. Consultez l’activité.",
};

export default dict;
