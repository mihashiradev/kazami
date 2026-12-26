---
title: Checks und Statusseite
description: Wie Sie überwachen, ob Websites und Ports antworten, und das Ihren Kunden zeigen.
---

## Was Checks tun

Ein Check fragt eine Adresse alle 30 Sekunden ab und bemerkt, wenn sie nicht mehr antwortet. Der Bereich **Checks** zeigt alle Adressen auf einmal: den Zustand, die letzten 30 Tage, die Antwortzeit und wie lange das Zertifikat noch gültig ist.

| Art | Was geprüft wird | Beispiel für eine Adresse |
| --- | --- | --- |
| **Website** | Die Seite antwortet mit einem gültigen Code und enthält den gewünschten Text | `https://shop.example.com` |
| **Port** | Eine Verbindung zum Port ist möglich | `mail.example.com:993` |
| **Ping** | Die Adresse antwortet auf Ping | `10.0.0.1` |
| **DNS** | Es gibt einen Eintrag mit dem gewünschten Wert | `shop.example.com` |

![Der Bereich „Checks“](checks.jpg)

## Check hinzufügen

1. Klicken Sie auf **Checks → Check hinzufügen**, wählen Sie die Art und geben Sie die Adresse ein.
2. Klicken Sie auf **Testen**: Der Hub fragt die Adresse sofort ab und zeigt das Ergebnis.
3. Klicken Sie auf **Hinzufügen**. Alles andere kann so bleiben.

Bei einer Website gelten die Codes von 200 bis 399 als gut. Andere Codes und einen Text, der auf der Seite stehen muss, legen Sie unter **Mehr** fest. Die Verbindung zu einem Port kann verschlüsselt sein, dann überwacht Kazami auch das Zertifikat.

Ein einzelner Fehlschlag bedeutet noch nichts: Die Adresse wird nach zwei Sekunden noch einmal abgefragt, und erst zwei Fehlschläge hintereinander gelten als Ausfall.

> **Tipp.** Checks legen Administratoren des Projekts und der Organisation an. Sehen können sie alle, die die Hosts des Projekts sehen.

## Wer prüft

- **Der Hub** sieht, was Besucher sehen, sofern er auf einem anderen Server läuft.
- **Ein Host**, also der Agent auf Ihrem Server, sieht die Adressen seines Netzwerks: ein Admin-Panel, eine Datenbank, einen Router. Nach außen müssen Sie sie dafür nicht öffnen.

Der Agent prüft Adressen im Internet, auf seinem eigenen Server und in den Netzwerken, mit denen der Server verbunden ist. Weitere private Netzwerke erlaubt der Besitzer des Servers mit der Variable `KAZAMI_CHECKS_ALLOW`, zum Beispiel `10.0.5.0/24,10.0.7.3`. Der Wert `off` verbietet Checks von diesem Server ganz. Auf dem Server mit dem Hub fügen Sie diese Zeile in `/opt/kazami/.env` ein und führen dort `docker compose up -d` aus.

Meldet sich der Agent nicht, zeigt der Check **keine Daten** und keinen Ausfall: Mit der Website kann alles in Ordnung sein. Für den Host, der sich nicht meldet, gibt es einen eigenen Alarm.

## Seite des Checks

- **Verfügbarkeit und Antwortzeit** im gewählten Zeitraum. Die gestrichelte Linie ist dieselbe Zeit gestern.
- **Zusammensetzung** bei einer Website: DNS, Verbindung, TLS, Warten und Herunterladen. So sehen Sie, was langsam ist, das Netzwerk oder das Programm selbst.
- **Verfügbarkeit nach Tagen** für 90 Tage. Der Anteil bezieht sich auf die Checks, die tatsächlich stattgefunden haben. Tage mit Pause und Tage ohne Daten zählen nicht.
- **Ausfälle**: Grund, Beginn und Dauer jedes Ausfalls.

