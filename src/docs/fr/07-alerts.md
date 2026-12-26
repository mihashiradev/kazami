---
title: Alertes et notifications
description: Comment fonctionnent les règles, que faire d’une alerte déclenchée et où partent les notifications.
---

## Comment fonctionnent les alertes

Une **règle d’alerte** est une condition sur une métrique ou sur des logs : par exemple, « disque plein à plus de 90 % depuis plus de 5 minutes » ou « les logs contiennent `database connection failed` ». Le hub évalue les règles en continu.

| État | Signification |
| --- | --- |
| **En attente** | La condition est remplie, mais pas depuis assez longtemps. Aucune notification n’est envoyée. |
| **Déclenchée** | La condition se maintient : une notification a été envoyée. |
| **Acquittée** | Quelqu’un a pris l’alerte en charge. Les autres voient de qui il s’agit. |
| **En silence** | Les notifications de cette alerte sont suspendues pour un temps. |

Quand la condition n’est plus remplie, l’alerte s’éteint d’elle-même et vous recevez une notification « Résolue ».

![Alertes](alerts.jpg)

## Que faire quand une alerte se déclenche

1. Ouvrez l’alerte pour voir le graphique de la métrique ou la ligne de log, l’hôte et l’historique des déclenchements.
2. Cliquez sur **Acquitter** pour que vos collègues sachent que quelqu’un s’en occupe déjà.
3. Réglez le problème. S’il faut du temps, activez **Silence** pour une heure ou jusqu’au matin, afin que les notifications ne vous gênent pas.

> **Important.** Un silence ne coupe que les notifications. L’alerte reste déclenchée dans l’interface tant que le problème persiste.

## Règles prêtes à l’emploi

Chaque organisation démarre avec neuf règles : un hôte est muet, un disque est plein à plus de 90 %, un disque ou une grappe RAID est en panne, un conteneur est bientôt à court de mémoire, un conteneur redémarre sans cesse, un healthcheck échoue, un programme ne fournit pas de métriques, une [adresse](checks) ne répond pas, un certificat expire bientôt. Chacune peut être modifiée, désactivée ou supprimée. Tant qu’il n’y a aucun canal, les alertes ne sont visibles que dans Kazami.

Une organisation créée avec une version antérieure peut ne pas avoir de règle sur les disques. Ajoutez-la vous-même : dans une nouvelle règle, choisissez le modèle **Santé des disques**.

À la fin de la liste se trouvent les vérifications du hub lui-même : l’espace sur son disque, le stockage des données, les canaux qui ne livrent plus les messages et les règles en erreur. Elles ne se désactivent pas, mais elles peuvent être mises en silence.

## Règles

**Alertes → Règles → Nouvelle règle**. Choisissez une métrique et un seuil, ou écrivez une expression PromQL. Définissez ensuite :

- **Données à vérifier** : celles de toute l’organisation ou d’un seul projet. Les administrateurs d’un projet peuvent aussi modifier ses règles ;
- **Gravité** : Critique, Avertissement ou Info ;
- **Pendant au moins** : combien de temps la condition doit se maintenir avant que l’alerte se déclenche ;
- **Texte de la notification** : vous pouvez utiliser `{{host}}`, `{{value}}` et tout autre label.

L’éditeur montre aussitôt si la règle se serait déclenchée sur les données des dernières heures.

## Alertes sur les logs

Dans une nouvelle règle, choisissez **Que vérifier → Mots dans les logs** et ajoutez des mots ou des expressions. L’alerte se déclenche quand une ligne contenant au moins l’un d’eux arrive dans les logs. La casse n’a pas d’importance.

| Vous écrivez | La règle trouve |
| --- | --- |
| `connection reset` | Les lignes avec cette expression |
| `5**` | 500, 502, 503 et les autres nombres à trois chiffres qui commencent par 5, mais ni 5432 ni 512ms |
| `user * not found` | N’importe quel mot à la place de l’astérisque isolé |

- **Sauf les lignes contenant** : les mots qui font qu’une ligne ne compte pas.
- **Nombre de lignes pour une alerte** et **En moins de** : par exemple, 10 lignes en 5 minutes, si une seule erreur n’est pas encore un problème.
- **Niveau, conteneurs, services, hôtes** : où chercher. Un champ vide signifie partout.

