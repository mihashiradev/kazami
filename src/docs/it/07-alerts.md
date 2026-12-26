---
title: Alert e notifiche
description: Come funzionano le regole, che cosa fare quando scatta un alert e dove arrivano le notifiche.
---

## Come funzionano gli alert

Una **regola di alert** è una condizione su una metrica o sui log, per esempio «disco pieno oltre il 90% da più di 5 minuti» oppure «nei log c’è `database connection failed`». L’hub valuta le regole di continuo.

| Stato | Che cosa significa |
| --- | --- |
| **In attesa** | La condizione è soddisfatta, ma non ancora da abbastanza tempo. La notifica non parte. |
| **Scattati** | La condizione persiste: la notifica è stata inviata. |
| **In carico** | Qualcuno si sta occupando dell’alert. Gli altri vedono chi. |
| **Silenziati** | Le notifiche dell’alert sono sospese per un po’. |

Quando la condizione non è più soddisfatta, l’alert si chiude da solo e arriva la notifica «Risolto».

![Alert](alerts.jpg)

## Che cosa fare quando scatta un alert

1. Apri l’alert: vedi il grafico della metrica o la riga del log, l’host e la cronologia.
2. Premi **Prendi in carico**, così i colleghi sanno che qualcuno se ne sta già occupando.
3. Risolvi il problema. Se ci vuole tempo, premi **Silenzia** per un’ora o fino al mattino, così le notifiche non disturbano.

> **Importante.** Il silenzio sospende solo le notifiche. Nell’interfaccia l’alert resta scattato finché il problema non sparisce.

## Regole già pronte

Ogni organizzazione inizia con nove regole: un host non risponde, un disco è pieno oltre il 90%, un disco o un array è guasto, la memoria di un container si sta esaurendo, un container continua a riavviarsi, un healthcheck fallisce, un programma non fornisce metriche, un [indirizzo](checks) non risponde, un certificato è in scadenza. Si possono tutte modificare, disattivare o eliminare. Finché non ci sono canali, gli alert si vedono solo in Kazami.

In un’organizzazione creata con una versione precedente la regola sui dischi può mancare. Aggiungila tu: in una nuova regola scegli il modello **Salute dei dischi**.

In fondo all’elenco ci sono le verifiche dell’hub su sé stesso: lo spazio sul suo disco, gli archivi dei dati, i canali che non consegnano i messaggi e le regole con errori. Non si possono disattivare, ma si possono silenziare.

## Regole

**Alert → Regole → Nuova regola**. Scegli una metrica e una soglia oppure scrivi un’espressione PromQL. Poi imposta:

- **Quali dati controllare**: quelli di tutta l’organizzazione o di un solo progetto. Le regole di un progetto possono modificarle anche i suoi amministratori;
- **Gravità**: Critico, Avviso o Info;
- **Per almeno**: per quanto tempo la condizione deve persistere prima che l’alert scatti;
- **Testo della notifica**: puoi usare `{{host}}`, `{{value}}` e qualsiasi altra etichetta.

L’editor mostra subito se la regola sarebbe scattata sui dati delle ultime ore.

## Alert sui log

In una nuova regola scegli **Che cosa controllare → Parole nei log** e aggiungi parole o frasi. L’alert scatta quando nei log arriva una riga che ne contiene almeno una. Maiuscole e minuscole non contano.

| Scrivi | Trova |
| --- | --- |
| `connection reset` | Le righe con questa frase |
| `5**` | 500, 502, 503 e altri numeri di tre cifre che iniziano con 5, ma non 5432 e non 512ms |
| `user * not found` | Qualsiasi parola al posto dell’asterisco isolato |

- **Tranne le righe con**: le parole per cui una riga non conta.
- **Quante righe e in quanto tempo**: per esempio 10 righe in 5 minuti, se un singolo errore non è ancora un problema.
- **Livello, container, servizi, host**: dove cercare. Vuoto significa ovunque.

