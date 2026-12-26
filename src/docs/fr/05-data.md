---
title: Métriques, logs, traces et tableaux de bord
description: Où trouver vos données, comment filtrer les logs, analyser une requête lente et composer un tableau de bord.
---

## Métriques

L’onglet **Métriques** de la section **Tableaux de bord** permet d’explorer toutes les métriques que reçoit le hub. Les requêtes s’écrivent en PromQL, le langage de Prometheus. L’éditeur propose les noms des métriques et des labels au fil de la frappe.

Vous ne connaissez pas PromQL ? Commencez par le catalogue de métriques à gauche : choisissez une métrique, et Kazami écrit la requête pour vous. Vous pouvez la modifier sans PromQL : le bouton **Éditeur visuel** dans la ligne de requête ouvre les champs Métrique, Conditions, Fonction et Agréger. Les champs et le texte sont liés : modifiez l’un, l’autre suit. Une requête trop complexe pour l’éditeur visuel reste en texte.

## Logs

La section **Logs** réunit les lignes de log des hôtes, des conteneurs et des sources OTLP.

![Recherche dans les logs](logs.jpg)

- **Niveaux** : Erreurs, Avertissements, Info, Debug. On commence en général par les erreurs.
- **Filtres** à gauche : hôtes, conteneurs et sources. Le nombre à côté de chacun indique combien de lignes correspondent.
- L’**histogramme** en haut montre à quel moment il y a eu le plus de lignes. Sélectionnez une plage pour limiter la recherche à ce moment.
- Cliquez sur une ligne pour ouvrir à droite ses champs et les lignes voisines.

### Comment rechercher

La recherche porte sur des mots entiers. Une ligne doit contenir tous les mots de la requête.

| Requête | Ce qu’elle trouve |
| --- | --- |
| `timeout db` | Les lignes qui contiennent les deux mots |
| `"connection reset"` | L’expression exacte |
| `time*` | Les mots qui commencent par time |
| `*eout` | Une partie de mot, n’importe où. C’est plus lent, choisissez donc une période plus courte |
| `-healthcheck` | Les lignes sans ce mot |
| `host:db-01,db-02 level:error` | Filtres : `host`, `level`, `project`, `type`, `name`. Avec un moins devant, le filtre exclut |
| `trace_id:4bf92f…` | Toutes les lignes d’une même requête |
| `status:>=500 took:>1.5s` | Les lignes où un champ est plus grand ou plus petit : `>`, `>=`, `<`, `<=`. Les unités `ms`, `s`, `KB`, `MB` sont reconnues |
| `path:=/cart` | Le champ a exactement cette valeur. `path:*` signifie que le champ est présent |
| `/time.?out/` | Une expression régulière, lente elle aussi |

La casse n’a pas d’importance pour les mots écrits normalement : `timeout`, `Timeout` et `TIMEOUT` sont équivalents. En revanche, tapez un mot comme `PaymentError` exactement comme il figure dans le log.

### Compter les lignes

Le bouton **Calcul** à côté de la recherche affiche des nombres à la place des lignes : combien il y en a, où il y en a le plus et comment elles ont évolué. Réglez **Afficher** (ce qu’il faut calculer), **Grouper par** (le champ) et **Période**. Vous pouvez aussi l’écrire dans le champ de recherche après un `|` et appuyer sur Entrée :

```text
level:error | count by name
status:>=500 | top 10 path
name:api | p95(duration_ms) by path every 5m
```

| Étape | Ce qu’elle fait |
| --- | --- |
| `count` | Le nombre de lignes. `count(champ)` ne prend que les lignes où ce champ est présent |
| `uniq(champ)` | Le nombre de valeurs distinctes |
| `sum`, `avg`, `min`, `max` | La somme, la moyenne, le minimum et le maximum des nombres d’un champ |
| `p50` … `p99` | Les percentiles : `p95(duration)` est la valeur que 95 % des lignes ne dépassent pas |
| `by champ, champ` | Groupe par champs, jusqu’à quatre à la fois |
| `every 5m` | Montre l’évolution : `30s`, `5m`, `1h`, `1d` ou `auto` |
| `top 10 champ` | Les dix valeurs les plus fréquentes |
| `sort by count asc`, `limit 20` | L’ordre et le nombre de lignes du résultat |

Le résultat est un nombre, des barres, un tableau ou des courbes dans le temps. Cliquez sur une ligne du tableau ou sur une barre pour ouvrir les logs correspondants.

Un calcul sur tous les logs d’une longue période prend jusqu’à une demi-minute. Un filtre par conteneur, hôte ou niveau l’accélère considérablement.

