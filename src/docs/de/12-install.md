---
title: Hub installieren und aktualisieren
description: Wie Sie den Hub installieren, HTTPS einrichten, aktualisieren, auf eine andere Maschine umziehen und den Zugang wiederherstellen.
---

Der Hub ist ein einziger Container. Eine Datenbank oder andere Dienste daneben braucht er nicht.

## Was Sie brauchen

- Eine Linux-Maschine mit Docker: amd64, arm64 oder armv7.
- Freie Ports 80 und 443. Soll der Hub aus dem Internet erreichbar sein, müssen sie auch von außen offen sein.
- Eine Domain, die auf diese Maschine zeigt. Es geht auch ohne, siehe [HTTPS ohne Proxy](#https-ohne-proxy).

Die Ressourcen hängen von der Zahl der Hosts ab und davon, wie viele Metriken Ihre Programme senden:

| Last | Prozessor | RAM | Speicherplatz pro Tag |
| --- | --- | --- | --- |
| Bis 50 Hosts, 50.000 Zeitreihen, 5 GB Logs am Tag | 1 Kern | 1 GB | etwa 3 GB |
| Bis 500 Hosts, 1 Million Zeitreihen, 50 GB Logs am Tag | 8 Kerne | 16 GB | etwa 30 GB |

Multiplizieren Sie die letzte Spalte mit der Aufbewahrungszeit in Tagen. Eine SSD ist besser. Alte Metriken belegen weniger Platz, wenn sie [verdichtet](settings#daten) werden.

## Installation mit einem Befehl

```bash
curl -fsSL https://github.com/mihashiradev/kazami/releases/latest/download/install.sh | sh
```

Das Skript prüft Docker und die Ports, fragt nach der Adresse, erzeugt den Schlüssel und startet den Hub und einen Agenten für denselben Server. Am Ende gibt es einen Link mit dem Einrichtungscode aus: Öffnen Sie ihn, geben Sie der Organisation einen Namen, behalten Sie die Funktionen, die Sie brauchen, und legen Sie den Besitzer an. Die Diagramme dieses Servers sind sofort da.

Fehlt etwas, sagt das Skript, was zu tun ist, und ändert nichts. Die Einstellungen liegen in `/opt/kazami`, die Daten in Docker-Volumes. Hat die Maschine nur eine interne Adresse, fragt das Skript die externe bei `api.ipify.org` ab; mit `--address` entfällt diese Anfrage.

> **Wichtig.** Das Skript zeigt `KAZAMI_SECRET_KEY` nur einmal an. Bewahren Sie eine Kopie außerhalb dieser Maschine auf: Mit diesem Schlüssel sind Passwörter, Token und Backups verschlüsselt, ohne ihn lassen sie sich nicht lesen.

| Option | Was sie bewirkt |
| --- | --- |
| `--address hub.example.com` | Legt die Adresse ohne Rückfrage fest. |
| `--self-signed` | Der Hub signiert sein Zertifikat selbst. Für ein Netzwerk ohne Internet. |
| `--no-agent` | Diesen Server nicht überwachen. |
| `--actions` | Erlaubt es, Container dieses Servers aus Kazami zu starten und zu stoppen, siehe „Hosts, Dienste und Container“. |
| `--smart` | Fragt den Zustand der Festplatten ab. Der Agent erhält mehr Rechte, siehe „Hosts, Dienste und Container“. |
| `--dir /srv/kazami` | Ein anderes Verzeichnis für die Einstellungen. |
| `--yes` | Keine Rückfragen. |

Optionen stehen nach `sh -s --`: `curl … | sh -s -- --address hub.example.com`.

Die Ports für OTLP über gRPC und für Syslog öffnet das Skript nicht: Sie arbeiten ohne Verschlüsselung. Wenn Sie sie brauchen, legen Sie in `/opt/kazami` die Datei `docker-compose.override.yml` an und führen dort `docker compose up -d` aus:

```yaml
services:
  hub:
    command: serve ${KAZAMI_TLS} --https-addr=:8443
    ports:
      - "4317:4317"
      - "514:514/udp"
      - "514:514/tcp"
```

## Manuelle Installation mit Docker Compose

Zusammen mit dem Hub startet Caddy: Es holt und erneuert das Zertifikat selbst.

1. Laden Sie `docker-compose.yml` und `Caddyfile` aus dem Verzeichnis `deploy` des Repositorys herunter und legen Sie beide in dasselbe Verzeichnis.
2. Legen Sie daneben eine Datei `.env` an:

   ```bash
   KAZAMI_SECRET_KEY=   # hier die Ausgabe von openssl rand -base64 32 einfügen
   KAZAMI_PUBLIC_URL=https://hub.example.com
   ```

3. Starten Sie alles: `docker compose up -d`.
4. Führen Sie `docker compose logs hub` aus und öffnen Sie den Link aus dem Log: Der Einrichtungscode ist schon darin.

Der Code gilt 24 Stunden. Einen neuen gibt `docker compose exec hub kazami-hub setup-code` aus.

> **Wichtig.** Bewahren Sie eine Kopie von `KAZAMI_SECRET_KEY` außerhalb dieser Maschine auf. Mit diesem Schlüssel sind Passwörter, Token und Backups verschlüsselt. Ohne ihn lassen sie sich nicht lesen.

## Installation in Kubernetes

```sh
helm upgrade --install kazami oci://ghcr.io/mihashiradev/charts/kazami-hub \
  --namespace kazami --create-namespace \
  --set publicUrl=https://kazami.example.com \
  --set ingress.enabled=true --set ingress.tlsSecret=kazami-tls
```

Der Hub läuft als ein Pod mit einem Volume. Der Link für die erste Einrichtung steht in seinem Log, den Befehl dafür zeigt Helm an.

> Das Chart erzeugt `KAZAMI_SECRET_KEY` selbst und legt ihn in einem Secret ab. Bewahren Sie eine Kopie an anderer Stelle auf: Ohne den Schlüssel lassen sich weder Daten noch Backups lesen. Wie Sie ihn auslesen, gibt Helm aus. Beim Aktualisieren oder Entfernen des Charts bleiben Schlüssel und Volume erhalten.

Ohne Ingress leiten Sie die Adresse auf den Service `kazami`, Port 80. Weitere Einstellungen stehen in [values.yaml](https://github.com/mihashiradev/kazami/blob/main/deploy/helm/kazami-hub/values.yaml). Damit Kazami auch den Cluster selbst überwacht, [binden Sie ihn an](clusters).

## HTTPS ohne Proxy

Der Hub kann sich selbst ein Zertifikat von Let's Encrypt holen, ohne Caddy oder nginx:

```bash
docker run -d --name kazami-hub --restart unless-stopped \
  -p 80:8080 -p 443:443 -v kazami-data:/var/lib/kazami \
  -e KAZAMI_SECRET_KEY=… -e KAZAMI_PUBLIC_URL=https://hub.example.com \
  docker.io/mihashiradev/kazami-hub:0 serve --tls-autocert
```

Mit dieser Option akzeptieren Sie die Nutzungsbedingungen von Let's Encrypt. Port 80 wird gebraucht, um die Adresse zu bestätigen und auf HTTPS umzuleiten.

### Ohne Domain

In `KAZAMI_PUBLIC_URL` darf auch die öffentliche IP-Adresse des Servers stehen: `https://203.0.113.7`. Für IP-Adressen stellt Let's Encrypt kurzlebige Zertifikate aus, gültig für 160 Stunden. Der Hub erneuert sie selbst etwa zwei Tage vor Ablauf, Port 80 muss deshalb immer offen sein. Klappt die Erneuerung nicht, wird ein eingebauter Alarm ausgelöst.

### Im Heimnetz

Für eine Adresse wie `192.168.1.5` oder `nas.local` stellt keine öffentliche Zertifizierungsstelle ein Zertifikat aus. Ersetzen Sie `--tls-autocert` durch `--tls-self-signed`, dann signiert der Hub das Zertifikat selbst.

- **Der Browser** warnt einmal, dass er dieses Zertifikat nicht kennt.
- **Agenten** erkennen den Hub am Fingerabdruck seines Schlüssels. Der Assistent für Hosts trägt ihn in den Befehl ein, und der Agent gibt keinem anderen Server Daten. Beim Erneuern ändert sich der Fingerabdruck nicht. Anzeigen lässt er sich so: `docker exec kazami-hub kazami-hub tls-pin`.
- **Programme** mit OTLP und Prometheus brauchen die Zertifikatsdatei. `docker cp kazami-hub:/var/lib/kazami/certs/hub.crt .` kopiert sie. Die Datei wird alle acht Monate erneuert.

## Eigener Proxy

Leiten Sie den Proxy auf Port 8080 des Hubs und übergeben Sie den Header `X-Forwarded-For`. Schalten Sie das Puffern von Antworten aus, sonst kommen Live-Logs und Antworten von Kazami AI stoßweise an. In nginx ist das `proxy_buffering off`.

Dem Header `X-Forwarded-For` vertraut der Hub aus jedem privaten Netzwerk. Gibt es im selben Netzwerk Maschinen, denen Sie nicht vertrauen, lassen Sie nur die Adresse des Proxys zu: `--trusted-proxies 10.0.0.5/32`. Davon hängen der Zugriff nach IP und der Schutz vor dem Erraten von Passwörtern ab.

## Ports

| Port | Wofür | Wird er gebraucht |
| --- | --- | --- |
| 443 oder 8080 | Oberfläche, Agenten, OTLP über HTTP und Prometheus | Ja |
| 4317 | OTLP über gRPC | Wenn Ihre Programme so senden |
| 4318 | OTLP über HTTP ohne den Pfad `/otlp` | Wenn Ihre Programme so senden |
| 514 | Syslog über UDP und TCP | Wenn Sie Geräte mit Syslog haben |

> **Wichtig.** Die Ports 4317, 4318 und 514 arbeiten ohne Verschlüsselung. Öffnen Sie sie nicht zum Internet hin. Programme von außen können `https://hub.example.com/otlp` verwenden.

## Startoptionen

Fügen Sie sie nach `serve` an. Die vollständige Liste zeigt `kazami-hub serve --help`.

| Option | Was sie bewirkt |
| --- | --- |
| `--memory-limit` | Wie viel RAM der Hub belegen darf: `80%` oder `4GiB`. Standard sind 80 %. |
| `--trusted-proxies` | Netzwerke von Proxys, denen der Hub vertraut. |
| `--deny-networks` | Wohin sich der Hub nicht verbinden darf: Webhooks, E-Mail, S3, Prometheus-Ziele. Nützlich, wenn Personen die Einstellungen verwalten, die nicht in Ihr Netzwerk gelangen sollen. |
| `--no-update-check` | Fragt GitHub nicht nach neuen Versionen. |
| `--metrics-addr` | Eine Adresse mit Metriken des Hubs selbst für Prometheus. Sie hat kein Passwort und muss von außen gesperrt sein. |
| `--syslog-addr ""` | Schaltet Syslog aus. Ebenso lassen sich `--otlp-grpc-addr` und `--otlp-http-addr` ausschalten. |

### Traces des Hubs selbst

Ist die Oberfläche langsam, kann der Hub zeigen, wo die Zeit bleibt: Er sendet Traces seiner eigenen Arbeit an einen beliebigen OTLP-Empfänger, auch an sich selbst. Erstellen Sie einen [Ingest-Schlüssel](sources#ingest-schlüssel) und geben Sie dem Hub zwei Variablen:

```env
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
OTEL_EXPORTER_OTLP_HEADERS=Authorization=Bearer%20<KEY>
```

Nach einem Neustart erscheint unter **Traces** der Dienst `kazami-hub`. Den Empfang von Daten der Agenten und Programme zeichnet der Hub nicht auf, es entsteht also keine Endlosschleife.

## Aktualisieren

Einmal am Tag fragt der Hub GitHub nach einer neuen Version und zeigt sie den Besitzern des Hubs unter **Einstellungen → Allgemein → Hub**. Über Ihren Hub teilt er dabei nichts mit, und von selbst aktualisiert er sich nicht.

1. Lesen Sie die Liste der Änderungen.
2. Prüfen Sie, ob es ein aktuelles Backup gibt: **Einstellungen → Daten und Backups**.
3. Führen Sie das Installationsskript noch einmal aus: Schlüssel, Adresse und Daten bleiben erhalten. Bei einer manuellen Installation führen Sie `docker compose pull && docker compose up -d` aus.

Die Unterbrechung dauert meist weniger als eine Minute. Die Agenten bewahren ihre Daten so lange auf und senden sie danach.

Agent und Hub dürfen verschiedene Versionen haben. Den Agenten auf dem Server des Hubs aktualisiert das Skript, die übrigen aktualisieren Sie einzeln: Laden Sie das neue Image herunter und erstellen Sie den Container mit dem Befehl neu, mit dem Sie den Host hinzugefügt haben.

> **Wichtig.** Eine neue Version kann die Datenbank ändern, die alte öffnet sie dann nicht mehr. Zurück führt nur ein Backup, das vor dem Update erstellt wurde.

### Signatur prüfen

Images und Archive sind signiert. Prüfen Sie die Signatur, wenn Sie sicher sein möchten, dass sie aus dem Repository von Kazami stammen:

```bash
cosign verify docker.io/mihashiradev/kazami-hub:0 \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-identity-regexp '^https://github.com/mihashiradev/kazami/\.github/workflows/release\.yml@refs/tags/v'
```

## Umziehen und wiederherstellen

Um den Hub umzuziehen, stellen Sie ihn auf der neuen Maschine aus einem Backup wieder her. Sie brauchen dieselbe `.env` und ein leeres Volume:

```bash
docker compose run --rm -e AWS_ACCESS_KEY_ID=… -e AWS_SECRET_ACCESS_KEY=… \
  hub restore --from s3://kazami-backups/hub --endpoint https://s3.example.com
docker compose up -d
```

Richten Sie dann die Domain auf die neue Maschine. Die übrigen Optionen stehen in [Einstellungen und Zugriff](settings#hub-wiederherstellen).

## Wenn etwas schiefgeht

| Was passiert ist | Was zu tun ist |
| --- | --- |
| Der Besitzer hat das Passwort vergessen oder den zweiten Faktor verloren | `docker compose exec hub kazami-hub reset-owner --disable-mfa` gibt einen einmaligen Link aus. |
| Der Hub meldet, dass der Schlüssel nicht zu den Daten passt | In `.env` steht ein anderer `KAZAMI_SECRET_KEY`. Tragen Sie den vorherigen wieder ein. |
| Jemand anderes könnte den Schlüssel haben | Stoppen Sie den Hub und ersetzen Sie den Schlüssel mit `kazami-hub rotate-key --old-key-file`. Alte Backups lassen sich nur mit dem alten Schlüssel öffnen. |
| Es gibt kein Zertifikat | Prüfen Sie, ob die Adresse auf diese Maschine zeigt und ob die Ports 80 und 443 von außen offen sind, auch in der Firewall Ihres Anbieters. Den Grund zeigt `docker logs kazami-hub`. |
| Der Link mit dem Code ist verloren | `docker exec kazami-hub kazami-hub setup-code` gibt einen neuen aus. |
| Der Agent erwähnt `KAZAMI_HUB_PIN` | Der Hub hat einen anderen Schlüssel: Seine Daten wurden neu angelegt. Fügen Sie den Host noch einmal hinzu oder tragen Sie den neuen Fingerabdruck ein. |
| Sie brauchen mehr Einzelheiten | **Einstellungen → Allgemein → Detailgrad des Hub-Logs** gilt bis zum Neustart des Hubs. |
