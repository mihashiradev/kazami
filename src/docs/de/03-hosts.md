---
title: Hosts, Dienste und Container
description: Wie Sie einen Server hinzufügen und wo Sie seine Diagramme, Programme, Container und Logs finden.
---

## Liste der Hosts

**Hosts** zeigt alle Maschinen mit dem Agenten. Oben steht, wie viele Hosts online und wie viele offline sind.

![Liste der Hosts als Karten](hosts.jpg)

- **Karten**, **Tabelle** oder **Heatmap** – drei Ansichten derselben Liste. In der Heatmap ist jeder Host eine Kachel, gefärbt nach der gewählten Metrik.
- Filter: nach Projekt, **Auffällig**, **Offline**. Die Suche findet Name, OS, IP und Tags.
- Ein Host ist auffällig, wenn er sich nicht meldet oder wenn mit einem Teil seiner Container etwas nicht stimmt.

Die Liste aktualisiert sich von selbst: Ein ausgefallener Container ist nach wenigen Sekunden zu sehen. Ein Host gilt als **offline**, wenn sein Agent 90 Sekunden lang nichts gesendet hat.

## Host hinzufügen

Klicken Sie auf **Host hinzufügen**. Es öffnet sich ein Assistent mit vier Schritten.

1. **Methode.** `docker run` – ein einziger Befehl auf dem Server. **Docker Compose** – ein Dienst für Ihre Compose-Datei. **Eigene OTLP-Quelle** – wenn Sie bereits einen OpenTelemetry Collector oder ein SDK einsetzen.
2. **Angaben.** Der Name des Hosts (meist gleich dem Hostnamen der Maschine) und das Projekt.
3. **Installation.** Kopieren Sie den Befehl und führen Sie ihn auf dem Server aus. Der Ingest-Schlüssel ist schon eingetragen.
4. **Prüfung.** Kazami wartet auf die ersten Daten vom Agenten und meldet, wenn der Host da ist.

![Assistent zum Hinzufügen eines Hosts](add-host.jpg)

> **Wichtig.** Um Container zu sehen, braucht der Agent Zugriff auf den Docker-Socket. Gibt es auf dem Host keine Container, müssen Sie diesen Zugriff nicht erteilen: Die Metriken des Systems kommen trotzdem an.

### Was der Agent tut

