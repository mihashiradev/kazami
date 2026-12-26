---
title: Cluster
description: Docker Swarm e Kubernetes nel loro insieme. Server, servizi, quanti container servono e perché ne mancano.
---

L’agente su un server vede solo i propri container. La sezione **Cluster** aggiunge ciò che sa il cluster stesso: quali server ne fanno parte, quanti container servono a ogni servizio e che cosa non si avvia. Oggi Kazami supporta **Docker Swarm** e **Kubernetes**: quello standard, k3s, RKE2 e quelli dei cloud.

## Attivazione

I cluster sono disattivati finché non li attivi. Lo fa il proprietario dell’hub nella configurazione iniziale o più tardi in **Impostazioni → Dati e backup**, nel blocco **Funzionalità**. Nel menu compare la sezione **Cluster**.

Finché sono disattivati, gli agenti non chiedono nulla sul cluster; i suoi host e servizi si vedono come tutti gli altri.

## Collegare Docker Swarm

- **Gli agenti sono già sui server.** Non devi fare nulla: il cluster compare entro un minuto. Basta un agente su almeno un manager.
- **Gli agenti non ci sono ancora.** Premi **Collega un cluster** ed esegui il comando su un manager. Swarm installa l’agente su ogni server, anche su quelli che si aggiungono dopo.

> L’agente legge soltanto. Nella descrizione di un servizio ci sono variabili d’ambiente che possono contenere password: l’agente le scarta e non le invia mai all’hub.

### Se non vedi il cluster

Solo i manager conoscono lo stato di Swarm. Se l’agente è solo sui worker, la pagina lo dice e li elenca. Installa l’agente su un manager qualsiasi.

Se gli agenti sono su più manager, a dare informazioni sul cluster è uno solo. Quando smette di rispondere, entro un minuto o due l’hub si rivolge a un altro.

## Collegare Kubernetes

Qui lavorano due parti dello stesso agente: un pod su ogni nodo e un altro pod, `kazami-cluster`, che dà informazioni sul cluster nel suo insieme.

Apri **Cluster → Collega un cluster → Kubernetes**, scegli il progetto e dove gira il cluster, poi esegui il comando dove è configurato `kubectl`. La finestra attende i primi dati e apre la pagina del cluster, di solito in meno di un minuto.

