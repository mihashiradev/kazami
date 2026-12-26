---
title: Sorgenti di dati
description: Come collegare OpenTelemetry, Prometheus e syslog senza agente.
---

L’agente non è l’unico modo per inviare dati a Kazami. Tutto ciò che invia telemetria da sé è una **sorgente**. Le sorgenti sono in **Impostazioni → Sorgenti di dati**.

![Le sorgenti di dati nelle impostazioni](sources.jpg)

## Metodi di collegamento

| Metodo | Quando usarlo |
| --- | --- |
| **OTLP** | Un OpenTelemetry Collector o l’SDK nel tuo servizio invia all’hub metriche, log e tracce. |
| **Prometheus scrape** | L’hub o l’agente su un host legge `/metrics` di un programma o di un exporter. |
| **remote_write** | Prometheus, VictoriaMetrics o Grafana Alloy inoltrano le metriche a Kazami. |
| **Syslog** | Apparati di rete e sistemi meno recenti inviano i log via UDP o TCP. |

Premi **Collega**: la procedura guidata mostra l’indirizzo dell’hub e un frammento di configurazione pronto.

## Scraping di /metrics con l’agente

Se un programma gira su un server con l’agente, nella procedura guidata scegli **Chi legge → Agente su un host**. L’agente vede i container e gli indirizzi del proprio server, quindi non serve aprire nessuna porta. Finché l’hub non è raggiungibile, le metriche aspettano sul disco dell’agente e arrivano dopo.

- **Container**: sceglilo nell’elenco. Per gli exporter noti la porta è già compilata.
- **Indirizzo**: per un programma senza container, per esempio `http://127.0.0.1:9100/metrics`.

Dopo il collegamento la procedura guidata attende la prima lettura, di solito meno di un minuto. Se non riesce, vedi perché e puoi correggere subito. In seguito l’indirizzo e l’intervallo si cambiano nella pagina della sorgente, nella scheda **Collegamento**.

Se Kazami riconosce un exporter in un container, **Sorgenti di dati** propone di collegarlo. Senza il tuo consenso non viene letto nulla.

### Etichette del container

Puoi chiedere lo scraping direttamente in Compose. La sorgente compare allora da sola nel progetto dell’host:

```yaml
services:
  worker:
    image: shop/worker
    labels:
      kazami.scrape.port: "9100"
      kazami.scrape.path: /metrics # si può omettere
```

In Docker Swarm usa le `labels` del servizio stesso, non `deploy.labels`. Se togli l’etichetta, lo scraping si ferma.

### Etichette delle metriche

Kazami imposta `host`, `job` e `instance`, e per i container anche `container` e `service`. L’etichetta `service` è il nome del servizio. C’è anche nel carico dei container, nei log e nei dati OTLP, quindi è comoda per grafici e regole. Se il programma invia una propria etichetta con lo stesso nome, questa diventa `exported_host`, `exported_service` e così via.

La metrica `up` vale 1 se lo scraping è riuscito e 0 se non è riuscito. La sorveglia la regola già pronta **Il programma non fornisce metriche**. Nelle organizzazioni create prima, aggiungila dal modello quando crei una regola.

### Che cosa l’agente non può fare

- L’agente legge solo il proprio server e i suoi container. Altri indirizzi li consente la variabile `KAZAMI_SCRAPE_ALLOW` sul server stesso; da Kazami non si può cambiare.
- Gli indirizzi dei metadati dei cloud (`169.254.169.254`) sono sempre bloccati e l’agente non segue i reindirizzamenti.
- Una risposta può avere al massimo 5 MB e 20.000 serie, un host al massimo 200 sorgenti.
- All’hub arrivano solo metriche. Se la risposta non somiglia a delle metriche, il suo testo non va da nessuna parte.

## Tracce

Le tracce arrivano via OTLP nello stesso posto di metriche e log, non c’è un indirizzo separato. Un programma già collegato con un SDK molto probabilmente le invia: controlla che nel suo ambiente non ci sia `OTEL_TRACES_EXPORTER=none`. In un Collector aggiungi la riga `traces` a `pipelines`; nella procedura guidata c’è già.

