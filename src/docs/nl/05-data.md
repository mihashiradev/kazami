---
title: Metrics, logs, traces en dashboards
description: Waar je je gegevens vindt, hoe je logs filtert, een traag request onderzoekt en een dashboard maakt.
---

## Metrics

Het tabblad **Metrics** bij **Dashboards** is een verkenner voor alle metrics die de hub ontvangt. Query’s schrijf je in PromQL, de querytaal van Prometheus. Tijdens het typen stelt de editor namen van metrics en labels voor.

Ken je PromQL niet? Begin dan met de catalogus links: kies een metric en Kazami maakt de query voor je. Je kunt die ook zonder PromQL wijzigen: de knop **Querybouwer** in de queryregel opent de velden Metric, Voorwaarden, Functie en Combineren. De velden en de tekst zijn gekoppeld: wijzig je het een, dan verandert het ander mee. Een query die te ingewikkeld is voor de querybouwer, blijft tekst.

## Logs

**Logs** verzamelt logregels van hosts, containers en OTLP-bronnen.

![Zoeken in logs](logs.jpg)

- **Niveaus**: fouten, waarschuwingen, info en debug. Meestal begin je bij de fouten.
- **Filters** links: hosts, containers en bronnen. Het getal ernaast is het aantal regels dat voldoet.
- Het **histogram** bovenaan laat zien wanneer er pieken in de logs waren. Selecteer een deel om alleen in dat tijdvak te zoeken.
- Klik op een regel om rechts de velden en de omliggende regels te openen.

### Hoe je zoekt

Er wordt op hele woorden gezocht. Een regel moet alle woorden uit de query bevatten.

| Query | Wat je vindt |
| --- | --- |
| `timeout db` | Regels met beide woorden |
| `"connection reset"` | Precies deze woordgroep |
| `time*` | Woorden die met time beginnen |
| `*eout` | Een deel van een woord, op elke plek. Dit is trager, kies dus een kortere periode |
| `-healthcheck` | Regels zonder dit woord |
| `host:db-01,db-02 level:error` | Filters: `host`, `level`, `project`, `type`, `name`. Een minteken ervoor sluit uit |
| `trace_id:4bf92f…` | Alle regels van één request |
| `status:>=500 took:>1.5s` | Regels waarin een veld groter of kleiner is: `>`, `>=`, `<`, `<=`. Eenheden `ms`, `s`, `KB` en `MB` worden herkend |
| `path:=/cart` | Het veld heeft precies deze waarde. `path:*` betekent dat het veld er is |
| `/time.?out/` | Een reguliere expressie, ook traag |

Bij gewone woorden maken hoofdletters niet uit: `timeout`, `Timeout` en `TIMEOUT` zijn hetzelfde. Een woord als `PaymentError` typ je precies zoals het in het log staat.

### Hoe je regels telt

De schakelaar **Telling** naast het zoekveld toont getallen in plaats van regels: hoeveel het er zijn, wie de meeste heeft en hoe het aantal veranderde. Kies wat je wilt **tonen**, op welk veld je wilt **splitsen** en de **periode**. Je kunt dit ook in het zoekveld na een `|` schrijven en op Enter drukken:

```text
level:error | count by name
status:>=500 | top 10 path
name:api | p95(duration_ms) by path every 5m
```

| Stap | Wat die doet |
| --- | --- |
| `count` | Het aantal regels. `count(field)` telt alleen regels die het veld hebben |
| `uniq(field)` | Het aantal verschillende waarden |
| `sum`, `avg`, `min`, `max` | De som, het gemiddelde, het minimum en het maximum van de getallen in een veld |
| `p50` … `p99` | Percentielen: `p95(duration)` is de waarde waar 95% van de regels niet boven komt |
| `by field, field` | Splitst op velden, maximaal vier tegelijk |
| `every 5m` | Toont het verloop: `30s`, `5m`, `1h`, `1d` of `auto` |
| `top 10 field` | De tien meest voorkomende waarden |
| `sort by count asc`, `limit 20` | De volgorde en het aantal rijen in het resultaat |

Het resultaat is een getal, staven, een tabel of lijnen in de tijd. Klik op een rij of een staaf om de logs met die voorwaarde te openen.

Tellen over alle logs van een lange periode duurt tot een halve minuut. Met een filter op container, host of niveau gaat het vele malen sneller.

