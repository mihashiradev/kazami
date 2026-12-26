---
title: Domande frequenti e scorciatoie
description: Risposte brevi alle domande più comuni.
---

## Scorciatoie da tastiera

| Tasti | Azione |
| --- | --- |
| <kbd>Ctrl</kbd> <kbd>K</kbd> o <kbd>⌘</kbd> <kbd>K</kbd> | Cerca host, container, alert, dashboard, sezioni e articoli della guida |
| <kbd>/</kbd> | Apre la ricerca, se il cursore non è in un campo di testo |
| <kbd>Esc</kbd> | Chiude una finestra, un menu o i dettagli di una riga di log |

## Domande frequenti

### Un host è offline. Che cosa controllare?

Verifica che il container dell’agente sia attivo: `docker ps | grep kazami-agent`. Se lo è, controlla che dal server si raggiunga l’indirizzo dell’hub e che un firewall non blocchi la porta di ingestione.

Poi guarda che cosa dice l’agente stesso: `docker logs kazami-agent`. Lì c’è il motivo: chiave errata, indirizzo non raggiungibile oppure host rimosso da Kazami.

### Perché non è arrivata la notifica?

Controlla tre cose: l’alert è davvero **scattato** e non **in attesa**; non è attivo un **Silenzio**; la route in **Alert → Notifiche** porta al canale giusto. Il pulsante **Test** del canale mostra se i messaggi arrivano.

### Come si aggiorna Kazami?

L’hub segnala una nuova versione in **Impostazioni → Generali**. Che cosa fare dopo è spiegato in [Installazione e aggiornamento dell’hub](install#aggiornamento).

### Per quanto tempo si conservano i dati?

Per il tempo impostato in **Impostazioni → Dati e backup → Conservazione**. Un progetto può avere una propria durata. Se è attivo il downsampling delle vecchie metriche, un grafico su più mesi mostra medie e non ogni singolo punto: lo segnala un avviso sotto il grafico.

### Come si cambia la lingua dell’interfaccia?

**Impostazioni → Generali → Lingua**. La pagina si ricarica nella lingua scelta.

### Come si attiva il tema scuro?

Premi sul tuo nome in basso a sinistra e scegli **Scuro**. **Sistema** segue il tema del computer. La scelta vale in questo browser; in un altro va fatta di nuovo.

### Dove si cambia la password o si attiva il secondo fattore?

In **Profilo**: menu dell’account in basso a sinistra → **Profilo**.
