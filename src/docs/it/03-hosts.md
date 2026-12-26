---
title: Host, servizi e container
description: Come aggiungere un server e dove trovare i suoi grafici, programmi, container e log.
---

## Elenco degli host

In **Host** trovi tutte le macchine su cui gira l’agente. In alto vedi quanti host sono online e quanti offline.

![Elenco degli host a schede](hosts.jpg)

- **Schede**, **Tabella** o **Mappa**: tre viste dello stesso elenco. Sulla mappa ogni host è un riquadro colorato in base alla metrica scelta.
- Filtri: per progetto, **Con problemi**, **Offline**. La ricerca funziona per nome, OS, IP e tag.
- Un host ha problemi se non risponde o se qualche suo container non funziona come dovrebbe.

L’elenco si aggiorna da solo: un container in crash si vede dopo un paio di secondi. Un host è **offline** quando il suo agente non invia nulla da 90 secondi.

## Aggiungere un host

Premi **Aggiungi host**: si apre una procedura guidata in quattro passi.

1. **Metodo.** `docker run`: un solo comando sul server. **Docker Compose**: un servizio per il tuo file compose. **La tua sorgente OTLP**: se usi già un OpenTelemetry Collector o un SDK.
2. **Dettagli.** Il nome dell’host (di solito coincide con l’hostname) e il progetto.
3. **Installa.** Copia il comando ed eseguilo sul server. La chiave di ingestione è già inserita.
4. **Verifica.** Kazami attende i primi dati dell’agente e ti avvisa quando l’host compare.

![Procedura guidata per aggiungere un host](add-host.jpg)

> **Importante.** All’agente serve l’accesso al socket di Docker per vedere i container. Se sull’host non ce ne sono, puoi non concederlo: le metriche di sistema arriveranno comunque.

### Che cosa fa l’agente

