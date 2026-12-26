---
title: Časté otázky a klávesové skratky
description: Krátke odpovede na bežné otázky.
---

## Klávesové skratky

| Klávesy | Akcia |
| --- | --- |
| <kbd>Ctrl</kbd> <kbd>K</kbd> alebo <kbd>⌘</kbd> <kbd>K</kbd> | Hľadať hosty, kontajnery, alerty, dashboardy, sekcie a články dokumentácie |
| <kbd>/</kbd> | Tiež otvorí hľadanie, ak kurzor nie je vo vstupnom poli |
| <kbd>Esc</kbd> | Zavrieť okno, menu alebo podrobnosti riadka logu |

## Bežné otázky

### Host je offline. Čo mám skontrolovať?

Zistite, či kontajner agenta beží: `docker ps | grep kazami-agent`. Ak áno, overte, či sa server dostane na adresu hubu a či port na príjem dát neblokuje firewall.

Potom si pozrite, čo hovorí samotný agent: `docker logs kazami-agent`. Príčinu nájdete tam: nesprávny kľúč, nedostupná adresa alebo host odstránený z Kazami.

### Prečo mi neprišla notifikácia?

Skontrolujte tri veci: či je alert naozaj **aktívny** a nielen **čaká**, či preň nie je zapnuté **Stlmenie** a či smerovanie v časti **Alerty → Notifikácie** vedie do správneho kanála. Či správy prichádzajú, ukáže tlačidlo **Test** pri kanáli.

### Ako aktualizujem Kazami?

O novej verzii informuje hub v časti **Nastavenia → Všeobecné**. Ako ďalej, nájdete v článku [Inštalácia a aktualizácia hubu](install#aktualizácia).

### Ako dlho sa uchovávajú dáta?

Tak dlho, ako je nastavené v časti **Nastavenia → Dáta a zálohy → Uchovávanie**. Projekt môže mať vlastnú dobu uchovávania. Ak sú staré metriky zriedené, graf za mesiace ukazuje priemery namiesto každého bodu: upozorní na to poznámka pod grafom.

### Ako zmením jazyk rozhrania?

**Nastavenia → Všeobecné → Jazyk**. Stránka sa znova načíta vo vybranom jazyku.

### Ako zapnem tmavý motív?

Kliknite vľavo dole na svoje meno a vyberte **Tmavý**. **Systémový** sa riadi motívom vášho počítača. Voľba platí v tomto prehliadači, v inom ju treba nastaviť zvlášť.

### Kde si zmením heslo alebo zapnem druhý faktor?

V časti **Profil**: menu účtu vľavo dole → **Profil**.
