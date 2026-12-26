---
title: Controlli e pagina di stato
description: Come sorvegliare se siti e porte rispondono e come mostrarlo ai clienti.
---

## Che cosa fanno i controlli

Un controllo interroga un indirizzo ogni mezzo minuto e si accorge quando smette di rispondere. La sezione **Controlli** mostra tutti gli indirizzi insieme: lo stato, gli ultimi 30 giorni, il tempo di risposta e la validità residua del certificato.

| Tipo | Che cosa controlla | Esempio di indirizzo |
| --- | --- | --- |
| **Sito** | La pagina risponde con un codice valido e contiene il testo che ti serve | `https://shop.example.com` |
| **Porta** | È possibile connettersi alla porta | `mail.example.com:993` |
| **Ping** | L’indirizzo risponde al ping | `10.0.0.1` |
| **DNS** | Esiste un record con il valore che ti serve | `shop.example.com` |

![La sezione «Controlli»](checks.jpg)

## Aggiungere un controllo

1. Premi **Controlli → Aggiungi controllo**, scegli il tipo e inserisci l’indirizzo.
2. Premi **Prova**: l’hub interroga subito l’indirizzo e mostra il risultato.
3. Premi **Aggiungi**. Tutto il resto può restare com’è.

Per un sito sono validi i codici da 200 a 399. Altri codici e il testo che deve esserci nella pagina si impostano in **Altro**. La connessione a una porta può essere cifrata: in quel caso Kazami sorveglia anche il certificato.

Un singolo errore non significa ancora nulla: l’indirizzo viene interrogato di nuovo dopo due secondi, e solo due errori di fila contano come guasto.

> **Suggerimento.** I controlli li aggiungono gli amministratori del progetto e dell’organizzazione. Li vede chiunque possa vedere gli host del progetto.

## Chi controlla

- **L’hub** vede ciò che vedono i visitatori, se gira su un altro server.
- **Un host** è l’agente sul tuo server. Vede gli indirizzi della sua rete: un pannello di amministrazione, un database, un router. Non serve esporli all’esterno.

L’agente controlla gli indirizzi su internet, sul proprio server e nelle reti a cui il server è collegato. Le altre reti private le consente il proprietario del server con la variabile `KAZAMI_CHECKS_ALLOW`, per esempio `10.0.5.0/24,10.0.7.3`. Il valore `off` vieta del tutto i controlli da questo server. Sul server con l’hub aggiungi questa riga a `/opt/kazami/.env` ed esegui lì `docker compose up -d`.

Quando l’agente non risponde, il controllo mostra **nessun dato** e non un guasto: il sito potrebbe funzionare benissimo. Per l’host che non risponde c’è un alert a parte.

## La pagina di un controllo

- **Disponibilità e tempo di risposta** nel periodo scelto. La linea tratteggiata è lo stesso orario di ieri.
- **Da cosa è composto** il tempo di risposta di un sito: DNS, connessione, TLS, attesa e download. Si vede che cosa è lento, la rete o il programma stesso.
- **Disponibilità per giorno** negli ultimi 90 giorni. La quota si calcola sui controlli effettuati. I giorni in pausa e quelli senza dati non contano.
- **Quando non rispondeva**: la causa, l’inizio e la durata di ogni guasto.

Durante una manutenzione premi **Sospendi**: il controllo non rovinerà le statistiche e non invierà alert.

## Alert

Ogni organizzazione ha già due regole: **L’indirizzo non risponde** e **Certificato in scadenza**. La prima avvisa di un guasto entro un minuto. La seconda avvisa con due settimane di anticipo; se il certificato ha una validità breve, quando ne resta un quarto. Si possono modificare come [le altre regole](alerts).

I numeri dei controlli sono normali metriche, quindi puoi aggiungerli a una dashboard:

| Metrica | Che cosa significa |
| --- | --- |
| `probe_success` | 1: l’indirizzo risponde, 0: non risponde |
| `probe_duration_seconds` | Quanto ha impiegato a rispondere |
| `probe_http_duration_seconds` | Lo stesso tempo diviso per fasi, etichetta `phase` |
| `probe_http_status_code` | Il codice di risposta |
| `probe_ssl_earliest_cert_expiry` | Quando scade il certificato |

Ognuna ha le etichette `check` (il nome), `target` (l’indirizzo), `kind`, `from` (chi controlla) e `project`.

## La pagina di stato

È una pagina aperta per clienti e colleghi: non devono accedere a Kazami. Creala in **Controlli → Pagine di stato**, scegli i controlli e dai loro nomi chiari.

La pagina mostra che cosa funziona adesso, la disponibilità per giorno e i guasti degli ultimi 30 giorni. **Non** mostra indirizzi, cause dei guasti, progetti e host. Si aggiorna da sola una volta al minuto.

L’indirizzo della pagina è `/status/` più il nome che hai impostato. Una pagina nascosta non si apre nemmeno con il link. Queste pagine le creano gli amministratori dell’organizzazione.

> **Importante.** La pagina è servita dall’hub stesso. Se l’hub non funziona, non si apre nemmeno la pagina: tieni quindi l’hub separato da ciò che sorveglia.

## Disattivare del tutto i controlli

Se i controlli non servono, il proprietario dell’hub li disattiva in **Impostazioni → Dati e backup → Funzionalità**, per tutte le organizzazioni insieme. Allora:

- l’hub e gli agenti non interrogano più gli indirizzi;
- spariscono la sezione **Controlli**, le regole già pronte e i risultati nella ricerca;
- gli alert aperti dei controlli si chiudono senza un messaggio di ripristino: nessuno sa se l’indirizzo risponde;
- la pagina di stato dice di essere disattivata.

Le impostazioni dei controlli e delle pagine e la cronologia restano. Quando riattivi i controlli, nei grafici c’è un vuoto per quel periodo.

## Se un controllo non funziona

| Che cosa dice | Che cosa fare |
| --- | --- |
| **Non è consentito controllare questo indirizzo** | L’indirizzo è in una rete privata a cui il server non è collegato. Consentilo in `KAZAMI_CHECKS_ALLOW` |
| **Il sistema non consente il ping** | Esegui `sysctl -w net.ipv4.ping_group_range="0 2147483647"` sul server |
| **L’agente va aggiornato** | Per i controlli serve un agente della nuova versione, vedi [aggiornamento](install) |
| **Il certificato è firmato da un’autorità sconosciuta** | Se il certificato è autofirmato o di una tua CA, attiva **Non verificare chi ha firmato il certificato** |
