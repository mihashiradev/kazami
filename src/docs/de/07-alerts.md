---
title: Alarme und Benachrichtigungen
description: Wie Regeln funktionieren, was bei einem ausgelösten Alarm zu tun ist und wohin Benachrichtigungen gehen.
---

## Wie Alarme funktionieren

Eine **Alarmregel** ist eine Bedingung für eine Metrik oder für Logs, zum Beispiel „Festplatte seit mehr als 5 Minuten über 90 % voll“ oder „in den Logs steht `database connection failed`“. Der Hub wertet die Regeln laufend aus.

| Zustand | Was er bedeutet |
| --- | --- |
| **Wartend** | Die Bedingung ist erfüllt, aber noch nicht lange genug. Es wird keine Benachrichtigung gesendet. |
| **Ausgelöst** | Die Bedingung gilt weiterhin, eine Benachrichtigung wurde gesendet. |
| **Quittiert** | Jemand kümmert sich um den Alarm. Alle anderen sehen, wer. |
| **Stumm** | Benachrichtigungen zu diesem Alarm sind vorübergehend ausgeschaltet. |

Ist die Bedingung nicht mehr erfüllt, schließt sich der Alarm von selbst, und Sie erhalten die Benachrichtigung „Behoben“.

![Alarme](alerts.jpg)

## Was tun, wenn ein Alarm ausgelöst wird

1. Öffnen Sie den Alarm: Sie sehen das Diagramm der Metrik oder die Logzeile, den Host und den bisherigen Verlauf.
2. Klicken Sie auf **Quittieren**, damit Ihre Kollegen wissen, dass sich schon jemand darum kümmert.
3. Beheben Sie das Problem. Dauert es länger, wählen Sie **Stummschalten** für eine Stunde oder bis zum Morgen, damit Benachrichtigungen nicht stören.

> **Wichtig.** Stummgeschaltet werden nur die Benachrichtigungen. In der Oberfläche bleibt der Alarm ausgelöst, bis das Problem behoben ist.

## Fertige Regeln

Jede Organisation beginnt mit neun Regeln: Ein Host meldet sich nicht, eine Festplatte ist zu mehr als 90 % voll, eine Festplatte oder ein Array ist defekt, einem Container geht der RAM aus, ein Container startet ständig neu, ein Healthcheck schlägt fehl, ein Programm liefert keine Metriken, eine [Adresse](checks) antwortet nicht, ein Zertifikat läuft bald ab. Jede davon lässt sich ändern, ausschalten oder löschen. Solange es keine Kanäle gibt, sind Alarme nur in Kazami sichtbar.

Einer Organisation, die mit einer früheren Version angelegt wurde, kann die Regel für Festplatten fehlen. Fügen Sie sie selbst hinzu: Wählen Sie in einer neuen Regel die Vorlage **Festplattenzustand**.

Am Ende der Liste stehen die Prüfungen des Hubs selbst: Platz auf seiner Festplatte, Datenspeicher, Kanäle, die nichts zustellen, und Regeln mit Fehlern. Ausschalten lassen sie sich nicht, aber stummschalten.

## Regeln

**Alarme → Regeln → Neue Regel**. Wählen Sie eine Metrik und eine Schwelle oder schreiben Sie einen PromQL-Ausdruck. Legen Sie dann fest:

- **Wessen Daten geprüft werden** – die der ganzen Organisation oder eines Projekts. Die Regeln eines Projekts können auch dessen Administratoren ändern;
- **Schweregrad** – „Kritisch“, „Warnung“ oder „Info“;
- **Für mindestens** – wie lange die Bedingung gelten muss, bevor der Alarm ausgelöst wird;
- **Text der Benachrichtigung** – Sie können `{{host}}`, `{{value}}` und jedes andere Label verwenden.

Der Editor zeigt sofort, ob die Regel mit den Daten der letzten Stunden ausgelöst hätte.

## Alarme auf Logs

Wählen Sie in einer neuen Regel **Was geprüft wird → Wörter in Logs** und fügen Sie Wörter oder Phrasen hinzu. Der Alarm wird ausgelöst, wenn in den Logs eine Zeile mit mindestens einem davon eintrifft. Groß- und Kleinschreibung ist egal.

| Sie schreiben | Gefunden wird |
| --- | --- |
| `connection reset` | Zeilen mit dieser Phrase |
| `5**` | 500, 502, 503 und andere dreistellige Zahlen, die mit 5 beginnen, aber nicht 5432 und nicht 512ms |
| `user * not found` | Ein beliebiges Wort an der Stelle des einzelnen Sternchens |

- **Außer Zeilen mit** – Wörter, bei denen eine Zeile nicht zählt.
- **Wie viele Zeilen einen Alarm auslösen** und **Innerhalb von** – zum Beispiel 10 Zeilen in 5 Minuten, wenn ein einzelner Fehler noch kein Problem ist.
- **Level**, **Container und Dienste**, **Hosts** – wo gesucht wird. Leer heißt: überall.

