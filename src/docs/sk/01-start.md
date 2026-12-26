---
title: Prvé kroky
description: Čo je Kazami, z čoho sa skladá a čo urobiť v prvý deň.
---

Kazami zbiera z vašich serverov metriky, logy a stav kontajnerov a ukazuje všetko na jednom mieste. Keď sa niečo pokazí, pošle alert tam, kde si ho všimnete.

![Prehľad: stav celého systému na jednej obrazovke](overview.jpg)

## Z čoho sa Kazami skladá

| Časť | Čo to je |
| --- | --- |
| **Hub** | Server Kazami: prijíma dáta, ukladá ich a poskytuje toto rozhranie. |
| **Agent** | Malý kontajner na každom hoste. Zbiera metriky systému a kontajnerov a logy kontajnerov. |
| **Host** | Stroj, na ktorom beží agent: server, virtuálny stroj, Raspberry Pi. |
| **Zdroj** | Všetko, čo posiela dáta bez agenta: OpenTelemetry, Prometheus, syslog. |
| **Projekt** | Skupina hostov a zdrojov, napríklad Production, Staging alebo Edge. Každý projekt má vlastných členov a alerty. |

## Čo urobiť ako prvé

1. **Pridajte host.** Server, na ktorý skript nainštaloval hub, už v zozname je. Pri ostatných otvorte [Hosty](hosts) → **Pridať host**. Sprievodca vám dá jeden príkaz `docker run`. Spustite ho na serveri a host sa do minúty zobrazí v zozname.
2. **Rozdeľte hosty do projektov.** Alerty a notifikácie sa tak dostanú k správnym ľuďom.
3. **Nastavte notifikácie.** V časti **Alerty → Notifikácie** pridajte kanál: Telegram, Slack, Discord, e-mail alebo webhook. Podrobnosti sú v článku [Alerty a notifikácie](alerts).
4. **Pozvite svoj tím.** **Nastavenia → Používatelia → Pozvať**. Roly opisuje článok [Nastavenia a prístup](settings).

> **Tip.** Po Kazami sa najrýchlejšie pohybuje cez vyhľadávanie: stlačte <kbd>Ctrl</kbd> <kbd>K</kbd> (na Macu <kbd>⌘</kbd> <kbd>K</kbd>) alebo <kbd>/</kbd> a začnite písať názov hosta, kontajnera alebo sekcie.

## Čo znamenajú farby

- **Zelená** – všetko je v poriadku.
- **Oranžová** – varovanie: hodnota je nad prahom alebo alert čaká na potvrdenie.
- **Červená** – porucha: host neodpovedá, kontajner spadol alebo je aktívny kritický alert.
- **Sivá** – žiadne dáta alebo je objekt vypnutý.

Farby majú všade rovnaký význam: v prehľade, v zozname hostov, v grafoch aj pri alertoch.
