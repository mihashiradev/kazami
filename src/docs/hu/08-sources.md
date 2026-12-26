---
title: Adatforrások
description: Hogyan csatlakoztathat OpenTelemetryt, Prometheust és syslogot ügynök nélkül.
---

A Kazamiba nem csak az ügynökön át juthatnak adatok. Minden, ami maga küld telemetriát, **forrás**. A források a **Beállítások → Adatforrások** oldalon vannak.

![Adatforrások a beállításokban](sources.jpg)

## A csatlakoztatás módjai

| Mód | Mikor jó |
| --- | --- |
| **OTLP** | Egy OpenTelemetry Collector vagy a szolgáltatásba épített SDK metrikákat, naplókat és nyomkövetéseket küld a hubnak. |
| **Prometheus scrape** | A hub vagy egy gazdagépen futó ügynök begyűjti egy program vagy exporter metrikáit a `/metrics` végpontról. |
| **remote_write** | A Prometheus, a VictoriaMetrics vagy a Grafana Alloy továbbítja a metrikákat a Kazaminak. |
| **Syslog** | Hálózati eszközök és régebbi rendszerek küldenek naplókat UDP-n vagy TCP-n. |

Kattintson a **Csatlakoztatás** gombra: a varázsló megmutatja a hub címét és egy kész konfigurációs részletet.

## A /metrics begyűjtése az ügynökkel

Ha a program olyan szerveren fut, amelyen van ügynök, válassza a varázslóban a **Begyűjti → Gazdagépen futó ügynök** lehetőséget. Az ügynök látja a saját szerverének konténereit és címeit, ezért nem kell portot megnyitni. Amíg a hub nem érhető el, a metrikák az ügynök lemezén várnak, és később érkeznek meg.

- **Konténer** — válassza ki a listából. Az ismert exporterek portja már ki van töltve.
- **Cím** — konténer nélküli programhoz, például `http://127.0.0.1:9100/metrics`.

A csatlakoztatás után a varázsló megvárja az első begyűjtést, ez általában egy percnél rövidebb. Ha nem sikerül, megmutatja az okot, és helyben javíthatja. Később a cím és az időköz a forrás oldalán, a **Kapcsolat** lapon módosítható.

Ha a Kazami exportert ismer fel egy konténerben, az **Adatforrások** oldal felajánlja a csatlakoztatását. Az Ön beleegyezése nélkül semmit sem gyűjt be.

### A konténer címkéi

A begyűjtést közvetlenül a Compose-fájlban is kérheti. A forrás ekkor magától megjelenik a gazdagép projektjében:

```yaml
services:
  worker:
    image: shop/worker
    labels:
      kazami.scrape.port: "9100"
      kazami.scrape.path: /metrics # elhagyható
```

Docker Swarmban magának a szolgáltatásnak a `labels` kulcsát használja, ne a `deploy.labels` kulcsot. Ha eltávolítja a címkét, a begyűjtés leáll.

### A metrikák címkéi

A Kazami beállítja a `host`, a `job` és az `instance`, konténereknél a `container` és a `service` címkét is. A `service` címke a szolgáltatás neve. A konténerek terhelésén, a naplókon és az OTLP-adatokon is rajta van, ezért jól használható grafikonokhoz és szabályokhoz. Ha a program maga is küld ilyen nevű címkét, abból `exported_host`, `exported_service` stb. lesz.

Az `up` metrika értéke 1, ha a begyűjtés sikerült, és 0, ha nem. **A program nem ad metrikákat** nevű kész szabály ezt figyeli. A korábban létrehozott szervezetekben új szabály létrehozásakor, sablonból vehető fel.

### Mit nem tehet az ügynök

- Az ügynök csak a saját szerveréről és annak konténereiből gyűjt. Más címeket magán a szerveren a `KAZAMI_SCRAPE_ALLOW` változó engedélyez, a Kazamiból ez nem módosítható.
- A felhők metaadatcímei (`169.254.169.254`) mindig zárva vannak, és az ügynök nem követi az átirányításokat.
- Egy válasz legfeljebb 5 MB és 20 000 idősor lehet, egy gazdagépnek legfeljebb 200 forrása lehet.
- A hub csak metrikákat kap. Ha a válasz nem metrikának látszik, a szövege sehová sem megy tovább.

## Nyomkövetések

A nyomkövetések ugyanoda mennek, ahová az OTLP-n küldött metrikák és naplók, nincs külön címük. Az SDK-val már csatlakoztatott program nagy valószínűséggel küldi is őket: ellenőrizze, hogy a környezetében nincs-e `OTEL_TRACES_EXPORTER=none`. A Collectorban vegyen fel egy `traces` sort a `pipelines` alá, a varázsló részletében ez már benne van.