Die Zeilen jedes Containers und Dienstes werden getrennt gezählt, und jeder hat seinen eigenen Alarm. Er schließt sich von selbst, wenn in der gewählten Zeit weniger Zeilen eintreffen, als die Schwelle vorgibt. Die Regel sieht nur neue Zeilen; was sie in den letzten Stunden gefunden hätte, steht daneben.

Die Benachrichtigung enthält die Zeile selbst und einen Link: Er öffnet die Logs an dieser Stelle, mit den Zeilen davor und danach.

> **Wichtig.** Die Logzeile geht unverändert an den Kanal. Können in Ihren Logs Passwörter oder personenbezogene Daten stehen, wählen Sie Wörter und Kanäle mit Bedacht.

### Alarm auf eine Zählung

Wenn es auf eine Zahl ankommt und nicht auf Wörter, wählen Sie **Was geprüft wird → Zählung** und schreiben Sie eine Abfrage mit einer Funktion, wie im Bereich **Logs**:

```text
level:error | count by name
name:api | p95(duration_ms) by path
```

Der Hub wiederholt die Zählung alle 30 Sekunden über die gewählte Zeit, zum Beispiel die letzten 5 Minuten, und vergleicht sie mit der Schwelle. Mit `by` hat jede Gruppe ihren eigenen Alarm. Werte mit Einheiten wie `1.5s` und `2KB` werden in Sekunden und Bytes verglichen: Für „länger als 200 ms“ ist die Schwelle 0,2. Zahlen ohne Einheit, etwa `duration_ms=200`, werden unverändert verglichen: Die Schwelle ist 200. Der Link in der Benachrichtigung öffnet diese Zählung für dieselbe Zeit.

## Benachrichtigungen

Im Tab **Benachrichtigungen** unter **Alarme** legen Sie fest, wohin Alarme gehen und wer sie erhält.

- **Kanäle** – Telegram, Slack, Discord, Microsoft Teams, Mattermost, Matrix, ntfy, Gotify, Pushover, E-Mail, Webhook, PagerDuty und incident.io. Jeder hat seine eigene Sprache für Nachrichten. Die Schaltfläche **Testen** sendet eine Testnachricht.
- **Routen** entscheiden, welcher Alarm in welchen Kanal geht: Kritisches aus Production zum Beispiel an die Bereitschaft in Telegram, alles andere in einen gemeinsamen Slack-Kanal. Ein Alarm wird von oben nach unten geprüft und nimmt die erste passende Route. Passt keine, geht er über die Route **Standard**.
- **Zustellungen** – was in den letzten 30 Tagen wohin und wann gesendet wurde.

> **Wichtig.** Ein neuer Kanal erhält nichts, bis Sie ihn in mindestens eine Route aufnehmen.

Ähnliche Alarme kommen in einer Nachricht. Solange ein Alarm ausgelöst ist und ihn niemand quittiert hat, sendet die Route Erinnerungen.

Antwortet ein Kanal nicht, versucht der Hub es 40 Minuten lang weiter. Ein gestörter Kanal ist unter **Benachrichtigungen** zu sehen und löst selbst einen Alarm aus.

### Telegram

1. Erstellen Sie mit @BotFather einen Bot und kopieren Sie sein Token.
2. Fügen Sie den Bot einer Gruppe hinzu oder machen Sie ihn zum Administrator eines Telegram-Kanals.
3. Geben Sie im Benachrichtigungskanal das Token und den Chat ein: `@channel_name` oder eine Nummer wie `-1001234567890`.

### Andere Messenger

| Kanal | Was Sie brauchen |
| --- | --- |
| Slack, Discord, Mattermost | Die Adresse eines eingehenden Webhooks aus den Einstellungen des Kanals |
| Microsoft Teams | Eine Adresse aus Workflows: Vorlage „Send webhook alerts to a channel“ |
| Matrix | Die Adresse des Servers, die ID eines Raums wie `!abc:example.com` und das Token eines Bots. Laden Sie den Bot zuerst in den Raum ein |
| ntfy | Die Adresse des Servers und ein Topic. Auf dem öffentlichen ntfy.sh kann jeder mitlesen, der den Namen des Topics kennt, wählen Sie also einen langen |
| Gotify | Die Adresse des Servers und das Token einer Anwendung |
| Pushover | Der Schlüssel eines Benutzers oder einer Gruppe und das Token einer Anwendung |

In ntfy, Gotify und Pushover haben kritische Alarme hohe Priorität.

### Webhook

Der Hub sendet für jeden Alarm ein `POST` mit JSON. Ist ein **Signing Secret** gesetzt, enthält der Header `X-Kazami-Signature` den Wert `t=<time>,v1=<signature>`: ein HMAC-SHA256 der Zeichenkette `<time>.<body>`. Bei Alarmen auf Logs stehen in `alert.line` die Zeile selbst, ihre Zeit und ihre Quelle.

