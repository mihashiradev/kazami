---
title: Projets
description: Comment regrouper des hôtes et donner accès à votre équipe.
---

Un **projet** réunit les hôtes, les conteneurs, les sources et les alertes d’un même système ou environnement. En général, c’est Production, Staging, un produit à part ou un site.

## Dans un projet

Chaque projet a ses propres onglets :

- **Vue d’ensemble** : la santé du projet et ce qui est à surveiller ;
- **Hôtes**, **Services** et **Conteneurs** : uniquement les machines et les programmes de ce projet ;
- **Alertes** : les règles du projet et ses alertes déclenchées ;
- **Paramètres** : nom, description, conservation des données, membres, sources et clés d’envoi.

## Membres et rôles

Vous pouvez inviter quelqu’un dans un projet avec un rôle propre à ce projet :

| Rôle | Ce qu’il permet |
| --- | --- |
| **Propriétaire** | Tout, y compris supprimer le projet. |
| **Administrateur** | Membres, clés, règles d’alerte. |
| **Ingénieur** | Hôtes, tableaux de bord, silences et acquittement des alertes. |
| **Lecteur** | Lecture seule. |

> **Astuce.** Le rôle dans un projet s’ajoute au rôle dans l’organisation. Un développeur peut par exemple être lecteur dans l’organisation et ingénieur dans son propre projet.

## Changer de projet

Le projet se choisit au-dessus du menu de gauche. Ce choix s’applique à la vue d’ensemble, aux hôtes, aux conteneurs, aux tableaux de bord, aux logs et aux alertes. Il n’a pas d’effet sur les requêtes dans **Métriques**. **Gérer les projets**, dans la même liste, ouvre la page de tous les projets avec leur état.
