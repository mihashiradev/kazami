---
title: Hôtes, services et conteneurs
description: Comment ajouter un serveur et où trouver ses graphiques, ses programmes, ses conteneurs et ses logs.
---

## Liste des hôtes

La section **Hôtes** montre toutes les machines où tourne l’agent. En haut, vous voyez combien d’hôtes sont en ligne et combien sont hors ligne.

![Liste des hôtes sous forme de vignettes](hosts.jpg)

- **Vignettes**, **Tableau** ou **Carte** : trois façons d’afficher la même liste. Sur la carte, chaque hôte est un carré coloré selon la métrique choisie.
- Filtres : par projet, **À surveiller**, **Hors ligne**. La recherche porte sur le nom, l’OS, l’IP et les tags.
- Un hôte est à surveiller s’il est muet ou si l’un de ses conteneurs a un problème.

La liste s’actualise toute seule : un conteneur en échec y apparaît en quelques secondes. Un hôte est **hors ligne** quand son agent n’a rien envoyé depuis 90 secondes.

## Ajouter un hôte

Cliquez sur **Ajouter un hôte** pour ouvrir un assistant en quatre étapes.

1. **Méthode.** `docker run` : une seule commande sur le serveur. **Docker Compose** : un service pour votre fichier Compose. **Votre propre source OTLP** : si vous avez déjà un OpenTelemetry Collector ou un SDK.
2. **Détails.** Le nom de l’hôte (en général, le hostname de la machine) et le projet.
3. **Installation.** Copiez la commande et lancez-la sur le serveur. La clé d’envoi y figure déjà.
4. **Vérification.** Kazami attend les premières données de l’agent et vous prévient quand l’hôte apparaît.

![Assistant d’ajout d’un hôte](add-host.jpg)

> **Important.** L’agent a besoin d’accéder au socket Docker pour voir les conteneurs. Si l’hôte n’en a pas, vous pouvez vous passer de cet accès : les métriques du système arriveront quand même.

### Ce que fait l’agent

