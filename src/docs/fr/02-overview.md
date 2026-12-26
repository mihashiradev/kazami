---
title: Vue d’ensemble
description: La page d’accueil : trois dispositions, dont une que vous composez avec vos propres widgets.
---

La **vue d’ensemble** est la première page affichée après la connexion. Elle répond à une seule question, « est-ce que tout va bien en ce moment ? », et vous mène directement là où se trouve le problème.

## Trois dispositions

Choisissez la disposition dans **Paramètres → Général → Vue d’ensemble**. C’est un réglage personnel : chacun a le sien. Si vous n’avez pas accès aux paramètres de l’organisation, le même choix se trouve dans votre profil.

| Disposition | À qui elle convient |
| --- | --- |
| **Classique** | Graphiques des hôtes sur la période choisie, alertes, conteneurs, canaux de notification et sources. |
| **Simple** | L’état du système sur un seul écran : ce qui est en panne, où les ressources manquent, quels hôtes ont des problèmes. Convient aussi bien aux développeurs qu’à l’astreinte. |
| **Sur mesure** | Votre propre choix de widgets : les métriques, hôtes, projets, logs, liens et notes dont vous avez besoin. |

![Vue d’ensemble simple : état, problèmes, ressources et hôtes](overview.jpg)

## Disposition simple

En haut, une ligne donne l’état général : **Tout fonctionne**, **Quelques avertissements** ou **Problèmes détectés**. À côté se trouvent les compteurs d’hôtes, de conteneurs, d’alertes et d’erreurs dans les logs sur la dernière heure. Chacun mène à sa section.

- **À surveiller** : alertes déclenchées, conteneurs en échec, canaux qui ne livrent plus les messages et sources sans projet. Le plus urgent en premier.
- **Ressources** : pour le CPU, la mémoire, le disque et le load average, vous voyez l’hôte le plus chargé et combien d’autres dépassent le seuil. Le load average est rapporté au nombre de cœurs, ce qui permet de comparer des machines de tailles différentes.
- **Hôtes** : un tableau avec, en tête, les hôtes à problèmes et les machines les plus chargées.

> **Astuce.** Kazami ne fait jamais la moyenne entre plusieurs hôtes : une moyenne cache le problème. Vous voyez toujours la machine concernée.

## Disposition sur mesure

1. Choisissez la disposition **Sur mesure** et cliquez sur **Personnaliser** en haut de la page.
2. **Ajouter un widget** ouvre le catalogue : une métrique sous forme de nombre ou de graphique, les hôtes les plus chargés, la carte des hôtes, un hôte ou un projet précis, les erreurs dans les logs, des liens, une note.
3. En mode édition, chaque widget a une taille (S, M, L, XL), des flèches pour changer l’ordre, des paramètres et un bouton de suppression. Vous pouvez aussi déplacer les widgets à la souris, par leur poignée.
4. Chaque modification est enregistrée aussitôt, et vous retrouvez la même disposition sur un autre ordinateur. **Terminé** quitte le mode édition.

Un widget retiré par erreur ? Un bouton d’annulation apparaît en bas. **Réinitialiser** rétablit la disposition d’origine.
