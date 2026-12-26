---
title: Clusters
description: Docker Swarm en Kubernetes als geheel. Servers, services, hoeveel containers er nodig zijn en waarom het er minder zijn.
---

De agent op een server ziet alleen zijn eigen containers. Het onderdeel **Clusters** voegt toe wat het cluster zelf weet: welke servers erbij horen, hoeveel containers elke service nodig heeft en wat niet start. Kazami werkt nu met **Docker Swarm** en **Kubernetes**: het gewone, k3s, RKE2 en dat van cloudproviders.

## Inschakelen

Clusters staan uit tot je ze inschakelt. De eigenaar van de hub doet dat in de wizard voor de eerste configuratie of later bij **Instellingen → Gegevens en back-ups**, in het blok **Functies**. Het onderdeel **Clusters** verschijnt dan in het menu.

Zolang ze uit staan, vragen de agents niets over het cluster en zie je de hosts en services van het cluster zoals alle andere.

## Docker Swarm aansluiten

- **De agents staan al op de servers.** Je hoeft niets te doen: het cluster verschijnt binnen een minuut. Eén manager met een agent is genoeg.
- **Er zijn nog geen agents.** Klik op **Cluster aansluiten** en voer het commando uit op een manager. Swarm installeert de agent op elke server, ook op servers die er later bij komen.

> De agent leest alleen. In de beschrijving van een service staan omgevingsvariabelen en daar kunnen wachtwoorden in zitten: de agent laat ze weg en stuurt ze nooit naar de hub.

### Als je het cluster niet ziet

Alleen managers weten iets over Swarm. Staat de agent alleen op workers, dan zegt de pagina dat en noemt ze die. Installeer de agent op een willekeurige manager.

Staat de agent op meerdere managers, dan vertelt een van hen over het cluster. Zwijgt die, dan vraagt de hub het binnen een of twee minuten aan een andere.

## Kubernetes aansluiten

Daar werken twee delen van één agent: een pod op elke node en nog een, `kazami-cluster`, die over het cluster als geheel vertelt.

Open **Clusters → Cluster aansluiten → Kubernetes**, kies een project en waar het cluster draait, en voer het commando uit waar `kubectl` is ingesteld. Het venster wacht op de eerste gegevens en opent dan de pagina van het cluster, meestal binnen een minuut.