- **Legge soltanto.** I dischi del server gli sono collegati senza permesso di scrittura e a Docker fa solo domande. L’agente avvia e arresta i container solo se sei tu a [consentirlo](#gestione-dei-container) sul server stesso.
- **Non aspetta nulla dall’esterno.** L’agente invia i dati all’hub da solo, quindi sul server non devi aprire nessuna porta.
- **Conserva i dati quando manca la connessione.** Finché l’hub non è raggiungibile, l’agente scrive i dati su disco (fino a 256 MB) e li invia quando la connessione torna. A questo serve il volume `kazami-agent` nel comando: non toglierlo.

Un disco collegato dopo l’avvio dell’agente compare nei grafici dopo `docker restart kazami-agent`.

### Impostazioni dell’agente

Sono variabili d’ambiente nel comando. Solo le prime due sono obbligatorie.

| Variabile | Significato |
| --- | --- |
| `KAZAMI_HUB` | Indirizzo dell’hub |
| `KAZAMI_TOKEN` | La chiave ottenuta dalla procedura guidata |
| `KAZAMI_HOSTNAME` | Nome dell’host in Kazami; se manca, l’hostname del server |
| `KAZAMI_TAGS` | Tag separati da virgole, al massimo otto |
| `KAZAMI_PROJECT` | Nome breve del progetto, se la chiave non ne ha uno |
| `KAZAMI_BUFFER_MB` | Quanto spazio su disco usare finché l’hub non è raggiungibile, 256 per impostazione predefinita |
| `KAZAMI_CA_FILE` | File con il certificato della tua autorità di certificazione, se l’hub ne usa una |
| `KAZAMI_HUB_PIN` | Impronta della chiave di un hub che ha firmato da sé il proprio certificato |
| `KAZAMI_ACTIONS` | `true` permette di avviare, arrestare e riavviare i container di questo server, vedi sotto |
| `KAZAMI_DOCKER_SOCKET` | Dove trovare Docker o Podman, `/var/run/docker.sock` per impostazione predefinita |
| `KAZAMI_SCRAPE_ALLOW` | Dove altro l’agente può fare scraping, per esempio `10.0.5.0/24,10.0.7.3`. Per impostazione predefinita solo sul proprio server. `off` vieta del tutto lo scraping |
| `KAZAMI_LOGS_ALLOW` | Altre cartelle in cui l’agente può leggere file di log, per esempio `/srv/shop/logs,/opt/app/logs`. Per impostazione predefinita solo `/var/log`. `off` vieta del tutto la lettura dei file |
| `KAZAMI_CHECKS_ALLOW` | In quali altre reti private l’agente può [controllare gli indirizzi](checks#chi-controlla), per esempio `10.0.5.0/24`. `off` vieta del tutto i controlli |
| `KAZAMI_PROCESSES` | Che cosa raccogliere sui [processi](#processi): `on` solo i nomi dei programmi, è il valore predefinito; `args` anche gli argomenti; `off` nulla |
| `KAZAMI_SMART` | `true` interroga i dischi sul loro stato di salute. Richiede più permessi, vedi sotto |
| `KAZAMI_WATCH_…` | Chi avvisa questo agente [se si ferma l’hub stesso](alerts#se-si-ferma-l-hub-stesso) |
| `KAZAMI_HUB_CONNECT` | A che cosa connettersi al posto dell’indirizzo dell’hub, per esempio `127.0.0.1:443` per un agente accanto all’hub |

### Un server senza Docker

L’agente è un unico programma, quindi può girare anche come servizio systemd. Metti `kazami-agent` in `/usr/local/bin` e il file di servizio già pronto `kazami-agent.service` in `/etc/systemd/system`, poi scrivi l’indirizzo dell’hub e la chiave in `/etc/kazami-agent.env`. Infine esegui `systemctl enable --now kazami-agent`.

### Podman

L’agente vede i container di Podman 4 e successivi come quelli di Docker. Prima attiva sul server il socket di Podman e l’avvio dei container dopo un riavvio della macchina:

```bash
sudo systemctl enable --now podman.socket podman-restart
```

Poi prendi il comando della procedura guidata, sostituisci `docker run` con `sudo podman run` e le righe `--restart` e `docker.sock` con queste:

```bash
  --restart always \
  --security-opt label=disable \
  -v /run/podman/podman.sock:/var/run/docker.sock:ro \
```

La riga `label=disable` serve dove è attivo SELinux: senza, l’agente non può accedere al socket. Se l’agente gira come servizio systemd, basta `KAZAMI_DOCKER_SOCKET=/run/podman/podman.sock` in `/etc/kazami-agent.env`.

**Container di un utente normale.** Ogni utente ha il proprio Podman e l’agente ne guarda uno solo. Esegui `systemctl --user enable --now podman.socket` come quell’utente, collega il socket `/run/user/1000/podman/podman.sock` (con il numero dell’utente al posto di 1000) e aggiungi al comando `--cap-add DAC_OVERRIDE`: senza questo permesso il socket di un altro utente non si può aprire.

### Salute dei dischi

Gli array mdraid e i pool ZFS l’agente li vede subito: se un array ha perso un disco e se è in corso una ricostruzione. Per chiedere a un disco il suo stato di salute (SMART) servono più permessi, quindi questa funzione è disattivata per impostazione predefinita.

- **Un nuovo host**: attiva **Salute dei dischi (SMART)** nella procedura guidata.
- **Il server con l’hub**: esegui di nuovo lo script di installazione con `--smart`.
- **L’agente è già in funzione**: rimuovi il container ed esegui lo stesso comando aggiungendo le righe qui sotto. La chiave e il volume restano gli stessi.

```bash
  --cap-add SYS_RAWIO --cap-add SYS_ADMIN \
  --device-cgroup-rule 'b 8:* r' \
  --device-cgroup-rule 'b 259:* r' \
  --device-cgroup-rule 'c 10:249 r' \
  -e KAZAMI_SMART=true \
```

Per il servizio systemd aggiungi `KAZAMI_SMART=true` a `/etc/kazami-agent.env`, esegui `systemctl edit kazami-agent`, scrivi le righe qui sotto e riavvia il servizio:

```ini
[Service]
CapabilityBoundingSet=CAP_SYS_RAWIO CAP_SYS_ADMIN
```

> **Importante.** `SYS_ADMIN` è un permesso ampio, vicino a quello di un amministratore di sistema. L’agente lo usa solo per leggere, ma se per te è troppo lascia SMART disattivato: array e pool si vedono anche senza.

L’agente interroga i dischi ogni 10 minuti e non sveglia quelli in standby. Finché un disco è in standby, vedi la sua ultima risposta. Con SMART ottieni anche lo spazio e gli errori dei pool ZFS.

I dischi SAS e quelli dietro un controller RAID hardware non sono visibili. I dischi virtuali non hanno uno stato di salute.

### Schede grafiche

- **AMD e Intel** funzionano senza alcuna configurazione. Per Intel l’utilizzo è la quota di tempo in cui la scheda non era in standby.
- **NVIDIA** richiede il driver e NVIDIA Container Toolkit. Attiva **Scheda grafica NVIDIA** nella procedura guidata o aggiungi `--gpus all` al comando. Al servizio systemd basta il driver con il suo programma `nvidia-smi`.

L’agente non sveglia una scheda in standby: il suo utilizzo è zero.

## Pagina dell’host

Apri un host dall’elenco per vedere tutte le sue metriche: CPU, memoria, disco, rete, Load avg e temperatura. Se il server ne ha, anche schede grafiche, ventole e batteria. Il periodo dei grafici si sceglie in cima alla pagina (1h, 6h, 24h, 7g); i dati si aggiornano da soli.

![Pagina dell’host: grafici ed eventi](host.jpg)

Trascina il mouse su un grafico per selezionare un intervallo: viene evidenziato su tutti i grafici e il pulsante **Log di questo intervallo** apre i log dell’host esattamente per quel periodo.

Il pulsante **Ingrandisci** mostra solo quell’intervallo.

I grafici sono uno sotto l’altro su un asse del tempo comune: passa il mouse su uno e vedi che cosa facevano gli altri in quel momento. La linea tratteggiata è lo stesso orario di ieri, oppure di una settimana fa per periodi più lunghi di un giorno. Se l’host non rispondeva, quel tempo è evidenziato in rosso su tutti i grafici.

A destra dei grafici ci sono gli eventi dell’host, i container che lo caricano di più, lo stato dei dischi, i log raccolti e i dati del server.

### Processi

Sotto i grafici di CPU e memoria vedi quali programmi hanno caricato il server. Trascina il mouse su un picco e l’elenco mostra chi l’ha causato, anche se è successo stanotte. Senza una selezione mostra gli ultimi cinque minuti.

- **Una riga è un programma.** Venti processi `php-fpm` in un container sono una sola riga con il numero 20.
- **Accanto al nome** c’è il container con il link, oppure l’unità systemd.
- **CPU** è la media sul periodo scelto, 100% è un core. **Memoria** è il valore massimo nello stesso periodo; ciò che i processi di un programma condividono è contato una volta sola.
- **Solo quelli rilevanti.** L’agente invia i primi dieci per CPU e i primi dieci per memoria, a partire dall’1% di un core o da 50 MB. Se un programma non è nell’elenco, può comunque essere in esecuzione sul server.
- **I processi brevi**, come i passi di una build, si vedono come carico del programma che li ha avviati.

La pagina di un container ha lo stesso elenco, se al suo interno gira più di un programma. Per le dashboard ci sono le metriche pronte **CPU dei processi** e **Memoria dei processi**, e puoi chiedere a Kazami AI: «che cosa caricava db-01 alle tre di notte?».

Per impostazione predefinita l’agente invia solo i nomi dei programmi, perché gli argomenti possono contenere password. Se ti servono gli argomenti, imposta `KAZAMI_PROCESSES=args` sul server stesso. Prima dell’invio l’agente nasconde ciò che somiglia a una password, ma riconoscere ogni dato segreto è impossibile. `KAZAMI_PROCESSES=off` disattiva tutto. Nessuna delle due impostazioni si può cambiare dall’hub.

Quanto i processi leggono e scrivono su disco, il kernel lo comunica solo con il permesso `SYS_PTRACE`: aggiungi `--cap-add SYS_PTRACE` al comando dell’agente. Questo permesso consente di leggere la memoria di qualsiasi programma sul server, quindi non concederlo senza necessità.

### Log dai file

Un programma scrive i log su file e non sullo stdout di un container? L’agente legge anche quelli.

1. Nella pagina dell’host premi **Configura** nella scheda **Log**.
2. Scegli un file tra quelli trovati dall’agente, oppure premi **Aggiungi un file** e inserisci il percorso completo. Può contenere `*` e `?`: `/var/log/nginx/*.log`.
3. Controlla il nome: con quello troverai le righe in **Log**. Se è il nome di un servizio senza container, le righe saranno anche nella pagina di quel servizio.
4. Salva. Dopo mezzo minuto, accanto al file vedi se l’agente lo legge e, se no, perché.

Dai file di nginx, Postgres e MySQL Kazami legge subito i campi: puoi cercare `status:>=500` o contare le righe per `path`. A questo serve l’interruttore sotto il file, basta attivarlo una volta.

- **Le righe vecchie** non vengono inviate: solo l’ultima ora e poi tutto ciò che è nuovo.
- **La rotazione** non fa perdere righe. Con `copytruncate` non comprimere subito la copia (`delaycompress`): da lì l’agente legge le ultime righe. Dopo un riavvio riprende dallo stesso punto.
- **I messaggi su più righe**, come un errore con il suo stack, arrivano come una sola riga.
- **I file compressi** (`.gz`) e quelli binari non vengono letti.
- Un host può avere al massimo 20 percorsi e 100 file.

**Altre cartelle.** L’agente legge solo `/var/log`: altrimenti chi riuscisse a entrare nell’hub potrebbe leggere qualsiasi file del server. Le altre cartelle le consente il proprietario del server, sul server stesso:

- **Un nuovo host**: indicale in **Cartelle con i log** nella procedura guidata.
- **Il server con l’hub**: aggiungi la riga `KAZAMI_LOGS_ALLOW=/srv/shop/logs` a `/opt/kazami/.env` ed esegui lì `docker compose up -d`.
- **Un agente già in funzione**: rimuovi il suo container ed esegui lo stesso comando aggiungendo `-e KAZAMI_LOGS_ALLOW=/srv/shop/logs`. La chiave e il volume restano gli stessi.

L’agente non apre un link che porta fuori da una cartella consentita.

### Dischi e array

La sezione compare quando l’agente conosce dischi, array RAID o pool ZFS. In cima c’è ciò che richiede attenzione.

| Stato | Che cosa significa | Che cosa fare |
| --- | --- | --- |
| **integro** | Tutto a posto | — |
| **senza ridondanza** | L’array o il pool funziona ma non reggerà un altro guasto, oppure il pool ha errori | Sostituisci il disco che è uscito dall’array |
| **prossimo al guasto** | È il disco stesso a dire che è ora di sostituirlo | Controlla il backup e sostituisci il disco |
| **guasto** | L’array o il pool si è fermato | Ripristina i dati |
| **non comunicato** | Il disco non comunica il proprio stato di salute | — |

I settori in attesa di riallocazione e quelli illeggibili sono un brutto segno, anche se il disco si considera integro.

### Spostare o rimuovere un host

Il pulsante **Gestisci** in cima alla pagina lo vede chi può modificare gli host.

- **Progetto dell’host.** I nuovi dati vanno al progetto scelto, i vecchi grafici restano in quello precedente. La scelta fatta qui prevale sulla chiave dell’agente: la chiave decide solo al primo collegamento.
- **Rimuovi host.** L’host sparisce dagli elenchi e il suo agente smette di inviare dati. Le metriche già raccolte restano fino alla fine della loro conservazione.

Se cambi `KAZAMI_HOSTNAME`, l’host resta lo stesso e i vecchi link continuano a funzionare. Nei grafici i dati con il nome precedente restano separati.

## Servizi

Un **servizio** è un programma, per esempio un’API o un database, qualunque sia il numero dei suoi container. Non c’è nulla da configurare, Kazami trova i servizi da solo:

- **Docker Compose e Podman**: un servizio del file compose. Se ha più container sullo stesso server, il servizio resta uno solo.
- **Docker Swarm**: un servizio di uno stack con i suoi container su tutti i server.
- **Un container senza Compose**: un servizio con il nome del container.
- **OTLP**: un programma che invia da sé metriche, log e tracce, riconosciuto dal suo `service.name`.

La pagina di un servizio riunisce richieste, carico di tutti i container e log su un unico asse del tempo. Richieste, errori e tempo di risposta ci sono se il programma invia tracce o metriche HTTP via OTLP. Sotto i grafici trovi gli errori frequenti dei log, a destra gli eventi, gli host, i container e le sorgenti dei dati. **«2 di 3 container attivi»** conta i container trovati da Kazami: uno rimosso sparisce da entrambi i numeri.

### Metriche di database e nginx

Kazami riconosce **PostgreSQL**, **MySQL** e MariaDB, **Redis** e Valkey, e **nginx** dall’immagine del container. Per loro ci sono grafici e regole già pronti: connessioni, query, letture dalla cache, memoria, dimensione dei database.

1. Apri il servizio e premi **Collega le metriche**.
2. Esegui il comando mostrato. Crea un utente che può leggere solo le statistiche, con una password già pronta. Per nginx è un blocco di configurazione.
3. Premi **Verifica**. Se qualcosa non va, Kazami lo dice a parole: nessuna connessione, password errata, permesso mancante.
4. Premi **Mostra i grafici**. Si attivano anche le regole già pronte. Ognuna copre tutti i programmi di quel tipo nel progetto.

Non c’è nulla da installare: il database lo legge l’agente sullo stesso host. Non serve nemmeno pubblicarne la porta.

- **Un programma senza container.** In **Servizi** premi **Aggiungi un servizio**, poi scegli il programma e l’host.
- **Un’immagine personalizzata.** Se Kazami non ha riconosciuto il programma, premi il tipo sotto il nome del servizio e scegli quello giusto. L’etichetta del container `kazami.type=postgres` (`mysql`, `redis`, `nginx`, `none`) fa lo stesso.
- **C’è già un exporter.** Nella finestra premi **Le metriche le raccoglie già un exporter?** e scegli la sua sorgente.
- **Grafici personalizzati.** **Copia nelle dashboard** crea una copia della pagina che puoi modificare. La pagina originale si aggiorna insieme a Kazami.

#### Dove si conserva la password

Di solito è l’hub a conservare la password, cifrata. Se non ti va bene, scegli **In un file sull’host**: metti la password in un file in `/etc/kazami/secrets` e indica a Kazami solo il nome del file. L’agente lo legge e non lo invia mai all’hub. Quando la password cambia, basta correggere il file.

#### Che cosa può fare l’agente

- PostgreSQL, MySQL e Redis vengono letti da exporter Prometheus. Sono già nell’immagine dell’agente e girano solo finché è collegato un database di quel tipo. Se l’agente gira come servizio systemd, estrai l’archivio `kazami-exporters` della release in `/usr/local/lib/kazami-agent`.
- Un exporter non riceve i permessi dell’agente: non ha accesso ai file del server né a Docker. Serve Linux 5.13 o successivo. Con i kernel precedenti al 6.7 le sue connessioni in uscita non sono limitate alla porta del database.
- Non ci sono statistiche delle singole tabelle: in un database grande sono decine di migliaia di serie. Se ti servono, avvia un tuo postgres_exporter e collegalo come sorgente.
- Una tua build dell’exporter si imposta sul server: `KAZAMI_EXPORTER_POSTGRES=/path/to/file`, e allo stesso modo `MYSQL` e `REDIS`. Deve essere un binario statico.

### Un servizio su più server

Se lo stesso file compose gira su due server, Kazami mostra due servizi: di solito sono programmi diversi. Se invece il programma è uno, premi **Unisci** nella pagina del servizio: carico e grafici diventeranno comuni. **Dividi per host** torna indietro. I vecchi link funzionano in entrambi i casi. I servizi di Swarm si uniscono da soli.

### Associare i dati OTLP ai container

Se un programma invia l’id del proprio container (l’attributo `container.id`, che molti SDK aggiungono), Kazami mostra da solo i suoi dati nella pagina del servizio. Altrimenti apri il servizio del programma, premi **Scegli i suoi container** e indica quello giusto. L’icona accanto a una sorgente rimuove il collegamento. La tua scelta prevale su quella automatica.

### Servizi o container nel menu

Nel menu a sinistra c’è uno dei due elenchi, l’altro è nella scheda accanto. Si sceglie in **Impostazioni → Generali → Servizi e container**, per tutta l’organizzazione. Le nuove organizzazioni iniziano con **Servizi**. Se ogni programma ha un solo container, è più comodo **Container**.

## Container

In fondo alla pagina dell’host ci sono i suoi container con le metriche principali. L’elenco di tutti gli host è in **Container**.

Stati dei container:

| Stato | Che cosa significa |
| --- | --- |
| **Attivi** | Tutto a posto. |
| **Unhealthy** | Il container è attivo, ma il suo healthcheck fallisce. |
| **Loop di riavvii** | Il container continua ad andare in crash e a riavviarsi. |
| **In crash** | Il container è terminato con un errore. |
| **Arrestati** | Il container è terminato senza errori o è stato arrestato a mano. |
| **Offline** | L’agente sull’host non risponde, quindi lo stato è sconosciuto. |

Si parla di loop di riavvii quando ce ne sono tre o più in 10 minuti. La colonna **Riavvii** mostra quanti ce ne sono stati nell’ultima ora.

Di un container in crash vedi la causa: il codice di uscita, la memoria esaurita e l’ultima riga del suo output. Se quella riga non va mostrata, assegna al container l’etichetta `kazami.logs=false`.

Un container rimosso sparisce subito dagli elenchi. Uno rimosso dopo un crash resta visibile ancora per un giorno, così non ti sfugge.

Premi su un container per vedere i dettagli, i grafici, i log e gli **Eventi**: avvii, crash e riavvii degli ultimi 30 giorni. Se il container ha un problema in questo momento, il tempo trascorso dall’inizio è evidenziato su tutti i grafici.

### Gestione dei container

Dalla sua pagina un container si può **avviare**, **arrestare** e **riavviare**. Per impostazione predefinita non è possibile: il permesso lo dai tu sul server stesso, e da Kazami non può attivarlo nessuno, nemmeno il proprietario.

- **Un nuovo host**: attiva **Consenti la gestione** nella procedura guidata.
- **Il server con l’hub**: esegui di nuovo lo script di installazione con `--actions`.
- **L’agente è già in funzione**: rimuovi il container dell’agente ed esegui lo stesso comando aggiungendo `-e KAZAMI_ACTIONS=true`. La chiave e il volume restano gli stessi.

I pulsanti li vedono il proprietario, gli amministratori e chi ha un ruolo con il permesso **Gestione dei container**. Un tecnico non ce l’ha per impostazione predefinita. I token API, Kazami AI e gli assistenti via MCP non possono gestire i container.

L’arresto e il riavvio chiedono un secondo clic. Ogni azione finisce nell’**Audit log**: chi ha fatto che cosa e quando e, se non è riuscita, perché. Se l’agente non risponde entro 10 secondi, il comando viene annullato e non sarà eseguito più tardi.

Per vietarlo a un singolo container, assegnagli l’etichetta `kazami.actions=false`. L’hub e l’agente ce l’hanno già. Kazami non può rimuovere i container, cambiarne le impostazioni o aprirvi un terminale.

> **Importante.** Con questo permesso, chi riesce a entrare nell’hub può arrestare i container sul server. Attivalo solo dove serve davvero e chiedi alle persone di attivare l’accesso con il codice.

### Docker Swarm

Installa un agente su ogni server del cluster: ognuno vede solo i container del proprio server. Non c’è nulla da configurare.

- Un container prende il nome dal suo posto nel servizio: `shop_api.2` è il secondo container del servizio `api` dello stack `shop`. Quando Swarm sostituisce un container con uno nuovo, la cronologia e i grafici proseguono con lo stesso nome.
- In **Container** il raggruppamento **Stack** riunisce gli stack di Swarm e i progetti Compose, mentre **Servizio** riunisce tutti i container di un servizio.
- Swarm non riavvia un container in crash, ne crea uno nuovo. Kazami lo conta come riavvio, quindi anche qui si vede un loop di riavvii.
- Questi container non hanno i pulsanti di gestione: al posto di uno arrestato Swarm ne metterebbe subito un altro. Intervieni sul servizio, per esempio con `docker service update --force shop_api`.
- Per vedere il cluster nel suo insieme, con i server, il numero richiesto di container e ciò che non si avvia, attiva i [cluster](clusters). Lì trovi anche come collegare Kubernetes.
