---
title: Časté dotazy a klávesové zkratky
description: Krátké odpovědi na běžné otázky.
---

## Klávesové zkratky

| Klávesy | Akce |
| --- | --- |
| <kbd>Ctrl</kbd> <kbd>K</kbd> nebo <kbd>⌘</kbd> <kbd>K</kbd> | Hledat hostitele, kontejnery, alerty, dashboardy, sekce a dokumentaci |
| <kbd>/</kbd> | Také otevře hledání, pokud kurzor není v textovém poli |
| <kbd>Esc</kbd> | Zavřít dialog, menu nebo podrobnosti řádku logu |

## Časté otázky

### Hostitel je offline. Co zkontrolovat?

Přesvědčte se, že kontejner agenta běží: `docker ps | grep kazami-agent`. Pokud ano, zkontrolujte, že se server dostane na adresu hubu a že port pro příjem dat neblokuje firewall.

Pak se podívejte, co říká sám agent: `docker logs kazami-agent`. Najdete tam důvod: špatný klíč, nedostupná adresa nebo že byl hostitel z Kazami odebrán.

### Proč mi nepřišlo oznámení?

Zkontrolujte tři věci: jestli je alert opravdu **spuštěn**, a ne že teprve **čeká**, jestli na něj neplatí **Ztlumení** a jestli trasa v **Alerty → Oznámení** vede do správného kanálu. Tlačítko **Test** u kanálu ukáže, jestli zprávy procházejí.

### Jak Kazami aktualizovat?

O nové verzi se dozvíte od hubu v **Nastavení → Obecné**. Další postup popisuje článek [Instalace a aktualizace hubu](install#aktualizace).

### Jak dlouho se data uchovávají?

Tak dlouho, jak je nastaveno v **Nastavení → Data a zálohy → Doba uchovávání**. Projekt může mít vlastní dobu. Pokud se staré metriky zhušťují, graf za několik měsíců ukazuje místo jednotlivých bodů průměry: upozorní vás na to poznámka pod grafem.

### Jak změnit jazyk rozhraní?

**Nastavení → Obecné → Jazyk**. Stránka se znovu načte ve zvoleném jazyce.

### Jak zapnout tmavý motiv?

Klikněte vlevo dole na své jméno a zvolte **Tmavý**. **Podle systému** se řídí motivem počítače. Volba se pamatuje v tomto prohlížeči, v jiném si ji nastavíte zvlášť.

### Kde změním heslo nebo zapnu druhý faktor?

V **Profilu**: menu účtu vlevo dole → **Profil**.