Les lignes de chaque conteneur et de chaque service sont comptées séparément, et chacun a sa propre alerte. Elle s’éteint d’elle-même quand il y a moins de lignes que le seuil sur la durée choisie. La règle ne voit que les nouvelles lignes ; à côté, vous voyez ce qu’elle aurait trouvé ces dernières heures.

La notification contient la ligne elle-même et un lien, qui ouvre les logs à cet endroit, avec les lignes voisines.

> **Important.** La ligne de log est envoyée telle quelle dans le canal. Si vos logs peuvent contenir des mots de passe ou des données personnelles, choisissez les mots et les canaux avec soin.

### Alerte sur un calcul

Quand c’est un nombre qui compte et non des mots, choisissez **Que vérifier → Calcul** et écrivez une requête avec une seule fonction, comme dans la section **Logs** :

```text
level:error | count by name
name:api | p95(duration_ms) by path
```

Le hub refait le calcul toutes les 30 secondes sur la durée choisie, par exemple les 5 dernières minutes, et le compare au seuil. Avec `by`, chaque groupe a sa propre alerte. Les valeurs avec une unité, comme `1.5s` et `2KB`, sont comparées en secondes et en octets : pour « plus de 200 ms », le seuil est 0.2. Les nombres sans unité, comme `duration_ms=200`, sont comparés tels quels : le seuil est 200. Le lien de la notification ouvre ce calcul pour le même moment.

## Notifications

C’est dans l’onglet **Notifications** de la section **Alertes** que vous décidez où partent les alertes et qui les reçoit.

- **Canaux** : Telegram, Slack, Discord, Microsoft Teams, Mattermost, Matrix, ntfy, Gotify, Pushover, e-mail, webhook, PagerDuty et incident.io. Chacun a sa propre langue de messages. Le bouton **Tester** envoie un message d’essai.
- **Routes** : elles décident quelle alerte part dans quel canal. Par exemple, les critiques de Production vont sur le Telegram de l’astreinte, les autres sur un Slack commun. Une alerte parcourt les routes de haut en bas et suit la première qui correspond. Si aucune ne correspond, elle suit la route **Par défaut**.
- **Journal** : ce qui a été envoyé, où et quand, sur les 30 derniers jours.

> **Important.** Un nouveau canal ne reçoit rien tant que vous ne l’avez pas ajouté à au moins une route.

Les alertes semblables arrivent en un seul message. Tant qu’une alerte est déclenchée et que personne ne l’a acquittée, la route envoie des rappels.

Si un canal ne répond pas, le hub réessaie pendant 40 minutes. Un canal en erreur est signalé dans **Notifications** et devient lui-même une alerte.

### Telegram

1. Créez un bot avec @BotFather et copiez son jeton.
2. Ajoutez le bot à un groupe, ou nommez-le administrateur d’un canal.
3. Dans le canal de notification, saisissez le jeton et le chat : `@nom_du_canal` ou un nombre comme `-1001234567890`.

### Autres messageries

| Canal | Ce qu’il vous faut |
| --- | --- |
| Slack, Discord, Mattermost | L’adresse d’un webhook entrant, dans les paramètres du canal |
| Microsoft Teams | Une adresse de Workflows : le modèle « Send webhook alerts to a channel » |
| Matrix | L’adresse du serveur, l’ID d’un salon comme `!abc:example.com` et le jeton d’un bot. Invitez d’abord le bot dans le salon |
| ntfy | L’adresse du serveur et un topic. Sur le serveur public ntfy.sh, quiconque connaît le nom d’un topic peut le lire, choisissez-en donc un long |
| Gotify | L’adresse du serveur et un jeton d’application |
| Pushover | La clé d’un utilisateur ou d’un groupe et un jeton d’application |

Dans ntfy, Gotify et Pushover, les alertes critiques ont une priorité élevée.

### Webhook

Le hub envoie un `POST` avec du JSON pour chaque alerte. Si un secret est défini, l’en-tête `X-Kazami-Signature` contient `t=<heure>,v1=<signature>` : un HMAC-SHA256 de la chaîne `<heure>.<corps>`. Pour les alertes sur les logs, `alert.line` contient la ligne elle-même, son heure et sa source.