- **Er liest nur.** Die Festplatten des Servers sind für ihn ohne Schreibrecht eingebunden, und Docker fragt er nur ab. Container startet und stoppt der Agent nur, wenn Sie es ihm auf dem Server selbst [erlaubt haben](#container-steuern).
- **Er erwartet nichts von außen.** Der Agent sendet die Daten selbst an den Hub, Sie müssen auf dem Server also keine Ports öffnen.
- **Er bewahrt Daten auf, wenn die Verbindung fehlt.** Solange der Hub nicht erreichbar ist, schreibt der Agent die Daten auf die Festplatte (bis zu 256 MB) und sendet sie, sobald die Verbindung wieder steht. Dafür ist das Volume `kazami-agent` im Befehl da, entfernen Sie es nicht.

Eine Festplatte, die erst nach dem Start des Agenten angeschlossen wurde, erscheint nach `docker restart kazami-agent` in den Diagrammen.

### Einstellungen des Agenten

Das sind Umgebungsvariablen im Befehl. Nur die ersten beiden sind Pflicht.

| Variable | Bedeutung |
| --- | --- |
| `KAZAMI_HUB` | Adresse des Hubs |
| `KAZAMI_TOKEN` | Der Schlüssel aus dem Assistenten |
| `KAZAMI_HOSTNAME` | Name des Hosts in Kazami; ohne die Variable gilt der Hostname des Servers |
| `KAZAMI_TAGS` | Tags, durch Kommas getrennt, höchstens acht |
| `KAZAMI_PROJECT` | Kurzname des Projekts, falls der Schlüssel keines hat |
| `KAZAMI_BUFFER_MB` | Wie viel Speicherplatz genutzt werden darf, solange der Hub nicht erreichbar ist, standardmäßig 256 |
| `KAZAMI_CA_FILE` | Datei mit dem Zertifikat Ihrer eigenen Zertifizierungsstelle, falls der Hub eine solche nutzt |
| `KAZAMI_HUB_PIN` | Fingerabdruck des Schlüssels, wenn der Hub sein Zertifikat selbst signiert hat |
| `KAZAMI_ACTIONS` | `true` erlaubt es, Container dieses Servers zu starten, zu stoppen und neu zu starten, siehe unten |
| `KAZAMI_DOCKER_SOCKET` | Wo Docker oder Podman zu finden ist, standardmäßig `/var/run/docker.sock` |
| `KAZAMI_SCRAPE_ALLOW` | Was der Agent zusätzlich abrufen darf, zum Beispiel `10.0.5.0/24,10.0.7.3`. Standardmäßig nur seinen eigenen Server. `off` verbietet das Abrufen ganz |
| `KAZAMI_LOGS_ALLOW` | Weitere Verzeichnisse, in denen der Agent Logdateien lesen darf, zum Beispiel `/srv/shop/logs,/opt/app/logs`. Standardmäßig nur `/var/log`. `off` verbietet das Lesen von Dateien ganz |
| `KAZAMI_CHECKS_ALLOW` | In welchen weiteren privaten Netzwerken der Agent [Adressen prüfen](checks#wer-prüft) darf, zum Beispiel `10.0.5.0/24`. `off` verbietet Checks ganz |
| `KAZAMI_PROCESSES` | Was über [Prozesse](#prozesse) erfasst wird: `on` – die Namen der Programme, das ist der Standard; `args` – auch die Argumente; `off` – nichts |
| `KAZAMI_SMART` | `true` fragt den Zustand der Festplatten ab. Dafür sind mehr Rechte nötig, siehe unten |
| `KAZAMI_WATCH_…` | Wem dieser Agent meldet, [dass der Hub selbst ausgefallen ist](alerts#wenn-der-hub-selbst-ausfällt) |
| `KAZAMI_HUB_CONNECT` | Wohin sich der Agent statt zur Adresse des Hubs verbindet, zum Beispiel `127.0.0.1:443` für einen Agenten direkt neben dem Hub |

### Server ohne Docker

Der Agent ist ein einzelnes Programm und kann deshalb auch als systemd-Dienst laufen. Legen Sie `kazami-agent` in `/usr/local/bin` und die fertige Datei `kazami-agent.service` in `/etc/systemd/system` ab und tragen Sie die Adresse des Hubs und den Schlüssel in `/etc/kazami-agent.env` ein. Führen Sie dann `systemctl enable --now kazami-agent` aus.

### Podman

Container von Podman ab Version 4 sieht der Agent genauso wie Container von Docker. Schalten Sie auf dem Server zuerst den Podman-Socket ein und sorgen Sie dafür, dass die Container nach einem Neustart des Servers wieder starten:

```bash
sudo systemctl enable --now podman.socket podman-restart
```

Nehmen Sie dann den Befehl aus dem Assistenten, ersetzen Sie `docker run` durch `sudo podman run` und die Zeilen mit `--restart` und `docker.sock` durch diese:

```bash
  --restart always \
  --security-opt label=disable \
  -v /run/podman/podman.sock:/var/run/docker.sock:ro \
```

Die Zeile `label=disable` ist dort nötig, wo SELinux aktiv ist: Ohne sie kommt der Agent nicht an den Socket. Läuft der Agent als systemd-Dienst, genügt `KAZAMI_DOCKER_SOCKET=/run/podman/podman.sock` in `/etc/kazami-agent.env`.

**Container eines normalen Benutzers.** Jeder Benutzer hat sein eigenes Podman, und der Agent sieht nur in eines davon. Führen Sie als dieser Benutzer `systemctl --user enable --now podman.socket` aus, binden Sie den Socket `/run/user/1000/podman/podman.sock` ein (mit der Nummer des Benutzers statt 1000) und ergänzen Sie den Befehl um `--cap-add DAC_OVERRIDE`: Ohne dieses Recht lässt sich der Socket eines anderen Benutzers nicht öffnen.

### Zustand der Festplatten

mdraid-Arrays und ZFS-Pools sieht der Agent ohne weitere Einstellungen: ob einem Array eine Festplatte fehlt und ob gerade ein Rebuild läuft. Um eine Festplatte selbst nach ihrem Zustand zu fragen (SMART), braucht er mehr Rechte, deshalb ist das standardmäßig ausgeschaltet.

- **Neuer Host** – schalten Sie im Assistenten **Zustand der Festplatten (SMART)** ein.
- **Server mit dem Hub** – führen Sie das Installationsskript noch einmal mit `--smart` aus.
- **Der Agent läuft schon** – entfernen Sie den Container und führen Sie denselben Befehl mit den folgenden zusätzlichen Zeilen aus. Schlüssel und Volume bleiben gleich.

```bash
  --cap-add SYS_RAWIO --cap-add SYS_ADMIN \
  --device-cgroup-rule 'b 8:* r' \
  --device-cgroup-rule 'b 259:* r' \
  --device-cgroup-rule 'c 10:249 r' \
  -e KAZAMI_SMART=true \
```

Für den systemd-Dienst tragen Sie `KAZAMI_SMART=true` in `/etc/kazami-agent.env` ein, führen `systemctl edit kazami-agent` aus, fügen die folgenden Zeilen ein und starten den Dienst neu:

```ini
[Service]
CapabilityBoundingSet=CAP_SYS_RAWIO CAP_SYS_ADMIN
```

> **Wichtig.** `SYS_ADMIN` ist ein weitreichendes Recht, fast so umfassend wie das eines Systemadministrators. Der Agent liest damit nur. Wenn Ihnen das trotzdem zu weit geht, lassen Sie SMART ausgeschaltet: Arrays und Pools sind auch ohne dieses Recht sichtbar.

Der Agent fragt die Festplatten alle 10 Minuten ab und weckt keine, die im Ruhezustand sind. Solange eine Festplatte schläft, sehen Sie ihre letzte Antwort. Mit SMART kommen auch Belegung und Fehler von ZFS-Pools hinzu.

SAS-Festplatten und Festplatten hinter einem Hardware-RAID-Controller sind nicht sichtbar. Virtuelle Festplatten haben keine Zustandsdaten.

### Grafikkarten

- **AMD und Intel** funktionieren ohne weitere Einstellungen. Bei Intel ist die Auslastung der Anteil der Zeit, in der die Karte nicht geschlafen hat.
- **NVIDIA** braucht den Treiber und das NVIDIA Container Toolkit. Schalten Sie im Assistenten **NVIDIA-Grafikkarte** ein oder ergänzen Sie den Befehl um `--gpus all`. Dem systemd-Dienst genügt der Treiber mit dem Programm `nvidia-smi`.

Eine schlafende Karte weckt der Agent nicht: Ihre Auslastung ist null.

## Seite des Hosts

Öffnen Sie einen Host aus der Liste, um alle seine Metriken zu sehen: CPU, RAM, Festplatte, Netzwerk, Load Average und Temperatur. Falls vorhanden, auch Grafikkarten, Lüfter und Akku. Den Zeitraum der Diagramme wählen Sie oben auf der Seite (1 h, 6 h, 24 h, 7 d); die Daten aktualisieren sich von selbst.

![Seite des Hosts: Diagramme und Ereignisse](host.jpg)

Ziehen Sie über ein beliebiges Diagramm, um einen Zeitabschnitt zu markieren. Er wird in allen Diagrammen hervorgehoben, und die Schaltfläche **Logs dieses Zeitfensters** öffnet die Logs des Hosts für genau diesen Abschnitt.

Die Schaltfläche **Vergrößern** zeigt nur diesen Abschnitt.

Die Diagramme stehen untereinander auf einer gemeinsamen Zeitachse: Fahren Sie mit der Maus über eines davon, und Sie sehen, was die anderen in diesem Moment gezeigt haben. Die gepunktete Linie ist dieselbe Zeit gestern oder, bei Zeiträumen über einem Tag, vor einer Woche. Hat sich der Host nicht gemeldet, ist diese Zeit in allen Diagrammen rot hinterlegt.

Rechts neben den Diagrammen stehen die Ereignisse des Hosts, die Container, die ihn am stärksten auslasten, der Zustand seiner Festplatten, die gesammelten Logs und Angaben zum Server.

### Prozesse

Unter den Diagrammen von CPU und RAM sehen Sie, welche Programme den Server ausgelastet haben. Ziehen Sie über eine Lastspitze, und die Liste zeigt, wer sie verursacht hat, auch wenn das letzte Nacht war. Ohne Auswahl zeigt sie die letzten fünf Minuten.

- **Eine Zeile ist ein Programm.** Zwanzig `php-fpm`-Prozesse in einem Container sind eine Zeile mit der Zahl 20.
- **Neben dem Namen** steht der Container mit einem Link oder die systemd-Unit.
- **CPU** ist der Mittelwert über den gewählten Zeitraum, 100 % sind ein Kern. **RAM** ist der Höchstwert in diesem Zeitraum; was sich die Prozesse eines Programms teilen, zählt nur einmal.
- **Nur nennenswerte Prozesse.** Der Agent sendet die zehn größten nach CPU und die zehn größten nach RAM, ab 1 % eines Kerns oder 50 MB. Ein Programm, das nicht in der Liste steht, kann also trotzdem auf dem Server laufen.
- **Kurzlebige Prozesse**, zum Beispiel Schritte eines Builds, zählen zur Last des Programms, das sie gestartet hat.

Die Seite eines Containers hat dieselbe Liste, wenn darin mehr als ein Programm läuft. Für Dashboards gibt es die fertigen Metriken **Prozess-CPU** und **Prozess-RAM**, und Sie können Kazami AI fragen: „Was hat db-01 um drei Uhr nachts ausgelastet?“.

Standardmäßig sendet der Agent nur die Namen der Programme, denn Argumente können Passwörter enthalten. Brauchen Sie die Argumente, setzen Sie auf dem Server selbst `KAZAMI_PROCESSES=args`. Was nach einem Passwort aussieht, macht der Agent vor dem Senden unkenntlich, aber jedes Geheimnis zu erkennen ist unmöglich. `KAZAMI_PROCESSES=off` schaltet die Erfassung aus. Vom Hub aus lässt sich beides nicht ändern.

Wie viel Prozesse von Festplatten lesen und darauf schreiben, verrät der Kernel nur mit dem Recht `SYS_PTRACE`: Ergänzen Sie den Befehl des Agenten um `--cap-add SYS_PTRACE`. Mit diesem Recht lässt sich der Speicher jedes Programms auf dem Server lesen, erteilen Sie es also nicht ohne Bedarf.

### Logs aus Dateien

Ein Programm schreibt seine Logs in eine Datei und nicht nach stdout eines Containers? Auch die liest der Agent.

1. Klicken Sie auf der Seite des Hosts in der Karte **Logs** auf **Einrichten**.
2. Wählen Sie eine der Dateien, die der Agent gefunden hat, oder klicken Sie auf **Datei hinzufügen** und geben Sie den vollständigen Pfad ein. Er darf `*` und `?` enthalten: `/var/log/nginx/*.log`.
3. Prüfen Sie den Namen: Unter ihm stehen die Zeilen in **Logs**. Ist es der Name eines Dienstes ohne Container, erscheinen die Zeilen auch auf der Seite dieses Dienstes.
4. Speichern Sie. Nach einer halben Minute steht neben der Datei, ob der Agent sie liest und, wenn nicht, warum.

Dateien von nginx, Postgres und MySQL zerlegt Kazami auf Wunsch sofort in Felder: Sie können dann nach `status:>=500` suchen oder Zeilen nach `path` zählen. Dafür gibt es unter der Datei einen Schalter, er wird nur einmal gebraucht.

- **Alte Zeilen** werden nicht gesendet: nur die letzte Stunde und danach alles Neue.
- **Bei der Rotation** gehen keine Zeilen verloren. Komprimieren Sie die Kopie bei `copytruncate` nicht sofort (`delaycompress`): Der Agent liest daraus die letzten Zeilen. Nach einem Neustart macht er an derselben Stelle weiter.
- **Mehrzeilige Einträge**, zum Beispiel ein Fehler mit Stacktrace, kommen als eine Zeile an.
- **Komprimierte Dateien** (`.gz`) und Binärdateien werden nicht gelesen.
- Pro Host sind höchstens 20 Pfade und 100 Dateien möglich.

**Andere Verzeichnisse.** Der Agent liest nur `/var/log`: Sonst könnte jeder, der in den Hub gelangt, jede Datei des Servers lesen. Weitere Verzeichnisse gibt der Besitzer des Servers frei, und zwar auf dem Server selbst:

- **Neuer Host** – tragen Sie sie im Assistenten unter **Verzeichnisse mit Logs** ein.
- **Server mit dem Hub** – fügen Sie in `/opt/kazami/.env` die Zeile `KAZAMI_LOGS_ALLOW=/srv/shop/logs` hinzu und führen Sie dort `docker compose up -d` aus.
- **Der Agent läuft schon** – entfernen Sie seinen Container und führen Sie denselben Befehl mit dem Zusatz `-e KAZAMI_LOGS_ALLOW=/srv/shop/logs` aus. Schlüssel und Volume bleiben gleich.

Einen Link, der aus einem freigegebenen Verzeichnis hinausführt, öffnet der Agent nicht.

### Festplatten und Arrays

Der Abschnitt erscheint, wenn der Agent Festplatten, RAID-Arrays oder ZFS-Pools kennt. Auffälliges steht oben.

| Zustand | Was er bedeutet | Was zu tun ist |
| --- | --- | --- |
| **in Ordnung** | Alles gut | – |
| **ohne Redundanz** | Das Array oder der Pool funktioniert, übersteht aber keinen weiteren Ausfall, oder der Pool hat Fehler | Die ausgefallene Festplatte ersetzen |
| **fällt bald aus** | Die Festplatte meldet selbst, dass sie ersetzt werden muss | Das Backup prüfen und die Festplatte ersetzen |
| **defekt** | Das Array oder der Pool arbeitet nicht mehr | Die Daten wiederherstellen |
| **keine Angabe** | Die Festplatte gibt keine Auskunft über ihren Zustand | – |

Sektoren, die auf Ersatz warten, und nicht lesbare Sektoren sind ein schlechtes Zeichen, auch wenn die Festplatte sich selbst für in Ordnung hält.

### Host verschieben oder entfernen

Die Schaltfläche **Verwalten** oben auf der Seite sehen Personen, die Hosts ändern dürfen.

- **Projekt des Hosts.** Neue Daten gehen in das gewählte Projekt, die bisherigen Diagramme bleiben im alten. Die Auswahl hier hat Vorrang vor dem Schlüssel des Agenten: Der entscheidet nur bei der ersten Verbindung.
- **Host entfernen.** Der Host verschwindet aus den Listen, und sein Agent sendet keine Daten mehr. Bereits gesammelte Metriken bleiben, bis ihre Aufbewahrungszeit abläuft.

Wenn Sie `KAZAMI_HOSTNAME` ändern, bleibt es derselbe Host, und alte Links zu ihm funktionieren weiter. In den Diagrammen bleiben die Daten unter dem alten Namen getrennt.

## Dienste

Ein **Dienst** ist ein Programm, zum Beispiel eine API oder eine Datenbank, egal wie viele Container es hat. Einzurichten ist nichts, Kazami findet Dienste selbst:

- **Docker Compose und Podman** – ein Dienst aus der Compose-Datei. Mehrere seiner Container auf einem Server sind ein Dienst.
- **Docker Swarm** – ein Dienst eines Stacks mit seinen Containern auf allen Servern.
- **Ein Container ohne Compose** – ein Dienst mit dem Namen des Containers.
- **OTLP** – ein Programm, das seine Metriken, Logs und Traces selbst sendet, nach seinem `service.name`.

Die Seite eines Dienstes zeigt Anfragen, die Last aller seiner Container und die Logs auf einer Zeitachse. Anfragen, Fehler und Antwortzeit gibt es, wenn das Programm Traces oder HTTP-Metriken über OTLP sendet. Unter den Diagrammen stehen häufige Fehler aus den Logs, rechts Ereignisse, Hosts, Container und Datenquellen. **„2 von 3 Containern laufen“** zählt die Container, die Kazami gefunden hat: Ein entfernter verschwindet aus beiden Zahlen.

### Metriken von Datenbanken und nginx

**PostgreSQL**, **MySQL** und MariaDB, **Redis** und Valkey sowie **nginx** erkennt Kazami am Image des Containers. Für sie gibt es fertige Diagramme und Regeln: Verbindungen, Abfragen, Cache-Treffer, RAM, Größe der Datenbanken.

1. Öffnen Sie den Dienst und klicken Sie auf **Metriken anbinden**.
2. Führen Sie den angezeigten Befehl aus. Er legt einen Benutzer an, der nur Statistiken lesen darf; das Passwort ist schon erzeugt. Für nginx ist es ein Konfigurationsblock.
3. Klicken Sie auf **Prüfen**. Stimmt etwas nicht, sagt Kazami in Worten, was: keine Verbindung, falsches Passwort, fehlendes Recht.
4. Klicken Sie auf **Diagramme anzeigen**. Die fertigen Regeln werden dabei ebenfalls eingeschaltet. Jede davon gilt für alle Programme dieses Typs im Projekt.

Zu installieren ist nichts: Die Datenbank liest der Agent auf demselben Host aus. Auch ihr Port muss nicht veröffentlicht werden.

- **Programm ohne Container.** Klicken Sie unter **Dienste** auf **Dienst hinzufügen** und wählen Sie das Programm und den Host.
- **Eigenes Image.** Hat Kazami das Programm nicht erkannt, klicken Sie unter dem Namen des Dienstes auf den Typ und wählen Sie den richtigen. Dasselbe bewirkt das Container-Label `kazami.type=postgres` (`mysql`, `redis`, `nginx`, `none`).
- **Es gibt schon einen Exporter.** Klicken Sie im Fenster auf **Sammelt bereits ein Exporter die Metriken?** und wählen Sie seine Quelle.
- **Eigene Diagramme.** **In Dashboards kopieren** erstellt eine Kopie der Seite, die Sie ändern können. Die Seite selbst wird mit Kazami aktualisiert.

#### Wo das Passwort liegt

Normalerweise speichert der Hub das Passwort verschlüsselt. Wenn Sie das nicht möchten, wählen Sie **In einer Datei auf dem Host**: Legen Sie das Passwort in einer Datei in `/etc/kazami/secrets` ab und geben Sie Kazami nur den Namen der Datei. Der Agent liest sie und sendet das Passwort nie an den Hub. Wenn Sie das Passwort ändern, genügt es, die Datei anzupassen.

#### Was der Agent kann

- PostgreSQL, MySQL und Redis werden von Prometheus-Exportern ausgelesen. Sie sind im Image des Agenten schon enthalten und laufen nur, solange eine solche Datenbank angebunden ist. Läuft der Agent als systemd-Dienst, entpacken Sie das Archiv `kazami-exporters` aus dem Release nach `/usr/local/lib/kazami-agent`.
- Ein Exporter bekommt nicht die Rechte des Agenten: Dateien des Servers und Docker sind für ihn gesperrt. Dafür ist Linux ab 5.13 nötig. Bei Kerneln vor 6.7 sind seine ausgehenden Verbindungen nicht auf den Port der Datenbank beschränkt.
- Statistiken zu einzelnen Tabellen gibt es nicht: In einer großen Datenbank wären das Zehntausende von Zeitreihen. Wenn Sie sie brauchen, betreiben Sie einen eigenen postgres_exporter und binden Sie ihn als Quelle an.
- Einen selbst gebauten Exporter geben Sie auf dem Server an: `KAZAMI_EXPORTER_POSTGRES=/path/to/file`, ebenso `MYSQL` und `REDIS`. Es muss ein statisches Binary sein.

### Ein Dienst auf mehreren Servern

Dieselbe Compose-Datei auf zwei Servern zeigt Kazami als zwei Dienste: Meist sind das verschiedene Programme. Ist es ein einziges Programm, klicken Sie auf der Seite des Dienstes auf **Zusammenfassen**, dann sind Last und Diagramme gemeinsam. **Nach Hosts trennen** macht das rückgängig. Alte Links funktionieren in beiden Fällen. Swarm-Dienste werden von selbst zusammengefasst.

### OTLP-Daten mit Containern verknüpfen

Sendet ein Programm die ID seines Containers (das Attribut `container.id`, viele SDKs setzen es), zeigt Kazami seine Daten von selbst auf der Seite des Dienstes. Andernfalls öffnen Sie den Dienst des Programms, klicken auf **Container angeben** und wählen den richtigen aus. Das Symbol neben einer Quelle löst die Verknüpfung. Ihre Auswahl hat Vorrang vor der automatischen.

### Dienste oder Container im Menü

Im Menü links steht eine der beiden Listen, die andere finden Sie im Tab daneben. Die Auswahl treffen Sie unter **Einstellungen → Allgemein → Dienste und Container** für die ganze Organisation. Neue Organisationen beginnen mit **Dienste**. Läuft jedes Programm in einem einzigen Container, ist **Container** praktischer.

## Container

Unten auf der Seite des Hosts stehen seine Container mit den wichtigsten Metriken. Die Liste über alle Hosts finden Sie unter **Container**.

Zustände eines Containers:

| Zustand | Was er bedeutet |
| --- | --- |
| **Läuft** | Alles gut. |
| **Unhealthy** | Der Container läuft, aber sein Healthcheck schlägt fehl. |
| **Neustartschleife** | Der Container stürzt immer wieder ab und startet neu. |
| **Abgestürzt** | Der Container wurde mit einem Fehler beendet. |
| **Gestoppt** | Der Container hat ohne Fehler geendet oder wurde von Hand gestoppt. |
| **Offline** | Der Agent auf dem Host meldet sich nicht, der Zustand ist also unbekannt. |

Eine Neustartschleife sind drei oder mehr Neustarts in 10 Minuten. Die Spalte **Neustarts** zeigt, wie viele es in der letzten Stunde waren.

Bei einem abgestürzten Container steht auch der Grund: der Exit-Code, zu wenig RAM und die letzte Zeile seiner Ausgabe. Soll diese Zeile nicht angezeigt werden, geben Sie dem Container das Label `kazami.logs=false`.

Ein entfernter Container verschwindet sofort aus den Listen. Einer, der abgestürzt ist und dann entfernt wurde, bleibt noch einen Tag stehen, damit Sie ihn nicht übersehen.

Klicken Sie auf einen Container, um Details, Diagramme, Logs und **Ereignisse** zu sehen: Starts, Abstürze und Neustarts der letzten 30 Tage. Ist ein Container gerade gestört, ist die Zeit seit Beginn der Störung in allen Diagrammen hervorgehoben.

### Container steuern

Auf seiner Seite können Sie einen Container **starten**, **stoppen** und **neu starten**. Standardmäßig ist das ausgeschaltet: Die Erlaubnis erteilen Sie auf dem Server selbst, und aus Kazami heraus kann sie niemand einschalten, auch nicht der Besitzer.

- **Neuer Host**: Schalten Sie im Assistenten **Steuerung erlauben** ein.
- **Server mit dem Hub**: Führen Sie das Installationsskript noch einmal mit `--actions` aus.
- **Der Agent läuft schon**: Entfernen Sie den Container des Agenten und führen Sie denselben Befehl mit dem Zusatz `-e KAZAMI_ACTIONS=true` aus. Schlüssel und Volume bleiben gleich.

Die Schaltflächen sehen der Besitzer, Administratoren und Personen, deren Rolle das Recht **Steuerung von Containern** hat. Ein Engineer hat es standardmäßig nicht. API-Token, Kazami AI und Assistenten über MCP können Container nicht steuern.

Stoppen und Neustarten verlangen einen zweiten Klick. Jede Aktion landet im **Audit-Log**: wer was wann getan hat und, falls es nicht geklappt hat, warum. Antwortet der Agent nicht innerhalb von 10 Sekunden, wird der Auftrag verworfen und auch später nicht ausgeführt.

Um die Steuerung für einen einzelnen Container zu verbieten, geben Sie ihm das Label `kazami.actions=false`. Hub und Agent haben es schon. Container entfernen, ihre Einstellungen ändern oder ein Terminal darin öffnen kann Kazami nicht.

> **Wichtig.** Mit dieser Erlaubnis kann jeder, der in den Hub gelangt, Container auf dem Server stoppen. Schalten Sie sie nur dort ein, wo Sie sie wirklich brauchen, und bitten Sie alle, die Anmeldung mit einem Code einzuschalten.

### Docker Swarm

Installieren Sie auf jedem Server des Clusters einen Agenten: Er sieht nur die Container seines eigenen Servers. Einzurichten ist nichts.

- Ein Container heißt nach seinem Platz im Dienst: `shop_api.2` ist der zweite Container des Dienstes `api` aus dem Stack `shop`. Ersetzt Swarm einen Container durch einen neuen, laufen Verlauf und Diagramme unter demselben Namen weiter.
- Unter **Container** fasst die Gruppierung **Stack** Swarm-Stacks und Compose-Projekte zusammen, **Dienst** alle Container eines Dienstes.
- Swarm startet einen abgestürzten Container nicht neu, sondern erstellt einen neuen. Kazami zählt das als Neustart, eine Neustartschleife ist also auch hier zu sehen.
- Schaltflächen zur Steuerung gibt es bei solchen Containern nicht: Swarm würde einen gestoppten sofort durch einen neuen ersetzen. Ändern Sie den Dienst selbst, zum Beispiel mit `docker service update --force shop_api`.
- Um den Cluster als Ganzes zu sehen, mit seinen Servern, der benötigten Anzahl der Container und dem, was nicht startet, schalten Sie [Cluster](clusters) ein. Dort steht auch, wie Sie Kubernetes anbinden.
