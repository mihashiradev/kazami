---
title: Prehľad
description: Úvodná stránka: tri zobrazenia a ako si zostaviť vlastné widgety.
---

**Prehľad** je prvá stránka, ktorú po prihlásení uvidíte. Odpovedá na jedinú otázku: „Je teraz všetko v poriadku?“ Ak nie je, dostanete sa z nej priamo k problému.

## Tri zobrazenia prehľadu

Zobrazenie vyberiete v časti **Nastavenia → Všeobecné → Prehľad**. Je to osobné nastavenie, každý používateľ má vlastné. Ak nastavenia organizácie nevidíte, rovnakú voľbu nájdete vo svojom profile.

| Zobrazenie | Na čo sa hodí |
| --- | --- |
| **Klasický** | Grafy hosta za vybrané obdobie, alerty, kontajnery, notifikačné kanály a zdroje. |
| **Jednoduchý** | Stav systému na jednej obrazovke: čo nefunguje, kde dochádza kapacita a ktoré hosty majú problémy. Vyhovuje vývojárom aj tým, ktorí majú pohotovosť. |
| **Vlastný** | Vlastná zostava widgetov: metriky, hosty, projekty, logy, odkazy a poznámky, ktoré potrebujete. |

![Jednoduchý prehľad: stav, problémy, vyťaženie a hosty](overview.jpg)

## Jednoduchý prehľad

Hore je riadok so stavom: **Všetko funguje**, **Funguje s varovaniami** alebo **Sú tu problémy**. Vedľa neho je počet hostov, kontajnerov, alertov a chýb v logoch za poslednú hodinu. Každé číslo vedie do svojej sekcie.

- **Vyžaduje pozornosť** – aktívne alerty, spadnuté kontajnery, kanály, ktoré nedoručujú, a zdroje bez projektu. Najnaliehavejšie sú hore.
- **Vyťaženie** – pri CPU, pamäti, disku a Load avg vidíte najvyťaženejší host a koľko ďalších hostov je nad prahom. Load avg sa prepočítava na počet jadier, takže sa dajú porovnať aj rôzne veľké stroje.
- **Hosty** – tabuľka, v ktorej sú hore problémové hosty a najvyťaženejšie stroje.

> **Tip.** Kazami nikdy nepočíta priemer za viac hostov, lebo priemer problém skryje. Vždy vidíte konkrétny stroj.

## Vlastný prehľad

1. Vyberte zobrazenie **Vlastný** a hore na stránke kliknite na **Prispôsobiť**.
2. **Pridať widget** otvorí katalóg: metrika ako číslo alebo graf, najvyťaženejšie hosty, mapa hostov, jeden host alebo projekt, chyby v logoch, odkazy, poznámka.
3. V režime úprav má každý widget veľkosť (S, M, L, XL), šípky na zmenu poradia, nastavenia a tlačidlo na odstránenie. Widgety môžete aj presúvať myšou za úchyt.
4. Každá zmena sa uloží hneď a rovnaký prehľad uvidíte aj na inom počítači. Úpravy ukončíte tlačidlom **Hotovo**.

Odstránili ste niečo omylom? Dole sa zobrazí tlačidlo na vrátenie. **Obnoviť** vráti predvolenú zostavu.
