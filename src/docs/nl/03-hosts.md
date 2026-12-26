---
title: Hosts, services en containers
description: Hoe je een server toevoegt en waar je de grafieken, programma’s, containers en logs ervan vindt.
---

## Lijst van hosts

**Hosts** toont alle machines met een agent. Bovenaan zie je hoeveel hosts online zijn en hoeveel offline.

![Lijst van hosts als tegels](hosts.jpg)

- **Tegels**, **Tabel** of **Kaart**: drie weergaven van dezelfde lijst. Op de kaart is elke host een vakje, gekleurd naar de gekozen metric.
- Filters: op project, **Vragen aandacht** en **Offline**. Zoeken kan op naam, OS, IP en tags.
- Een host vraagt aandacht als hij zwijgt of als een deel van zijn containers niet in orde is.

De lijst wordt vanzelf bijgewerkt: een gecrashte container zie je binnen een paar seconden. Een host is **offline** als zijn agent 90 seconden niets heeft gestuurd.

## Een host toevoegen

Klik op **Host toevoegen**. Je krijgt een wizard met vier stappen.

1. **Methode.** `docker run`: één commando op de server. **Docker Compose**: een service voor je compose-bestand. **Je eigen OTLP-bron**: als je al een OpenTelemetry Collector of SDK hebt.
2. **Gegevens.** De naam van de host (meestal gelijk aan de hostnaam) en het project.
3. **Installatie.** Kopieer het commando en voer het uit op de server. De ontvangstsleutel is al ingevuld.
4. **Controle.** Kazami wacht op de eerste gegevens van de agent en laat weten wanneer de host er is.

![Wizard om een host toe te voegen](add-host.jpg)

> **Belangrijk.** De agent heeft toegang tot de Docker-socket nodig om containers te zien. Draaien er op een host geen containers, dan hoef je die toegang niet te geven: de metrics van het systeem komen ook zonder binnen.

### Wat de agent doet

