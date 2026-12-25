// 独立搜索适配器。
const dict: Record<string, string> = {
  "先应用授权，再到已安装的适配器中选择“接入 Hermes”。每位助手只能搜索。": "Appliquez les autorisations, puis choisissez « Connecter Hermes » dans l’adaptateur installé. Les assistants peuvent uniquement rechercher des ressources.",
  "助手授权": "Autorisations des assistants",
  "已更换 Prowlarr，请重新选择 API 密钥。": "L’instance Prowlarr a changé. Sélectionnez à nouveau sa clé API.",
  "我已在 Aleph 或搜索适配器撤销授权。这里仅移除助手的托管配置，应用密钥请另行删除。": "J’ai révoqué l’accès dans Aleph ou dans l’adaptateur de recherche. Seule la configuration gérée de l’assistant sera supprimée ici. Supprimez la clé d’application séparément.",
  "授权列表格式有误，请检查适配器配置。": "La liste des autorisations est invalide. Vérifiez les paramètres de l’adaptateur.",
  "授权短名": "Nom court",
  "接入 Hermes": "Connecter Hermes",
  "搜索适配器": "Adaptateur de recherche",
  "更换来源或已有地址前，请先移除授权并应用设置。": "Avant de changer de source ou de modifier une adresse existante, retirez toutes les autorisations et appliquez les paramètres.",
  "未找到匹配的授权。请在适配器的“修改设置”中为这位助手添加授权并应用。": "Aucune autorisation correspondante. Dans « Modifier les paramètres » de l’adaptateur, ajoutez une autorisation pour cet assistant et appliquez-la.",
  "添加授权": "Ajouter une autorisation",
  "生成授权": "Créer l’autorisation",
  "生成的密钥会立即存入凭据库。取消安装或修改不会删除密钥。": "La clé générée est immédiatement enregistrée dans le coffre. Annuler l’installation ou les modifications ne la supprime pas.",
  "短名不能重复。使用 1–31 位小写字母、数字或连字符，不能以连字符开头。": "Utilisez un nom unique de 1 à 31 lettres minuscules, chiffres ou traits d’union. Commencez par une lettre ou un chiffre.",
  "移除后需应用设置才能撤销。请另行断开助手并删除应用密钥。": "Appliquez les paramètres pour révoquer les autorisations retirées. Déconnectez l’assistant et supprimez la clé d’application séparément.",
  "请选择同机已安装的 Prowlarr。": "Sélectionnez Prowlarr installé sur cet hôte.",
  "跨主机接入需要适配器的 HTTPS 对外地址。": "Les autres hôtes ont besoin de l’adresse HTTPS publique de l’adaptateur.",
  "此操作针对助手当前的资源连接，可能涉及其他 Aleph 或适配器。": "Cette action concerne la connexion actuelle de l’assistant aux ressources. Elle peut utiliser une autre instance Aleph ou un autre adaptateur.",
  "请填写小写 HTTPS 地址，使用域名或 IPv4，可带端口，最长 128 个字符，不含路径。": "Saisissez une adresse HTTPS en minuscules avec un domaine ou une IPv4 et un port facultatif. Maximum 128 caractères, sans chemin.",
};

export default dict;