### Wat je met een telling kunt doen

De knop **Opslaan** naast het zoekveld maakt van een query iets wat zonder jou werkt:

- **Query** open je later met de filters erbij vanuit de lijst **Opgeslagen**. Jij alleen ziet hem, of de mensen van een project, of de hele organisatie.
- **Dashboardwidget** is dezelfde telling naast je grafieken. Er wordt geteld over de periode van het dashboard.
- **Alert** waarschuwt je als het getal een drempel passeert: “p95 is hoger dan 2 seconden”, “meer dan 100 fouten in 5 minuten”.
- **Metric** laat de hub nieuwe regels meteen bij de ontvangst tellen en bewaart de getallen als gewone metric van het project.

Een metric blijft langer bewaard dan de logs zelf en de grafiek opent meteen, ook over een maand. Het aantal regels en de som worden een teller: `increase(log_errors_total[5m])` toont de toename. De andere functies geven één waarde per minuut. Een metric begint op het moment dat je hem aanmaakt, oude regels komen er niet in. Een project kan maximaal 20 van zulke metrics hebben, elk met maximaal 1000 reeksen: splits dus niet op velden als `request_id`. Om metrics te maken heb je het recht nodig om metrics en logs te bewerken.

Met het downloadpictogram boven het resultaat sla je het op als CSV of JSON.

### Velden in regels

Velden uit JSON en uit `key=value`-paren leest Kazami vanzelf. Je kunt er meteen op zoeken en tellen, ook in oude regels. Alle velden staan in de details van een regel: het trechterpictogram laat alleen regels met dezelfde waarde over, het somteken telt de regels op dat veld.

Is een regel gewone tekst, leg dan één keer uit wat waar staat:

1. Open de regel en klik op **Velden uit de regel**.
2. Klik op een woord of selecteer met de muis een deel van de regel en geef het een naam: `ip`, `path`, `status`.
3. Controleer de tabel eronder: die toont wat er in de regels ernaast wordt gevonden. Sla op.

Je krijgt een patroon zoals `<ip> - "<method> <path>" <status>`. Het geldt voor alle regels van deze container, dit bestand of deze service in het project. Voor standaardregels van nginx, Postgres en MySQL is er een kant-en-klaar patroon: Kazami stelt het in hetzelfde venster voor. Om patronen te maken heb je het recht nodig om metrics en logs te bewerken.

### Welke logs worden verzameld

