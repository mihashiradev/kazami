---
title: Progetti
description: Come raggruppare gli host e dare accesso al team.
---

Un **progetto** riunisce host, container, sorgenti e alert di un sistema o di un ambiente. Di solito è Produzione, Staging, un prodotto a sé o una sede.

## Dentro un progetto

Ogni progetto ha le proprie schede:

- **Panoramica**: lo stato del progetto e ciò che richiede attenzione;
- **Host**, **Servizi** e **Container**: solo le macchine e i programmi di questo progetto;
- **Alert**: le regole del progetto e gli alert scattati;
- **Impostazioni**: nome, descrizione, conservazione dei dati, membri, sorgenti e chiavi di ingestione.

## Membri e ruoli

Puoi invitare le persone in un progetto con un ruolo valido solo lì:

| Ruolo | Che cosa può fare |
| --- | --- |
| **Proprietario** | Tutto, compresa l’eliminazione del progetto. |
| **Amministratore** | Membri, chiavi, regole di alert. |
| **Tecnico** | Host, dashboard, silenzi e presa in carico degli alert. |
| **Lettore** | Sola lettura. |

> **Suggerimento.** Il ruolo nel progetto si aggiunge a quello nell’organizzazione. Per esempio, uno sviluppatore può essere lettore in tutta l’organizzazione e tecnico nel proprio progetto.

## Cambiare progetto

Il progetto si sceglie sopra il menu a sinistra. La scelta vale per panoramica, host, container, dashboard, log e alert; non influisce sulle query in **Metriche**. **Gestisci progetti** nello stesso elenco apre tutti i progetti con il loro stato.
