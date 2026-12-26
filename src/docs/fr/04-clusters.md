---
title: Clusters
description: Docker Swarm et Kubernetes dans leur ensemble. Les serveurs, les services, combien de conteneurs il faut et pourquoi il en manque.
---

L’agent d’un serveur ne voit que ses propres conteneurs. La section **Clusters** ajoute ce que sait le cluster lui-même : quels serveurs en font partie, combien de conteneurs il faut à chaque service et ce qui ne démarre pas. Kazami prend en charge **Docker Swarm** et **Kubernetes** : la version standard, k3s, RKE2 et les offres cloud.

## Activer les clusters

Les clusters sont désactivés tant que vous ne les demandez pas. Le propriétaire du hub les active dans l’assistant de configuration ou plus tard dans **Paramètres → Données et sauvegardes**, bloc **Fonctionnalités**. La section **Clusters** apparaît alors dans le menu.

Tant qu’ils sont désactivés, les agents ne demandent rien au sujet du cluster, et ses hôtes et services restent visibles comme d’habitude.

## Connecter Docker Swarm

- **Les agents sont déjà sur les serveurs.** Il n’y a rien à faire : le cluster apparaît en moins d’une minute. Un agent sur au moins un manager suffit.
- **Il n’y a pas encore d’agents.** Cliquez sur **Connecter un cluster** et lancez la commande sur un manager. Swarm installe l’agent sur chaque serveur, y compris sur ceux qui rejoindront le cluster plus tard.

> L’agent ne fait que lire. La description d’un service contient des variables d’environnement, où peuvent se trouver des mots de passe : l’agent les écarte et ne les envoie jamais au hub.

### Si vous ne voyez pas le cluster

Seuls les managers connaissent Swarm. Si l’agent n’est que sur des workers, la page le signale et les nomme. Installez l’agent sur n’importe quel manager.

Si plusieurs managers ont un agent, un seul décrit le cluster. S’il devient muet, le hub en sollicite un autre en une à deux minutes.

## Connecter Kubernetes

Deux parties d’un même agent y travaillent : un pod sur chaque nœud et un autre, `kazami-cluster`, qui décrit le cluster dans son ensemble.

Ouvrez **Clusters → Connecter un cluster → Kubernetes**, choisissez un projet et l’endroit où tourne le cluster, puis lancez la commande là où `kubectl` est configuré. La fenêtre attend les premières données et ouvre la page du cluster, en général en moins d’une minute.

