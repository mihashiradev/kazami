---
title: Datakällor
description: Hur du ansluter OpenTelemetry, Prometheus och syslog utan agent.
---

Agenten är inte det enda sättet att skicka data till Kazami. Allt som skickar telemetri på egen hand är en **källa**. Källorna finns under **Inställningar → Datakällor**.

![Datakällor i inställningarna](sources.jpg)

## Anslutningsmetoder

| Metod | När den passar |
| --- | --- |
| **OTLP** | En OpenTelemetry Collector eller ett SDK i din tjänst skickar mätvärden, loggar och spårningar till hubben. |
| **Prometheus scrape** | Hubben eller agenten på en värd läser av `/metrics` från ett program eller en exporter. |
| **remote_write** | Prometheus, VictoriaMetrics eller Grafana Alloy vidarebefordrar mätvärden till Kazami. |
| **Syslog** | Nätverksutrustning och äldre system skickar loggar via UDP eller TCP. |

Klicka på **Anslut källa**, så visar guiden hubbens adress och en färdig konfiguration.

## Läs av /metrics med agenten

Om ett program körs på en server med agenten väljer du **Läses av från → Agenten på en värd** i guiden. Agenten ser serverns containrar och adresser, så ingen port behöver öppnas. Medan hubben är borta väntar mätvärdena på agentens disk och kommer in senare.

- **Container** – välj den i listan. För kända exporters är porten redan ifylld.
- **Adress** – för ett program utan container, till exempel `http://127.0.0.1:9100/metrics`.

När du har anslutit väntar guiden på den första avläsningen, oftast mindre än en minut. Om den misslyckas ser du varför och kan rätta felet direkt. Senare ändrar du adress och intervall på källans sida, på fliken **Anslutning**.

Om Kazami känner igen en exporter i en container föreslår **Datakällor** att du ansluter den. Ingenting läses av utan ditt medgivande.

### Etiketter på containern

Du kan också begära avläsning direkt i Compose. Då dyker källan upp av sig själv i värdens projekt:

```yaml
services:
  worker:
    image: shop/worker
    labels:
      kazami.scrape.port: "9100"
      kazami.scrape.path: /metrics # kan utelämnas
```

I Docker Swarm använder du `labels` på själva tjänsten, inte `deploy.labels`. Ta bort etiketten så upphör avläsningen.

### Mätvärdenas etiketter

Kazami sätter `host`, `job` och `instance`, och för containrar även `container` och `service`. Etiketten `service` är tjänstens namn. Den finns också på containrarnas belastning, loggar och OTLP-data, så den är praktisk i diagram och regler. Om programmet skickar en egen etikett med ett sådant namn blir den `exported_host`, `exported_service` och så vidare.

Mätvärdet `up` är 1 om avläsningen lyckades och 0 om den inte gjorde det. Den färdiga regeln **Programmet lämnar inga mätvärden** bevakar det. I organisationer som skapades tidigare lägger du till den från mallen när du skapar en regel.

### Vad agenten inte får göra

- Agenten läser bara av sin egen server och dess containrar. Variabeln `KAZAMI_SCRAPE_ALLOW` på själva servern tillåter andra adresser, och den går inte att ändra från Kazami.
- Molnens metadataadresser (`169.254.169.254`) är alltid stängda, och agenten följer inte omdirigeringar.
- Ett svar får ha högst 5 MB och 20 000 serier, och en värd högst 200 källor.
- Hubben får bara mätvärden. Om svaret inte ser ut som mätvärden skickas dess text ingenstans.

## Spårningar

Spårningar går till samma ställe som mätvärden och loggar via OTLP, det finns ingen separat adress. Ett program som redan är anslutet med ett SDK skickar dem troligen redan: kontrollera att dess miljö inte har `OTEL_TRACES_EXPORTER=none`. I en Collector lägger du till raden `traces` i `pipelines`; i guidens konfiguration finns den redan.

