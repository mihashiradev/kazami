---
title: Sondes et page de statut
description: Comment surveiller que vos sites et vos ports répondent, et comment le montrer à vos clients.
---

## Ce que font les sondes

Une sonde interroge une adresse toutes les trente secondes et remarque quand elle ne répond plus. La section **Sondes** montre toutes les adresses à la fois : l’état, les 30 derniers jours, le temps de réponse et la durée de validité restante du certificat.

| Type | Ce qu’elle vérifie | Exemple d’adresse |
| --- | --- | --- |
| **Site** | La page répond avec un code valide et contient le texte voulu | `https://shop.example.com` |
| **Port** | Il est possible de se connecter au port | `mail.example.com:993` |
| **Ping** | L’adresse répond au ping | `10.0.0.1` |
| **DNS** | Il existe un enregistrement avec la valeur voulue | `shop.example.com` |

![La section « Sondes »](checks.jpg)

## Ajouter une sonde

1. Cliquez sur **Sondes → Ajouter une sonde**, choisissez le type et saisissez l’adresse.
2. Cliquez sur **Tester** : le hub interroge aussitôt l’adresse et montre le résultat.
3. Cliquez sur **Ajouter**. Vous pouvez laisser tout le reste tel quel.

Pour un site, les codes de 200 à 399 sont valides. D’autres codes et le texte qui doit figurer sur la page se règlent sous **Plus**. La connexion à un port peut être chiffrée, Kazami surveille alors aussi son certificat.

Un seul échec ne veut encore rien dire : l’adresse est interrogée de nouveau deux secondes plus tard, et seul un second refus d’affilée compte comme une panne.

> **Astuce.** Les sondes sont ajoutées par les administrateurs d’un projet et de l’organisation. Toutes les personnes qui voient les hôtes du projet les voient aussi.

## Qui vérifie

- **Le hub** voit ce que voient les visiteurs, s’il tourne sur un autre serveur.
- **Un hôte**, c’est-à-dire l’agent sur votre serveur, voit les adresses de son réseau : une interface d’administration, une base de données, un routeur. Il n’est pas nécessaire de les ouvrir vers l’extérieur.

L’agent interroge les adresses sur internet, sur son propre serveur et dans les réseaux auxquels le serveur est connecté. Le propriétaire du serveur autorise d’autres réseaux privés avec la variable `KAZAMI_CHECKS_ALLOW`, par exemple `10.0.5.0/24,10.0.7.3`. La valeur `off` interdit toute vérification depuis ce serveur. Sur le serveur du hub, ajoutez cette ligne à `/opt/kazami/.env` et lancez-y `docker compose up -d`.

Quand l’agent devient muet, la sonde affiche **aucune donnée** et non une panne : le site va peut-être bien. L’hôte muet a sa propre alerte.

## Page d’une sonde

- **Disponibilité et temps de réponse** sur la période choisie. La ligne en pointillés montre la même heure la veille.
- **De quoi il se compose**, pour un site : DNS, connexion, TLS, attente et téléchargement. Vous voyez ce qui est lent, le réseau ou le programme lui-même.
- **Disponibilité par jour** sur 90 jours. Le taux est calculé sur les vérifications effectuées. Les jours en pause et les jours sans données ne comptent pas.
- **Pannes** : la cause, le début et la durée de chacune.

Cliquez sur **Pause** pendant une maintenance : la sonde ne faussera pas les statistiques et n’enverra pas d’alertes.

## Alertes

Chaque organisation a déjà deux règles : **L’adresse ne répond pas** et **Certificat bientôt expiré**. La première signale une panne en moins d’une minute. La seconde prévient deux semaines à l’avance et, pour un certificat de courte durée, quand il lui reste un quart de sa validité. Vous pouvez les modifier comme [les autres règles](alerts).

Les mesures des sondes sont des métriques ordinaires, vous pouvez donc les ajouter à un tableau de bord :

| Métrique | Signification |
| --- | --- |
| `probe_success` | 1 : l’adresse répond, 0 : elle ne répond pas |
| `probe_duration_seconds` | Le temps de réponse |
| `probe_http_duration_seconds` | Le même temps par étape, avec le label `phase` |
| `probe_http_status_code` | Le code de réponse |
| `probe_ssl_earliest_cert_expiry` | La date d’expiration du certificat |

Chacune a les labels `check` (le nom), `target` (l’adresse), `kind`, `from` (qui vérifie) et `project`.

## Page de statut

C’est une page publique pour les clients et les collègues : il n’est pas nécessaire de se connecter à Kazami. Créez-la dans **Sondes → Pages de statut**, choisissez des sondes et donnez-leur des noms clairs.

La page montre ce qui fonctionne en ce moment, la disponibilité par jour et les pannes des 30 derniers jours. Elle ne montre **pas** les adresses, les causes des pannes, les projets ni les hôtes. Elle s’actualise toute seule une fois par minute.

L’adresse de la page se compose de `/status/` et du nom que vous avez choisi. Une page masquée ne s’ouvre pas, même avec son lien. Ce sont les administrateurs de l’organisation qui créent ces pages.

> **Important.** C’est le hub lui-même qui sert la page. S’il est en panne, elle ne s’ouvre pas non plus : installez donc le hub à l’écart de ce qu’il surveille.

## Désactiver complètement les sondes

Si vous n’avez pas besoin des sondes, le propriétaire du hub les désactive dans **Paramètres → Données et sauvegardes → Fonctionnalités**, pour toutes les organisations à la fois. Dans ce cas :

- le hub et les agents n’interrogent plus les adresses ;
- la section **Sondes**, les règles prêtes à l’emploi et les résultats de recherche disparaissent ;
- les alertes ouvertes des sondes se ferment sans message de résolution : personne ne sait si l’adresse répond ;
- la page de statut indique qu’elle est désactivée.

Les paramètres des sondes et des pages ainsi que l’historique sont conservés. Quand les sondes sont réactivées, les graphiques ont un trou pour cette période.

## Si une sonde ne fonctionne pas

| Message | Que faire |
| --- | --- |
| **Il est interdit d’interroger cette adresse** | L’adresse est dans un réseau privé auquel le serveur n’est pas connecté. Autorisez-la dans `KAZAMI_CHECKS_ALLOW` |
| **Le système n’autorise pas le ping** | Lancez `sysctl -w net.ipv4.ping_group_range="0 2147483647"` sur le serveur |
| **L’agent doit être mis à jour** | Les sondes demandent un agent récent, voir [la mise à jour](install) |
| **Le certificat est signé par une autorité inconnue** | Pour votre propre certificat, activez **Ne pas vérifier qui a signé le certificat** |
