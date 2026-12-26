---
title: Questions fréquentes et raccourcis clavier
description: Des réponses courtes aux questions courantes.
---

## Raccourcis clavier

| Touches | Action |
| --- | --- |
| <kbd>Ctrl</kbd> <kbd>K</kbd> ou <kbd>⌘</kbd> <kbd>K</kbd> | Rechercher parmi les hôtes, les conteneurs, les alertes, les tableaux de bord, les sections et la documentation |
| <kbd>/</kbd> | Ouvre aussi la recherche quand le curseur n’est pas dans un champ de saisie |
| <kbd>Échap</kbd> | Fermer une fenêtre, un menu ou les détails d’une ligne de log |

## Questions courantes

### Un hôte est passé hors ligne. Que vérifier ?

Vérifiez que le conteneur de l’agent tourne : `docker ps | grep kazami-agent`. Si c’est le cas, vérifiez que le serveur peut joindre l’adresse du hub et qu’aucun pare-feu ne bloque le port de réception.

Regardez ensuite ce que dit l’agent lui-même : `docker logs kazami-agent`. Vous y trouverez la cause : une clé incorrecte, une adresse injoignable ou un hôte retiré de Kazami.

### Pourquoi n’ai-je pas reçu de notification ?

Vérifiez trois choses : l’alerte est bien **déclenchée** et pas seulement **en attente** ; aucun **silence** ne s’y applique ; la route dans **Alertes → Notifications** mène au bon canal. Le bouton **Tester** du canal montre si les messages arrivent.

### Comment mettre Kazami à jour ?

Le hub signale les nouvelles versions dans **Paramètres → Général**. La suite est décrite dans [Installer et mettre à jour le hub](install#mise-à-jour).

### Combien de temps les données sont-elles conservées ?

Le temps indiqué dans **Paramètres → Données et sauvegardes → Conservation**. Un projet peut avoir sa propre durée. Si les anciennes métriques sont agrégées, un graphique sur plusieurs mois montre des moyennes et non chaque point : un avertissement sous le graphique le signale.

### Comment changer la langue de l’interface ?

**Paramètres → Général → Langue**. La page se recharge dans la langue choisie.

### Comment activer le thème sombre ?

Cliquez sur votre nom en bas à gauche et choisissez **Sombre**. **Système** suit le thème de votre ordinateur. Le choix ne vaut que pour ce navigateur ; dans un autre, il faut le refaire.

### Où changer mon mot de passe ou activer la double authentification ?

Dans **Profil** : le menu du compte en bas à gauche → **Profil**.
