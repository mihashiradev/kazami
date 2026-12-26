---
title: Cluster
description: Docker Swarm und Kubernetes als Ganzes. Server, Dienste, wie viele Container benötigt werden und warum es weniger sind.
---

Der Agent auf einem Server sieht nur die eigenen Container. Der Bereich **Cluster** ergänzt, was der Cluster selbst weiß: welche Server zu ihm gehören, wie viele Container jeder Dienst braucht und was nicht startet. Derzeit versteht Kazami **Docker Swarm** und **Kubernetes**: das gewöhnliche, k3s, RKE2 und das der Cloud-Anbieter.

## Cluster einschalten

Cluster sind ausgeschaltet, bis Sie sie brauchen. Der Besitzer des Hubs schaltet sie im Einrichtungsassistenten ein oder später unter **Einstellungen → Daten und Backups** im Block **Funktionen**. Im Menü erscheint dann der Bereich **Cluster**.

Solange sie ausgeschaltet sind, fragen die Agenten nichts über den Cluster ab, und seine Hosts und Dienste sind wie gewohnt sichtbar.

## Docker Swarm anbinden

- **Die Agenten laufen schon auf den Servern.** Sie müssen nichts tun: Der Cluster erscheint innerhalb einer Minute. Es genügt ein Agent auf mindestens einem Manager.
- **Es gibt noch keine Agenten.** Klicken Sie auf **Cluster anbinden** und führen Sie den Befehl auf einem Manager aus. Swarm installiert den Agenten auf jedem Server, auch auf denen, die später hinzukommen.

> Der Agent liest nur. Die Beschreibung eines Dienstes enthält Umgebungsvariablen, und darin können Passwörter stehen: Der Agent verwirft sie und sendet sie nie an den Hub.

### Wenn der Cluster nicht erscheint

Nur Manager wissen über Swarm Bescheid. Läuft der Agent nur auf Workern, sagt die Seite das und nennt sie. Installieren Sie den Agenten auf einem beliebigen Manager.

Haben mehrere Manager einen Agenten, berichtet einer von ihnen über den Cluster. Meldet er sich nicht mehr, fragt der Hub innerhalb von ein bis zwei Minuten einen anderen.

## Kubernetes anbinden

Hier arbeiten zwei Teile eines Agenten: ein Pod auf jedem Node und zusätzlich `kazami-cluster`, der über den Cluster als Ganzes berichtet.

Öffnen Sie **Cluster → Cluster anbinden → Kubernetes**, wählen Sie ein Projekt und wo der Cluster läuft, und führen Sie den Befehl dort aus, wo `kubectl` eingerichtet ist. Das Fenster wartet auf die ersten Daten und öffnet die Seite des Clusters, meist in weniger als einer Minute.