Een agent stuurt de logs van containers en het systeemlogboek van de server vanaf het moment dat hij verbinding maakte. Allebei kun je op de pagina van de host uitschakelen: **Logs → Instellen**. Daar kies je ook [bestanden met logs](hosts#logs-uit-bestanden). Eén container sla je over met het label `kazami.logs=false`.

Programma’s zonder agent sturen logs via OTLP, met een sleutel uit **Bronnen**.

Heeft de hub minder dan 1 GB vrije schijfruimte, dan neemt hij geen logs en traces meer aan, maar metrics nog wel. De agents bewaren hun regels en sturen ze zodra er weer ruimte is.

> **Tip.** Fouten in logs van het afgelopen uur zie je meteen op het overzicht. Klik op het getal en dit onderdeel opent met het juiste filter.

## Traces

Een **trace** is de weg van één request door je programma’s. Hij bestaat uit stappen, die **spans** heten: het request aannemen, de database bevragen, een andere service aanroepen. Aan een trace zie je welke stap traag was of mislukte.

Traces komen van programma’s met OpenTelemetry. Hoe je die aansluit, lees je in [Gegevensbronnen](sources#traces). Zijn traces op de hub uitgeschakeld, dan staat het onderdeel niet in het menu.

### Een request vinden

De kaart bovenaan toont requests in de tijd: hoe hoger een vakje, hoe langer ze duurden, en hoe donkerder, hoe meer het er waren. In rode vakjes zitten fouten. Sleep over de kaart en de lijst beperkt zich tot die tijd en duur.

- **Requests** is alleen het begin van het werk in elk programma. **Alle spans** voegt de stappen daarbinnen toe: query’s naar een database, aanroepen van andere services.
- **Traagste** zet de langste bovenaan.
- **Bewerkingen** is een samenvatting: hoe vaak elke bewerking is uitgevoerd, het aandeel fouten en de responstijd.

| Zoekopdracht | Wat je vindt |
| --- | --- |
| `orders` | Bewerkingen met dit woord in de naam |
| `http.route:/cart` | Een waarde van een attribuut. `*` aan het eind staat voor elk vervolg, `db.query.text:*` betekent dat het attribuut er is |
| `duration:>500ms` | Spans die langer dan een halve seconde duren |
| `http.response.status_code:>=500` | Responses met code 500 en hoger |
| `status:error -service:auth` | Met een fout, maar niet in de service auth |

### Een trace lezen

Elke rij is een stap, de balk toont wanneer die begon en hoelang die duurde. Onderliggende stappen springen in naar rechts, de kleur is de service. De balk **Eigen werk** laat zien waar de tijd aan opging: wachten op andere services zit er niet in.

Klik op een stap om de fout, de tekst van de databasequery en alle attributen te zien. De knop **Naar fout** brengt je naar de eerste mislukte stap. Sleep over de schaal bovenaan om op een deel van het request in te zoomen.

Ging een request door een project waar je geen toegang toe hebt, dan zie je de stappen daarvan niet en staat er op die plek een markering.

### Van een trace naar logs en terug

Onder de stappen staan de logregels van dit request, als het programma er `trace_id` in schrijft. OpenTelemetry doet dat zelf als ook de logs erdoorheen gaan. Bij **Logs** heeft zo’n regel de knop **Trace**.

Sleep op de pagina van een service over een deel van een grafiek en klik op **Traces** om de requests van die tijd te openen.

## Dashboards

Een dashboard is je eigen pagina met grafieken voor een bepaald doel: “Postgres op db-01”, “Verkoop in productie”.

1. **Dashboards → Nieuw dashboard**, vul daarna een naam en tags in.
2. **Widget toevoegen**: grafiek, getal, meter, tabel, balken, logs of tekst.
3. Kies een standaardmetric voor de widget, schrijf PromQL of tel logregels. Labels en eenheden worden vanzelf ingesteld.

Met het sterretje voeg je een dashboard toe aan **Favorieten**. Het verschijnt dan in het menu links.

### Kant-en-klare dashboards

Elke organisatie heeft al drie dashboards op basis van de gegevens van agents: **Alle hosts**, **Host** en **Containers**. Je kunt ze wijzigen of verwijderen; wat je verwijdert, komt niet terug. In de wizard voor de eerste configuratie en in het formulier voor een nieuwe organisatie kun je ze weglaten.

### Groepen widgets

De widget **Kop** is de titel van een groep, over de volle breedte, met de andere widgets eronder. Handig als er veel widgets zijn.

### Een host kiezen boven een dashboard

Voeg bij **Eigenschappen en variabelen** een variabele toe, bijvoorbeeld **Host**. Boven het dashboard verschijnt een lijst. Query’s van widgets gebruiken de variabele als `host=~"$host"`, tellingen in logs als `host:$host`. De gekozen waarde komt in het adres van de pagina, zodat je de link naar een collega kunt sturen.

Je kunt ook op elk ander label kiezen. Neem **Waarden van een label**, vul het label in, bijvoorbeeld `instance`, en de metric waarin wordt gezocht: `node_uname_info`. In de voorwaarden van de metric kun je de variabelen erboven gebruiken: `node_uname_info{job="$job"}` biedt alleen de machines van de gekozen `job` aan.

Twee variabelen zijn er altijd: `$window` is een passend venster voor `rate` en `$range` is de hele periode op het scherm.

### Wie een dashboard ziet

Een dashboard zonder project is zichtbaar voor iedereen die in de organisatie dashboards mag zien. Kies je een **Project**, dan zien alleen mensen met toegang tot dat project het. De gegevens in widgets zijn altijd beperkt tot de rechten van wie kijkt. Twee mensen kunnen op hetzelfde dashboard dus verschillende hosts zien.

### Een dashboard naar een andere hub verplaatsen

**Bestand downloaden** in het menu van een dashboard slaat het op als JSON. **Alles downloaden** in de lijst slaat alle dashboards op die je kunt zien. Het bestand bevat geen auteurs en geen gegevens, alleen hoe het dashboard is opgebouwd.

**Importeren** in de lijst van dashboards leest zo’n bestand in. Je kunt het ook op de pagina slepen of de tekst plakken. Voordat er iets wordt opgeslagen, zie je hoe het dashboard er met jouw gegevens uitziet en wat hier niet is gevonden:

- **Een project, host, container, service of logbron.** Kies een eigen, toon alles of laat de naam uit het bestand staan: de widget gaat werken zodra er zo’n host verschijnt.
- **Een metric zonder gegevens.** De widget blijft staan en toont de gegevens zodra ze binnenkomen.
- **Een type widget of een veld dat deze versie niet kent.** Het bestand wordt geweigerd en je ziet waarom. Meestal helpt het om de hub bij te werken.

Is er al een dashboard met deze naam, dan kun je het vervangen. Het project en de favorieten blijven zoals ze zijn en het auditlog laat zien wat er is gewijzigd.

### Een dashboard uit Grafana overnemen

**Importeren** herkent een bestand uit Grafana vanzelf, in het oude en het nieuwe formaat. Exporteer het dashboard in Grafana als JSON of neem een bestand van grafana.com. De hub maakt zelf nooit verbinding met grafana.com.

Voordat er iets wordt opgeslagen, zie je per paneel wat ermee is gebeurd: volledig geïmporteerd, gedeeltelijk of weggelaten, en waarom.

| In Grafana | In Kazami |
| --- | --- |
| Time series, Graph | Grafiek |
| Stat, Gauge, Bar gauge, Pie chart, Table | Getal, meter, balken, ring, tabel |
| State timeline, Status history | Statusraster |
| Text | Tekst zonder HTML |
| Rijen en tabbladen | Koppen |
| Variabelen uit `label_values` en `query_result` | Variabelen **Waarden van een label** |
| `$__rate_interval`, `$__interval`, `$__range` | `$window` en `$range` |

- **Niet geïmporteerd:** panelen van Loki, SQL en andere bronnen, heatmaps, plug-ins, transformaties, herhaalde panelen, annotaties en alerts.
- **In een lijst boven het dashboard** kies je één waarde of alle, niet een paar.
- **Meer dan 60 widgets** passen niet op een dashboard. Een groot dashboard wordt daarom langs zijn eigen groepen in meerdere gesplitst.
- **Metrics.** Een dashboard toont wat Kazami heeft. Een dashboard voor `node_exporter` heeft bijvoorbeeld de metrics `node_*` nodig, terwijl de Kazami-agent `host_*` schrijft. Voordat je opslaat, zie je welke metrics ontbreken en waar ze vandaan komen. Je sluit ze aan bij **Instellingen → Gegevensbronnen**.

### Dashboards in Git bewaren

De API doet hetzelfde. Maak bij **Instellingen → API-tokens** een token aan met het recht om dashboards te wijzigen.

```bash
API=https://kazami.example.com/api/v1/orgs/acme/dashboards
AUTH='Authorization: Bearer kz_api_…'

# Downloaden
curl -s -H "$AUTH" $API/export > dashboards.json

# Bekijken wat er zou gebeuren: er wordt niets opgeslagen
jq '{file: ., dryRun: true}' dashboards.json |
  curl -s -H "$AUTH" -H 'Content-Type: application/json' -d @- $API/import > plan.json

# Bestaande vervangen, de rest toevoegen
jq --slurpfile plan plan.json '{file: ., to: [$plan[0].dashboards[].same | if . then {replace: .id, version} else {} end]}' dashboards.json |
  curl -s -H "$AUTH" -H 'Content-Type: application/json' -d @- $API/import
```

In het antwoord op zo’n proefrun staat in `missing` wat hier niet is gevonden en in `known` waaruit je kunt kiezen. Vervangingen schrijf je in `names`: `{"host": {"db-01": "pg-1"}}`, of `"all"` om alles te tonen.

### Als twee mensen een dashboard bewerken

Wijzigingen worden meteen opgeslagen. Was een collega je voor, dan wordt jouw laatste wijziging niet opgeslagen: Kazami toont de nieuwste versie en laat je dat weten. Voer je wijziging daarin opnieuw door.

## Zoeken in heel Kazami

<kbd>Ctrl</kbd> <kbd>K</kbd> (<kbd>⌘</kbd> <kbd>K</kbd> op een Mac) vindt hosts, services, containers, alerts, dashboards, bronnen, projecten, mensen, onderdelen van de instellingen en artikelen uit de documentatie. Zoek op een deel van de naam, een IP-adres, het image van een container of een tag. In de resultaten staat alleen waar je toegang toe hebt.