- **Helm** : une seule commande, qui sert aussi à mettre l’agent à jour. Tous les paramètres sont dans [values.yaml](https://github.com/mihashiradev/kazami/blob/main/deploy/helm/kazami-agent/values.yaml).
- **kubectl** : la même chose sans Helm, avec un fichier prêt à l’emploi et la clé dans un Secret.

> L’agent ne fait que lire. Il n’a pas accès aux Secrets ni aux ConfigMaps, ne peut pas exécuter de commandes dans les pods et ne modifie rien. Il écarte les variables et les arguments des pods et ne les envoie jamais au hub.

L’agent d’un nœud a besoin des dossiers du serveur : il y prend les métriques et les logs. Si le cluster les refuse aux pods, autorisez-les pour le namespace `kazami` : la commande est dans la même fenêtre.

- **GKE Autopilot, EKS Fargate.** Ils ne laissent personne installer quoi que ce soit sur les nœuds, seul `kazami-cluster` fonctionne donc. L’état, les événements et les causes sont visibles, pas la charge des nœuds ni les logs des pods.
- **OpenShift.** Choisissez-le dans la fenêtre : le chart ajoute l’autorisation nécessaire.

### Ce qui change par rapport à Swarm

- **Noms des conteneurs.** Les noms des pods sont aléatoires, un conteneur porte donc le numéro de sa place : `shop_api.1`. Un nouveau pod prend la place de l’ancien, et les graphiques continuent. Le nom du pod figure sur la page du conteneur et dans les logs, vous pouvez le rechercher.
- **Les avertissements de Kubernetes** sont conservés dans les logs, avec le type de source **Kubernetes**. Le cluster lui-même ne les garde qu’une heure environ.
- **Mise à jour bloquée.** Si la nouvelle version ne démarre pas et que l’ancienne fonctionne, la page le signale.
- **Les volumes** indiquent leur taux de remplissage. **Les jobs planifiés** indiquent comment s’est terminée la dernière exécution.
- **Le label `cluster`** est présent sur toutes les métriques des nœuds et des pods.
- Le démarrage et l’arrêt des conteneurs depuis Kazami sont désactivés : dans Kubernetes, c’est le cluster qui en décide.

### S’il manque quelque chose

- **« Personne n’a encore décrit le cluster dans son ensemble »** : vérifiez le pod `kazami-cluster` dans le namespace `kazami`.
- **« Le cluster ne laisse pas l’agent lire »** : le rôle `kazami-cluster` a été restreint. Relancez la commande de la fenêtre.
- **« Un autre agent, extérieur à Kubernetes, surveille le nœud »** : un agent Docker est resté sur le serveur. Supprimez-le, sinon les données arrivent en double.
- **Les conteneurs n’ont pas de graphiques** : l’agent du nœud ne peut pas interroger kubelet. La cause est indiquée sur la page de l’hôte.

## Page d’un cluster

En haut, l’état tient en une phrase : « Fonctionne, mais 2 services sont incomplets ». En dessous :

- **Ce qui ne démarre pas** : le service, la cause et le nombre de conteneurs manquants.
- **Résumé** : les serveurs, le nombre de conteneurs requis et en marche et la charge des serveurs sur un même axe de temps. À côté, les événements du cluster sur 30 jours.
- **Serveurs** : rôle, état, charge. Un serveur en maintenance est signalé.
- **Services** : combien de conteneurs tournent par rapport au nombre requis. Un service sans aucun conteneur y figure aussi.
- **Volumes** : de quels volumes les services ont besoin et où ces services tournent.

| Cause | Que vérifier |
| --- | --- |
| Aucun serveur adapté | S’il y a assez de mémoire et de cœurs, si les contraintes de placement ne sont pas trop strictes |
| L’image ne peut pas être téléchargée | Le nom et le tag de l’image, l’accès au registre depuis les serveurs |
| S’arrête sur une erreur au démarrage | Les dernières lignes du log du service, le code de sortie |
| Le healthcheck échoue | Le healthcheck lui-même et le temps dont le programme a besoin pour démarrer |
| Ne démarre pas | Les volumes, les ports et les réseaux dans la description du service |

La page d’un service indique en plus « 2 en marche sur 3 requis », celle d’un hôte son rôle dans le cluster. Les listes d’hôtes et de services peuvent être filtrées par cluster.

## Alertes

Les règles sont prêtes dès le départ, une par type de problème. Le message contient la cause, le code de sortie et la dernière ligne écrite par le programme :

- **Aucun serveur pour un service** depuis plus de deux minutes.
- **Un conteneur s’arrête sans cesse sur une erreur** : trois fois en 10 minutes.
- **Un service est incomplet** depuis plus de cinq minutes. Une mise à jour ordinaire prend moins de temps.
- **Une image ne peut pas être téléchargée** depuis plus de deux minutes.
- **Une mise à jour est bloquée** : la nouvelle version ne démarre pas depuis plus de cinq minutes, et l’ancienne fonctionne.
- **Un volume se remplit** : il est occupé à plus de 90 % depuis plus de cinq minutes. Un volume situé sur le disque d’un nœud ne compte pas, la règle sur les disques s’en charge.
- **Un job a échoué** : la dernière exécution s’est terminée sur une erreur.
- **Un serveur du cluster ne répond pas** depuis plus de deux minutes. Si son agent est muet lui aussi, vous recevez une seule alerte, celle de l’hôte.

Un problème donne une seule alerte : si un pod redémarre souvent ou échoue à sa probe, aucune autre alerte ne vient dire que le service est incomplet.

Un serveur que vous avez retiré du cluster et éteint n’est pas un incident : il quitte la liste des hôtes sans alerte. Rallumez-le, et il revient de lui-même avec tout son historique.

Vos propres règles et graphiques peuvent utiliser les métriques `cluster_service_replicas_desired`, `cluster_service_replicas_running`, `cluster_service_failures`, `cluster_service_waiting` et `cluster_node_ready` avec les labels `cluster`, `namespace` et `service`.

## Kazami AI

Posez la question en langage courant : « pourquoi api ne démarre-t-il pas en production ? ». L’assistant voit l’état du cluster, les causes, les volumes, les jobs et les événements, dans la limite de vos propres droits.

## Nom et retrait

Le premier cluster s’appelle `swarm` ou `kubernetes`. Renommez-le depuis le menu de sa page : les métriques et les alertes continuent sous le nouveau nom.

Vous pouvez retirer un cluster qui n’envoie plus de données depuis un certain temps. Les hôtes, les services et les métriques restent.
