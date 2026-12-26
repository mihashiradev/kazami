---
title: Installazione e aggiornamento dell’hub
description: Come installare l’hub, attivare HTTPS, aggiornarlo, spostarlo su un’altra macchina e recuperare l’accesso.
---

L’hub è un solo container. Non gli servono un database o altri servizi accanto.

## Che cosa serve

- Una macchina Linux con Docker: amd64, arm64 o armv7.
- Le porte 80 e 443 libere. Per raggiungere l’hub da internet devono essere aperte anche dall’esterno.
- Un dominio che punti a questa macchina. Si può fare anche senza, vedi [HTTPS senza proxy](#https-senza-proxy).

Le risorse dipendono dal numero di host e da quante metriche inviano i tuoi programmi:

| Carico | Processore | Memoria | Disco per un giorno di dati |
| --- | --- | --- | --- |
| Fino a 50 host, 50 mila serie, 5 GB di log al giorno | 1 core | 1 GB | circa 3 GB |
| Fino a 500 host, 1 milione di serie, 50 GB di log al giorno | 8 core | 16 GB | circa 30 GB |

Moltiplica l’ultima colonna per i giorni di conservazione. Meglio un SSD. Le vecchie metriche occupano meno spazio con il [downsampling](settings#dati).

## Installazione con un solo comando

```bash
curl -fsSL https://github.com/mihashiradev/kazami/releases/latest/download/install.sh | sh
```

Lo script controlla Docker e le porte, chiede l’indirizzo, crea la chiave e avvia l’hub e un agente per questo stesso server. Alla fine stampa un link con il codice di configurazione: aprilo, dai un nome all’organizzazione, lascia attive le funzionalità che ti servono e crea il proprietario. I grafici di questo server compaiono subito.

Se manca qualcosa, lo script dice che cosa fare e non modifica nulla. Le impostazioni sono in `/opt/kazami`, i dati nei volumi di Docker. Se la macchina ha solo un indirizzo interno, lo script chiede quello esterno a `api.ipify.org`; con `--address` questa richiesta non c’è.

> **Importante.** Lo script mostra `KAZAMI_SECRET_KEY` una sola volta. Conservane una copia lontano da questa macchina: cifra password, token e backup, che senza la chiave non si possono leggere.

| Opzione | Che cosa fa |
| --- | --- |
| `--address hub.example.com` | Imposta l’indirizzo senza chiederlo. |
| `--self-signed` | L’hub firma da sé il proprio certificato. Per una rete senza internet. |
| `--no-agent` | Non monitorare questo server. |
| `--actions` | Permette di avviare e arrestare da Kazami i container di questo server, vedi «Host, servizi e container». |
| `--smart` | Interroga i dischi sul loro stato di salute. L’agente ottiene più permessi, vedi «Host, servizi e container». |
| `--dir /srv/kazami` | Un’altra directory per le impostazioni. |
| `--yes` | Non chiedere nulla. |

Le opzioni vanno dopo `sh -s --`: `curl … | sh -s -- --address hub.example.com`.

Lo script non apre le porte per OTLP via gRPC e syslog: funzionano senza crittografia. Se ti servono, crea `docker-compose.override.yml` in `/opt/kazami` ed esegui lì `docker compose up -d`:

```yaml
services:
  hub:
    command: serve ${KAZAMI_TLS} --https-addr=:8443
    ports:
      - "4317:4317"
      - "514:514/udp"
      - "514:514/tcp"
```

## Installazione manuale con Docker Compose

Insieme all’hub parte Caddy, che ottiene e rinnova il certificato da solo.

1. Scarica `docker-compose.yml` e `Caddyfile` dalla cartella `deploy` del repository e mettili nella stessa directory.
2. Accanto crea un file `.env`:

   ```bash
   KAZAMI_SECRET_KEY=   # incolla l’output di openssl rand -base64 32
   KAZAMI_PUBLIC_URL=https://hub.example.com
   ```

3. Avvia: `docker compose up -d`.
4. Esegui `docker compose logs hub` e apri il link che trovi nel log: contiene già il codice di configurazione.

Il codice vale 24 ore. `docker compose exec hub kazami-hub setup-code` ne crea uno nuovo.

> **Importante.** Conserva una copia di `KAZAMI_SECRET_KEY` lontano da questa macchina. Cifra password, token e backup, che senza la chiave non si possono leggere.

## Installazione in Kubernetes

```sh
helm upgrade --install kazami oci://ghcr.io/mihashiradev/charts/kazami-hub \
  --namespace kazami --create-namespace \
  --set publicUrl=https://kazami.example.com \
  --set ingress.enabled=true --set ingress.tlsSecret=kazami-tls
```

L’hub gira come un solo pod con un volume. Il link per la prima configurazione è nel suo log, Helm mostra il comando.

> Il chart crea da sé `KAZAMI_SECRET_KEY` e la conserva in un Secret. Salvane una copia altrove: senza la chiave non si possono leggere né i dati né i backup. Helm stampa come ottenerla. Aggiornando o rimuovendo il chart, la chiave e il volume restano.

Senza un Ingress, indirizza il traffico al servizio `kazami`, porta 80. Le altre impostazioni sono in [values.yaml](https://github.com/mihashiradev/kazami/blob/main/deploy/helm/kazami-hub/values.yaml). Perché Kazami monitori anche il cluster stesso, [collegalo](clusters).

## HTTPS senza proxy

L’hub può ottenere da sé un certificato di Let’s Encrypt, senza Caddy o nginx:

```bash
docker run -d --name kazami-hub --restart unless-stopped \
  -p 80:8080 -p 443:443 -v kazami-data:/var/lib/kazami \
  -e KAZAMI_SECRET_KEY=… -e KAZAMI_PUBLIC_URL=https://hub.example.com \
  ghcr.io/mihashiradev/kazami-hub:1 serve --tls-autocert
```

Con questa opzione accetti le condizioni di Let’s Encrypt. La porta 80 serve per verificare l’indirizzo e per il reindirizzamento a HTTPS.

### Senza un dominio

In `KAZAMI_PUBLIC_URL` può esserci l’indirizzo IP pubblico del server: `https://203.0.113.7`. Per gli indirizzi Let’s Encrypt rilascia certificati brevi, di 160 ore. L’hub li rinnova da solo circa due giorni prima della scadenza, quindi la porta 80 deve restare sempre aperta. Se il rinnovo non riesce, scatta un alert integrato.

### In una rete domestica

Un’autorità pubblica non rilascia certificati per indirizzi come `192.168.1.5` o `nas.local`. Sostituisci `--tls-autocert` con `--tls-self-signed` e l’hub firmerà da sé il certificato.

- **Il browser** avvisa una volta che non conosce questo certificato.
- **Gli agenti** riconoscono l’hub dall’impronta della sua chiave. La procedura guidata per aggiungere un host la inserisce nel comando, e l’agente non dà i dati a nessun altro server. Con il rinnovo l’impronta non cambia. Per vederla: `docker exec kazami-hub kazami-hub tls-pin`.
- **Ai programmi** con OTLP e Prometheus serve il file del certificato. Lo copia `docker cp kazami-hub:/var/lib/kazami/certs/hub.crt .`. Il file si rinnova ogni otto mesi.

## Il tuo proxy

Indirizza il proxy alla porta 8080 dell’hub e passa l’header `X-Forwarded-For`. Disattiva il buffering delle risposte, altrimenti i log in tempo reale e le risposte di Kazami AI arriveranno a blocchi. In nginx è `proxy_buffering off`.

L’hub si fida di `X-Forwarded-For` da qualsiasi rete privata. Se nella stessa rete ci sono macchine di cui non ti fidi, lascia solo l’indirizzo del proxy: `--trusted-proxies 10.0.0.5/32`. Da questo dipendono l’accesso per IP e la protezione contro i tentativi di indovinare le password.

## Porte

| Porta | A che cosa serve | È necessaria? |
| --- | --- | --- |
| 443 o 8080 | Interfaccia, agenti, OTLP via HTTP e Prometheus | Sì |
| 4317 | OTLP via gRPC | Se i tuoi programmi inviano in questo modo |
| 4318 | OTLP via HTTP senza il percorso `/otlp` | Se i tuoi programmi inviano in questo modo |
| 514 | Syslog via UDP e TCP | Se hai dispositivi con syslog |

> **Importante.** Le porte 4317, 4318 e 514 funzionano senza crittografia. Non aprirle verso internet. I programmi esterni possono usare `https://hub.example.com/otlp`.

## Opzioni di avvio

Vanno dopo `serve`. L’elenco completo lo mostra `kazami-hub serve --help`.

| Opzione | Che cosa fa |
| --- | --- |
| `--memory-limit` | Quanta memoria può usare l’hub: `80%` o `4GiB`. 80% per impostazione predefinita. |
| `--trusted-proxies` | Le reti dei proxy di cui l’hub si fida. |
| `--deny-networks` | Dove l’hub non deve connettersi: webhook, posta, S3, target Prometheus. Utile quando le impostazioni sono in mano a persone che non devono raggiungere la tua rete. |
| `--no-update-check` | Non chiedere a GitHub se ci sono nuove versioni. |
| `--metrics-addr` | Un indirizzo con le metriche dell’hub stesso per Prometheus. Non ha password e deve essere chiuso dall’esterno. |
| `--syslog-addr ""` | Disattiva syslog. Allo stesso modo si disattivano `--otlp-grpc-addr` e `--otlp-http-addr`. |

### Tracce dell’hub stesso

Se l’interfaccia è lenta, l’hub può mostrare dove va il tempo: invia le tracce del proprio lavoro a qualsiasi ricevitore OTLP, anche a sé stesso. Crea una [chiave di ingestione](sources#chiavi-di-ingestione) e imposta due variabili per l’hub:

```env
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
OTEL_EXPORTER_OTLP_HEADERS=Authorization=Bearer%20<KEY>
```

Dopo un riavvio, in **Tracce** compare il servizio `kazami-hub`. L’hub non registra come riceve i dati da agenti e programmi, quindi non si crea un circolo vizioso.

## Aggiornamento

Una volta al giorno l’hub chiede a GitHub se c’è una nuova versione e la mostra ai proprietari dell’hub in **Impostazioni → Generali → Hub**. Non comunica nulla del tuo hub e non si aggiorna da solo.

1. Leggi l’elenco delle modifiche.
2. Controlla che ci sia un backup recente: **Impostazioni → Dati e backup**.
3. Esegui di nuovo lo script di installazione: la chiave, l’indirizzo e i dati restano. Se hai installato a mano, esegui `docker compose pull && docker compose up -d`.

Di solito l’interruzione dura meno di un minuto. Nel frattempo gli agenti conservano i dati e li inviano dopo.

L’agente e l’hub possono avere versioni diverse. Lo script aggiorna l’agente sul server dell’hub, gli altri si aggiornano a parte: scarica la nuova immagine e ricrea il container con lo stesso comando con cui hai aggiunto l’host.

> **Importante.** Una nuova versione può modificare il database, e allora quella vecchia non riesce più ad aprirlo. L’unico modo per tornare indietro è un backup fatto prima dell’aggiornamento.

### Verificare la firma

Le immagini e gli archivi sono firmati. Verifica la firma se vuoi avere la certezza che provengano dal repository di Kazami:

```bash
cosign verify ghcr.io/mihashiradev/kazami-hub:1 \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-identity-regexp '^https://github.com/mihashiradev/kazami/\.github/workflows/release\.yml@refs/tags/v'
```

## Spostamento e ripristino

Per spostare l’hub, ripristinalo da un backup sulla nuova macchina. Servono lo stesso `.env` e un volume vuoto:

```bash
docker compose run --rm -e AWS_ACCESS_KEY_ID=… -e AWS_SECRET_ACCESS_KEY=… \
  hub restore --from s3://kazami-backups/hub --endpoint https://s3.example.com
docker compose up -d
```

Poi fai puntare il dominio alla nuova macchina. Le altre opzioni sono in [Impostazioni e accessi](settings#ripristinare-l-hub).

## Se qualcosa va storto

| Che cosa è successo | Che cosa fare |
| --- | --- |
| Il proprietario ha dimenticato la password o perso il secondo fattore | `docker compose exec hub kazami-hub reset-owner --disable-mfa` stampa un link monouso. |
| L’hub dice che la chiave non corrisponde ai dati | In `.env` c’è un’altra `KAZAMI_SECRET_KEY`. Rimetti quella precedente. |
| Qualcun altro potrebbe avere la chiave | Arresta l’hub e sostituisci la chiave con `kazami-hub rotate-key --old-key-file`. I vecchi backup si aprono solo con la vecchia chiave. |
| Non c’è il certificato | Controlla che l’indirizzo porti a questa macchina e che le porte 80 e 443 siano aperte dall’esterno, anche nel firewall del tuo provider. Il motivo è in `docker logs kazami-hub`. |
| Il link con il codice è andato perso | `docker exec kazami-hub kazami-hub setup-code` ne stampa uno nuovo. |
| L’agente segnala `KAZAMI_HUB_PIN` | L’hub ha un’altra chiave: i suoi dati sono stati ricreati da zero. Aggiungi di nuovo l’host o inserisci la nuova impronta. |
| Servono più dettagli | **Impostazioni → Generali → Livello di dettaglio del log dell’hub** ha effetto fino al riavvio dell’hub. |
