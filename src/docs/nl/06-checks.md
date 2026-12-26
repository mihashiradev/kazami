---
title: Checks en de statuspagina
description: Hoe je bewaakt of sites en poorten antwoorden, en hoe je dat aan klanten laat zien.
---

## Wat checks doen

Een check controleert een adres elke halve minuut en merkt het als er geen antwoord meer komt. Het onderdeel **Checks** toont alle adressen bij elkaar: de status, de afgelopen 30 dagen, de responstijd en hoelang het certificaat nog geldig is.

| Soort | Wat er wordt gecontroleerd | Voorbeeld van een adres |
| --- | --- | --- |
| **Site** | De pagina antwoordt met een goede code en bevat de tekst die je verwacht | `https://shop.example.com` |
| **Poort** | Er kan verbinding met de poort worden gemaakt | `mail.example.com:993` |
| **Ping** | Het adres antwoordt op ping | `10.0.0.1` |
| **DNS** | Er is een record met de verwachte waarde | `shop.example.com` |

![Het onderdeel “Checks”](checks.jpg)

## Een check toevoegen

1. Klik op **Checks → Check toevoegen**, kies de soort en vul het adres in.
2. Klik op **Testen**: de hub controleert het adres meteen en toont het resultaat.
3. Klik op **Toevoegen**. De rest kun je laten zoals het is.

Voor een site zijn de codes van 200 tot en met 399 goed. Andere codes en een tekst die op de pagina moet staan, stel je in bij **Meer**. De verbinding met een poort kan versleuteld zijn, dan houdt Kazami ook het certificaat in de gaten.

Eén mislukte poging zegt nog niets: na twee seconden wordt het adres opnieuw gecontroleerd en pas de tweede mislukking op rij telt als storing.

> **Tip.** Checks worden toegevoegd door beheerders van een project en van de organisatie. Iedereen die de hosts van het project mag zien, ziet ook de checks.

## Wie controleert

- **De hub** ziet wat bezoekers zien, als hij op een andere server draait.
- **Een host** is de agent op jouw server. Die ziet de adressen van zijn eigen netwerk: een beheerpaneel, een database, een router. Je hoeft ze niet naar buiten open te zetten.

De agent controleert adressen op het internet, op zijn eigen server en in de netwerken waar de server op is aangesloten. Andere privénetwerken staat de eigenaar van de server toe met de variabele `KAZAMI_CHECKS_ALLOW`, bijvoorbeeld `10.0.5.0/24,10.0.7.3`. De waarde `off` verbiedt checks vanaf deze server helemaal. Op de server met de hub voeg je deze regel toe aan `/opt/kazami/.env` en voer je daar `docker compose up -d` uit.

Zwijgt de agent, dan toont de check **geen gegevens** en geen storing: misschien is er met de site niets aan de hand. Voor de zwijgende host is er een eigen alert.

## De pagina van een check

- **Beschikbaarheid** en **Responstijd** over de gekozen periode. De stippellijn is dezelfde tijd gisteren.
- **Opbouw van de responstijd** bij een site: DNS, verbinding, TLS, wachten en download. Zo zie je wat traag is, het netwerk of het programma zelf.
- **Beschikbaarheid per dag** over 90 dagen. Het percentage gaat over de checks die zijn uitgevoerd. Dagen op pauze en dagen zonder gegevens tellen niet mee.
- **Wanneer onbereikbaar**: de oorzaak, het begin en de duur van elke storing.

Klik op **Pauzeren** zolang je onderhoud doet: de check bederft dan de statistieken niet en stuurt geen alerts.

## Alerts

Elke organisatie heeft al twee regels: **Adres antwoordt niet** en **Certificaat verloopt binnenkort**. De eerste meldt een storing binnen een minuut. De tweede waarschuwt twee weken van tevoren, en bij een certificaat met een korte looptijd als er nog een kwart van over is. Je kunt ze wijzigen zoals [de andere regels](alerts).

De cijfers van checks zijn gewone metrics, je kunt ze dus op een dashboard zetten:

| Metric | Wat het betekent |
| --- | --- |
| `probe_success` | 1: het adres antwoordt, 0: het antwoordt niet |
| `probe_duration_seconds` | Hoelang het antwoord duurde |
| `probe_http_duration_seconds` | Hetzelfde in delen, het label `phase` |
| `probe_http_status_code` | De responscode |
| `probe_ssl_earliest_cert_expiry` | Wanneer het certificaat verloopt |

Elke metric heeft de labels `check` (de naam), `target` (het adres), `kind`, `from` (wie controleert) en `project`.

## De statuspagina

Dit is een openbare pagina voor klanten en collega’s: ze hoeven niet bij Kazami in te loggen. Je maakt die aan bij **Checks → Statuspagina’s**. Kies checks en geef ze duidelijke namen.

De pagina toont wat er nu werkt, de beschikbaarheid per dag en de storingen van 30 dagen. Adressen, oorzaken van storingen, projecten en hosts staan er **niet** op. De pagina ververst vanzelf één keer per minuut.

Het adres van de pagina is `/status/` met de naam die je hebt ingesteld. Een verborgen pagina opent ook met de link niet. Statuspagina’s worden aangemaakt door beheerders van de organisatie.

> **Belangrijk.** De hub levert de pagina zelf. Ligt de hub plat, dan opent de pagina ook niet. Draai de hub dus los van wat hij bewaakt.

## Checks helemaal uitschakelen

Heb je geen checks nodig, dan schakelt de eigenaar van de hub ze uit bij **Instellingen → Gegevens en back-ups → Functies**, voor alle organisaties tegelijk. Daarna:

- controleren de hub en de agents geen adressen meer;
- zijn het onderdeel **Checks**, de kant-en-klare regels en de zoekresultaten verdwenen;
- worden open alerts van checks gesloten zonder bericht dat het is opgelost: niemand weet of het adres antwoordt;
- meldt de statuspagina dat die is uitgeschakeld.

De instellingen van checks en pagina’s en de historie blijven bewaard. Schakel je checks weer in, dan hebben de grafieken voor die tijd een gat.

## Als een check niet werkt

| Wat er staat | Wat te doen |
| --- | --- |
| **Dit adres mag niet worden gecontroleerd** | Het adres ligt in een privénetwerk waar de server niet op is aangesloten. Sta het toe in `KAZAMI_CHECKS_ALLOW` |
| **Het systeem staat ping niet toe** | Voer op de server `sysctl -w net.ipv4.ping_group_range="0 2147483647"` uit |
| **De agent moet worden bijgewerkt** | Voor checks is een agent van de nieuwe versie nodig, zie [bijwerken](install) |
| **Het certificaat is ondertekend door een onbekende instantie** | Schakel voor je eigen certificaat **Niet controleren wie het certificaat heeft ondertekend** in |