Dalle tracce l’hub calcola le richieste, gli errori e il tempo di risposta di ogni servizio. Quindi i grafici nella sua pagina compaiono anche se il programma non invia metriche HTTP.

### Se le richieste sono moltissime

L’hub conserva tutto ciò che riceve. Per non riempire il disco di richieste riuscite e tutte uguali, conserva nel Collector solo quelle utili. Questo esempio tiene tutti gli errori, tutte le richieste più lunghe di un secondo e una su dieci delle altre:

```yaml
processors:
  tail_sampling:
    decision_wait: 10s
    policies:
      - name: errors # tutto ciò che ha un errore
        type: status_code
        status_code: { status_codes: [ERROR] }
      - name: slow # più lunghe di un secondo
        type: latency
        latency: { threshold_ms: 1000 }
      - name: rest # una su dieci delle altre
        type: probabilistic
        probabilistic: { sampling_percentage: 10 }

service:
  pipelines:
    traces: { receivers: [otlp], processors: [tail_sampling], exporters: [otlphttp/kazami] }
```

Serve `otelcol-contrib`. I grafici delle richieste si calcolano allora su ciò che è arrivato. Per contare tutto, aggiungi `spanmetrics` al Collector: l’hub userà i suoi numeri al posto dei propri.

Il limite è di 20.000 span al secondo per progetto. L’hub scarta ciò che lo supera e lo comunica al programma.

## Che cosa conta come sorgente

- **OTLP**: ogni servizio (`service.name`). Se dieci servizi inviano dati tramite un solo collector, vedi dieci sorgenti e puoi assegnarle a progetti diversi.
- **remote_write**: un Prometheus o un Alloy. Se più di uno usa la stessa chiave, aggiungi l’etichetta `cluster` a `external_labels` per distinguerli.
- **Prometheus scrape**: un indirizzo `/metrics` o un container. Più container di un servizio sullo stesso host sono una sola sorgente.
- **Syslog**: l’indirizzo o la rete del mittente.

## Sorgenti sconosciute

Se arrivano dati da una sorgente che non è assegnata a un progetto, questa finisce tra le **Sorgenti sconosciute**. I dati vengono salvati, ma gli alert dei progetti non scattano.

Premi **Assegna** accanto alla sorgente e scegli il progetto. Il numero di sorgenti sconosciute si vede nel menu a sinistra, accanto a **Impostazioni**.

> **Importante.** Al progetto vanno solo i nuovi dati. Ciò che è arrivato prima resta a livello di organizzazione.

## Sospendere, scartare e filtrare

- **Sospendi**: per un po’ l’hub non salva i dati della sorgente.
- **Scarta**: la sorgente sparisce dall’elenco e i suoi dati vengono scartati. Puoi ripristinarla in fondo all’elenco delle sorgenti.
- **Filtri** nella pagina di una sorgente scartano il superfluo prima del salvataggio: metriche per nome (`go_*`) o un’etichetta da tutte le metriche. Così elimini un’etichetta che crea migliaia di serie per una metrica.

## Syslog

Syslog non può trasmettere una chiave, quindi l’hub riconosce un mittente dall’indirizzo IP. Nella procedura guidata inserisci gli indirizzi o le reti, per esempio `10.0.4.12` o `10.0.5.0/24`.

Le righe da altri indirizzi diventano sorgenti sconosciute della prima organizzazione dell’hub. Puoi disattivarlo in fondo a **Sorgenti**.

L’hub è in ascolto sulla porta 514 via UDP e TCP. Se gira in Docker, pubblica la porta: `-p 514:514/udp -p 514:514/tcp`.

## Chiavi di ingestione

Ogni agente e ogni sorgente invia i dati con una chiave. Le chiavi si creano nella scheda **Chiavi di ingestione** di **Sorgenti** o nella procedura guidata per aggiungere un host.

- Una chiave può appartenere a un progetto: tutto ciò che arriva con quella chiave va subito in quel progetto.
- **Revoca** una chiave e le sorgenti che la usano smettono di inviare dati. Fallo se la chiave potrebbe essere finita in mani altrui.

> **Suggerimento.** Una chiave si vede per intero una sola volta, quando viene creata. Salvala tra i secret della CI o in un gestore di password.