A hub a nyomkövetésekből maga számolja ki minden szolgáltatás kéréseit, hibáit és válaszidejét. Ezért a grafikonok akkor is megjelennek az oldalán, ha a program nem küld HTTP-metrikákat.

### Ha nagyon sok a kérés

A hub mindent megőriz, amit megkap. Hogy az egyforma sikeres kérések ne foglalják a lemezt, a Collectorban csak a hasznosakat tartsa meg. Ez a példa megtart minden hibát, minden egy másodpercnél hosszabb kérést, a többiből pedig minden tizediket:

```yaml
processors:
  tail_sampling:
    decision_wait: 10s
    policies:
      - name: errors # minden hibás kérés
        type: status_code
        status_code: { status_codes: [ERROR] }
      - name: slow # egy másodpercnél hosszabb
        type: latency
        latency: { threshold_ms: 1000 }
      - name: rest # a többiből minden tizedik
        type: probabilistic
        probabilistic: { sampling_percentage: 10 }

service:
  pipelines:
    traces: { receivers: [otlp], processors: [tail_sampling], exporters: [otlphttp/kazami] }
```

Ehhez `otelcol-contrib` kell. A kérések grafikonjai ilyenkor abból készülnek, ami megérkezett. Ha mindent számolni szeretne, vegye fel a Collectorba a `spanmetrics` összetevőt: a hub a saját számai helyett ennek a számait használja.

A korlát projektenként másodpercenként 20 000 span. Ami e felett van, azt a hub eldobja, és erről értesíti a programot.

## Mi számít forrásnak

- **OTLP** — minden szolgáltatás (`service.name`). Ha egy collectoron át tíz szolgáltatás küld adatokat, tíz forrás látható, és különböző projektekhez rendelheti őket.
- **remote_write** — egy Prometheus vagy Alloy. Ha több is ugyanazt a kulcsot használja, a megkülönböztetésükhöz vegyen fel egy `cluster` címkét az `external_labels` alá.
- **Prometheus scrape** — egy `/metrics` cím vagy egy konténer. Egy szolgáltatás azonos gazdagépen lévő konténerei egyetlen forrást alkotnak.
- **Syslog** — a feladó címe vagy hálózata.

## Ismeretlen források

Ha olyan forrásból érkeznek adatok, amely nincs projekthez rendelve, a forrás **Hozzárendeletlen** állapotú lesz. Az adatok tárolódnak, de a projektek riasztásai nem figyelik őket.

A forrás a listából vagy a saját oldaláról rendelhető projekthez. A bal oldali menüben a **Beállítások** mellett látszik, hány ilyen forrás van.

> **Fontos.** Csak az új adatok kerülnek a projektbe. Ami korábban érkezett, a szervezet szintjén marad.

## Szüneteltetés, eldobás és szűrés

- **Szüneteltetés** — a hub egy ideig nem tárolja a forrás adatait.
- **Eldobás** — a forrás lekerül a listáról, az adatait pedig a hub eldobja. A forráslista alján visszaállítható.
- **Szűrők** a forrás oldalán — még tárolás előtt eldobják, amire nincs szükség: metrikákat név szerint (`go_*`) vagy egy címkét az összes metrikáról. Ez akkor segít, ha egy címke miatt egy metrikának több ezer idősora van.

## Syslog

A syslog nem tud kulcsot átadni, ezért a hub az IP-címéről ismeri fel a feladót. A varázslóban címeket vagy hálózatokat adjon meg, például `10.0.4.12` vagy `10.0.5.0/24`.

A más címekről érkező sorok a hub első szervezetének ismeretlen forrásaiként jelennek meg. Ez a **Források** oldal alján kikapcsolható.

A hub az 514-es porton figyel, UDP-n és TCP-n. Ha Dockerben fut, tegye közzé a portot: `-p 514:514/udp -p 514:514/tcp`.

## Adatküldési kulcsok

Minden ügynök és forrás kulccsal küldi az adatokat. Kulcsot a **Források** oldal **Kulcsok** lapján vagy a gazdagép hozzáadásának varázslójában hozhat létre.

- Egy kulcs projekthez is tartozhat: ekkor minden, ami ezzel a kulccsal érkezik, egyenesen ebbe a projektbe kerül.
- **Visszavonás** után a kulcsot használó források nem tudnak több adatot küldeni. Vonja vissza a kulcsot, ha kiszivároghatott.

> **Tipp.** A teljes kulcs csak egyszer, a létrehozásakor látható. Mentse el a CI titkai közé vagy egy jelszókezelőbe.
