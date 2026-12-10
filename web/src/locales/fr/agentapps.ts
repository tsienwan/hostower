// fr 词典：OpenClaw 和 Hermes Agent（应用页、协作页上的说明）。
const dict: Record<string, string> = {
  "{name} 没有只读模式：它拿到的是读写文件和联网查询的工具（不给终端），能改登录账号够得着的任何文件。这类任务固定按 L2 审批。":
    "{name} n'a pas de mode lecture seule : il reçoit des outils pour lire et écrire des fichiers et faire des recherches en ligne (pas de terminal), et peut modifier tout fichier accessible au compte de connexion. Ces tâches exigent toujours une approbation L2.",
  "作为默认模型，合并进它自己的配置里，别的设置不动。":
    "Utilisé comme modèle par défaut et fusionné dans la configuration propre à l'outil ; les autres réglages ne sont pas touchés.",
  "下载上游发布的程序（固定在这个版本上，核对 SHA-512 后才放进去），不用 sudo：":
    "Télécharge le programme publié par l’amont (figé sur cette version et mis en place seulement après vérification de son SHA-512), sans sudo : ",
  "用上游自己的安装脚本（固定在这个版本上，核对内容后才运行）装进登录账号的目录：":
    "Installé avec le script d'installation de l'amont (figé sur cette version et vérifié avant exécution) dans le répertoire du compte de connexion : ",
  "必填，例如 {name}": "Obligatoire, par exemple {name}",
  "列表里是常用的几个，随 Hostower 的版本更新；没有你要的就直接输入模型名，以供应商的文档为准。": "La liste contient quelques modèles courants et suit les versions de Hostower. Si le vôtre n’y figure pas, saisissez directement son nom tel qu’il apparaît dans la documentation du fournisseur.",
  "直接输入模型名，以供应商的文档为准。": "Saisissez le nom du modèle tel qu’il apparaît dans la documentation du fournisseur.",
  "列表来自公开的模型目录（{at} 更新），前面几个是常用的；没有你要的就直接输入模型名，以供应商的文档为准。": "La liste provient d’un catalogue public de modèles (mis à jour le {at}) ; les premiers sont les plus courants. Si le vôtre n’y figure pas, saisissez directement son nom tel qu’il apparaît dans la documentation du fournisseur.",
};

export default dict;
