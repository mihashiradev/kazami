---
title: Panoramica
description: La pagina iniziale: tre viste e come comporre il tuo insieme di widget.
---

La **Panoramica** è la prima pagina che vedi dopo l’accesso. Risponde a una sola domanda, «adesso va tutto bene?», e se c’è un problema ti porta subito al punto giusto.

## Tre viste della Panoramica

La vista si sceglie in **Impostazioni → Generali → Panoramica**. È un’impostazione personale: ognuno ha la propria. Se non vedi le impostazioni dell’organizzazione, trovi la stessa scelta nel tuo profilo.

| Vista | A che cosa serve |
| --- | --- |
| **Classica** | Grafici degli host per il periodo scelto, alert, container, canali di notifica e sorgenti. |
| **Semplice** | Lo stato del sistema in una schermata: che cosa non funziona, dove le risorse stanno finendo, quali host hanno problemi. Va bene sia per gli sviluppatori sia per chi è reperibile. |
| **Su misura** | Il tuo insieme di widget: le metriche, gli host, i progetti, i log, i link e le note che ti servono. |

![Panoramica semplice: stato, problemi, risorse e host](overview.jpg)

## Vista semplice

In alto c’è la riga di stato: **Tutto funziona**, **Funziona, con qualche avviso** o **Ci sono problemi**. Accanto ci sono i contatori di host, container, alert ed errori nei log dell’ultima ora: ognuno porta alla propria sezione.

- **Richiede attenzione**: alert scattati, container in crash, canali che non consegnano i messaggi e sorgenti senza progetto. Prima le cose più urgenti.
- **Risorse**: per CPU, memoria, disco e Load avg vedi l’host più carico e quanti altri host superano la soglia. Il Load avg è rapportato al numero di core, così si possono confrontare macchine di dimensioni diverse.
- **Host**: una tabella con in cima gli host con problemi e le macchine più cariche.

> **Suggerimento.** Kazami non fa mai la media dei valori tra host diversi: una media nasconde il problema. Vedi sempre la macchina precisa.

## Vista su misura

1. Scegli la vista **Su misura** e premi **Personalizza** in cima alla pagina.
2. **Aggiungi widget** apre il catalogo: una metrica come numero o grafico, gli host più carichi, la mappa degli host, un singolo host o progetto, gli errori nei log, link, una nota.
3. In modalità di modifica ogni widget ha una dimensione (S, M, L, XL), le frecce per spostarlo, le impostazioni e un pulsante per rimuoverlo. Puoi anche trascinare i widget per la maniglia.
4. Ogni modifica si salva subito e ritrovi la stessa vista su un altro computer. **Fatto** chiude la modalità di modifica.

Hai rimosso qualcosa per errore? In basso compare un pulsante per annullare. **Reimposta** ripristina l’insieme iniziale.
