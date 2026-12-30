# FAQ

[简体中文](faq.md) | [繁體中文](faq.zh-TW.md) | [English](faq.en.md) | [日本語](faq.ja.md) | [한국어](faq.ko.md) | **Français** | [Deutsch](faq.de.md)

Les problèmes les plus courants et quelques conseils pour connecter des hôtes, installer Docker et installer des applications. Les noms d'hôtes et les adresses des exemples sont fictifs ; remplacez-les par les vôtres.

- [Approbations et modes d'approbation](#approbations-et-modes-dapprobation)
- [Connexion des hôtes](#connexion-des-hôtes)
- [sudo](#sudo)
- [Docker et applications conteneurisées](#docker-et-applications-conteneurisées)
- [Sites, certificats et Fail2ban](#sites-certificats-et-fail2ban)
- [Mise en réseau : Tailscale et WireGuard](#mise-en-réseau--tailscale-et-wireguard)
- [Collecteur avancé](#collecteur-avancé)
- [Quotas de trafic](#quotas-de-trafic)
- [Alertes de ressources](#alertes-de-ressources)
- [Test de débit et détection de fuites](#test-de-débit-et-détection-de-fuites)
- [Mettre à jour Hostower](#mettre-à-jour-hostower)

---

## Approbations et modes d'approbation

### Dois-je encore approuver chaque opération que je soumets moi-même sur une page ?

Vous n'avez plus à passer par la page des demandes. Après avoir soumis une opération sur une page :

- **L1 (modifications)** : exécution immédiate. Vous pouvez désactiver cela sur cet appareil dans **Paramètres → Sécurité → Vos propres opérations** ; une confirmation s'affiche alors d'abord.
- **L2 (haut risque)** : une confirmation s'ouvre sur place ; saisissez le nom de l'hôte, vérifiez votre identité avec une Passkey ou un code d'authentification, et l'opération s'exécute sans que vous quittiez la page.
- **L3 (le plus dangereux)** : doit toujours être vérifié point par point et approuvé dans la page des demandes.

L'audit enregistre toujours qui a approuvé. Les opérations en lecture seule (L0) s'exécutent déjà directement.

### Les opérations soumises par l'IA peuvent-elles s'exécuter sans mon approbation ?

Oui, en définissant un **mode d'approbation** par hôte (**Paramètres → Sécurité → Modes d'approbation des hôtes**) :

- **Approbation** (par défaut) : toute modification soumise par l'IA attend votre approbation.
- **Auto** : les L1 soumis par l'IA s'exécutent directement ; les L2 attendent toujours votre approbation.
- **Accès complet** : les L1 et les L2 soumis par l'IA s'exécutent directement.

Les demandes exécutées selon le mode sont enregistrées dans l'audit comme **Approbation par politique**, avec qui a défini le mode de chaque hôte et quand. Les L3 ne s'exécutent jamais automatiquement, quel que soit le mode, et l'IA ne peut pas approuver à votre place : les entrées MCP et chat n'ont aucun outil d'approbation. N'utilisez **Accès complet** que sur des machines de test que vous pouvez reconstruire à tout moment.

Sur un même hôte, chaque assistant peut aussi avoir son propre mode, par exemple **Approbation** pour Claude Code et **Auto** pour un assistant de surveillance : dans **Paramètres → Sécurité → Modes d'approbation des assistants**, chaque ligne est un assistant (un jeton), suivi de son défaut et du mode en vigueur sur chaque hôte ; cliquez pour le changer. S'il y a beaucoup d'hôtes, seuls ceux réglés à part sont affichés, les autres sont sous **N autres**. Chaque assistant prend le premier défini : son réglage pour cet hôte → son défaut → le mode de l'hôte ; l'hôte du panneau n'est pas concerné par les défauts des assistants. Une fois votre identité vérifiée, vous pouvez en changer d'autres pendant quelques minutes sans nouvelle vérification. Révoquer le jeton d'un assistant efface ses réglages (ils sont gardés quand la connexion en un clic délivre un nouveau jeton).

### Comment exécuter une commande à heure fixe ? Et si personne n'est là pour l'approuver ?

Créez une tâche sur la page **Planification** : choisissez l'heure (cron à cinq champs, par exemple `30 3 * * *` pour 03:30 chaque jour), le fuseau horaire et les hôtes, puis écrivez une commande. Seul le propriétaire peut créer des tâches. À l'heure prévue, la commande est classée et auditée exactement comme une demande manuelle.

**Enregistrer, c'est approuver** :

- **Lecture seule (L0)** : enregistrez, elle s'exécute à l'heure.
- **Modifie l'hôte (L1, L2)** : vous vérifiez votre identité une fois à l'enregistrement ; elle s'exécute ensuite à l'heure sans approbation à chaque fois, et l'audit indique « Autorisée par approbation préalable » avec qui l'a approuvée et quand.
- **Interdite (L3)** : ne peut pas devenir une tâche planifiée.

L'approbation est liée au contenu : modifier l'heure, le fuseau, les hôtes ou la commande demande une nouvelle vérification, et l'approbation porte alors sur le contenu modifié. Renommer, désactiver ou activer ne demande aucune vérification. Vous pouvez **Révoquer l'approbation** sur la carte de la tâche ; chaque exécution crée alors une demande en attente d'approbation.

Une exécution est ignorée tant que la demande de la précédente n'est pas terminée ; les exécutions manquées pendant l'arrêt du panneau ne sont pas rejouées ; rien n'est déclenché pendant une pause de l'exécution.

« Exécutions récentes », sur la carte de la tâche, montre les 10 derniers résultats. Dépliez pour voir les 20 dernières exécutions : heure, durée, raison de l’échec et demande correspondante ; deux échecs d’affilée ou plus sont signalés. Pour essayer une tâche, utilisez « Exécuter maintenant » : la commande enregistrée est soumise comme une demande à votre nom, approuvée comme toute demande manuelle, sans effet sur la planification. Cela fonctionne aussi pour une tâche désactivée.

Une tâche, c'est une commande. Pour faire plusieurs choses, écrivez `a && b`, ou placez-les dans un script sur l'hôte et appelez-le (ce qui revient à faire aussi confiance à quiconque peut modifier ce script).

### Quelles opérations sont L3 ? L'IA bloque sur L3 à chaque installation de logiciel

Seules ces catégories sont L3, et l'exploitation courante n'en rencontre presque jamais :

- **Détruire le système** : `rm -rf /`, supprimer ou déplacer un répertoire système critique comme `/etc`, changer ses permissions de façon récursive.
- **Réécrire un disque** : `dd` vers un périphérique bloc, `mkfs`, `wipefs`, `fdisk`, `parted`.
- **Lire ou faire sortir des secrets** : clés privées SSH, `/etc/shadow`, clés privées de certificats, identifiants cloud, clés privées WireGuard.
- **Exécuter directement un contenu téléchargé** : `curl … | sh`, `bash <(curl …)`.
- **Fork bombs**.

Le cas le plus fréquent est l'exécution directe d'un contenu téléchargé, car beaucoup de commandes d'installation officielles sont écrites ainsi. En étapes séparées, ce n'est plus L3 : téléchargez d'abord dans un fichier avec `curl -fsSL -o /tmp/install.sh https://…` (L1), relisez-le avec `cat /tmp/install.sh` (L0), puis soumettez `sh /tmp/install.sh` (L1). Les instructions MCP le disent déjà à l'IA ; sur les hôtes en mode **Auto** ou **Accès complet**, ces étapes s'exécutent directement selon la politique.

## Connexion des hôtes

### Pourquoi un identifiant SSH ne peut-il pas utiliser root ?

Hostower détient « les clés de tous les hôtes » ; chaque hôte a donc besoin d'une barrière supplémentaire que Hostower lui-même ne peut pas ouvrir :

1. **Limiter les dégâts si le panneau est compromis** : si la base de données et la clé maîtresse fuient, un attaquant obtient les clés privées stockées par Hostower. Une clé root donne le contrôle total de l'hôte ; un compte restreint ne peut faire que ce que sudo autorise.
2. **La classification ne peut jamais être parfaite** : le moteur de risque doit analyser du shell, et il peut toujours exister un contournement auquel personne n'a pensé. Les restrictions sudo sont appliquées par le système de l'hôte lui-même — une seconde ligne de défense indépendante.
3. **Le terminal interactif n'est pas classifié commande par commande** : ouvrir un terminal nécessite une approbation L2 et la session est entièrement enregistrée, mais les commandes tapées à l'intérieur ne sont pas classifiées une à une. Connecté en root, tout est permis une fois l'approbation donnée.
4. **Bonnes pratiques d'exploitation** : beaucoup de systèmes interdisent par défaut les connexions SSH en root ; avec un compte dédié, le `auth.log` de l'hôte et le journal sudo montrent exactement ce qu'a fait Hostower.

C'est une règle stricte : le nom d'utilisateur `root` est refusé d'emblée.

### Mon nouveau serveur n'a qu'un mot de passe ou une clé root. Puis-je l'intégrer depuis le panneau ?

Oui. Dans **Ajouter un hôte**, choisissez **Intégrer un nouveau serveur avec root** dans **Connexion à l'hôte** et saisissez l'adresse et le mot de passe root (ou la clé privée). Hostower :

1. génère une nouvelle clé pour cet hôte et l'enregistre comme identifiant `ssh/<nom d'hôte>`, avec l'utilisateur `hostower` ;
2. ajoute l'hôte et soumet une demande d'intégration (risque élevé, L2) : création du compte `hostower`, installation de la clé publique, sudo sans mot de passe (vérifié d'abord avec `visudo`), ajout du nom d'hôte à `/etc/hosts`, et ajout du compte au groupe docker s'il existe ;
3. après votre vérification et votre approbation sur la page web, se connecte **une seule fois** avec l'identifiant root pour l'exécuter, puis se connecte ensuite en `hostower`.

Le mot de passe ou la clé root saisis ne servent qu'à cette demande : ils ne résident que dans la mémoire du panneau et sont supprimés une fois la demande exécutée, refusée ou non approuvée sous 10 minutes. Ils ne sont jamais écrits dans la base, les journaux ni l'audit (l'audit indique seulement qu'un identifiant à usage unique a servi, et s'il s'agissait d'un mot de passe ou d'une clé). Pour recommencer, saisissez-les à nouveau. La connexion SSH de root n'est pas modifiée ; à vous de décider s'il faut la désactiver.

### Comment créer un compte dédié pour Hostower ?

Sur l'hôte géré, en root :

```bash
useradd -m -s /bin/bash hostower
mkdir -p /home/hostower/.ssh
echo 'ssh-ed25519 AAAA… (clé publique)' >> /home/hostower/.ssh/authorized_keys
chown -R hostower:hostower /home/hostower/.ssh
chmod 700 /home/hostower/.ssh
chmod 600 /home/hostower/.ssh/authorized_keys
```

Configurez ensuite sudo (section suivante), puis ajoutez un identifiant SSH sous **Identifiants** dans Hostower : nom d'utilisateur `hostower`, et la clé privée qui correspond à la clé publique ci-dessus (tout le bloc de `-----BEGIN` à `-----END`).

### root peut déjà se connecter avec une clé. Le nouveau compte a-t-il besoin de sa propre clé ?

Oui. Les clés publiques sont propres à chaque compte : chaque compte ne fait confiance qu'aux clés de son propre `~/.ssh/authorized_keys`, et `/root/.ssh/authorized_keys` ne s'applique qu'à root.

Deux façons de faire :

- **Recommandé : générer une clé distincte pour Hostower.** Continuez à utiliser votre clé d'origine pour root ; cette clé privée reste chez vous et n'est jamais confiée à Hostower.

  ```bash
  ssh-keygen -t ed25519 -f hostower_key -N ""
  ```

  Mettez le contenu de `hostower_key.pub` dans le `authorized_keys` du compte hostower, et le contenu de `hostower_key` dans l'identifiant Hostower.
- **Rapide : copier les clés publiques de root.**

  ```bash
  cp /root/.ssh/authorized_keys /home/hostower/.ssh/
  ```

  La contrepartie : la même clé privée permet de se connecter à la fois en hostower et en root, si bien qu'une fuite depuis Hostower équivaut à une fuite de root. Si vous procédez ainsi, définissez `PermitRootLogin no` dans `/etc/ssh/sshd_config` et redémarrez sshd. Avant cela, assurez-vous de pouvoir vous connecter en hostower et passer root avec `sudo -i`, pour ne pas vous retrouver bloqué dehors.

### Je ne sais plus quelle clé publique correspond à ma clé privée

Retrouvez-la sur l'ordinateur qui détient la clé privée :

```bash
ssh-keygen -y -f fichier_cle_privee
```

### Erreur : `ssh: unable to authenticate, attempted methods [none publickey]`

La connexion réseau fonctionne, mais l'hôte n'accepte pas cette clé privée. Vérifiez, du plus courant au moins courant :

1. **La clé publique n'est pas dans le `authorized_keys` de ce compte.** Vérifiez avec `sudo cat /home/hostower/.ssh/authorized_keys` ; « No such file or directory » signifie qu'elle n'a jamais été ajoutée.
2. **Les permissions sont trop larges** : sshd ignore silencieusement ces clés. `.ssh` doit être en 700 et `authorized_keys` en 600, tous deux appartenant au compte.
3. **Mauvais nom d'utilisateur** : le nom d'utilisateur de l'identifiant doit être celui du compte qui détient la clé publique.
4. **La clé privée a été collée de façon incomplète** : la première ou la dernière ligne manque, ou des sauts de ligne ont été perdus.

Testez depuis votre propre ordinateur :

```bash
ssh -i fichier_cle_privee -o IdentitiesOnly=yes hostower@192.0.2.10
```

Si cela échoue aussi, lisez le journal de sshd sur l'hôte :

```bash
sudo journalctl -u ssh -u sshd -n 30 --no-pager
```

`bad ownership or modes` indique un problème de permissions ; `Invalid user`, un mauvais nom d'utilisateur. Si vous arrivez à vous connecter mais pas Hostower, collez de nouveau la clé privée dans **Identifiants**.

Une fois le problème corrigé, il n'y a rien d'autre à faire : Hostower se reconnecte automatiquement.

### Erreur : la clé de l'hôte ne correspond pas à celle de la première connexion

Hostower enregistre la clé d'un hôte lors de la première connexion et refuse de se connecter si elle change par la suite. Quelqu'un intercepte peut-être la connexion, ou l'hôte a peut-être été réinstallé. Une fois la réinstallation confirmée, effacez l'ancien enregistrement sur la machine qui exécute Hostower :

```bash
hostower hostkey forget web-1
```

### Après avoir supprimé un hôte, puis-je donner son nom à une autre machine ?

Oui. Quand vous supprimez un hôte depuis sa page de détail, tout ce qui est enregistré sous son nom est aussi effacé : la clé d'hôte SSH épinglée, l'état de la connexion par certificat SSH court, le mode d'approbation, le quota et les statistiques de trafic, l'alias, les enregistrements d'alertes, les adresses de panneau des applications, l'historique de supervision et les résultats de test de débit. Une nouvelle machine connectée sous le même nom repart de zéro : elle n'est pas refusée pour une clé différente et n'hérite pas des réglages de l'ancienne. L'historique des demandes et l'audit sont conservés (l'audit est en ajout seul), les entrées de l'ancienne machine portent donc toujours ce nom. Un hôte encore ciblé par des tâches planifiées ne peut pas être supprimé ; modifiez ou supprimez d'abord ces tâches pour qu'elles ne passent pas à la nouvelle machine.

### Comment donner à un hôte un nom d'affichage ?

À côté du titre, sur la page de détail de l'hôte, ouvrez « Alias », saisissez un nom (32 caractères au plus) et enregistrez : il s'applique aussitôt. On le modifie ou on le retire au même endroit. Les hôtes du fichier de configuration et la machine qui fait tourner le panneau peuvent aussi en avoir un.

- **Où l'alias s'affiche** : Aleph, les notifications, les réponses du bot Telegram et `hostower_host_alias` dans les métriques. Les notifications en attente d'approbation indiquent « alias (nom d'origine) », pour ne pas se tromper de machine.
- **Où le nom d'origine reste** : les approbations, les commandes, les terminaux, les modes d'approbation et l'audit du panneau. La vue d'ensemble, la liste des hôtes, le menu de changement d'hôte et le détail des demandes affichent l'alias en petit après le nom d'origine, et la recherche d'un hôte trouve aussi l'alias. Si une approbation demande de saisir le nom de l'hôte, c'est toujours le nom d'origine.
- Un hôte sans alias garde partout son nom d'origine. Dans les commandes au bot Telegram, les deux noms conviennent.
- Un alias ne peut pas être identique au nom ou à l'alias d'un autre hôte. La casse, les caractères pleine chasse et le type de tiret ne font pas de différence.

---

## sudo

### Le compte doit-il avoir sudo ? Comment le configurer ?

Installer des paquets, installer Docker et modifier le pare-feu nécessitent tous root. Un compte non root utilise `sudo -n` (sans mot de passe ; il n'attend jamais de mot de passe). Deux options :

**Option 1 : sudo sans mot de passe pour tout (le plus simple)**

```bash
echo 'hostower ALL=(ALL) NOPASSWD: ALL' > /etc/sudoers.d/hostower
chmod 440 /etc/sudoers.d/hostower
visudo -c
```

Lancez toujours `visudo -c` et vérifiez que `parsed OK` s'affiche : un fichier sudoers défectueux peut rendre sudo complètement inutilisable.

Ainsi configuré, le compte peut faire presque tout ce que peut faire root. La protection vient de Hostower lui-même : chaque modification est classifiée, approuvée par vous et auditée. Par rapport à une connexion directe en root, deux avantages demeurent : les connexions SSH en root peuvent être désactivées, et les journaux montrent quelles actions viennent de Hostower.

**Option 2 : n'autoriser que certaines commandes (liste blanche)**

Convient lorsque Hostower ne doit faire que quelques actions, par exemple :

```
hostower ALL=(root) NOPASSWD: /usr/bin/systemctl, /usr/bin/journalctl
```

Notez que des commandes comme `env`, `tee`, `docker` et `sh` permettent d'exécuter n'importe quoi ou d'écrire n'importe quel fichier ; les mettre sur la liste équivaut donc à l'option 1. Des fonctionnalités comme **Installer Docker** ont justement besoin de ces commandes : elles ne fonctionnent donc qu'avec l'option 1.

**Vérifier que cela fonctionne :**

```bash
su - hostower -c 'sudo -n true && echo ok'
```

### Les systèmes anciens affichent `you must have a tty`

Sur des systèmes anciens comme CentOS 7, le fichier sudoers peut contenir `Defaults requiretty`. Désactivez-le pour ce compte :

```bash
echo 'Defaults:hostower !requiretty' >> /etc/sudoers.d/hostower
visudo -c
```

---

## Docker et applications conteneurisées

### Comment activer le navigateur distant d’Aleph ? Hermes en a-t-il aussi besoin ?

1. À l’installation d’Aleph, sélectionnez **Activer le navigateur distant**. Pour une instance existante, ouvrez **Installées → Modifier les paramètres** et conservez la phrase secrète de chiffrement. Vérifiez l’aperçu, envoyez la demande et approuvez-la. L’hôte doit disposer de Linux avec les espaces de noms utilisateur et de Docker Compose v2. Le navigateur utilise au maximum 1,5 cœur et 1,5 Gio de mémoire.
2. Dans Aleph, ouvrez **Réglages → Identifiants → Comptes de publication**, ajoutez un compte Xiaohongshu ou Douyin, choisissez **Navigateur distant** et connectez-vous. Hostower connecte un navigateur distinct à chaque instance sans ouvrir de port supplémentaire. Confirmez le compte et le contenu avant la publication.
3. La désactivation conserve les données de connexion. Pour les supprimer, choisissez d’abord **Effacer la session distante**. Protégez les copies du volume `creator-profiles` lors des sauvegardes et migrations, car il contient les données de connexion.

Le navigateur intégré au conteneur Hermes démarre à la demande. Il fonctionne indépendamment de l’interface de discussion et ne partage aucune session de publication avec Aleph. Si l’outil est indisponible, vérifiez ses autorisations pour la plateforme concernée avec `docker exec -it <instance> hermes tools` sur l’hôte.

![Comment activer le navigateur distant d’Aleph ? Hermes en a-t-il aussi besoin ?](images/screenshots/en/aleph-browser.png)

### Comment autoriser un assistant Hermes à chercher des ressources dans Aleph ?

**Liaison bidirectionnelle dans Hostower.** Utilisez Aleph v0.35.0 et le modèle de conteneur Hermes `1.1.1-6`. Lorsque les deux conteneurs sont en cours d’exécution, connectez-vous en tant que propriétaire de Hostower. Prévoyez des instances distinctes pour chaque personne.

1. Ouvrez **Applications → Installées**. Choisissez **Lier Hermes** sous Aleph ou **Lier Aleph** sous Hermes. Recherchez un hôte, un alias ou un nom de conteneur. Les conteneurs du même hôte apparaissent en premier. Vérifiez le nom de l’hôte et de l’instance de chaque côté.
2. Vérifiez le mode de connexion et la clé API Hermes. Si aucune clé n’est sélectionnée ou si elle a changé, choisissez le secret d’application de cette instance. Dépliez les étapes pour vérifier le plan. Attendez la fin des réponses en cours, puis cliquez sur **Soumettre pour approbation**. Une fois la demande approuvée, les deux conteneurs seront recréés.
3. Dans Aleph, ouvrez **Recherche de téléchargements → Accès des assistants** et attribuez les droits à chaque assistant. Attendez une à deux minutes avant de lancer une recherche dans une nouvelle conversation. Pour dissocier les instances, révoquez d’abord les autorisations concernées dans Aleph. Ouvrez la liaison depuis l’une des deux instances, cliquez sur **Dissocier** et soumettez la demande pour approbation.

La liaison et la dissociation nécessitent une approbation L3. La soumission crée une demande en attente. Avant l’exécution, le propriétaire vérifie les deux instances et les étapes sur la page de la demande, saisit la confirmation et vérifie une seule fois son identité avec une clé d’accès ou un code à usage unique.

**Déjà associé ?** Mettez à jour le modèle de conteneur Hermes dans **Installées** pour conserver les associations et les autorisations. Pour une installation autonome, mettez à jour tout le répertoire du module indiqué ci-dessous, y compris `aleph-resources/SKILL.md`, puis redémarrez la passerelle. La compétence fournit uniquement des consignes et ne donne aucun droit de recherche ou de téléchargement.

Dans Aleph, ouvrez **Réglages → Bibliothèque de compétences → Rechercher et enregistrer**, puis sélectionnez l’instance Hermes et l’assistant. Si Aleph demande une mise à jour du module, mettez à jour le modèle de conteneur Hermes et actualisez la liste. Si la passerelle utilise encore l’ancien module, redémarrez-la lorsqu’elle est au repos.

**La compétence de recherche a sa propre version.** Le module fournit la version disponible et chaque assistant dispose de sa propre copie. La mise à jour conserve le mode d’installation.

- Les compétences installées automatiquement avec l’autorisation sont mises à jour lors de la reconnexion ou du test de connexion. La déconnexion supprime uniquement les installations automatiques non modifiées.
- Les compétences installées manuellement restent après la déconnexion et se mettent à jour manuellement. Après une désinstallation volontaire, seule une réinstallation manuelle les réactive.
- Le module préserve les fichiers personnels et les modifications locales. Il refuse les retours à une version antérieure et les remplacements de contenu à numéro de version identique.

**Pourquoi Aleph relance-t-il la recherche ?** Pour réutiliser un résultat, l’assistant doit avoir le droit d’enregistrer et transmettre le code de routage de cet échange lors de la recherche. Mettez à jour le module `aleph-link` vers `1.2.1` et la compétence de recherche de ressources vers `1.0.1`. Une nouvelle recherche reste nécessaire avec un accès limité à la recherche, un ancien client ou un résultat expiré. En cas de délégation, les droits de l’assistant chargé de la tâche s’appliquent.

**La demande n’apparaît pas dans la conversation ?** Avant de réessayer, vérifiez les **Téléchargements** dans Aleph. En cas de délégation, l’assistant chargé de l’enregistrement doit disposer de sa propre autorisation et renvoyer le code du tour en cours. Sans ce code ou si Aleph ne peut pas vérifier l’instance, traitez la demande dans Téléchargements.

**Une conversation suit encore les anciennes consignes ?** Si Hermes permet de recharger les instructions, l’agent concerné relira celles enregistrées dans Hostower au prochain message. L’historique est conservé. Si le rechargement échoue, enregistrez à nouveau. Sur les anciennes versions de Hermes, ouvrez une nouvelle conversation.

**Un avatar manque dans « Connexion directe à Hermes » ?** Vérifiez qu’Aleph dispose d’un jeton de conversation pour ce panneau Hostower, que les instances sont liées et qu’Hermes est en ligne. Actualisez la liste des assistants. Les liaisons existantes restent valides. L’assistant par défaut affiche le logo Hermes. Si Aleph ne peut pas identifier l’instance, il affiche un avatar local stable et ignore les assistants du même nom sur les autres instances.

**Quelle adresse utiliser ?**

- **Même hôte.** Les deux conteneurs utilisent un réseau Docker privé dédié. Lors d’une nouvelle installation, laissez l’adresse Aleph de confiance vide. Aucun nom de domaine n’est nécessaire.
- **Hôtes différents.** Hostower recherche d’abord un tunnel utilisable entre les hôtes. À défaut, configurez l’URL HTTPS publique d’Aleph. Hostower cherche sur l’hôte de Hermes un unique proxy inverse HTTPS pointant vers le port de l’API de cette instance.
- **Saisie manuelle.** Indiquez uniquement l’URL HTTPS de base de l’API Hermes, sans chemin, paramètres ni barre oblique finale. Aleph doit déjà disposer d’une connexion à cette instance Hermes. L’URL et la clé API doivent correspondre exactement à celles enregistrées pour cette connexion.

**Conserver le jumelage direct des anciennes versions.** Les réglages manuels existants sont conservés. Si Hermes fait déjà confiance à une autre adresse, vérifiez d’abord l’URL publique d’Aleph. Pour continuer à utiliser le jumelage direct, sélectionnez ou saisissez dans les paramètres du conteneur Hermes une adresse Aleph de confiance accessible depuis Hermes, par exemple `https://aleph.example.com`. Après approbation, les clients disposant de la clé API principale de cette instance peuvent gérer les droits des assistants pour cette adresse. Connectez Aleph à l’API Hermes, puis accordez les droits à chaque assistant. Effacer l’adresse désactive uniquement le jumelage direct. Révoquez les droits dans Aleph.

En cas de coupure pendant la configuration ou le changement de clé, réessayez depuis la même instance Aleph. Hermes conserve les réglages précédents jusqu’à la confirmation ou l’annulation par Aleph. La récupération préserve les autres réglages et s’arrête si vous modifiez l’entrée MCP gérée ou la variable de clé. Si un ancien profil partage la variable de l’assistant par défaut, reconnectez-le d’abord dans Hostower. Un enregistrement d’autorisation endommagé peut bloquer les autres assistants de cette instance jusqu’à sa réparation.

**Hermes installé séparément.** Sous Linux avec Hermes v1.1.1, copiez l’intégralité du [répertoire aleph-link](../internal/apps/aleph-link) dans `$HERMES_HOME/plugins/aleph-link`. Définissez `HERMES_ALEPH_URL=https://aleph.example.com` dans l’environnement de la passerelle avec votre adresse Aleph. Activez le serveur API avec authentification par clé, exécutez `hermes plugins enable aleph-link`, puis redémarrez la passerelle. Installez le module dans le profil par défaut uniquement. Attribuez à chaque instance son propre volume, sa propre clé API et une valeur unique et stable pour `HERMES_ALEPH_INSTANCE`, par exemple `hermes-a`. Cloner un volume jumelé copie aussi son identité et ses clés.

**Pourquoi la discussion fonctionne-t-elle sans que l’assistant prenne l’initiative ?** Configurez des identifiants de modèle propres à cet assistant. La vérification ne peut ni utiliser la connexion du profil par défaut ni lancer une commande pour obtenir une clé. Le modèle reçoit au plus huit messages récents, la personnalité de l’assistant et des extraits de la mémoire locale activée. Il peut choisir de garder le silence. La vérification n’utilise aucun outil et n’écrit rien dans les conversations ou la mémoire de Hermes.

Avec un jeton de discussion Hostower, seules les conversations individuelles avec un conteneur Hermes géré sont prises en charge. La sensibilité de l’hôte doit être inférieure à « élevée » et le niveau effectif du jeton sur cet hôte doit autoriser automatiquement les opérations L1 (automatique ou accès complet). Hostower conserve les vérifications et les résultats dans les requêtes et le journal d’audit. Lors de la mise à jour du conteneur, les réglages sont conservés si vous gardez le volume de données. Si vous supprimez puis recréez ce volume, sélectionnez de nouveau l’assistant et échangez un premier message.

**Jumelage via Hostower**

1. Dans les paramètres de recherche d’Aleph, créez une autorisation par assistant. **Recherche seule** limite l’accès aux recherches. **Sur confirmation** exige votre accord dans Aleph avant le téléchargement. **Enregistrement automatique** permet de télécharger directement dans un dossier autorisé. Prévoyez une instance Hermes par utilisateur, car les assistants d’un conteneur partagent son système de fichiers.
2. Dans Aleph v0.15.0 ou ultérieur, configurez le jeton de conversation Hostower. Choisissez **Ajouter un accès** pour sélectionner un assistant Hermes en ligne par hôte et instance ou **Nouveau bot** pour en créer un. L’instance et le profil distinguent les homonymes. Autorisez les fenêtres contextuelles et choisissez **Autoriser et jumeler**. Aleph émet la clé une fois que le propriétaire de Hostower a confirmé l’origine, l’assistant et les droits. Le propriétaire doit ensuite approuver la demande de connexion. Le jeton de conversation ne permet pas de l’approuver.

   Avec une ancienne version d’Aleph ou pour une configuration manuelle, ouvrez la liste des applications installées et sélectionnez **Connexions aux ressources** de Prowlarr et choisissez les conteneurs Aleph et Hermes par hôte. Vous pouvez aussi partir de **Connecter les ressources Aleph** dans Hermes. Sélectionnez l’assistant par défaut ou un profil. Pour un autre hôte, choisissez l’instance Aleph distante ou saisissez son URL HTTPS accessible se terminant par `/agent-resources`. Sélectionnez les droits accordés, enregistrez la clé de l’assistant, vérifiez l’aperçu et demandez l’approbation.
3. Après approbation, Hostower vérifie les droits et les outils et teste la connexion. Attendez la fin des réponses. Un profil se recharge seul. L’assistant par défaut relance toute l’instance. Sur le même hôte, Hostower utilise un réseau Docker interne dédié et rétablit la connexion lors des mises à niveau.

La vérification demande à la passerelle Hermes locale si l’assistant choisi est prêt, puis teste sa configuration et liste les outils. L’identifiant d’autorisation affiché correspond au test. La passerelle ne fournit pas celui de la session active. Une conversation existante peut conserver les anciens réglages. Si le jumelage est interrompu, vérifiez d’abord la demande. Pour changer de clé ou de mode, relancez le jumelage depuis l’autorisation existante dans Aleph. La nouvelle clé invalide la précédente. Conservez l’autorisation et testez la recherche dans une nouvelle conversation.

Avant de changer d’adresse ou de supprimer un assistant, révoquez l’accès dans Aleph, déconnectez l’assistant ici et supprimez séparément la clé d’application. En cas d’interruption, choisissez **Récupérer la configuration interrompue**.

### Adaptateur de recherche autonome

1. Dans le catalogue, sélectionnez **Adaptateur de recherche autonome**, puis l’hôte et l’instance Prowlarr. Indiquez la clé API. Aucun domaine n’est requis en local. Entre hôtes, configurez un proxy inverse HTTPS vers le port local (`127.0.0.1:8661` par défaut). Conservez `/agent-resources` et l’en-tête `Authorization`. Saisissez l’URL HTTPS sans chemin.
2. Ajoutez une autorisation en choisissant l’hôte, le conteneur Hermes et l’assistant. Les 32 autorisations possibles sont révocables séparément. Indexeurs, historique et quota sont partagés. Vérifiez l’aperçu et faites approuver l’installation. Depuis l’adaptateur, connectez Hermes et testez chaque assistant. Modifiez les autorisations dans les paramètres puis appliquez.
3. Chaque assistant reçoit sa propre clé. Révoquez les droits et appliquez avant de supprimer la connexion et la clé d’application. L’adaptateur utilise `-search-only` d’Aleph. Pour enregistrer dans Lumibox, relancez la recherche et faites votre choix dans Aleph complet avec le droit d’enregistrer.
4. Modifier les autorisations ne nécessite pas de redémarrage. L’adaptateur et Aleph complet utilisent la même connexion. Déconnectez-la avant de changer. Prévoyez une instance Hermes par utilisateur. Les deux services partagent un réseau. Si le contrôle échoue après le redémarrage d’un conteneur, redémarrez tout l’adaptateur depuis Hostower.

### L'installation d'une application échoue avec « cet hôte n'a pas Docker Compose v2 »

L'hôte n'a pas Docker, ou il a Docker sans le plugin `docker compose`. La boîte de dialogue d'installation d'application et la page Conteneurs vérifient désormais au préalable et, s'il manque quelque chose, affichent une note avec un bouton **Installer Docker**.

- Le bouton crée une demande (L1 ; quand le compte de connexion n'est pas root et installe avec sudo sans mot de passe, il est aussi ajouté au groupe docker, ce qui la rend L2, et Hostower se reconnecte automatiquement ensuite). Lors de l'approbation, vous voyez chaque commande assemblée pour cet hôte précis ; rien ne s'exécute avant votre approbation.
- Debian, Ubuntu, Raspbian, la famille CentOS (Rocky, AlmaLinux, RHEL) et Fedora installent depuis les dépôts officiels de Docker ; Alpine, Arch et openSUSE utilisent leurs propres dépôts. Aucun script n'est jamais téléchargé puis exécuté (`curl … | sh`).
- Si Docker est présent et que seul Compose manque, seul le plugin Compose est installé.
- Le compte doit être root ou disposer de sudo sans mot de passe (voir la section précédente) ; sinon, le bouton n'apparaît pas.
- Si le système n'est pas reconnu, installez Docker manuellement en suivant la documentation officielle de Docker.

### Après l'installation de Docker, la page Conteneurs affiche `permission denied … docker.sock`

Le compte de connexion n'est pas dans le groupe `docker`.

**Si le compte a sudo sans mot de passe, ajoutez-le depuis le panneau** : la page Conteneurs affiche un bouton **[Ajouter au groupe docker]**. Il crée une demande (`sudo -n usermod -aG docker <compte>`, L2, approuvée sur le web) ; une fois exécutée, Hostower se reconnecte automatiquement à l'hôte et le nouveau groupe prend effet aussitôt. Le groupe docker équivaut à root, mais un tel compte peut déjà tout exécuter en root : aucun pouvoir supplémentaire n'est accordé. Quand vous installez Docker depuis le panneau, un tel compte est ajouté au groupe docker en même temps et peut utiliser Docker tout de suite.

**Si le compte n'a pas sudo sans mot de passe**, Hostower ne l'ajoute pas : ce serait le panneau qui s'accorde plus de pouvoir, seule une personne sur l'hôte doit donc le faire.

1. Sur l'hôte, en root (vous pouvez copier la commande depuis la page Conteneurs) :

   ```bash
   usermod -aG docker hostower
   ```

2. De retour sur la page Conteneurs, cliquez sur **Reconnecter**.

Un nouveau groupe ne prend effet qu'après une nouvelle connexion. **Reconnecter** ferme la connexion de Hostower à cet hôte et se reconnecte une fois, sans redémarrer Hostower. Attention : les commandes en cours d'exécution sur cet hôte à ce moment-là sont interrompues.

L'hôte `local` en mode hôte fait exception : il s'exécute sous l'identité du processus Hostower lui-même, vous devez donc redémarrer Hostower.

### Pourquoi les conteneurs portent-ils des noms comme `3x-ui-3x-ui-1` ?

C'est le nommage par défaut de Docker Compose (projet-service-index), que produisaient les anciennes versions. Désormais, une application à service unique nomme son conteneur d'après l'instance ; une application à plusieurs services utilise « instance-service ».

Pour les applications déjà installées, modifiez une fois leurs paramètres ou mettez-les à jour sous **Installées** : le conteneur est recréé avec le nouveau nom ; les répertoires de données ne sont pas touchés. Si l'hôte possède déjà un conteneur du même nom que Hostower n'a pas créé, le déploiement signale un conflit de nom ; occupez-vous d'abord de ce conteneur.

### L'application est installée : où l'ouvrir ? Quels sont le compte et le mot de passe initiaux ?

Sous **Applications → Installées**, cliquez sur le bouton **Guide de démarrage** de la ligne concernée : vous y trouvez l'adresse d'accès (cliquable directement), des explications sur le compte initial et les quelques étapes suivantes. Si vous êtes sur la page Applications quand l'installation se termine, elle passe d'elle-même sur **Installées** et ouvre ce guide ; une fois la demande d'installation exécutée avec succès, la page de détail de la demande propose le même accès.

- Pour les applications dont le mot de passe initial peut être fixé à l'installation (mot de passe admin d'OpenList, clé maîtresse de LiteLLM, mots de passe des bases de données), le mot de passe est le secret d'application choisi lors de l'installation.
- Les applications où vous créez vous-même l'administrateur à la première ouverture (Uptime Kuma, Portainer, Open WebUI, New API, n8n) n'ont pas de compte initial ; ouvrez-les au plus vite après l'installation pour terminer l'inscription.
- Le nom d'utilisateur et le mot de passe initiaux de 3x-ui sont générés aléatoirement au premier démarrage et n'apparaissent qu'une seule fois, dans le journal du conteneur : dans le guide de démarrage, cliquez sur **Lire le nom d'utilisateur et le mot de passe initiaux**, et le panneau lit cette ligne au moyen d'une unique requête en lecture seule. Après une recréation du conteneur, le journal ne la contient plus ; dans ce cas, redéfinissez-les dans un terminal sur l'hôte avec la commande indiquée dans le guide.
- Lumibox n'a pas de mot de passe initial : au premier démarrage, il écrit dans le journal du conteneur un jeton d'initialisation à usage unique, qui devient invalide après un redémarrage. Le guide de démarrage le lit et l'affiche dès son ouverture ; ouvrez Lumibox et saisissez-le sur la page de création de l'administrateur. Si rien n'est trouvé ou si le jeton est refusé, redémarrez l'application dans **Installées** et rouvrez le guide.
- Aleph n'a pas non plus de mot de passe initial : au premier démarrage, il écrit un code d'initialisation dans le journal du conteneur. Le guide de démarrage le lit et l'affiche dès son ouverture ; saisissez-le sur la page de première configuration, puis définissez un mot de passe et associez une application d'authentification. Tant que la configuration n'est pas terminée, chaque redémarrage écrit un nouveau code. Sans **Adresse publique**, il n'accepte que `127.0.0.1` et `localhost` ; pour l'ouvrir par un domaine ou une IP, renseignez d'abord l'adresse publique dans **Modifier les paramètres**. Pour l'ouvrir à plusieurs adresses (par exemple une directe et une relayée par une autre machine), mettez les autres dans **Adresses alternatives** et ajoutez un site en proxy inverse pour chacune : elles doivent être en https et être des sous-domaines de l'adresse publique. Il faut se connecter une fois sur chaque adresse ; les passkeys fonctionnent sur toutes. Pour une personne qui ne gère pas de serveurs, réglez **Désactiver les hôtes** sur on : cet Aleph n'affiche aucun hôte et ne peut pas se connecter à Hostower, mais Hermes et OpenClaw peuvent toujours être activés par Hostower. Ne changez pas la phrase secrète de chiffrement choisie à l'installation, sinon les jetons et le secret d'authentification enregistrés ne pourront plus être déchiffrés.
- À la première ouverture de Prowlarr, n’importe qui peut définir le mot de passe. Limitez l’écoute à la boucle locale jusque-là. Lors de l’installation ou dans les paramètres, recherchez plusieurs instances Aleph par hôte, alias ou nom de conteneur. Pour les autres hôtes, cliquez sur **Choisir les conteneurs distants**.
  - Sur le même hôte, Prowlarr rejoint séparément le réseau de chaque instance. Utilisez `http://<nom de l’instance Prowlarr>:9696`. Pour les autres hôtes, Hostower mémorise uniquement la sélection. Utilisez un proxy inverse HTTPS accessible ou l’adresse et le port sur un réseau WireGuard ou Tailscale commun.
  - Dans chaque Aleph, sous **Réglages → Recherche de téléchargements**, enregistrez l’adresse et la clé API de Prowlarr (Settings → General). Les clients partagent les indexeurs, la clé et l’historique des recherches. Retirer une association laisse la clé valide. Déconnectez le client dans Aleph. Pour révoquer tout accès de ce client, changez la clé Prowlarr et mettez à jour les autres clients.
- Le nom d'utilisateur de qBittorrent est toujours `admin` et le mot de passe est le **Mot de passe de l'interface web** choisi à l'installation, réappliqué à chaque démarrage : pour le changer, choisissez un autre secret d'application dans **Modifier les paramètres** ; un mot de passe changé dans sa propre page est annulé au redémarrage. Pour l'utiliser depuis Lumibox sur le même hôte, saisissez le nom d'instance de Lumibox dans le formulaire d'installation ou dans **Modifier les paramètres** ; qBittorrent rejoint alors son réseau de conteneurs et partage son dossier de téléchargement hors ligne (la base de données et les clés de Lumibox restent inaccessibles). Dans Lumibox, sous **Settings → Offline download**, activez qBittorrent, saisissez `http://<nom d'instance de qBittorrent>:8080` comme Web UI URL, puis le nom d'utilisateur et le mot de passe. Les fichiers sont d'abord téléchargés sur le disque de cet hôte, puis transférés : gardez assez d'espace libre. Certains hébergeurs interdisent BitTorrent ; vérifiez d'abord leurs conditions.
- Si qBittorrent relié à Lumibox ne s'installe pas : un message demandant Docker 26 et Docker Compose 2.26 ou plus récents signifie qu'il faut d'abord mettre Docker à jour (les versions plus anciennes monteraient tout le volume de données de Lumibox, donc rien n'est installé ni modifié) ; un message disant que l'instance n'existe pas (没有应用实例) signifie que le nom d'instance est faux ou que Lumibox n'est pas sur cet hôte ; un message disant que le dossier partagé n'existe pas encore (还没有要共用的目录) signifie que Lumibox est trop ancien : mettez-le à jour, puis soumettez de nouveau. Après une restauration de Lumibox, redémarrez qBittorrent pour que les deux utilisent de nouveau le même dossier. Pour désinstaller Lumibox et supprimer ses données, désinstallez d'abord qBittorrent ou videz le nom d'instance Lumibox dans ses réglages : tant que qBittorrent monte le volume de Lumibox, ce volume ne peut pas être supprimé ; Hostower s'arrête alors et indique quel conteneur l'utilise.
- Par défaut, qBittorrent n'ouvre pas le port entrant BitTorrent ; les téléchargements fonctionnent sans. Pour aller plus vite, mettez **Ouvrir le port entrant BitTorrent** sur on dans **Modifier les paramètres** et autorisez TCP et UDP sur ce port dans le pare-feu (groupe de sécurité) du fournisseur cloud.
- OpenClaw (Docker) et Hermes Agent (Docker) n'ont pas de compte et utilisent le secret choisi à l'installation : pour OpenClaw, saisissez le jeton de la passerelle sous Gateway secret dans l'interface de contrôle ; pour Hermes Agent, la clé API est envoyée avec chaque appel à l'API ; mettez **Interface web** sur on à l'installation (ou plus tard dans **Installées** en modifiant ses réglages) pour avoir son interface web intégrée : utilisateur `admin`, mot de passe = le **Mot de passe de l'interface web** (ou la clé API si vous n'en avez pas défini), **Ouvrir le panneau** l'ouvre, et il faut se reconnecter après un redémarrage du conteneur. Par défaut, l'interface de contrôle d'OpenClaw n'accepte que les adresses locales : si elle n'écoute que sur 127.0.0.1, ouvrez d'abord un tunnel SSH et utilisez `http://localhost:<port>` ; pour l'ouvrir par un nom de domaine, ajoutez ce domaine à ses origines autorisées avec la commande donnée dans le guide de démarrage. Les deux demandent de configurer un modèle après l'installation : dans **Installées**, cliquez sur **Configurer la clé d’API et le modèle** pour choisir un fournisseur et saisir une clé API ; pour utiliser un abonnement (ChatGPT par exemple), cliquez sur **Connexion par abonnement** et suivez les indications dans le terminal. La clé API de Hermes Agent doit compter au moins 16 caractères, sinon l'API ne démarre pas.
- Hindsight ne demande ni compte distinct ni clé à recopier. Dans **Installées**, ouvrez **Plus → Mémoire** pour Hindsight, puis **Ajouter une personne** et **Connecter Hermes**. Parcourez les hôtes et rattachez un à un les conteneurs Hermes Agent (Docker) du catalogue. Chaque connexion redémarre l’instance sélectionnée. Les instances et profils d’une personne partagent sa mémoire et sa clé. Utilisez des instances Hermes distinctes pour isoler les mémoires des utilisateurs. Entre hôtes, passez par WireGuard ou Tailscale et gardez Hindsight privé.
  - Après une recréation du conteneur, Hostower vérifie le module existant. Si le SDK manque hors ligne, attendez que les sources officielles du module et des paquets soient accessibles. Dans **Mémoire**, cliquez sur **Reconnecter** et approuvez la réinstallation si nécessaire. Après une restauration ou une migration, suivez l’invite **Réparer** ou **Reconnecter**.
  - **Mémoire** n’affiche que les nombres et les dates. Les administrateurs de l’hôte peuvent lire toutes les mémoires. Protégez les sauvegardes qui contiennent les clés.

Si l'adresse ne s'ouvre pas, vérifiez d'abord si l'adresse d'écoute est `127.0.0.1` (accessible uniquement depuis l'hôte lui-même ; configurez un proxy inverse ou remplacez-la par `0.0.0.0` dans **Modifier les paramètres**), puis vérifiez que le pare-feu de l'hôte et le groupe de sécurité du fournisseur cloud autorisent ce port.

### **Ouvrir le panneau** ouvre une mauvaise adresse, ou l'application n'écoute que sur `127.0.0.1`

Les applications dotées d'un panneau web (OpenList, Lumibox, Aleph, Prowlarr, qBittorrent, 3x-ui, Uptime Kuma, Portainer, LiteLLM, Open WebUI, New API, n8n, OpenClaw (Docker)) ont un bouton **Ouvrir le panneau** sur leur ligne dans **Installées**. Par défaut, l'adresse est construite à partir de l'adresse d'écoute et du port actuels de l'instance : si vous les modifiez dans **Modifier les paramètres**, le bouton suit. Si un site ajouté par Hostower sur cet hôte sert de proxy inverse vers le port de l'application et qu'aucune adresse du panneau n'a été définie, le bouton ouvre l'adresse du site. Si l'adresse ne convient pas, cliquez sur l'icône de lien à côté pour définir une **Adresse du panneau** (seul le propriétaire peut la modifier ; elle est enregistrée uniquement dans Hostower, ne change rien sur l'hôte, et chaque modification est auditée) :

- **Directement sur l'hôte** : le port ou le chemin a été modifié dans l'application elle-même (par exemple le port et le chemin du panneau dans les « Réglages du panneau » de 3x-ui), ce que Hostower ne voit pas. Saisissez ici le nouveau port et le nouveau chemin.
- **Adresse complète** : l'application est derrière un proxy inverse, accessible par un nom de domaine, ou n'écoute que sur `127.0.0.1`. Saisissez l'adresse que le navigateur doit ouvrir, par exemple `https://panel.example.com/xui/`. Les sites de la page Réseau qui redirigent déjà vers ce port sont proposés et se remplissent d'un clic.
- **Par un tunnel SSH** : si vous ne voulez pas ouvrir le port vers l'extérieur, la page fournit une commande `ssh -N -L port-local:127.0.0.1:port-app utilisateur@hôte`. Lancez-la sur votre ordinateur, et le bouton ouvre `http://localhost:port-local/chemin`.

L'adresse du panneau ne peut contenir ni identifiant, ni mot de passe, ni rien après `?` ou `#` : aucun identifiant ne se retrouve jamais dans le lien du bouton.

### Comment faire sortir sur Internet les programmes d'un hôte via un autre (par exemple un proxy de sortie pour un stockage en ligne) ?

Dans **Applications → Catalogue**, installez **Proxy SOCKS5** sur l'hôte qui doit servir de sortie :

1. Choisissez comme adresse d'écoute l'adresse privée de cet hôte dans WireGuard ou Tailscale : seuls les hôtes de ce réseau pourront s'y connecter. Ne choisissez pas 0.0.0.0.
2. Gardez le nom d'utilisateur par défaut si vous voulez, et choisissez un secret d'application comme mot de passe. Il figure dans l'URL du proxy : mieux vaut n'utiliser que des lettres et des chiffres.
3. Après l'installation, cliquez sur **Guide de démarrage** sur sa ligne dans **Installées** pour voir l'URL complète du proxy, du type `socks5h://proxy:motdepasse@192.0.2.10:1080`, ainsi qu'une commande pour vérifier la connexion.
4. Saisissez cette URL dans le programme qui doit utiliser le proxy, par exemple le proxy de sortie des réglages de stockage de Lumibox.

Le proxy utilise une image construite par Hostower (`ghcr.io/tsienwan/hostower-socks5`) : il n'accepte que des connexions TCP avec nom d'utilisateur et mot de passe et refuse par défaut d'atteindre les adresses de bouclage ou privées. Les ports publiés par Docker contournent ufw : aucune règle de pare-feu supplémentaire n'est nécessaire pour une adresse de tunnel. Tout le trafic passant par le proxy est compté sur l'hôte de sortie ; surveillez la consommation si cet hôte a un quota de trafic.

### Comment laisser les agents IA d'un hôte utiliser des secrets sans les écrire dans des fichiers ?

Le catalogue d'applications propose la ligne de commande de trois gestionnaires de secrets :

- **1Password CLI (`op`)** et **Bitwarden Secrets Manager CLI (`bws`)** : destinés aux agents IA et aux scripts. Après l'installation, cliquez sur **Configurer le jeton d’accès** dans **Installées** et saisissez le jeton d'un compte de service 1Password ou d'un compte machine Bitwarden (enregistré comme secret d'application et écrit, à l'exécution seulement, dans un fichier de l'hôte lisible par le seul compte de connexion). Ensuite, `op read "op://coffre/élément/champ"` ou `bws secret get ID_DU_SECRET` lancé sur cet hôte renvoie la valeur sans connexion ; dites à l'agent de « récupérer les secrets avec cette commande, sans jamais les écrire dans un fichier ni les afficher ».
- **Bitwarden CLI (`bw`)** : lit et modifie votre propre coffre de mots de passe, et fonctionne aussi avec Vaultwarden. Il se déverrouille avec votre mot de passe principal : il convient à un usage personnel dans un terminal, pas à un usage sans surveillance.

Tout programme exécuté sous le même compte sur cet hôte peut utiliser le jeton et lire tout ce qu'il permet de voir. Ne donnez au compte de service (compte machine) que les coffres (projets) nécessaires, en lecture seule, et révoquez-le dans 1Password ou Bitwarden quand vous ne l'utilisez plus. `op` et `bws` sont publiés sous forme de fichiers zip : l'hôte doit disposer de `unzip`.

### Que signifient « Restreint » et « Injoignable » sur la page « Environnement » ?

**Environnement**, sur la page de l'hôte, et **Applications → Environnement** envoient depuis cet hôte une série de requêtes en lecture seule et observent la réponse de chaque service :

- **Région et contrôle des risques des services d'IA** : la région dans laquelle ChatGPT, Claude et Google (d'après la région attribuée par YouTube) placent cet hôte, et si cette région fait partie des zones habituellement desservies ; si la version web de ChatGPT exige une vérification humaine et si la recherche Google considère l'adresse comme du trafic inhabituel ; si la localisation donnée par la base d'informations IP concorde avec la région perçue par les services d'IA (en cas de discordance, l'hôte est souvent traité comme situé dans une région non prise en charge).
- **API de grands modèles** (OpenAI, Anthropic, Google Gemini, xAI, DeepSeek) : la requête est envoyée sans clé. Une réponse « clé manquante » donne **Disponible** : il suffit de renseigner une clé pour l'appeler. Un refus motivé par le pays ou la région de la sortie donne **Restreint** : utilisez un hôte situé dans une autre région, ou passez par une passerelle telle que LiteLLM ou New API.
- **Sites web et streaming** (Google, YouTube, Netflix, Disney+, TikTok, Facebook, X, la version web de ChatGPT, etc.) : **Disponible** si le site s'ouvre normalement ; **Restreint** s'il refuse la requête ou renvoie vers une page « service non disponible dans votre région ». Pour YouTube et Netflix, la région attribuée est également affichée ; Netflix est évalué avec un titre qui n'est pas une production originale, et « Productions originales uniquement » signifie que le catalogue de cette région n'est pas ouvert à cette adresse.
- **Injoignable** : aucune connexion établie en 8 secondes ; le réseau la bloque peut-être, ou l'hôte n'a pas `curl`.
- **Incertain** : la connexion a abouti, mais la réponse ne correspond à aucun des cas ci-dessus ; impossible de conclure.

Seule la manière dont chaque service répond est examinée ici ; aucune connexion à un compte n'est effectuée. Les versions web et les connexions par abonnement de chaque fournisseur ont leurs propres règles de région et de contrôle des risques : ni une API disponible ni un site qui s'ouvre ne garantissent qu'un compte fonctionnera. La même page liste aussi les outils IA en ligne de commande installés sur l'hôte (Claude Code, Codex CLI, Gemini CLI, etc.) et les environnements d'exécution ; les versions sont lues dans les répertoires d'installation, ces programmes ne sont jamais exécutés.

### Que sont le type et le score de risque dans « IP de sortie » ? Sont-ils fiables ?

Les sites web voient l'adresse de sortie de l'hôte. Son type et ses éventuels antécédents déterminent si vous serez restreint et si vous devrez souvent passer une vérification humaine :

- **Type** : centre de données, connexion résidentielle, ligne d'entreprise, réseau mobile, etc. Un VPS a en général une adresse de centre de données ; les services de streaming n'y donnent souvent accès qu'aux productions originales, et les connexions par abonnement aux services d'IA déclenchent plus facilement le contrôle des risques.
- **Marquage proxy** : indique si la base d'informations l'a signalée comme sortie de proxy ou de VPN.
- **Score de risque** : de 0 à 100 ; plus il est élevé, plus cette adresse ou sa plage réseau compte de signalements d'abus. En dessous de 33, il est considéré comme faible ; au-dessus de 66, comme élevé.
- S'y ajoutent l'opérateur (ASN), la localisation et le passage éventuel par Cloudflare WARP.
- IPv4 et IPv6 sont vérifiés et affichés séparément : sur un hôte doté d'IPv6, de nombreux sites passent en priorité par IPv6, et les deux sorties peuvent différer par leur appartenance et leur réputation.

Ces informations sont obtenues par l'hôte lui-même, qui interroge une base publique d'informations IP (proxycheck.io) sur sa propre adresse de sortie ; elles ne sont données qu'à titre indicatif : les conclusions peuvent varier d'une base à l'autre, et le contrôle des risques des sites ne repose pas uniquement sur elles. Si rien n'est trouvé, « Introuvable » s'affiche, sans incidence sur les autres vérifications.

### Qu'est-ce que « Assistants » ? Les assistants risquent-ils de modifier mes hôtes n'importe comment ?

Sur la page « Assistants », « Conversations » permet de confier du travail à Claude Code, Codex CLI, Antigravity CLI, OpenClaw ou Hermes Agent sur vos hôtes comme dans une messagerie : écrivez ce que vous voulez (par exemple « vérifier la configuration de nginx et les journaux d'erreurs récents »), la réponse s'affiche dans la même conversation et vous pouvez poursuivre. Vous pouvez aussi donner la même tâche aux assistants de plusieurs hôtes ; chacun ne travaille que sur son propre hôte. Leurs réponses s'affichent côte à côte, et vous pouvez charger l'un d'eux d'en faire la synthèse.

- Chaque message est une requête, évaluée et journalisée comme d'habitude : en L1, elle démarre par défaut dès l'envoi ; en L2, elle ne s'exécute qu'après avoir cliqué sur « Approuver » dans la conversation et vérifié votre identité. Pour voir la commande réelle, la sortie complète et le niveau de risque, cliquez sur « Détails » dans la rangée de petites icônes sous une réponse (sur ordinateur, survolez une réponse plus ancienne pour les afficher).
- Pour voir comment il a procédé, dépliez la ligne « Réflexion · Appels d'outils » au-dessus d'une réponse. Elle présente dans l'ordre la réflexion, ce que l'assistant a dit en cours de route et chaque outil utilisé ; dépliez un outil pour voir ses paramètres et son résultat. Pendant l'exécution, cette ligne indique ce qu'il est en train de faire. Elle est repliée par défaut. Le niveau de détail dépend de l'assistant : Claude Code et Codex donnent un résumé de leur réflexion, parfois absent quand elle a été brève ; celle de Hermes Agent apparaît une fois le travail terminé ; Antigravity ne montre que les outils ; OpenClaw indique seulement lesquels il a utilisés.
- Vous pouvez cliquer sur « Arrêter » à droite du champ de saisie pendant une réponse, que l'assistant attende le modèle, écrive ou exécute une commande. Une édition conteneur se termine en quelques secondes avec la commande en cours et ne consomme plus votre quota de modèle ; il en va de même quand une demande dépasse son délai ou que vous suspendez toutes les exécutions. Ce qui est déjà fait n'est pas annulé. Vous pouvez poursuivre aussitôt : il sait que la dernière réponse est restée inachevée. Un assistant installé directement sur un hôte s'arrête aussi tout de suite, mais certaines commandes qu'il a lancées à part peuvent aller jusqu'à leur terme. Si l'OpenSSH de l'hôte est antérieur à la version 7.9 (celui de CentOS 7 ou d'Ubuntu 18.04, par exemple), l'assistant ne s'arrête qu'au prochain texte qu'il affiche.
- La liste est classée par interlocuteur : une ligne par assistant. Ouvrez-la pour reprendre où vous en étiez, ou commencez un nouveau sujet pour autre chose. Pour en réunir plusieurs, choisissez « + » puis « Nouveau groupe » : tous répondent à ce que vous dites, et `@` suivi d'un nom ne fait répondre que celui-là. Vous pouvez donner un nom au groupe et le changer plus tard en haut à droite, dans « Plus → Nom et membres du groupe » ; sans nom, il affiche ses membres.
- Les conversations sont enregistrées dans le panneau et visibles de vous seul ; vous les retrouvez après un rechargement ou sur un autre appareil. Quand vous poursuivez, la conversation précédente est transmise à l'assistant (seulement la partie la plus récente si elle est longue). Supprimer une conversation n'efface que l'historique ; les requêtes et l'audit restent.
- Sous le champ de saisie, vous pouvez choisir un modèle et un effort de réflexion. Ce choix ne vaut que pour les messages suivants de cette conversation et ne modifie pas les réglages de l'assistant ; sans choix, c'est son propre réglage qui s'applique. Votre dernier choix pour chaque type d'assistant est mémorisé dans ce navigateur. Les modèles et niveaux proposés viennent de l'assistant lui-même. Ils sont lus à la première ouverture (une requête en lecture seule, approuvée et auditée comme d'habitude), puis après une demi-journée, après un changement de sa configuration dans le panneau, ou s'il n'était pas connecté la dernière fois ; vous pouvez aussi les actualiser en haut à droite. Les modèles sont regroupés par fournisseur, avec le mode de connexion : clé API ou abonnement. Un fournisseur dont la connexion a expiré ne peut pas être choisi ; reconnectez-vous, puis actualisez. Chaque modèle indique les niveaux qu'il accepte, et les autres ne sont pas proposés. Claude Code ne peut pas lister ses modèles : vous voyez ceux qu'Anthropic propose actuellement, et si votre abonnement n'en inclut pas un, la réponse affiche l'erreur de Claude Code. Si vous interrogez plusieurs assistants du même type, seuls les modèles que tous peuvent utiliser sont listés ; avec des types différents, chacun utilise son propre modèle.
- Quand une réponse mentionne le chemin d'un fichier, les images s'affichent directement sous la réponse ; les fichiers PDF, Word, Excel, PowerPoint, CSV et Markdown apparaissent sous forme de cartes à ouvrir dans la page ou à télécharger. Les fichiers d'une édition conteneur sont pris dans son conteneur. Ils sont relus sur l'hôte à chaque fois, 20 Mo au plus par fichier, et chaque lecture est inscrite dans l'audit ; un fichier que l'assistant a supprimé entre-temps est signalé comme inexistant, téléchargez donc ce que vous voulez garder. Seuls les chemins écrits dans la réponse sont reconnus, et les clés privées et fichiers d'identifiants restent illisibles.
- En haut à droite, « Plus → Rechercher dans la conversation » cherche dans la conversation ouverte ; le champ en haut à gauche cherche dans toutes. « Bibliothèque » rassemble les images et documents qu'un assistant vous a remis, avec la date de chacun, et les ouvre sur place.
- Lecture seule par défaut : l'assistant peut consulter mais ne rien modifier, et toute demande d'exécuter une commande est refusée. Choisir la permission « Peut modifier » n'autorise que les modifications dans le répertoire de travail (acceptEdits pour Claude Code, le bac à sable workspace-write pour Codex, accept-edits pour Antigravity CLI). Pour Antigravity CLI, la lecture seule correspond à son mode plan : d'après sa documentation, il enquête avec des outils en lecture seule et propose un plan ; c'est sa propre convention, pas un bac à sable imposé. OpenClaw n'a pas de confirmation de permissions qui lui soit propre ; il est donc limité par des réglages qui ne valent que pour cette exécution : l'exécution de commandes est désactivée en bloc, les outils de fichiers sont confinés au répertoire de travail et, par défaut, les outils d'écriture de fichiers sont désactivés eux aussi. Hermes Agent n'a pas de mode lecture seule (ses outils de fichiers lisent et écrivent sans distinction et ne peuvent pas être confinés au répertoire de travail) : il reçoit des outils pour lire et écrire des fichiers et faire des recherches en ligne, pas de terminal, et ces tâches exigent toujours une approbation L2.
- La page ne propose aucun interrupteur pour contourner les demandes d'autorisation ou le bac à sable ; ce type de commande saisi à la main (par exemple `--dangerously-skip-permissions` ou `--yolo`) est classé à haut risque (L2).
- L'assistant doit d'abord être installé et configuré (clé d'API ou connexion par abonnement) depuis le catalogue d'applications. Les hôtes où il manque sont signalés.

La carte de collaboration, en haut de la page, montre en direct ce que la tour envoie à chaque hôte (les couleurs distinguent les tâches Agent, la distribution de fichiers, l'installation d'applications et les autres commandes), quel assistant est en train de réfléchir et par quelle instance LiteLLM / New API chaque assistant appelle les modèles. Lorsque l'option système « Réduire les animations » est activée, les animations de la carte s'arrêtent.

### Comment fonctionnent l'agent principal et l'équipe d'assistants ? Le panneau récupère-t-il la mémoire de chaque assistant ?

Créez un bot sur la page « Assistants » : s'il n'y a pas encore d'agent principal, il le devient par défaut. Vous écrivez son nom, sa description et ses consignes, modifiables à tout moment, et vous lui dites simplement ce qu'il faut faire. Pour confier ce rôle à un existant, cliquez sur « Agent principal » en haut à droite de « Équipe » et choisissez un bot ou un assistant de vos hôtes ; pour un assistant hors des hôtes gérés (sur votre propre ordinateur, par exemple), choisissez son jeton MCP.

Dans « Équipe » de la page « Assistants », enregistrez une fiche pour chaque assistant de vos hôtes : nom, mission, rôle (général, développement, revue, questions ; les deux derniers sont toujours en lecture seule), répertoire de travail et consignes permanentes. L'agent principal s'en sert pour décider à qui confier chaque tâche.

- L'agent principal dispose de quatre outils MCP supplémentaires : lister les assistants, voir l'aperçu d'un hôte (ressources, applications installées et ports, réseau ; ni identifiants ni contenu de fichiers), confier une tâche à un assistant et suivre les tâches confiées. Si aucun assistant ne convient, il fait le travail lui-même.
- Une tâche confiée est le même type de commande que celles envoyées depuis « Conversations » sur la page : évaluée comme d'habitude et journalisée ; l'attente de votre approbation dépend du niveau de l'agent principal. Elle n'obtient jamais plus de droits que le rôle de l'assistant cible. Au plus 3 à la fois et 20 par heure.
- Quand vous changez d'agent principal, l'ancien perd aussitôt ces outils ; l'historique appartient à la « place » d'agent principal, le nouveau voit donc les tâches et résultats précédents. Révoquer son jeton retire aussi l'agent principal. Quand vous passez à un bot, le panneau le connecte d'abord à Hostower (une demande ordinaire, environ une demi-minute) et ne change qu'ensuite ; en cas d'échec, rien ne change et l'agent principal actuel reste en place.
- La mémoire reste chez chaque assistant (par exemple `~/.claude/CLAUDE.md` pour Claude Code, `~/.codex/AGENTS.md` pour Codex). « Mémoire » sur une fiche affiche ces fichiers en lecture seule ; le panneau ne les copie ni ne les fusionne. Lors d'un changement, demandez à l'ancien assistant de rédiger une passation, relisez-la et donnez-la au nouvel assistant pour qu'il l'enregistre avec sa propre mémoire ; identifiants et conversations ne sont pas transférés.
- Pour une nouvelle conversation dans « Conversations », choisissez d'abord à qui la confier, puis écrivez quoi faire. Par défaut, la tâche va à l'agent principal, qui s'en charge lui-même ou utilise les outils ci-dessus pour la répartir entre les bons assistants, puis résume le tout en une réponse. Choisissez des assistants précis pour ne l'envoyer qu'à eux (plusieurs choix possibles ; les assistants enregistrés affichent le nom de leur fiche). L'agent principal peut aussi être choisi avec d'autres : chacun fait alors la même tâche de son côté. Le répertoire de travail est par défaut celui de la fiche.
- Quand un bot est l'agent principal, le panneau lui donne son propre jeton MCP et le retire au changement. Un assistant installé sur un hôte doit d'abord être connecté à Hostower (« Connecter à Hostower » dans « Applications → Installées »). Si vous faites de la version conteneur de Hermes elle-même l'agent principal, redémarrez-la une fois pour qu'elle voie les outils d'attribution des tâches ; ce n'est pas nécessaire pour les bots. Un agent principal hors des hôtes gérés ne peut recevoir d'instructions que là où il tourne.
- Tant qu'aucun agent principal n'est désigné, « Conversations » vous demande d'en choisir un. Si la version conteneur de Hermes est installée, le panneau vous guide pour créer un bot ; sinon, il recommande un assistant existant : d'abord ceux déjà connectés à MCP, puis selon le type d'assistant et la marge de CPU et de mémoire de l'hôte. La recommandation n'est qu'une suggestion ; la désignation exige toujours la vérification sur place du propriétaire.
- Les éditions conteneur de Hermes Agent et d'OpenClaw peuvent aussi recevoir des tâches : elles s'exécutent via `docker exec` dans leur conteneur, n'accèdent pas aux fichiers de l'hôte et n'ont pas besoin de répertoire de travail.
- Les entrées IA, chat et MCP ne peuvent ni choisir l'agent principal ni modifier les fiches ou les niveaux ; seul le propriétaire le peut, sur la page web, après vérification sur place.

### Peut-on créer plusieurs bots dans un même Hermes, chacun avec son rôle ?

Oui. Dans **Assistants → Équipe**, cliquez sur **Nouveau bot** : donnez-lui un nom, choisissez son apparence, puis décrivez son caractère, ce dont il s'occupe et ce qu'il doit d'abord vous demander. L'un peut rédiger des publications, un autre suivre les actions qui vous intéressent, un autre aider au quotidien. Le panneau ne fournit aucun bot : vous créez ceux dont vous avez besoin. Les consignes peuvent rester vides ; dites-lui simplement ce que vous attendez dans la conversation, il s'en souviendra.

- Chaque bot a ses propres consignes, sa mémoire, ses conversations et ses compétences, et vous lui parlez séparément dans **Conversations**. Vous pouvez lui choisir un modèle et un effort de réflexion ; sinon, il utilise ceux de Hermes.
- Si vous avez un agent principal, il voit le nom et la description des bots, leur confie les tâches qui leur conviennent et vous fait la synthèse. Un bot peut aussi être l'agent principal ; les autres bots du même Hermes peuvent lire son jeton : installez un second Hermes pour les séparer. L'agent principal ne peut pas être supprimé directement : désignez-en d'abord un autre.
- Une fois des bots créés, Hermes lui-même n'occupe plus de ligne dans la liste des conversations tant que vous n'avez pas discuté avec lui. Pour lui parler directement, cherchez son nom dans la liste des conversations.
- Les bots d'un même Hermes se connaissent. Si vous évoquez un sujet qu'un autre suit, le bot l'interroge de lui-même et vous donne le résultat ; la ligne au-dessus de la réponse indique qui il a consulté. L'échange reste dans le conteneur de ce Hermes, sans approbation et sans accès à l'hôte, mais chaque question utilise le modèle une fois de plus. Pour les assistants d'un autre hôte ou d'un autre Hermes, c'est l'agent principal qui répartit le travail.
- Vous pouvez confier un travail planifié à un bot : dans sa conversation, ouvrez **Plus → Travail planifié**, écrivez quoi faire et quand ; le résultat arrive dans la conversation comme un message. Vous vérifiez votre identité à l'enregistrement, qui vaut approbation ; toute modification demande une nouvelle vérification. Une fois le bot supprimé, son travail planifié ne s'exécute plus.
- Créer ou modifier un bot est une demande ordinaire (L1) ; la création prend en général moins de vingt secondes. Le supprimer efface aussi définitivement sa mémoire, ses conversations et ses compétences : c'est donc approuvé comme opération à haut risque (L2). Dans le panneau, seul le propriétaire peut le faire, après vérification sur place. Une application que vous avez connectée (Aleph, par exemple) peut aussi créer et modifier des bots ; son mode d'approbation décide si cela attend votre accord. Elle ne peut pas en supprimer.
- Les bots vivent dans l'édition conteneur de Hermes Agent et n'accèdent pas aux fichiers de l'hôte ; l'édition script n'est pas prise en charge. Les bots d'un même Hermes rangent leurs données séparément mais ne sont pas isolés les uns des autres ; pour une vraie séparation, installez un autre Hermes. Ils utilisent la connexion, les clés API et le quota de ce Hermes, qu'ils se partagent donc.
- Quand vous modifiez les réglages de ce Hermes dans le panneau, ses bots suivent. Si vous changez le modèle de Hermes dans un terminal, les bots sans modèle propre ne changent qu'après avoir ouvert leurs réglages et enregistré à nouveau.
- Seuls les bots créés dans le panneau apparaissent ici. Les profils que vous avez créés vous-même avec `hermes profile` ne sont ni listés ni modifiés.

### Peut-on passer automatiquement à un autre modèle quand l'un est limité ou à court de quota ?

Hermes Agent sait le faire. Donnez-lui quelques modèles de secours (3 au plus) : si le modèle par défaut est limité, à court de quota, en erreur, injoignable, déconnecté ou n'existe plus, Hermes passe de lui-même au suivant de la liste ; le message d'après réessaie d'abord le modèle par défaut.

- Pour Hermes lui-même : sous **Applications → Installées**, ouvrez **Plus d'actions → Configurer la clé d'API et le modèle** sur la ligne concernée, choisissez dans **Modèles de secours** et mettez-les dans l'ordre. Les bots sans réglage à eux changent aussi.
- Pour un bot : ouvrez ses réglages (c'est aussi proposé à la création). **Modèles de secours** offre trois choix : Comme Hermes, Choisir, Aucun. Chaque bot a les siens, sans effet sur les autres.
- Vous ne pouvez choisir que des modèles utilisables par ce Hermes en ce moment, et pas le modèle par défaut lui-même. Préférez un autre fournisseur : si c'est le même que celui du modèle par défaut, une panne chez lui peut toucher les deux. La page le signale sans vous en empêcher.
- Vous êtes prévenu : sous la réponse, il est écrit quel modèle de secours a répondu et pourquoi le modèle choisi n'a pas servi (limite, erreur, injoignable, etc. ; si Hermes n'a pas noté la raison, seul le modèle est indiqué). Une erreur n'apparaît que si les modèles de secours échouent eux aussi.
- Ceux ajoutés dans un terminal avec `hermes fallback add` sont reconnus : relisez les modèles disponibles et ils s'affichent. Les entrées que vous ne touchez pas restent telles quelles : l'adresse, la clé et les autres réglages sont conservés, et jamais affichés dans le panneau. Les modèles dont le nom contient des espaces, des caractères chinois, etc. ne se modifient pas dans le panneau : il indique seulement combien il y en a, et eux aussi restent tels quels.
- Seul le propriétaire peut les modifier, après vérification sur place. C'est une demande ordinaire (L1) ; la demande et le journal d'audit indiquent les nouveaux modèles de secours. Une application que vous avez connectée (Aleph, par exemple) peut aussi modifier ceux d'un bot ; son mode d'approbation décide si cela attend votre accord. Ceux de Hermes lui-même ne se modifient qu'ici. MCP et les bots de messagerie ne peuvent modifier ni les uns ni les autres.

### L'installation de Hermes Agent échoue en signalant que libatomic est absent ?

Le Node.js fourni avec Hermes Agent a besoin de la bibliothèque d'exécution `libatomic` du système, souvent absente des images système minimales. Le script d'installation tente de l'installer avec sudo ; si le compte de connexion n'a pas de sudo sans mot de passe, cela échoue et l'installation aussi, avec une indication de Hostower en tête de la sortie. Installez la bibliothèque en tant que root (`apt-get install -y libatomic1` sur Debian et Ubuntu), puis relancez l'installation depuis le catalogue d'applications.

L'outil est installé avec le script d'installation de l'amont (figé sur la version du catalogue et vérifié avant exécution), apporte son propre Python et Node.js, occupe environ 2,6 Go, et la première installation prend quelques minutes. La désinstallation conserve la configuration et les données de `~/.hermes`.

### Comment connecter Claude Code ou Codex à Hostower via MCP ? L'IA peut-elle approuver ses propres demandes ?

Hermes Agent, OpenClaw (éditions script et conteneur), Claude Code et Codex installés par le panneau n'ont rien à configurer à la main : dans **Applications → Installées**, ouvrez **Plus d’actions → Connecter à Hostower** sur l'instance, choisissez la validité du jeton, vérifiez votre identité et soumettez. Le panneau délivre un jeton nommé `hôte.instance` (jamais affiché, gardé dans le stockage d'identifiants du panneau) et soumet une demande ordinaire : elle écrit l'adresse d'accès dans la configuration de l'assistant, écrit le jeton par l'entrée standard dans un fichier lisible seulement par le compte de connexion, puis essaie une fois la connexion. La demande est classée et attend votre approbation comme d'habitude ; les commandes et l'audit ne contiennent qu'une référence au jeton. La même fenêtre permet de reconnecter (nouveau jeton) ou de déconnecter (révocation immédiate du jeton, puis une demande qui retire la configuration). Pour Claude Code, l'entrée va dans la configuration utilisateur `~/.claude.json` ; les éditions conteneur sont redémarrées une fois après la connexion ou la déconnexion. Les assistants installés par vous-même se configurent comme ci-dessous.

1. Émettez un jeton dans « Paramètres → Sécurité → Accès MCP » (un par assistant ; son nom apparaît dans les demandes et dans l'audit). Le jeton n'est affiché qu'une fois : enregistrez-le.
2. Configurez l'assistant avec ce jeton. La page des paramètres donne des exemples avec votre adresse déjà remplie :
   - Claude Code : `claude mcp add --transport http hostower https://hostower.example.com/mcp --header "Authorization: Bearer <jeton>"`
   - Codex : ajoutez à `~/.codex/config.toml`
     ```toml
     [mcp_servers.hostower]
     url = "https://hostower.example.com/mcp"
     bearer_token_env_var = "HOSTOWER_MCP_TOKEN"
     ```

     puis placez le jeton dans la variable d'environnement `HOSTOWER_MCP_TOKEN` avant de lancer Codex.
   - OpenClaw : `openclaw mcp set hostower '{"url":"https://hostower.example.com/mcp","transport":"streamable-http","headers":{"Authorization":"Bearer ${HOSTOWER_MCP_TOKEN}"}}'`, puis placez `HOSTOWER_MCP_TOKEN=<jeton>` dans `~/.openclaw/.env`.
   - Hermes Agent : ajoutez à `~/.hermes/config.yaml`
     ```yaml
     mcp_servers:
       hostower:
         url: "https://hostower.example.com/mcp"
         headers:
           Authorization: "Bearer ${HOSTOWER_MCP_TOKEN}"
     ```

     puis placez `HOSTOWER_MCP_TOKEN=<jeton>` dans `~/.hermes/.env`.
3. Demandez ensuite simplement à l'assistant « regarde le disque de web-1 » ou « redémarre nginx sur web-1 ».

Les commandes soumises par l'assistant sont classées comme d'habitude : celles en lecture seule (L0) s'exécutent aussitôt et le résultat revient à l'assistant ; les autres deviennent des demandes qui attendent votre approbation dans « Approbations », pendant que l'assistant attend le résultat avec `get_request` ; Quand un hôte est en « Auto » ou « Accès complet », le L1 (et le L2 en « Accès complet ») s'exécute directement par politique, sans votre approbation (à régler dans « Paramètres → Sécurité → Modes d'approbation des hôtes ») ; seul le propriétaire peut approuver le L3, après vérification sur la page web. L'assistant n'a aucun outil pour approuver, ouvrir un terminal, lire ou écrire des fichiers ou modifier les paramètres, et ne voit pas les demandes soumises par d'autres. Dans le détail des demandes et dans l'audit, l'initiateur est le nom du jeton et l'entrée est `mcp`.

- L'assistant doit tourner à un endroit qui peut joindre l'adresse de Hostower : si le panneau n'est accessible qu'en local ou sur votre réseau interne, l'assistant doit l'être aussi.
- Le certificat de l'adresse d'accès doit être reconnu par l'assistant. Un certificat auto-signé accepté d'un clic dans le navigateur (par exemple `tls internal` de Caddy, ou un certificat émis pour une seule IP) est refusé par l'assistant, ce qui se traduit par un échec de connexion ou d'initialisation. Donnez un nom de domaine à l'adresse d'accès avec un vrai certificat (Caddy l'obtient automatiquement pour un domaine), ou utilisez un tunnel SSH pour amener le port d'écoute de Hostower sur votre machine, par exemple `ssh -N -L 9443:127.0.0.1:9443 <utilisateur>@<serveur>`, et faites pointer l'assistant vers `http://127.0.0.1:9443/mcp`.
- Codex ne lit la variable d'environnement du jeton qu'au démarrage. Avec l'application de bureau, définissez `HOSTOWER_MCP_TOKEN` comme variable d'environnement utilisateur, puis quittez complètement Codex et rouvrez-le ; une variable définie temporairement dans un terminal ne lui est pas visible.
- Révoquez le jeton au même endroit quand vous n'en avez plus besoin ; « Révoquer toutes les sessions » dans « Sécurité » révoque aussi tous les jetons MCP.
- La sortie des commandes en lecture seule passe par le fournisseur d'IA (ce qui ressemble à un identifiant est masqué au préalable). Si vous ne le souhaitez pas, n'émettez pas de jeton. Pour ce qu'un jeton divulgué permet ou non, voir le [modèle de menaces](threat-model.md#mcp-入口) (en chinois).

### Puis-je voir ces conversations dans une autre application et les y poursuivre ?

Oui. Émettez un jeton dans « Paramètres → Sécurité → Accès aux conversations » (après vérification de votre identité) et saisissez-le dans cette application avec l'adresse du panneau. Prenons Aleph : une fois le réglage fait, les conversations de « Assistants » apparaissent dans sa liste et vous pouvez les poursuivre des deux côtés. Elles ne sont enregistrées que dans le panneau.

- Cette application peut lister les assistants (ceux enregistrés dans « Équipe » et les versions en conteneur installées depuis le catalogue) et les modèles qu'ils peuvent utiliser, lire vos conversations, envoyer des messages, récupérer les fichiers cités dans les réponses et arrêter les messages qu'elle a envoyés. Elle ne peut ni approuver ni refuser de requête, ni ouvrir de terminal, ni suspendre ou reprendre l'exécution, ni modifier les réglages, les identifiants ou les modes, et elle ne voit pas les requêtes en dehors des conversations. Les bots créés dans Hermes y figurent aussi et on peut leur parler séparément, si la version de cette application le permet.
- Elle peut aussi renommer vos conversations et vos groupes, créer des bots dans Hermes (10 par heure au plus) et modifier ceux qui existent (30 fois par heure au plus) : nom, avatar, description, consignes, modèle par défaut et modèles de secours. L'approbation dépend du mode réglé pour ce nom (à défaut, de celui de l'hôte) ; rien ne change avant votre accord, et tout est journalisé. Supprimer un bot, changer d'agent principal et supprimer une conversation se font ici.
- Les messages envoyés depuis cette application sont considérés comme lancés par une IA, avec le nom du jeton comme demandeur ; ils sont évalués et journalisés comme d'habitude : par défaut, vous approuvez le L1 sur la page web. Pour vous en dispenser, réglez ce nom sur « Auto » dans « Modes d'approbation des assistants ». La conversation indique de quelle application vient chaque message.
- Utilisez un jeton par application. Un jeton n'est affiché qu'une fois et expire ; révoquez-le au même endroit quand il ne sert plus. « Révoquer toutes les sessions » le révoque aussi.

### Une autre application a besoin de l'API de Hermes Agent. Hostower peut-il l'activer en un clic ?

Oui, pour l'édition conteneur comme pour l'édition ligne de commande (installée par script). Quand une autre application (votre propre portail personnel, par exemple) doit l'appeler, elle peut ouvrir la page `/link/agent?kind=hermes&from=<son adresse>` de Hostower :

1. La page affiche d'abord quelle adresse fait la demande. Ce n'est qu'après votre clic sur « Autoriser » qu'elle accepte la clé d'API générée par cette application dans votre navigateur. La clé arrive par message entre fenêtres dans le navigateur ; elle ne passe ni dans une URL ni par le serveur de cette application.
2. Vous choisissez l'instance et l'adresse d'écoute (une adresse de tunnel si l'application tourne sur un autre hôte ; l'édition ligne de commande demande aussi un port, 8642 par défaut), puis vous envoyez. Le panneau enregistre la clé comme secret d'application de l'instance, puis soumet une demande ordinaire :
   - Édition conteneur : remplace la clé d'API choisie à l'installation et recrée le conteneur avec la nouvelle adresse d'écoute. Si l'interface web n'a pas de mot de passe propre, son mot de passe de connexion change aussi ; la page vous prévient.
   - Édition ligne de commande : écrit l'activation du serveur d'API, l'adresse d'écoute, le port et la clé dans `~/.hermes/.env`, redémarre sa passerelle, puis essaie la clé une fois.

   La demande est évaluée comme d'habitude et attend votre approbation ; les commandes et l'audit ne contiennent qu'une référence à la clé. Les conversations en cours sont interrompues.
3. À la fin, la page communique le résultat à l'application (hôte, instance, adresse d'écoute et port, jamais la clé).

L'édition conteneur d'OpenClaw peut être activée de la même façon (`kind=openclaw`) : en plus de remplacer le jeton de la passerelle et l'adresse d'écoute, cela active son API de chat compatible OpenAI. Une fois le jeton changé, l'interface de contrôle et les autres clients déjà connectés doivent se reconnecter avec le nouveau jeton ; c'est cette application qui le détient, et Hostower ne l'affiche jamais. L'édition ligne de commande d'OpenClaw fonctionne aussi : la commande écrit l'adresse d'écoute, le port et le jeton de la passerelle dans `~/.openclaw/openclaw.json`, active l'API de chat et redémarre la passerelle. Si la passerelle n'est pas installée comme service (`openclaw gateway install`), Hostower en lance une en arrière-plan, qui ne redémarrera pas après un redémarrage de l'hôte ; installez-la d'abord comme service si vous voulez qu'elle reste active.

Seul le propriétaire peut utiliser cette page. Pour pouvoir échanger des messages avec la fenêtre qui l'a ouverte, seule cette page conserve `window.opener` (`Cross-Origin-Opener-Policy: unsafe-none`) ; toutes les autres pages restent inchangées.

### Après avoir connecté une autre application à Hermes Agent, son interface web refuse le mot de passe

Quand l'édition conteneur de Hermes Agent n'a pas de mot de passe propre pour l'interface web, celle-ci utilise la clé d'API. Connecter une autre application remplace la clé d'API ; le mot de passe de connexion change donc avec elle, et Hostower n'affiche pas la nouvelle clé.

Dans **Applications → Installées**, ouvrez le menu **Plus** de l'instance et cliquez sur **Modifier les paramètres**. Pour **Mot de passe de l'interface web**, choisissez un secret d'application ou cliquez sur **Nouveau** pour en générer un sur place (notez-le avant d'enregistrer), laissez **Clé API** sur **Ne pas changer**, puis envoyez. Après approbation, le conteneur est recréé une fois ; connectez-vous en `admin` avec le nouveau mot de passe. Les applications déjà connectées ne sont pas touchées, et changer la clé d'API plus tard ne changera plus le mot de passe de connexion.

### Le modèle que je veux n'est pas dans la liste lors de la configuration d'un outil d'IA

Saisissez simplement le nom du modèle dans le champ **Modèle**, tel qu'il apparaît dans la documentation du fournisseur. La liste n'est qu'un ensemble de suggestions et ne limite pas ce que vous saisissez.

Les premières entrées sont des modèles courants intégrés (mis à jour avec les versions de Hostower) ; les autres proviennent du catalogue public de modèles models.dev, du plus récent au plus ancien. Le panneau interroge lui-même ce catalogue ; il n'a pas besoin de votre clé d'API et ne l'utilise pas, ne l'interroge qu'à l'ouverture de la page de configuration et met le résultat en cache une demi-journée. Si le panneau ne peut pas le joindre, seules les entrées intégrées sont listées. OpenRouter et les points d'accès personnalisés n'ont pas de suggestions : saisissez le nom vous-même. <!-- hygiene:allow 公开的模型目录 -->

### Comment mesurer le nombre de tokens consommés par chaque outil IA ?

Installez LiteLLM ou New API (dans **Outils IA** du catalogue d'applications), faites pointer l'adresse d'API de Claude Code, Codex CLI et des autres outils vers cette passerelle, puis attribuez une clé distincte à chaque outil ou à chaque personne. Le nombre d'appels, la consommation de tokens et le coût par clé et par modèle se consultent dans l'interface d'administration de la passerelle elle-même. Hostower ne relaie ni n'enregistre les requêtes aux modèles.

### Comment envoyer le même fichier vers plusieurs hôtes ? Comment récupérer les journaux de plusieurs hôtes ?

Utilisez **Synchronisation de fichiers**, dans le menu de gauche :

- **Distribuer vers les hôtes** : faites glisser les fichiers (20 au maximum à la fois), indiquez le répertoire cible et choisissez les hôtes. Chaque fichier devient une demande : vous voyez d'abord où il sera écrit sur chaque hôte ainsi que le niveau de risque, et rien n'est écrit avant l'approbation. Un répertoire inexistant est créé automatiquement, et un fichier du même nom est écrasé. Écrire dans les répertoires système exige que le compte de connexion en ait le droit ; écrire dans des chemins sensibles comme `/etc/ssh` est classé à haut risque.
- **Collecter depuis les hôtes** : indiquez le répertoire et un motif de nom de fichier (par exemple `*.log` ; `*` représente une suite quelconque de caractères et `?` un seul caractère), choisissez les hôtes et le nombre de niveaux à parcourir, cliquez d'abord sur **Rechercher** pour voir quels fichiers existent, puis sur **Télécharger l'archive**. Dans l'archive, les fichiers sont rangés sous la forme « nom d'hôte/chemin du fichier ».

Limites de la collecte : 200 fichiers au maximum par hôte, 100 MB au plus par fichier et 1 GB au total par téléchargement ; les fichiers illisibles (clés privées, fichiers d'identifiants, ou fichiers pour lesquels le compte de connexion n'a pas les droits) et ceux qui dépassent les limites sont consignés dans « _跳过的文件.txt » (fichiers ignorés), à l'intérieur de l'archive. La recherche est une requête en lecture seule ; chaque fichier téléchargé fait l'objet d'une entrée d'audit.

### Comment sont mises à jour les images à étiquette de version fixe (comme `v3.9.0`) ?

La page Conteneurs lit la liste des étiquettes depuis le registre :

- S'il existe une version plus récente dans la même version majeure, elle affiche **Nouvelle version vX** ; la mise à jour passe à la nouvelle étiquette et recrée le conteneur avec les mêmes paramètres.
- Une version majeure plus récente est seulement signalée, jamais appliquée automatiquement : les mises à niveau majeures peuvent contenir des changements incompatibles, lisez donc d'abord les notes de version.
- Les applications conteneur installées depuis le catalogue fonctionnent de la même façon : quand le catalogue fixe une version et que l'amont publie une version plus récente dans la même version majeure, **Installées** affiche **Mise à jour vers vX**, et la mise à jour passe à la nouvelle étiquette (l'approbation montre le nouveau fichier compose). Si les demandes de mise à jour automatiques sont activées, cette demande est aussi soumise pour vous ; si vous mettez l'instance à jour vous-même avant de l'approuver, la demande automatique est retirée une fois votre mise à jour terminée, et il ne reste rien à approuver. L'étiquette choisie est mémorisée pour l'instance : la modification des paramètres et la migration la conservent ; dès que le catalogue inclut la même version ou une plus récente, la mise à jour suivante suit de nouveau le catalogue.

**Quelles mises à jour peuvent s’exécuter automatiquement ?**

Dans **Applications → Installées**, activez « Demander les mises à jour automatiquement ». Après vérification de son identité, le propriétaire peut activer « Exécuter automatiquement les mises à jour » pour lancer immédiatement les mises à jour L1 demandées par le système. L’activation de cette option globale retire les demandes automatiques en attente et les soumet à nouveau avec les nouveaux paramètres.

**Le niveau L2 est désactivé par défaut.** Dans **Mises à jour L2 automatiques → Gérer les instances**, repérez l’instance sur l’hôte visé, activez son interrupteur et confirmez votre identité. Seules les nouvelles demandes sont concernées. Réinstaller la même application sous le même nom d’instance conserve l’autorisation. Révoquez-la avant de changer l’usage de l’instance. Les installations, mises à jour et désinstallations manuelles suivent la procédure habituelle.

**Des demandes sont déjà en attente ?** Sur la même page, le propriétaire peut ouvrir **Examen groupé**, sélectionner jusqu’à 50 demandes de mise à jour automatique, les vérifier et les approuver ensemble. Si le lot comprend une demande L2, saisissez le nom de l’hôte s’il est unique ou le nombre d’hôtes distincts, puis confirmez votre identité une seule fois. Les demandes L3 restent individuelles.

La fenêtre de mise à jour propose « Supprimer l'ancienne image après une mise à jour réussie » : l'ancienne image n'est supprimée qu'après le démarrage du nouveau conteneur, et si un autre conteneur l'utilise encore, Docker refuse sans effet sur la mise à jour. Ce navigateur retient votre choix. Pour revenir en arrière après suppression, retéléchargez l'ancienne version.

Les applications conteneurs de la boutique fonctionnent de la même façon : quand vous mettez une application à jour depuis la page Applications ou la page Conteneurs, la confirmation propose la même case « Supprimer l'ancienne image après une mise à jour réussie ». Avant l'envoi, le panneau lit les images utilisées par chaque conteneur de l'instance : si l'étiquette change, l'ancienne étiquette est supprimée ; si la même étiquette est retéléchargée, l'ancienne image est supprimée par son ID. Les images à supprimer figurent à la fin de la commande de mise à jour, visibles lors de l'approbation. Les mises à jour lancées automatiquement conservent par défaut l'ancienne image : activez « Supprimer les anciennes images après la mise à jour automatique » sous « Demander les mises à jour automatiquement » dans Applications → Installées, et chaque mise à jour réussie supprimera l'image remplacée.

### Les anciennes versions d'images s'accumulent. Comment faire le ménage ?

Dans la liste « Images » de la page Conteneurs, chaque image est marquée « Utilisée » (suivie des conteneurs qui l'utilisent, en cours ou arrêtés) ou « Inutilisée ». Cliquez sur « Sélectionner les inutilisées », ou filtrez sur « Inutilisée » et cochez une à une, puis cliquez sur « Supprimer » : les images choisies forment une seule commande `docker rmi`, soumise comme une seule demande et exécutée seulement après approbation. Les images utilisées ne peuvent pas être cochées et leur bouton de suppression est désactivé ; supprimez d'abord les conteneurs qui les utilisent. Même en cas d'erreur d'appréciation, Docker refuse lui-même de supprimer une image encore référencée par un conteneur.

### Puis-je supprimer des volumes ? Lesquels sont inutilisés ?

« Volumes », en bas de la page « Conteneurs », liste chaque volume de l'hôte : sa taille, les conteneurs qui l'utilisent et sa date de création. Les volumes des applications installées depuis le catalogue portent le nom de l'application.
Ceux qu'aucun conteneur n'utilise peuvent être supprimés, plusieurs à la fois. Les données sont perdues pour de bon : la demande est donc de niveau L2 et exige de saisir le nom de l'hôte.

- Les conteneurs en marche comme arrêtés comptent : arrêter un conteneur ne libère pas son volume.
- Les volumes d'une application encore installée ne se suppriment pas ici ; pour tout enlever, choisissez « Désinstaller et supprimer les données » sur la page « Applications ». « Reste de l'application désinstallée … » signale des données gardées à la désinstallation ; une application réinstallée sous le même nom les reprend.
- Les « volumes anonymes », au nom fait d'une longue suite de lettres et de chiffres, sont créés quand un conteneur n'en nomme aucun et restent souvent après sa suppression. Vérifiez qu'ils ne contiennent rien d'utile.
- Docker calcule les tailles à la demande. Avec beaucoup de volumes ou de très gros, il peut ne pas finir et « — » s'affiche ; la taille des volumes réseau est inconnue aussi.

### Comment sauvegarder les données d'une application et les restaurer en cas de problème ?

Dans « Applications → Installées », le menu « plus » d'une application en conteneur propose « Sauvegarde et restauration ».

- **Sauvegarde** : regroupe les volumes choisis et les fichiers du dossier de l'application dans une archive gardée sur son propre hôte, dans `~/.hostower/app-backups/<instance>/`. Par défaut l'application est mise en pause pendant la copie, pour que les fichiers de base de données restent cohérents, puis reprend seule. Lancez-la tout de suite, ou chaque jour, semaine ou mois, en ne gardant que les dernières (de 1 à 60, à vous de choisir). Quand elles s'accumulent, « Nettoyer les anciennes » ne laisse que les dernières en une fois ; vous pouvez aussi en supprimer une seule.
- **Une sauvegarde planifiée** est une tâche planifiée ordinaire : vous vérifiez votre identité une fois à l'enregistrement, puis elle s'exécute à l'heure ; elle apparaît aussi sur la page « Planification ». Si une mise à jour ajoute ou retire des volumes, la sauvegarde échoue et demande à être réenregistrée au lieu d'oublier quelque chose en silence.
- **Restauration** : arrête l'application, enregistre les données actuelles, remet celles de la sauvegarde et redémarre. Si une étape échoue, tout revient à l'état d'avant. Après une mise à jour ratée, vous pouvez aussi cocher « Revenir aussi à cette version et à ses réglages ».

Non inclus : les secrets de l'application (`.env`), les dossiers de l'hôte montés dans le conteneur et les volumes anonymes. Désinstaller une application garde ses sauvegardes par défaut : vous pourrez les restaurer après une réinstallation sous le même nom d'instance. Si vous n'en voulez plus, cochez « Supprimer aussi les sauvegardes » dans la fenêtre de désinstallation. La désinstallation n'arrête pas une sauvegarde planifiée ; arrêtez-la dans la page « Planification ».

Les sauvegardes sont sur le même hôte que l'application : elles protègent des suppressions accidentelles et des mises à jour ratées. Pour survivre à la perte de l'hôte, copiez-les sur un autre hôte (voir la question suivante) ou téléchargez-les (au-delà de 100 Mo, le téléchargement depuis la page n'est pas possible ; utilisez `scp`).

### Comment garder une copie d'une sauvegarde sur un autre hôte, et s'en servir si l'hôte tombe en panne ?

Dans la liste de « Sauvegarde et restauration », cliquez sur « Copier vers un autre hôte », choisissez l'hôte cible puis, une fois la vérification passée, cliquez sur « Copier » et approuvez une fois sur la page web. L'hôte cible récupère la sauvegarde directement sur l'hôte source avec une clé à usage unique, sans passer par le panneau. Il vérifie ensuite la taille et le SHA-256 et supprime la copie en cas d'écart : il ne reste jamais de copie incomplète.

Les copies sont listées sous le tableau de « Applications → Installées », avec leur hôte d'origine et l'hôte où elles se trouvent ; vous pouvez les y supprimer. Les fichiers sont dans `~/.hostower/app-backups-from/<hôte source>/<instance>/` sur l'hôte cible. Les sauvegardes planifiées ne les nettoient pas : supprimez-les vous-même quand vous n'en avez plus besoin.

Pour restaurer à partir d'une copie :

1. Si l'hôte d'origine est toujours là, cliquez sur « Récupérer » et choisissez-le. S'il est perdu, installez d'abord la même application sur un nouvel hôte, avec le même nom d'instance.
2. Cliquez sur « Récupérer » et choisissez l'hôte où l'application est installée. La sauvegarde rejoint celles de l'application.
3. Ouvrez « Sauvegarde et restauration » pour cette application et restaurez cette sauvegarde.

Les sauvegardes ne contiennent pas les secrets de l'application (`.env`). Sur un nouvel hôte, saisissez les mêmes secrets qu'avant à l'installation, sinon l'application risque de ne pas pouvoir ouvrir ses propres données. Notez-les ailleurs, ou réutilisez ceux enregistrés dans « Identifiants ».

L'hôte cible doit pouvoir joindre l'hôte source en SSH. Si les deux sont sur le même réseau privé ou tunnel, indiquez cette adresse lors de la vérification. La copie est manuelle ; elle ne peut pas être planifiée.

### Peut-on sauvegarder les données d'une application avant de la mettre à jour ?

Oui. Quand vous mettez une application à jour depuis la page Applications ou la page Conteneurs, la case « Sauvegarder d'abord les données » est cochée dans la confirmation (votre dernier choix est retenu) : les données sont d'abord archivées sur l'hôte de l'application, et la mise à jour n'a lieu que si cela réussit. L'application est suspendue un court instant pendant l'archivage.

Si la mise à jour se passe mal : dans « Sauvegarde et restauration », choisissez la sauvegarde d'avant la mise à jour et cochez « Revenir aussi à cette version et à ses réglages ». La version et les données reviennent ensemble.

- Par défaut, cette sauvegarde ne fait qu'ajouter, elle ne supprime pas les anciennes. Pour en limiter le nombre, cochez « Limiter les sauvegardes gardées par application » dans la même fenêtre et indiquez combien en garder (le choix est retenu) : les plus anciennes sont supprimées après une mise à jour réussie. S'il y en a à supprimer, la mise à jour est approuvée comme opération à haut risque (L2).
- Ce nombre ne s'applique pas aux applications qui ont une sauvegarde planifiée : la prochaine fait le ménage selon son propre nombre à conserver, et la même sélection de données est utilisée.
- Les applications sans données (le proxy SOCKS5, par exemple) et les outils en ligne de commande n'ont pas d'étape de sauvegarde.
- Par défaut, les mises à jour lancées automatiquement ne sauvegardent pas d'abord les données. Activez « Sauvegarder les données avant la mise à jour automatique » sous « Demander les mises à jour automatiquement » dans Applications → Installées : elles n'auront alors lieu, elles aussi, qu'après une sauvegarde réussie. Ces sauvegardes sont conservées ; pour les applications ayant une sauvegarde planifiée, celle-ci fait le ménage selon son propre nombre à conserver.

### Comment voir quelles applications n’ont pas de sauvegarde ? Suis-je prévenu si une sauvegarde planifiée échoue ?

Dans « Applications → Installées », chaque application qui a des données affiche une petite ligne sous son nom : l’ancienneté de la dernière sauvegarde, si une sauvegarde est planifiée, ou « Aucune sauvegarde ». Un clic ouvre « Sauvegarde et restauration ». Les applications sans données (le proxy SOCKS5, par exemple) n’ont pas cette ligne.

Quand une sauvegarde planifiée a échoué, a été ignorée ou n’a rien produit depuis plus de deux cycles, cette ligne devient un avertissement et une notification « Sauvegarde d’application en retard » est envoyée. Le panneau vérifie une fois par heure quelles sauvegardes existent réellement sur l’hôte. Un seul rappel par application ; dès qu’il y a une nouvelle sauvegarde (même manuelle), tout redevient normal, sans autre notification. Les hôtes hors ligne sont ignorés ; ils ont leur propre notification.

Lors de la mise à jour, les canaux de notification existants sont abonnés automatiquement. Si aucun canal n’est abonné, la vérification n’a pas lieu, mais la liste affiche toujours l’état.

### Comment déplacer une application et ses données vers un autre hôte ?

Dans « Applications → Installées », chaque application conteneurisée a un bouton « Migrer vers un autre hôte ». Choisissez le nouvel hôte : Hostower vérifie d'abord les deux hôtes en lecture seule, puis affiche une fiche de confirmation :

- **Version** : le nouvel hôte récupère l'image par son condensat (digest) et l'identifiant de l'image est vérifié de nouveau après le démarrage — c'est exactement l'image qui tourne sur l'ancien hôte, sans mise à jour au passage. Les deux hôtes doivent avoir la même architecture de processeur ; une image construite sur l'hôte n'a pas de condensat et ne peut pas être migrée.
- **Données à migrer** : les volumes de l'application et les fichiers de son répertoire, listés un par un avec leur taille. Vous pouvez n'en cocher qu'une partie.
- **Tout ce que les conteneurs montent réellement** : lu sur les conteneurs en cours d'exécution (`docker inspect`), avec le sort réservé à chaque élément ; rien n'est ignoré en silence.
- **Non migré, et vous devez confirmer l'avoir vu** : les répertoires de l'hôte montés dans les conteneurs (par exemple `/srv/media` monté comme stockage — il n'est pas géré par le catalogue et peut être volumineux ; la fiche indique si le même chemin existe sur le nouvel hôte, à vous de le préparer), les volumes anonymes et les fichiers écrits dans un conteneur en dehors de tout montage (ils sont de toute façon perdus quand le conteneur est recréé).
- **Secrets d'application** : jamais copiés depuis l'ancien hôte. Hostower écrit le fichier d'environnement du nouvel hôte à partir du coffre d'identifiants ; vous choisissez donc de nouveau les secrets que l'application utilise actuellement.

Les données vont **directement** de l'ancien hôte au nouveau, sans passer par l'hôte où tourne Hostower : le nouvel hôte génère une clé SSH à usage unique, et l'ancien hôte n'autorise cette clé qu'à exécuter un script fixe en lecture seule (il ne peut lire que les données choisies), uniquement depuis l'adresse du nouvel hôte et pendant quelques heures ; elle est retirée dès la fin du transfert. Le nouvel hôte doit donc pouvoir joindre le port SSH de l'ancien ; si les deux sont sur le même réseau privé, vous pouvez indiquer l'adresse privée dans la fiche. Une connexion d'essai est faite avant toute modification, et chaque fichier est comparé par SHA-256 après le transfert.

Toute la migration est une seule demande (risque élevé, L2), approuvée une fois et exécutée dans l'ordre ; la page de la demande montre la commande, la commande de retour arrière et la sortie de chaque étape. Si une étape échoue, les étapes déjà effectuées sont annulées dans l'ordre inverse : le nouvel hôte est nettoyé et l'application de l'ancien hôte est redémarrée.

Après une migration réussie, l'application de l'ancien hôte reste arrêtée et porte la mention « Migrée vers … » ; elle ne peut plus être démarrée ni mise à jour, et ses données restent en l'état. Une fois le nouvel hôte validé, cliquez sur « Désinstaller » sur la ligne de l'ancien hôte en cochant la suppression des données. L'adresse du panneau, les sites en proxy inverse et le DNS ne suivent pas : pointez-les vous-même vers le nouvel hôte.

---

## Sites, certificats et Fail2ban

### Caddy ou Nginx ?

Sur la page « Réseau » de l'hôte, les deux s'installent en un clic (depuis les dépôts du système) et permettent les trois types de site : proxy inverse, répertoire statique et redirection.

- **Caddy** obtient et renouvelle automatiquement les certificats HTTPS : c'est le moins de travail. Choisissez-le sauf raison contraire.
- **Nginx** convient si vous connaissez Nginx ou si l'hôte a déjà une configuration Nginx. Les certificats peuvent venir de Let's Encrypt automatiquement (Hostower installe certbot au passage, et certbot renouvelle selon son propre calendrier), ou de certificats déjà présents sur l'hôte.

Les deux utilisent les ports 80 et 443 : Hostower n'en installe qu'un par hôte. Il ne gère que les fichiers qu'il écrit (`/etc/caddy/sites.d/`, `/etc/nginx/conf.d/hostower-*.conf`) ; la configuration existante de l'hôte reste intacte. La carte Sites propose un **Guide** qui vous accompagne de l'enregistrement DNS jusqu'à l'ouverture du site.

### Comment désinstaller Caddy ou Nginx ?

Cliquez sur **Désinstaller Caddy** (ou **Désinstaller Nginx**) dans la carte Sites : le service s'arrête, le paquet est désinstallé et les sites de cet hôte s'arrêtent avec lui. Par défaut, la configuration reste sur l'hôte pour qu'une réinstallation la reprenne. Si **Supprimer aussi la configuration** est coché, Caddy supprime `/etc/caddy` et les certificats qu'il a obtenus, et Nginx supprime `/etc/nginx` (les certificats obtenus par certbot sont conservés).

Si vous ouvrez le panneau par un site de cet hôte (par exemple parce que le panneau lui-même est publié par ce proxy inverse), la page ne permet pas la désinstallation, pour éviter que le panneau ne s'ouvre plus ensuite. Ouvrez d'abord le panneau par une autre adresse, puis recommencez.

### L'obtention d'un certificat Let's Encrypt a échoué

En cas d'échec, le site est servi en HTTP en attendant, sans toucher aux autres sites. Causes fréquentes :

- Le domaine ne pointe pas encore vers cet hôte (ou le changement DNS n'est pas encore propagé).
- Le port 80 n'est pas joignable de l'extérieur : le pare-feu de l'hôte et le groupe de sécurité du fournisseur cloud doivent tous deux autoriser 80 et 443.
- Un autre programme utilise déjà le port 80.
- Trop de demandes pour le même domaine en peu de temps ont atteint les limites de Let's Encrypt (au plus 5 certificats par semaine pour un même ensemble de domaines).

Une fois le problème réglé, retirez le site puis ajoutez-le de nouveau.

Quand vous ajoutez un site, le panneau vérifie d'abord, de son côté, vers où pointe le domaine et vous avertit si ce n'est pas l'adresse de cet hôte (fausse alerte possible derrière un NAT ou un CDN). Si le pare-feu (ufw ou firewalld) n'autorise pas encore les ports nécessaires au site (80 et 443 pour un site HTTPS qui obtient un certificat), la fenêtre propose « Autoriser aussi », regroupé dans la même demande que l'ajout du site (modifier le pare-feu est à risque élevé : l'approbation redemande une vérification). Les groupes de sécurité du fournisseur cloud échappent au panneau : ouvrez-les vous-même.

### La carte Sites affiche « Caddy · Non démarré »

Quand il est installé mais que le service ne tourne pas, aucun site de cet hôte n'est joignable et aucun certificat n'est demandé. Cliquez sur « Démarrer Caddy » à côté (même chose pour Nginx) ; l'action s'exécute après approbation. L'ajout ou le retrait d'un site démarre aussi le service s'il ne tourne pas.

Si le démarrage échoue, la sortie de la demande contient le journal récent du service. La cause la plus fréquente est un autre programme qui occupe le port 80 ou 443, par exemple un Caddy, un Nginx ou un conteneur que vous avez installé vous-même sur l'hôte. Arrêtez ce qui occupe le port, puis relancez le démarrage.

### Un site affiche 502 et la liste indique « Rien n'écoute »

Quand un site en proxy inverse renvoie vers une adresse et un port de cet hôte et qu'aucun programme n'y écoutait lors de la détection, la liste des sites de la page Réseau le signale à côté de la cible. En général l'application est arrêtée, ou son adresse ou son port d'écoute a changé : par exemple, après être passé de `127.0.0.1` à une adresse de tunnel, un site qui renvoie vers `127.0.0.1` ne peut plus se connecter. Cliquez sur « Modifier le site » et réglez « Rediriger vers » sur l'adresse où l'application écoute maintenant (pour une adresse de tunnel, choisissez « Autre adresse… » et saisissez-la). Si les conteneurs tournent avec le userland-proxy de Docker désactivé, ce signal peut être une fausse alerte.

Quand vous changez l'adresse ou le port d'écoute dans « Modifier les paramètres », l'aperçu liste d'abord les sites qui ne fonctionneraient plus. Avec « Publier sous le domaine d'un autre hôte », ces sites sont basculés vers l'adresse du tunnel dans la même demande (et rétablis en cas de retour arrière) ; les sites avec un certificat existant ne peuvent pas être modifiés automatiquement, on vous demande de le faire vous-même.

### Le port 443 est déjà utilisé par 3x-ui (Xray)

Deux programmes ne peuvent pas écouter sur le même port. Déplacez l'entrée Xray sur un autre port, ou donnez au site une adresse avec port (par ex. `app.example.com:8443`) ; dans ce cas Nginx ne peut utiliser qu'un certificat existant, tandis que Caddy peut toujours en obtenir un automatiquement.

Les deux peuvent aussi partager le 443 : Xray occupe le 443, aiguille selon le nom de domaine présent dans la poignée de main TLS (SNI) et transmet à Caddy les connexions qui ne lui sont pas destinées. Une configuration courante fait pointer le `dest` ou le repli (fallback) de VLESS + Reality vers `127.0.0.1:8443` et donne au site l'adresse `app.example.com:8443`. L'aiguillage ne regarde que le nom dans la poignée de main et ne déchiffre rien, donc les deux ne se gênent pas. Mais si Xray tombe, le site tombe aussi, et Caddy ne peut plus utiliser le 443 pour obtenir des certificats (une adresse avec port peut toujours en obtenir un via le port 80). Tout cela se règle dans la configuration de Xray ; Hostower ne la modifie pas à votre place.

Si le port 443 est réparti par Nginx selon le domaine (`stream` avec `ssl_preread`, et un `map $ssl_preread_server_name …` dans la configuration) et que la table envoie déjà des domaines vers le port du Caddy local (par exemple `127.0.0.1:8443`), Hostower le reconnaît à l'ajout d'un site : le site du domaine est placé automatiquement sur ce port de Caddy, et la même demande ajoute une ligne pour ce domaine à la table (terminée par la marque `# hostower`). Une sauvegarde est faite avant, puis restaurée si `nginx -t` ou le rechargement échoue ; retirer le site ne supprime que cette ligne. Vos propres lignes et le reste de la configuration ne sont pas touchés ; si le domaine figure déjà dans la table vers une autre destination, rien n'est modifié et il vous est demandé de corriger d'abord vous-même.

### Je veux qu'un hôte bien connecté serve d'entrée vers un service hébergé sur un autre hôte

Par exemple, l'hôte A a la meilleure route et l'hôte B le stockage : les navigateurs se connectent à A, qui transmet à une application sur B.

1. Reliez d'abord les deux hôtes par un tunnel chiffré, de l'une de ces deux façons : dans l'onglet **Réseau** des deux hôtes, installez **Tailscale** puis **rejoignez le réseau** (même compte Tailscale ; vous pouvez vous connecter depuis le navigateur, ou enregistrer d'abord une clé d'authentification comme secret d'application et la choisir, la clé n'apparaissant ni dans les commandes ni dans l'audit), après quoi chaque hôte a une adresse interne en `100.x` ; ou reliez-les avec **WireGuard** (voir « Comment relier deux hôtes avec WireGuard ? » plus bas), après quoi chaque hôte a une adresse de tunnel.
2. Dans l'onglet **Réseau** de A, ajoutez un site de type proxy inverse, choisissez dans **Rediriger vers** l'adresse Tailscale ou l'adresse de tunnel WireGuard de B (elle est proposée dès que vous avez ouvert l'onglet Réseau de B ; sinon choisissez **Autre adresse** et saisissez-la), et indiquez le port de l'application sur B.

Le tronçon de A vers B passe alors par un tunnel chiffré et le port de B n'a pas à être ouvert sur Internet. Trois points à retenir : l'application sur B ne doit pas écouter uniquement sur `127.0.0.1` ; envois et téléchargements comptent dans le trafic de A ; installer un tunnel, rejoindre le réseau, modifier ses réglages et se déconnecter sont des opérations à haut risque qui demandent une nouvelle vérification lors de l'approbation.

Pour une application conteneur installée depuis le catalogue sur B, la meilleure adresse d'écoute est l'adresse de tunnel de B (à l'installation ou dans **Modifier les réglages**, la liste déroulante propose les adresses Tailscale et WireGuard de B) : le port n'est alors joignable que par le tunnel, pas depuis Internet, sans réglage de pare-feu supplémentaire. Quand vous choisissez une adresse de tunnel, Hostower active aussi `net.ipv4.ip_nonlocal_bind` sur B (écrit dans `/etc/sysctl.d`), car au démarrage l'interface du tunnel monte souvent après Docker et, sans cela, le conteneur ne démarre pas faute de pouvoir se lier à cette adresse ; cette étape exige que le compte de connexion soit root ou dispose de sudo sans mot de passe. Si vous choisissez `0.0.0.0`, sachez que les ports publiés par Docker contournent les pare-feu de l'hôte comme ufw : bloquez-les dans le groupe de sécurité de votre fournisseur cloud.

Sans tunnel, vous pouvez saisir directement l'adresse publique de B, mais ce tronçon est en HTTP non chiffré et le port de B ne devrait être autorisé que pour l'IP de A.

Pour les applications conteneur du catalogue, tout se fait en une fois : dans Installées, ouvrez le menu « Plus » de l'application, choisissez « Publier sous le domaine d'un autre hôte », sélectionnez l'hôte d'entrée et saisissez le domaine. Le panneau vérifie d'abord que les deux hôtes sont reliés par un tunnel et que l'hôte d'entrée a Caddy, puis prépare une demande en plusieurs étapes approuvée une seule fois : passer l'adresse d'écoute de l'application sur son adresse de tunnel (ignoré si c'est déjà le cas) et ajouter un site proxy inverse sur l'hôte d'entrée (si Nginx répartit le 443 par domaine, le domaine est aussi ajouté à sa table ; voir l'entrée précédente). Si l'étape du site échoue, l'adresse d'écoute est rétablie. Ensuite, « Ouvrir le panneau » utilise automatiquement ce domaine. Les sites de l'hôte de l'application qui renvoyaient vers elle (par exemple vers `127.0.0.1`) sont basculés vers l'adresse du tunnel dans la même demande : ils ne cassent pas quand l'adresse d'écoute change. Si l'application a un réglage « URL publique » (Lumibox, par exemple), vous pouvez cocher une option pour le passer aussi au nouveau domaine : ces applications n'acceptent qu'une URL publique, et passkeys, cookies de connexion et liens de partage en dépendent, donc ils ne fonctionnent pas depuis une autre adresse.

### Puis-je ouvrir le panneau Hostower depuis plusieurs adresses ?

Oui. Par exemple `https://panel.example.com` va directement à l'hôte qui exécute le panneau, et `https://cn.panel.example.com` passe par un autre hôte mieux connecté (voir la question précédente). Ajoutez-les dans « Paramètres → Panneau → Adresses alternatives », une par ligne, 10 au maximum. L'enregistrement exige une vérification, et le changement prend effet après un redémarrage. Vous pouvez aussi utiliser la variable d'environnement `HOSTOWER_ALT_URLS` (séparées par des espaces ou des virgules).

- Les adresses alternatives doivent être en `https://` et correspondre au domaine de l'URL publique ou à l'un de ses sous-domaines. Ainsi Passkey fonctionne sur chaque adresse, et aucun autre site n'est pris pour le panneau lui-même. Impossible d'en définir quand l'URL publique est une IP.
- L'hôte relais doit transmettre l'en-tête `Host` d'origine (Caddy le fait par défaut), sinon les pages en temps réel ne peuvent pas se connecter.
- Les liens, notifications, rappels d'authentification unique et l'adresse MCP envoyés par le panneau utilisent toujours l'URL publique.

### Je veux un seul compte pour me connecter au panneau, à 3x-ui, à OpenList et aux autres applications

Installez **Authelia** (connexion unifiée) depuis le catalogue d’applications, puis :

1. À l’installation, saisissez le domaine de la page de connexion (par exemple `auth.example.com`), un nom d’utilisateur et une adresse e-mail, et choisissez un secret d’application comme mot de passe. Les sites qui l’utilisent doivent être sous son domaine parent (`example.com`) pour partager l’état de connexion.
2. Dans l’onglet Réseau, ajoutez un site en proxy inverse (HTTPS) pour le domaine de connexion, vers le port d’Authelia. Si l’entrée et Authelia sont sur des hôtes différents, visez l’adresse Tailscale de cet hôte et réglez l’adresse d’écoute d’Authelia sur l’adresse Tailscale de cet hôte (proposée dans la liste déroulante ; le port n’est alors joignable que par le tunnel).
3. Ouvrez la page de connexion, connectez-vous avec nom d’utilisateur et mot de passe, puis ajoutez des codes à usage unique et une passkey dans ses « Paramètres ». Le code de vérification demandé alors n’est pas envoyé par e-mail : voir la question suivante pour le lire.
4. Dans « Installées », cliquez sur « Connexion unifiée » sur la ligne d’Authelia : choisissez l’exigence de connexion (deux étapes par défaut : mot de passe et code à usage unique, ou mot de passe et passkey ; une étape est aussi possible), si une passkey seule suffit, et enregistrez les applications connectées.

Il y a deux façons de connecter une application :

- **L’application prend en charge OIDC** (OpenList, Open WebUI, Portainer, New API, etc.) : ajoutez-la dans « Connexion unifiée » avec son adresse de rappel et un secret d’application comme secret client, puis saisissez l’émetteur (l’adresse de la page de connexion), l’identifiant client et le même secret dans les réglages de l’application. Le panneau lui-même peut aussi être connecté : cliquez sur « Connecter ce panneau », puis, une fois la modification appliquée, sur « Pointer l’authentification unique du panneau vers lui ».
- **L’application ne prend pas en charge OIDC** (comme 3x-ui) : dans l’onglet Réseau, activez « Connexion requise » sur son site et indiquez l’adresse et le port d’Authelia. Les visiteurs non connectés sont renvoyés vers la page de connexion ; listez les chemins utilisés par des clients, comme les liens d’abonnement, WebDAV et les liens de partage, dans « Chemins sans connexion ». Le mot de passe propre à l’application reste en place, donc vous vous connectez deux fois, mais un inconnu ne voit même pas la page de connexion de l’application.

Les modifications de la connexion unifiée sont approuvées comme des opérations à haut risque (vous vous vérifiez à nouveau en approuvant), car elles décident qui peut se connecter à quels sites et applications. Les nouveaux réglages sont d’abord validés dans le conteneur et ne s’appliquent que s’ils passent ; sinon rien ne change. Si Authelia s’arrête ou dysfonctionne, les sites à connexion requise ne s’ouvrent plus (rien n’est laissé passer), tandis que les modes de connexion propres au panneau restent utilisables : ne laissez donc pas l’authentification unique comme seul mode de connexion du panneau.

### Authelia demande un code de vérification pour ajouter des codes à usage unique ou une passkey, mais aucun e-mail n’arrive

L’Authelia du catalogue n’envoie pas d’e-mail : les notifications qui partiraient normalement par e-mail, dont ce code, sont écrites dans `/config/notification.txt` à l’intérieur du conteneur.

1. Dans les « Paramètres » d’Authelia, cliquez sur « Ajouter » et attendez que la page indique qu’un code a été envoyé. C’est seulement à ce moment qu’il est écrit ; avant, le fichier est vide.
2. Exécutez dans un terminal de l’hôte (le conteneur s’appelle « <instance>-authelia » ; si votre instance ne s’appelle pas `authelia`, mettez son nom) :

   ```bash
   sudo docker exec authelia-authelia cat /config/notification.txt
   ```

3. La chaîne entre les deux lignes de tirets est le code ; saisissez-la sur la page. Il ne sert qu’une fois et expire au bout de quelques minutes ; si vous en renvoyez un, lisez le bloc le plus récent en fin de fichier.

Le conteneur écrit ce fichier en tant que root et seul root peut le lire : l’onglet Fichiers de l’hôte ne peut donc pas l’ouvrir, utilisez la commande ci-dessus. En cas de doute, le lien de révocation de la notification annule le code, et vous pouvez en demander un nouveau.

### Que vérifie le contrôle de sécurité, et que faire des points « Urgent » ?

C'est l'onglet « Sécurité » d'un hôte. Il réunit des contrôles existants, en lecture seule, et conclut point par point : SSH accepte-t-il les mots de passe, root peut-il se connecter ainsi, comptes sans mot de passe, pare-feu et Fail2ban actifs ou non, ports ouverts sur l'extérieur, ports que Docker expose en contournant le pare-feu, mises à jour de sécurité en attente, redémarrage nécessaire.

- **Urgent** : risque réel si rien n'est fait, par exemple un SSH public qui accepte les mots de passe sans Fail2ban, ou un port de base de données ouvert à tous. Seuls ces points apparaissent sous « À traiter » dans la vue d'ensemble.
- **À corriger** : un risque moins pressant, ou peut-être déjà couvert ailleurs (ufw inactif, mais groupe de sécurité chez l'hébergeur).
- **Inconnu** : droits insuffisants du compte de connexion, ou information absente du système. Cela ne veut pas dire que tout va bien.

Le contrôle ne modifie rien. Le bouton à côté d'un point mène là où il se règle ; « Désactiver les mots de passe », « root par clé seulement » et « Verrouiller ces comptes » ouvrent la page « Exécuter » avec la commande déjà saisie, à relire, soumettre et faire approuver comme d'habitude. Avant de désactiver les mots de passe, vérifiez que vous avez vous-même une clé qui fonctionne ; le panneau se connecte par clé ou certificat et n'est pas concerné.

La vue d'ensemble reprend le dernier résultat : un hôte n'est revérifié que si quelqu'un ouvre cette page et que son résultat a plus d'un jour. Une vérification depuis l'onglet « Sécurité » la met à jour aussitôt.

### Fail2ban peut-il me bannir, moi ou Hostower ?

La liste blanche contient toujours les adresses de bouclage et l'adresse depuis laquelle Hostower se connecte ; Hostower se connecte par clé et ne laisse donc aucun échec. Si votre IP publique change, ajoutez à la liste blanche les réseaux que vous utilisez habituellement.

Si vous êtes banni malgré tout : cliquez sur débannir à côté de l'IP dans la page « Réseau », ou connectez-vous depuis une autre adresse ou la console du fournisseur cloud et exécutez :

```bash
sudo fail2ban-client set sshd unbanip 203.0.113.7
```

Fail2ban modifie les règles du pare-feu : l'installer, changer ses réglages et débannir sont des opérations à haut risque (L2), approuvables uniquement sur le web avec une nouvelle vérification d'identité.

### Comment faire pour qu’un hôte ne réponde plus au ping ?

Dans l’onglet « Réseau » de la page de l’hôte, la carte du pare-feu comporte en bas une ligne « Réponse au ping » ; cliquez sur « Ne plus répondre ». Seuls des paramètres du noyau sont modifiés (plus aucune réponse aux pings IPv4 et IPv6), écrits dans `/etc/sysctl.d/90-hostower-ping.conf` pour rester actifs après un redémarrage. Les pings émis depuis l’hôte ne sont pas concernés.

Trois points à retenir : une supervision fondée sur le ping (par exemple une sonde Ping d’Uptime Kuma) considérera l’hôte hors ligne ; les tests de ligne depuis d’autres hôtes ne mesureront plus la latence ; et seule la réponse au ping est coupée, les ports ouverts restent détectables. Pour moins vous exposer, n’autorisez dans le pare-feu que les ports nécessaires. Si l’absence de réponse a été réglée ailleurs que par Hostower (votre propre réglage sysctl), la page l’affiche sans y toucher.

---

## Mise en réseau : Tailscale et WireGuard

### Tailscale ou WireGuard ?

Les deux créent des tunnels chiffrés entre hôtes, pour que des services ne soient ouverts qu'au tunnel et non à Internet. Les deux s'installent, se configurent et se désinstallent en un clic dans l'onglet **Réseau** d'un hôte ; toute modification est une opération à haut risque (L2) qui exige de revérifier votre identité lors de l'approbation.

- **WireGuard** ne dépend d'aucun tiers et ne consomme presque aucune ressource. Il convient à quelques hôtes qui ont tous une adresse publique. Hostower peut relier deux de vos hôtes en une étape, et des téléphones ou des ordinateurs peuvent s'y joindre comme pairs.
- **Tailscale** exige un compte Tailscale et ses serveurs de coordination. En échange, il traverse le NAT automatiquement, évite d'appairer les appareils un par un et permet de les joindre par leur nom. Il convient aux machines derrière un NAT ou aux parcs de nombreux appareils.

Les deux cartes proposent un **Guide** qui détaille les étapes.

### Comment relier deux hôtes avec WireGuard ?

1. Dans l'onglet **Réseau** de A, cliquez sur **Créer une interface** dans la carte WireGuard (WireGuard est installé au passage si nécessaire). Le nom d'interface par défaut est `wg0` ; utilisez un réseau privé pour l'adresse de tunnel (le panneau en suggère une) ; le port d'écoute par défaut est `51820/udp`. Si ufw ou firewalld est actif, vous pouvez ouvrir le port en même temps ; ouvrez-le vous-même dans le groupe de sécurité du fournisseur cloud.
2. Dans l'onglet **Réseau** de B, créez une interface de la même façon, avec une autre adresse du même réseau (si vous avez consulté l'onglet Réseau de A, le panneau évite automatiquement l'adresse de A).
3. Sur l'interface de A, cliquez sur **Connecter un autre hôte**, choisissez B et son interface, puis renseignez les deux adresses publiques. Si un côté est derrière un NAT, ne renseignez que l'autre. Cela soumet une seule demande, avec une commande par hôte, approuvée une seule fois.
4. Quand la **Dernière poignée de main** du pair affiche une heure, la connexion fonctionne. A joint alors B à l'adresse de tunnel de B, et inversement.

La clé privée est générée sur l'hôte lui-même et conservée dans `/etc/wireguard/<interface>.key`, lisible par root seulement ; la configuration la lit depuis ce fichier avec `PostUp`. Les commandes, les demandes, l'audit et la page n'affichent jamais que des clés publiques. La classification des risques traite tout `/etc/wireguard` comme un répertoire d'identifiants et refuse de lire les configurations et les clés qu'il contient ; seuls les fichiers de description `.hostower` écrits par Hostower sont lisibles, et ils ne contiennent que des adresses, des ports et les clés publiques des pairs.

### Comment connecter un téléphone ou un ordinateur à WireGuard ?

1. Installez le client WireGuard sur l'appareil, créez un tunnel vide et copiez sa clé publique. Le client génère la clé privée, qui ne quitte jamais l'appareil.
2. Sur l'interface de l'hôte, cliquez sur **Ajouter un pair** et saisissez cette clé publique ; indiquez comme adresse autorisée l'adresse de tunnel de l'appareil (`/32` pour un appareil) ; laissez l'adresse publique vide, car c'est l'appareil qui se connecte.
3. Complétez le reste sur l'appareil d'après le modèle du **Guide** de la carte (il contient déjà la clé publique et l'adresse de l'hôte).

Dans le modèle, `AllowedIPs` ne fait passer que le réseau du tunnel. Ne le remplacez pas par `0.0.0.0/0` pour en faire un proxy Internet : le trafic WireGuard est facile à reconnaître et souvent identifié et bridé aux frontières.

### J'ai déjà configuré WireGuard moi-même sur l'hôte. Sera-t-il modifié ?

Non. Les configurations que vous avez écrites dans `/etc/wireguard` sont listées sur la carte avec la mention **Configurée à la main** : vous pouvez voir leur état, les activer et les désactiver, mais Hostower ne modifie ni leur configuration ni leurs pairs, et ne lit pas les clés privées qu'elles contiennent. Pour en gérer une depuis la page, créez une interface distincte (avec un autre nom et un autre port). Désinstaller WireGuard désactive toutes les interfaces, y compris celles configurées à la main.

### WireGuard doit-il se connecter en IPv4 ou en IPv6 ?

Les deux fonctionnent dès que les deux hôtes ont une adresse publique de ce type. Leurs débits peuvent différer : entre les deux mêmes centres de données, IPv4 et IPv6 passent souvent par des opérateurs et des routes différents, avec une latence et une perte différentes.

La boîte de dialogue **Connecter un autre hôte** propose **Tester si IPv4 ou IPv6 est meilleur** : elle envoie 20 pings à l'autre hôte par chaque type d'adresse, compare la perte, la latence moyenne et la gigue, et en recommande un ; **Remplir avec les adresses …** passe les deux adresses publiques à ce type. Pour des hôtes déjà connectés, **Tester la ligne** dans la rangée du pair teste aussi le tunnel lui-même. C'est une opération en lecture seule, sans approbation, qui prend une dizaine de secondes.

La latence et la perte reflètent la qualité de la route, et le débit suit généralement : le chemin avec le moins de perte et de gigue transfère aussi plus régulièrement. Le léger surcroît de latence du tunnel par rapport à la connexion directe vient du chiffrement ; c'est normal.

### Une fois deux hôtes reliés par WireGuard, Hostower doit-il joindre l'hôte par son adresse de tunnel ?

Ce n'est pas obligatoire, mais c'est recommandé. Le panneau joint alors cet hôte par le tunnel, et son port SSH n'a plus besoin d'être ouvert sur Internet (n'autorisez que le réseau du tunnel dans le pare-feu), ce qui supprime une cible de scan et de force brute.

Une fois l'hôte du panneau relié à un autre hôte, la rangée du pair sur l'interface WireGuard de l'hôte du panneau propose **Joindre … par le tunnel**. Ce bouton remplace l'adresse de cet hôte par son adresse de tunnel (le port est conservé) et se reconnecte aussitôt pour vérifier ; si l'hôte est injoignable, l'adresse précédente est rétablie automatiquement. La clé SSH de l'hôte est mémorisée par nom d'hôte, donc changer l'adresse ne demande pas de nouvelle confirmation.

Ensuite, Hostower joint l'hôte par cette interface : pour éviter de se couper lui-même l'accès, la page ne propose plus de désactiver ni de supprimer l'interface, de retirer ce pair ni de désinstaller WireGuard. Pour revenir à l'adresse publique, modifiez l'adresse de l'hôte dans la liste des hôtes.

### Hostower peut-il se couper lui-même l'accès ?

Quand Hostower joint un hôte par une interface WireGuard (son adresse source est dans le réseau de cette interface ou dans les adresses autorisées d'un pair), la page ne propose ni de désactiver ou supprimer cette interface, ni de retirer ou modifier ce pair, ni de désinstaller WireGuard. Il en va de même pour Tailscale : quand Hostower passe par Tailscale, la déconnexion, la fermeture de session et la désinstallation ne sont pas proposées. Pour faire l'une de ces opérations, remplacez d'abord l'adresse de l'hôte dans Hostower par une adresse qui ne passe pas par le tunnel.

### Que fait la désinstallation de Tailscale ?

Elle ferme d'abord la session, ce qui retire l'appareil du réseau Tailscale ; si les serveurs de Tailscale sont injoignables, cette étape est sautée et vous retirez l'appareil vous-même dans la console d'administration Tailscale. Elle arrête ensuite le service, désinstalle le paquet et supprime le dépôt ajouté à l'installation ainsi que l'état de cet appareil dans `/var/lib/tailscale`.

---

## Collecteur avancé

### Combien de temps avant que la page tienne compte d'un collecteur installé ?

Une fois la demande approuvée et exécutée avec succès, Hostower reconnecte immédiatement l'échantillonnage de l'hôte, si bien que **Collecteur avancé &lt;version&gt;** et le classement des processus apparaissent généralement en quelques secondes. Pendant l'attente, le bouton affiche **En attente d'approbation**, puis **Installation…**, puis **Changement du mode de collecte…**, pour éviter une double soumission. La désinstallation fonctionne de la même façon.

### Le collecteur avancé de mes hôtes se met-il à jour avec le panneau ?

Par défaut, la demande est soumise automatiquement et c'est vous qui l'approuvez ; vous pouvez aussi la dispenser d'approbation. Trois minutes après le démarrage du panneau (puis toutes les 6 heures), il cherche les hôtes en ligne dont la version du collecteur avancé diffère de celle du panneau et les regroupe par architecture en une seule demande de mise à jour (L1, soumise par « Mise à jour auto du collecteur ») ; approuvez-la une fois dans **Approbations** et tous sont mis à jour. Par défaut, il n'approuve jamais rien lui-même. Chaque hôte et chaque version ne sont soumis qu'une fois : refusée, la demande n'est plus reproposée ; expirée ou échouée, elle l'est un jour plus tard. Les hôtes hors ligne à ce moment-là sont pris en compte au tour suivant leur retour. Vous pouvez aussi mettre à jour vous-même avec **Mettre à jour vers …** sur la carte des processus de la page de l'hôte.

Pour ne pas approuver à chaque fois, activez **Mise à jour auto du collecteur** dans **Paramètres → Sécurité → Collecteur avancé** (le bouton **Mise à jour automatique** de la carte des processus d'un hôte y mène directement) (propriétaire uniquement, avec vérification sur place). Ces mises à jour s'exécutent alors directement et sont consignées dans l'audit sous « Mise à jour auto du collecteur », avec qui l'a activée et quand. Seul ce type de demande passe : une commande fixe qui ne remplace le collecteur que sur les hôtes où il est déjà installé, et le programme envoyé doit être celui fourni avec le panneau en cours d'exécution (le noyau recalcule son empreinte). Tout le reste attend toujours une approbation.

---

## Quotas de trafic

### Le trafic mensuel du panneau ne correspond pas à celui de l'hébergeur

Les chiffres de la carte « Trafic » de la page d'hôte et du « Classement du trafic » de la vue d'ensemble viennent des compteurs cumulés de chaque interface, comptés ainsi :

- **Seules les interfaces de sortie comptent.** Les tunnels (WireGuard, OpenVPN, Tailscale), les ponts (`br0`, `vmbr0`), les sous-interfaces VLAN (`eth0.100`) et les membres d'agrégat portent le même trafic et ne sont pas comptés deux fois ; les interfaces virtuelles comme `lo`, `docker0` et `veth…` sont exclues. Pour facturer sur une seule interface, choisissez-la dans « Interface comptée » sous « Définir un quota ».
- **Les jours suivent le fuseau horaire de la machine qui exécute le panneau.** Si l'hébergeur facture dans un autre fuseau, le premier et le dernier jour de la période peuvent différer de quelques heures de trafic.
- **Le trafic pendant une déconnexion ou un redémarrage du panneau est rattrapé** ; lors d'un redémarrage de l'hôte, les quelques secondes entre le dernier relevé et le redémarrage sont perdues.
- **Le trafic consommé avant le raccordement au panneau ne peut pas être mesuré.** Saisissez dans « Définir un quota » la consommation de la période affichée par l'hébergeur et la période s'y aligne. Le calibrage ne vaut que pour la période en cours et expire avec elle ; changer le mode de facturation, l'interface ou le jour de remise à zéro l'efface aussi.

La facture de l'hébergeur fait foi.

### Les débits réseau sont plus bas après la mise à jour

Les débits réseau suivent désormais la même règle que le trafic mensuel et ne comptent que les interfaces de sortie. Auparavant, le trafic des tunnels et des ponts s'ajoutait à celui de l'interface physique : le même trafic était compté deux fois et les chiffres étaient trop élevés. L'historique enregistré avant la mise à jour garde l'ancienne règle.

### Je n'ai pas reçu d'alerte de trafic

Quand un seuil d'alerte (80 %, 95 % et 100 % par défaut) est atteint, ou que le quota sera dépassé au rythme actuel, une notification part vers les canaux abonnés à « Seuil d'alerte de trafic atteint » et « Dépassement du quota de trafic prévu » ; chaque seuil n'est envoyé qu'une fois par période. Les canaux existants sont cochés automatiquement lors de la mise à jour ; si vous les avez décochés, recochez-les dans « Paramètres → Notifications et bot ». La prévision attend au moins une journée complète de données dans la période.

---

## Alertes de ressources

### Quand les alertes de disque, de mémoire et de CPU sont-elles envoyées ?

Hostower se fonde sur les échantillons qu'il collecte déjà ; il n'exécute rien de plus sur l'hôte. Les seuils par défaut sont :

- **Disque** : un point de montage au-dessus de 90 % pendant 5 minutes ;
- **Mémoire** : utilisation au-dessus de 90 % pendant 5 minutes (les tampons et le cache ne comptent pas comme utilisés) ;
- **CPU** : utilisation au-dessus de 90 % pendant 10 minutes.

Un seul passage sous 90 % remet le compteur à zéro. Une fois l'alerte envoyée, le même problème n'est plus signalé tant que l'utilisation n'est pas redescendue (disque sous 85 %, mémoire et CPU sous 80 %) et restée ainsi 5 minutes ; une notification de retour à la normale part alors. Rien n'est évalué pendant qu'un hôte est hors ligne, et redémarrer le panneau ne renvoie pas les alertes encore en cours. Les seuils se modifient ; voir la question suivante.

Les notifications partent vers les canaux abonnés à « Disque presque plein », « Utilisation de la mémoire élevée » et « Utilisation du CPU élevée ». Les canaux existants sont cochés automatiquement lors de la mise à jour ; décochez-les dans « Paramètres → Notifications et bot » si vous n'en voulez pas.

### Les seuils d'alerte sont trop bas ou trop hauts : comment les changer ?

Ouvrez la carte « Seuils d'alerte » dans « Paramètres → Notifications et bot ». La première ligne est la valeur par défaut, valable pour tous les hôtes sans réglage propre. « Régler un hôte » permet de déplacer un seul seuil pour cet hôte, ou de choisir « Ne pas notifier » (par exemple pour une machine dont le CPU est toujours occupé). Un bouton « Seuils d'alerte » se trouve aussi au-dessus des graphiques de la page de l'hôte.

Vous ne réglez que le seuil et la durée ; le seuil de retour à la normale suit automatiquement : 5 % plus bas pour les disques, 10 % plus bas pour la mémoire et le CPU. Si vous relevez un seuil, les alertes déjà envoyées ne comptent plus, et franchir le nouveau seuil prévient à nouveau. Seul le propriétaire peut les modifier, et chaque modification est inscrite dans l'audit.

### Comment éviter d'être réveillé par les notifications la nuit ?

Modifiez le canal, activez « Heures calmes » et indiquez un début et une fin (la plage peut passer minuit, par exemple de 23:00 à 08:00). Pendant ce temps, seules les notifications urgentes partent : les plus graves, comme un hôte hors ligne ou un échec d'exécution, et les demandes en attente d'approbation. Les autres (hôte de nouveau en ligne, disque presque plein, etc.) sont gardées et envoyées en un seul résumé à la fin de la plage. Un redémarrage du panneau ne les perd pas.

Chaque canal a ses propres heures calmes : le téléphone peut rester silencieux la nuit pendant que le groupe continue de recevoir. Les heures suivent le fuseau horaire réglé dans l'interface au moment de l'enregistrement ; le formulaire l'affiche.

### Comment éviter une avalanche d'alertes quand je redémarre ou déplace un hôte ?

Ouvrez la page de l'hôte et, dans la ligne « Notifications » de la carte « Maintenance », choisissez « Mettre en maintenance » : 1 heure, 4 heures, jusqu'à demain matin ou l'heure de votre choix. D'ici là, aucune notification hors ligne, ressources, application, certificat ou site n'est envoyée pour cet hôte, et sa page comme la vue d'ensemble affichent « En maintenance ». La maintenance se termine d'elle-même, ou plus tôt avec « Terminer la maintenance ». S'il reste un problème à la fin, vous êtes prévenu comme d'habitude.

Les approbations, les résultats d'exécution, le trafic et les notifications de sécurité comme les connexions ne sont pas concernés. Un redémarrage lancé depuis le panneau donne automatiquement 15 minutes.

### Le disque est presque plein. Comment trouver ce qui le remplit et faire le ménage ?

Ouvrez l'onglet « Disque » de cet hôte (la notification « Utilisation du disque au-dessus de 90 % » y mène directement).

- **Ce qui prend de la place** : parcourez les dossiers niveau par niveau ; cliquez sur un nom pour descendre. Seule cette partition est mesurée, pendant une vingtaine de secondes au plus ; si un dossier est trop gros, ceux qui ne sont pas encore calculés sont signalés et s'ouvrent séparément.
- **Plus gros fichiers** : jusqu'à 30 fichiers de plus de 50 Mo sur cette partition ; cliquez sur un nom pour ouvrir son dossier dans « Fichiers ».
- **À nettoyer sans risque** : le cache des paquets, les anciens journaux systemd (les 200 derniers Mo restent), les fichiers temporaires inutilisés depuis 30 jours, les images Docker orphelines et le cache de build Docker. Cochez, soumettez ; l'exécution suit l'approbation. Avec des fichiers temporaires ou des éléments Docker, la demande est de niveau L2, car ce qui est supprimé ne revient pas.

Le panneau ne juge pas si autre chose peut être supprimé, et il n'y a pas de bouton « supprimer ce dossier ». Pour les coupables habituels : supprimez une à une les images inutilisées sur la page « Conteneurs » ; les très gros `*-json.log` sous `/var/lib/docker/containers/` sont des journaux de conteneurs, donnez au conteneur une taille maximale de journal (`logging.options.max-size` dans compose) et recréez-le, l'ancien journal disparaît avec.
Si le compte de connexion n'est ni root ni autorisé à utiliser sudo sans mot de passe, certains dossiers sont illisibles et les chiffres trop bas.

### Quand les rappels d'expiration de certificat sont-ils envoyés ?

Le panneau vérifie les certificats de chaque hôte toutes les 12 heures et envoie un rappel à 14, 7, 3 et 1 jour(s) de l'échéance, puis une fois après l'expiration ; un certificat renouvelé repart de zéro. Deux types de certificats sont examinés :

- **Ceux gérés par certbot** (Nginx + Let's Encrypt) : le panneau lit la date d'expiration indiquée par certbot ;
- **Les autres sites HTTPS** (certificat obtenu automatiquement par Caddy, ou certificat existant) : le panneau se connecte une fois au domaine du site, comme un visiteur, et lit la date d'expiration du certificat.

Caddy et certbot renouvellent normalement environ 30 jours avant l'échéance ; un rappel signifie donc en général que le renouvellement automatique échoue (enregistrement DNS modifié, port 80 bloqué). Ces sites ne sont pas vérifiés : les sites dont l'adresse est une IP, les sites auto-signés par Caddy, les sites accessibles uniquement depuis un réseau privé ou Tailscale, et les sites que le panneau ne peut pas joindre.

Les rappels sont envoyés aux canaux abonnés à « Certificat bientôt expiré ». Les canaux existants sont cochés automatiquement lors de la mise à jour ; si aucun canal n'est abonné, la vérification n'a pas lieu.

### Mon téléphone peut-il me prévenir dès qu’une demande attend une approbation ?

Oui. Sur le téléphone ou l’ordinateur qui doit recevoir les notifications, ouvrez Hostower, allez dans « Paramètres → Notifications et bot → Ajouter un canal », choisissez « Cet appareil », touchez « Activer les notifications » et autorisez-les quand le navigateur le demande. Une notification de test s’affiche ensuite : si vous la voyez, tout fonctionne.
Toucher une notification ouvre la demande concernée. Elle ne contient qu’un résumé ; l’approbation se fait toujours sur la page. Pour plusieurs appareils, ajoutez chacun depuis l’appareil lui-même.

- **iPhone et iPad** : dans Safari, touchez d’abord « Partager → Sur l’écran d’accueil », puis ouvrez Hostower depuis l’écran d’accueil et ajoutez-y le canal (iOS 16.4 ou plus récent). Hostower sur l’écran d’accueil est séparé de Safari : il faut se reconnecter la première fois.
- **Une adresse HTTPS est obligatoire**, les navigateurs l’imposent.
- **Rien n’arrive** : lisez la raison affichée sous le canal dans les paramètres. Chrome et la plupart des navigateurs Android passent par le service de Google ; un téléphone qui ne peut pas le joindre ne reçoit rien. Utilisez alors Telegram, Feishu, Discord ou l’e-mail. Après avoir effacé les données du site ou retiré l’autorisation, ajoutez de nouveau l’appareil.
- **Qui peut lire le contenu** : il est chiffré sur le panneau et seul cet appareil peut le déchiffrer. Le service push intermédiaire sait seulement qu’il y a une notification.

### Peut-on être prévenu avant l'expiration d'un hôte ? Comment le coût est-il calculé ?

Oui. Dans l'onglet « Résumé » d'un hôte, renseignez « Fournisseur et coût » : fournisseur, date d'expiration, périodicité, prix et page de renouvellement (tout est facultatif). Cela vaut aussi pour les hôtes déclarés dans le fichier de configuration, qui n'est pas modifié.

- **Rappels** : les canaux abonnés à « Hôte bientôt expiré » reçoivent un message à 30, 7, 3 et 1 jour(s), puis à l'expiration ; à partir de 7 jours pour un renouvellement mensuel. Les canaux existants sont abonnés automatiquement lors de la mise à niveau. Ces hôtes apparaissent aussi sous « À traiter » dans la vue d'ensemble.
- **Après le renouvellement** : cliquez sur « Renouvelé » pour repousser la date d'une période. Seule la fiche du panneau change, aucun paiement n'est effectué. Faites-le aussi en cas de paiement automatique, ou modifiez la date.
- **Coût** : le total mensuel figure sous la liste des hôtes de la vue d'ensemble, par devise et sans conversion. Les prix trimestriels, semestriels et annuels sont ramenés au mois ; « Sans renouvellement » n'est pas compté.

Vous saisissez tout vous-même : le panneau n'interroge pas le fournisseur et n'envoie rien à l'hôte. Seul le propriétaire voit ces données, et les dates suivent l'horloge de la machine où tourne Hostower. Supprimer l'hôte les efface.

### Serai-je prévenu si une application tombe ?

Oui. Toutes les 5 minutes, le panneau examine les applications conteneurisées installées depuis le catalogue sur chaque hôte et envoie « Application en panne » quand un conteneur a planté (code de sortie autre que 0, ou 137/143 lors d'un arrêt), redémarre en boucle, échoue à son propre contrôle de santé ou a complètement disparu.
L'alerte ne part qu'après deux contrôles de suite (environ 10 minutes) montrant le problème : un redémarrage rapide ou le téléchargement d'une image ne vous dérangera pas. Une fois rétablie, vous recevez « Application rétablie ».

Ne comptent pas comme des problèmes : les applications que vous avez arrêtées vous-même dans le panneau, la durée d'une requête en cours sur l'application (démarrage/arrêt, mise à jour, modification des réglages, désinstallation), les anciennes instances déjà déplacées vers un autre hôte et les outils en ligne de commande (pas de conteneur permanent).
Les applications d'un hôte hors ligne ne sont pas contrôlées ; la mise hors ligne a sa propre notification.

Les notifications vont aux canaux abonnés à « Application en panne » et « Application rétablie ». Les canaux existants sont cochés automatiquement lors de la mise à jour ; si aucun canal n'est abonné, le contrôle n'a pas lieu. Il ne lit que l'état des conteneurs, jamais les journaux ni les données des applications.

### Suis-je prévenu quand un site ne s'ouvre plus ?

Oui. Toutes les 5 minutes, le panneau ouvre la page d'accueil des sites Caddy et Nginx de la page « Réseau » comme un visiteur ordinaire. Si un site est injoignable, a un mauvais certificat ou renvoie 5xx (502 par exemple) deux fois de suite (environ 10 minutes), vous recevez « Site inaccessible », puis « Site rétabli » quand il revient. Les réponses 4xx sont considérées comme normales, car beaucoup de sites demandent d'abord une connexion. Le dernier résultat et le temps de réponse s'affichent sous l'adresse du site.

Ne sont pas vérifiés : les sites sur une adresse IP, les domaines qui pointent vers une adresse privée, les hôtes hors ligne et les sites dont vous avez coupé la vérification (le bouton en forme de cœur sur la ligne du site). La requête ne porte aucun identifiant et le contenu de la page n'est pas lu. Lors de la mise à jour, ces deux notifications sont cochées automatiquement sur les canaux existants ; si aucun canal n'y est abonné, rien n'est vérifié.

### Saurai-je si quelqu'un se connecte à un hôte avec ma clé ?

Oui. Toutes les 10 minutes, le panneau lit le journal des connexions SSH de chaque hôte. Quand une adresse jamais vue apparaît, il envoie « Connexion à un hôte depuis une nouvelle adresse » avec l'hôte, le compte, la source, le mode d'authentification et l'heure ; « Connexions », sur la page de l'hôte, la marque aussi « Nouvelle source ».
Si ce n'était pas vous, remplacez tout de suite les clés et le mot de passe de ce compte et cherchez des clés publiques inconnues dans `~/.ssh/authorized_keys`.

La première fois que le panneau examine un hôte, toutes les sources existantes sont considérées comme connues : vous ne recevez pas une avalanche de messages. Les adresses d'un même réseau (IPv4 /24, IPv6 /64) comptent pour une seule source, donc une connexion domestique qui change d'adresse ne vous alerte en général pas sans cesse. Les connexions du panneau et les terminaux ouverts dans le panneau ne comptent pas. Une source absente pendant 180 jours est oubliée et signalée de nouveau à son retour.
Lire tout le journal demande root ou sudo sans mot de passe ; sinon, seules les connexions ayant ouvert un terminal sont visibles. Si aucun canal n'est abonné, rien n'est vérifié.

### Comment savoir qui est connecté au panneau ?

« Paramètres → Sécurité → Appareils connectés » liste les sessions actuellement ouvertes : l’appareil et le navigateur, l’adresse d’origine, la méthode de connexion, la date de connexion et la dernière utilisation. Celle que vous utilisez est signalée. Les autres peuvent être déconnectées une par une, avec effet immédiat ; leurs terminaux et leurs pages ouverts sont coupés en moins de trente secondes.
Quand un appareil ou une adresse se connecte avec succès pour la première fois, une notification « Nouvel appareil connecté au panneau » est envoyée (abonnement par défaut). Le même navigateur sur le même système compte comme le même appareil, et le même réseau (IPv4 /24, IPv6 /64) comme la même adresse. Ce qui n’a pas été vu depuis 180 jours est oublié, puis signalé de nouveau à son retour.
Si vous n’en reconnaissez pas un, déconnectez-le d’abord, puis changez votre mot de passe et vérifiez vos Passkeys et votre application d’authentification ; dans le doute, utilisez « Révoquer toutes les sessions ». Le nom de l’appareil vient de ce que le navigateur déclare lui-même et peut être falsifié : il n’est donné qu’à titre indicatif.

### Comment envoyer les métriques vers Prometheus ou Grafana ?

Allez dans Paramètres → Sécurité → Point d'accès aux métriques et cliquez sur Émettre (après avoir vérifié votre identité), puis copiez le jeton et la configuration affichée en dessous dans le fichier de configuration de Prometheus. Le jeton n'est affiché qu'une fois ; en cas de perte, réémettez-le : l'ancien cesse aussitôt de fonctionner.

Ce jeton ne permet que de lire `/metrics` et ne fonctionne sur aucun autre point d'accès. La sortie contient les données d'échantillonnage que le panneau possède déjà (état en ligne, version du système, CPU, mémoire, disques, réseau, utilisation des conteneurs, trafic consommé, alias des hôtes) ; la collecte n'exécute aucune commande sur les hôtes. 30 collectes par minute au maximum, ce qui suffit pour l'intervalle habituel de 15 secondes ou d'une minute de Prometheus.

Une réponse 401 signifie que le jeton est incorrect ou qu'aucun n'a été émis. Une réponse 429 signifie que la collecte est trop fréquente, ou qu'un mauvais jeton a été essayé de nombreuses fois en peu de temps ; attendez une minute.

---

## Test de débit et détection de fuites

### La détection de fuites indique pour WebRTC « Le port STUN du panneau n'a reçu aucune requête de cet appareil ». Que faire ?

Pendant la vérification, le panneau ouvre le port UDP 3478 pendant une minute et répond aux requêtes STUN du navigateur, ce qui révèle l'adresse publique obtenue par WebRTC. Si aucune requête n'est arrivée, deux cas sont possibles :

- Le client proxy a bloqué l'UDP de WebRTC. Rien ne fuit alors, vous pouvez laisser ainsi.
- Le port UDP 3478 du panneau n'est pas joignable de l'extérieur. Autorisez `3478/udp` dans le pare-feu de l'hôte qui fait tourner le panneau ; si le panneau tourne dans un conteneur, ajoutez aussi `"3478:3478/udp"` aux `ports` de `compose.yaml`. Si le domaine du panneau passe par le proxy Cloudflare (nuage orange), l'UDP ne passe pas et cette vérification est impossible.

L'adresse de sortie est l'adresse source que le panneau voit sur la connexion : elle ne représente ce que voient les sites que si le panneau est lui aussi ouvert via le proxy.

### Comment détecter une fuite DNS ?

Une fuite DNS, c’est quand votre trafic passe par le proxy alors que les requêtes de noms partent toujours vers le résolveur de votre opérateur local, qui voit ainsi quels domaines vous visitez. Pour que le panneau le repère, votre appareil doit interroger un nom auquel seul le panneau peut répondre ; deux préparatifs sont donc nécessaires (propriétaire uniquement) :

1. Chez votre domaine, ajoutez un enregistrement NS qui pointe un sous-domaine dédié vers le nom d’hôte du panneau, par exemple `dnscheck.example.com  NS  panel.example.com`.
2. Sur la page Test de débit, ouvrez « Réglages du test DNS » en bas de la carte « Détection de fuites pour cet appareil », saisissez ce sous-domaine et enregistrez.

Ensuite, « Lancer la vérification » ajoute une ligne DNS listant les résolveurs d’où sont parties vos requêtes. Pendant un test, le panneau ouvre le port UDP 53 pendant une minute : autorisez `53/udp` dans le pare-feu de l’hôte du panneau. Si le panneau tourne dans un conteneur, publiez aussi le port ; le port 53 de l’hôte est souvent occupé par le service de résolution du système, et publier sur l’adresse publique évite le conflit, par exemple `203.0.113.10:53:53/udp`.

« DNS des hôtes », dans la même carte, teste un hôte : le panneau lui fait résoudre un nom aléatoire (commande en lecture seule) et indique de quel résolveur la requête est partie.

Ce point observe le chemin qu’emprunte l’appareil lui-même pour résoudre les noms. Quand le navigateur ouvre les pages via un proxy HTTP ou SOCKS, c’est le proxy qui résout les noms et ce chemin n’est pas utilisé ; en mode TUN, vous devriez voir ici le résolveur côté proxy.

---

## Mettre à jour Hostower

### Dois-je déplacer la base de données pour passer de v0.43.0 à v0.44.0 ?

En général, non. Les versions Linux et les images officielles intègrent SQLite 3.55.0 en C, mis à jour avec le programme signé. Aucune installation ou mise à jour de SQLite sur l’hôte, ni export ou import des données, n’est nécessaire. Le schéma reste en version 44. Le changement de moteur ne crée donc aucun instantané automatique.

- **Avant la mise à jour**, arrêtez le panneau, copiez tout le répertoire de données (`/data` par défaut dans le conteneur) et conservez toute clé principale externe à part. Gardez `hostower.db-wal` et les autres fichiers ensemble. Un seul panneau doit écrire dans la base. Après la mise à jour habituelle, vérifiez la version active dans **Paramètres**. `hostower version` affiche la version du programme invoqué et celle de SQLite.
- **Si le chemin contient `#`, `?` ou `%HH` (par exemple `%20`)**, l’ancienne version a pu écrire ailleurs. Avant la mise à jour, créez une sauvegarde chiffrée avec l’ancien `hostower backup` et testez `hostower restore` dans un autre répertoire vide sans caractères spéciaux. Si la base manque, retrouvez l’original sans créer de fichier vide. La nouvelle version suspend la création si elle repère des données existantes sans `hostower.db` à l’endroit prévu.
- **Avant un retour manuel**, ramenez les connexions multiples à une configuration compatible depuis le nouveau panneau. Les anciens modèles risquent de les écraser. Désactivez les mises à jour automatiques, arrêtez le panneau et refaites une sauvegarde. Après une mise à jour depuis le panneau, déplacez tout le dossier `update/` hors du répertoire de données et conservez-le. L’hôte comme le conteneur pourraient sinon relancer la copie plus récente. Démarrez le programme ou l’image v0.43.0 avec les mêmes données et la même clé principale. Le schéma étant inchangé, `rollback` est inutile.

### Les nouvelles fonctionnalités n'apparaissent pas après une mise à jour

Hostower est une application monopage. Après le redémarrage du serveur sur une nouvelle version, les pages ouvertes se reconnectent automatiquement et **Paramètres** affiche le nouveau numéro de version, mais le code de la page lui-même est toujours l'ancien. Forcez une fois l'actualisation avec `Ctrl+F5` (`Cmd+Shift+R` sur Mac).

### Le panneau ne démarre plus après une mise à jour, ou je veux revenir à une ancienne version : que faire ?

Quand une nouvelle version doit mettre à niveau la structure de la base de données, elle garde d'abord un instantané dans `db-snapshots/`, dans le répertoire de données (les 3 derniers sont conservés). Si l'instantané ne peut pas être enregistré (disque plein, par exemple), rien n'est mis à niveau et vos données restent telles quelles.

- **Vous avez mis à jour depuis Paramètres → Mises à jour et la nouvelle version ne démarre pas** : au démarrage suivant, le panneau revient automatiquement à la version précédente. Si la nouvelle version avait déjà mis à niveau la base, l'instantané est aussi remis en place. L'échec est inscrit au journal d'audit et envoyé en notification. Les mises à jour automatiques ignorent ensuite cette version ; vous pouvez toujours la réessayer à la main.
- **Ne restaurez l’instantané précédant la mise à jour que si un changement de schéma empêche l’ancienne version d’ouvrir la base.** Arrêtez le panneau, remettez l’ancienne image ou l’ancien programme, puis exécutez les commandes suivantes.

```bash
docker compose run --rm hostower rollback                 # liste les instantanés et la version d'origine de chacun
docker compose run --rm hostower rollback <instantané>     # remet celui-ci en place
```

La base remplacée est déplacée dans `db-snapshots/replaced-<heure>/` et n'est jamais supprimée. Les modifications et les entrées d'audit postérieures à l'instantané n'existent que là. Supprimez-la vous-même quand vous n'en avez plus besoin.

### Pourquoi Paramètres indique-t-il « Aucune source de mise à jour n'est configurée pour cette version » ?

Les mises à jour automatiques ne fonctionnent que pour les versions officielles, car elles vérifient la signature de publication avec la clé publique de publication. Un binaire compilé soi-même n'a pas de clé de publication ; mettez-le à jour en remplaçant vous-même le binaire ou l'image.

### Où se trouve le mot de passe initial ?

Dans le fichier `initial-password` du répertoire de données ; il n'est jamais écrit dans les journaux. Avec Docker :

```bash
sudo cat data/initial-password   # à lancer dans le répertoire qui contient compose.yaml
```

Après vous être connecté, changez le mot de passe et ajoutez une Passkey ou une application d'authentification dès que possible. Si toutes les méthodes de connexion sont perdues, lancez `hostower auth reset-password` sur le serveur.

### Comment voir ce qui a été fait dans une session de terminal ?

Dans Activité, ouvrez l'entrée « Ouvrir un terminal interactif » correspondante pour revoir la session : vous pouvez déplacer le curseur et changer la vitesse ; les pauses de plus de 1,5 seconde sont raccourcies. Vous pouvez aussi télécharger l'enregistrement (format asciicast) et le lire avec `asciinema play`.

L'enregistrement ne contient que la sortie du terminal. La saisie clavier n'est pas enregistrée à part, car elle peut contenir des mots de passe. Si le disque du panneau est plein et que l'enregistrement ne peut pas être écrit, le terminal est déconnecté aussitôt.

### Comment garder une copie de l’audit sur une autre machine ?

Dans Paramètres → Sécurité → Transfert de l’audit, choisissez syslog ou Webhook, indiquez le récepteur, vérifiez votre identité et enregistrez. Dès lors, chaque enregistrement d’audit y est aussi envoyé (avec son numéro de séquence et son empreinte). Si la machine du panneau est compromise, l’audit local peut être falsifié ; la copie déjà envoyée, non.

- **syslog** : écrivez `hôte:port` et choisissez TLS, TCP ou UDP. Les messages sont au format RFC 5424, avec le JSON de l’enregistrement comme corps.
- **Webhook** : le panneau envoie en POST `{"source":"hostower","records":[…]}`, 50 enregistrements au plus à la fois ; un jeton facultatif est placé dans l’en-tête `Authorization: Bearer`. Seule une réponse 2xx vaut réception.

Un récepteur injoignable n’affecte en rien le fonctionnement du panneau : les enregistrements s’accumulent puis sont envoyés dans l’ordre à son retour (un même enregistrement peut arriver deux fois ; dédupliquez sur `seq`). Seuls les enregistrements écrits après l’activation sont envoyés, jamais l’historique. UDP, TCP et `http://` ne sont pas chiffrés : à n’utiliser que sur un réseau interne ou dans un tunnel.

### Comment éviter de laisser une clé de longue durée sur mes hôtes ? (Certificats SSH de courte durée)

Dans l'onglet Réseau de l'hôte, cliquez sur « Activer les certificats de courte durée » dans la carte « Connexion SSH ». C'est une requête que vous approuvez : elle écrit sur l'hôte la clé publique de la clé de signature du panneau (CA) et fait en sorte que sshd lui fasse confiance. Ensuite, à chaque connexion à cet hôte, le panneau signe un certificat valable 5 minutes, puis le jette.

- Une fois la requête exécutée, cliquez sur « Reconnecter » ; la carte affiche « Certificat de courte durée » quand il est utilisé. Si elle indique que la connexion a encore utilisé la clé, la raison du refus du certificat est affichée à côté.
- Le panneau ne peut pas se retrouver bloqué : si le certificat n'est pas accepté, il revient à l'ancienne clé.
- Une fois le certificat utilisé, vous pouvez cliquer sur « Retirer l'ancienne clé » pour la supprimer du fichier `authorized_keys` de l'hôte ; laissez-la si vous voulez une solution de repli. Après le retrait, la clé de signature du panneau est le seul moyen de se connecter à cet hôte : elle se trouve dans le répertoire de données, pensez à le sauvegarder.
- Prérequis : OpenSSH 8.2 ou plus récent sur l'hôte, un compte de connexion root ou disposant de sudo sans mot de passe, et une horloge exacte. L'hôte sur lequel tourne le panneau ne passe pas par SSH et ne peut pas l'utiliser.
- Pour désactiver, cliquez sur « Désactiver les certificats de courte durée ». Le panneau ne désactive réellement qu'après une connexion réussie avec la clé.

### Un service ne démarre pas. Comment voir pourquoi et le redémarrer depuis le panneau ?

Ouvrez l'onglet « Services » de cet hôte. Les services en échec viennent en premier ; cliquez sur un nom pour voir la cause de l'arrêt, sa consommation et les 200 dernières lignes de son journal, sans ouvrir de terminal.
Démarrer, arrêter, redémarrer et le réglage au démarrage créent chacun une demande, exécutée une fois approuvée, comme tout le reste. La page s'actualise ensuite deux fois d'elle-même, car certains services ne s'arrêtent qu'une ou deux secondes après leur démarrage.

- **Services qui peuvent vous enfermer dehors** : pour SSH, le réseau, le pare-feu, les tunnels privés, le moteur de conteneurs et le panneau lui-même, l'arrêt ou le redémarrage explique d'abord les conséquences, et la demande est de niveau L2 : vous confirmez votre identité sur place.
- **« À la demande »** : un tel service n'a pas de réglage au démarrage, car un autre service, une minuterie ou un socket le lance ; il n'y a donc pas d'interrupteur.
- **Journal vide ou incomplet** : le compte de connexion doit avoir sudo sans mot de passe (ou appartenir au groupe `systemd-journal`) pour lire tous les journaux.
- **Aucune liste** : seul systemd est pris en charge. Les systèmes qui utilisent OpenRC, comme Alpine, l'indiquent ; passez alors par le terminal.

### Comment mettre à jour les paquets système ou redémarrer un hôte depuis le panneau ?

La carte **Maintenance** de l'**Aperçu** de l'hôte vérifie l'hôte avec une commande en lecture seule, sans avoir à se connecter au serveur :

- **Compte de connexion** : s'il est root, s'il a sudo sans mot de passe, s'il est dans le groupe docker.
- **Nom d'hôte** : s'il se résout. Sinon, sudo affiche `unable to resolve host` à chaque fois. **[Corriger]** l'ajoute à `/etc/hosts` (`127.0.1.1`) ; la demande est L1.
- **Mises à jour système** : combien de paquets peuvent être mis à jour et combien sont des mises à jour de sécurité ; la liste peut être dépliée. **[Mettre à jour]** rafraîchit les listes de paquets puis met tout à jour (apt `full-upgrade`, dnf `upgrade`), en gardant les fichiers de configuration actuels de l'hôte s'ils ont changé ; la demande est L1. apt et dnf sont pris en charge.
- **Redémarrage** : si le système demande un redémarrage et quels paquets l'ont demandé (`/run/reboot-required` sur Debian et Ubuntu). **[Redémarrer]** soumet une demande L2 ; le redémarrage commence une minute après l'approbation (`shutdown -r +1`).

Toutes ces actions exigent que le compte de connexion soit root ou ait sudo sans mot de passe. Chacune crée une demande, et l'approbation montre la commande exacte. Sur un hôte à sensibilité **élevée**, le niveau monte encore d'un cran.

### Comment faire pour que le panneau se sauvegarde automatiquement ?

Activez-le dans « Paramètres → Panneau → Sauvegarde automatique » : choisissez une phrase secrète (au moins 12 caractères), l'heure et le nombre de sauvegardes à garder, puis confirmez votre identité à l'enregistrement. Le panneau se sauvegarde ensuite chaque jour dans `panel-backups/` du répertoire de données et relit chaque fichier pour le vérifier. Vous pouvez aussi cliquer à tout moment sur « Sauvegarder maintenant ». Une sauvegarde contient la base de données, la clé maîtresse, l'audit et les enregistrements de terminal, dans le même format que `hostower backup` en ligne de commande.

- **Notez la phrase secrète ailleurs que dans le panneau.** Le panneau la conserve chiffrée, ne s'en sert que pour créer les sauvegardes et ne l'affiche plus jamais. Si elle est perdue, les sauvegardes sont irrécupérables. Si vous la changez, les sauvegardes précédentes demandent toujours l'ancienne.
- **Copiez vous-même les fichiers ailleurs.** Ils sont sur la même machine que le panneau et disparaissent avec elle. Ils contiennent la clé maîtresse et ne peuvent donc pas être téléchargés depuis la page web ; récupérez-les sur le serveur :

```bash
docker compose cp hostower:/data/panel-backups ./panel-backups      # installation en conteneur : dans le répertoire de compose.yaml
sudo cp -r /var/lib/hostower/panel-backups ./                       # binaire lancé directement : indiquez votre répertoire de données
```

- **La restauration se fait en ligne de commande** avec `hostower restore` ; voir la question suivante.
- En cas d'échec, une notification est envoyée (« Échec de la sauvegarde du panneau », abonnement par défaut) et la page des paramètres en indique la raison. Si l'espace libre est insuffisant, rien n'est écrit.
- Si le panneau était arrêté à l'heure prévue, la sauvegarde est faite après le démarrage suivant.
- **Le nombre à garder se change à tout moment** (de 1 à 60). Si vous le baissez, les sauvegardes automatiques plus anciennes sont supprimées dès l'enregistrement ; celles faites en ligne de commande ne sont jamais nettoyées automatiquement.
- **Supprimez directement dans la liste celles dont vous n'avez plus besoin**, y compris celles faites en ligne de commande. Votre identité est vérifiée avant, et une sauvegarde supprimée ne se récupère pas.

### Comment sauvegarder le panneau, ou le déplacer vers une autre machine ?

Sur le serveur, lancez `hostower backup` et saisissez deux fois une phrase secrète à l'invite (10 caractères au minimum ; la saisie n'est pas affichée) :

```bash
docker compose exec hostower hostower backup        # avec un déploiement en conteneur, à lancer dans le répertoire de compose.yaml
sudo -u hostower HOSTOWER_DATA=/var/lib/hostower hostower backup   # si vous lancez directement le binaire, remplacez par votre répertoire de données
```

Le panneau continue de fonctionner. Le fichier de sauvegarde est écrit par défaut dans `panel-backups/` du répertoire de données (`-o` permet de choisir un autre emplacement) et contient la base de données, la clé maîtresse, la copie fichier et les archives de l'audit, ainsi que les enregistrements de terminal ; ajoutez `--no-recordings` pour exclure les enregistrements. Le fichier entier est chiffré avec la phrase secrète, qui n'est stockée nulle part : **si vous la perdez, la sauvegarde ne peut pas être restaurée**. Le fichier de sauvegarde plus la phrase secrète équivalent à tous les identifiants des hôtes : conservez-les séparément.

Pour passer à une nouvelle machine : installez-y la même version ou une version plus récente, **ne la démarrez pas encore** (ou arrêtez-la d'abord), copiez le fichier de sauvegarde, puis :

```bash
hostower restore hostower-20261201-030000.htbk
```

Si le répertoire de données contient déjà des données, la commande refuse ; ajoutez `--force` pour continuer : les données existantes sont déplacées dans un répertoire `pre-restore-<date>` au lieu d'être supprimées. Démarrez le panneau une fois la restauration terminée. Une sauvegarde issue d'une version plus récente ne peut pas être restaurée ; mettez d'abord le programme à jour.

Si l'adresse d'accès (le domaine) change, les Passkeys sont liées à l'ancien domaine : connectez-vous avec le mot de passe et ajoutez-les de nouveau. Les hôtes gérés ne nécessitent aucun changement ; les identifiants SSH et les clés d'hôte sont dans la sauvegarde.

Pour des sauvegardes planifiées par script, placez la phrase secrète dans un fichier que vous seul pouvez lire et indiquez-le avec `--passphrase-file`. Chaque sauvegarde et chaque restauration est inscrite dans l'audit.
