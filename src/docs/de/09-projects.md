---
title: Projekte
description: Wie Sie Hosts gruppieren und Ihrem Team Zugriff geben.
---

Ein **Projekt** fasst Hosts, Container, Quellen und Alarme eines Systems oder einer Umgebung zusammen. Meist ist das Production, Staging, ein einzelnes Produkt oder ein Standort.

## Innerhalb eines Projekts

Jedes Projekt hat eigene Tabs:

- **Übersicht** – der Zustand des Projekts und was auffällig ist;
- **Hosts**, **Dienste** und **Container** – nur die Maschinen und Programme dieses Projekts;
- **Alarme** – die Regeln des Projekts und die ausgelösten Alarme;
- **Einstellungen** – Name, Beschreibung, Aufbewahrung der Daten, Mitglieder, Quellen und Ingest-Schlüssel.

## Mitglieder und Rollen

Sie können Personen mit einer Projektrolle in ein Projekt einladen:

| Rolle | Was sie darf |
| --- | --- |
| **Besitzer** | Alles, auch das Projekt löschen. |
| **Administrator** | Mitglieder, Schlüssel, Alarmregeln. |
| **Engineer** | Hosts, Dashboards, Alarme stummschalten und quittieren. |
| **Betrachter** | Nur ansehen. |

> **Tipp.** Die Projektrolle kommt zur Rolle in der Organisation hinzu. Zum Beispiel kann ein Entwickler in der Organisation Betrachter und in seinem eigenen Projekt Engineer sein.

## Projekt wechseln

Das Projekt wählen Sie über dem Menü links. Die Auswahl gilt für Übersicht, Hosts, Container, Dashboards, Logs und Alarme, nicht aber für Abfragen unter **Metriken**. **Projekte verwalten** in derselben Liste öffnet alle Projekte mit ihrem Status.
