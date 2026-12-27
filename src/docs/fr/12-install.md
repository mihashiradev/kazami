---
title: Installer et mettre à jour le hub
description: Comment installer le hub, activer HTTPS, mettre à jour, déplacer le hub vers une autre machine et retrouver l’accès.
---

Le hub tient en un seul conteneur. Il n’a besoin ni de base de données ni d’autres services à côté.

## Ce qu’il vous faut

- Une machine Linux avec Docker : amd64, arm64 ou armv7.
- Les ports 80 et 443 libres. Pour joindre le hub depuis internet, ils doivent aussi être ouverts de l’extérieur.
- Un domaine qui pointe vers cette machine. C’est possible aussi sans domaine, voir [HTTPS sans proxy](#https-sans-proxy).

Les ressources dépendent du nombre d’hôtes et de la quantité de métriques envoyées par vos programmes :

| Charge | Processeur | Mémoire | Disque pour un jour de données |
| --- | --- | --- | --- |
| Jusqu’à 50 hôtes, 50 000 séries, 5 Go de logs par jour | 1 cœur | 1 Go | environ 3 Go |
| Jusqu’à 500 hôtes, 1 million de séries, 50 Go de logs par jour | 8 cœurs | 16 Go | environ 30 Go |

Multipliez la dernière colonne par la durée de conservation. Un SSD est préférable. Les anciennes métriques prennent moins de place quand elles sont [agrégées](settings#données).

## Installer avec une seule commande

```bash
curl -fsSL https://github.com/mihashiradev/kazami/releases/latest/download/install.sh | sh
```

Le script vérifie Docker et les ports, demande l’adresse, crée la clé, puis démarre le hub et un agent pour ce même serveur. À la fin, il affiche un lien avec le code de configuration : ouvrez-le, nommez l’organisation, gardez les fonctionnalités dont vous avez besoin et créez le propriétaire. Les graphiques de ce serveur apparaissent aussitôt.

S’il manque quelque chose, le script dit quoi faire et ne modifie rien. Les paramètres sont dans `/opt/kazami`, les données dans des volumes Docker. Si la machine n’a qu’une adresse interne, le script demande l’adresse externe à `api.ipify.org` ; avec `--address`, cette requête n’a pas lieu.

> **Important.** Le script n’affiche `KAZAMI_SECRET_KEY` qu’une seule fois. Gardez-en une copie à l’écart de cette machine : elle chiffre les mots de passe, les jetons et les sauvegardes, et rien de tout cela n’est lisible sans elle.

| Option | Ce qu’elle fait |
| --- | --- |
| `--address hub.example.com` | Définit l’adresse sans poser de question. |
| `--self-signed` | Le hub signe lui-même son certificat. Pour un réseau sans internet. |
| `--no-agent` | Ne pas surveiller ce serveur. |
| `--actions` | Permettre de démarrer et d’arrêter les conteneurs de ce serveur depuis Kazami, voir « Hôtes, services et conteneurs ». |
| `--smart` | Interroger les disques sur leur santé. L’agent reçoit davantage de droits, voir « Hôtes, services et conteneurs ». |
| `--dir /srv/kazami` | Un autre répertoire pour les paramètres. |
| `--yes` | Ne rien demander. |

Les options se placent après `sh -s --` : `curl … | sh -s -- --address hub.example.com`.

Le script n’ouvre pas les ports d’OTLP sur gRPC ni de syslog : ils fonctionnent sans chiffrement. Si vous en avez besoin, créez `docker-compose.override.yml` dans `/opt/kazami` et lancez-y `docker compose up -d` :

```yaml
services:
  hub:
    command: serve ${KAZAMI_TLS} --https-addr=:8443
    ports:
      - "4317:4317"
      - "514:514/udp"
      - "514:514/tcp"
```

## Installer à la main avec Docker Compose

Caddy démarre avec le hub : il obtient et renouvelle lui-même le certificat.

1. Téléchargez `docker-compose.yml` et `Caddyfile` depuis le dossier `deploy` du dépôt et placez-les dans un même répertoire.
2. Créez à côté un fichier `.env` :

   ```bash
   KAZAMI_SECRET_KEY=   # collez le résultat de openssl rand -base64 32
   KAZAMI_PUBLIC_URL=https://hub.example.com
   ```

3. Démarrez : `docker compose up -d`.
4. Lancez `docker compose logs hub` et ouvrez le lien affiché dans le log : il contient déjà le code de configuration.

Le code est valable 24 heures. `docker compose exec hub kazami-hub setup-code` en crée un nouveau.

> **Important.** Gardez une copie de `KAZAMI_SECRET_KEY` à l’écart de cette machine. Elle chiffre les mots de passe, les jetons et les sauvegardes. Sans cette clé, ils sont illisibles.

## Installer dans Kubernetes

```sh
helm upgrade --install kazami oci://ghcr.io/mihashiradev/charts/kazami-hub \
  --namespace kazami --create-namespace \
  --set publicUrl=https://kazami.example.com \
  --set ingress.enabled=true --set ingress.tlsSecret=kazami-tls
```

Le hub tourne dans un seul pod avec un volume. Le lien de première configuration est dans son log, Helm affiche la commande.

> Le chart crée lui-même `KAZAMI_SECRET_KEY` et la conserve dans un Secret. Gardez-en une copie ailleurs : sans la clé, ni les données ni les sauvegardes ne peuvent être lues. Helm affiche comment la récupérer. La mise à jour ou la suppression du chart laisse la clé et le volume en place.

Sans Ingress, dirigez l’adresse vers le service `kazami`, port 80. Les autres paramètres sont dans [values.yaml](https://github.com/mihashiradev/kazami/blob/main/deploy/helm/kazami-hub/values.yaml). Pour que Kazami surveille aussi le cluster lui-même, [connectez-le](clusters).

## HTTPS sans proxy

Le hub peut obtenir lui-même un certificat de Let’s Encrypt, sans Caddy ni nginx :

```bash
docker run -d --name kazami-hub --restart unless-stopped \
  -p 80:8080 -p 443:443 -v kazami-data:/var/lib/kazami \
  -e KAZAMI_SECRET_KEY=… -e KAZAMI_PUBLIC_URL=https://hub.example.com \
  docker.io/mihashiradev/kazami-hub:0 serve --tls-autocert
```

Avec cette option, vous acceptez les conditions de Let’s Encrypt. Le port 80 sert à vérifier l’adresse et à rediriger vers HTTPS.

### Sans domaine

`KAZAMI_PUBLIC_URL` peut contenir l’adresse IP publique du serveur : `https://203.0.113.7`. Pour les adresses, Let’s Encrypt délivre des certificats courts, de 160 heures. Le hub les renouvelle lui-même environ deux jours avant l’échéance, le port 80 doit donc rester ouvert en permanence. Si un renouvellement échoue, une alerte intégrée se déclenche.

### Dans un réseau domestique

Une autorité publique ne délivre pas de certificat pour une adresse comme `192.168.1.5` ou `nas.local`. Remplacez `--tls-autocert` par `--tls-self-signed`, et le hub signe lui-même le certificat.

- **Le navigateur** avertit une fois qu’il ne connaît pas ce certificat.
- **Les agents** reconnaissent le hub à l’empreinte de sa clé. L’assistant d’ajout d’un hôte la met dans la commande, et l’agent ne donne ses données à aucun autre serveur. Un renouvellement ne change pas l’empreinte. Pour la voir : `docker exec kazami-hub kazami-hub tls-pin`.
- **Les programmes** qui utilisent OTLP et Prometheus ont besoin du fichier du certificat. `docker cp kazami-hub:/var/lib/kazami/certs/hub.crt .` le copie. Le fichier est renouvelé tous les huit mois.

## Votre propre proxy

Dirigez le proxy vers le port 8080 du hub et transmettez l’en-tête `X-Forwarded-For`. Désactivez la mise en tampon des réponses, sinon les logs en direct et les réponses de Kazami AI arriveront par à-coups. Dans nginx, c’est `proxy_buffering off`.

Le hub fait confiance à `X-Forwarded-For` depuis n’importe quel réseau privé. Si le même réseau contient des machines auxquelles vous ne faites pas confiance, ne laissez que l’adresse du proxy : `--trusted-proxies 10.0.0.5/32`. L’accès par IP et la protection contre les attaques par force brute en dépendent.

## Ports

| Port | À quoi il sert | En avez-vous besoin |
| --- | --- | --- |
| 443 ou 8080 | L’interface, les agents, OTLP sur HTTP et Prometheus | Oui |
| 4317 | OTLP sur gRPC | Si vos programmes envoient de cette façon |
| 4318 | OTLP sur HTTP sans le chemin `/otlp` | Si vos programmes envoient de cette façon |
| 514 | Syslog en UDP et en TCP | Si vous avez des équipements qui utilisent syslog |

> **Important.** Les ports 4317, 4318 et 514 fonctionnent sans chiffrement. Ne les ouvrez pas à internet. Les programmes extérieurs peuvent utiliser `https://hub.example.com/otlp`.

## Options de démarrage

Ajoutez-les après `serve`. `kazami-hub serve --help` affiche la liste complète.

| Option | Ce qu’elle fait |
| --- | --- |
| `--memory-limit` | La mémoire que le hub peut occuper : `80%` ou `4GiB`. 80 % par défaut. |
| `--trusted-proxies` | Les réseaux des proxys auxquels le hub fait confiance. |
| `--deny-networks` | Là où le hub ne doit pas se connecter : webhooks, messagerie, S3, cibles Prometheus. Utile quand les paramètres sont gérés par des personnes qui ne doivent pas atteindre votre réseau. |
| `--no-update-check` | Ne pas interroger GitHub sur les nouvelles versions. |
| `--metrics-addr` | Une adresse qui fournit à Prometheus les métriques du hub lui-même. Elle n’a pas de mot de passe et doit être fermée de l’extérieur. |
| `--syslog-addr ""` | Désactive syslog. `--otlp-grpc-addr` et `--otlp-http-addr` se désactivent de la même façon. |

### Traces du hub lui-même

Si l’interface est lente, le hub peut montrer où passe le temps : il sait envoyer les traces de son propre travail à n’importe quel récepteur OTLP, y compris à lui-même. Créez une [clé d’envoi](sources#clés-d-envoi) et donnez au hub deux variables :

```env
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
OTEL_EXPORTER_OTLP_HEADERS=Authorization=Bearer%20<KEY>
```

Après un redémarrage, le service `kazami-hub` apparaît dans **Traces**. Le hub n’enregistre pas la façon dont il reçoit les données des agents et des programmes, il n’y a donc pas de boucle.

## Mise à jour

Une fois par jour, le hub demande à GitHub s’il existe une nouvelle version et la signale à ses propriétaires dans **Paramètres → Général → Hub**. Il ne transmet rien sur votre hub et ne se met pas à jour tout seul.

1. Lisez la liste des changements.
2. Vérifiez qu’il existe une sauvegarde récente : **Paramètres → Données et sauvegardes**.
3. Relancez le script d’installation : la clé, l’adresse et les données restent. Si vous avez installé à la main, lancez `docker compose pull && docker compose up -d`.

L’interruption dure en général moins d’une minute. Pendant ce temps, les agents gardent leurs données et les envoient ensuite.

L’agent et le hub peuvent avoir des versions différentes. Le script met à jour l’agent du serveur du hub, les autres se mettent à jour séparément : téléchargez la nouvelle image et recréez le conteneur avec la commande qui a servi à ajouter l’hôte.

> **Important.** Une nouvelle version peut modifier la base de données, et l’ancienne ne pourra alors plus l’ouvrir. Le seul moyen de revenir en arrière est une sauvegarde faite avant la mise à jour.

### Vérifier la signature

Les images et les archives sont signées. Vérifiez la signature si vous voulez être sûr qu’elles ont bien été produites par le dépôt de Kazami :

```bash
cosign verify docker.io/mihashiradev/kazami-hub:0 \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-identity-regexp '^https://github.com/mihashiradev/kazami/\.github/workflows/release\.yml@refs/tags/v'
```

## Déplacer et restaurer

Pour déplacer le hub, restaurez-le à partir d’une sauvegarde sur la nouvelle machine. Il vous faut le même `.env` et un volume vide :

```bash
docker compose run --rm -e AWS_ACCESS_KEY_ID=… -e AWS_SECRET_ACCESS_KEY=… \
  hub restore --from s3://kazami-backups/hub --endpoint https://s3.example.com
docker compose up -d
```

Faites ensuite pointer le domaine vers la nouvelle machine. Les autres options sont dans [Paramètres et accès](settings#restaurer-le-hub).

## En cas de problème

| Ce qui s’est passé | Que faire |
| --- | --- |
| Le propriétaire a oublié son mot de passe ou perdu l’accès à sa double authentification | `docker compose exec hub kazami-hub reset-owner --disable-mfa` affiche un lien à usage unique. |
| Le hub dit que la clé ne correspond pas aux données | `.env` contient une autre `KAZAMI_SECRET_KEY`. Remettez la précédente. |
| Quelqu’un d’autre a peut-être la clé | Arrêtez le hub et remplacez la clé avec `kazami-hub rotate-key --old-key-file`. Les anciennes sauvegardes ne s’ouvrent qu’avec l’ancienne clé. |
| Il n’y a pas de certificat | Vérifiez que l’adresse mène à cette machine et que les ports 80 et 443 sont ouverts de l’extérieur, y compris dans le pare-feu de votre hébergeur. La cause est dans `docker logs kazami-hub`. |
| Le lien avec le code est perdu | `docker exec kazami-hub kazami-hub setup-code` en affiche un nouveau. |
| L’agent mentionne `KAZAMI_HUB_PIN` | Le hub a une autre clé : ses données ont été recréées. Ajoutez l’hôte de nouveau ou indiquez la nouvelle empreinte. |
| Il vous faut plus de détails | **Paramètres → Général → Niveau de détail du log du hub** agit jusqu’au redémarrage du hub. |
