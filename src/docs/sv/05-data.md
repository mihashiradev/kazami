---
title: Mätvärden, loggar, spårningar och dashboards
description: Var dina data finns, hur du filtrerar loggar, undersöker ett långsamt anrop och bygger en dashboard.
---

## Mätvärden

Fliken **Mätvärden** under **Dashboards** är en utforskare för alla mätvärden som hubben tar emot. Frågorna skrivs i PromQL, frågespråket från Prometheus. Redigeraren föreslår namn på mätvärden och etiketter medan du skriver.

Kan du inte PromQL? Börja med katalogen till vänster: välj ett mätvärde så bygger Kazami frågan åt dig. Du kan ändra den utan PromQL: knappen **Byggare** på frågeraden öppnar fälten Mätvärde, Villkor, Funktion och Slå ihop. Fälten och texten hänger ihop: ändrar du det ena följer det andra med. En fråga som är för avancerad för byggaren förblir text.

## Loggar

**Loggar** samlar loggrader från värdar, containrar och OTLP-källor.

![Sökning i loggar](logs.jpg)

- **Nivåer** – Fel, Varningar, Info, Debug. Oftast är det bäst att börja med felen.
- **Filtren** till vänster – värdar, containrar och källor. Talet bredvid visar hur många rader som matchar.
- **Histogrammet** högst upp visar när det kom flest rader. Markera ett intervall för att begränsa sökningen till den tiden.
- Klicka på en rad för att öppna dess fält och raderna runt omkring till höger.

### Så söker du

Sökningen letar efter hela ord. En rad måste innehålla alla ord i frågan.

| Fråga | Vad den hittar |
| --- | --- |
| `timeout db` | Rader med båda orden |
| `"connection reset"` | Exakt den frasen |
| `time*` | Ord som börjar på time |
| `*eout` | En del av ett ord var som helst. Det går långsammare, så välj en kortare period |
| `-healthcheck` | Rader utan det här ordet |
| `host:db-01,db-02 level:error` | Filter: `host`, `level`, `project`, `type`, `name`. Ett minus framför utesluter |
| `trace_id:4bf92f…` | Alla rader från ett anrop |
| `status:>=500 took:>1.5s` | Rader där ett fält är större eller mindre: `>`, `>=`, `<`, `<=`. Förstår `ms`, `s`, `KB`, `MB` |
| `path:=/cart` | Fältet har exakt det här värdet. `path:*` betyder att fältet finns |
| `/time.?out/` | Ett reguljärt uttryck, också långsamt |

Stora och små bokstäver spelar ingen roll för ord i vanlig form: `timeout`, `Timeout` och `TIMEOUT` är samma sak. Ett ord som `PaymentError` skriver du precis som det står i loggen.

### Så räknar du rader

Reglaget **Beräkning** bredvid sökningen visar tal i stället för rader: hur många de är, vem som har flest och hur antalet har ändrats. Välj vad du vill **visa**, vilket fält du vill **dela upp efter** och **period**. Du kan också skriva det i sökrutan efter ett `|` och trycka på Enter:

```text
level:error | count by name
status:>=500 | top 10 path
name:api | p95(duration_ms) by path every 5m
```

| Steg | Vad det gör |
| --- | --- |
| `count` | Antalet rader. `count(field)` tar bara med rader som har fältet |
| `uniq(field)` | Antalet olika värden |
| `sum`, `avg`, `min`, `max` | Summa, medelvärde, minimum och maximum av talen i ett fält |
| `p50` … `p99` | Percentiler: `p95(duration)` är värdet som 95 % av raderna inte överskrider |
| `by field, field` | Delar upp efter fält, högst fyra samtidigt |
| `every 5m` | Visar hur det har ändrats: `30s`, `5m`, `1h`, `1d` eller `auto` |
| `top 10 field` | De tio vanligaste värdena |
| `sort by count asc`, `limit 20` | Ordningen och antalet rader i resultatet |

Resultatet blir ett tal, staplar, en tabell eller linjer över tid. Klicka på en rad eller en stapel för att öppna själva loggarna med det villkoret.

