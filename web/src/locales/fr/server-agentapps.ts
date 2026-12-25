// fr 词典：OpenClaw 和 Hermes Agent 的服务端文字（应用清单、配置报错、判级理由）。
const dict: Record<string, string> = {
  "开源的个人 AI Agent：命令行里干活，也能接消息通道常驻运行。":
    "Un agent IA personnel open source : il travaille en ligne de commande et peut aussi tourner en permanence derrière des canaux de messagerie.",
  "安装到 ~/.hostower/npm，无需 sudo。需要 Node.js 24.x（最低 24.16.0）或 26.1.0 及以上。系统版本不符合要求时，会在用户目录安装经校验的 Node.js，不改系统版本。配置和数据保存在 ~/.openclaw。":
    "Installation dans ~/.hostower/npm sans sudo. Nécessite Node.js 24.x (à partir de 24.16.0) ou 26.1.0 et versions ultérieures. Si nécessaire, Hostower vérifie la somme de contrôle de Node.js et l’installe dans votre dossier personnel sans modifier la version système. Les paramètres et les données sont dans ~/.openclaw.",
  "在“已安装”里点“配置”选模型供应商、填模型名和 API Key：设置合并进 ~/.openclaw/openclaw.json，别的设置不动。":
    "Dans « Installées », cliquez sur « Configurer » pour choisir un fournisseur de modèles et saisir le nom du modèle et la clé API : les réglages sont fusionnés dans ~/.openclaw/openclaw.json et les autres ne sont pas touchés.",
  "配好后在主机的终端里进入项目目录，运行 `openclaw agent exec \"要做的事\"`；也可以在“助手”里给它派任务。":
    "Ensuite, dans un terminal de l'hôte, allez dans le répertoire du projet et lancez `openclaw agent exec \"ce qu'il faut faire\"` ; vous pouvez aussi lui confier des tâches depuis « Assistants ».",
  "要让它常驻、接消息通道，在终端里运行 `openclaw onboard` 按提示设置。":
    "Pour le faire tourner en permanence et le relier à des canaux de messagerie, lancez `openclaw onboard` dans un terminal et suivez les instructions.",
  "在“已安装”里点“配置”选模型供应商、填模型名和 API Key，然后在主机的终端里运行 openclaw agent exec \"要做的事\"。":
    "Dans « Installées », cliquez sur « Configurer » pour choisir un fournisseur de modèles et saisir le nom du modèle et la clé API, puis lancez openclaw agent exec \"ce qu'il faut faire\" dans un terminal de l'hôte.",
  "Nous Research 的开源 AI Agent：会积累技能和记忆，也能接消息通道常驻运行。":
    "L'agent IA open source de Nous Research : il accumule des compétences et de la mémoire, et peut aussi tourner en permanence derrière des canaux de messagerie.",
  "上游只支持用它自己的安装脚本安装：这里下载固定在这个版本上的那一份，核对内容后运行。装在 ~/.hermes（自带 Python 和 Node.js，约占 2.7 GB），命令放进 ~/.local/bin，并把这个目录写进 ~/.bashrc 和 ~/.profile 的 PATH；不装浏览器和桌面控制组件。需要 git、curl、tar；个别系统缺 libatomic 时安装脚本会用 sudo 装它。":
    "L'amont ne prend en charge que l'installation avec son propre script : Hostower télécharge la copie figée sur cette version, en vérifie le contenu, puis l'exécute. L'outil est installé dans ~/.hermes (avec son propre Python et Node.js, environ 2,7 Go), la commande est placée dans ~/.local/bin, et ce répertoire est ajouté au PATH dans ~/.bashrc et ~/.profile ; le navigateur et les composants de contrôle du bureau ne sont pas installés. Nécessite git, curl et tar ; sur les rares systèmes sans libatomic, le script d'installation l'installe avec sudo.",
  "终端里会列出模型供应商：用方向键选一个，按提示登录或填 API Key。用设备码登录的供应商会打印一个链接和代码，在你自己的浏览器里打开链接、输入代码。":
    "Le terminal affiche la liste des fournisseurs de modèles : choisissez-en un avec les flèches, puis connectez-vous ou saisissez une clé API selon les indications. Les fournisseurs qui utilisent la connexion par code d'appareil affichent un lien et un code : ouvrez le lien dans votre propre navigateur et saisissez le code.",
  "在“已安装”里点“配置”选模型供应商、填模型名和 API Key：设置写进 ~/.hermes/config.yaml，Key 写进 ~/.hermes/.env，别的设置不动。":
    "Dans « Installées », cliquez sur « Configurer » pour choisir un fournisseur de modèles et saisir le nom du modèle et la clé API : les réglages sont écrits dans ~/.hermes/config.yaml et la clé dans ~/.hermes/.env ; les autres réglages ne sont pas touchés.",
  "配好后在主机的终端里运行 `hermes`；也可以在“助手”里给它派任务。":
    "Ensuite, lancez `hermes` dans un terminal de l'hôte ; vous pouvez aussi lui confier des tâches depuis « Assistants ».",
  "它没有只读模式：能读写登录账号够得着的文件。第一次运行会在后台留一个它自己的网关进程。":
    "Il n'a pas de mode lecture seule : il peut lire et écrire tout fichier accessible au compte de connexion. La première exécution laisse son propre processus de passerelle tourner en arrière-plan.",
  "在“已安装”里点“配置”选模型供应商、填模型名和 API Key，然后在主机的终端里运行 hermes。卸载保留 ~/.hermes 里的配置和数据。":
    "Dans « Installées », cliquez sur « Configurer » pour choisir un fournisseur de modèles et saisir le nom du modèle et la clé API, puis lancez hermes dans un terminal de l'hôte. La désinstallation conserve la configuration et les données de ~/.hermes.",
  "自定义（OpenAI 兼容接口）":
    "Personnalisé (API compatible OpenAI)",
  "要填模型名（作为默认模型）":
    "Un nom de modèle est requis (utilisé comme modèle par défaut)",
  "这个工具只能装目录里的版本（下载地址和校验值固定在那个版本上）":
    "Cet outil ne peut être installé que dans la version du catalogue (l’adresse de téléchargement et la somme de contrôle sont figées sur celle-ci)",
  "这个工具只能装目录里的版本（安装脚本固定在那个版本上）":
    "Cet outil ne peut être installé que dans la version du catalogue (le script d'installation est figé sur celle-ci)",
  "OpenClaw 没有禁用命令执行就运行，等于让它在主机上随意执行命令":
    "Lancer OpenClaw sans désactiver l'exécution de commandes revient à le laisser exécuter n'importe quelle commande sur l'hôte",
  "Hermes Agent 带着文件或终端工具运行：它没有只读模式，能改这个账号够得着的任何文件":
    "Hermes Agent s'exécute avec des outils de fichiers ou de terminal : il n'a pas de mode lecture seule et peut modifier tout fichier accessible à ce compte",
  "终端里会列出登录方式：用方向键选一个（OpenAI · Codex login 是用 ChatGPT 账号），按提示在你自己的浏览器里打开链接、输入代码。登录后还要选默认模型，见上手指南。": "Le terminal affiche les méthodes de connexion : choisissez-en une avec les flèches (OpenAI · Codex login utilise votre compte ChatGPT), puis ouvrez le lien dans votre propre navigateur et saisissez le code comme indiqué. Après la connexion, il reste à choisir un modèle par défaut ; voir le guide de démarrage.",
  "Claude Code 带着临时设置运行，无法确认它没有放开权限":
    "Claude Code s'exécute avec des paramètres de session : impossible de confirmer que ses autorisations n'ont pas été élargies",
  "Antigravity CLI 带着临时设置运行，无法确认它不会自己改文件、执行命令":
    "Antigravity CLI s'exécute avec des paramètres de session : impossible de confirmer qu'il ne modifiera pas de fichiers ni n'exécutera de commandes de lui-même",
  "Antigravity CLI 没有指定 plan 或 accept-edits 模式：它默认自己改文件、执行命令，不再确认":
    "Antigravity CLI n'a pas reçu le mode plan ou accept-edits : par défaut, il modifie des fichiers et exécute des commandes de lui-même, sans demander",
};

export default dict;
