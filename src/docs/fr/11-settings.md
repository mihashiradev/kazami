---
title: Paramètres et accès
description: Utilisateurs, rôles, connexion SSO, messagerie, conservation des données, sauvegardes et journal d’audit.
---

Les paramètres de l’organisation sont accessibles aux administrateurs et au propriétaire : **Paramètres**, en bas du menu de gauche.

![Paramètres → Général](settings.jpg)

## Général

- **Organisation** : le nom, l’URL publique du hub, l’e-mail de contact.
- **Langue** : la langue de l’interface. C’est un réglage personnel, valable dans ce navigateur.
- **Heure** : le fuseau horaire, le premier jour de la semaine, le format de l’heure.
- **Vue d’ensemble** : la disposition de votre page d’accueil.
- **Services et conteneurs** : laquelle des deux listes figure dans le menu de toute l’organisation, voir [Hôtes, services et conteneurs](hosts).
- **Serveur de messagerie** : il envoie les invitations, les réinitialisations de mot de passe et les notifications. Enregistrez les paramètres et cliquez sur **Envoyer un e-mail de test**. Si vous changez l’adresse du serveur, il faut saisir de nouveau le mot de passe.
- **Hub** : la version et les adresses pour les agents et les programmes. Les propriétaires du hub voient aussi l’espace occupé par les données et l’espace libre sur le disque, sont informés des nouvelles versions et règlent le niveau de détail du log. La mise à jour est décrite dans [Installer et mettre à jour le hub](install).

## Utilisateurs et rôles

**Utilisateurs → Inviter** : saisissez des adresses e-mail et un rôle. L’invitation arrive par e-mail.

Rôles dans l’organisation :

| Rôle | Ce qu’il permet |
| --- | --- |
| **Propriétaire** | Accès complet, y compris supprimer l’organisation. |
| **Administrateur** | Tout, sauf la propriété de l’organisation. |
| **Ingénieur** | Hôtes, tableaux de bord, règles, réaction aux alertes. Ne peut pas agir sur les conteneurs. |
| **Lecteur** | Consulter les graphiques, les logs et les alertes, rien de plus. |

Dans **Rôles et droits**, vous pouvez créer un rôle personnalisé et choisir **Aucun accès**, **Lecture** ou **Modification** pour chaque domaine.

## Connexion SSO

**Connexion SSO** permet de brancher Keycloak, Okta, Google Workspace, Azure AD et d’autres fournisseurs par OIDC ou SAML. Une fois la configuration faite, cliquez sur **Tester** : Kazami essaie de se connecter en tant qu’utilisateur de test.

> **Important.** Vous pouvez désactiver la connexion par mot de passe dans **Sécurité**, mais seulement après un test SSO réussi : sinon, plus personne ne pourra se connecter.

## Sécurité

Longueur des mots de passe, double authentification obligatoire, durée des sessions et accès par IP. C’est aussi là que se règle la durée de conservation du journal d’audit.

## Journal d’audit

La page **Journal d’audit** montre qui a modifié quoi dans l’organisation, ainsi que les connexions réussies et refusées. Filtrez les entrées par personne, par sujet et par période. Les modifications de paramètres montrent l’ancienne et la nouvelle valeur. **Télécharger en CSV** exporte ce que vous avez filtré.

## Données

