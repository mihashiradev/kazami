---
title: Alerts en meldingen
description: Hoe regels werken, wat je doet als er een alert afgaat en waar meldingen naartoe gaan.
---

## Hoe alerts werken

Een **alertregel** is een voorwaarde voor een metric of voor logs, bijvoorbeeld “de schijf is langer dan 5 minuten meer dan 90% vol” of “in de logs staat `database connection failed`”. De hub controleert de regels voortdurend.

| Status | Wat het betekent |
| --- | --- |
| **Wachtend** | Aan de voorwaarde is voldaan, maar nog niet lang genoeg. Er wordt geen melding verstuurd. |
| **Afgegaan** | De voorwaarde houdt aan, er is een melding verstuurd. |
| **Bevestigd** | Iemand heeft de alert opgepakt. Alle anderen zien wie. |
| **Gedempt** | Meldingen voor deze alert zijn tijdelijk uitgezet. |

Wordt niet meer aan de voorwaarde voldaan, dan sluit de alert vanzelf en krijg je de melding “Opgelost”.

![Alerts](alerts.jpg)

## Wat je doet als er een alert afgaat

1. Open de alert: je ziet de grafiek van de metric of de logregel, de host en wanneer de alert eerder is afgegaan.
2. Klik op **Bevestigen**, dan weten je collega’s dat er al iemand mee bezig is.
3. Los het probleem op. Duurt dat even, kies dan **Dempen** voor een uur of tot de ochtend, zodat meldingen je niet storen.

> **Belangrijk.** Dempen zet alleen de meldingen uit. In de interface blijft de alert staan tot het probleem weg is.

## Kant-en-klare regels

Elke organisatie begint met negen regels: een host zwijgt, een schijf is meer dan 90% vol, een schijf of array is defect, het geheugen van een container raakt vol, een container herstart steeds, een healthcheck mislukt, een programma geeft geen metrics, een [adres](checks) antwoordt niet, een certificaat verloopt binnenkort. Je kunt ze allemaal wijzigen, uitschakelen of verwijderen. Zolang er geen kanalen zijn, zie je alerts alleen in Kazami.

In een organisatie die met een oudere versie is aangemaakt, kan de regel voor schijven ontbreken. Voeg hem zelf toe: kies in een nieuwe regel het sjabloon **Schijfgezondheid**.

Onderaan de lijst staan de controles van de hub zelf: ruimte op zijn schijf, de opslag van gegevens, kanalen die niets bezorgen en regels met fouten. Uitschakelen kan niet, dempen wel.

## Regels

**Alerts → Regels → Nieuwe regel**. Kies een metric en een drempel of schrijf een PromQL-expressie. Stel daarna in:

- **Welke gegevens controleren**: van de hele organisatie of van één project. De regels van een project kunnen ook de beheerders van dat project wijzigen;
- **Ernst**: kritiek, waarschuwing of info;
- **Gedurende minstens**: hoelang de voorwaarde moet aanhouden voordat de alert afgaat;
- **Tekst van de melding**: je kunt `{{host}}`, `{{value}}` en elk ander label gebruiken.

De editor laat meteen zien of de regel op de gegevens van de afgelopen uren zou zijn afgegaan.

## Alerts op logs

Kies in een nieuwe regel **Wat controleren → Woorden in logs** en voeg woorden of zinsdelen toe. De alert gaat af zodra er een logregel met minstens één daarvan binnenkomt. Hoofdletters maken niet uit.

| Wat je schrijft | Wat het vindt |
| --- | --- |
| `connection reset` | Regels met dit zinsdeel |
| `5**` | 500, 502, 503 en andere getallen van drie cijfers die met 5 beginnen, maar niet 5432 en niet 512ms |
| `user * not found` | Een willekeurig woord op de plek van het losse sterretje |

- **Behalve logregels met**: woorden waardoor een regel niet meetelt.
- **Hoeveel logregels en binnen welke tijd**: bijvoorbeeld 10 regels in 5 minuten, als één fout nog geen probleem is.
- **Niveau, containers, services, hosts**: waar er wordt gezocht. Leeg betekent overal.

