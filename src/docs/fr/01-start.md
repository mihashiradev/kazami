---
title: Premiers pas
description: Ce qu’est Kazami, comment ses parties s’articulent et par quoi commencer.
---

Kazami collecte les métriques, les logs et l’état des conteneurs de vos serveurs et réunit le tout au même endroit. En cas de problème, il envoie une alerte là où vous la verrez.

![Vue d’ensemble : la santé de tout le système sur un seul écran](overview.jpg)

## Comment Kazami est organisé

| Élément | Ce que c’est |
| --- | --- |
| **Hub** | Le serveur Kazami : il reçoit les données, les stocke et sert cette interface. |
| **Agent** | Un petit conteneur sur chaque hôte. Il collecte les métriques du système et des conteneurs, ainsi que les logs des conteneurs. |
| **Hôte** | Une machine où tourne l’agent : un serveur, une VM, un Raspberry Pi. |
| **Source** | Tout ce qui envoie des données sans agent : OpenTelemetry, Prometheus, syslog. |
| **Projet** | Un groupe d’hôtes et de sources, comme Production, Staging ou Edge. Chaque projet a ses propres membres et ses propres alertes. |

## Par où commencer

1. **Ajoutez un hôte.** Le serveur sur lequel le script a installé le hub est déjà dans la liste. Pour les autres : ouvrez [Hôtes](hosts) → **Ajouter un hôte**. L’assistant vous donne une seule commande `docker run` : lancez-la sur le serveur, et l’hôte apparaît dans la liste en moins d’une minute.
2. **Répartissez les hôtes dans des projets.** Les alertes et les notifications arriveront ainsi aux bonnes personnes.
3. **Configurez les notifications.** Dans **Alertes → Notifications**, ajoutez un canal : Telegram, Slack, Discord, e-mail ou webhook. Pour en savoir plus, voir [Alertes et notifications](alerts).
4. **Invitez votre équipe.** **Paramètres → Utilisateurs → Inviter**. Les rôles sont décrits dans [Paramètres et accès](settings).

> **Astuce.** Pour aller vite dans Kazami, passez par la recherche : appuyez sur <kbd>Ctrl</kbd> <kbd>K</kbd> (<kbd>⌘</kbd> <kbd>K</kbd> sur Mac) ou sur <kbd>/</kbd> et commencez à taper le nom d’un hôte, d’un conteneur ou d’une section.

## Ce que signifient les couleurs

- **Vert** : tout va bien.
- **Orange** : avertissement. Une valeur dépasse son seuil ou une alerte attend d’être acquittée.
- **Rouge** : panne. Un hôte ne répond pas, un conteneur est en échec ou une alerte critique est déclenchée.
- **Gris** : aucune donnée, ou l’objet est désactivé.

Les couleurs ont le même sens partout : dans la vue d’ensemble, la liste des hôtes, les graphiques et les alertes.
