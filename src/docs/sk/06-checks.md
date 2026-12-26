---
title: Kontroly a stavová stránka
description: Ako sledovať, či weby a porty odpovedajú, a ako to ukázať zákazníkom.
---

## Čo kontroly robia

Kontrola sa každých 30 sekúnd ozve na adresu a všimne si, keď prestane odpovedať. V sekcii **Kontroly** vidíte všetky adresy naraz: stav, posledných 30 dní, čas odozvy a dokedy ešte platí certifikát.

| Typ | Čo kontroluje | Príklad adresy |
| --- | --- | --- |
| **Web** | Stránka odpovedá správnym kódom a je na nej text, ktorý potrebujete | `https://shop.example.com` |
| **Port** | K portu sa dá pripojiť | `mail.example.com:993` |
| **Ping** | Adresa odpovedá na ping | `10.0.0.1` |
| **DNS** | Existuje záznam s hodnotou, ktorú potrebujete | `shop.example.com` |

![Sekcia „Kontroly“](checks.jpg)

## Pridanie kontroly

1. Stlačte **Kontroly → Pridať kontrolu**, vyberte typ a zadajte adresu.
2. Stlačte **Vyskúšať**: hub sa hneď ozve na adresu a ukáže výsledok.
3. Stlačte **Pridať**. Všetko ostatné môže zostať tak, ako je.

Pri webe sú správne kódy od 200 do 399. Iné kódy a text, ktorý musí byť na stránke, nastavíte pod voľbou **Viac**. Pripojenie k portu môže byť šifrované, vtedy Kazami sleduje aj jeho certifikát.

Jedno zlyhanie ešte nič neznamená: o dve sekundy sa kontrola zopakuje a za výpadok sa ráta až druhé zlyhanie za sebou.

> **Tip.** Kontroly pridávajú správcovia projektu a organizácie. Vidí ich každý, kto vidí hosty projektu.

## Kto kontroluje

- **Hub** vidí to, čo návštevníci, ak beží na inom serveri.
- **Host** je agent na vašom serveri. Vidí adresy svojej siete: administráciu, databázu, router. Netreba ich otvárať von.

Agent kontroluje adresy na internete, na vlastnom serveri a v sieťach, ku ktorým je server pripojený. Iné privátne siete povoľuje vlastník servera premennou `KAZAMI_CHECKS_ALLOW`, napríklad `10.0.5.0/24,10.0.7.3`. Hodnota `off` kontroly z tohto servera úplne zakáže. Na serveri s hubom pridajte tento riadok do `/opt/kazami/.env` a spustite tam `docker compose up -d`.

Keď sa agent odmlčí, kontrola ukazuje **žiadne dáta**, nie výpadok: s webom môže byť všetko v poriadku. O hoste, ktorý mlčí, príde samostatný alert.

## Stránka kontroly

- **Dostupnosť a čas odozvy** za vybrané obdobie. Prerušovaná čiara je rovnaký čas včera.
- **Z čoho sa skladá** odpoveď webu: DNS, spojenie, TLS, čakanie a sťahovanie. Vidno z toho, čo je pomalé, či sieť, alebo samotný program.
- **Dostupnosť po dňoch** za 90 dní. Podiel sa počíta z vykonaných kontrol. Dni s pozastavenou kontrolou a dni bez dát sa nerátajú.
- **Kedy to nefungovalo**: príčina, začiatok a trvanie každého výpadku.

Pri údržbe stlačte **Pozastaviť**: kontrola nepokazí štatistiku a nebude posielať alerty.

## Alerty

Každá organizácia má od začiatku dve pravidlá: **Adresa neodpovedá** a **Certifikát čoskoro vyprší**. Prvé ohlási výpadok do minúty. Druhé upozorní dva týždne vopred, pri certifikáte s krátkou platnosťou vtedy, keď z nej zostáva štvrtina. Meniť ich môžete rovnako ako [ostatné pravidlá](alerts).

Čísla z kontrol sú bežné metriky, takže si ich môžete pridať na dashboard:

| Metrika | Čo znamená |
| --- | --- |
| `probe_success` | 1 – adresa odpovedá, 0 – neodpovedá |
| `probe_duration_seconds` | Ako dlho trvala odpoveď |
| `probe_http_duration_seconds` | To isté po častiach, štítok `phase` |
| `probe_http_status_code` | Kód odpovede |
| `probe_ssl_earliest_cert_expiry` | Kedy vyprší certifikát |

Každá má štítky `check` (názov), `target` (adresa), `kind`, `from` (kto kontroluje) a `project`.

## Stavová stránka

Je to verejná stránka pre zákazníkov a kolegov: do Kazami sa prihlasovať nemusia. Vytvoríte ju v časti **Kontroly → Stavové stránky**, vyberiete kontroly a dáte im zrozumiteľné názvy.

Stránka ukazuje, čo teraz funguje, dostupnosť po dňoch a výpadky za 30 dní. Adresy, príčiny výpadkov, projekty ani hosty **neukazuje**. Obnovuje sa sama raz za minútu.

Adresa stránky je `/status/` a názov, ktorý ste nastavili. Skrytá stránka sa neotvorí ani cez odkaz. Tieto stránky vytvárajú správcovia organizácie.

> **Dôležité.** Stránku poskytuje samotný hub. Keď hub nefunguje, neotvorí sa ani stránka, preto ho majte oddelene od toho, čo sleduje.

## Úplné vypnutie kontrol

Ak kontroly nepotrebujete, vlastník hubu ich vypne v časti **Nastavenia → Dáta a zálohy → Funkcie**, naraz pre všetky organizácie. Potom:

- hub ani agenty adresy nekontrolujú;
- zmizne sekcia **Kontroly**, hotové pravidlá aj výsledky v hľadaní;
- otvorené alerty kontrol sa uzavrú bez správy o obnovení: nikto nevie, či adresa odpovedá;
- stavová stránka oznamuje, že je vypnutá.

Nastavenia kontrol a stránok aj história zostanú. Keď kontroly znova zapnete, v grafoch bude za tento čas medzera.

## Ak kontrola nefunguje

| Čo hlási | Čo robiť |
| --- | --- |
| **Túto adresu nie je dovolené kontrolovať** | Adresa je v privátnej sieti, ku ktorej server nie je pripojený. Povoľte ju v `KAZAMI_CHECKS_ALLOW` |
| **Systém nedovoľuje ping** | Spustite na serveri `sysctl -w net.ipv4.ping_group_range="0 2147483647"` |
| **Agenta treba aktualizovať** | Kontroly potrebujú agenta novej verzie, pozri [aktualizáciu](install) |
| **Certifikát podpísala neznáma autorita** | Pri vlastnom certifikáte zapnite **Neoverovať, kto certifikát podpísal** |
