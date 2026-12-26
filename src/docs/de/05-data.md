---
title: Metriken, Logs, Traces und Dashboards
description: Wo Sie Ihre Daten finden, wie Sie Logs filtern, eine langsame Anfrage untersuchen und ein Dashboard bauen.
---

## Metriken

Im Tab **Metriken** unter **Dashboards** können Sie jede Metrik abfragen, die der Hub empfängt. Abfragen schreiben Sie in PromQL, der Abfragesprache von Prometheus. Beim Tippen schlägt der Editor Namen von Metriken und Labels vor.

Sie kennen PromQL nicht? Beginnen Sie mit dem Katalog der Metriken links: Wählen Sie eine Metrik, und Kazami baut die Abfrage für Sie. Ändern können Sie sie auch ohne PromQL: Die Schaltfläche **Builder** in der Abfragezeile öffnet die Felder „Metrik“, „Bedingungen“, „Funktion“ und „Aggregieren“. Felder und Text hängen zusammen: Ändern Sie das eine, ändert sich das andere mit. Eine Abfrage, die für den Builder zu komplex ist, bleibt Text.

## Logs

**Logs** sammelt Logzeilen von Hosts, Containern und OTLP-Quellen.

![Suche in den Logs](logs.jpg)

- **Level** – Fehler, Warnungen, Info, Debug. Meist beginnt man bei den Fehlern.
- **Facetten** links – Hosts, Container und Quellen. Die Zahl daneben zeigt, wie viele Zeilen passen.
- Das **Histogramm** oben zeigt, wann es besonders viele Logs gab. Markieren Sie einen Abschnitt, um die Suche auf diese Zeit einzugrenzen.
- Klicken Sie auf eine Zeile, um rechts ihre Felder und die Zeilen davor und danach zu öffnen.

### So suchen Sie

Die Suche findet ganze Wörter. Eine Zeile muss alle Wörter der Abfrage enthalten.

| Abfrage | Was sie findet |
| --- | --- |
| `timeout db` | Zeilen mit beiden Wörtern |
| `"connection reset"` | Genau diese Phrase |
| `time*` | Wörter, die mit time beginnen |
| `*eout` | Einen Wortteil an beliebiger Stelle. Das ist langsamer, wählen Sie einen kürzeren Zeitraum |
| `-healthcheck` | Zeilen ohne dieses Wort |
| `host:db-01,db-02 level:error` | Filter: `host`, `level`, `project`, `type`, `name`. Ein Minus davor schließt aus |
| `trace_id:4bf92f…` | Alle Zeilen einer Anfrage |
| `status:>=500 took:>1.5s` | Zeilen, in denen ein Feld größer oder kleiner ist: `>`, `>=`, `<`, `<=`. Verstanden werden `ms`, `s`, `KB`, `MB` |
| `path:=/cart` | Das Feld hat genau diesen Wert. `path:*` heißt, dass es das Feld gibt |
| `/time.?out/` | Ein regulärer Ausdruck, ebenfalls langsam |

Bei Wörtern in üblicher Schreibweise ist Groß- und Kleinschreibung egal: `timeout`, `Timeout` und `TIMEOUT` sind gleich. Ein Wort wie `PaymentError` geben Sie genau so ein, wie es im Log steht.

### So zählen Sie Zeilen

Der Schalter **Zählung** neben der Suche zeigt Zahlen statt Zeilen: wie viele es sind, wo es die meisten gibt und wie sie sich verändert haben. Unter **Anzeigen** wählen Sie, was gezählt wird, unter **Aufteilen nach** das Feld und unter **Intervall** den Zeitschritt. Sie können das auch im Suchfeld nach einem `|` eingeben und Enter drücken:

```text
level:error | count by name
status:>=500 | top 10 path
name:api | p95(duration_ms) by path every 5m
```