Le righe di ogni container e servizio si contano separatamente, e ognuno ha il proprio alert. L’alert si chiude da solo quando nel tempo scelto le righe scendono sotto la soglia. La regola vede solo le righe nuove; accanto vedi che cosa avrebbero dato le ultime ore.

La notifica contiene la riga stessa e un link che apre i log in quel punto, con le righe intorno.

> **Importante.** La riga del log arriva al canale così com’è. Se nei tuoi log possono esserci password o dati personali, scegli con attenzione parole e canali.

### Alert su un conteggio

Quando conta un numero e non le parole, scegli **Che cosa controllare → Conteggio** e scrivi una query con una sola funzione, come nella sezione **Log**:

```text
level:error | count by name
name:api | p95(duration_ms) by path
```

L’hub ripete il conteggio ogni 30 secondi sull’intervallo scelto, per esempio gli ultimi 5 minuti, e lo confronta con la soglia. Con `by` ogni gruppo ha il proprio alert. I valori con unità come `1.5s` e `2KB` si confrontano in secondi e byte: per «più di 200 ms» la soglia è 0.2. I numeri senza unità, come `duration_ms=200`, si confrontano così come sono: la soglia è 200. Il link nella notifica apre questo conteggio per lo stesso periodo.

## Notifiche

Nella scheda **Notifiche** di **Alert** decidi dove arrivano gli alert e a chi.

- **Canali**: Telegram, Slack, Discord, Microsoft Teams, Mattermost, Matrix, ntfy, Gotify, Pushover, email, webhook, PagerDuty e incident.io. Ognuno ha la propria lingua dei messaggi. Il pulsante **Test** invia un messaggio di prova.
- **Route**: decidono quale alert va in quale canale. Per esempio, i critici di Produzione vanno su Telegram ai reperibili, gli altri in uno Slack comune. L’alert percorre le route dall’alto in basso e va alla prima che corrisponde. Se non ne corrisponde nessuna, segue la route **Predefinita**.
- **Registro**: che cosa è stato inviato, dove e quando, negli ultimi 30 giorni.

> **Importante.** A un nuovo canale non arriva nulla finché non lo aggiungi ad almeno una route.

Gli alert simili arrivano in un solo messaggio. Finché un alert è scattato e nessuno l’ha preso in carico, la route invia promemoria.

Se un canale non risponde, l’hub continua a provare per 40 minuti. Un canale che non consegna i messaggi si vede in **Notifiche** e diventa a sua volta un alert.

### Telegram

1. Crea un bot con @BotFather e copia il suo token.
2. Aggiungi il bot a un gruppo o rendilo amministratore di un canale.
3. Nel canale di notifica inserisci il token e la chat: `@channel_name` o un numero come `-1001234567890`.

### Altri servizi di messaggistica

| Canale | Che cosa serve |
| --- | --- |
| Slack, Discord, Mattermost | L’indirizzo di un webhook in ingresso, dalle impostazioni del canale |
| Microsoft Teams | Un indirizzo da Workflows: il modello «Send webhook alerts to a channel» |
| Matrix | L’indirizzo del server, l’ID di una stanza come `!abc:example.com` e il token di un bot. Prima invita il bot nella stanza |
| ntfy | L’indirizzo del server e un topic. Sul server pubblico ntfy.sh chiunque conosca il nome di un topic può leggerlo, quindi sceglilo lungo |
| Gotify | L’indirizzo del server e il token di un’applicazione |
| Pushover | La chiave di un utente o di un gruppo e il token di un’applicazione |

In ntfy, Gotify e Pushover gli alert critici hanno priorità alta.

### Webhook

Per ogni alert l’hub invia un `POST` con JSON. Se è impostato un secret, l’header `X-Kazami-Signature` contiene `t=<time>,v1=<signature>`: un HMAC-SHA256 della stringa `<time>.<body>`. Per gli alert sui log, `alert.line` contiene la riga stessa, l’ora e la sorgente.