- **Helm** è un solo comando. Serve anche ad aggiornare l’agente. Tutte le impostazioni sono in [values.yaml](https://github.com/mihashiradev/kazami/blob/main/deploy/helm/kazami-agent/values.yaml).
- **kubectl** è lo stesso senza Helm: un file già pronto e la chiave in un Secret.

> L’agente legge soltanto. Non ha accesso a Secret e ConfigMap, non può eseguire comandi nei pod e non modifica nulla. Scarta le variabili e gli argomenti dei pod e non li invia mai all’hub.

All’agente di un nodo servono le cartelle del server: ne ricava metriche e log. Se il cluster le vieta ai pod, consentile per il namespace `kazami`: il comando è nella stessa finestra.

- **GKE Autopilot, EKS Fargate.** Non permettono a nessuno di installare qualcosa sui nodi, quindi funziona solo `kazami-cluster`. Si vedono lo stato, gli eventi e le cause, ma non il carico dei nodi e i log dei pod.
- **OpenShift.** Sceglilo nella finestra: il chart aggiunge il permesso necessario.

### Che cosa cambia rispetto a Swarm

- **Nomi dei container.** I nomi dei pod sono casuali, quindi un container si chiama con il numero del suo posto: `shop_api.1`. Un nuovo pod prende il posto del precedente e i grafici proseguono. Il nome del pod è nella pagina del container e nei log, e si può usare nella ricerca.
- **Gli avvisi di Kubernetes** si conservano nei log, il tipo di sorgente è **Kubernetes**. Il cluster li ricorda solo per circa un’ora.
- **Un aggiornamento è bloccato.** Se la nuova versione non si avvia e gira quella precedente, la pagina lo dice.
- **I volumi** mostrano quanto sono pieni. **I job pianificati** mostrano com’è andata l’ultima esecuzione.
- **L’etichetta `cluster`** è presente in tutte le metriche di nodi e pod.
- Da Kazami non si possono avviare e arrestare i container: in Kubernetes lo decide il cluster.

### Se manca qualcosa

- **«Non è ancora arrivato nulla sul cluster nel suo insieme»**: controlla il pod `kazami-cluster` nel namespace `kazami`.
- **«Il cluster non permette all’agente di leggere»**: al ruolo `kazami-cluster` sono stati tolti dei permessi. Esegui di nuovo il comando della finestra.
- **«Il nodo è monitorato anche da un altro agente»**: sul server è rimasto un agente in Docker. Rimuovilo, altrimenti i dati arrivano due volte.
- **I container non hanno grafici**: l’agente del nodo non riesce a interrogare kubelet. Il motivo è nella pagina dell’host.

## La pagina di un cluster

In alto c’è lo stato in una frase: «Funziona, ma 2 servizi non sono al completo». Sotto:

- **Che cosa non si avvia**: il servizio, la causa e quanti container mancano.
- **Riepilogo**: i server, il numero di container richiesti e attivi e il carico dei server su un unico asse del tempo. Accanto ci sono gli eventi del cluster degli ultimi 30 giorni.
- **Server**: ruolo, stato, carico. I server in manutenzione sono segnalati.
- **Servizi**: quanti container sono attivi rispetto a quelli richiesti. Qui c’è anche un servizio senza nemmeno un container.
- **Volumi**: quali volumi servono ai servizi e dove girano questi servizi.

| Causa | Che cosa controllare |
| --- | --- |
| Nessun server adatto | Se bastano memoria e core, se i vincoli di placement sono troppo rigidi |
| L’immagine non si può scaricare | Il nome e il tag dell’immagine, l’accesso al registry dai server |
| Va in crash all’avvio | Le ultime righe del log del servizio, il codice di uscita |
| L’healthcheck fallisce | L’healthcheck stesso e il tempo che serve al programma per avviarsi |
| Non si avvia | Volumi, porte e reti nella descrizione del servizio |

Nella pagina di un servizio compare «attivi 2 di 3 richiesti», in quella di un host il suo ruolo nel cluster. Gli elenchi di host e servizi si possono filtrare per cluster.

## Alert

Le regole ci sono fin dall’inizio, una per ogni tipo di problema. Il messaggio contiene la causa, il codice di uscita e l’ultima riga scritta dal programma:

- **Nessun server per un servizio** da più di due minuti.
- **Un container continua ad andare in crash**: tre crash in 10 minuti.
- **Un servizio non è al completo** da più di cinque minuti. Un normale aggiornamento dura meno.
- **Un’immagine non si può scaricare** da più di due minuti.
- **Un aggiornamento è bloccato**: la nuova versione non si avvia da più di cinque minuti e gira quella precedente.
- **Un volume si sta riempiendo**: è occupato oltre il 90% da più di cinque minuti. I volumi sul disco di un nodo non contano, per quelli c’è la regola sui dischi.
- **Un job è fallito**: l’ultima esecuzione è terminata con un errore.
- **Un server del cluster non risponde** da più di due minuti. Se non risponde nemmeno il suo agente, ricevi un solo alert, quello dell’host.

Un problema genera un solo alert: se un pod si riavvia spesso o non supera la probe, non ne arriva un altro sul servizio non al completo.

Un server che hai tolto dal cluster e spento non è un incidente: sparisce dall’elenco degli host senza alert. Riaccendilo e torna da solo, con tutta la sua cronologia.

Nelle tue regole e nei tuoi grafici puoi usare le metriche `cluster_service_replicas_desired`, `cluster_service_replicas_running`, `cluster_service_failures`, `cluster_service_waiting` e `cluster_node_ready` con le etichette `cluster`, `namespace` e `service`.

## Kazami AI

Chiedi con parole tue: «perché api non si avvia in produzione?». L’assistente vede lo stato del cluster, le cause, i volumi, i job e gli eventi, nei limiti di ciò che puoi vedere tu.

## Nome e rimozione

Il primo cluster si chiama `swarm` o `kubernetes`. Puoi rinominarlo dal menu nella sua pagina: metriche e alert proseguono con il nuovo nome.

Un cluster che non invia dati da un po’ si può rimuovere. Host, servizi e metriche restano.
