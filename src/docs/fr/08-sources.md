---
title: Sources de données
description: Comment connecter OpenTelemetry, Prometheus et syslog sans agent.
---

L’agent n’est pas le seul moyen d’envoyer des données à Kazami. Tout ce qui envoie de la télémétrie par ses propres moyens est une **source**. Les sources se trouvent dans **Paramètres → Sources de données**.

![Sources de données dans les paramètres](sources.jpg)

## Méthodes de connexion

| Méthode | Quand l’utiliser |
| --- | --- |
| **OTLP** | Un OpenTelemetry Collector ou un SDK dans votre service envoie des métriques, des logs et des traces au hub. |
| **Prometheus scrape** | Le hub ou l’agent d’un hôte interroge `/metrics` d’un programme ou d’un exportateur. |
| **remote_write** | Prometheus, VictoriaMetrics ou Grafana Alloy transmettent des métriques à Kazami. |
| **Syslog** | Les équipements réseau et les anciens systèmes envoient des logs par UDP ou TCP. |

Cliquez sur **Connecter une source** : l’assistant donne l’adresse du hub et un extrait de configuration prêt à l’emploi.

## Collecte de /metrics par l’agent

Si un programme tourne sur un serveur équipé de l’agent, choisissez **Collecté par → Agent d’un hôte** dans l’assistant. L’agent voit les conteneurs et les adresses de son serveur, aucun port n’est donc à ouvrir. Tant que le hub est injoignable, les métriques attendent sur le disque de l’agent et arrivent plus tard.

- **Conteneur** : choisissez-le dans la liste. Le port des exportateurs connus est rempli automatiquement.
- **Adresse** : pour un programme sans conteneur, par exemple `http://127.0.0.1:9100/metrics`.

Après la connexion, l’assistant attend la première collecte, en général moins d’une minute. Si elle échoue, vous voyez pourquoi et pouvez corriger sur place. Plus tard, l’adresse et l’intervalle se modifient sur la page de la source, dans l’onglet **Connexion**.

Si Kazami reconnaît un exportateur dans un conteneur, la section **Sources de données** propose de le connecter. Rien n’est collecté sans votre accord.

### Labels du conteneur

Vous pouvez demander la collecte directement dans Compose. La source apparaît alors d’elle-même dans le projet de l’hôte :

```yaml
services:
  worker:
    image: shop/worker
    labels:
      kazami.scrape.port: "9100"
      kazami.scrape.path: /metrics # facultatif
```

Dans Docker Swarm, utilisez les `labels` du service lui-même, pas `deploy.labels`. Retirez le label, et la collecte s’arrête.

### Labels des métriques

Kazami définit `host`, `job` et `instance`, et pour les conteneurs aussi `container` et `service`. Le label `service` est le nom du service. La charge des conteneurs, les logs et les données OTLP l’ont aussi, il est donc pratique pour les graphiques et les règles. Si le programme envoie son propre label avec un de ces noms, celui-ci devient `exported_host`, `exported_service` et ainsi de suite.

La métrique `up` vaut 1 si la collecte a réussi et 0 dans le cas contraire. La règle prête à l’emploi **Le programme ne fournit pas de métriques** la surveille. Dans les organisations plus anciennes, ajoutez-la à partir du modèle en créant une règle.

### Ce que l’agent n’a pas le droit de faire

- L’agent n’interroge que son propre serveur et ses conteneurs. La variable `KAZAMI_SCRAPE_ALLOW`, sur le serveur lui-même, autorise d’autres adresses ; elle ne peut pas être changée depuis Kazami.
- Les adresses de métadonnées des clouds (`169.254.169.254`) sont toujours fermées, et l’agent ne suit pas les redirections.
- Une réponse fait au plus 5 Mo et 20 000 séries, un hôte a au plus 200 sources.
- Le hub ne reçoit que des métriques. Si la réponse n’y ressemble pas, son texte ne va nulle part.

## Traces

Les traces vont au même endroit que les métriques et les logs envoyés par OTLP, il n’y a pas d’adresse distincte. Un programme déjà connecté avec un SDK en envoie très probablement : vérifiez que son environnement ne contient pas `OTEL_TRACES_EXPORTER=none`. Dans un Collector, ajoutez la ligne `traces` à `pipelines` ; l’assistant l’a déjà prévue.

