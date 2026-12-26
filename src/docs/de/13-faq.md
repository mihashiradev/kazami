---
title: FAQ und Tastenkürzel
description: Kurze Antworten auf häufige Fragen.
---

## Tastenkürzel

| Tasten | Aktion |
| --- | --- |
| <kbd>Strg</kbd> <kbd>K</kbd> oder <kbd>⌘</kbd> <kbd>K</kbd> | Suche nach Hosts, Containern, Alarmen, Dashboards, Bereichen und Hilfeartikeln |
| <kbd>/</kbd> | Öffnet ebenfalls die Suche, wenn der Cursor nicht in einem Eingabefeld steht |
| <kbd>Esc</kbd> | Schließt einen Dialog, ein Menü oder die Details einer Logzeile |

## Häufige Fragen

### Ein Host ist offline. Was soll ich prüfen?

Prüfen Sie, ob der Container des Agenten läuft: `docker ps | grep kazami-agent`. Wenn ja, prüfen Sie, ob der Server die Adresse des Hubs erreicht und ob keine Firewall den Port für den Datenempfang blockiert.

Sehen Sie dann nach, was der Agent selbst meldet: `docker logs kazami-agent`. Dort steht der Grund: ein falscher Schlüssel, eine nicht erreichbare Adresse oder dass der Host aus Kazami entfernt wurde.

### Warum habe ich keine Benachrichtigung bekommen?

Prüfen Sie drei Dinge: Der Alarm ist wirklich **ausgelöst** und nicht **wartend**; für ihn ist keine **Stummschaltung** aktiv; und die Route unter **Alarme → Benachrichtigungen** führt zum richtigen Kanal. Die Schaltfläche **Testen** am Kanal zeigt, ob Nachrichten ankommen.

### Wie aktualisiere ich Kazami?

Der Hub meldet eine neue Version unter **Einstellungen → Allgemein**. Wie es weitergeht, steht in [Hub installieren und aktualisieren](install#aktualisieren).

### Wie lange werden Daten aufbewahrt?

So lange, wie unter **Einstellungen → Daten und Backups → Aufbewahrung** festgelegt. Ein Projekt kann eine eigene Aufbewahrungszeit haben. Sind alte Metriken verdichtet, zeigt ein Diagramm über Monate Mittelwerte statt jedes einzelnen Punktes: Darauf weist ein Hinweis unter dem Diagramm hin.

### Wie ändere ich die Sprache der Oberfläche?

**Einstellungen → Allgemein → Sprache**. Die Seite wird in der gewählten Sprache neu geladen.

### Wie schalte ich das dunkle Design ein?

Klicken Sie unten links auf Ihren Namen und wählen Sie **Dunkel**. **System** richtet sich nach dem Design Ihres Computers. Die Auswahl gilt für diesen Browser; in einem anderen treffen Sie sie gesondert.

### Wo ändere ich mein Passwort oder schalte den zweiten Faktor ein?

Im **Profil**: Kontomenü unten links → **Profil**.
