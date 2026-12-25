// Prowlarr 实例关联和网络检查。
const dict: Record<string, string> = {
  "最多关联 16 个 Aleph 实例": "Vous pouvez associer jusqu’à 16 instances Aleph.",
  "请选择不同的 Aleph 实例，名称只能用小写字母、数字和连字符": "Sélectionnez des instances Aleph distinctes. Les noms doivent contenir uniquement des minuscules, des chiffres et des tirets.",
  "Prowlarr 和 Aleph 不能使用相同的实例名": "Prowlarr et Aleph doivent avoir des noms d’instance distincts.",
  "备份与当前 Prowlarr 实例不匹配": "La sauvegarde ne correspond pas à cette instance Prowlarr.",
  "备份的 Aleph 关联与现在不同，请只恢复数据，再到修改设置里重新选择": "Les associations Aleph ont changé. Restaurez uniquement les données, puis resélectionnez les instances dans les paramètres.",
  "请选择本机已安装且未迁出的 Aleph 实例": "Sélectionnez une instance Aleph installée sur cet hôte et non migrée ailleurs.",
  "请先在 Prowlarr 的修改设置中解除与此 Aleph 的关联": "Dissociez d’abord cette instance Aleph dans les paramètres de Prowlarr.",
  "迁移 Prowlarr 前请先解除 Aleph 关联，到目标主机后重新选择": "Dissociez Aleph avant de migrer Prowlarr, puis refaites la sélection sur l’hôte cible.",
  "可多选。各实例保留自己的网络，共用此 Prowlarr 的站点、密钥和搜索历史。": "Sélection multiple possible. Chaque instance garde son réseau. Les indexeurs, la clé API et l’historique de recherche de Prowlarr sont partagés.",
  "在每个已关联的 Aleph 中打开“设置 → 资源搜索”，地址填 `http://{a}:9696`，密钥在 Prowlarr 的 Settings → General 里复制。": "Dans chaque Aleph associé, ouvrez Paramètres → Recherche de ressources, entrez `http://{a}:9696` et copiez la clé depuis Settings → General dans Prowlarr.",
  "在“修改设置”里选择同机的 Aleph 实例，提交后再打开指南查看连接地址。": "Dans les paramètres, sélectionnez les instances Aleph de cet hôte. Rouvrez le guide après enregistrement pour voir l’adresse.",
  "Prowlarr 的 HTTPS 反代地址": "URL HTTPS du proxy inverse de Prowlarr",
  "仅记录目标。请在远端 Aleph 中配置下方的 HTTPS 地址或本机的隧道地址和端口。": "Seule la sélection est enregistrée. Dans chaque Aleph distant, indiquez l’URL HTTPS ci-dessous ou l’adresse et le port du tunnel de cet hôte.",
  "使用隧道时可留空。使用反代时只监听本机，填已配置的 HTTPS 地址，不含路径。": "Pour un tunnel, laissez vide. Avec un proxy inverse, limitez l’écoute à localhost et indiquez l’URL HTTPS configurée, sans chemin.",
  "在远端 Aleph 的资源搜索里填写 `{a}` 和 Prowlarr 密钥，保存后测试连接。": "Dans la recherche de ressources de l’Aleph distant, indiquez `{a}` et la clé Prowlarr. Enregistrez et testez la connexion.",
  "远端 Aleph 需要指定主机和实例": "Indiquez l’hôte et l’instance Aleph distante.",
  "请填写 Prowlarr 的 HTTPS 地址，不带路径、账号或参数": "Saisissez l’URL HTTPS de Prowlarr sans chemin, identifiants ni paramètres.",
  "跨主机请监听共同的隧道地址，或只监听本机并填写 HTTPS 反代地址": "Pour les hôtes distants, écoutez sur le tunnel commun ou sur localhost avec un proxy inverse HTTPS.",
  "本机实例请在关联 Aleph 实例中选择": "Choisissez les instances locales dans la rubrique Instances Aleph.",
  "无法确认共同隧道，请检查监听地址或使用 HTTPS 反代": "Impossible de vérifier un tunnel commun. Vérifiez l’adresse d’écoute ou utilisez un proxy inverse HTTPS.",
  "此 Aleph 已关联其他 Prowlarr，请先解除原关联": "Dissociez d’abord cet Aleph de l’autre Prowlarr."
};
export default dict;