Hubben räknar fram varje tjänsts anrop, fel och svarstid från dess spårningar. Därför visas diagrammen på tjänstens sida även om programmet inte skickar några HTTP-mätvärden.

### Om anropen är väldigt många

Hubben sparar allt den får. För att disken inte ska fyllas av lyckade anrop som alla ser likadana ut behåller du bara de användbara redan i Collector. Exemplet behåller alla fel, alla anrop längre än en sekund och vart tionde av resten:

```yaml
processors:
  tail_sampling:
    decision_wait: 10s
    policies:
      - name: errors # allt med fel
        type: status_code
        status_code: { status_codes: [ERROR] }
      - name: slow # längre än en sekund
        type: latency
        latency: { threshold_ms: 1000 }
      - name: rest # vart tionde av resten
        type: probabilistic
        probabilistic: { sampling_percentage: 10 }

service:
  pipelines:
    traces: { receivers: [otlp], processors: [tail_sampling], exporters: [otlphttp/kazami] }
```

Det kräver `otelcol-contrib`. Diagrammen över anrop räknas då på det som har kommit in. Vill du räkna allt lägger du till `spanmetrics` i Collector: då använder hubben dess tal i stället för sina egna.

Gränsen är 20 000 spans per sekund för ett projekt. Hubben kastar det som ligger över och meddelar programmet.

## Vad som räknas som en källa

- **OTLP** – varje tjänst (`service.name`). Om tio tjänster skickar data genom en insamlare ser du tio källor och kan tilldela dem olika projekt.
- **remote_write** – en Prometheus eller Alloy. Om flera delar på en nyckel lägger du till etiketten `cluster` i `external_labels` för att skilja dem åt.
- **Prometheus scrape** – en `/metrics`-adress eller en container. Flera av en tjänsts containrar på en värd är en och samma källa.
- **Syslog** – avsändarens adress eller nätverk.

## Källor utan projekt

Om data kommer från en källa som inte hör till något projekt hamnar den bland dem som är **Utan projekt**. Data sparas, men projektens larm utlöses inte av dem.

Tilldela källan ett projekt från listan eller på dess sida. Menyn till vänster visar antalet sådana källor bredvid **Inställningar**.

> **Viktigt.** Bara nya data hamnar i projektet. Det som kom in tidigare ligger kvar på organisationens nivå.

## Pausa, avvisa och filtrera

- **Pausa** – hubben sparar inte källans data under en tid.
- **Ta inte emot** – källan försvinner ur listan och dess data kastas. Du kan återställa den längst ner i listan med källor.
- **Filter** på källans sida kastar det du inte behöver innan det sparas: mätvärden efter namn (`go_*`) eller en etikett från alla mätvärden. Det hjälper mot en etikett som ger ett mätvärde tusentals serier.

## Syslog

Syslog kan inte bära en nyckel, så hubben känner igen avsändaren på IP-adressen. Ange adresser eller nätverk i guiden, till exempel `10.0.4.12` eller `10.0.5.0/24`.

Rader från andra adresser blir okända källor i hubbens första organisation. Du kan stänga av det längst ner under **Källor**.

Hubben lyssnar på port 514 via UDP och TCP. Om den körs i Docker publicerar du porten: `-p 514:514/udp -p 514:514/tcp`.

## Mottagningsnycklar

Varje agent och källa skickar data med en nyckel. Du skapar nycklar på fliken **Mottagningsnycklar** under **Källor** eller i guiden för att lägga till en värd.

- En nyckel kan höra till ett projekt. Då hamnar allt som skickas med nyckeln direkt i det projektet.
- **Återkalla** en nyckel så slutar källorna som använder den att skicka data. Gör det om nyckeln kan ha läckt.

> **Tips.** Hela nyckeln visas bara en gång, när den skapas. Spara den bland hemligheterna i ditt CI eller i en lösenordshanterare.