- **Hij leest alleen.** De schijven van de server zijn zonder schrijfrechten gekoppeld en aan Docker stelt hij alleen vragen. Containers starten en stoppen doet de agent alleen als je dat op de server zelf [toestaat](#containers-beheren).
- **Hij verwacht niets van buiten.** De agent stuurt zelf gegevens naar de hub, je hoeft dus geen poorten op de server open te zetten.
- **Hij bewaart gegevens als de verbinding wegvalt.** Zolang de hub onbereikbaar is, schrijft de agent de gegevens naar schijf (maximaal 256 MB). Is de verbinding terug, dan stuurt hij ze alsnog. Daarvoor dient het volume `kazami-agent` in het commando, verwijder het dus niet.

Sluit je een schijf aan terwijl de agent al draait, dan verschijnt die pas in de grafieken na `docker restart kazami-agent`.

### Instellingen van de agent

Dit zijn omgevingsvariabelen in het commando. Alleen de eerste twee zijn verplicht.

| Variabele | Betekenis |
| --- | --- |
| `KAZAMI_HUB` | Adres van de hub |
| `KAZAMI_TOKEN` | De sleutel uit de wizard |
| `KAZAMI_HOSTNAME` | Naam van de host in Kazami; als je niets invult, de hostnaam van de server |
| `KAZAMI_TAGS` | Tags gescheiden door komma’s, maximaal acht |
| `KAZAMI_PROJECT` | Korte naam van het project, als de sleutel geen project heeft |
| `KAZAMI_BUFFER_MB` | Hoeveel schijfruimte de agent mag gebruiken zolang de hub onbereikbaar is, standaard 256 |
| `KAZAMI_CA_FILE` | Bestand met het certificaat van je eigen certificaatautoriteit, als de hub die gebruikt |
| `KAZAMI_HUB_PIN` | Vingerafdruk van de sleutel van een hub die zijn certificaat zelf heeft ondertekend |
| `KAZAMI_ACTIONS` | Met `true` kun je containers van deze server starten, stoppen en herstarten, zie hieronder |
| `KAZAMI_DOCKER_SOCKET` | Waar Docker of Podman te vinden is, standaard `/var/run/docker.sock` |
| `KAZAMI_SCRAPE_ALLOW` | Wat de agent nog meer mag uitlezen, bijvoorbeeld `10.0.5.0/24,10.0.7.3`. Standaard alleen zijn eigen server. `off` verbiedt uitlezen helemaal |
| `KAZAMI_LOGS_ALLOW` | Andere mappen waarin de agent logbestanden mag lezen, bijvoorbeeld `/srv/shop/logs,/opt/app/logs`. Standaard alleen `/var/log`. `off` verbiedt het lezen van bestanden helemaal |
| `KAZAMI_CHECKS_ALLOW` | In welke andere privénetwerken de agent [adressen mag controleren](checks#wie-controleert), bijvoorbeeld `10.0.5.0/24`. `off` verbiedt checks helemaal |
| `KAZAMI_PROCESSES` | Wat de agent over [processen](#processen) verzamelt: `on` zijn de namen van programma’s (standaard), `args` ook de argumenten, `off` niets |
| `KAZAMI_SMART` | Met `true` vraagt de agent schijven naar hun gezondheid. Daar zijn meer rechten voor nodig, zie hieronder |
| `KAZAMI_WATCH_…` | Wie deze agent waarschuwt [als de hub zelf uitvalt](alerts#als-de-hub-zelf-uitvalt) |
| `KAZAMI_HUB_CONNECT` | Waarmee de agent verbinding maakt in plaats van met het adres van de hub, bijvoorbeeld `127.0.0.1:443` voor een agent naast de hub |

### Een server zonder Docker

De agent is één programma en kan dus ook als systemd-service draaien. Zet `kazami-agent` in `/usr/local/bin` en het kant-en-klare servicebestand `kazami-agent.service` in `/etc/systemd/system`, en schrijf het adres van de hub en de sleutel in `/etc/kazami-agent.env`. Voer daarna `systemctl enable --now kazami-agent` uit.

### Podman

De agent ziet containers van Podman 4 en nieuwer net zo goed als die van Docker. Schakel op de server eerst de socket van Podman in, en ook het starten van containers na een reboot:

```bash
sudo systemctl enable --now podman.socket podman-restart
```

Neem dan het commando uit de wizard, vervang `docker run` door `sudo podman run` en de regels met `--restart` en `docker.sock` door deze:

```bash
  --restart always \
  --security-opt label=disable \
  -v /run/podman/podman.sock:/var/run/docker.sock:ro \
```

De regel `label=disable` is nodig waar SELinux actief is: anders krijgt de agent geen toegang tot de socket. Draait de agent als systemd-service, dan is `KAZAMI_DOCKER_SOCKET=/run/podman/podman.sock` in `/etc/kazami-agent.env` genoeg.

**Containers van een gewone gebruiker.** Elke gebruiker heeft een eigen Podman en de agent kijkt er maar naar één. Voer als die gebruiker `systemctl --user enable --now podman.socket` uit, koppel de socket `/run/user/1000/podman/podman.sock` (met het nummer van de gebruiker in plaats van 1000) en voeg `--cap-add DAC_OVERRIDE` toe aan het commando: zonder dat recht is de socket van een andere gebruiker niet te openen.

### Gezondheid van schijven

Arrays van mdraid en pools van ZFS ziet de agent meteen: of er een schijf uit een array is gevallen en of er een rebuild loopt. Om een schijf zelf naar zijn gezondheid te vragen (SMART) heeft hij meer rechten nodig, daarom staat dit standaard uit.

- **Een nieuwe host**: schakel in de wizard **Schijfgezondheid (SMART)** in.
- **De server met de hub**: voer het installatiescript opnieuw uit met `--smart`.
- **De agent draait al**: verwijder de container en voer hetzelfde commando uit, aangevuld met de regels hieronder. De sleutel en het volume blijven dezelfde.

```bash
  --cap-add SYS_RAWIO --cap-add SYS_ADMIN \
  --device-cgroup-rule 'b 8:* r' \
  --device-cgroup-rule 'b 259:* r' \
  --device-cgroup-rule 'c 10:249 r' \
  -e KAZAMI_SMART=true \
```

Voor de systemd-service voeg je `KAZAMI_SMART=true` toe aan `/etc/kazami-agent.env`. Voer `systemctl edit kazami-agent` uit, neem de regels hieronder over en herstart de service:

```ini
[Service]
CapabilityBoundingSet=CAP_SYS_RAWIO CAP_SYS_ADMIN
```

> **Belangrijk.** `SYS_ADMIN` is een ruim recht, het komt dicht bij dat van een systeembeheerder. De agent leest er alleen mee, maar gaat je dit te ver, laat SMART dan uit: arrays en pools zijn ook zonder zichtbaar.

De agent vraagt de schijven elke 10 minuten en maakt slapende schijven niet wakker. Zolang een schijf slaapt, zie je wat hij de laatste keer meldde. Met SMART krijg je ook de ruimte en de fouten van ZFS-pools.

SAS-schijven en schijven achter een hardwarematige RAID-controller zijn niet zichtbaar. Virtuele schijven melden geen gezondheid.

### Videokaarten

- **AMD en Intel** werken zonder instellingen. Bij Intel is het gebruik het deel van de tijd dat de kaart niet sliep.
- **NVIDIA** heeft de driver en NVIDIA Container Toolkit nodig. Schakel in de wizard **NVIDIA-videokaart** in of voeg `--gpus all` toe aan het commando. Voor de systemd-service is alleen de driver met het programma `nvidia-smi` nodig.

De agent maakt een videokaart die in slaap is gevallen niet wakker: het gebruik is dan nul.

## Pagina van een host

Open een host vanuit de lijst om alle metrics te zien: CPU, geheugen, schijf, netwerk, Load avg en temperatuur. Heeft de server ze, dan ook videokaarten, ventilatoren en de accu. De periode van de grafieken kies je bovenaan de pagina (1u, 6u, 24u, 7d); de gegevens worden vanzelf ververst.

![Pagina van een host: grafieken en gebeurtenissen](host.jpg)

Sleep over een grafiek om een tijdvak te selecteren. Het wordt in alle grafieken gemarkeerd en de knop **Logs van dit tijdvak** opent de logs van de host voor precies die tijd.

De knop **Inzoomen** toont alleen dat tijdvak.

De grafieken staan onder elkaar op één tijdas: wijs een moment aan en je ziet wat er toen in de andere grafieken gebeurde. De stippellijn is dezelfde tijd gisteren, of een week geleden bij perioden langer dan een dag. Zweeg de host, dan is die tijd in alle grafieken rood gemarkeerd.

Rechts van de grafieken staan de gebeurtenissen van de host, de containers die hem het meest belasten, de status van de schijven, de logs die worden verzameld en gegevens over de server.

### Processen

Onder de grafieken van CPU en geheugen zie je welke programma’s de server hebben belast. Sleep over een piek en de lijst toont wie die veroorzaakte, ook als dat vannacht was. Zonder selectie zie je de afgelopen vijf minuten.

- **Eén regel is één programma.** Twintig processen van `php-fpm` in één container zijn één regel met het getal 20.
- **Naast de naam** staat de container, met een link, of de systemd-unit.
- **CPU** is het gemiddelde over de gekozen tijd, 100% is één core. **Geheugen** is de hoogste waarde in die tijd; wat de processen van één programma delen, telt één keer.
- **Alleen wat opvalt.** De agent stuurt de top tien op CPU en de top tien op geheugen, vanaf 1% van een core of 50 MB. Staat een programma niet in de lijst, dan kan het toch op de server draaien.
- **Kortlopende processen**, zoals de stappen van een build, tellen mee bij het programma dat ze heeft gestart.

De pagina van een container heeft dezelfde lijst als er meer dan één programma in draait. Voor dashboards zijn er de standaardmetrics **CPU van processen** en **Geheugen van processen**, en je kunt het Kazami AI vragen: “wat belastte db-01 om drie uur ’s nachts?”.

Standaard stuurt de agent alleen de namen van programma’s, want in argumenten kunnen wachtwoorden staan. Heb je de argumenten nodig, stel dan op de server zelf `KAZAMI_PROCESSES=args` in. De agent verbergt voor het versturen alles wat op een wachtwoord lijkt, maar elk geheim herkennen kan niemand. `KAZAMI_PROCESSES=off` schakelt de lijst uit. Vanuit de hub is geen van beide te wijzigen.

Hoeveel processen van schijven lezen en erop schrijven, vertelt de kernel alleen met het recht `SYS_PTRACE`: voeg `--cap-add SYS_PTRACE` toe aan het commando van de agent. Met dit recht is het geheugen van elk programma op de server te lezen, geef het dus alleen als het nodig is.

### Logs uit bestanden

Schrijft een programma zijn logs naar een bestand en niet naar de stdout van een container? Ook die leest de agent.

1. Klik op de pagina van de host in de kaart **Logs** op **Instellen**.
2. Kies een van de bestanden die de agent heeft gevonden, of klik op **Bestand toevoegen** en vul het volledige pad in. Het mag `*` en `?` bevatten: `/var/log/nginx/*.log`.
3. Controleer de naam: daaronder staan de regels bij **Logs**. Is het de naam van een service zonder container, dan staan de regels ook op de pagina van die service.
4. Sla op. Na een halve minuut zie je naast het bestand of de agent het leest en zo niet, waarom.

Uit bestanden van nginx, Postgres en MySQL leest Kazami meteen de velden: je kunt zoeken op `status:>=500` of regels tellen op `path`. Dat regel je met de schakelaar onder het bestand, één keer is genoeg.

- **Oude regels** worden niet verstuurd: alleen die van het afgelopen uur en daarna alles wat nieuw is.
- **Bij logrotatie** gaan er geen regels verloren. Comprimeer de kopie bij `copytruncate` niet meteen (`delaycompress`): de agent leest er de laatste regels uit. Na een herstart gaat hij verder waar hij was gebleven.
- **Berichten van meerdere regels**, zoals een fout met een stacktrace, komen als één regel binnen.
- **Gecomprimeerde bestanden** (`.gz`) en binaire bestanden worden niet gelezen.
- Een host kan maximaal 20 paden en 100 bestanden hebben.

**Andere mappen.** De agent leest alleen `/var/log`: anders zou iemand die in de hub binnendringt elk bestand van de server kunnen lezen. Andere mappen staat de eigenaar van de server toe, op de server zelf:

- **Een nieuwe host**: vul ze in de wizard in bij **Mappen met logs**.
- **De server met de hub**: voeg de regel `KAZAMI_LOGS_ALLOW=/srv/shop/logs` toe aan `/opt/kazami/.env` en voer daar `docker compose up -d` uit.
- **Een agent die al draait**: verwijder zijn container en voer hetzelfde commando uit, aangevuld met `-e KAZAMI_LOGS_ALLOW=/srv/shop/logs`. De sleutel en het volume blijven dezelfde.

Een link die buiten een toegestane map uitkomt, opent de agent niet.

### Schijven en arrays

Dit blok verschijnt als de agent schijven, RAID-arrays of ZFS-pools ziet. Wat aandacht vraagt, staat bovenaan.

| Status | Wat het betekent | Wat te doen |
| --- | --- | --- |
| **in orde** | Er is niets aan de hand | — |
| **geen redundantie** | De array of pool werkt, maar overleeft geen volgende storing, of de pool heeft fouten | Vervang de schijf die is uitgevallen |
| **bijna defect** | De schijf meldt zelf dat hij aan vervanging toe is | Controleer de back-up en vervang de schijf |
| **defect** | De array of pool is gestopt | Zet de gegevens terug |
| **niet gemeld** | De schijf zegt niets over zijn gezondheid | — |

Sectoren die op vervanging wachten en onleesbare sectoren zijn een slecht teken, ook als de schijf zichzelf gezond vindt.

### Een host verplaatsen of verwijderen

De knop **Beheren** bovenaan de pagina is er voor wie hosts mag wijzigen.

- **Project van de host.** Nieuwe gegevens gaan naar het gekozen project, oude grafieken blijven in het vorige. Deze keuze gaat voor op de sleutel van de agent: die bepaalt het project alleen bij de eerste verbinding.
- **Host verwijderen.** De host verdwijnt uit de lijsten en de agent stuurt geen gegevens meer. Metrics die al zijn verzameld, blijven tot hun bewaartermijn afloopt.

Wijzig je `KAZAMI_HOSTNAME`, dan blijft het dezelfde host en blijven oude links werken. In grafieken blijven de gegevens onder de oude naam apart staan.

## Services

Een **service** is één programma, zoals een API of een database, hoeveel containers het ook heeft. Je hoeft niets in te stellen, Kazami vindt services zelf:

- **Docker Compose en Podman**: een service uit het compose-bestand. Meerdere containers daarvan op één server zijn één service.
- **Docker Swarm**: een service uit een stack, met de containers op alle servers.
- **Een container zonder Compose**: een service met de naam van de container.
- **OTLP**: een programma dat zelf metrics, logs en traces stuurt, volgens zijn `service.name`.

Op de pagina van een service staan de requests, de belasting van alle containers en de logs op één tijdas. Requests, fouten en responstijd zie je als het programma via OTLP traces of HTTP-metrics stuurt. Onder de grafieken staan veelvoorkomende fouten uit de logs, rechts de gebeurtenissen, hosts, containers en bronnen van de gegevens. **“2 van 3 containers actief”** telt de containers die Kazami heeft gevonden: een verwijderde container valt uit beide getallen weg.

### Metrics van databases en nginx

Kazami herkent **PostgreSQL**, **MySQL** en MariaDB, **Redis** en Valkey, en **nginx** aan het image van de container. Daarvoor zijn er kant-en-klare grafieken en regels: verbindingen, query’s, cachehits, geheugen, grootte van databases.

1. Open de service en klik op **Metrics aansluiten**.
2. Voer het commando uit dat je ziet. Het maakt een gebruiker aan die alleen statistieken kan lezen, met een wachtwoord dat al is ingevuld. Voor nginx is het een configuratieblok.
3. Klik op **Controleren**. Klopt er iets niet, dan zegt Kazami in gewone woorden wat: geen verbinding, verkeerd wachtwoord, een ontbrekend recht.
4. Klik op **Grafieken tonen**. Ook de kant-en-klare regels worden ingeschakeld. Elke regel geldt voor alle programma’s van dit type in het project.

Je hoeft niets te installeren: de agent op dezelfde host leest de database uit. Ook de poort hoeft niet gepubliceerd te zijn.

- **Een programma zonder container.** Klik bij **Services** op **Service toevoegen** en kies het programma en de host.
- **Een eigen image.** Heeft Kazami het programma niet herkend, klik dan op het type onder de naam van de service en kies het juiste. Hetzelfde doet het label `kazami.type=postgres` (`mysql`, `redis`, `nginx`, `none`) op de container.
- **Er is al een exporter.** Klik in het venster op **Verzamelt een exporter de metrics al?** en kies de bron.
- **Eigen grafieken.** **Naar dashboards kopiëren** maakt een kopie van de pagina die je kunt wijzigen. De pagina zelf wordt samen met Kazami bijgewerkt.

#### Waar het wachtwoord wordt bewaard

Normaal bewaart de hub het wachtwoord versleuteld. Wil je dat niet, kies dan **In een bestand op de host**: zet het wachtwoord in een bestand in `/etc/kazami/secrets` en geef Kazami alleen de naam van dat bestand. De agent leest het en stuurt het nooit naar de hub. Verandert het wachtwoord, dan hoef je alleen het bestand aan te passen.

#### Wat de agent kan

- PostgreSQL, MySQL en Redis worden uitgelezen door Prometheus-exporters. Die zitten al in het image van de agent en draaien alleen zolang zo’n database is aangesloten. Draait de agent als systemd-service, pak dan het archief `kazami-exporters` van de release uit in `/usr/local/lib/kazami-agent`.
- Een exporter krijgt niet de rechten van de agent: bestanden van de server en Docker zijn voor hem afgesloten. Daarvoor is Linux 5.13 of nieuwer nodig. Op kernels ouder dan 6.7 zijn uitgaande verbindingen van de exporter niet beperkt tot de poort van de database.
- Statistieken per tabel zijn er niet: in een grote database zijn dat tienduizenden reeksen. Heb je ze nodig, draai dan een eigen postgres_exporter en sluit die aan als bron.
- Een eigen build van een exporter stel je op de server in: `KAZAMI_EXPORTER_POSTGRES=/path/to/file`, en ook `MYSQL` en `REDIS`. Het moet een statische binary zijn.

### Eén service op meerdere servers

Hetzelfde compose-bestand op twee servers toont Kazami als twee services: meestal zijn het verschillende programma’s. Is het toch één programma, klik dan op de pagina van de service op **Samenvoegen**. Belasting en grafieken worden dan gedeeld. **Per host splitsen** maakt dat ongedaan. Oude links werken in beide gevallen. Services van Swarm worden vanzelf samengevoegd.

### OTLP-gegevens aan containers koppelen

Stuurt een programma de id van zijn container mee (het attribuut `container.id`, veel SDK’s voegen dat toe), dan toont Kazami de gegevens vanzelf op de pagina van de service. Doet het dat niet, open dan de service van het programma, klik op **Containers kiezen** en kies de juiste. Met het pictogram naast een bron verwijder je de koppeling. Jouw keuze gaat voor op de automatische.

### Services of containers in het menu

In het menu links staat een van beide lijsten, de andere staat op het tabblad ernaast. Je kiest bij **Instellingen → Algemeen → Services en containers**, voor de hele organisatie. Nieuwe organisaties beginnen met **Services**. Heeft elk programma één container, dan is **Containers** handiger.

## Containers

Onderaan de pagina van een host staan de containers met hun belangrijkste metrics. De lijst van alle hosts samen vind je bij **Containers**.

Status van een container:

| Status | Wat het betekent |
| --- | --- |
| **Actief** | Er is niets aan de hand. |
| **Ongezond** | De container draait, maar de healthcheck mislukt. |
| **Herstartlus** | De container crasht en herstart steeds opnieuw. |
| **Gecrasht** | De container is met een fout gestopt. |
| **Gestopt** | De container is zonder fout geëindigd of handmatig gestopt. |
| **Offline** | De agent op de host reageert niet, dus de status is onbekend. |

Een herstartlus betekent drie of meer herstarts in 10 minuten. De kolom **Herstarts** toont hoeveel het er in het afgelopen uur waren.

Bij een gecrashte container zie je waarom het misging: de exitcode, geheugentekort en de laatste regel van de uitvoer. Mag die regel niet worden getoond, geef de container dan het label `kazami.logs=false`.

Een verwijderde container verdwijnt meteen uit de lijsten. Een container die is gecrasht en daarna verwijderd, blijft nog een dag staan, zodat je hem niet mist.

Klik op een container voor de details, grafieken, logs en **Gebeurtenissen**: starts, crashes en herstarts van de afgelopen 30 dagen. Is er op dit moment een storing, dan is de tijd sinds het begin ervan in alle grafieken gemarkeerd.

### Containers beheren

Op de pagina van een container kun je hem **starten**, **stoppen** en **herstarten**. Standaard staat dit uit: je geeft de toestemming op de server zelf en vanuit Kazami kan niemand het inschakelen, ook de eigenaar niet.

- **Een nieuwe host**: schakel in de wizard **Beheer toestaan** in.
- **De server met de hub**: voer het installatiescript opnieuw uit met `--actions`.
- **De agent draait al**: verwijder de container van de agent en voer hetzelfde commando uit, aangevuld met `-e KAZAMI_ACTIONS=true`. De sleutel en het volume blijven dezelfde.

De knoppen zijn zichtbaar voor de eigenaar, voor beheerders en voor wie een rol heeft met het recht **Containers beheren**. Een engineer heeft dat standaard niet. API-tokens, Kazami AI en assistenten via MCP kunnen geen containers beheren.

Stoppen en herstarten vraagt om een tweede klik. Elke actie komt in het **Auditlog**: wie wat wanneer deed en, als het mislukte, waarom. Reageert de agent niet binnen 10 seconden, dan wordt de opdracht geannuleerd en later ook niet meer uitgevoerd.

Wil je dit voor één container verbieden, geef die dan het label `kazami.actions=false`. De hub en de agent hebben dat al. Kazami kan geen containers verwijderen, hun instellingen niet wijzigen en er geen terminal in openen.

> **Belangrijk.** Met deze toestemming kan iemand die in de hub binnendringt containers op de server stoppen. Schakel dit alleen in waar je het echt nodig hebt en vraag mensen om inloggen met een code in te schakelen.

### Docker Swarm

Zet een agent op elke server van het cluster: hij ziet alleen de containers van zijn eigen server. Je hoeft niets in te stellen.

- Een container heet naar zijn plaats in de service: `shop_api.2` is de tweede container van de service `api` uit de stack `shop`. Vervangt Swarm een container door een nieuwe, dan lopen historie en grafieken onder dezelfde naam door.
- Bij **Containers** voegt de groepering **Stack** Swarm-stacks en Compose-projecten samen, en **Service** alle containers van een service.
- Swarm herstart een gecrashte container niet, maar maakt een nieuwe. Kazami telt dat als een herstart, dus een herstartlus is ook hier te zien.
- Zulke containers hebben geen knoppen om ze te beheren: Swarm zou een gestopte container meteen door een nieuwe vervangen. Wijzig de service zelf, bijvoorbeeld met `docker service update --force shop_api`.
- Wil je het cluster als geheel zien, met de servers, het benodigde aantal containers en wat niet start, schakel dan [clusters](clusters) in. Daar lees je ook hoe je Kubernetes aansluit.