Klicken Sie während Wartungsarbeiten auf **Pausieren**: Der Check verfälscht dann weder die Statistik noch löst er Alarme aus.

## Alarme

Jede Organisation hat bereits zwei Regeln: **Adresse antwortet nicht** und **Zertifikat läuft bald ab**. Die erste meldet einen Ausfall innerhalb einer Minute. Die zweite warnt zwei Wochen im Voraus, bei Zertifikaten mit kurzer Laufzeit dann, wenn noch ein Viertel davon übrig ist. Ändern können Sie beide wie [andere Regeln](alerts).

Die Werte der Checks sind gewöhnliche Metriken, Sie können sie also auf ein Dashboard legen:

| Metrik | Was sie bedeutet |
| --- | --- |
| `probe_success` | 1 – die Adresse antwortet, 0 – sie antwortet nicht |
| `probe_duration_seconds` | Wie lange die Antwort gedauert hat |
| `probe_http_duration_seconds` | Dasselbe nach Abschnitten, Label `phase` |
| `probe_http_status_code` | Der Antwortcode |
| `probe_ssl_earliest_cert_expiry` | Wann das Zertifikat abläuft |

Jede hat die Labels `check` (Name), `target` (Adresse), `kind`, `from` (wer prüft) und `project`.

## Statusseite

Das ist eine öffentliche Seite für Kunden und Kollegen: Sie müssen sich dafür nicht bei Kazami anmelden. Erstellen Sie sie unter **Checks → Statusseiten**, wählen Sie Checks aus und geben Sie ihnen verständliche Namen.

Die Seite zeigt, was gerade funktioniert, die Verfügbarkeit nach Tagen und die Ausfälle der letzten 30 Tage. Adressen, Gründe von Ausfällen, Projekte und Hosts zeigt sie **nicht**. Sie aktualisiert sich einmal pro Minute von selbst.

Die Adresse der Seite ist `/status/` und der Name, den Sie festgelegt haben. Eine verborgene Seite öffnet sich auch über ihren Link nicht. Anlegen können diese Seiten Administratoren der Organisation.

> **Wichtig.** Die Seite liefert der Hub selbst aus. Fällt der Hub aus, öffnet sich auch die Seite nicht. Betreiben Sie den Hub deshalb getrennt von dem, was er überwacht.

## Checks ganz ausschalten

Wenn Sie keine Checks brauchen, schaltet der Besitzer des Hubs sie unter **Einstellungen → Daten und Backups → Funktionen** für alle Organisationen auf einmal aus. Dann gilt:

- Der Hub und die Agenten fragen die Adressen nicht mehr ab.
- Der Bereich **Checks**, die fertigen Regeln und die Treffer in der Suche verschwinden.
- Offene Alarme von Checks werden ohne Meldung über die Behebung geschlossen: Ob die Adresse antwortet, weiß niemand.
- Die Statusseite meldet, dass sie ausgeschaltet ist.

Die Einstellungen der Checks und Seiten sowie der Verlauf bleiben erhalten. Schalten Sie Checks wieder ein, haben die Diagramme für diese Zeit eine Lücke.

## Wenn ein Check nicht funktioniert

| Meldung | Was zu tun ist |
| --- | --- |
| **Diese Adresse darf nicht geprüft werden** | Die Adresse liegt in einem privaten Netzwerk, mit dem der Server nicht verbunden ist. Erlauben Sie sie in `KAZAMI_CHECKS_ALLOW` |
| **Das System erlaubt keinen Ping** | Führen Sie auf dem Server `sysctl -w net.ipv4.ping_group_range="0 2147483647"` aus |
| **Der Agent braucht ein Update** | Checks brauchen einen Agenten der neuen Version, siehe [Aktualisieren](install) |
| **Das Zertifikat stammt von einer unbekannten Zertifizierungsstelle** | Schalten Sie bei einem eigenen Zertifikat **Aussteller des Zertifikats nicht prüfen** ein |