En beräkning på alla loggar över en lång period tar upp till en halv minut. Med ett filter på container, värd eller nivå går den många gånger fortare.

### Vad du kan göra med en beräkning

Knappen **Spara** bredvid sökningen gör om frågan till något som arbetar åt dig:

- **Fråga** öppnas från listan **Sparat** tillsammans med sina filter. Den syns bara för dig, för alla i ett projekt eller för hela organisationen.
- **Dashboardwidget** är samma beräkning bredvid dina diagram. Den räknar över dashboardens period.
- **Larm** säger till när talet passerar en tröskel: ”p95 är över 2 sekunder”, ”fler än 100 fel på 5 minuter”.
- **Mätvärde** gör att hubben räknar nya rader när de kommer in och sparar talen som ett vanligt mätvärde i projektet.

Ett mätvärde finns kvar längre än själva loggarna, och dess diagram öppnas direkt även för en hel månad. Antalet rader och summan blir en räknare: `increase(log_errors_total[5m])` visar hur den växer. De andra funktionerna ger ett värde per minut. Mätvärdet börjar när du skapar det, gamla rader räknas inte med. Ett projekt kan ha högst 20 sådana mätvärden med högst 1 000 serier vardera: dela inte upp efter fält som `request_id`. För att skapa mätvärden behöver du behörighet att ändra mätvärden och loggar.

Nedladdningsikonen ovanför resultatet sparar det som CSV eller JSON.

### Fälten i raderna

Kazami läser själv ut fält från JSON och från par av typen `key=value`. Du kan söka på dem och räkna efter dem direkt, även i gamla rader. Raden visar alla sina fält när du öppnar den: tratten behåller rader med samma värde, summatecknet räknar rader efter fältet.

Om raden är vanlig text förklarar du en gång vad som står var:

1. Öppna raden och tryck på **Fält från raden**.
2. Klicka på ett ord eller markera en del av raden med musen och ge den ett namn: `ip`, `path`, `status`.
3. Titta i tabellen under: den visar vad som hittas i raderna intill. Spara.

Du får ett mönster som `<ip> - "<method> <path>" <status>`. Det gäller alla rader från samma container, fil eller tjänst i projektet. För vanliga rader från nginx, Postgres och MySQL finns ett färdigt mönster som Kazami föreslår i samma fönster. För att skapa mönster behöver du behörighet att ändra mätvärden och loggar.

### Vilka loggar som samlas in

