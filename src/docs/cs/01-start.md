---
title: Začínáme
description: Co je Kazami, z čeho se skládá a co udělat hned první den.
---

Kazami sbírá ze serverů metriky, logy a stav kontejnerů a ukazuje je na jednom místě. Když se něco pokazí, pošle alert tam, kde si ho všimnete.

![Přehled: stav celého systému na jedné obrazovce](overview.jpg)

## Z čeho se Kazami skládá

| Část | Co to je |
| --- | --- |
| **Hub** | Server Kazami: přijímá data, ukládá je a běží na něm toto rozhraní. |
| **Agent** | Malý kontejner na každém hostiteli. Sbírá metriky systému a kontejnerů a také logy kontejnerů. |
| **Hostitel** | Stroj, na kterém běží agent: server, virtuální stroj, Raspberry Pi. |
| **Zdroj** | Všechno, co posílá data bez agenta: OpenTelemetry, Prometheus, syslog. |
| **Projekt** | Skupina hostitelů a zdrojů, třeba Produkce, Staging nebo Edge. Každý projekt má vlastní členy a alerty. |

## První kroky

1. **Přidejte hostitele.** Server, na který skript nainstaloval hub, už v seznamu je. U ostatních otevřete [Hostitele](hosts) a stiskněte **Přidat hostitele**. Průvodce vám dá jediný příkaz `docker run` – spusťte ho na serveru a hostitel se v seznamu objeví do minuty.
2. **Rozdělte hostitele do projektů.** Alerty a oznámení se tak dostanou ke správným lidem.
3. **Nastavte oznámení.** V sekci **Alerty → Oznámení** přidejte kanál: Telegram, Slack, Discord, e-mail nebo webhook. Podrobnosti najdete v článku [Alerty a oznámení](alerts).
4. **Pozvěte kolegy.** **Nastavení → Uživatelé → Pozvat**. Role popisuje článek [Nastavení a přístup](settings).

> **Tip.** Nejrychleji se v Kazami pohybujete přes hledání: stiskněte <kbd>Ctrl</kbd> <kbd>K</kbd> (na Macu <kbd>⌘</kbd> <kbd>K</kbd>) nebo <kbd>/</kbd> a začněte psát název hostitele, kontejneru nebo sekce.

## Co znamenají barvy

- **Zelená** – všechno je v pořádku.
- **Oranžová** – varování: hodnota je nad prahem nebo alert čeká, až ho někdo převezme.
- **Červená** – porucha: hostitel neodpovídá, kontejner spadl nebo je spuštěný kritický alert.
- **Šedá** – nejsou data nebo je objekt vypnutý.

Barvy mají všude stejný význam: v přehledu, v seznamu hostitelů, v grafech i u alertů.
