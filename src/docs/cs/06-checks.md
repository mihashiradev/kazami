---
title: Kontroly a stavová stránka
description: Jak hlídat, jestli weby a porty odpovídají, a jak to ukázat zákazníkům.
---

## Co kontroly dělají

Kontrola se na adresu dotazuje každou půlminutu a všimne si, když přestane odpovídat. Sekce **Kontroly** ukazuje všechny adresy najednou: stav, posledních 30 dní, dobu odezvy a jak dlouho ještě platí certifikát.

| Druh | Co kontroluje | Příklad adresy |
| --- | --- | --- |
| **Web** | Stránka vrací správný kód a je na ní požadovaný text | `https://shop.example.com` |
| **Port** | K portu se jde připojit | `mail.example.com:993` |
| **Ping** | Adresa odpovídá na ping | `10.0.0.1` |
| **DNS** | Existuje záznam s požadovanou hodnotou | `shop.example.com` |

![Sekce Kontroly](checks.jpg)

## Přidání kontroly

1. Stiskněte **Kontroly → Přidat kontrolu**, zvolte druh a zadejte adresu.
2. Stiskněte **Vyzkoušet**: hub se na adresu hned dotáže a ukáže výsledek.
3. Stiskněte **Přidat**. Všechno ostatní může zůstat tak, jak je.

U webu jsou v pořádku kódy od 200 do 399. Jiné kódy a text, který musí na stránce být, nastavíte pod **Více**. Spojení s portem může být šifrované, pak Kazami hlídá i jeho certifikát.

Jedno selhání ještě nic neznamená: za dvě sekundy se dotaz zopakuje a za výpadek se počítá až druhý neúspěch po sobě.

> **Tip.** Kontroly přidávají správci projektu a organizace. Vidí je každý, kdo vidí hostitele projektu.

## Kdo kontroluje

- **Hub** vidí totéž co návštěvníci, pokud běží na jiném serveru.
- **Hostitel** je agent na vašem serveru. Vidí adresy ve své síti: administraci, databázi, router. Nemusíte je otevírat ven.

Agent kontroluje adresy na internetu, na svém serveru a v sítích, ke kterým je server připojený. Další privátní sítě povoluje vlastník serveru proměnnou `KAZAMI_CHECKS_ALLOW`, například `10.0.5.0/24,10.0.7.3`. Hodnota `off` kontroly z tohoto serveru úplně zakáže. Na serveru s hubem přidejte tento řádek do `/opt/kazami/.env` a spusťte tam `docker compose up -d`.

Když se agent odmlčí, kontrola ukazuje **bez dat**, a ne výpadek: web může být v pořádku. Hostitel, který se neozývá, má vlastní alert.

## Stránka kontroly

- **Dostupnost a doba odezvy** za zvolené období. Přerušovaná čára je stejná doba včera.
- **Z čeho se skládá** odezva webu: DNS, spojení, TLS, čekání a stahování. Je vidět, jestli je pomalá síť, nebo samotný program.
- **Dostupnost po dnech** za 90 dní. Podíl se počítá z kontrol, které proběhly. Dny, kdy byla kontrola pozastavená nebo bez dat, se nepočítají.
- **Výpadky**: příčina, začátek a délka každého z nich.

Během údržby stiskněte **Pozastavit**: kontrola nezkazí statistiku ani nepošle alerty.

## Alerty

Každá organizace už má dvě pravidla: **Adresa neodpovídá** a **Certifikát brzy vyprší**. První oznámí výpadek do minuty. Druhé varuje dva týdny předem, u certifikátů s krátkou platností ve chvíli, kdy zbývá čtvrtina. Měnit je můžete stejně jako [ostatní pravidla](alerts).

Čísla z kontrol jsou běžné metriky, můžete je proto přidat na dashboard:

| Metrika | Co znamená |
| --- | --- |
| `probe_success` | 1 – adresa odpovídá, 0 – neodpovídá |
| `probe_duration_seconds` | Za jak dlouho odpověděla |
| `probe_http_duration_seconds` | Totéž po částech, label `phase` |
| `probe_http_status_code` | Kód odpovědi |
| `probe_ssl_earliest_cert_expiry` | Kdy končí platnost certifikátu |

Každá má labely `check` (název), `target` (adresa), `kind`, `from` (kdo kontroluje) a `project`.

## Stavová stránka

Je to veřejná stránka pro zákazníky a kolegy: do Kazami se kvůli ní přihlašovat nemusí. Vytvoříte ji v **Kontroly → Stavové stránky**, vyberete kontroly a dáte jim srozumitelné názvy.

Stránka ukazuje, co právě funguje, dostupnost po dnech a výpadky za 30 dní. **Neukazuje** adresy, příčiny výpadků, projekty ani hostitele. Obnovuje se sama jednou za minutu.

Adresa stránky je `/status/` a název, který jste zadali. Skrytá stránka se neotevře ani přes odkaz. Tyto stránky vytvářejí správci organizace.

> **Důležité.** Stránku poskytuje samotný hub. Když nefunguje hub, neotevře se ani ona, proto mějte hub mimo to, co hlídá.

## Úplné vypnutí kontrol

Pokud kontroly nepotřebujete, vlastník hubu je vypne v **Nastavení → Data a zálohy → Funkce**, a to pro všechny organizace najednou. Pak:

- hub ani agenti se na adresy už nedotazují;
- zmizí sekce **Kontroly**, hotová pravidla i výsledky v hledání;
- otevřené alerty kontrol se zavřou bez zprávy o vyřešení: jestli adresa odpovídá, nikdo neví;
- stavová stránka oznámí, že je vypnutá.

Nastavení kontrol a stránek i historie zůstanou. Když kontroly znovu zapnete, bude v grafech za tuto dobu mezera.

## Když kontrola nefunguje

| Co hlásí | Co dělat |
| --- | --- |
| **Tuto adresu není dovoleno kontrolovat** | Adresa je v privátní síti, ke které server není připojený. Povolte ji v `KAZAMI_CHECKS_ALLOW` |
| **Systém nedovoluje ping** | Spusťte na serveru `sysctl -w net.ipv4.ping_group_range="0 2147483647"` |
| **Agent potřebuje aktualizovat** | Kontroly vyžadují agenta nové verze, viz [aktualizace](install) |
| **Certifikát podepsala neznámá autorita** | U vlastního certifikátu zapněte **Neověřovat, kdo certifikát podepsal** |
