---
title: Erste Schritte
description: Was Kazami ist, wie es aufgebaut ist und was am ersten Tag zu tun ist.
---

Kazami sammelt Metriken, Logs und den Zustand der Container von Ihren Servern und zeigt alles an einem Ort. Wenn etwas ausfällt, schickt es einen Alarm dorthin, wo Sie ihn sehen.

![Übersicht: der Zustand des ganzen Systems auf einem Bildschirm](overview.jpg)

## Wie Kazami aufgebaut ist

| Teil | Was das ist |
| --- | --- |
| **Hub** | Der Server von Kazami: Er empfängt Daten, speichert sie und stellt diese Oberfläche bereit. |
| **Agent** | Ein kleiner Container auf jedem Host. Er sammelt Metriken des Systems und der Container sowie die Logs der Container. |
| **Host** | Eine Maschine mit dem Agenten: ein Server, eine VM, ein Raspberry Pi. |
| **Quelle** | Alles, was ohne Agent Daten sendet: OpenTelemetry, Prometheus, Syslog. |
| **Projekt** | Eine Gruppe von Hosts und Quellen, zum Beispiel Production, Staging oder Edge. Jedes Projekt hat eigene Mitglieder und Alarme. |

## Die ersten Schritte

1. **Fügen Sie einen Host hinzu.** Der Server, auf dem das Skript den Hub installiert hat, steht schon in der Liste. Für die übrigen öffnen Sie [Hosts](hosts) → **Host hinzufügen**. Der Assistent gibt Ihnen einen einzigen `docker run`-Befehl. Führen Sie ihn auf dem Server aus, und der Host erscheint innerhalb einer Minute in der Liste.
2. **Verteilen Sie die Hosts auf Projekte.** So erreichen Alarme und Benachrichtigungen die richtigen Personen.
3. **Richten Sie Benachrichtigungen ein.** Fügen Sie unter **Alarme → Benachrichtigungen** einen Kanal hinzu: Telegram, Slack, Discord, E-Mail oder einen Webhook. Mehr dazu in [Alarme und Benachrichtigungen](alerts).
4. **Laden Sie Ihr Team ein.** **Einstellungen → Benutzer → Einladen**. Die Rollen sind in [Einstellungen und Zugriff](settings) beschrieben.

> **Tipp.** Am schnellsten kommen Sie in Kazami mit der Suche ans Ziel: Drücken Sie <kbd>Strg</kbd> <kbd>K</kbd> (<kbd>⌘</kbd> <kbd>K</kbd> auf dem Mac) oder <kbd>/</kbd> und tippen Sie den Namen eines Hosts, Containers oder Bereichs ein.

## Was die Farben bedeuten

- **Grün** – alles in Ordnung.
- **Orange** – Warnung: Ein Wert liegt über der Schwelle, oder ein Alarm ist noch nicht quittiert.
- **Rot** – Ausfall: Ein Host antwortet nicht, ein Container ist abgestürzt, oder ein kritischer Alarm ist ausgelöst.
- **Grau** – keine Daten, oder das Objekt ist ausgeschaltet.

Die Farben bedeuten überall dasselbe: in der Übersicht, in der Liste der Hosts, in Diagrammen und bei Alarmen.