### Que faire d’un calcul

Le bouton **Enregistrer** à côté de la recherche transforme une requête en quelque chose qui travaille sans vous :

- **Requête** : elle se rouvre depuis la liste **Enregistré**, avec ses filtres. Elle est visible par vous seul, par les membres d’un projet ou par toute l’organisation.
- **Widget de tableau de bord** : le même calcul à côté de vos graphiques. Il porte sur la période du tableau de bord.
- **Alerte** : elle vous prévient quand le nombre franchit un seuil : « p95 supérieur à 2 secondes », « plus de 100 erreurs en 5 minutes ».
- **Métrique** : le hub compte les nouvelles lignes à leur arrivée et conserve les nombres comme une métrique ordinaire du projet.

Une métrique vit plus longtemps que les logs eux-mêmes, et son graphique s’ouvre aussitôt, même sur un mois. Le nombre de lignes et la somme deviennent un compteur : `increase(log_errors_total[5m])` montre sa progression. Les autres fonctions donnent une valeur par minute. Une métrique commence au moment où vous la créez, les anciennes lignes n’y entrent pas. Un projet peut avoir jusqu’à 20 métriques de ce type, de 1 000 séries chacune au maximum : ne groupez pas par des champs comme `request_id`. Pour créer des métriques, il faut le droit de modifier les métriques et les logs.

L’icône de téléchargement au-dessus du résultat l’enregistre en CSV ou en JSON.

### Champs dans les lignes

Kazami lit lui-même les champs du JSON et des paires `clé=valeur`. Vous pouvez aussitôt les utiliser pour rechercher et compter, y compris dans les anciennes lignes. Les détails d’une ligne donnent tous ses champs : l’entonnoir garde les lignes qui ont la même valeur, le signe somme compte les lignes par ce champ.

Si une ligne est du texte simple, expliquez une fois ce qu’elle contient :

1. Ouvrez la ligne et cliquez sur **Champs de la ligne**.
2. Cliquez sur un mot ou sélectionnez une partie de la ligne à la souris et donnez-lui un nom : `ip`, `path`, `status`.
3. Vérifiez le tableau en dessous : il montre ce qui sera trouvé dans les lignes voisines. Enregistrez.

Vous obtenez un motif comme `<ip> - "<method> <path>" <status>`. Il s’applique à toutes les lignes de ce conteneur, fichier ou service dans le projet. Pour les lignes habituelles de nginx, Postgres et MySQL, il existe un motif tout prêt : Kazami le propose dans la même fenêtre. Pour créer des motifs, il faut le droit de modifier les métriques et les logs.

### Quels logs sont collectés

