---
title: Metriche, log, tracce e dashboard
description: Dove trovare i tuoi dati, come filtrare i log, analizzare una richiesta lenta e costruire una dashboard.
---

## Metriche

La scheda **Metriche** in **Dashboard** permette di esplorare tutte le metriche che arrivano all’hub. Le query si scrivono in PromQL, il linguaggio di Prometheus. Mentre scrivi, l’editor suggerisce i nomi delle metriche e delle etichette.

Non conosci PromQL? Parti dal catalogo delle metriche a sinistra: scegli una metrica e Kazami compone la query per te. Puoi modificarla anche senza PromQL: il pulsante **Builder** nella riga della query apre i campi Metrica, Condizioni, Funzione e Aggrega. Campi e testo sono collegati: se cambi uno, cambia anche l’altro. Una query troppo complessa per il builder resta testo.

## Log

**Log** raccoglie le righe di log di host, container e sorgenti OTLP.

![Ricerca nei log](logs.jpg)

- **Livelli**: Errori, Avvisi, Info, Debug. Di solito conviene iniziare dagli errori.
- **I filtri** a sinistra: host, container e sorgenti. Il numero accanto a ognuno indica quante righe corrispondono.
- **L’istogramma** in alto mostra quando i log sono aumentati. Seleziona un intervallo per restringere la ricerca a quel periodo.
- Premi su una riga per aprire a destra i suoi campi e le righe vicine.

### Come cercare

La ricerca trova parole intere. Una riga deve contenere tutte le parole della query.

| Query | Che cosa trova |
| --- | --- |
| `timeout db` | Le righe con entrambe le parole |
| `"connection reset"` | La frase esatta |
| `time*` | Le parole che iniziano con time |
| `*eout` | Una parte di parola in qualsiasi posizione. È più lento, quindi scegli un periodo più breve |
| `-healthcheck` | Le righe senza questa parola |
| `host:db-01,db-02 level:error` | Filtri: `host`, `level`, `project`, `type`, `name`. Il meno davanti esclude |
| `trace_id:4bf92f…` | Tutte le righe di una richiesta |
| `status:>=500 took:>1.5s` | Le righe in cui un campo è maggiore o minore: `>`, `>=`, `<`, `<=`. Riconosce `ms`, `s`, `KB`, `MB` |
| `path:=/cart` | Il campo ha esattamente questo valore. `path:*` significa che il campo è presente |
| `/time.?out/` | Un’espressione regolare, anche questa lenta |

Maiuscole e minuscole non contano per le parole scritte nel modo consueto: `timeout`, `Timeout` e `TIMEOUT` sono la stessa cosa. Una parola come `PaymentError` va scritta esattamente come appare nel log.

### Come contare le righe

L’interruttore **Conteggio** accanto alla ricerca mostra numeri al posto delle righe: quante sono, chi ne ha di più e come sono cambiate. Scegli che cosa mostrare in **Mostra**, il campo in **Dividi per** e il **Periodo**. Puoi anche scriverlo nella casella di ricerca dopo un `|` e premere Invio:

```text
level:error | count by name
status:>=500 | top 10 path
name:api | p95(duration_ms) by path every 5m
```

| Passaggio | Che cosa fa |
| --- | --- |
| `count` | Il numero di righe. `count(field)` conta solo le righe che hanno il campo |
| `uniq(field)` | Il numero di valori diversi |
| `sum`, `avg`, `min`, `max` | La somma, la media, il minimo e il massimo dei numeri in un campo |
| `p50` … `p99` | I percentili: `p95(duration)` è il valore che il 95% delle righe non supera |
| `by field, field` | Divide per campi, al massimo quattro insieme |
| `every 5m` | Mostra l’andamento: `30s`, `5m`, `1h`, `1d` o `auto` |
| `top 10 field` | I dieci valori più frequenti |
| `sort by count asc`, `limit 20` | L’ordine e il numero di righe nel risultato |

Il risultato è un numero, delle barre, una tabella o linee nel tempo. Premi su una riga o una barra per aprire i log con quella condizione.

Un conteggio su tutti i log di un periodo lungo richiede fino a mezzo minuto. Un filtro per container, host o livello lo rende molto più veloce.

