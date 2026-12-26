---
title: Impostazioni e accessi
description: Utenti, ruoli, accesso SSO, posta, conservazione dei dati, backup e registro delle modifiche.
---

Le impostazioni dell’organizzazione sono disponibili agli amministratori e al proprietario: **Impostazioni** in fondo al menu a sinistra.

![Impostazioni → Generali](settings.jpg)

## Generali

- **Organizzazione**: nome, URL pubblico dell’hub, email di contatto.
- **Lingua**: la lingua dell’interfaccia, una di 15. È un’impostazione personale e vale in questo browser.
- **Ora**: fuso orario, primo giorno della settimana, formato dell’ora.
- **Panoramica**: quale vista della pagina iniziale usi.
- **Servizi e container**: quale dei due elenchi compare nel menu di tutta l’organizzazione, vedi [Host, servizi e container](hosts).
- **Server di posta**: da qui passano inviti, reimpostazioni della password e notifiche. Salva le impostazioni e premi **Invia un’email di prova**. Se cambi l’indirizzo del server, la password va inserita di nuovo.
- **Hub**: la versione e gli indirizzi per agenti e programmi. I proprietari dell’hub vedono anche quanto occupano i dati e quanto spazio resta sul disco, vengono informati delle nuove versioni e possono cambiare il livello di dettaglio del log. Come aggiornare è spiegato in [Installazione e aggiornamento dell’hub](install).

## Utenti e ruoli

**Utenti → Invita**: inserisci gli indirizzi email e il ruolo. L’invito arriva per email.

Ruoli nell’organizzazione:

| Ruolo | Che cosa può fare |
| --- | --- |
| **Proprietario** | Accesso completo, compresa l’eliminazione dell’organizzazione. |
| **Amministratore** | Tutto tranne la proprietà dell’organizzazione. |
| **Tecnico** | Host, dashboard, regole, risposta agli alert. Non può gestire i container. |
| **Lettore** | Può solo vedere grafici, log e alert. |

In **Ruoli e permessi** puoi creare un ruolo tuo e scegliere per ogni area **Nessun accesso**, **Lettura** o **Modifica**.

## Accesso SSO

**Accesso SSO** collega Keycloak, Okta, Google Workspace, Azure AD e altri provider via OIDC o SAML. Dopo la configurazione premi **Verifica**: Kazami proverà ad accedere come utente di prova.

> **Importante.** L’accesso con password si può disattivare in **Sicurezza**, ma solo dopo una verifica SSO riuscita: altrimenti non potrà accedere nessuno.

## Sicurezza

Lunghezza della password, secondo fattore obbligatorio, durata della sessione e accesso per IP. Qui si imposta anche per quanto tempo conservare il registro delle modifiche.

## Registro delle modifiche

La pagina **Audit log** mostra chi ha modificato che cosa nell’organizzazione, oltre agli accessi riusciti e a quelli rifiutati. Le voci si filtrano per persona, argomento e periodo. Per le modifiche alle impostazioni si vedono il valore vecchio e quello nuovo. **Scarica CSV** esporta ciò che hai filtrato.

## Dati

- **Conservazione**: per quanti giorni tenere metriche, log e tracce. Un progetto può avere una propria durata per metriche e log.
- **Funzionalità**: che cosa è attivo per tutto l’hub e per tutte le sue organizzazioni. Si scelgono la prima volta nella configurazione iniziale e si cambiano qui. Questo blocco lo vedono i proprietari dell’organizzazione creata per prima.
  - **[Tracce](data#tracce)**. Se sono disattivate, la sezione sparisce dal menu e l’hub rifiuta le tracce dei programmi. Quelle già salvate restano fino alla loro scadenza; **Elimina adesso** le cancella subito.
  - **[Controlli di uptime](checks)**. Se sono disattivati, nessuno interroga gli indirizzi e non ci sono più nemmeno la sezione, le regole già pronte e le pagine di stato. Le impostazioni e la cronologia restano.
  - **[Cluster](clusters)**. Mostrano Docker Swarm e Kubernetes nel loro insieme. Se li disattivi, spariscono la sezione e le regole già pronte; host e servizi restano come tutti gli altri.
- **Downsampling delle vecchie metriche**: i punti più vecchi della durata scelta vengono sostituiti con medie su 5 minuti o su un’ora. I grafici su più mesi si caricano prima e occupano molto meno spazio. I massimi si conservano a parte, quindi `max_over_time` mostra ancora i picchi brevi.

Nelle nuove organizzazioni il downsampling è attivo: dopo 7 giorni, con un passo di 5 minuti. Nelle organizzazioni che esistevano prima dell’aggiornamento devi attivarlo tu.

> **Importante.** Dopo il downsampling i punti originali non si possono recuperare. Per questo l’hub chiede conferma quando lo attivi e quando scegli una durata più breve.

## Backup

Un backup è una copia di tutto l’hub: impostazioni, metriche e log di tutte le organizzazioni. Lo gestiscono i proprietari dell’organizzazione creata per prima.

1. Compila **Storage dei backup**: Amazon S3, Cloudflare R2 o qualsiasi storage compatibile con S3 (MinIO, Backblaze B2, Wasabi e altri).
2. Premi **Verifica connessione**. L’hub controlla passo per passo endpoint, chiavi, bucket, scrittura, lettura ed eliminazione. Poi premi **Salva**.
3. Attiva **Esegui i backup**, scegli l’ora e quante copie conservare.

L’hub invia solo ciò che nello storage non c’è ancora, quindi i backup successivi al primo sono veloci. Ogni copia è comunque completa: per ripristinarla non servono le altre. Se lo spazio è poco, scegli una copia senza log o con le sole impostazioni. Le tracce non entrano nel backup finché non attivi **Copia le tracce**: sono grandi e invecchiano in fretta.

Se un backup non riesce, l’hub riprova dopo 15 minuti. Se fallisce anche il secondo tentativo, i proprietari dell’hub ricevono un’email e in **Alert** compare **Manca un backup recente dell’hub**.

> **Importante.** I backup sono cifrati con `KAZAMI_SECRET_KEY` dall’ambiente dell’hub. Conserva una copia della chiave lontano dall’hub e dai backup: senza, non si possono aprire.

### Ripristinare l’hub

Sulla nuova macchina servono la stessa chiave, l’accesso allo storage e una directory dei dati vuota:

```bash
export KAZAMI_SECRET_KEY=… KAZAMI_PUBLIC_URL=https://hub.example.com
export AWS_ACCESS_KEY_ID=… AWS_SECRET_ACCESS_KEY=…
kazami-hub restore --from s3://kazami-backups/hub --endpoint https://s3.example.com
```

Per Amazon S3 usa `--region` al posto di `--endpoint`. Poi avvia l’hub come al solito. Tutti dovranno accedere di nuovo. Se il vecchio hub è ancora in funzione, arrestalo, altrimenti le notifiche le invieranno entrambi.

Opzioni utili:

| Opzione | Che cosa fa |
| --- | --- |
| `--list` | Mostra quali backup ci sono. |
| `--verify-only` | Scarica e verifica un backup senza modificare nulla. |
| `--backup` | Usa il backup indicato al posto dell’ultimo. |
| `--project acme/shop` | Recupera i dati di un solo progetto su un hub arrestato. |

Verifica un backup con `--verify-only` almeno una volta al mese.

### Backup senza S3

`kazami-hub backup --to /mnt/backup` copia l’hub in una directory, per esempio su un altro disco. Per farlo l’hub deve essere arrestato. Il ripristino usa lo stesso comando: `kazami-hub restore --from /mnt/backup`.
