---
title: Zdroje dát
description: Ako bez agenta pripojiť OpenTelemetry, Prometheus a syslog.
---

Dáta sa do Kazami nedostanú iba cez agenta. Všetko, čo posiela telemetriu samo, je **zdroj**. Zdroje nájdete v časti **Nastavenia → Zdroje dát**.

![Zdroje dát v nastaveniach](sources.jpg)

## Spôsoby pripojenia

| Spôsob | Kedy ho použiť |
| --- | --- |
| **OTLP** | OpenTelemetry Collector alebo SDK vo vašej službe posiela do hubu metriky, logy a trasy. |
| **Čítanie /metrics** | Hub alebo agent na hoste číta `/metrics` programu alebo exportéra. |
| **remote_write** | Prometheus, VictoriaMetrics alebo Grafana Alloy preposielajú metriky do Kazami. |
| **Syslog** | Sieťové zariadenia a staršie systémy posielajú logy cez UDP alebo TCP. |

Kliknite na **Pripojiť zdroj**: sprievodca ukáže adresu hubu a hotový blok konfigurácie.

## Čítanie /metrics agentom

Ak program beží na serveri s agentom, zvoľte v sprievodcovi **Číta → Agent na hoste**. Agent vidí kontajnery a adresy vlastného servera, preto netreba otvárať žiadny port. Kým je hub nedostupný, metriky čakajú na disku agenta a prídu neskôr.

- **Kontajner** – vyberte ho v zozname. Port známych exportérov je už doplnený.
- **Adresa** – pre program bez kontajnera, napríklad `http://127.0.0.1:9100/metrics`.

Po pripojení počká sprievodca na prvé čítanie, zvyčajne menej ako minútu. Ak zlyhá, uvidíte prečo a môžete to hneď opraviť. Adresu a interval neskôr zmeníte na stránke zdroja, na karte **Pripojenie**.

Ak Kazami rozpozná v niektorom kontajneri exportér, v časti **Zdroje dát** ponúkne jeho pripojenie. Bez vášho súhlasu sa nič nečíta.

### Štítky kontajnera

Čítanie môžete zapnúť priamo v Compose. Zdroj sa potom objaví sám v projekte hosta:

```yaml
services:
  worker:
    image: shop/worker
    labels:
      kazami.scrape.port: "9100"
      kazami.scrape.path: /metrics # nepovinné
```

V Docker Swarme použite `labels` samotnej služby, nie `deploy.labels`. Keď štítok odstránite, čítanie sa zastaví.

### Štítky metrík

Kazami pridáva `host`, `job` a `instance`, pri kontajneroch aj `container` a `service`. Štítok `service` je názov služby. Má ho aj záťaž kontajnerov, logy a dáta OTLP, preto sa hodí do grafov a pravidiel. Ak program posiela vlastný štítok s takým názvom, zmení sa na `exported_host`, `exported_service` a podobne.

Metrika `up` je 1, ak sa čítanie podarilo, a 0, ak nie. Sleduje ju hotové pravidlo **Program neposkytuje metriky**. V organizáciách, ktoré vznikli skôr, si ho pridajte zo šablóny pri vytváraní pravidla.

### Čo agent nesmie

- Agent číta iba z vlastného servera a jeho kontajnerov. Ďalšie adresy povoľuje premenná `KAZAMI_SCRAPE_ALLOW` priamo na serveri, z Kazami sa zmeniť nedá.
- Adresy s metadátami cloudov (`169.254.169.254`) sú vždy zablokované a agent nenasleduje presmerovania.
- Odpoveď môže mať najviac 5 MB a 20 000 sérií, host najviac 200 zdrojov.
- Do hubu idú iba metriky. Ak odpoveď ako metriky nevyzerá, jej text sa nikam neposiela.

## Trasovanie

Trasy idú cez OTLP na to isté miesto ako metriky a logy, samostatná adresa neexistuje. Program, ktorý je už cez SDK pripojený, ich pravdepodobne posiela: skontrolujte, či v jeho prostredí nie je `OTEL_TRACES_EXPORTER=none`. V Collectore pridajte do `pipelines` riadok `traces`, v sprievodcovi už je.

Z trás hub počíta požiadavky, chyby a čas odozvy každej služby. Grafy na jej stránke sa preto zobrazia, aj keď program metriky HTTP neposiela.