En agent skickar containrarnas loggar och serverns systemjournal från det att den anslöts. Båda går att stänga av på värdens sida: **Loggar → Ställ in**. Där väljer du också [loggfiler](hosts#loggar-från-filer). Etiketten `kazami.logs=false` undantar en enskild container.

Program utan agent skickar loggar via OTLP med en nyckel från **Källor**.

När hubben har mindre än 1 GB ledigt diskutrymme slutar den ta emot loggar och spårningar men fortsätter att skriva mätvärden. Agenterna behåller sina rader och skickar dem när det finns plats.

> **Tips.** Fel i loggarna från den senaste timmen syns direkt på översikten. Klicka på talet för att öppna det här avsnittet med rätt filter.

## Spårningar

En **spårning** är ett anrops väg genom dina program. Den består av steg som kallas **spans**: ta emot anropet, fråga databasen, anropa en annan tjänst. Spårningen visar vilket steg som var långsamt eller misslyckades.

Spårningar kommer från program med OpenTelemetry. Hur du ansluter dem står i [Datakällor](sources#spårningar). Om spårningar är avstängda på hubben finns avsnittet inte i menyn.

### Hitta ett anrop

Kartan högst upp visar anropen över tid: ju högre upp en ruta ligger, desto längre tid tog de, ju mörkare den är, desto fler är de, och röda rutor har fel. Dra över kartan så begränsas listan till den tiden och den varaktigheten.

- **Anrop** är bara början på arbetet i varje program. **Alla spans** lägger till stegen inuti: frågor till en databas, anrop till andra tjänster.
- **Långsammast** visar de längsta först.
- **Operationer** är en sammanfattning: hur många gånger varje operation kördes, andelen fel och svarstiden.

| Sökning | Vad den hittar |
| --- | --- |
| `orders` | Operationer med det här ordet i namnet |
| `http.route:/cart` | Ett attributs värde. `*` på slutet är vilken fortsättning som helst, `db.query.text:*` betyder att attributet finns |
| `duration:>500ms` | Spans längre än en halv sekund |
| `http.response.status_code:>=500` | Svar med koden 500 och uppåt |
| `status:error -service:auth` | Med fel, men inte i tjänsten auth |

### Läsa en spårning

Varje rad är ett steg, och stapeln visar när det började och hur lång tid det tog. Steg inuti ett annat steg är indragna åt höger, färgen är tjänsten. Fältet **Eget arbete** visar vart tiden tog vägen: väntan på andra tjänster räknas inte dit.

Klicka på ett steg för att se dess fel, databasfrågans text och alla attribut. Knappen **Gå till felet** leder till det första steget som gick fel. Dra över skalan högst upp för att zooma in på en del av anropet.

Om ett anrop gick genom ett projekt som du inte har åtkomst till visas inte dess steg, men platsen är markerad.

### Från spårning till loggar och tillbaka

Under stegen står anropets loggrader, om programmet skriver `trace_id` i dem. OpenTelemetry gör det automatiskt när loggarna också går den vägen. I avsnittet **Loggar** har en sådan rad knappen **Spårning**.

På en tjänsts sida drar du över en del av ett diagram och klickar på **Spårningar** för att öppna anropen från den tiden.

## Dashboards

En dashboard är din egen sida med diagram för ett visst ändamål: ”Postgres på db-01”, ”Försäljning i produktion”.

1. **Dashboards → Ny dashboard**, sedan namn och taggar.
2. **Lägg till widget**: diagram, tal, mätare, tabell, topplista, loggar eller text.
3. Välj ett färdigt mätvärde för widgeten, skriv PromQL eller räkna loggrader. Etiketter och enheter ställs in automatiskt.

Stjärnan lägger till dashboarden i **Favoriter**, och då visas den i menyn till vänster.

### Färdiga dashboards

Varje organisation har från början tre dashboards som bygger på agentens data: **Alla värdar**, **Värd** och **Containrar**. Du kan ändra eller radera dem, och raderade kommer inte tillbaka. I guiden för grundinställning och när du skapar en ny organisation kan du välja bort dem.

### Avsnitt

Widgeten **Rubrik** är namnet på ett avsnitt över hela bredden, med andra widgetar under. Den är till hjälp när widgetarna är många.

### Välja värd ovanför en dashboard

Lägg till en variabel, till exempel **Värd**, under **Egenskaper och variabler**. Då visas en lista ovanför dashboarden. Widgetarnas frågor använder den som `host=~"$host"`, beräkningar i loggar som `host:$host`. Det valda värdet hamnar i sidans adress, så du kan skicka länken till en kollega.

Du kan också välja efter en annan etikett. Ta **Värden för en etikett** och ange etiketten, till exempel `instance`, och mätvärdet där den ska sökas: `node_uname_info`. Mätvärdets villkor får använda variablerna ovanför: `node_uname_info{job="$job"}` föreslår bara maskiner från det valda `job`.

Ytterligare två variabler finns alltid: `$window` är ett lämpligt fönster för `rate`, och `$range` är hela perioden på skärmen.

### Vem som ser en dashboard

En dashboard utan projekt syns för alla som får se dashboards i organisationen. Har den ett **Projekt** ser bara de som har åtkomst till projektet den. Data i widgetarna begränsas alltid av behörigheterna hos den som tittar, så två personer kan se olika värdar på samma dashboard.

### Flytta en dashboard till en annan hubb

**Ladda ner fil** i dashboardens meny sparar den som JSON, och **Ladda ner alla** i listan sparar alla dashboards du ser. Filen innehåller varken författare eller data, bara hur dashboarden är uppbyggd.

**Importera** i listan med dashboards tar emot en sådan fil. Du kan också släppa den på sidan eller klistra in dess text. Innan något sparas ser du hur dashboarden ser ut med dina data och vad som inte finns här:

- **Ett projekt, en värd, en container, en tjänst eller en loggkälla.** Välj en egen, visa alla eller behåll namnet från filen: widgeten börjar fungera när en sådan värd dyker upp.
- **Ett mätvärde utan data.** Widgeten finns kvar och visar det så fort data kommer in.
- **En widgettyp eller ett fält som den här versionen inte känner till.** Filen nekas, och du ser varför. Oftast hjälper det att uppdatera hubben.

Om det redan finns en dashboard med samma namn kan du ersätta den. Projektet och favoriterna ändras inte, och granskningsloggen visar vad som är ändrat.

### Flytta en dashboard från Grafana

**Importera** känner själv igen en fil från Grafana, både i det äldre och det nya formatet. Exportera dashboarden från Grafana som JSON, eller ta en fil från grafana.com. Hubben själv ansluter aldrig till grafana.com.

Innan något sparas ser du vad som hände med varje panel: om den importeras helt, delvis eller utelämnas, och varför.

| I Grafana | I Kazami |
| --- | --- |
| Time series, Graph | Diagram |
| Stat, Gauge, Bar gauge, Pie chart, Table | Tal, mätare, stapelmätare, ring, tabell |
| State timeline, Status history | Statusrutnät |
| Text | Text utan HTML |
| Rader och flikar | Rubriker |
| Variabler från `label_values` och `query_result` | Variabeltypen **Värden för en etikett** |
| `$__rate_interval`, `$__interval`, `$__range` | `$window` och `$range` |

- **Importeras inte:** paneler med Loki, SQL och andra källor, heatmaps, plugins, omvandlingar, upprepade paneler, annoteringar och larm.
- **I en lista ovanför dashboarden** väljer du ett värde eller alla, inte flera.
- **Fler än 60 widgetar** får inte plats på en dashboard, så en stor dashboard delas upp i flera efter sina egna avsnitt.
- **Mätvärden.** En dashboard visar det som finns i Kazami. En dashboard för `node_exporter` behöver till exempel mätvärdena `node_*`, medan Kazamis agent skriver `host_*`. Innan du sparar ser du vilka mätvärden som saknas och vad som skriver dem. Anslut dem under **Inställningar → Datakällor**.

### Ha dashboards i Git

API:et gör samma sak. Skapa en token under **Inställningar → API-tokens** med behörighet att ändra dashboards.

```bash
API=https://kazami.example.com/api/v1/orgs/acme/dashboards
AUTH='Authorization: Bearer kz_api_…'

# Ladda ner
curl -s -H "$AUTH" $API/export > dashboards.json

# Se vad som skulle hända: ingenting sparas
jq '{file: ., dryRun: true}' dashboards.json |
  curl -s -H "$AUTH" -H 'Content-Type: application/json' -d @- $API/import > plan.json

# Ersätt dem som finns och lägg till resten
jq --slurpfile plan plan.json '{file: ., to: [$plan[0].dashboards[].same | if . then {replace: .id, version} else {} end]}' dashboards.json |
  curl -s -H "$AUTH" -H 'Content-Type: application/json' -d @- $API/import
```

I svaret på en provkörning är `missing` det som inte finns här och `known` det du kan välja bland. Skriv ersättningarna i `names`: `{"host": {"db-01": "pg-1"}}`, eller `"all"` för att visa allt.

### När två personer redigerar en dashboard

Ändringar sparas direkt. Om en kollega har hunnit ändra dashboarden före dig sparas inte din senaste ändring: Kazami visar den nya versionen och säger till. Gör om ändringen i den.

## Sök i hela Kazami

<kbd>Ctrl</kbd> <kbd>K</kbd> (<kbd>⌘</kbd> <kbd>K</kbd> på Mac) hittar värdar, tjänster, containrar, larm, dashboards, källor, projekt, personer, inställningar och hjälpartiklar. Sök på en del av ett namn, en IP-adress, en containers image eller en tagg. Resultatet visar bara det du har åtkomst till.
