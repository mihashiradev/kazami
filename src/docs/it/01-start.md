---
title: Primi passi
description: Che cos’è Kazami, come è fatto e che cosa fare il primo giorno.
---

Kazami raccoglie metriche, log e stato dei container dai tuoi server e mostra tutto in un unico posto. Quando qualcosa non va, invia un alert dove lo vedrai di sicuro.

![Panoramica: lo stato di tutto il sistema in una schermata](overview.jpg)

## Com’è fatto Kazami

| Parte | Che cos’è |
| --- | --- |
| **Hub** | Il server di Kazami: riceve i dati, li conserva e mostra questa interfaccia. |
| **Agente** | Un piccolo container su ogni host. Raccoglie le metriche del sistema e dei container e i log dei container. |
| **Host** | Una macchina su cui gira l’agente: un server, una VM, un Raspberry Pi. |
| **Sorgente** | Tutto ciò che invia dati senza agente: OpenTelemetry, Prometheus, syslog. |
| **Progetto** | Un gruppo di host e sorgenti, come Produzione, Staging o Edge. Ogni progetto ha i propri membri e i propri alert. |

## Da dove iniziare

1. **Aggiungi un host.** Il server su cui lo script ha installato l’hub è già nell’elenco. Per gli altri vai in [Host](hosts) → **Aggiungi host**. La procedura guidata ti dà un solo comando `docker run`: eseguilo sul server e in un minuto l’host compare nell’elenco.
2. **Raggruppa gli host in progetti.** Così alert e notifiche arrivano alle persone giuste.
3. **Configura le notifiche.** In **Alert → Notifiche** aggiungi un canale: Telegram, Slack, Discord, email o webhook. I dettagli sono in [Alert e notifiche](alerts).
4. **Invita il team.** **Impostazioni → Utenti → Invita**. I ruoli sono descritti in [Impostazioni e accessi](settings).

> **Suggerimento.** Il modo più rapido per muoversi in Kazami è la ricerca: premi <kbd>Ctrl</kbd> <kbd>K</kbd> (<kbd>⌘</kbd> <kbd>K</kbd> su Mac) o <kbd>/</kbd> e inizia a scrivere il nome di un host, di un container o di una sezione.

## Che cosa significano i colori

- **Verde**: tutto a posto.
- **Arancione**: avviso. Un valore ha superato la soglia oppure un alert aspetta che qualcuno lo prenda in carico.
- **Rosso**: guasto. Un host non risponde, un container è andato in crash o è scattato un alert critico.
- **Grigio**: nessun dato, oppure l’oggetto è disattivato.

I colori hanno lo stesso significato ovunque: nella Panoramica, nell’elenco degli host, nei grafici e negli alert.
