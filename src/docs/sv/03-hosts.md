---
title: Värdar, tjänster och containrar
description: Hur du lägger till en server och var du hittar dess diagram, program, containrar och loggar.
---

## Värdlistan

**Värdar** visar alla maskiner där agenten körs. Högst upp ser du hur många värdar som är online och hur många som är offline.

![Värdlistan som kort](hosts.jpg)

- **Kort**, **Tabell** eller **Karta** – tre vyer av samma lista. På kartan är varje värd en ruta som färgas efter valt mätvärde.
- Filter: per projekt, **Kräver åtgärd**, **Offline**. Sökningen gäller namn, OS, IP och taggar.
- En värd kräver åtgärd om den är tyst eller om någon av dess containrar har problem.

Listan uppdateras av sig själv: en container som har kraschat syns efter ett par sekunder. En värd är **offline** när dess agent inte har skickat något på 90 sekunder.

## Lägg till en värd

Klicka på **Lägg till värd** så öppnas en guide i fyra steg.

1. **Metod.** `docker run` – ett enda kommando på servern. **Docker Compose** – en tjänst i din compose-fil. **Egen OTLP-källa** – om du redan har en OpenTelemetry Collector eller ett SDK.
2. **Uppgifter.** Värdens namn (brukar vara samma som maskinens hostname) och projektet.
3. **Installation.** Kopiera kommandot och kör det på servern. Mottagningsnyckeln är redan ifylld.
4. **Kontroll.** Kazami väntar på första data från agenten och säger till när värden har dykt upp.

![Guiden för att lägga till en värd](add-host.jpg)

> **Viktigt.** Agenten behöver åtkomst till Dockers socket för att se containrar. Om värden inte har några kan du låta bli att ge den åtkomsten: systemets mätvärden kommer in ändå.

### Vad agenten gör

