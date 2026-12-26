---
title: Datenquellen
description: Wie Sie OpenTelemetry, Prometheus und Syslog ohne Agent anbinden.
---

Der Agent ist nicht der einzige Weg, Daten an Kazami zu senden. Alles, was selbst Telemetrie sendet, ist eine **Quelle**. Sie finden Quellen unter **Einstellungen → Datenquellen**.

![Datenquellen in den Einstellungen](sources.jpg)

## Methoden der Anbindung

| Methode | Wann sie passt |
| --- | --- |
| **OTLP** | Ein OpenTelemetry Collector oder das SDK in Ihrem Dienst sendet Metriken, Logs und Traces an den Hub. |
| **Prometheus Scrape** | Der Hub oder der Agent auf einem Host ruft `/metrics` eines Programms oder Exporters ab. |
| **remote_write** | Prometheus, VictoriaMetrics oder Grafana Alloy leiten Metriken an Kazami weiter. |
| **Syslog** | Netzwerkgeräte und ältere Systeme senden Logs über UDP oder TCP. |

Klicken Sie auf **Anbinden**: Der Assistent zeigt die Adresse des Hubs und einen fertigen Ausschnitt für die Konfiguration.

## /metrics mit dem Agenten abrufen

Läuft ein Programm auf einem Server mit dem Agenten, wählen Sie im Assistenten **Abruf durch → Agent auf einem Host**. Der Agent sieht die Container und Adressen seines Servers, es muss also kein Port geöffnet werden. Solange der Hub nicht erreichbar ist, warten die Metriken auf der Festplatte des Agenten und kommen später an.

- **Container** – wählen Sie ihn aus der Liste. Bei bekannten Exportern ist der Port schon eingetragen.
- **Adresse** – für ein Programm ohne Container, zum Beispiel `http://127.0.0.1:9100/metrics`.

Nach dem Anbinden wartet der Assistent auf den ersten Abruf, meist weniger als eine Minute. Schlägt er fehl, sehen Sie den Grund und können ihn gleich dort beheben. Später ändern Sie Adresse und Intervall auf der Seite der Quelle im Tab **Verbindung**.

Erkennt Kazami in einem Container einen Exporter, schlägt es unter **Datenquellen** vor, ihn anzubinden. Ohne Ihre Zustimmung wird nichts abgerufen.

### Container-Labels

Sie können den Abruf direkt in Compose festlegen. Die Quelle erscheint dann von selbst im Projekt des Hosts:

```yaml
services:
  worker:
    image: shop/worker
    labels:
      kazami.scrape.port: "9100"
      kazami.scrape.path: /metrics # kann entfallen
```

Verwenden Sie in Docker Swarm `labels` des Dienstes selbst, nicht `deploy.labels`. Entfernen Sie das Label, endet auch der Abruf.

### Labels der Metriken

Kazami setzt `host`, `job` und `instance`, bei Containern zusätzlich `container` und `service`. Das Label `service` ist der Name des Dienstes. Auch die Last der Container, Logs und OTLP-Daten tragen es, es eignet sich also gut für Diagramme und Regeln. Sendet das Programm selbst ein Label mit einem dieser Namen, wird daraus `exported_host`, `exported_service` und so weiter.

Die Metrik `up` ist 1, wenn der Abruf geklappt hat, und 0, wenn nicht. Darauf achtet die fertige Regel **Programm liefert keine Metriken**. In früher angelegten Organisationen fügen Sie sie beim Erstellen einer Regel aus der Vorlage hinzu.

### Was der Agent nicht darf

- Der Agent ruft nur seinen eigenen Server und dessen Container ab. Andere Adressen erlaubt die Variable `KAZAMI_SCRAPE_ALLOW` auf dem Server selbst, aus Kazami lässt sie sich nicht ändern.
- Die Metadaten-Adressen von Clouds (`169.254.169.254`) sind immer gesperrt, und Weiterleitungen folgt der Agent nicht.
- Eine Antwort darf höchstens 5 MB und 20.000 Zeitreihen umfassen, ein Host höchstens 200 Quellen haben.
- Beim Hub kommen nur Metriken an. Sieht die Antwort nicht nach Metriken aus, wird ihr Text nirgendwohin gesendet.

## Traces

Traces gehen über OTLP an dieselbe Stelle wie Metriken und Logs, eine eigene Adresse gibt es nicht. Ein Programm, das schon mit einem SDK angebunden ist, sendet sie höchstwahrscheinlich bereits: Prüfen Sie, dass in seiner Umgebung nicht `OTEL_TRACES_EXPORTER=none` steht. Im Collector ergänzen Sie unter `pipelines` die Zeile `traces`; im Assistenten ist sie schon enthalten.