De regels van elke container en service worden apart geteld en elk krijgt een eigen alert. Die sluit vanzelf als er binnen de gekozen tijd minder regels zijn dan de drempel. De alertregel ziet alleen nieuwe logregels; ernaast zie je wat de afgelopen uren zouden opleveren.

In de melding staan de logregel zelf en een link. Die opent de logs op deze plek, met de regels eromheen.

> **Belangrijk.** De logregel gaat ongewijzigd naar het kanaal. Kunnen er in je logs wachtwoorden of persoonsgegevens staan, kies de woorden en kanalen dan met zorg.

### Alert op een telling

Gaat het om een getal en niet om woorden, kies dan **Wat controleren → Telling** en schrijf een query met één functie, net als bij **Logs**:

```text
level:error | count by name
name:api | p95(duration_ms) by path
```

De hub herhaalt de telling elke 30 seconden over de gekozen tijd, bijvoorbeeld de afgelopen 5 minuten, en vergelijkt de uitkomst met de drempel. Met `by` krijgt elke groep een eigen alert. Waarden met een eenheid, zoals `1.5s` en `2KB`, worden vergeleken in seconden en bytes: voor “langer dan 200 ms” is de drempel 0.2. Getallen zonder eenheid, zoals `duration_ms=200`, worden vergeleken zoals ze zijn: de drempel is 200. De link in de melding opent deze telling voor dezelfde tijd.

## Meldingen

Op het tabblad **Meldingen** bij **Alerts** bepaal je waar alerts naartoe gaan en wie ze krijgt.

- **Kanalen**: Telegram, Slack, Discord, Microsoft Teams, Mattermost, Matrix, ntfy, Gotify, Pushover, e-mail, webhook, PagerDuty en incident.io. Elk kanaal heeft een eigen taal voor de berichten. De knop **Testen** verstuurt een testbericht.
- **Routes** bepalen welke alert naar welk kanaal gaat: bijvoorbeeld kritieke uit Production naar de Telegram van wie dienst heeft, de rest naar een gedeelde Slack. Een alert loopt van boven naar beneden en gaat naar de eerste route die past. Past er geen, dan neemt hij de route **Standaard**.
- **Log**: wat er is verstuurd, waarheen en wanneer, over de afgelopen 30 dagen.

> **Belangrijk.** Een nieuw kanaal krijgt niets zolang je het niet aan minstens één route toevoegt.

Vergelijkbare alerts komen in één bericht. Zolang een alert niet is opgelost en niemand hem heeft bevestigd, stuurt de route herinneringen.

Reageert een kanaal niet, dan blijft de hub het 40 minuten proberen. Een kanaal dat niet werkt, zie je bij **Meldingen** en het wordt zelf een alert.

### Telegram

1. Maak een bot aan bij @BotFather en kopieer het token.
2. Voeg de bot toe aan een groep of maak hem beheerder van een kanaal.
3. Vul in het meldingskanaal het token en de chat in: `@channel_name` of een nummer zoals `-1001234567890`.

### Andere berichtendiensten

| Kanaal | Wat je nodig hebt |
| --- | --- |
| Slack, Discord, Mattermost | Het adres van een inkomende webhook uit de instellingen van het kanaal |
| Microsoft Teams | Een adres uit Workflows: het sjabloon “Send webhook alerts to a channel” |
| Matrix | Het adres van de server, de ID van de ruimte, zoals `!abc:example.com`, en het token van een bot. Nodig de bot eerst in de ruimte uit |
| ntfy | Het adres van de server en een topic. Op het openbare ntfy.sh kan iedereen die de naam van een topic kent het lezen, kies dus een lange naam |
| Gotify | Het adres van de server en het token van een applicatie |
| Pushover | De sleutel van een gebruiker of groep en het token van een applicatie |

In ntfy, Gotify en Pushover krijgen kritieke alerts een hoge prioriteit.

### Webhook

De hub stuurt voor elke alert een `POST` met JSON. Is er een geheim ingesteld, dan bevat de header `X-Kazami-Signature` de waarde `t=<time>,v1=<signature>`: een HMAC-SHA256 van de tekst `<time>.<body>`. Bij alerts op logs staan in `alert.line` de logregel zelf, de tijd en de bron.