- **Den läser bara.** Serverns diskar är monterade utan skrivrätt, och Docker får bara frågor. Agenten startar och stoppar containrar bara om du själv [tillåter det](#styrning-av-containrar) på servern.
- **Den tar inte emot något utifrån.** Agenten skickar själv data till hubben, så du behöver inte öppna några portar på servern.
- **Den sparar data när anslutningen är nere.** Så länge hubben är borta skriver agenten data till disken (högst 256 MB) och skickar dem när anslutningen är tillbaka. Det är därför volymen `kazami-agent` finns i kommandot, så ta inte bort den.

En disk som anslöts efter att agenten hade startat syns i diagrammen efter `docker restart kazami-agent`.

### Agentens inställningar

De är miljövariabler i kommandot. Bara de två första är obligatoriska.

| Variabel | Betydelse |
| --- | --- |
| `KAZAMI_HUB` | Hubbens adress |
| `KAZAMI_TOKEN` | Nyckeln från guiden |
| `KAZAMI_HOSTNAME` | Värdens namn i Kazami; utan den används serverns hostname |
| `KAZAMI_TAGS` | Taggar åtskilda med komma, högst åtta |
| `KAZAMI_PROJECT` | Projektets kortnamn, om nyckeln inte hör till något projekt |
| `KAZAMI_BUFFER_MB` | Hur mycket diskutrymme som får användas när hubben är borta, 256 som standard |
| `KAZAMI_CA_FILE` | En fil med certifikatet för din egen certifikatutfärdare, om hubben använder en sådan |
| `KAZAMI_HUB_PIN` | Fingeravtrycket för nyckeln hos en hubb som själv har signerat sitt certifikat |
| `KAZAMI_ACTIONS` | `true` tillåter att serverns containrar startas, stoppas och startas om från Kazami, se nedan |
| `KAZAMI_DOCKER_SOCKET` | Var Docker eller Podman finns, `/var/run/docker.sock` som standard |
| `KAZAMI_SCRAPE_ALLOW` | Vad agenten får läsa av utöver sin egen server, till exempel `10.0.5.0/24,10.0.7.3`. Som standard bara den egna servern. `off` förbjuder all avläsning |
| `KAZAMI_LOGS_ALLOW` | Andra mappar där agenten får läsa loggfiler, till exempel `/srv/shop/logs,/opt/app/logs`. Som standard bara `/var/log`. `off` förbjuder all filläsning |
| `KAZAMI_CHECKS_ALLOW` | I vilka andra privata nätverk agenten får [kontrollera adresser](checks#vem-som-kontrollerar), till exempel `10.0.5.0/24`. `off` förbjuder alla kontroller |
| `KAZAMI_PROCESSES` | Vad som samlas in om [processer](#processer): `on` är programmens namn och gäller som standard, `args` är även argumenten, `off` är ingenting |
| `KAZAMI_SMART` | `true` frågar diskarna om deras hälsa. Kräver fler rättigheter, se nedan |
| `KAZAMI_WATCH_…` | Vem agenten meddelar [om själva hubben slutar fungera](alerts#om-själva-hubben-slutar-fungera) |
| `KAZAMI_HUB_CONNECT` | Vart agenten ansluter i stället för till hubbens adress, till exempel `127.0.0.1:443` för en agent bredvid hubben |

### En server utan Docker

Agenten är ett enda program, så den kan också köras som en systemd-tjänst. Lägg `kazami-agent` i `/usr/local/bin` och den färdiga tjänstefilen `kazami-agent.service` i `/etc/systemd/system`, och skriv hubbens adress och nyckeln i `/etc/kazami-agent.env`. Kör sedan `systemctl enable --now kazami-agent`.

### Podman

Agenten ser containrar i Podman 4 och nyare på samma sätt som i Docker. Slå först på Podmans socket på servern och se till att containrarna startar efter en omstart:

```bash
sudo systemctl enable --now podman.socket podman-restart
```

Ta sedan kommandot från guiden, byt `docker run` mot `sudo podman run` och raderna `--restart` och `docker.sock` mot de här:

```bash
  --restart always \
  --security-opt label=disable \
  -v /run/podman/podman.sock:/var/run/docker.sock:ro \
```

Raden `label=disable` behövs där SELinux är aktivt: utan den släpps agenten inte fram till socketen. Om agenten körs som en systemd-tjänst räcker det med `KAZAMI_DOCKER_SOCKET=/run/podman/podman.sock` i `/etc/kazami-agent.env`.

**En vanlig användares containrar.** Varje användare har sin egen Podman, och agenten tittar bara i en. Kör `systemctl --user enable --now podman.socket` som den användaren, montera socketen `/run/user/1000/podman/podman.sock` (med användarens nummer i stället för 1000) och lägg till `--cap-add DAC_OVERRIDE` i kommandot: utan den rättigheten går det inte att öppna en annan användares socket.

### Diskarnas hälsa

Agenten ser mdraid-arrayer och ZFS-pooler direkt: om en array har tappat en disk och om en återuppbyggnad pågår. För att fråga själva disken om dess hälsa (SMART) behövs fler rättigheter, så det är avstängt som standard.

- **En ny värd** – slå på **Diskhälsa (SMART)** i guiden.
- **Servern med hubben** – kör installationsskriptet igen med `--smart`.
- **Agenten är redan igång** – ta bort containern och kör samma kommando med raderna nedan tillagda. Nyckeln och volymen är desamma.

```bash
  --cap-add SYS_RAWIO --cap-add SYS_ADMIN \
  --device-cgroup-rule 'b 8:* r' \
  --device-cgroup-rule 'b 259:* r' \
  --device-cgroup-rule 'c 10:249 r' \
  -e KAZAMI_SMART=true \
```

För systemd-tjänsten lägger du till `KAZAMI_SMART=true` i `/etc/kazami-agent.env`, kör `systemctl edit kazami-agent`, skriver raderna nedan och startar om tjänsten:

```ini
[Service]
CapabilityBoundingSet=CAP_SYS_RAWIO CAP_SYS_ADMIN
```

> **Viktigt.** `SYS_ADMIN` är en omfattande rättighet, nära en systemadministratörs. Agenten läser bara med den, men om det är för mycket för dig låter du SMART vara avstängt: arrayer och pooler syns ändå.

Agenten frågar diskarna var tionde minut och väcker inte dem som sover. Medan en disk sover ser du vad den svarade senast. Med SMART får du också utrymme och fel för ZFS-pooler.

SAS-diskar och diskar bakom en RAID-styrenhet i hårdvara syns inte. Virtuella diskar har ingen hälsa att visa.

### Grafikkort

- **AMD och Intel** fungerar utan några inställningar. För Intel är användningen andelen tid då kortet inte sov.
- **NVIDIA** kräver drivrutinen och NVIDIA Container Toolkit. Slå på **NVIDIA-grafikkort** i guiden eller lägg till `--gpus all` i kommandot. Systemd-tjänsten behöver bara drivrutinen med programmet `nvidia-smi`.

Agenten väcker inte ett kort som har somnat: då är användningen noll.

## Värdens sida

Öppna en värd i listan för att se alla dess mätvärden: CPU, minne, disk, nätverk, Load avg och temperatur, och även grafikkort, fläktar och batteri om servern har sådana. Välj diagrammens period högst upp på sidan (1 h, 6 h, 24 h, 7 d). Data uppdateras automatiskt.

![Värdens sida: diagram och händelser](host.jpg)

Dra över ett diagram för att markera ett tidsintervall. Det markeras i alla diagram, och knappen **Loggar för intervallet** öppnar värdens loggar för just den tiden.

Knappen **Zooma in** visar bara det intervallet.

Diagrammen ligger under varandra på en gemensam tidsaxel: peka på ett av dem så ser du vad de andra visade i samma ögonblick. Den prickade linjen är samma tid i går, eller för en vecka sedan om perioden är längre än ett dygn. Om värden har varit tyst är den tiden rödmarkerad i alla diagram.

Till höger om diagrammen finns värdens händelser, containrarna som belastar den mest, diskarnas tillstånd, loggarna som samlas in och uppgifter om servern.

### Processer

Under diagrammen för CPU och minne ser du vilka program som belastade servern. Dra över en topp så visar listan vem som orsakade den, även om det var i natt. Utan markering visas de senaste fem minuterna.

- **En rad är ett program.** Tjugo `php-fpm`-processer i en container blir en rad med talet 20.
- **Bredvid namnet** står containern med en länk, eller systemd-tjänsten.
- **CPU** är medelvärdet över den valda tiden, 100 % är en kärna. **Minne** är det högsta värdet under tiden. Det som ett programs processer delar räknas en gång.
- **Bara det som märks.** Agenten skickar de tio som använder mest CPU och de tio som använder mest minne, från 1 % av en kärna eller 50 MB. Ett program som saknas i listan kan alltså ändå finnas på servern.
- **Korta processer**, till exempel stegen i ett bygge, syns som belastning från programmet som startade dem.

Containerns sida har samma lista om det körs mer än ett program i den. För dashboards finns de färdiga mätvärdena **Processernas CPU** och **Processernas minne**, och du kan fråga Kazami AI: ”vad belastade db-01 klockan tre i natt?”.

Som standard skickar agenten bara programmens namn, eftersom argumenten kan innehålla lösenord. Behöver du argumenten anger du `KAZAMI_PROCESSES=args` på själva servern. Agenten döljer det som ser ut som ett lösenord innan något skickas, men ingen kan känna igen varenda hemlighet. `KAZAMI_PROCESSES=off` stänger av det här. Inget av detta går att ändra från hubben.

Hur mycket processerna läser från och skriver till diskarna berättar kärnan bara för den som har rättigheten `SYS_PTRACE`: lägg till `--cap-add SYS_PTRACE` i agentens kommando. Rättigheten gör det möjligt att läsa minnet hos vilket program som helst på servern, så ge den inte i onödan.

### Loggar från filer

Skriver ett program sina loggar till en fil i stället för till containerns stdout? Agenten läser dem också.

1. Tryck på **Ställ in** i kortet **Loggar** på värdens sida.
2. Välj en av filerna som agenten har hittat, eller tryck på **Lägg till fil** och ange den fullständiga sökvägen. Den får innehålla `*` och `?`: `/var/log/nginx/*.log`.
3. Kontrollera namnet: raderna finns under det i **Loggar**. Om det är namnet på en tjänst utan container finns raderna även på tjänstens sida.
4. Spara. Efter en halv minut ser du bredvid filen om agenten läser den, och annars varför inte.

För filer från nginx, Postgres och MySQL läser Kazami ut fälten direkt: du kan söka på `status:>=500` eller räkna rader efter `path`. Det styrs av reglaget under filen, och du behöver bara slå på det en gång.

- **Gamla rader** skickas inte: bara den senaste timmen och sedan allt nytt.
- **Rotation** tappar inga rader. Med `copytruncate` ska kopian inte komprimeras direkt (`delaycompress`): agenten läser de sista raderna från den. Efter en omstart fortsätter agenten från samma ställe.
- **Poster på flera rader**, till exempel ett fel med sin stack trace, kommer in som en rad.
- **Komprimerade filer** (`.gz`) och binära filer läses inte.
- En värd kan ha högst 20 sökvägar och 100 filer.

**Andra mappar.** Agenten läser bara `/var/log`: annars skulle den som tar sig in i hubben kunna läsa vilken fil som helst på servern. Serverns ägare tillåter andra mappar på själva servern:

- **En ny värd** – ange dem i **Mappar med loggar** i guiden.
- **Servern med hubben** – lägg till raden `KAZAMI_LOGS_ALLOW=/srv/shop/logs` i `/opt/kazami/.env` och kör `docker compose up -d` där.
- **En agent som redan är igång** – ta bort dess container och kör samma kommando med `-e KAZAMI_LOGS_ALLOW=/srv/shop/logs` tillagt. Nyckeln och volymen är desamma.

Agenten öppnar inte en länk som leder ut ur en tillåten mapp.

### Diskar och arrayer

Avsnittet visas när agenten känner till diskar, RAID-arrayer eller ZFS-pooler. Det som kräver åtgärd står först.

| Tillstånd | Vad det betyder | Vad du gör |
| --- | --- | --- |
| **felfri** | Allt är bra | — |
| **utan redundans** | Arrayen eller poolen fungerar men klarar inte ett fel till, eller så har poolen fel | Byt disken som föll bort |
| **på väg att gå sönder** | Disken säger själv att det är dags att byta den | Kontrollera backupen och byt disken |
| **trasig** | Arrayen eller poolen har stannat | Återställ data |
| **rapporterar inte** | Disken berättar inte om sin hälsa | — |

Sektorer som väntar på omallokering och oläsbara sektorer är ett dåligt tecken, även om disken själv anser att den är felfri.

### Flytta eller ta bort en värd

Knappen **Hantera** högst upp på sidan visas för dem som får ändra värdar.

- **Värdens projekt.** Nya data hamnar i det valda projektet, gamla diagram ligger kvar i det tidigare. Valet här väger tyngre än agentens nyckel: nyckeln avgör bara vid den första anslutningen.
- **Ta bort värden.** Värden försvinner ur listorna och dess agent slutar skicka data. Mätvärden som redan är insamlade finns kvar tills lagringstiden går ut.

Om du ändrar `KAZAMI_HOSTNAME` är det fortfarande samma värd, och gamla länkar till den fungerar. I diagrammen ligger data under det gamla namnet för sig.

## Tjänster

En **tjänst** är ett program, till exempel ett API eller en databas, hur många containrar det än har. Du behöver inte ställa in något, Kazami hittar tjänsterna på egen hand:

- **Docker Compose och Podman** – en tjänst i compose-filen. Flera containrar för den på samma server är en och samma tjänst.
- **Docker Swarm** – en tjänst i en stack med dess containrar på alla servrar.
- **En container utan Compose** – en tjänst med containerns namn.
- **OTLP** – ett program som själv skickar mätvärden, loggar och spårningar, efter sitt `service.name`.

Tjänstens sida visar anrop, belastningen från alla dess containrar och loggar på en och samma tidsaxel. Anrop, fel och svarstid finns där om programmet skickar spårningar eller HTTP-mätvärden via OTLP. Under diagrammen står vanliga fel från loggarna, till höger händelser, värdar, containrar och datakällor. **”2 av 3 containrar igång”** räknar containrarna som Kazami har hittat: en borttagen container försvinner ur båda talen.

### Mätvärden från databaser och nginx

Kazami känner igen **PostgreSQL**, **MySQL** och MariaDB, **Redis** och Valkey samt **nginx** på containerns image. För dem finns färdiga diagram och regler: anslutningar, frågor, cacheträffar, minne, databasstorlek.

1. Öppna tjänsten och tryck på **Anslut mätvärden**.
2. Kör kommandot som visas. Det skapar en användare som bara kan läsa statistik, med ett färdigt lösenord. För nginx är det ett konfigurationsblock.
3. Tryck på **Kontrollera**. Om något är fel säger Kazami det i klartext: ingen anslutning, fel lösenord, en behörighet som saknas.
4. Tryck på **Visa diagrammen**. Samtidigt slås de färdiga reglerna på. Varje regel gäller för alla program av den här typen i projektet.

Du behöver inte installera något: agenten på samma värd läser av databasen. Databasens port behöver inte heller publiceras.

- **Ett program utan container.** Tryck på **Lägg till tjänst** under **Tjänster** och välj sedan program och värd.
- **En egen image.** Om Kazami inte har känt igen programmet klickar du på typen under tjänstens namn och väljer rätt. Containeretiketten `kazami.type=postgres` (`mysql`, `redis`, `nginx`, `none`) gör samma sak.
- **Det finns redan en exporter.** Tryck på **Samlar en exporter redan in mätvärdena?** i fönstret och välj dess källa.
- **Egna diagram.** **Kopiera till dashboards** gör en kopia av sidan som du kan ändra. Själva sidan uppdateras tillsammans med Kazami.

#### Var lösenordet sparas

Normalt sparar hubben lösenordet krypterat. Om det inte passar dig väljer du **I en fil på värden**: lägg lösenordet i en fil i `/etc/kazami/secrets` och ge Kazami bara filens namn. Agenten läser filen och skickar aldrig innehållet till hubben. När lösenordet byts räcker det att ändra i filen.

#### Vad agenten får göra

- PostgreSQL, MySQL och Redis läses av med Prometheus-exporters. De finns redan i agentens image och körs bara så länge en sådan databas är ansluten. Om agenten körs som en systemd-tjänst packar du upp arkivet `kazami-exporters` från releasen i `/usr/local/lib/kazami-agent`.
- En exporter får inte agentens rättigheter: serverns filer och Docker är stängda för den. Det kräver Linux 5.13 eller nyare. I kärnor före 6.7 begränsas dess utgående anslutningar inte till databasens port.
- Det finns ingen statistik för enskilda tabeller: i en stor databas blir det tiotusentals serier. Behöver du den kör du en egen postgres_exporter och ansluter den som en källa.
- En egen version av en exporter anger du på servern: `KAZAMI_EXPORTER_POSTGRES=/path/to/file`, och på samma sätt `MYSQL` och `REDIS`. Det måste vara en statiskt länkad binär.

### En tjänst på flera servrar

Samma compose-fil på två servrar visas som två tjänster: oftast är det olika program. Om det är ett och samma program klickar du på **Slå ihop** på tjänstens sida, så blir belastning och diagram gemensamma. **Dela upp per värd** tar tillbaka det. Gamla länkar fungerar i båda fallen. Tjänster i Swarm slås ihop av sig själva.

### Koppla ihop OTLP-data med containrar

Om ett program skickar sitt container-id (attributet `container.id`, som många SDK:er lägger till) visar Kazami dess data på tjänstens sida på egen hand. Annars öppnar du programmets tjänst, klickar på **Välj dess containrar** och väljer rätt tjänst. Ikonen bredvid en källa tar bort kopplingen. Ditt val går före det automatiska.

### Tjänster eller containrar i menyn

Menyn till vänster visar en av de två listorna, den andra finns på fliken bredvid. Du väljer under **Inställningar → Allmänt → Tjänster och containrar**, och valet gäller hela organisationen. Nya organisationer börjar med **Tjänster**. Om varje program har en enda container är **Containrar** smidigare.

## Containrar

Längst ner på värdens sida finns dess containrar med de viktigaste mätvärdena. Alla värdars containrar ser du under **Containrar**.

Containrarnas tillstånd:

| Tillstånd | Vad det betyder |
| --- | --- |
| **Igång** | Allt är bra. |
| **Hälsofel** | Containern är igång, men dess hälsokontroll misslyckas. |
| **Omstartsloop** | Containern kraschar och startar om hela tiden. |
| **Kraschad** | Containern avslutades med ett fel. |
| **Stoppad** | Containern avslutades utan fel eller stoppades för hand. |
| **Offline** | Värdens agent svarar inte, så tillståndet är okänt. |

En omstartsloop betyder tre eller fler omstarter på 10 minuter. Kolumnen **Omstarter** visar hur många det blev den senaste timmen.

För en kraschad container ser du varför den kraschade: exitkoden, om minnet tog slut och den sista raden den skrev. Om den raden inte får visas ger du containern etiketten `kazami.logs=false`.

En borttagen container försvinner ur listorna direkt. En som kraschade och sedan togs bort ligger kvar ett dygn till, så att du inte missar den.

Klicka på en container för att se uppgifter om den, diagram, loggar och **Händelser**: starter, krascher och omstarter under 30 dagar. Om en container har fel just nu är tiden sedan felet började markerad i alla diagram.

### Styrning av containrar

På containerns sida går det att **starta**, **stoppa** och **starta om** den. Det är avstängt som standard: du ger tillåtelsen på själva servern, och ingen kan slå på det från Kazami, inte ens ägaren.

- **En ny värd**: slå på **Tillåt styrning** i guiden.
- **Servern med hubben**: kör installationsskriptet igen med `--actions`.
- **Agenten är redan igång**: ta bort agentens container och kör samma kommando med `-e KAZAMI_ACTIONS=true` tillagt. Nyckeln och volymen är desamma.

Knapparna visas för ägaren, administratörer och dem vars roll har behörigheten **Styrning av containrar**. En tekniker har den inte som standard. API-tokens, Kazami AI och assistenter via MCP kan inte styra containrar.

När du stoppar eller startar om får du bekräfta med ett klick till. Varje åtgärd hamnar i **Granskningslogg**: vem som gjorde vad och när, och varför det misslyckades om det gjorde det. Om agenten inte svarar inom 10 sekunder avbryts kommandot och utförs inte senare.

Vill du förbjuda det för en enskild container ger du den etiketten `kazami.actions=false`. Hubben och agenten har den redan. Kazami kan inte ta bort containrar, ändra deras inställningar eller öppna en terminal i dem.

> **Viktigt.** Med den här tillåtelsen kan den som tar sig in i hubben stoppa containrar på servern. Slå bara på den där du verkligen behöver den, och be alla att slå på inloggning med kod.

### Docker Swarm

Installera en agent på varje server i klustret: den ser bara sin egen servers containrar. Du behöver inte ställa in något.

- En container får namn efter sin plats i tjänsten: `shop_api.2` är den andra containern i tjänsten `api` från stacken `shop`. När Swarm byter ut en container mot en ny fortsätter dess historik och diagram under samma namn.
- Under **Containrar** samlar grupperingen **Stack** stackar i Swarm och projekt i Compose, och **Tjänst** samlar en tjänsts alla containrar.
- Swarm startar inte om en kraschad container utan skapar en ny. Kazami räknar det som en omstart, så en omstartsloop syns även här.
- Sådana containrar har inga knappar för styrning: Swarm skulle genast ersätta en stoppad container med en ny. Ändra själva tjänsten i stället, till exempel med `docker service update --force shop_api`.
- Vill du se klustret som helhet, med dess servrar, hur många containrar som behövs och vad som inte startar, slår du på [kluster](clusters). Där står också hur du ansluter Kubernetes.