### Che cosa fare con un conteggio

Il pulsante **Salva** accanto alla ricerca trasforma una query in qualcosa che lavora anche senza di te:

- **Query** si riapre dall’elenco **Salvate** insieme ai suoi filtri. La vedi solo tu, oppure le persone di un progetto, oppure tutta l’organizzazione.
- **Widget della dashboard** è lo stesso conteggio accanto ai tuoi grafici. Il periodo è quello della dashboard.
- **Alert** ti avvisa quando il numero supera una soglia: «il p95 è oltre 2 secondi», «più di 100 errori in 5 minuti».
- **Metrica** fa contare all’hub le nuove righe man mano che arrivano e conserva i numeri come una normale metrica del progetto.

Una metrica dura più a lungo dei log e il suo grafico si apre subito anche su un mese. Il numero di righe e la somma diventano un counter: `increase(log_errors_total[5m])` ne mostra la crescita. Le altre funzioni danno un valore al minuto. Una metrica parte da quando la crei, le righe vecchie non ci entrano. Un progetto può avere al massimo 20 di queste metriche, con un massimo di 1000 serie ciascuna: non dividere per campi come `request_id`. Per creare metriche serve il permesso di modificare metriche e log.

L’icona di download sopra il risultato lo salva in CSV o JSON.

### Campi nelle righe

Kazami legge da solo i campi da JSON e dalle coppie `key=value`. Puoi usarli subito per cercare e contare, anche nelle righe vecchie. Tutti i campi sono elencati nei dettagli della riga: l’imbuto lascia solo le righe con lo stesso valore, il simbolo di somma conta le righe per quel campo.

Se la riga è testo semplice, spiega una volta che cosa c’è e dove:

1. Apri la riga e premi **Campi dalla riga**.
2. Fai clic su una parola o seleziona una parte della riga con il mouse e dalle un nome: `ip`, `path`, `status`.
3. Controlla la tabella sotto: mostra che cosa verrà trovato nelle righe vicine. Salva.

Ottieni un pattern come `<ip> - "<method> <path>" <status>`. Vale per tutte le righe di questo container, file o servizio nel progetto. Per le righe standard di nginx, Postgres e MySQL c’è un pattern pronto: Kazami lo propone nella stessa finestra. Per creare pattern serve il permesso di modificare metriche e log.

### Quali log vengono raccolti