- **Helm** ist ein einziger Befehl. Er aktualisiert den Agenten auch. Alle Einstellungen stehen in [values.yaml](https://github.com/mihashiradev/kazami/blob/main/deploy/helm/kazami-agent/values.yaml).
- **kubectl** ist dasselbe ohne Helm: eine fertige Datei und der Schlüssel in einem Secret.

> Der Agent liest nur. Auf Secrets und ConfigMaps hat er keinen Zugriff, Befehle in Pods kann er nicht ausführen, und er ändert nichts. Variablen und Argumente der Pods verwirft er und sendet sie nie an den Hub.

Der Agent eines Nodes braucht die Verzeichnisse des Servers: Daraus liest er Metriken und Logs. Verbietet der Cluster das den Pods, erlauben Sie es für den Namespace `kazami`: Der Befehl steht im selben Fenster.

- **GKE Autopilot, EKS Fargate.** Dort lässt sich auf den Nodes nichts installieren, deshalb läuft nur `kazami-cluster`. Zustand, Ereignisse und Ursachen sind sichtbar, die Last der Nodes und die Logs der Pods nicht.
- **OpenShift.** Wählen Sie es im Fenster aus: Das Chart fügt die nötige Berechtigung hinzu.

### Was anders ist als bei Swarm

- **Namen der Container.** Pods haben zufällige Namen, deshalb heißt ein Container nach der Nummer seines Platzes: `shop_api.1`. Ein neuer Pod nimmt den Platz des alten ein, und die Diagramme laufen weiter. Der Name des Pods steht auf der Seite des Containers und in den Logs, Sie können danach suchen.
- **Warnungen von Kubernetes** landen in den Logs, der Quellentyp ist **Kubernetes**. Der Cluster selbst merkt sie sich etwa eine Stunde lang.
- **Ein Update hängt.** Startet die neue Version nicht, während die alte läuft, sagt die Seite das.
- **Volumes** zeigen, wie voll sie sind. **Geplante Jobs** zeigen, wie der letzte Lauf geendet hat.
- **Das Label `cluster`** tragen alle Metriken der Nodes und Pods.
- Container aus Kazami zu starten und zu stoppen ist nicht möglich: In Kubernetes entscheidet das der Cluster selbst.

### Wenn etwas fehlt

- **„Zum Cluster als Ganzem fehlen noch Daten“**: Prüfen Sie den Pod `kazami-cluster` im Namespace `kazami`.
- **„Der Cluster lässt den Agenten Folgendes nicht lesen“**: Die Rolle `kazami-cluster` wurde eingeschränkt. Führen Sie den Befehl aus dem Fenster noch einmal aus.
- **„Den Node überwacht noch ein weiterer Agent“**: Auf dem Server läuft noch ein Agent in Docker. Entfernen Sie ihn, sonst kommen die Daten doppelt an.
- **Container haben keine Diagramme**: Der Agent des Nodes kann kubelet nicht abfragen. Der Grund steht auf der Seite des Hosts.

## Seite des Clusters

Oben steht der Zustand in einem Satz: „Läuft, aber 2 Dienste laufen nicht vollständig“. Darunter:

- **Was nicht startet**: der Dienst, die Ursache und wie viele Container fehlen.
- **Überblick**: Server, die benötigte und die laufende Anzahl der Container und die Last der Server auf einer Zeitachse. Daneben stehen die Ereignisse des Clusters der letzten 30 Tage.
- **Server**: Rolle, Zustand, Last. Ein Server in Wartung ist gekennzeichnet.
- **Dienste**: wie viele der benötigten Container laufen. Auch ein Dienst ohne einen einzigen Container steht hier.
- **Volumes**: welche Volumes die Dienste brauchen und wo diese Dienste laufen.

| Ursache | Was zu prüfen ist |
| --- | --- |
| Kein passender Server | Ob RAM und Kerne reichen und ob die Placement Constraints zu streng sind |
| Das Image lässt sich nicht herunterladen | Name und Tag des Images, Zugriff der Server auf die Registry |
| Stürzt beim Start ab | Die letzten Zeilen im Log des Dienstes, der Exit-Code |
| Healthcheck schlägt fehl | Der Healthcheck selbst und wie lange das Programm zum Starten braucht |
| Startet nicht | Volumes, Ports und Netzwerke in der Beschreibung des Dienstes |

Auf der Seite eines Dienstes steht nun „2 von 3 benötigten laufen“, auf der Seite eines Hosts seine Rolle im Cluster. Die Listen der Hosts und Dienste lassen sich nach Cluster filtern.

## Alarme

Die Regeln sind von Anfang an da, eine für jede Art von Problem. Die Nachricht enthält die Ursache, den Exit-Code und die letzte Zeile, die das Programm geschrieben hat:

- **Kein Server für einen Dienst** seit mehr als zwei Minuten.
- **Ein Container stürzt ständig ab**: drei Abstürze in 10 Minuten.
- **Ein Dienst läuft nicht vollständig** seit mehr als fünf Minuten. Ein gewöhnliches Update dauert kürzer.
- **Ein Image lässt sich nicht herunterladen** seit mehr als zwei Minuten.
- **Ein Update hängt**: Die neue Version startet seit mehr als fünf Minuten nicht, die alte läuft.
- **Ein Volume läuft voll**: Mehr als 90 % sind seit über fünf Minuten belegt. Ein Volume auf der Festplatte eines Nodes zählt nicht, dafür gibt es die Regel für Festplatten.
- **Ein Job ist fehlgeschlagen**: Der letzte Lauf endete mit einem Fehler.
- **Ein Server eines Clusters antwortet nicht** seit mehr als zwei Minuten. Meldet sich auch sein Agent nicht, erhalten Sie einen einzigen Alarm, den zum Host.

Ein Problem führt zu einem Alarm: Startet ein Pod häufig neu oder schlagen seine Probes fehl, gibt es keinen zusätzlichen Alarm, dass der Dienst nicht vollständig läuft.

Ein Server, den Sie aus dem Cluster genommen und ausgeschaltet haben, ist kein Vorfall: Er verschwindet ohne Alarm aus der Liste der Hosts. Schalten Sie ihn wieder ein, kommt er mit seinem ganzen Verlauf von selbst zurück.

In eigenen Regeln und Diagrammen können Sie die Metriken `cluster_service_replicas_desired`, `cluster_service_replicas_running`, `cluster_service_failures`, `cluster_service_waiting` und `cluster_node_ready` mit den Labels `cluster`, `namespace` und `service` verwenden.

## Kazami AI

Fragen Sie in normaler Sprache: „Warum startet api in production nicht?“. Der Assistent sieht den Zustand des Clusters, Ursachen, Volumes, Jobs und Ereignisse, aber nur so viel, wie Sie selbst sehen dürfen.

## Name und Entfernen

Der erste Cluster heißt `swarm` oder `kubernetes`. Umbenennen können Sie ihn im Menü auf seiner Seite: Metriken und Alarme laufen unter dem neuen Namen weiter.

Einen Cluster, der seit einiger Zeit keine Daten mehr sendet, können Sie entfernen. Hosts, Dienste und Metriken bleiben.