Un agent envoie les logs des conteneurs et le journal système du serveur dès qu’il est connecté. Vous pouvez désactiver l’un ou l’autre sur la page de l’hôte : **Logs → Configurer**. C’est aussi là que se choisissent les [fichiers de logs](hosts#logs-dans-des-fichiers). Le label `kazami.logs=false` exclut un conteneur précis.

Les programmes sans agent envoient leurs logs par OTLP avec une clé de la section **Sources**.

Quand il reste moins de 1 Go d’espace libre sur le disque du hub, celui-ci n’accepte plus de logs ni de traces mais continue d’écrire les métriques. Les agents gardent leurs lignes et les envoient quand il y a de nouveau de la place.

> **Astuce.** Les erreurs dans les logs depuis une heure sont affichées dans la vue d’ensemble. Cliquez sur le compteur pour ouvrir cette section avec le bon filtre.

## Traces

Une **trace** est le parcours d’une requête à travers vos programmes. Elle se compose d’étapes appelées **spans** : recevoir la requête, interroger la base, appeler un autre service. Une trace montre quelle étape a été lente ou a échoué.

Les traces viennent des programmes équipés d’OpenTelemetry ; pour les connecter, voir [Sources de données](sources#traces). Si les traces sont désactivées sur le hub, la section n’apparaît pas dans le menu.

### Trouver une requête

La carte en haut montre les requêtes dans le temps : plus une case est haute, plus elles ont duré ; plus elle est foncée, plus elles sont nombreuses ; les cases rouges contiennent des erreurs. Glissez sur la carte, et la liste se limite à ce moment et à cette durée.

- **Requêtes** : seulement le début du travail de chaque programme. **Tous les spans** ajoute les étapes internes : requêtes vers une base de données, appels à d’autres services.
- **Lentes** place les plus longues en premier.
- **Opérations** est un récapitulatif : combien de fois chacune a été exécutée, la part d’erreurs et le temps de réponse.

| Recherche | Ce qu’elle trouve |
| --- | --- |
| `orders` | Les opérations dont le nom contient ce mot |
| `http.route:/cart` | Une valeur d’attribut. `*` à la fin accepte n’importe quelle suite, `db.query.text:*` signifie que l’attribut est présent |
| `duration:>500ms` | Les spans de plus d’une demi-seconde |
| `http.response.status_code:>=500` | Les réponses avec un code 500 ou supérieur |
| `status:error -service:auth` | En erreur, mais pas dans le service auth |

### Lire une trace

Chaque ligne est une étape, sa barre montre quand elle a commencé et combien de temps elle a duré. Les étapes internes sont décalées vers la droite, la couleur indique le service. La barre **Temps propre** dit où le temps est passé : l’attente des autres services n’y est pas comprise.

Cliquez sur une étape pour voir son erreur, le texte de la requête vers la base et tous les attributs. Le bouton **Aller à l’erreur** mène à la première étape en échec. Glissez sur l’échelle en haut pour zoomer sur une partie de la requête.

Si une requête est passée par un projet auquel vous n’avez pas accès, ses étapes ne sont pas affichées et un repère les signale à cet endroit.

### D’une trace aux logs et inversement

Sous les étapes se trouvent les lignes de log de cette requête, si le programme y écrit `trace_id`. OpenTelemetry le fait lui-même quand les logs passent aussi par lui. Dans la section **Logs**, une telle ligne a un bouton **Trace**.

Sur la page d’un service, glissez sur une partie d’un graphique et cliquez sur **Traces** pour ouvrir les requêtes de ce moment.

## Tableaux de bord

Un tableau de bord est votre propre page de graphiques pour un besoin précis : « Postgres sur db-01 », « Ventes en prod ».

1. **Tableaux de bord → Nouveau tableau de bord**, puis donnez un nom et des tags.
2. **Ajouter un widget** : graphique, nombre, jauge, tableau, classement, logs ou texte.
3. Pour le widget, choisissez une métrique prête à l’emploi, écrivez du PromQL ou comptez des lignes de log. Les légendes et les unités sont définies automatiquement.

L’étoile ajoute un tableau de bord aux **favoris** : il apparaît alors dans le menu de gauche.

### Tableaux de bord prêts à l’emploi

Chaque organisation dispose déjà de trois tableaux de bord fondés sur les données de l’agent : **Tous les hôtes**, **Hôte** et **Conteneurs**. Vous pouvez les modifier ou les supprimer, et ceux que vous supprimez ne reviennent pas. L’assistant de configuration et le formulaire de création d’une organisation permettent de s’en passer.

### Sections

Le widget **Titre** donne un nom à une section, sur toute la largeur ; les autres widgets se placent en dessous. C’est pratique quand les widgets sont nombreux.

### Choisir un hôte au-dessus d’un tableau de bord

Dans **Propriétés et variables**, ajoutez une variable, par exemple **Hôte**. Une liste apparaît au-dessus du tableau de bord. Les requêtes des widgets l’utilisent sous la forme `host=~"$host"`, les calculs sur les logs sous la forme `host:$host`. La valeur choisie figure dans l’adresse de la page, vous pouvez donc envoyer le lien à un collègue.

Le choix peut aussi porter sur n’importe quel autre label. Prenez **Valeurs d’un label**, indiquez le label, par exemple `instance`, et la métrique où le chercher : `node_uname_info`. Les conditions de la métrique peuvent utiliser les variables placées au-dessus : `node_uname_info{job="$job"}` ne propose que les machines du `job` choisi.

Deux autres variables existent toujours : `$window` est une plage adaptée à `rate`, et `$range` est toute la période affichée.

### Qui voit un tableau de bord

Un tableau de bord sans projet est visible par toutes les personnes de l’organisation qui ont le droit de voir les tableaux de bord. Avec un **projet**, seules les personnes ayant accès à ce projet le voient. Les données des widgets sont toujours limitées par les droits de la personne qui regarde : deux personnes peuvent donc voir des hôtes différents sur le même tableau de bord.

### Transférer un tableau de bord vers un autre hub

**Télécharger le fichier**, dans le menu d’un tableau de bord, l’enregistre en JSON, et **Tout télécharger**, dans la liste, enregistre tous les tableaux de bord que vous voyez. Le fichier ne contient ni auteurs ni données, seulement la structure du tableau de bord.

**Importer**, dans la liste des tableaux de bord, accepte un tel fichier. Vous pouvez aussi le déposer sur la page ou coller son texte. Avant tout enregistrement, vous voyez l’aspect du tableau de bord avec vos données et ce qui est introuvable ici :

- **Un projet, un hôte, un conteneur, un service ou une source de logs.** Choisissez le vôtre, affichez-les tous ou gardez le nom du fichier : le widget fonctionnera dès qu’un tel hôte apparaîtra.
- **Une métrique sans données.** Le widget reste et l’affiche dès que les données arrivent.
- **Un type de widget ou un champ que cette version ne connaît pas.** Le fichier est refusé, et vous voyez pourquoi. En général, il suffit de mettre le hub à jour.

S’il existe déjà un tableau de bord de ce nom, vous pouvez le remplacer. Son projet et sa place dans les favoris ne changent pas, et le journal d’audit montre ce qui a été modifié.

### Transférer un tableau de bord depuis Grafana

**Importer** reconnaît de lui-même un fichier Grafana, à l’ancien comme au nouveau format. Exportez le tableau de bord de Grafana en JSON, ou prenez un fichier sur grafana.com. Le hub lui-même ne se connecte jamais à grafana.com.

Avant tout enregistrement, vous voyez ce qu’est devenu chaque panneau : importé en entier, importé en partie ou écarté, et pourquoi.

| Dans Grafana | Dans Kazami |
| --- | --- |
| Time series, Graph | Graphique |
| Stat, Gauge, Bar gauge, Pie chart, Table | Nombre, jauge, jauge à barres, anneau, tableau |
| State timeline, Status history | Grille d’états |
| Text | Texte sans HTML |
| Lignes (rows) et onglets | Titres |
| Variables issues de `label_values` et `query_result` | Variables **Valeurs d’un label** |
| `$__rate_interval`, `$__interval`, `$__range` | `$window` et `$range` |

- **Non importés :** les panneaux de Loki, de SQL et d’autres sources, les heatmaps, les plugins, les transformations, les panneaux répétés, les annotations et les alertes.
- **Dans une liste au-dessus du tableau de bord**, vous choisissez une seule valeur ou toutes, mais pas plusieurs.
- **Plus de 60 widgets** ne tiennent pas dans un tableau de bord, un grand tableau est donc divisé en plusieurs selon ses propres sections.
- **Métriques.** Un tableau de bord montre ce que Kazami possède. Par exemple, un tableau de bord pour `node_exporter` a besoin des métriques `node_*`, alors que l’agent Kazami écrit `host_*`. Avant d’enregistrer, vous voyez quelles métriques manquent et ce qui les produit. Connectez-les dans **Paramètres → Sources de données**.

### Garder les tableaux de bord dans Git

L’API permet la même chose. Créez un jeton dans **Paramètres → Jetons API** avec le droit de modifier les tableaux de bord.

```bash
API=https://kazami.example.com/api/v1/orgs/acme/dashboards
AUTH='Authorization: Bearer kz_api_…'

# Télécharger
curl -s -H "$AUTH" $API/export > dashboards.json

# Voir ce que cela donnerait : rien n’est enregistré
jq '{file: ., dryRun: true}' dashboards.json |
  curl -s -H "$AUTH" -H 'Content-Type: application/json' -d @- $API/import > plan.json

# Remplacer ceux qui existent et ajouter les autres
jq --slurpfile plan plan.json '{file: ., to: [$plan[0].dashboards[].same | if . then {replace: .id, version} else {} end]}' dashboards.json |
  curl -s -H "$AUTH" -H 'Content-Type: application/json' -d @- $API/import
```

Dans la réponse à un essai à blanc, `missing` donne ce qui est introuvable ici et `known` ce que vous pouvez choisir. Écrivez les remplacements dans `names` : `{"host": {"db-01": "pg-1"}}`, ou `"all"` pour tout afficher.

### Quand deux personnes modifient un tableau de bord

Les modifications sont enregistrées aussitôt. Si un collègue a modifié le tableau de bord avant vous, votre dernière modification n’est pas écrite : Kazami affiche la version récente et vous le signale. Refaites votre modification à partir de celle-ci.

## Rechercher dans tout Kazami

<kbd>Ctrl</kbd> <kbd>K</kbd> (<kbd>⌘</kbd> <kbd>K</kbd> sur Mac) trouve les hôtes, les services, les conteneurs, les alertes, les tableaux de bord, les sources, les projets, les personnes, les sections des paramètres et les articles de la documentation. Cherchez par une partie du nom, une adresse IP, une image de conteneur ou un tag. Les résultats ne contiennent que ce à quoi vous avez accès.