L’agente invia i log dei container e il journal di sistema del server dal momento in cui si è collegato. Entrambi si possono disattivare nella pagina dell’host: **Log → Configura**. Lì si scelgono anche i [file di log](hosts#log-dai-file). L’etichetta `kazami.logs=false` esclude un singolo container.

I programmi senza agente inviano i log via OTLP con una chiave creata in **Sorgenti**.

Quando sul disco dell’hub resta meno di 1 GB libero, l’hub smette di accettare log e tracce e continua a scrivere le metriche. Gli agenti conservano le loro righe e le inviano quando torna lo spazio.

> **Suggerimento.** Gli errori nei log dell’ultima ora si vedono già nella Panoramica. Premi sul contatore per aprire questa sezione con il filtro giusto.

## Tracce

Una **traccia** è il percorso di una richiesta attraverso i tuoi programmi. È fatta di passi, gli **span**: ricevere la richiesta, interrogare il database, chiamare un altro servizio. La traccia mostra quale passo è stato lento o è fallito.

Le tracce arrivano dai programmi con OpenTelemetry; come collegarli è spiegato in [Sorgenti di dati](sources#tracce). Se sull’hub le tracce sono disattivate, la sezione non è nel menu.

### Trovare una richiesta

La mappa in alto mostra le richieste nel tempo: più una cella è in alto, più le richieste sono durate; più è scura, più sono numerose; in quelle rosse ci sono errori. Trascina il mouse sulla mappa e l’elenco si restringe a quel periodo e a quella durata.

- **Richieste** mostra solo l’inizio del lavoro in ogni programma. **Tutti gli span** aggiunge i passi interni: query al database, chiamate ad altri servizi.
- **Più lente** mette in cima le più lunghe.
- **Operazioni** è un riepilogo: quante volte è stata eseguita ognuna, la quota di errori e il tempo di risposta.

| Ricerca | Che cosa trova |
| --- | --- |
| `orders` | Le operazioni con questa parola nel nome |
| `http.route:/cart` | Il valore di un attributo. `*` alla fine sta per qualsiasi continuazione, `db.query.text:*` significa che l’attributo è presente |
| `duration:>500ms` | Gli span più lunghi di mezzo secondo |
| `http.response.status_code:>=500` | Le risposte con codice 500 e superiori |
| `status:error -service:auth` | Quelle con un errore, ma non nel servizio auth |

### Leggere una traccia

Ogni riga è un passo, la barra mostra quando è iniziato e quanto è durato. I passi interni a un altro passo sono spostati a destra, il colore indica il servizio. La barra **Lavoro proprio** dice dove è andato il tempo: l’attesa di altri servizi non è compresa.

Premi su un passo per vedere l’errore, il testo della query al database e tutti gli attributi. Il pulsante **Vai all’errore** porta al primo passo fallito. Trascina il mouse sulla scala in alto per ingrandire una parte della richiesta.

Se la richiesta è passata per un progetto a cui non hai accesso, i suoi passi non si vedono e in quel punto c’è un segno.

### Dalla traccia ai log e ritorno

Sotto i passi ci sono le righe di log della richiesta, se il programma vi scrive il `trace_id`. OpenTelemetry lo fa da solo quando anche i log passano da lì. Nella sezione **Log** una riga di questo tipo ha il pulsante **Traccia**.

Nella pagina di un servizio trascina il mouse su una parte del grafico e premi **Tracce** per aprire le richieste di quel periodo.

## Dashboard

Una dashboard è una tua pagina di grafici per un compito preciso: «Postgres su db-01», «Vendite in produzione».

1. **Dashboard → Nuova dashboard**, poi indica nome e tag.
2. **Aggiungi widget**: grafico, numero, indicatore, tabella, classifica, log o testo.
3. Per il widget scegli una metrica pronta, scrivi PromQL o conta le righe di log. Etichette e unità si impostano da sole.

La stella aggiunge la dashboard a **Dashboard preferite**: comparirà nel menu a sinistra.

### Dashboard già pronte

Ogni organizzazione ha già tre dashboard basate sui dati dell’agente: **Tutti gli host**, **Host** e **Container**. Puoi modificarle o eliminarle; quelle eliminate non tornano. Nella configurazione iniziale e nel modulo di una nuova organizzazione puoi rinunciarvi.

### Sezioni

Il widget **Titolo** è il nome di una sezione a tutta larghezza, con gli altri widget sotto. È utile quando i widget sono molti.

### Scegliere l’host sopra la dashboard

In **Proprietà e variabili** aggiungi una variabile, per esempio **Host**. Sopra la dashboard compare un elenco: le query dei widget lo usano come `host=~"$host"`, i conteggi nei log come `host:$host`. Il valore scelto finisce nell’indirizzo della pagina, quindi puoi inviare il link a un collega.

Si può scegliere anche in base a qualsiasi altra etichetta. Prendi **Valori di un’etichetta**, inserisci l’etichetta, per esempio `instance`, e la metrica in cui cercarla: `node_uname_info`. Nelle condizioni della metrica puoi usare le variabili che la precedono: `node_uname_info{job="$job"}` propone solo le macchine del `job` scelto.

Ci sono sempre altre due variabili: `$window` è un intervallo adatto a `rate`, `$range` è tutto il periodo sullo schermo.

### Chi vede una dashboard

Una dashboard senza progetto la vede chiunque possa vedere le dashboard dell’organizzazione. Se ha un **Progetto**, la vede solo chi ha accesso a quel progetto. I dati nei widget sono sempre limitati dai permessi di chi guarda, quindi nella stessa dashboard due persone possono vedere host diversi.

### Spostare una dashboard su un altro hub

**Scarica file** nel menu della dashboard la salva in JSON, **Scarica tutte** nell’elenco salva tutte le dashboard che puoi vedere. Il file non contiene né autori né dati, solo com’è fatta la dashboard.

**Importa** nell’elenco delle dashboard accetta un file di questo tipo. Puoi anche trascinarlo sulla pagina o incollarne il testo. Prima di salvare vedi come appare la dashboard con i tuoi dati e che cosa qui non c’è:

- **Un progetto, un host, un container, un servizio o una sorgente di log.** Scegli il tuo, mostrali tutti o lascia il nome del file: il widget inizierà a funzionare quando comparirà un host con quel nome.
- **Una metrica senza dati.** Il widget resta e la mostra appena arrivano i dati.
- **Un tipo di widget o un campo che questa versione non conosce.** Il file viene rifiutato e vedi perché. Di solito basta aggiornare l’hub.

Se esiste già una dashboard con questo nome, puoi sostituirla. Il suo progetto e i preferiti non cambiano, e l’audit log mostra che cosa è stato modificato.

### Spostare una dashboard da Grafana

**Importa** riconosce da solo un file di Grafana, sia nel formato vecchio sia in quello nuovo. Esporta la dashboard da Grafana in JSON o prendi un file da grafana.com. L’hub non si connette mai a grafana.com.

Prima di salvare vedi che cosa è successo a ogni pannello: importato per intero, in parte o escluso, e perché.

| In Grafana | In Kazami |
| --- | --- |
| Time series, Graph | Grafico |
| Stat, Gauge, Bar gauge, Pie chart, Table | Numero, indicatore, barre, ciambella, tabella |
| State timeline, Status history | Griglia di stato |
| Text | Testo senza HTML |
| Righe e schede | Titoli |
| Variabili da `label_values` e `query_result` | Variabili **Valori di un’etichetta** |
| `$__rate_interval`, `$__interval`, `$__range` | `$window` e `$range` |

- **Non vengono importati:** pannelli di Loki, SQL e altre sorgenti, heatmap, plugin, trasformazioni, pannelli ripetuti, annotazioni e alert.
- **Nell’elenco sopra la dashboard** si sceglie un valore oppure tutti, non alcuni.
- **Più di 60 widget** non stanno in una dashboard, quindi una grande viene divisa in più dashboard secondo le sue sezioni.
- **Metriche.** Una dashboard mostra ciò che c’è in Kazami. Per esempio, a una dashboard per `node_exporter` servono le metriche `node_*`, mentre l’agente Kazami scrive `host_*`. Prima di salvare vedi quali metriche mancano e che cosa le scrive. Collegale in **Impostazioni → Sorgenti di dati**.

### Conservare le dashboard in Git

L’API fa le stesse cose. Crea un token in **Impostazioni → Token API** con il permesso di modificare le dashboard.

```bash
API=https://kazami.example.com/api/v1/orgs/acme/dashboards
AUTH='Authorization: Bearer kz_api_…'

# Scaricare
curl -s -H "$AUTH" $API/export > dashboards.json

# Vedere che cosa succederebbe: non viene salvato nulla
jq '{file: ., dryRun: true}' dashboards.json |
  curl -s -H "$AUTH" -H 'Content-Type: application/json' -d @- $API/import > plan.json

# Sostituire quelle che esistono e aggiungere le altre
jq --slurpfile plan plan.json '{file: ., to: [$plan[0].dashboards[].same | if . then {replace: .id, version} else {} end]}' dashboards.json |
  curl -s -H "$AUTH" -H 'Content-Type: application/json' -d @- $API/import
```

Nella risposta alla prova, `missing` è ciò che qui non c’è e `known` è ciò tra cui scegliere. Scrivi le sostituzioni in `names`: `{"host": {"db-01": "pg-1"}}`, oppure `"all"` per mostrare tutto.

### Se due persone modificano la stessa dashboard

Le modifiche si salvano subito. Se un collega ha cambiato la dashboard prima di te, la tua ultima modifica non viene scritta: Kazami mostra la versione aggiornata e te lo dice. Ripeti la modifica su quella.

## Ricerca in tutto Kazami

<kbd>Ctrl</kbd> <kbd>K</kbd> (<kbd>⌘</kbd> <kbd>K</kbd> su Mac) trova host, servizi, container, alert, dashboard, sorgenti, progetti, persone, sezioni delle impostazioni e articoli della guida. Cerca per parte del nome, indirizzo IP, immagine del container o tag. Tra i risultati c’è solo ciò a cui hai accesso.