### Wenn der Hub selbst ausfällt

Alle Alarme sendet der Hub, seinen eigenen Ausfall kann er also nicht melden. Das übernimmt ein Agent auf einem anderen Server, ein oder zwei genügen.

Das richten Sie im Assistenten **Hosts → Host hinzufügen** ein: Schalten Sie **Wenn der Hub ausfällt** ein und haken Sie vorhandene Kanäle an oder geben Sie eine andere Adresse ein. Die Schlüssel der Kanäle stehen dann im Befehl. Deshalb kann sie nur übergeben, wer Kanäle ändern darf, und im Änderungsprotokoll bleibt ein Eintrag. E-Mail funktioniert hier nicht: Ein Agent hat keinen Mailserver. Wenn Sie einen Kanal später ändern, erstellen Sie den Befehl neu.

Läuft der Agent schon, ergänzen Sie seinen Startbefehl um diese Variablen.

```bash
-e KAZAMI_WATCH_TELEGRAM_TOKEN=123456:AA... \
-e KAZAMI_WATCH_TELEGRAM_CHAT=-1001234567890 \
-e KAZAMI_WATCH_LANG=de \
```

| Variable | Bedeutung |
| --- | --- |
| `KAZAMI_WATCH_TELEGRAM_TOKEN`, `KAZAMI_WATCH_TELEGRAM_CHAT` | Das Token eines Bots und der Chat, wie in einem Telegram-Kanal |
| `KAZAMI_WATCH_WEBHOOK` | Eine Adresse für ein `POST` mit JSON, in derselben Form, wie der Hub es sendet. Statt Telegram oder zusätzlich |
| `KAZAMI_WATCH_CHANNELS` | Kanäle des Hubs in einem Wort, der Assistent erstellt es |
| `KAZAMI_WATCH_AFTER` | Wie lange der Hub schweigen muss, standardmäßig `3m` |
| `KAZAMI_WATCH_LANG` | Sprache der Nachrichten, zum Beispiel `de`; standardmäßig `en` |

Prüfen Sie, ob Nachrichten ankommen:

```bash
docker exec kazami-agent kazami-agent watch-test
```

Der Agent fragt den Hub alle 20 Sekunden und schreibt einmal, wenn er verstummt, und einmal, wenn er zurück ist. Zwei Agenten schreiben zwei Nachrichten. Verliert aber einer die eigene Verbindung, sieht der andere den Hub weiterhin. Was Sie auf dem Server von Hand einstellen, bleibt dort, der Hub kennt es nicht.

> **Wichtig.** Ein Agent auf demselben Server wie der Hub fällt zusammen mit ihm aus. In Kubernetes funktioniert das nicht, nehmen Sie einen Agenten auf einem Server außerhalb des Clusters.

## Nachrichten an Sie persönlich

**Profil → Meine Benachrichtigungen** – E-Mails, Nachrichten in Telegram und Benachrichtigungen auf dem Bildschirm, die nur Sie erhalten. Standardmäßig sind sie ausgeschaltet.

- Für Telegram klicken Sie auf **Verknüpfen**, öffnen den Bot und drücken Start. Die Organisation braucht dafür einen eingeschalteten Telegram-Kanal.
- **In diesem Browser** – Benachrichtigungen auf dem Bildschirm, auch wenn Kazami geschlossen ist. Sie werden auf jedem Gerät einzeln eingeschaltet.
- **Nur meine Projekte** lässt Alarme aus Projekten weg, zu deren Team Sie nicht gehören.
- **Ruhezeiten** – bis zu ihrem Ende kommen nur kritische Alarme, die übrigen warten.

### Auf dem Telefon

Öffnen Sie Kazami auf dem Telefon und schalten Sie **Profil → Meine Benachrichtigungen → In diesem Browser** ein. Die Schaltfläche **Testen** sendet eine Testnachricht. Auf iPhone und iPad wählen Sie zuerst **Teilen → Zum Home-Bildschirm** und öffnen Kazami von dort: Sonst erlaubt iOS keine Benachrichtigungen. Nötig ist iOS 16.4 oder neuer.

Ein Tippen auf die Benachrichtigung öffnet den Alarm. Wenn Sie sich auf einem Gerät von Kazami abmelden, werden dort auch die Benachrichtigungen ausgeschaltet.

> **Wichtig.** Der Hub braucht HTTPS mit einem gewöhnlichen Zertifikat: Mit `--tls-self-signed` schalten Browser keine Benachrichtigungen ein. Zugestellt werden sie über Dienste von Google, Apple und Mozilla, der Hub braucht also Zugang zum Internet. Der Text ist verschlüsselt, lesen kann ihn nur Ihr Gerät.