| Schritt | Was er tut |
| --- | --- |
| `count` | Die Anzahl der Zeilen. `count(field)` nimmt nur Zeilen, die das Feld haben |
| `uniq(field)` | Die Anzahl verschiedener Werte |
| `sum`, `avg`, `min`, `max` | Summe, Mittelwert, Minimum und Maximum der Zahlen in einem Feld |
| `p50` … `p99` | Perzentile: `p95(duration)` ist der Wert, den 95 % der Zeilen nicht überschreiten |
| `by field, field` | Teilt nach Feldern auf, nach bis zu vier gleichzeitig |
| `every 5m` | Zeigt den Verlauf: `30s`, `5m`, `1h`, `1d` oder `auto` |
| `top 10 field` | Die zehn häufigsten Werte |
| `sort by count asc`, `limit 20` | Reihenfolge und Anzahl der Zeilen im Ergebnis |

Das Ergebnis ist eine Zahl, Säulen, eine Tabelle oder Linien im Zeitverlauf. Klicken Sie auf eine Zeile oder Säule, um die Logs selbst mit dieser Bedingung zu öffnen.

Eine Zählung über alle Logs eines langen Zeitraums dauert bis zu einer halben Minute. Ein Filter nach Container, Host oder Level macht sie um ein Vielfaches schneller.

### Was Sie mit einer Zählung tun können

Die Schaltfläche **Speichern** neben der Suche macht aus einer Abfrage etwas, das ohne Sie arbeitet:

- **Abfrage** öffnen Sie samt ihren Filtern aus der Liste **Gespeichert**. Sehen können sie nur Sie, die Mitglieder eines Projekts oder die ganze Organisation.
- **Dashboard-Widget** ist dieselbe Zählung neben Ihren Diagrammen. Sie gilt für den Zeitraum des Dashboards.
- **Alarm** meldet, wenn die Zahl eine Schwelle überschreitet: „p95 liegt über 2 Sekunden“, „mehr als 100 Fehler in 5 Minuten“.
- **Metrik** lässt den Hub neue Zeilen beim Eintreffen zählen und die Zahlen als gewöhnliche Metrik des Projekts speichern.

Eine Metrik lebt länger als die Logs selbst, und ihr Diagramm öffnet sich auch für einen ganzen Monat sofort. Aus der Anzahl der Zeilen und der Summe wird ein Counter: `increase(log_errors_total[5m])` zeigt seinen Zuwachs. Die übrigen Funktionen liefern einen Wert pro Minute. Eine Metrik beginnt mit dem Moment, in dem Sie sie erstellen, alte Zeilen fließen nicht ein. Ein Projekt kann bis zu 20 solcher Metriken mit je bis zu 1000 Zeitreihen haben: Teilen Sie nicht nach Feldern wie `request_id` auf. Um Metriken zu erstellen, brauchen Sie das Recht, Metriken und Logs zu bearbeiten.

Das Download-Symbol über dem Ergebnis speichert es als CSV oder JSON.

### Felder in den Zeilen

Felder aus JSON und aus Paaren der Form `key=value` liest Kazami selbst. Sie können sofort danach suchen und zählen, auch in alten Zeilen. In den Details einer Zeile stehen alle Felder: Der Trichter lässt nur Zeilen mit demselben Wert übrig, das Summenzeichen zählt die Zeilen nach diesem Feld.

Ist eine Zeile reiner Text, erklären Sie einmal, was wo steht:

1. Öffnen Sie die Zeile und klicken Sie auf **Felder aus der Zeile**.
2. Klicken Sie auf ein Wort oder markieren Sie einen Teil der Zeile mit der Maus und geben Sie ihm einen Namen: `ip`, `path`, `status`.
3. Prüfen Sie die Tabelle darunter: Sie zeigt, was in den benachbarten Zeilen gefunden wird. Speichern Sie.

So entsteht ein Muster wie `<ip> - "<method> <path>" <status>`. Es gilt im Projekt für alle Zeilen dieses Containers, dieser Datei oder dieses Dienstes. Für übliche Zeilen von nginx, Postgres und MySQL gibt es ein fertiges Muster: Kazami bietet es im selben Fenster an. Um Muster zu erstellen, brauchen Sie das Recht, Metriken und Logs zu bearbeiten.

### Welche Logs gesammelt werden