- **Conservation** : combien de jours garder les métriques, les logs et les traces. Un projet peut avoir sa propre durée pour les métriques et les logs.
- **Fonctionnalités** : ce qui est activé pour tout le hub et toutes ses organisations. Le premier choix se fait dans l’assistant de configuration, et vous le modifiez ici. Ce bloc est visible par les propriétaires de la première organisation créée.
  - **[Traces](data#traces)**. Si elles sont désactivées, la section quitte le menu et le hub refuse les traces des programmes. Les traces déjà stockées restent jusqu’à la fin de leur durée de conservation, **Supprimer maintenant** les efface aussitôt.
  - **[Sondes](checks)**. Si elles sont désactivées, personne n’interroge les adresses ; la section, les règles prêtes à l’emploi et les pages de statut sont désactivées elles aussi. Les paramètres et l’historique sont conservés.
  - **[Clusters](clusters)**. Ils montrent Docker Swarm et Kubernetes dans leur ensemble. Si vous les désactivez, la section et les règles prêtes à l’emploi disparaissent, les hôtes et les services restent affichés comme d’habitude.
- **Agréger les anciennes métriques** : les points plus anciens que la durée choisie sont remplacés par des moyennes sur 5 minutes ou une heure. Les graphiques sur plusieurs mois s’ouvrent plus vite et prennent plusieurs fois moins de place. Les maximums sont conservés à part, `max_over_time` montre donc toujours les pics brefs.

Dans les nouvelles organisations, l’agrégation est activée, après 7 jours et avec un pas de 5 minutes. Dans celles qui existaient avant la mise à jour, vous devez l’activer vous-même.

> **Important.** Après l’agrégation, les points d’origine ne peuvent pas être récupérés. C’est pourquoi le hub demande une confirmation quand vous l’activez ou choisissez une durée plus courte.

## Sauvegardes

Une sauvegarde est une copie de tout le hub : les paramètres, les métriques et les logs de toutes les organisations. Elle est gérée par les propriétaires de la première organisation créée.

1. Remplissez **Stockage des sauvegardes** : Amazon S3, Cloudflare R2 ou tout stockage compatible S3 (MinIO, Backblaze B2, Wasabi et autres).
2. Cliquez sur **Tester la connexion**. Le hub vérifie étape par étape l’endpoint, les clés, le bucket, l’écriture, la lecture et la suppression. Cliquez ensuite sur **Enregistrer**.
3. Activez **Faire des sauvegardes**, choisissez l’heure et le nombre de copies à garder.

Le hub n’envoie que ce qui n’est pas encore dans le stockage, la deuxième sauvegarde et les suivantes sont donc rapides. Chaque copie est pourtant complète : elle se restaure sans les autres. Si la place manque, choisissez une copie sans les logs ou avec les paramètres uniquement. Les traces ne sont pas sauvegardées tant que vous n’activez pas **Copier les traces** : elles sont volumineuses et vite périmées.

Si une sauvegarde échoue, le hub réessaie au bout de 15 minutes. En cas de nouvel échec, les propriétaires du hub reçoivent un e-mail et **Aucune sauvegarde récente du hub** apparaît dans **Alertes**.

> **Important.** Les sauvegardes sont chiffrées avec `KAZAMI_SECRET_KEY`, de l’environnement du hub. Gardez une copie de cette clé à l’écart du hub et des sauvegardes. Sans elle, elles ne peuvent pas être ouvertes.

### Restaurer le hub

La nouvelle machine a besoin de la même clé, d’un accès au stockage et d’un répertoire de données vide :

```bash
export KAZAMI_SECRET_KEY=… KAZAMI_PUBLIC_URL=https://hub.example.com
export AWS_ACCESS_KEY_ID=… AWS_SECRET_ACCESS_KEY=…
kazami-hub restore --from s3://kazami-backups/hub --endpoint https://s3.example.com
```

Pour Amazon S3, utilisez `--region` au lieu de `--endpoint`. Démarrez ensuite le hub comme d’habitude. Tout le monde devra se reconnecter. Si l’ancien hub tourne encore, arrêtez-le, sinon les deux enverront des notifications.

Options utiles :

| Option | Ce qu’elle fait |
| --- | --- |
| `--list` | Affiche les sauvegardes disponibles. |
| `--verify-only` | Télécharge et vérifie une sauvegarde sans rien modifier. |
| `--backup` | Prend la sauvegarde indiquée au lieu de la dernière. |
| `--project acme/shop` | Rétablit les données d’un seul projet sur un hub arrêté. |

Vérifiez une sauvegarde avec `--verify-only` au moins une fois par mois.

### Sauvegarde sans S3

`kazami-hub backup --to /mnt/backup` copie le hub dans un répertoire, par exemple sur un autre disque. Le hub doit être arrêté pour cela. La restauration se fait avec la même commande : `kazami-hub restore --from /mnt/backup`.
