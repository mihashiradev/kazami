---
title: Gegevensbronnen
description: Hoe je OpenTelemetry, Prometheus en syslog zonder agent aansluit.
---

De agent is niet de enige manier om gegevens naar Kazami te sturen. Alles wat zelf telemetrie stuurt, is een **bron**. Je vindt ze bij **Instellingen → Gegevensbronnen**.

![Gegevensbronnen in de instellingen](sources.jpg)

## Manieren van aansluiten

| Methode | Wanneer je die gebruikt |
| --- | --- |
| **OTLP** | Een OpenTelemetry Collector of de SDK in je service stuurt metrics, logs en traces naar de hub. |
| **Prometheus scrape** | De hub of de agent op een host leest `/metrics` van een programma of exporter uit. |
| **remote_write** | Prometheus, VictoriaMetrics of Grafana Alloy sturen metrics door naar Kazami. |
| **Syslog** | Netwerkapparatuur en oude systemen sturen logs via UDP of TCP. |

Klik op **Bron aansluiten**: de wizard toont het adres van de hub en een kant-en-klaar stuk configuratie.

## /metrics uitlezen met de agent

Draait een programma op een server met de agent, kies dan in de wizard **Uitgelezen door → Agent op een host**. De agent ziet de containers en adressen van zijn server, je hoeft dus geen poort open te zetten. Is de hub onbereikbaar, dan wachten de metrics op de schijf van de agent en komen ze later aan.

- **Container**: kies hem in de lijst. Bij bekende exporters is de poort al ingevuld.
- **Adres**: voor een programma zonder container, bijvoorbeeld `http://127.0.0.1:9100/metrics`.

Na het aansluiten wacht de wizard op de eerste keer uitlezen, meestal binnen een minuut. Mislukt het, dan zie je waarom en kun je het meteen oplossen. Later wijzig je het adres en het interval op de pagina van de bron, op het tabblad **Verbinding**.

Herkent Kazami een exporter in een container, dan stelt **Gegevensbronnen** voor om die aan te sluiten. Zonder jouw toestemming wordt er niets uitgelezen.

### Labels van containers

Je kunt het ook meteen in Compose vastleggen. De bron verschijnt dan vanzelf in het project van de host:

```yaml
services:
  worker:
    image: shop/worker
    labels:
      kazami.scrape.port: "9100"
      kazami.scrape.path: /metrics # mag je weglaten
```

Gebruik in Docker Swarm `labels` van de service zelf en niet `deploy.labels`. Verwijder je het label, dan stopt het uitlezen.

### Labels van de metrics

Kazami zet `host`, `job` en `instance`, en bij containers ook `container` en `service`. Het label `service` is de naam van de service. De belasting van containers, logs en OTLP-gegevens hebben het ook, het is dus handig voor grafieken en regels. Stuurt het programma zelf een label met zo’n naam, dan wordt dat `exported_host`, `exported_service` enzovoort.

De metric `up` is 1 als het uitlezen is gelukt en 0 als het is mislukt. De kant-en-klare regel **Programma geeft geen metrics** houdt die in de gaten. In organisaties die al eerder bestonden, voeg je hem toe vanuit het sjabloon wanneer je een regel aanmaakt.

### Wat de agent niet mag

- De agent leest alleen zijn eigen server en de containers daarop uit. Andere adressen sta je toe met de variabele `KAZAMI_SCRAPE_ALLOW` op de server zelf, vanuit Kazami is die niet te wijzigen.
- De metadata-adressen van clouds (`169.254.169.254`) zijn altijd gesloten en doorverwijzingen volgt de agent niet.
- Een antwoord mag maximaal 5 MB en 20.000 reeksen bevatten, een host mag maximaal 200 bronnen hebben.
- De hub krijgt alleen metrics. Lijkt het antwoord niet op metrics, dan gaat de tekst nergens heen.

## Traces

Traces gaan via OTLP naar dezelfde plek als metrics en logs, er is geen apart adres. Een programma dat al met een SDK is aangesloten, stuurt ze waarschijnlijk al: controleer of er in zijn omgeving geen `OTEL_TRACES_EXPORTER=none` staat. In een Collector voeg je de regel `traces` toe aan `pipelines`, in de wizard staat die er al.