### Als de hub zelf uitvalt

De hub verstuurt alle alerts en kan dus niet melden dat hij zelf is uitgevallen. Dat doet een agent op een andere server, een of twee zijn genoeg.

Dit stel je in met de wizard **Hosts → Host toevoegen**: zet **Als de hub uitvalt** aan en vink bestaande kanalen aan, of vul een ander adres in. De sleutels van de kanalen komen in de opdracht te staan. Daarom kan alleen iemand die kanalen mag wijzigen ze doorgeven, en het auditlog legt het vast. E-mail werkt hier niet: een agent heeft geen mailserver. Wijzig je later een kanaal, maak de opdracht dan opnieuw.

Draait de agent al, voeg dan deze variabelen toe aan de opdracht waarmee je hem start.

```bash
-e KAZAMI_WATCH_TELEGRAM_TOKEN=123456:AA... \
-e KAZAMI_WATCH_TELEGRAM_CHAT=-1001234567890 \
-e KAZAMI_WATCH_LANG=nl \
```

| Variabele | Betekenis |
| --- | --- |
| `KAZAMI_WATCH_TELEGRAM_TOKEN`, `KAZAMI_WATCH_TELEGRAM_CHAT` | Het token van een bot en de chat, dezelfde als in een Telegram-kanaal |
| `KAZAMI_WATCH_WEBHOOK` | Een adres voor een `POST` met JSON, in dezelfde vorm als de hub verstuurt. In plaats van Telegram of ernaast |
| `KAZAMI_WATCH_CHANNELS` | Kanalen van de hub in één woord, de wizard maakt het |
| `KAZAMI_WATCH_AFTER` | Hoelang de hub stil moet zijn, standaard `3m` |
| `KAZAMI_WATCH_LANG` | Taal van de berichten, bijvoorbeeld `nl`; standaard `en` |

Controleer of berichten aankomen:

```bash
docker exec kazami-agent kazami-agent watch-test
```

De agent vraagt de hub elke 20 seconden of hij werkt en schrijft één keer als de hub stilvalt en één keer als hij terug is. Twee agents sturen twee berichten, maar als de ene zijn eigen verbinding verliest, ziet de andere de hub nog steeds. Wat je op de server met de hand instelt, blijft daar, de hub weet er niets van.

> **Belangrijk.** Een agent op dezelfde server als de hub valt samen met de hub uit. In Kubernetes werkt dit niet: gebruik een agent op een server buiten het cluster.

## Berichten aan jou

**Profiel → Mijn meldingen**: e-mail, berichten in Telegram en meldingen op je scherm die alleen jij krijgt. Standaard staan ze uit.

- Klik voor Telegram op **Koppelen**, open de bot en druk op Start. De organisatie moet een ingeschakeld Telegram-kanaal hebben.
- **In deze browser**: meldingen op je scherm, ook als Kazami gesloten is. Je schakelt ze op elk apparaat apart in.
- **Alleen mijn projecten** laat alerts weg van projecten waar je niet in het team zit.
- **Stille uren**: in die tijd komen alleen kritieke alerts binnen, de andere wachten tot het einde ervan.

### Op je telefoon

Open Kazami op je telefoon en schakel **Profiel → Mijn meldingen → In deze browser** in. De knop **Testen** verstuurt een testbericht. Kies op een iPhone of iPad eerst **Deel → Zet op beginscherm** en open Kazami daarvandaan: anders staat iOS geen meldingen toe. iOS 16.4 of nieuwer is nodig.

Tik op een melding om de alert te openen. Log je op een apparaat uit bij Kazami, dan stoppen ook de meldingen daar.

> **Belangrijk.** De hub heeft HTTPS met een gewoon certificaat nodig: met `--tls-self-signed` schakelen browsers geen meldingen in. De meldingen worden bezorgd door diensten van Google, Apple en Mozilla, dus de hub moet het internet op kunnen. De tekst is versleuteld, alleen jouw apparaat kan die lezen.
