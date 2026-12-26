---
title: Einstellungen und Zugriff
description: Benutzer, Rollen, SSO-Anmeldung, E-Mail, Aufbewahrung der Daten, Backups und Audit-Log.
---

Die Einstellungen der Organisation sehen Administratoren und der Besitzer: **Einstellungen** ganz unten im Menü links.

![Einstellungen → Allgemein](settings.jpg)

## Allgemein

- **Organisation** – Name, öffentliche URL des Hubs, Kontakt-E-Mail.
- **Sprache** – Deutsch, Englisch und weitere europäische Sprachen. Die Einstellung ist persönlich und gilt in diesem Browser.
- **Zeit** – Zeitzone, erster Tag der Woche, Zeitformat.
- **Übersicht** – welches Layout Ihre Startseite hat.
- **Dienste und Container** – welche der beiden Listen im Menü der ganzen Organisation steht, siehe [Hosts, Dienste und Container](hosts).
- **Mailserver** – darüber werden Einladungen, E-Mails zum Zurücksetzen von Passwörtern und Benachrichtigungen gesendet. Speichern Sie die Einstellungen und klicken Sie auf **Test-E-Mail senden**. Ändern Sie die Adresse des Servers, müssen Sie das Passwort noch einmal eingeben.
- **Hub** – die Version und die Adressen für Agenten und Programme. Besitzer des Hubs sehen außerdem, wie viel Platz die Daten belegen und wie viel auf der Festplatte frei ist, erfahren von neuen Versionen und ändern den Detailgrad des Logs. Wie Sie aktualisieren, steht in [Hub installieren und aktualisieren](install).

## Benutzer und Rollen

**Benutzer → Einladen** – geben Sie E-Mail-Adressen und eine Rolle ein. Die Einladung kommt per E-Mail.

Rollen in der Organisation:

| Rolle | Was sie darf |
| --- | --- |
| **Besitzer** | Voller Zugriff, auch die Organisation löschen. |
| **Administrator** | Alles außer dem Besitz der Organisation. |
| **Engineer** | Hosts, Dashboards, Regeln, Reaktion auf Alarme. Container steuern darf er nicht. |
| **Betrachter** | Nur Diagramme, Logs und Alarme ansehen. |

Unter **Rollen und Rechte** können Sie eine eigene Rolle anlegen und für jeden Bereich **Kein Zugriff**, **Ansehen** oder **Bearbeiten** wählen.

## SSO-Anmeldung

**SSO-Anmeldung** verbindet Keycloak, Okta, Google Workspace, Azure AD und andere Provider über OIDC oder SAML. Klicken Sie nach der Einrichtung auf **Testen**: Kazami versucht dann, sich als Testbenutzer anzumelden.

> **Wichtig.** Die Anmeldung mit Passwort können Sie unter **Sicherheit** ausschalten, aber erst nach einem erfolgreichen SSO-Test. Sonst kann sich niemand mehr anmelden.

## Sicherheit

Länge der Passwörter, verpflichtender zweiter Faktor, Dauer der Sitzung und Zugriff nach IP. Hier legen Sie auch fest, wie lange das Audit-Log aufbewahrt wird.

## Audit-Log

Die Seite **Audit-Log** zeigt, wer was in der Organisation geändert hat, sowie Anmeldungen und abgelehnte Anmeldungen. Filtern Sie die Einträge nach Person, Thema und Zeitraum. Bei geänderten Einstellungen stehen der alte und der neue Wert dabei. **CSV herunterladen** exportiert, was Sie gefiltert haben.

## Daten

