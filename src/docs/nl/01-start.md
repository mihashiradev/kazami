---
title: Aan de slag
description: Wat Kazami is, hoe het in elkaar zit en wat je op de eerste dag doet.
---

Kazami verzamelt metrics, logs en de status van containers van je servers en toont alles op één plek. Gaat er iets mis, dan krijg je een alert op de plek waar je die ook ziet.

![Overzicht: de toestand van je hele systeem op één scherm](overview.jpg)

## Hoe Kazami in elkaar zit

| Onderdeel | Wat het is |
| --- | --- |
| **Hub** | De server van Kazami: ontvangt gegevens, bewaart ze en levert deze interface. |
| **Agent** | Een kleine container op elke host. Verzamelt de metrics van het systeem en de containers, en de logs van containers. |
| **Host** | Een machine met een agent: een server, een VM, een Raspberry Pi. |
| **Bron** | Alles wat zonder agent gegevens stuurt: OpenTelemetry, Prometheus, syslog. |
| **Project** | Een groep hosts en bronnen, bijvoorbeeld Production, Staging of Edge. Elk project heeft eigen leden en alerts. |

## Eerste stappen

1. **Voeg een host toe.** De server waarop het script de hub heeft geïnstalleerd, staat al in de lijst. Voor de andere servers ga je naar [Hosts](hosts) → **Host toevoegen**. De wizard geeft je één `docker run`-commando. Voer dat uit op de server en de host verschijnt binnen een minuut in de lijst.
2. **Verdeel hosts over projecten.** Zo komen alerts en meldingen bij de juiste mensen terecht.
3. **Stel meldingen in.** Voeg bij **Alerts → Meldingen** een kanaal toe: Telegram, Slack, Discord, e-mail of een webhook. Meer daarover lees je in [Alerts en meldingen](alerts).
4. **Nodig je team uit.** Dat doe je bij **Instellingen → Gebruikers → Uitnodigen**. De rollen staan in [Instellingen en toegang](settings).

> **Tip.** Via zoeken ben je het snelst waar je wilt zijn: druk op <kbd>Ctrl</kbd> <kbd>K</kbd> (<kbd>⌘</kbd> <kbd>K</kbd> op een Mac) of <kbd>/</kbd> en typ de naam van een host, container of onderdeel.

## Wat de kleuren betekenen

- **Groen**: alles is in orde.
- **Oranje**: waarschuwing. Een waarde ligt boven de drempel of een alert wacht op bevestiging.
- **Rood**: storing. Een host reageert niet, een container is gecrasht of er is een kritieke alert afgegaan.
- **Grijs**: er zijn geen gegevens of het object is uitgeschakeld.

De kleuren betekenen overal hetzelfde: op het overzicht, in de lijst van hosts, in grafieken en bij alerts.