### Ak je požiadaviek veľmi veľa

Hub ukladá všetko, čo dostane. Aby úspešné a navzájom rovnaké požiadavky nezaberali disk, nechajte si v Collectore iba užitočné. Tento príklad ponechá všetky chyby, všetky požiadavky dlhšie ako sekunda a každú desiatu z ostatných:

```yaml
processors:
  tail_sampling:
    decision_wait: 10s
    policies:
      - name: errors # všetko s chybou
        type: status_code
        status_code: { status_codes: [ERROR] }
      - name: slow # dlhšie ako sekunda
        type: latency
        latency: { threshold_ms: 1000 }
      - name: rest # každá desiata z ostatných
        type: probabilistic
        probabilistic: { sampling_percentage: 10 }

service:
  pipelines:
    traces: { receivers: [otlp], processors: [tail_sampling], exporters: [otlphttp/kazami] }
```

Treba na to `otelcol-contrib`. Grafy požiadaviek sa potom počítajú z toho, čo prišlo. Ak chcete rátať všetko, pridajte do Collectora `spanmetrics`: hub použije jeho čísla namiesto vlastných.

Limit je 20 000 spanov za sekundu na projekt. Čo je nad ním, hub zahodí a oznámi to programu.

## Čo je jeden zdroj

- **OTLP** – každá služba (`service.name`). Ak cez jeden kolektor posiela dáta desať služieb, uvidíte desať zdrojov a môžete ich priradiť k rôznym projektom.
- **remote_write** – jeden Prometheus alebo Alloy. Ak ich viac používa ten istý kľúč, rozlíšte ich štítkom `cluster` v `external_labels`.
- **Čítanie /metrics** – jedna adresa `/metrics` alebo jeden kontajner. Viac kontajnerov jednej služby na hoste je jeden zdroj.
- **Syslog** – adresa alebo sieť odosielateľa.

## Neznáme zdroje

Ak dáta prichádzajú zo zdroja, ktorý nepatrí do žiadneho projektu, zaradí sa medzi **Nepriradené**. Dáta sa ukladajú, ale alerty projektov sa na ne nespustia.

Zdroj priradíte k projektu v zozname alebo na jeho stránke. Počet nepriradených zdrojov je v ľavom menu pri položke **Nastavenia**.

> **Dôležité.** Do projektu idú iba nové dáta. Čo prišlo predtým, zostane na úrovni organizácie.

## Pozastavenie, odmietnutie a filtre

- **Pozastaviť** – hub dáta zdroja dočasne neukladá.
- **Neprijímať** – zdroj zmizne zo zoznamu a jeho dáta sa zahadzujú. Vrátiť ho môžete dole pod zoznamom zdrojov.
- **Filtre** na stránke zdroja zahodia nepotrebné ešte pred uložením: metriky podľa názvu (`go_*`) alebo štítok zo všetkých metrík. Pomáha to pri štítku, pre ktorý má metrika tisíce sérií.

## Syslog

Syslog nevie poslať kľúč, preto hub rozpozná odosielateľa podľa IP adresy. Zadajte v sprievodcovi adresy alebo siete, napríklad `10.0.4.12` alebo `10.0.5.0/24`.

Z riadkov z iných adries vzniknú neznáme zdroje v prvej organizácii hubu. Vypnúť to môžete dole v sekcii **Zdroje**.

Hub počúva na porte 514 cez UDP aj TCP. Ak beží v Dockeri, port publikujte: `-p 514:514/udp -p 514:514/tcp`.

## Kľúče na príjem dát

Každý agent a zdroj posiela dáta s kľúčom. Kľúče vytvárate na karte **Kľúče na príjem dát** v sekcii **Zdroje** alebo v sprievodcovi pridaním hosta.

- Kľúč môže patriť projektu. Všetko, čo príde s týmto kľúčom, potom ide rovno do neho.
- Keď kľúč **zneplatníte**, zdroje, ktoré ho používajú, prestanú posielať dáta. Urobte to, ak mohol uniknúť.

> **Tip.** Celý kľúč sa zobrazí iba raz, pri vytvorení. Uložte si ho medzi tajné údaje v CI alebo do správcu hesiel.