À partir des traces, le hub compte les requêtes, les erreurs et le temps de réponse de chaque service. Les graphiques de sa page apparaissent donc même si le programme n’envoie aucune métrique HTTP.

### Si les requêtes sont très nombreuses

Le hub garde tout ce qu’il reçoit. Pour ne pas remplir le disque de requêtes réussies toutes semblables, ne gardez que les plus utiles dans le Collector. Cet exemple conserve toutes les erreurs, toutes les requêtes de plus d’une seconde et une sur dix parmi les autres :

```yaml
processors:
  tail_sampling:
    decision_wait: 10s
    policies:
      - name: errors # tout ce qui est en erreur
        type: status_code
        status_code: { status_codes: [ERROR] }
      - name: slow # plus d’une seconde
        type: latency
        latency: { threshold_ms: 1000 }
      - name: rest # une sur dix parmi les autres
        type: probabilistic
        probabilistic: { sampling_percentage: 10 }

service:
  pipelines:
    traces: { receivers: [otlp], processors: [tail_sampling], exporters: [otlphttp/kazami] }
```

Il faut pour cela `otelcol-contrib`. Les graphiques des requêtes sont alors calculés sur ce qui est arrivé. Pour tout compter, ajoutez `spanmetrics` au Collector : le hub prend ses nombres à la place des siens.

La limite est de 20 000 spans par seconde et par projet. Le hub écarte ce qui dépasse et le signale au programme.

## Ce qui compte comme une source

- **OTLP** : chaque service (`service.name`). Si dix services passent par un même collecteur, vous voyez dix sources et pouvez les rattacher à des projets différents.
- **remote_write** : un Prometheus ou un Alloy. Si plusieurs partagent une clé, ajoutez un label `cluster` à `external_labels` pour les distinguer.
- **Prometheus scrape** : une adresse `/metrics` ou un conteneur. Plusieurs conteneurs d’un service sur un même hôte forment une seule source.
- **Syslog** : l’adresse ou le réseau de l’expéditeur.

## Sources non rattachées

Si des données arrivent d’une source qui n’est rattachée à aucun projet, elle va dans **Non rattachées**. Les données sont enregistrées, mais les alertes des projets ne se déclencheront pas dessus.

Rattachez la source à un projet depuis la liste ou depuis sa page. Le menu de gauche indique le nombre de sources non rattachées à côté de **Paramètres**.

> **Important.** Seules les nouvelles données vont dans le projet. Ce qui est arrivé avant reste au niveau de l’organisation.

## Pause, refus et filtres

- **Pause** : le hub n’enregistre pas les données de la source pendant un certain temps.
- **Refuser** : la source quitte la liste et ses données sont écartées. Vous pouvez la rétablir en bas de la liste des sources.
- **Filtres**, sur la page d’une source : ils écartent ce dont vous n’avez pas besoin avant l’enregistrement, des métriques selon leur nom (`go_*`) ou un label dans toutes les métriques. C’est utile contre un label qui donne des milliers de séries à une métrique.

## Syslog

Syslog ne peut pas transmettre de clé, le hub reconnaît donc un expéditeur à son adresse IP. Saisissez des adresses ou des réseaux dans l’assistant, par exemple `10.0.4.12` ou `10.0.5.0/24`.

Les lignes venues d’autres adresses deviennent des sources inconnues de la première organisation du hub. Vous pouvez désactiver cela en bas de la section **Sources**.

Le hub écoute sur le port 514 en UDP et en TCP. S’il tourne dans Docker, publiez le port : `-p 514:514/udp -p 514:514/tcp`.

## Clés d’envoi

Chaque agent et chaque source envoie ses données avec une clé. Les clés se créent dans l’onglet **Clés d’envoi** de la section **Sources** ou dans l’assistant d’ajout d’un hôte.

- Une clé peut être liée à un projet : tout ce qui est envoyé avec elle va alors directement dans ce projet.
- **Révoquer** une clé arrête l’envoi des données de toutes les sources qui l’utilisent. Révoquez une clé si elle a pu fuiter.

> **Astuce.** Une clé n’est affichée en entier qu’une seule fois, à sa création. Conservez-la dans les secrets de votre CI ou dans un gestionnaire de mots de passe.