De hub berekent uit de traces de requests, fouten en responstijd van elke service. Daardoor verschijnen de grafieken op de pagina van de service ook als het programma geen HTTP-metrics stuurt.

### Als er heel veel requests zijn

De hub bewaart alles wat hij krijgt. Wil je de schijf niet vullen met geslaagde requests die allemaal op elkaar lijken, bewaar dan in de Collector alleen wat nuttig is. Dit voorbeeld bewaart alle fouten, alle requests die langer dan een seconde duren en elk tiende van de rest:

```yaml
processors:
  tail_sampling:
    decision_wait: 10s
    policies:
      - name: errors # alles met een fout
        type: status_code
        status_code: { status_codes: [ERROR] }
      - name: slow # langer dan een seconde
        type: latency
        latency: { threshold_ms: 1000 }
      - name: rest # elk tiende van de rest
        type: probabilistic
        probabilistic: { sampling_percentage: 10 }

service:
  pipelines:
    traces: { receivers: [otlp], processors: [tail_sampling], exporters: [otlphttp/kazami] }
```

Je hebt hiervoor `otelcol-contrib` nodig. De grafieken van requests worden dan berekend uit wat er is aangekomen. Wil je alles tellen, voeg dan `spanmetrics` toe aan de Collector: de hub neemt die cijfers in plaats van zijn eigen.

De limiet is 20.000 spans per seconde per project. Wat daarboven komt, laat de hub vallen en dat meldt hij aan het programma.

## Wat als bron telt

- **OTLP**: elke service (`service.name`). Sturen tien services gegevens via één collector, dan zie je tien bronnen en kun je ze aan verschillende projecten toewijzen.
- **remote_write**: één Prometheus of Alloy. Gebruiken er meerdere dezelfde sleutel, voeg dan een label `cluster` toe aan `external_labels` om ze uit elkaar te houden.
- **Prometheus scrape**: één adres met `/metrics` of één container. Meerdere containers van een service op een host zijn één bron.
- **Syslog**: het adres of netwerk van de afzender.

## Onbekende bronnen

Komen er gegevens van een bron die niet aan een project is toegewezen, dan komt die bij **Niet toegewezen** te staan. De gegevens worden bewaard, maar alerts van projecten gaan er niet op af.

Wijs de bron vanuit de lijst of vanaf zijn eigen pagina aan een project toe. In het menu links staat het aantal onbekende bronnen naast **Instellingen**.

> **Belangrijk.** Alleen nieuwe gegevens gaan naar het project. Wat eerder binnenkwam, blijft op het niveau van de organisatie.

## Pauzeren, weigeren en filteren

- **Pauzeren**: de hub bewaart de gegevens van de bron tijdelijk niet.
- **Weigeren**: de bron verdwijnt uit de lijst en zijn gegevens worden niet meer aangenomen. Onderaan de lijst van bronnen kun je hem terughalen.
- **Filters** op de pagina van een bron laten weg wat je niet nodig hebt, nog voordat het wordt opgeslagen: metrics op naam (`go_*`) of een label uit alle metrics. Dat helpt bij een label dat een metric duizenden reeksen geeft.

## Syslog

Syslog kan geen sleutel meesturen, daarom herkent de hub een afzender aan zijn IP-adres. Vul in de wizard adressen of netwerken in, bijvoorbeeld `10.0.4.12` of `10.0.5.0/24`.

Regels van andere adressen worden onbekende bronnen van de eerste organisatie van de hub. Dat kun je onderaan **Bronnen** uitschakelen.

De hub luistert op poort 514 via UDP en TCP. Draait hij in Docker, publiceer de poort dan: `-p 514:514/udp -p 514:514/tcp`.

## Ontvangstsleutels

Elke agent en elke bron stuurt gegevens met een sleutel. Sleutels maak je aan op het tabblad **Ontvangstsleutels** bij **Bronnen** of in de wizard om een host toe te voegen.

- Een sleutel kan bij een project horen. Alles wat ermee wordt gestuurd, gaat dan meteen naar dat project.
- **Intrekken**: bronnen met deze sleutel sturen geen gegevens meer. Trek een sleutel in als hij misschien is uitgelekt.

> **Tip.** Een sleutel wordt maar één keer volledig getoond, bij het aanmaken. Bewaar hem in de secrets van je CI of in een wachtwoordmanager.