- **Helm**: één commando, waarmee je de agent ook bijwerkt. Alle instellingen staan in [values.yaml](https://github.com/mihashiradev/kazami/blob/main/deploy/helm/kazami-agent/values.yaml).
- **kubectl**: hetzelfde zonder Helm, met een kant-en-klaar bestand en de sleutel in een Secret.

> De agent leest alleen. Hij heeft geen toegang tot Secrets en ConfigMaps, kan geen commando’s in pods uitvoeren en wijzigt niets. Variabelen en argumenten van pods laat hij weg en stuurt hij nooit naar de hub.

De agent op een node heeft de mappen van de server nodig: daar haalt hij metrics en logs uit. Staat het cluster dat pods niet toe, geef dan toestemming voor de namespace `kazami`: het commando staat in hetzelfde venster.

- **GKE Autopilot, EKS Fargate.** Daar mag niemand iets op de nodes installeren, dus alleen `kazami-cluster` werkt. Status, gebeurtenissen en oorzaken zijn zichtbaar, de belasting van de nodes en de logs van de pods niet.
- **OpenShift.** Kies het in het venster: de chart voegt de benodigde toestemming toe.

### Wat anders is dan bij Swarm

- **Namen van containers.** Namen van pods zijn willekeurig, daarom heet een container naar het nummer van zijn plaats: `shop_api.1`. Een nieuwe pod neemt de plaats van de oude in en de grafieken lopen door. De naam van de pod staat op de pagina van de container en in de logs, je kunt erop zoeken.
- **Waarschuwingen van Kubernetes** worden in de logs bewaard, met **Kubernetes** als type bron. Het cluster zelf onthoudt ze ongeveer een uur.
- **Een update zit vast.** Start de nieuwe versie niet terwijl de oude nog werkt, dan staat dat op de pagina.
- **Volumes** tonen hoe vol ze zijn. **Geplande taken** tonen hoe de laatste uitvoering afliep.
- **Het label `cluster`** staat op alle metrics van nodes en pods.
- Containers starten en stoppen vanuit Kazami kan niet: in Kubernetes bepaalt het cluster dat zelf.

### Als er iets ontbreekt

- **“Over het cluster als geheel is nog niets gemeld”**: controleer de pod `kazami-cluster` in de namespace `kazami`.
- **“Het cluster laat de agent dit niet lezen”**: de rechten van de rol `kazami-cluster` zijn ingeperkt. Voer het commando uit het venster opnieuw uit.
- **“De node wordt ook gevolgd door een agent buiten Kubernetes”**: op de server staat nog een agent in Docker. Verwijder die, anders komen de gegevens dubbel binnen.
- **Containers hebben geen grafieken**: de agent op de node kan kubelet niet bevragen. De oorzaak staat op de pagina van de host.

## De pagina van een cluster

Bovenaan staat de toestand in één zin: “Werkt, maar 2 services zijn niet op volle sterkte”. Daaronder:

- **Wat niet start**: de service, de oorzaak en hoeveel containers er ontbreken.
- **Samenvatting**: de servers, het benodigde en het actieve aantal containers en de belasting van de servers op één tijdas. Daarnaast de gebeurtenissen van het cluster van de afgelopen 30 dagen.
- **Servers**: rol, status, belasting. Je ziet het als een server in onderhoud is.
- **Services**: hoeveel van de benodigde containers actief zijn. Ook een service zonder één container staat hier.
- **Volumes**: welke volumes de services nodig hebben en waar die services draaien.

| Oorzaak | Wat je controleert |
| --- | --- |
| Geen geschikte server | Of er genoeg geheugen en cores zijn, of de placement constraints niet te streng zijn |
| Het image kan niet worden gedownload | De naam en de tag van het image, de toegang tot de registry vanaf de servers |
| Crasht bij het starten | De laatste regels in het log van de service, de exitcode |
| Healthcheck mislukt | De healthcheck zelf en de tijd die het programma nodig heeft om te starten |
| Start niet | Volumes, poorten en netwerken in de beschrijving van de service |

Op de pagina van een service staat dan “2 van de 3 benodigde actief”, op de pagina van een host de rol in het cluster. De lijsten van hosts en services kun je op cluster filteren.

## Alerts

De regels zijn er vanaf het begin, één per soort probleem. In het bericht staan de oorzaak, de exitcode en de laatste regel die het programma schreef:

- **Geen server voor een service**, langer dan twee minuten.
- **Een container crasht steeds**: drie crashes in 10 minuten.
- **Een service is niet op volle sterkte**, langer dan vijf minuten. Een gewone update duurt korter.
- **Een image kan niet worden gedownload**, langer dan twee minuten.
- **Een update zit vast**: de nieuwe versie start al meer dan vijf minuten niet en de oude werkt.
- **Een volume raakt vol**: langer dan vijf minuten is meer dan 90% in gebruik. Een volume op de schijf van een node telt niet mee, daarover gaat de regel voor schijven.
- **Een taak is mislukt**: de laatste uitvoering eindigde met een fout.
- **Een server van een cluster reageert niet**, langer dan twee minuten. Zwijgt ook de agent, dan krijg je één alert, over de host.

Eén probleem geeft één alert: herstart een pod vaak of mislukt zijn probe, dan komt er geen aparte alert dat de service niet op volle sterkte is.

Een server die je uit het cluster hebt gehaald en uitgezet, is geen incident: hij verdwijnt zonder alert uit de lijst van hosts. Zet je hem weer aan, dan komt hij vanzelf terug, met de hele historie.

In je eigen regels en grafieken kun je de metrics `cluster_service_replicas_desired`, `cluster_service_replicas_running`, `cluster_service_failures`, `cluster_service_waiting` en `cluster_node_ready` gebruiken, met de labels `cluster`, `namespace` en `service`.

## Kazami AI

Vraag het in gewone woorden: “waarom start api niet in productie?”. De assistent ziet de status van het cluster, oorzaken, volumes, taken en gebeurtenissen, voor zover je die zelf mag zien.

## Hernoemen en verwijderen

Het eerste cluster heet `swarm` of `kubernetes`. Je hernoemt het in het menu op de pagina ervan: metrics en alerts gaan verder onder de nieuwe naam.

Een cluster dat al een tijd geen gegevens stuurt, kun je verwijderen. Hosts, services en metrics blijven.