- **Aufbewahrung** – wie viele Tage Metriken, Logs und Traces gespeichert bleiben. Ein Projekt kann für Metriken und Logs eine eigene Aufbewahrungszeit haben.
- **Funktionen** – was auf dem ganzen Hub eingeschaltet ist, für alle seine Organisationen. Die erste Auswahl treffen Sie im Einrichtungsassistenten, ändern können Sie sie hier. Diesen Block sehen die Besitzer der Organisation, die zuerst erstellt wurde.
  - **[Traces](data#traces)**. Sind sie ausgeschaltet, verschwindet der Bereich aus dem Menü, und der Hub lehnt Traces von Programmen ab. Bereits gespeicherte Traces bleiben bis zum Ende ihrer Frist, **Jetzt löschen** entfernt sie sofort.
  - **[Uptime-Checks](checks)**. Sind sie ausgeschaltet, fragt niemand die Adressen ab, und auch der Bereich, die fertigen Regeln und die Statusseiten sind ausgeschaltet. Einstellungen und Verlauf bleiben erhalten.
  - **[Cluster](clusters)**. Sie zeigen Docker Swarm und Kubernetes als Ganzes. Schalten Sie sie aus, verschwinden der Bereich und die fertigen Regeln, Hosts und Dienste bleiben wie gewohnt.
- **Alte Metriken verdichten** – Punkte, die älter als die gewählte Frist sind, werden durch Mittelwerte über 5 Minuten oder eine Stunde ersetzt. Diagramme über Monate laden schneller und brauchen nur einen Bruchteil des Platzes. Höchstwerte werden getrennt gespeichert, `max_over_time` zeigt kurze Spitzen also weiterhin.

In neuen Organisationen ist das Verdichten eingeschaltet, nach 7 Tagen mit einem Schritt von 5 Minuten. In Organisationen, die es vor dem Update schon gab, schalten Sie es selbst ein.

> **Wichtig.** Die ursprünglichen Punkte lassen sich nach dem Verdichten nicht wiederherstellen. Deshalb verlangt der Hub eine Bestätigung, wenn Sie es einschalten oder eine kürzere Frist wählen.

## Backups

Ein Backup ist eine Kopie des ganzen Hubs: Einstellungen, Metriken und Logs aller Organisationen. Verwaltet wird es von den Besitzern der Organisation, die zuerst erstellt wurde.

1. Füllen Sie **Speicher für Backups** aus: Amazon S3, Cloudflare R2 oder ein beliebiger S3-kompatibler Speicher (MinIO, Backblaze B2, Wasabi und andere).
2. Klicken Sie auf **Verbindung testen**. Der Hub prüft nacheinander Endpoint, Schlüssel, Bucket, Schreiben, Lesen und Löschen. Klicken Sie dann auf **Speichern**.
3. Schalten Sie **Backups erstellen** ein und wählen Sie die Uhrzeit und wie viele Kopien aufbewahrt werden.

Der Hub sendet nur, was noch nicht im Speicher liegt, daher sind das zweite Backup und alle weiteren schnell fertig. Trotzdem ist jede Kopie vollständig: Zum Wiederherstellen brauchen Sie die anderen nicht. Ist der Platz knapp, wählen Sie eine Kopie ohne Logs oder nur mit den Einstellungen. Traces sind erst dann im Backup, wenn Sie **Traces sichern** einschalten: Sie sind groß und schnell veraltet.

Schlägt ein Backup fehl, versucht der Hub es nach 15 Minuten noch einmal. Klappt auch das nicht, erhalten die Besitzer des Hubs eine E-Mail, und unter **Alarme** erscheint **Es gibt kein aktuelles Backup des Hubs**.

> **Wichtig.** Backups sind mit `KAZAMI_SECRET_KEY` aus der Umgebung des Hubs verschlüsselt. Bewahren Sie eine Kopie des Schlüssels getrennt vom Hub und von den Backups auf. Ohne ihn lassen sie sich nicht öffnen.

### Hub wiederherstellen

Die neue Maschine braucht denselben Schlüssel, Zugriff auf den Speicher und ein leeres Datenverzeichnis:

```bash
export KAZAMI_SECRET_KEY=… KAZAMI_PUBLIC_URL=https://hub.example.com
export AWS_ACCESS_KEY_ID=… AWS_SECRET_ACCESS_KEY=…
kazami-hub restore --from s3://kazami-backups/hub --endpoint https://s3.example.com
```

Verwenden Sie für Amazon S3 `--region` statt `--endpoint`. Starten Sie den Hub danach wie gewohnt. Alle müssen sich neu anmelden. Läuft der alte Hub noch, stoppen Sie ihn, sonst senden beide Benachrichtigungen.

Nützliche Optionen:

| Option | Was sie bewirkt |
| --- | --- |
| `--list` | Zeigt, welche Backups es gibt. |
| `--verify-only` | Lädt ein Backup herunter und prüft es, ohne etwas zu ändern. |
| `--backup` | Nimmt das angegebene Backup statt des neuesten. |
| `--project acme/shop` | Stellt die Daten eines einzelnen Projekts auf einem gestoppten Hub wieder her. |

Prüfen Sie mindestens einmal im Monat ein Backup mit `--verify-only`.

### Backup ohne S3

`kazami-hub backup --to /mnt/backup` kopiert den Hub in ein Verzeichnis, zum Beispiel auf einer anderen Festplatte. Der Hub muss dafür gestoppt sein. Wiederhergestellt wird mit demselben Befehl: `kazami-hub restore --from /mnt/backup`.