Aus den Traces berechnet der Hub für jeden Dienst Anfragen, Fehler und Antwortzeit. Die Diagramme auf seiner Seite erscheinen deshalb auch dann, wenn das Programm keine HTTP-Metriken sendet.

### Bei sehr vielen Anfragen

Der Hub speichert alles, was er erhält. Damit gleichartige erfolgreiche Anfragen nicht die Festplatte füllen, behalten Sie schon im Collector nur die nützlichen. Dieses Beispiel behält alle Fehler, alle Anfragen über einer Sekunde und jede zehnte der übrigen:

```yaml
processors:
  tail_sampling:
    decision_wait: 10s
    policies:
      - name: errors # alles mit Fehler
        type: status_code
        status_code: { status_codes: [ERROR] }
      - name: slow # länger als eine Sekunde
        type: latency
        latency: { threshold_ms: 1000 }
      - name: rest # jede zehnte der übrigen
        type: probabilistic
        probabilistic: { sampling_percentage: 10 }

service:
  pipelines:
    traces: { receivers: [otlp], processors: [tail_sampling], exporters: [otlphttp/kazami] }
```

Dafür ist `otelcol-contrib` nötig. Die Diagramme der Anfragen beruhen dann auf dem, was angekommen ist. Um alles zu zählen, ergänzen Sie den Collector um `spanmetrics`: Der Hub nimmt dann dessen Zahlen statt seiner eigenen.

Das Limit liegt bei 20.000 Spans pro Sekunde und Projekt. Was darüber hinausgeht, verwirft der Hub und teilt es dem Programm mit.

## Was als Quelle zählt

- **OTLP** – jeder Dienst (`service.name`). Senden zehn Dienste ihre Daten über einen Collector, sehen Sie zehn Quellen und können sie verschiedenen Projekten zuordnen.
- **remote_write** – ein Prometheus oder Alloy. Teilen sich mehrere einen Schlüssel, ergänzen Sie `external_labels` um das Label `cluster`, damit sie sich unterscheiden lassen.
- **Prometheus Scrape** – eine Adresse mit `/metrics` oder ein Container. Mehrere Container eines Dienstes auf einem Host sind eine Quelle.
- **Syslog** – die Adresse oder das Netzwerk des Absenders.

## Unbekannte Quellen

Kommen Daten von einer Quelle, die keinem Projekt zugeordnet ist, landet sie unter **Nicht zugeordnet**. Die Daten werden gespeichert, aber die Alarme von Projekten sehen sie nicht.

Ordnen Sie die Quelle in der Liste oder auf ihrer Seite einem Projekt zu. Links im Menü steht neben **Einstellungen**, wie viele Quellen nicht zugeordnet sind.

> **Wichtig.** In das Projekt gehen nur neue Daten. Was vorher ankam, bleibt auf der Ebene der Organisation.

## Pausieren, verwerfen und filtern

- **Pausieren** – der Hub speichert die Daten der Quelle vorübergehend nicht.
- **Verwerfen** – die Quelle verschwindet aus der Liste, und ihre Daten werden verworfen. Zurückholen können Sie sie unten in der Liste der Quellen.
- **Filter** auf der Seite einer Quelle entfernen vor dem Speichern, was Sie nicht brauchen: Metriken nach Namen (`go_*`) oder ein Label aus allen Metriken. Das hilft bei einem Label, durch das eine Metrik Tausende von Zeitreihen bekommt.

## Syslog

Syslog kann keinen Schlüssel übertragen, deshalb erkennt der Hub einen Absender an seiner IP-Adresse. Geben Sie im Assistenten Adressen oder Netzwerke ein, zum Beispiel `10.0.4.12` oder `10.0.5.0/24`.

Zeilen von anderen Adressen werden zu unbekannten Quellen der ersten Organisation des Hubs. Ausschalten können Sie das unten auf der Seite **Quellen**.

Der Hub lauscht auf Port 514 über UDP und TCP. Läuft er in Docker, veröffentlichen Sie den Port: `-p 514:514/udp -p 514:514/tcp`.

## Ingest-Schlüssel

Jeder Agent und jede Quelle sendet Daten mit einem Schlüssel. Erstellen können Sie Schlüssel unter **Quellen** im Tab **Ingest-Schlüssel** oder im Assistenten zum Hinzufügen eines Hosts.

- Ein Schlüssel kann zu einem Projekt gehören, dann geht alles, was mit ihm gesendet wird, direkt in dieses Projekt.
- **Widerrufen** Sie einen Schlüssel, senden die Quellen mit diesem Schlüssel keine Daten mehr. Widerrufen Sie ihn, wenn er in fremde Hände gelangt sein könnte.

> **Tipp.** Vollständig wird ein Schlüssel nur einmal angezeigt, beim Erstellen. Speichern Sie ihn in den Secrets Ihrer CI oder in einem Passwortmanager.