Ein Agent sendet die Logs der Container und das Systemjournal des Servers ab dem Moment, in dem er sich verbunden hat. Beides lässt sich auf der Seite des Hosts ausschalten: **Logs → Einrichten**. Dort wählen Sie auch [Logdateien](hosts#logs-aus-dateien) aus. Einen einzelnen Container schließt das Label `kazami.logs=false` aus.

Programme ohne Agent senden Logs über OTLP mit einem Schlüssel aus **Quellen**.

Hat der Hub weniger als 1 GB freien Speicherplatz, nimmt er keine Logs und Traces mehr an, schreibt Metriken aber weiter. Die Agenten behalten ihre Zeilen und senden sie, sobald wieder Platz ist.

> **Tipp.** Fehler in den Logs der letzten Stunde stehen direkt in der Übersicht. Ein Klick auf die Zahl öffnet diesen Bereich mit dem passenden Filter.

## Traces

Ein **Trace** ist der Weg einer Anfrage durch Ihre Programme. Er besteht aus Schritten, den **Spans**: die Anfrage annehmen, die Datenbank abfragen, einen anderen Dienst aufrufen. Am Trace sehen Sie, welcher Schritt langsam war oder fehlgeschlagen ist.

Traces kommen von Programmen mit OpenTelemetry. Wie Sie sie anbinden, steht in [Datenquellen](sources#traces). Sind Traces auf dem Hub ausgeschaltet, fehlt der Bereich im Menü.

### Eine Anfrage finden

Die Heatmap oben zeigt die Anfragen im Zeitverlauf: Je höher eine Zelle liegt, desto länger haben sie gedauert, je dunkler sie ist, desto mehr sind es, und rote enthalten Fehler. Ziehen Sie über die Heatmap, um die Liste auf diese Zeit und Dauer einzugrenzen.

- **Anfragen** zeigt nur den Beginn der Arbeit in jedem Programm. **Alle Spans** nimmt die inneren Schritte hinzu: Datenbankabfragen, Aufrufe anderer Dienste.
- **Langsamste** stellt die längsten nach oben.
- **Operationen** ist eine Zusammenfassung: wie oft jede ausgeführt wurde, der Anteil der Fehler und die Antwortzeit.

| Suche | Was sie findet |
| --- | --- |
| `orders` | Operationen mit diesem Wort im Namen |
| `http.route:/cart` | Den Wert eines Attributs. `*` am Ende steht für eine beliebige Fortsetzung, `db.query.text:*` heißt, dass es das Attribut gibt |
| `duration:>500ms` | Spans, die länger als eine halbe Sekunde dauern |
| `http.response.status_code:>=500` | Antworten mit Code 500 und höher |
| `status:error -service:auth` | Mit Fehler, aber nicht im Dienst auth |

### Einen Trace lesen

Jede Zeile ist ein Schritt, ihr Balken zeigt, wann er begonnen und wie lange er gedauert hat. Innere Schritte sind nach rechts eingerückt, die Farbe steht für den Dienst. Der Balken **Eigenzeit** zeigt, wohin die Zeit gegangen ist: Das Warten auf andere Dienste ist darin nicht enthalten.

Klicken Sie auf einen Schritt, um seinen Fehler, den Text der Datenbankabfrage und alle Attribute zu sehen. Die Schaltfläche **Zum Fehler** führt zum ersten fehlgeschlagenen Schritt. Ziehen Sie über die Skala oben, um einen Teil der Anfrage zu vergrößern.

Lief eine Anfrage durch ein Projekt, auf das Sie keinen Zugriff haben, werden dessen Schritte nicht angezeigt, und an der Stelle steht ein Hinweis.

### Vom Trace zu den Logs und zurück

Unter den Schritten stehen die Logzeilen dieser Anfrage, wenn das Programm `trace_id` hineinschreibt. OpenTelemetry tut das von selbst, sofern auch die Logs darüber laufen. Im Bereich **Logs** hat eine solche Zeile die Schaltfläche **Trace**.

Auf der Seite eines Dienstes ziehen Sie über einen Teil eines Diagramms und klicken auf **Traces**, um die Anfragen dieser Zeit zu öffnen.

## Dashboards

Ein Dashboard ist Ihre eigene Seite mit Diagrammen für eine bestimmte Aufgabe: „Postgres auf db-01“, „Verkäufe in prod“.

1. **Dashboards → Neues Dashboard**, dann Name und Tags eingeben.
2. **Widget hinzufügen**: Diagramm, Zahl, Tacho, Tabelle, Topliste, Logs oder Text.
3. Wählen Sie für das Widget eine fertige Metrik, schreiben Sie PromQL oder zählen Sie Logzeilen. Beschriftungen und Einheiten werden automatisch gesetzt.

Der Stern nimmt ein Dashboard in die **Favoriten** auf, es erscheint dann links im Menü.

### Fertige Dashboards

Jede Organisation hat bereits drei Dashboards mit den Daten der Agenten: **Alle Hosts**, **Host** und **Container**. Sie können sie ändern oder löschen, gelöschte kommen nicht zurück. Im Einrichtungsassistenten und beim Anlegen einer neuen Organisation können Sie auf sie verzichten.

### Abschnitte

Das Widget **Überschrift** ist der Name eines Abschnitts über die ganze Breite, darunter folgen weitere Widgets. Das hilft, wenn es viele Widgets sind.

### Host über dem Dashboard auswählen

Fügen Sie unter **Eigenschaften und Variablen** eine Variable hinzu, zum Beispiel **Host**. Über dem Dashboard erscheint eine Auswahlliste, und die Abfragen der Widgets verwenden sie als `host=~"$host"`, Zählungen in Logs als `host:$host`. Der gewählte Wert steht in der Adresse der Seite, Sie können den Link also an Kollegen schicken.

Auswählen lässt sich auch nach jedem anderen Label. Nehmen Sie **Werte eines Labels** und geben Sie das Label an, etwa `instance`, sowie die Metrik, aus der die Werte stammen: `node_uname_info`. In den Bedingungen der Metrik dürfen die Variablen darüber stehen: `node_uname_info{job="$job"}` bietet nur die Maschinen des gewählten `job` an.

Zwei weitere Variablen gibt es immer: `$window` ist ein passendes Zeitfenster für `rate`, `$range` der ganze Zeitraum auf dem Bildschirm.

### Wer ein Dashboard sieht

Ein Dashboard ohne Projekt sehen alle, die in der Organisation Dashboards sehen dürfen. Mit **Projekt** sehen es nur Personen mit Zugriff auf dieses Projekt. Die Daten in den Widgets sind immer durch die Rechte der Person begrenzt, die sie ansieht: Zwei Personen können auf demselben Dashboard also verschiedene Hosts sehen.

### Dashboard auf einen anderen Hub übertragen

**Datei herunterladen** im Menü eines Dashboards speichert es als JSON, **Alle herunterladen** in der Liste speichert alle Dashboards, die Sie sehen. Die Datei enthält weder Autoren noch Daten, nur den Aufbau des Dashboards.

**Importieren** in der Liste der Dashboards nimmt eine solche Datei an. Sie können sie auch auf die Seite ziehen oder ihren Text einfügen. Bevor etwas gespeichert wird, sehen Sie, wie das Dashboard mit Ihren Daten aussieht und was hier nicht gefunden wurde:

- **Ein Projekt, Host, Container, Dienst oder eine Logquelle.** Wählen Sie ein eigenes Objekt, zeigen Sie alle an oder behalten Sie den Namen aus der Datei: Das Widget funktioniert, sobald ein solcher Host erscheint.
- **Eine Metrik ohne Daten.** Das Widget bleibt erhalten und zeigt sie, sobald Daten eintreffen.
- **Ein Widget-Typ oder ein Feld, das diese Version nicht kennt.** Die Datei wird abgelehnt, und Sie sehen den Grund. Meist hilft es, den Hub zu aktualisieren.

Gibt es schon ein Dashboard mit diesem Namen, können Sie es ersetzen. Projekt und Favoriten bleiben dabei gleich, und das Audit-Log zeigt, was sich geändert hat.

### Dashboard aus Grafana übernehmen

**Importieren** erkennt eine Grafana-Datei von selbst, im alten wie im neuen Format. Exportieren Sie das Dashboard aus Grafana als JSON oder nehmen Sie eine Datei von grafana.com. Der Hub selbst stellt nie eine Verbindung zu grafana.com her.

Bevor etwas gespeichert wird, sehen Sie zu jedem Panel, was mit ihm passiert: Es wird vollständig oder teilweise importiert oder ausgelassen, und warum.

| In Grafana | In Kazami |
| --- | --- |
| Time series, Graph | Diagramm |
| Stat, Gauge, Bar gauge, Pie chart, Table | Zahl, Tacho, Balken, Ring, Tabelle |
| State timeline, Status history | Statusraster |
| Text | Text ohne HTML |
| Rows und Tabs | Überschriften |
| Variablen aus `label_values` und `query_result` | Variablen **Werte eines Labels** |
| `$__rate_interval`, `$__interval`, `$__range` | `$window` und `$range` |

- **Nicht importiert werden:** Panels mit Loki, SQL und anderen Quellen, Heatmaps, Plugins, Transformationen, wiederholte Panels, Annotationen und Alarme.
- **In einer Auswahlliste über dem Dashboard** wählen Sie einen Wert oder alle, nicht mehrere.
- **Mehr als 60 Widgets** passen nicht auf ein Dashboard, ein großes wird deshalb entlang seiner eigenen Abschnitte in mehrere geteilt.
- **Metriken.** Ein Dashboard zeigt, was Kazami hat. Ein Dashboard für `node_exporter` zum Beispiel braucht die Metriken `node_*`, der Kazami-Agent schreibt aber `host_*`. Welche Metriken fehlen und woher sie kommen, sehen Sie vor dem Speichern. Anbinden können Sie sie unter **Einstellungen → Datenquellen**.

### Dashboards in Git verwalten

Dasselbe geht über die API. Erstellen Sie unter **Einstellungen → API-Token** ein Token mit dem Recht, Dashboards zu bearbeiten.

```bash
API=https://kazami.example.com/api/v1/orgs/acme/dashboards
AUTH='Authorization: Bearer kz_api_…'

# Herunterladen
curl -s -H "$AUTH" $API/export > dashboards.json

# Ansehen, was passieren würde: gespeichert wird nichts
jq '{file: ., dryRun: true}' dashboards.json |
  curl -s -H "$AUTH" -H 'Content-Type: application/json' -d @- $API/import > plan.json

# Vorhandene ersetzen und die übrigen hinzufügen
jq --slurpfile plan plan.json '{file: ., to: [$plan[0].dashboards[].same | if . then {replace: .id, version} else {} end]}' dashboards.json |
  curl -s -H "$AUTH" -H 'Content-Type: application/json' -d @- $API/import
```

In der Antwort auf einen Probelauf steht unter `missing`, was hier nicht gefunden wurde, und unter `known`, woraus Sie wählen können. Ersetzungen schreiben Sie in `names`: `{"host": {"db-01": "pg-1"}}` oder `"all"`, um alles anzuzeigen.

### Wenn zwei Personen ein Dashboard bearbeiten

Änderungen werden sofort gespeichert. Hat jemand das Dashboard vor Ihnen geändert, wird Ihre letzte Änderung nicht übernommen: Kazami zeigt die aktuelle Version und weist Sie darauf hin. Nehmen Sie Ihre Änderung darin noch einmal vor.

## Suche in ganz Kazami

<kbd>Strg</kbd> <kbd>K</kbd> (<kbd>⌘</kbd> <kbd>K</kbd> auf dem Mac) findet Hosts, Dienste, Container, Alarme, Dashboards, Quellen, Projekte, Personen, Bereiche der Einstellungen und Hilfeartikel. Suchen können Sie nach einem Teil des Namens, einer IP-Adresse, dem Image eines Containers oder einem Tag. In den Ergebnissen steht nur, worauf Sie Zugriff haben.