### Se si ferma l’hub stesso

Tutti gli alert li invia l’hub, quindi non può avvisare del proprio arresto. Lo fa un agente su un altro server, ne bastano uno o due.

Si imposta nella procedura guidata **Host → Aggiungi host**: attiva **Se l’hub si ferma** e seleziona i canali già configurati oppure inserisci un altro indirizzo. Le chiavi dei canali finiscono nel comando, perciò può consegnarle solo chi ha il permesso di modificare i canali, e nel registro delle modifiche ne resta traccia. L’email qui non funziona: un agente non ha un server di posta. Se in seguito modifichi un canale, crea di nuovo il comando.

Se l’agente è già in funzione, aggiungi queste variabili al comando che lo avvia.

```bash
-e KAZAMI_WATCH_TELEGRAM_TOKEN=123456:AA... \
-e KAZAMI_WATCH_TELEGRAM_CHAT=-1001234567890 \
-e KAZAMI_WATCH_LANG=it \
```

| Variabile | Significato |
| --- | --- |
| `KAZAMI_WATCH_TELEGRAM_TOKEN`, `KAZAMI_WATCH_TELEGRAM_CHAT` | Il token di un bot e la chat, gli stessi di un canale Telegram |
| `KAZAMI_WATCH_WEBHOOK` | Un indirizzo per un `POST` con JSON, nella stessa forma inviata dall’hub. Al posto di Telegram o insieme |
| `KAZAMI_WATCH_CHANNELS` | Canali dell’hub in una sola parola, la prepara la procedura guidata |
| `KAZAMI_WATCH_AFTER` | Per quanto tempo l’hub deve tacere, `3m` per impostazione predefinita |
| `KAZAMI_WATCH_LANG` | Lingua dei messaggi, per esempio `it`; `en` per impostazione predefinita |

Controlla che i messaggi arrivino:

```bash
docker exec kazami-agent kazami-agent watch-test
```

L’agente interroga l’hub ogni 20 secondi e scrive una volta quando smette di rispondere e una volta quando torna. Due agenti inviano due messaggi, ma se uno perde la propria connessione, l’altro vede ancora l’hub. Ciò che imposti a mano sul server resta lì, l’hub non lo conosce.

> **Importante.** Un agente sullo stesso server dell’hub si ferma insieme a esso. In Kubernetes non funziona: usa un agente su un server esterno al cluster.

## Messaggi personali

**Profilo → Le mie notifiche**: email, messaggi Telegram e notifiche sullo schermo che ricevi solo tu. Per impostazione predefinita sono disattivate.

- Per Telegram premi **Collega**, apri il bot e premi Start. L’organizzazione deve avere un canale Telegram attivo.
- **In questo browser**: notifiche sullo schermo anche quando Kazami è chiuso. Si attivano separatamente su ogni dispositivo.
- **Solo i miei progetti** esclude gli alert dei progetti di cui non fai parte.
- **Ore di silenzio**: arrivano solo gli alert critici, gli altri aspettano la fine dell’orario.

### Sul telefono

Apri Kazami sul telefono e attiva **Profilo → Le mie notifiche → In questo browser**. Il pulsante **Test** invia un messaggio di prova. Su iPhone o iPad premi prima **Condividi → Aggiungi alla schermata Home** e apri Kazami da lì: altrimenti iOS non consente le notifiche. Serve iOS 16.4 o successivo.

Un tocco sulla notifica apre l’alert. Se esci da Kazami su un dispositivo, si disattivano anche le sue notifiche.

> **Importante.** All’hub serve HTTPS con un certificato riconosciuto: con `--tls-self-signed` i browser non attivano le notifiche. A consegnarle sono i servizi di Google, Apple e Mozilla, quindi l’hub deve avere accesso a internet. Il testo è cifrato, può leggerlo solo il tuo dispositivo.