- **Il ne fait que lire.** Les disques du serveur lui sont montés sans droit d’écriture, et il se contente d’interroger Docker. Il ne démarre et n’arrête des conteneurs que si vous [l’autorisez](#gestion-des-conteneurs) vous-même sur le serveur.
- **Il n’attend rien de l’extérieur.** L’agent envoie lui-même les données au hub, vous n’avez aucun port à ouvrir sur le serveur.
- **Il garde les données pendant une coupure.** Tant que le hub est injoignable, l’agent écrit les données sur le disque (jusqu’à 256 Mo) et les envoie au retour de la connexion. C’est à cela que sert le volume `kazami-agent` de la commande : ne le retirez pas.

Un disque branché après le démarrage de l’agent apparaît sur les graphiques après `docker restart kazami-agent`.

### Paramètres de l’agent

Ce sont des variables d’environnement dans la commande. Seules les deux premières sont obligatoires.

| Variable | Rôle |
| --- | --- |
| `KAZAMI_HUB` | Adresse du hub |
| `KAZAMI_TOKEN` | La clé donnée par l’assistant |
| `KAZAMI_HOSTNAME` | Nom de l’hôte dans Kazami ; à défaut, le hostname du serveur |
| `KAZAMI_TAGS` | Tags séparés par des virgules, huit au maximum |
| `KAZAMI_PROJECT` | Nom court du projet, si la clé n’est liée à aucun projet |
| `KAZAMI_BUFFER_MB` | Espace disque à utiliser tant que le hub est injoignable, 256 par défaut |
| `KAZAMI_CA_FILE` | Fichier avec le certificat de votre propre autorité, si le hub en utilise une |
| `KAZAMI_HUB_PIN` | Empreinte de la clé d’un hub qui a signé lui-même son certificat |
| `KAZAMI_ACTIONS` | `true` permet de démarrer, d’arrêter et de redémarrer les conteneurs de ce serveur, voir plus bas |
| `KAZAMI_DOCKER_SOCKET` | Où trouver Docker ou Podman, `/var/run/docker.sock` par défaut |
| `KAZAMI_SCRAPE_ALLOW` | Les autres adresses que l’agent peut interroger, par exemple `10.0.5.0/24,10.0.7.3`. Par défaut, uniquement son propre serveur. `off` interdit toute collecte |
| `KAZAMI_LOGS_ALLOW` | Les autres dossiers où l’agent peut lire des fichiers de logs, par exemple `/srv/shop/logs,/opt/app/logs`. Par défaut, uniquement `/var/log`. `off` interdit toute lecture de fichiers |
| `KAZAMI_CHECKS_ALLOW` | Les autres réseaux privés où l’agent peut [vérifier des adresses](checks#qui-vérifie), par exemple `10.0.5.0/24`. `off` interdit toute vérification |
| `KAZAMI_PROCESSES` | Ce qu’il faut collecter sur les [processus](#processus) : `on`, les noms des programmes (par défaut) ; `args`, les arguments en plus ; `off`, rien |
| `KAZAMI_SMART` | `true` pour interroger les disques sur leur santé. Il faut des droits supplémentaires, voir plus bas |
| `KAZAMI_WATCH_…` | Qui cet agent prévient [si le hub lui-même tombe en panne](alerts#si-le-hub-lui-même-tombe-en-panne) |
| `KAZAMI_HUB_CONNECT` | Où se connecter à la place de l’adresse du hub, par exemple `127.0.0.1:443` pour un agent installé à côté du hub |

### Un serveur sans Docker

L’agent est un programme unique, il peut donc aussi tourner comme service systemd. Placez `kazami-agent` dans `/usr/local/bin` et le fichier de service fourni, `kazami-agent.service`, dans `/etc/systemd/system`, puis écrivez l’adresse du hub et la clé dans `/etc/kazami-agent.env`. Lancez ensuite `systemctl enable --now kazami-agent`.

### Podman

L’agent voit les conteneurs de Podman 4 et des versions suivantes comme ceux de Docker. Activez d’abord sur le serveur le socket Podman et le démarrage des conteneurs après un redémarrage :

```bash
sudo systemctl enable --now podman.socket podman-restart
```

Prenez ensuite la commande de l’assistant, remplacez `docker run` par `sudo podman run`, et les lignes `--restart` et `docker.sock` par celles-ci :

```bash
  --restart always \
  --security-opt label=disable \
  -v /run/podman/podman.sock:/var/run/docker.sock:ro \
```

La ligne `label=disable` est nécessaire là où SELinux est actif : sans elle, il bloque l’accès de l’agent au socket. Si l’agent tourne comme service systemd, il suffit de mettre `KAZAMI_DOCKER_SOCKET=/run/podman/podman.sock` dans `/etc/kazami-agent.env`.

**Conteneurs d’un utilisateur ordinaire.** Chaque utilisateur a son propre Podman, et l’agent n’en consulte qu’un seul. Lancez `systemctl --user enable --now podman.socket` sous le compte de cet utilisateur, montez le socket `/run/user/1000/podman/podman.sock` (avec le numéro de l’utilisateur au lieu de 1000) et ajoutez `--cap-add DAC_OVERRIDE` à la commande : sans ce droit, impossible d’ouvrir le socket d’un autre utilisateur.

### Santé des disques

L’agent voit d’emblée les grappes mdraid et les pools ZFS : si une grappe a perdu un disque, si une reconstruction est en cours. Pour interroger un disque lui-même sur sa santé (SMART), il lui faut davantage de droits, c’est pourquoi cette option est désactivée par défaut.

- **Un nouvel hôte** : activez **Santé des disques (SMART)** dans l’assistant.
- **Le serveur du hub** : relancez le script d’installation avec `--smart`.
- **L’agent tourne déjà** : supprimez le conteneur et relancez la même commande avec les lignes ci-dessous. La clé et le volume restent les mêmes.

```bash
  --cap-add SYS_RAWIO --cap-add SYS_ADMIN \
  --device-cgroup-rule 'b 8:* r' \
  --device-cgroup-rule 'b 259:* r' \
  --device-cgroup-rule 'c 10:249 r' \
  -e KAZAMI_SMART=true \
```

Pour le service systemd, ajoutez `KAZAMI_SMART=true` à `/etc/kazami-agent.env`, lancez `systemctl edit kazami-agent`, écrivez les lignes ci-dessous et redémarrez le service :

```ini
[Service]
CapabilityBoundingSet=CAP_SYS_RAWIO CAP_SYS_ADMIN
```

> **Important.** `SYS_ADMIN` est un droit étendu, proche de ceux d’un administrateur système. L’agent ne s’en sert que pour lire, mais si c’est trop pour vous, laissez SMART désactivé : les grappes et les pools restent visibles sans lui.

L’agent interroge les disques toutes les 10 minutes et ne réveille pas ceux qui sont en veille. Tant qu’un disque est en veille, vous voyez sa dernière réponse. Avec SMART, vous obtenez aussi l’espace et les erreurs des pools ZFS.

Les disques SAS et les disques derrière un contrôleur RAID matériel ne sont pas visibles. Les disques virtuels n’ont pas d’état de santé.

### Cartes graphiques

- **AMD et Intel** fonctionnent sans aucun réglage. Pour Intel, l’utilisation est la part du temps où la carte n’était pas en veille.
- **NVIDIA** demande le pilote et NVIDIA Container Toolkit. Activez **Carte graphique NVIDIA** dans l’assistant ou ajoutez `--gpus all` à la commande. Pour le service systemd, le pilote et son programme `nvidia-smi` suffisent.

L’agent ne réveille pas une carte en veille : son utilisation est alors de zéro.

## Page d’un hôte

Ouvrez un hôte de la liste pour voir toutes ses métriques : CPU, mémoire, disque, réseau, load average et température. Et, si le serveur en a, les cartes graphiques, les ventilateurs et la batterie. La période des graphiques se choisit en haut de la page (1 h, 6 h, 24 h, 7 j) ; les données s’actualisent toutes seules.

![Page d’un hôte : graphiques et événements](host.jpg)

Glissez sur un graphique pour sélectionner une plage de temps : elle est mise en évidence sur tous les graphiques, et le bouton **Logs de cette plage** ouvre les logs de l’hôte exactement pour ce moment.

Le bouton **Zoomer** n’affiche que cette plage.

Les graphiques sont empilés sur un même axe de temps : survolez l’un d’eux pour voir ce que faisaient les autres au même instant. La ligne en pointillés montre la même heure la veille, ou une semaine plus tôt pour les périodes de plus d’un jour. Si l’hôte est resté muet, ce moment est marqué en rouge sur tous les graphiques.

À droite des graphiques se trouvent les événements de l’hôte, les conteneurs qui le chargent le plus, l’état de ses disques, les logs collectés et les caractéristiques du serveur.

### Processus

Sous les graphiques du CPU et de la mémoire, vous voyez quels programmes chargeaient le serveur. Glissez sur un pic, et la liste montre qui l’a provoqué, même si c’était la nuit dernière. Sans sélection, elle porte sur les cinq dernières minutes.

- **Une ligne correspond à un programme.** Vingt processus `php-fpm` dans un même conteneur tiennent en une ligne, avec le nombre 20.
- **À côté du nom** figure le conteneur, avec un lien, ou l’unité systemd.
- **CPU** : la moyenne sur la durée choisie, 100 % correspond à un cœur. **Mémoire** : la valeur la plus haute sur cette durée ; ce que les processus d’un même programme partagent n’est compté qu’une fois.
- **Seulement ce qui compte.** L’agent envoie les dix premiers en CPU et les dix premiers en mémoire, à partir de 1 % d’un cœur ou de 50 Mo. Un programme absent de la liste peut donc quand même tourner sur le serveur.
- **Les processus courts**, comme les étapes d’un build, apparaissent dans la charge du programme qui les a lancés.

La page d’un conteneur a la même liste si plusieurs programmes y tournent. Pour un tableau de bord, il existe les métriques prédéfinies **CPU des processus** et **Mémoire des processus**, et vous pouvez demander à Kazami AI : « qu’est-ce qui chargeait db-01 à trois heures du matin ? ».

Par défaut, l’agent n’envoie que les noms des programmes, car les arguments peuvent contenir des mots de passe. Si vous avez besoin des arguments, définissez `KAZAMI_PROCESSES=args` sur le serveur lui-même. Avant tout envoi, l’agent masque ce qui ressemble à un mot de passe, mais personne ne peut reconnaître tous les secrets. `KAZAMI_PROCESSES=off` désactive cette collecte. Aucun de ces deux réglages ne peut être changé depuis le hub.

Le noyau n’indique ce que les processus lisent et écrivent sur les disques qu’avec le droit `SYS_PTRACE` : ajoutez `--cap-add SYS_PTRACE` à la commande de l’agent. Ce droit permet de lire la mémoire de n’importe quel programme du serveur, ne le donnez donc pas sans nécessité.

### Logs dans des fichiers

Un programme écrit ses logs dans un fichier et non dans le stdout d’un conteneur ? L’agent les lit aussi.

1. Cliquez sur **Configurer** dans la fiche **Logs** de la page de l’hôte.
2. Choisissez un fichier parmi ceux que l’agent a trouvés, ou cliquez sur **Ajouter un fichier** et saisissez le chemin complet. Il peut contenir `*` et `?` : `/var/log/nginx/*.log`.
3. Vérifiez le nom : c’est sous ce nom que les lignes apparaissent dans **Logs**. Si c’est celui d’un service sans conteneur, elles figurent aussi sur la page de ce service.
4. Enregistrez. Au bout de trente secondes, vous voyez à côté du fichier si l’agent le lit et, sinon, pourquoi.

Kazami extrait d’emblée les champs des fichiers de nginx, Postgres et MySQL : vous pouvez rechercher `status:>=500` ou compter les lignes par `path`. Cela se règle par l’option sous le fichier, une fois pour toutes.

- **Les anciennes lignes** ne sont pas envoyées : seulement la dernière heure, puis tout ce qui est nouveau.
- **La rotation** ne fait perdre aucune ligne. Avec `copytruncate`, ne compressez pas la copie tout de suite (`delaycompress`) : l’agent y lit les dernières lignes. Après un redémarrage, il reprend au même endroit.
- **Les entrées sur plusieurs lignes**, comme une erreur avec sa pile d’appels, arrivent en une seule ligne.
- **Les fichiers compressés** (`.gz`) et les fichiers binaires ne sont pas lus.
- Un hôte peut avoir jusqu’à 20 chemins et 100 fichiers.

**Autres dossiers.** L’agent ne lit que `/var/log` : sinon, quiconque s’introduit dans le hub pourrait lire n’importe quel fichier du serveur. C’est le propriétaire du serveur qui autorise d’autres dossiers, sur le serveur lui-même :

- **Un nouvel hôte** : indiquez-les dans **Dossiers de logs** dans l’assistant.
- **Le serveur du hub** : ajoutez la ligne `KAZAMI_LOGS_ALLOW=/srv/shop/logs` à `/opt/kazami/.env` et lancez-y `docker compose up -d`.
- **L’agent tourne déjà** : supprimez son conteneur et relancez la même commande en ajoutant `-e KAZAMI_LOGS_ALLOW=/srv/shop/logs`. La clé et le volume restent les mêmes.

L’agent n’ouvre pas un lien qui mène hors d’un dossier autorisé.

### Disques et grappes RAID

Cette section apparaît quand l’agent connaît des disques, des grappes RAID ou des pools ZFS. Ce qui est à surveiller vient en premier.

| État | Signification | Que faire |
| --- | --- | --- |
| **sain** | Tout va bien | — |
| **sans redondance** | La grappe ou le pool fonctionne mais ne survivra pas à une autre panne, ou le pool contient des erreurs | Remplacer le disque sorti de la grappe |
| **bientôt en panne** | Le disque signale lui-même qu’il est temps de le remplacer | Vérifier la sauvegarde et remplacer le disque |
| **en panne** | La grappe ou le pool s’est arrêté | Restaurer les données |
| **non communiqué** | Le disque ne dit rien de sa santé | — |

Des secteurs en attente de remplacement ou illisibles sont mauvais signe, même si le disque se considère comme sain.

### Déplacer ou retirer un hôte

Le bouton **Gérer** en haut de la page est réservé aux personnes qui ont le droit de modifier les hôtes.

- **Projet de l’hôte.** Les nouvelles données vont dans le projet choisi, les anciens graphiques restent dans le précédent. Le choix fait ici l’emporte sur la clé de l’agent : celle-ci ne compte qu’à la première connexion.
- **Retirer l’hôte.** L’hôte disparaît des listes et son agent cesse d’envoyer des données. Les métriques déjà collectées restent jusqu’à la fin de leur durée de conservation.

Si vous changez `KAZAMI_HOSTNAME`, l’hôte reste le même et les anciens liens fonctionnent toujours. Sur les graphiques, les données enregistrées sous l’ancien nom restent à part.

## Services

Un **service** est un programme, comme une API ou une base de données, quel que soit le nombre de ses conteneurs. Il n’y a rien à configurer, Kazami trouve les services tout seul :

- **Docker Compose et Podman** : un service du fichier Compose. Plusieurs de ses conteneurs sur un même serveur forment un seul service.
- **Docker Swarm** : un service d’une stack, avec ses conteneurs sur tous les serveurs.
- **Un conteneur sans Compose** : un service qui porte le nom du conteneur.
- **OTLP** : un programme qui envoie lui-même ses métriques, logs et traces, identifié par son `service.name`.

La page d’un service réunit sur un même axe de temps les requêtes, la charge de tous ses conteneurs et les logs. Les requêtes, les erreurs et le temps de réponse sont là si le programme envoie des traces ou des métriques HTTP par OTLP. Sous les graphiques figurent les erreurs fréquentes des logs, à droite les événements, les hôtes, les conteneurs et les sources de données. **« 2 sur 3 conteneurs en marche »** porte sur les conteneurs que Kazami a trouvés : un conteneur supprimé disparaît des deux nombres.

### Métriques des bases de données et de nginx

Kazami reconnaît **PostgreSQL**, **MySQL** et MariaDB, **Redis** et Valkey, ainsi que **nginx**, d’après l’image du conteneur. Des graphiques et des règles prêts à l’emploi existent pour eux : connexions, requêtes, succès du cache, mémoire, taille des bases.

1. Ouvrez le service et cliquez sur **Connecter les métriques**.
2. Lancez la commande affichée. Elle crée un utilisateur qui ne peut lire que les statistiques, avec un mot de passe déjà prêt. Pour nginx, c’est un bloc de configuration.
3. Cliquez sur **Vérifier**. En cas de problème, Kazami l’explique clairement : pas de connexion, mot de passe incorrect, droit manquant.
4. Cliquez sur **Voir les graphiques**. Les règles prêtes à l’emploi sont activées en même temps. Chacune couvre tous les programmes de ce type dans le projet.

Il n’y a rien à installer : c’est l’agent du même hôte qui interroge la base. Il n’est pas non plus nécessaire de publier son port.

- **Un programme sans conteneur.** Dans **Services**, cliquez sur **Ajouter un service**, puis choisissez le programme et l’hôte.
- **Votre propre image.** Si Kazami n’a pas reconnu le programme, cliquez sur son type sous le nom du service et choisissez le bon. Le label de conteneur `kazami.type=postgres` (`mysql`, `redis`, `nginx`, `none`) fait la même chose.
- **Un exportateur existe déjà.** Dans la fenêtre, cliquez sur **Un exportateur collecte déjà les métriques ?** et choisissez sa source.
- **Vos propres graphiques.** **Copier en tableau de bord** crée une copie de la page que vous pouvez modifier. La page elle-même évolue avec Kazami.

#### Où est conservé le mot de passe

En général, le hub conserve le mot de passe sous forme chiffrée. Si cela ne vous convient pas, choisissez **Dans un fichier sur l’hôte** : mettez le mot de passe dans un fichier de `/etc/kazami/secrets` et n’indiquez à Kazami que le nom du fichier. L’agent le lit et ne l’envoie jamais au hub. Si le mot de passe change, il suffit de corriger le fichier.

#### Ce que l’agent sait faire

- PostgreSQL, MySQL et Redis sont lus par des exportateurs Prometheus. Ils sont déjà dans l’image de l’agent et ne tournent que tant qu’une telle base est connectée. Si l’agent tourne comme service systemd, décompressez l’archive `kazami-exporters` de la version dans `/usr/local/lib/kazami-agent`.
- Un exportateur ne reçoit pas les droits de l’agent : les fichiers du serveur et Docker lui sont fermés. Il faut pour cela Linux 5.13 ou plus récent. Sur les noyaux antérieurs à 6.7, ses connexions sortantes ne sont pas limitées au port de la base.
- Il n’y a pas de statistiques par table : dans une grande base, cela représente des dizaines de milliers de séries. Si vous en avez besoin, installez votre propre postgres_exporter et connectez-le comme source.
- Votre propre build d’un exportateur s’indique sur le serveur : `KAZAMI_EXPORTER_POSTGRES=/chemin/du/fichier`, de même pour `MYSQL` et `REDIS`. Ce doit être un binaire statique.

### Un service sur plusieurs serveurs

Kazami montre un même fichier Compose sur deux serveurs comme deux services : le plus souvent, ce sont des programmes différents. S’il s’agit d’un seul programme, cliquez sur **Réunir** sur la page du service : la charge et les graphiques deviennent communs. **Séparer par hôte** annule l’opération. Les anciens liens fonctionnent dans les deux cas. Les services Swarm sont réunis automatiquement.

### Lier les données OTLP aux conteneurs

Si un programme envoie l’id de son conteneur (l’attribut `container.id`, ajouté par de nombreux SDK), Kazami affiche ses données sur la page du service sans rien vous demander. Sinon, ouvrez le service du programme, cliquez sur **Choisir ses conteneurs** et sélectionnez le bon service. L’icône à côté d’une source supprime le lien. Votre choix l’emporte sur le lien automatique.

### Services ou conteneurs dans le menu

Le menu de gauche contient l’une des deux listes, l’autre se trouve dans l’onglet voisin. Le choix se fait dans **Paramètres → Général → Services et conteneurs**, pour toute l’organisation. Les nouvelles organisations commencent avec **Services**. Si chaque programme tient en un seul conteneur, **Conteneurs** est plus pratique.

## Conteneurs

En bas de la page d’un hôte se trouvent ses conteneurs avec leurs principales métriques. La liste de tous les hôtes réunis est dans **Conteneurs**.

États d’un conteneur :

| État | Signification |
| --- | --- |
| **En marche** | Tout va bien. |
| **Unhealthy** | Le conteneur tourne, mais son healthcheck échoue. |
| **En boucle** | Le conteneur s’arrête sur une erreur et redémarre sans cesse. |
| **En échec** | Le conteneur s’est arrêté sur une erreur. |
| **Arrêté** | Le conteneur s’est terminé sans erreur ou a été arrêté à la main. |
| **Hors ligne** | L’agent de l’hôte ne répond pas, l’état est donc inconnu. |

Un conteneur est en boucle à partir de trois redémarrages en 10 minutes. La colonne **Redémarrages** indique combien il y en a eu sur la dernière heure.

Un conteneur en échec dit pourquoi : le code de sortie, le manque de mémoire et la dernière ligne de sa sortie. Si cette ligne ne doit pas être affichée, donnez au conteneur le label `kazami.logs=false`.

Un conteneur supprimé disparaît aussitôt des listes. S’il était en échec, il y reste encore un jour, pour que vous ne le manquiez pas.

Cliquez sur un conteneur pour voir ses détails, ses graphiques, ses logs et ses **événements** : démarrages, échecs et redémarrages sur 30 jours. Si un conteneur est en échec en ce moment, le temps écoulé depuis le début de la panne est mis en évidence sur tous les graphiques.

### Gestion des conteneurs

Sur sa page, un conteneur peut être **démarré**, **arrêté** et **redémarré**. C’est désactivé par défaut : vous donnez l’autorisation sur le serveur lui-même, et personne ne peut l’activer depuis Kazami, pas même le propriétaire.

- **Un nouvel hôte** : activez **Autoriser la gestion** dans l’assistant.
- **Le serveur du hub** : relancez le script d’installation avec `--actions`.
- **L’agent tourne déjà** : supprimez le conteneur de l’agent et relancez la même commande en ajoutant `-e KAZAMI_ACTIONS=true`. La clé et le volume restent les mêmes.

Les boutons sont visibles pour le propriétaire, les administrateurs et les personnes dont le rôle a le droit **Gestion des conteneurs**. Un ingénieur ne l’a pas par défaut. Les jetons API, Kazami AI et les assistants connectés par MCP ne peuvent pas agir sur les conteneurs.

Un arrêt et un redémarrage demandent un second clic. Chaque action est inscrite dans le **Journal d’audit** : qui a fait quoi, quand et, en cas d’échec, pourquoi. Si l’agent ne répond pas en 10 secondes, l’ordre est annulé et ne sera pas exécuté plus tard.

Pour l’interdire à un conteneur précis, donnez-lui le label `kazami.actions=false`. Le hub et l’agent l’ont déjà. Kazami ne sait ni supprimer des conteneurs, ni modifier leurs paramètres, ni y ouvrir un terminal.

> **Important.** Avec cette autorisation, quiconque s’introduit dans le hub peut arrêter des conteneurs sur le serveur. Activez-la là où vous en avez vraiment besoin, et demandez à chacun d’activer la double authentification.

### Docker Swarm

Installez un agent sur chaque serveur du cluster : il ne voit que les conteneurs de son propre serveur. Il n’y a rien à configurer.

- Un conteneur porte le numéro de sa place dans le service : `shop_api.2` est le deuxième conteneur du service `api` de la stack `shop`. Quand Swarm remplace un conteneur par un nouveau, son historique et ses graphiques continuent sous le même nom.
- Dans **Conteneurs**, le regroupement **Stack** réunit les stacks Swarm et les projets Compose, et **Service** réunit tous les conteneurs d’un service.
- Swarm ne redémarre pas un conteneur en échec, il en crée un nouveau. Kazami compte cela comme un redémarrage, les boucles de redémarrage sont donc visibles ici aussi.
- Ces conteneurs n’ont pas de boutons de gestion : Swarm en mettrait aussitôt un nouveau à la place de celui qui est arrêté. Modifiez le service lui-même, par exemple avec `docker service update --force shop_api`.
- Pour voir le cluster dans son ensemble, avec ses serveurs, le nombre de conteneurs requis et ce qui ne démarre pas, activez les [clusters](clusters). Vous y trouverez aussi comment connecter Kubernetes.
