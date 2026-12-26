---
title: Übersicht
description: Die Startseite: drei Layouts und wie Sie Ihre eigene Auswahl an Widgets zusammenstellen.
---

Die **Übersicht** ist die erste Seite nach der Anmeldung. Sie beantwortet eine Frage – „Ist gerade alles in Ordnung?“ – und führt Sie direkt dorthin, wo es ein Problem gibt.

## Drei Layouts der Übersicht

Das Layout wählen Sie unter **Einstellungen → Allgemein → Übersicht**. Die Einstellung ist persönlich: Jeder Benutzer hat seine eigene. Wenn Sie keinen Zugriff auf die Einstellungen der Organisation haben, finden Sie dieselbe Auswahl in Ihrem Profil.

| Layout | Wofür es sich eignet |
| --- | --- |
| **Klassisch** | Diagramme der Hosts für den gewählten Zeitraum, Alarme, Container, Benachrichtigungskanäle und Quellen. |
| **Einfach** | Der Zustand des Systems auf einem Bildschirm: was defekt ist, wo Ressourcen knapp werden, welche Hosts auffällig sind. Gut für Entwickler und für die Bereitschaft. |
| **Eigene** | Ihre eigene Auswahl an Widgets: genau die Metriken, Hosts, Projekte, Logs, Links und Notizen, die Sie brauchen. |

![Einfache Übersicht: Status, Probleme, Ressourcen und Hosts](overview.jpg)

## Layout „Einfach“

Ganz oben steht der Status: **Alle Systeme laufen normal**, **Läuft mit Warnungen** oder **Es gibt Probleme**. Daneben sehen Sie, wie viele Hosts, Container, Alarme und Fehler in den Logs der letzten Stunde es gibt. Jede Zahl führt in ihren Bereich.

- **Auffällig** – ausgelöste Alarme, abgestürzte Container, Kanäle, die nichts zustellen, und Quellen ohne Projekt. Das Dringendste steht oben.
- **Ressourcen** – für CPU, RAM, Festplatte und Load Average sehen Sie den Host mit der höchsten Last und wie viele weitere Hosts über der Schwelle liegen. Der Load Average wird auf die Zahl der Kerne bezogen, damit sich unterschiedlich große Maschinen vergleichen lassen.
- **Hosts** – eine Tabelle, in der Hosts mit Problemen und die am stärksten ausgelasteten Maschinen oben stehen.

> **Tipp.** Kazami bildet nie Mittelwerte über mehrere Hosts: Ein Mittelwert verdeckt das Problem. Sie sehen immer die konkrete Maschine.

## Layout „Eigene“

1. Wählen Sie das Layout **Eigene** und klicken Sie oben auf der Seite auf **Anpassen**.
2. **Widget hinzufügen** öffnet den Katalog: eine Metrik als Zahl oder Diagramm, die Hosts mit den höchsten Werten, eine Host-Heatmap, ein einzelner Host oder ein Projekt, Fehler in den Logs, Links, eine Notiz.
3. Im Bearbeitungsmodus hat jedes Widget eine Größe (S, M, L, XL), Pfeile zum Umsortieren, Einstellungen und eine Schaltfläche zum Löschen. Sie können Widgets auch am Griff verschieben.
4. Jede Änderung wird sofort gespeichert, und auf einem anderen Computer sehen Sie dieselbe Übersicht. **Fertig** beendet den Bearbeitungsmodus.

Etwas versehentlich entfernt? Unten erscheint eine Schaltfläche, mit der Sie es rückgängig machen. **Zurücksetzen** stellt die ursprüngliche Auswahl wieder her.