### Si le hub lui-même tombe en panne

C’est le hub qui envoie toutes les alertes, il ne peut donc pas signaler sa propre panne. Un agent sur un autre serveur s’en charge ; un ou deux suffisent.

Cela se règle dans l’assistant **Hôtes → Ajouter un hôte** : activez **Si le hub tombe en panne** et cochez des canaux déjà configurés, ou saisissez une autre adresse. Les clés des canaux passent dans la commande : seule une personne autorisée à modifier les canaux peut donc les remettre, et le journal d’audit en garde la trace. L’e-mail ne fonctionne pas ici : un agent n’a pas de serveur de messagerie. Si vous modifiez un canal plus tard, recréez la commande.

Si l’agent fonctionne déjà, ajoutez ces variables à la commande qui le démarre.

```bash
-e KAZAMI_WATCH_TELEGRAM_TOKEN=123456:AA... \
-e KAZAMI_WATCH_TELEGRAM_CHAT=-1001234567890 \
-e KAZAMI_WATCH_LANG=fr \
```

| Variable | Rôle |
| --- | --- |
| `KAZAMI_WATCH_TELEGRAM_TOKEN`, `KAZAMI_WATCH_TELEGRAM_CHAT` | Le token d’un bot et le chat, les mêmes que dans un canal Telegram |
| `KAZAMI_WATCH_WEBHOOK` | Une adresse pour un `POST` avec du JSON, sous la même forme que celui du hub. À la place de Telegram ou en plus |
| `KAZAMI_WATCH_CHANNELS` | Des canaux du hub en un seul mot, préparé par l’assistant |
| `KAZAMI_WATCH_AFTER` | Durée pendant laquelle le hub doit rester silencieux, `3m` par défaut |
| `KAZAMI_WATCH_LANG` | Langue des messages, par exemple `fr` ; `en` par défaut |

Vérifiez que les messages arrivent :

```bash
docker exec kazami-agent kazami-agent watch-test
```

L’agent interroge le hub toutes les 20 secondes et écrit une fois quand il ne répond plus et une fois quand il revient. Deux agents envoient deux messages, mais si l’un perd sa propre connexion, l’autre voit toujours le hub. Ce que vous réglez à la main sur le serveur y reste, le hub ne le connaît pas.

> **Important.** Un agent installé sur le même serveur que le hub tombe en panne avec lui. Cela ne fonctionne pas dans Kubernetes : utilisez un agent sur un serveur hors du cluster.

## Notifications personnelles

**Profil → Mes notifications** : des e-mails, des messages Telegram et des notifications à l’écran que vous êtes seul à recevoir. Elles sont désactivées par défaut.

- Pour Telegram, cliquez sur **Associer**, ouvrez le bot et appuyez sur Start. L’organisation doit avoir un canal Telegram activé.
- **Dans ce navigateur** : des notifications à l’écran, même quand Kazami est fermé. Elles s’activent séparément sur chaque appareil.
- **Mes projets uniquement** laisse de côté les alertes des projets dont vous n’êtes pas membre.
- **Heures calmes** : seules les alertes critiques arrivent avant leur fin, les autres attendent.

### Sur votre téléphone

Ouvrez Kazami sur le téléphone et activez **Profil → Mes notifications → Dans ce navigateur**. Le bouton **Tester** envoie un message d’essai. Sur un iPhone ou un iPad, choisissez d’abord **Partager → Sur l’écran d’accueil** et ouvrez Kazami de là : sinon, iOS n’autorise pas les notifications. Il faut iOS 16.4 ou plus récent.

Toucher une notification ouvre l’alerte. Se déconnecter de Kazami sur un appareil y désactive aussi les notifications.

> **Important.** Le hub a besoin de HTTPS avec un certificat ordinaire : avec `--tls-self-signed`, les navigateurs n’activent pas les notifications. Elles passent par les services de Google, d’Apple et de Mozilla, le hub doit donc avoir accès à internet. Le texte est chiffré, seul votre appareil peut le lire.
