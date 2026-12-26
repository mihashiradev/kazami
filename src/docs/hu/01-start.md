---
title: Első lépések
description: Mi a Kazami, hogyan épül fel, és mi a teendő az első napon.
---

A Kazami összegyűjti a szerverekről a metrikákat, a naplókat és a konténerek állapotát, és mindent egy helyen mutat. Ha valami elromlik, riasztást küld oda, ahol biztosan észreveszi.

![Áttekintés: az egész rendszer állapota egy képernyőn](overview.jpg)

## Hogyan épül fel a Kazami

| Rész | Mi ez |
| --- | --- |
| **Hub** | A Kazami szervere: fogadja és tárolja az adatokat, és ezt a felületet is ez szolgálja ki. |
| **Ügynök** | Egy kis konténer minden gazdagépen. Gyűjti a rendszer és a konténerek metrikáit, valamint a konténerek naplóit. |
| **Gazdagép** | Olyan gép, amelyen fut az ügynök: szerver, virtuális gép, Raspberry Pi. |
| **Forrás** | Minden, ami ügynök nélkül küld adatokat: OpenTelemetry, Prometheus, syslog. |
| **Projekt** | Gazdagépek és források csoportja, például Production, Staging vagy Edge. Minden projektnek saját tagjai és riasztásai vannak. |

## Mivel kezdje

1. **Vegyen fel gazdagépeket.** Az a szerver, amelyre a szkript a hubot telepítette, már szerepel a listában. A többihez nyissa meg a [Gazdagépek](hosts) oldalt, és kattintson az **Új gazdagép** gombra. A varázsló egyetlen `docker run` parancsot ad: futtassa a szerveren, és a gazdagép egy percen belül megjelenik a listában.
2. **Rendezze projektekbe a gazdagépeket.** Így a riasztások és az értesítések a megfelelő emberekhez jutnak el.
3. **Állítsa be az értesítéseket.** A **Riasztások → Értesítések** oldalon vegyen fel egy csatornát: Telegramot, Slacket, Discordot, e-mailt vagy webhookot. A részletek a [Riasztások és értesítések](alerts) cikkben olvashatók.
4. **Hívja meg a csapatát.** **Beállítások → Felhasználók → Meghívás**. A szerepköröket a [Beállítások és hozzáférés](settings) cikk írja le.

> **Tipp.** A Kazamiban kereséssel lehet a leggyorsabban eligazodni: nyomja meg a <kbd>Ctrl</kbd> <kbd>K</kbd> (Macen <kbd>⌘</kbd> <kbd>K</kbd>) vagy a <kbd>/</kbd> billentyűt, és kezdje el beírni egy gazdagép, konténer vagy oldal nevét.

## Mit jelentenek a színek

- **Zöld** — minden rendben.
- **Narancs** — figyelmeztetés: egy érték átlépte a küszöböt, vagy egy riasztás nyugtázásra vár.
- **Piros** — hiba: egy gazdagép nem válaszol, egy konténer összeomlott, vagy kritikus riasztás aktív.
- **Szürke** — nincs adat, vagy az elem ki van kapcsolva.

A színek mindenütt ugyanazt jelentik: az áttekintésen, a gazdagépek listájában, a grafikonokon és a riasztásoknál.
