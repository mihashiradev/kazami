---
title: Hosturi, servicii și containere
description: Cum adăugați un server și unde îi găsiți graficele, programele, containerele și logurile.
---

## Lista de hosturi

**Hosturi** arată toate mașinile pe care rulează agentul. Sus vedeți câte hosturi sunt online și câte sunt offline.

![Lista de hosturi sub formă de carduri](hosts.jpg)

- **Carduri**, **Tabel** sau **Hartă**: trei moduri de a vedea aceeași listă. Pe hartă, fiecare host este un pătrat colorat după metrica aleasă.
- Filtre: după proiect, **Necesită atenție**, **Offline**. Căutarea merge după nume, sistem de operare, IP și taguri.
- Un host necesită atenție dacă nu răspunde sau dacă unele dintre containerele lui au probleme.

Lista se actualizează singură: un container căzut apare în câteva secunde. Un host este **offline** când agentul lui nu a mai trimis nimic de 90 de secunde.

## Adăugarea unui host

Apăsați **Adaugă host** și se deschide un asistent cu patru pași.

1. **Metodă.** `docker run`: o singură comandă pe server. **Docker Compose**: un serviciu pentru fișierul dvs. compose. **Sursă OTLP proprie**: dacă aveți deja un OpenTelemetry Collector sau un SDK.
2. **Detalii.** Numele hostului (de obicei același cu hostname-ul) și proiectul.
3. **Instalare.** Copiați comanda și rulați-o pe server. Cheia de ingestie este deja completată.
4. **Verificare.** Kazami așteaptă primele date de la agent și vă anunță când apare hostul.

![Asistentul de adăugare a unui host](add-host.jpg)

> **Important.** Pentru a vedea containerele, agentul are nevoie de acces la socketul Docker. Dacă pe host nu există containere, nu trebuie să îi dați acest acces: metricile sistemului sosesc oricum.

### Ce face agentul

- **Doar citește.** Discurile serverului îi sunt conectate fără drept de scriere, iar Docker primește de la el numai întrebări. Agentul pornește și oprește containere numai dacă [îi permiteți](#controlul-containerelor) acest lucru chiar pe server.
- **Nu așteaptă nimic din afară.** Agentul trimite singur datele către hub, deci nu trebuie deschis niciun port pe server.
- **Păstrează datele cât timp nu există conexiune.** Dacă hubul nu este disponibil, agentul scrie datele pe disc (cel mult 256 MB) și le trimite când revine conexiunea. Pentru asta există în comandă volumul `kazami-agent`, așa că nu îl eliminați.

Un disc conectat după pornirea agentului apare pe grafice după `docker restart kazami-agent`.

### Setările agentului

Sunt variabile de mediu din comandă. Numai primele două sunt obligatorii.

| Variabilă | Ce înseamnă |
| --- | --- |
| `KAZAMI_HUB` | Adresa hubului |
| `KAZAMI_TOKEN` | Cheia din asistent |
| `KAZAMI_HOSTNAME` | Numele hostului în Kazami; fără ea se folosește hostname-ul serverului |
| `KAZAMI_TAGS` | Taguri separate prin virgulă, cel mult opt |
| `KAZAMI_PROJECT` | Numele scurt al proiectului, dacă cheia nu are unul |
| `KAZAMI_BUFFER_MB` | Cât spațiu pe disc poate fi ocupat cât timp hubul nu este disponibil, implicit 256 |
| `KAZAMI_CA_FILE` | Fișierul cu certificatul autorității proprii, dacă hubul folosește una |
| `KAZAMI_HUB_PIN` | Amprenta cheii unui hub care și-a semnat singur certificatul |
| `KAZAMI_ACTIONS` | `true` permite pornirea, oprirea și repornirea containerelor de pe acest server, vedeți mai jos |
| `KAZAMI_DOCKER_SOCKET` | Unde se află Docker sau Podman, implicit `/var/run/docker.sock` |
| `KAZAMI_SCRAPE_ALLOW` | Ce altceva mai poate citi agentul, de exemplu `10.0.5.0/24,10.0.7.3`. Implicit, numai propriul server. `off` interzice complet citirea |
| `KAZAMI_LOGS_ALLOW` | Alte foldere din care agentul poate citi fișiere cu loguri, de exemplu `/srv/shop/logs,/opt/app/logs`. Implicit, numai `/var/log`. `off` interzice complet citirea fișierelor |
| `KAZAMI_CHECKS_ALLOW` | În ce alte rețele private poate agentul să [verifice adrese](checks#cine-verifică), de exemplu `10.0.5.0/24`. `off` interzice complet verificările |
| `KAZAMI_PROCESSES` | Ce se colectează despre [procese](#procese): `on` înseamnă numele programelor (implicit), `args` include și argumentele, `off` înseamnă nimic |
| `KAZAMI_SMART` | `true` întreabă discurile despre starea lor. Este nevoie de mai multe drepturi, vedeți mai jos |
| `KAZAMI_WATCH_…` | Pe cine anunță acest agent [dacă hubul însuși cade](alerts#dacă-hubul-însuși-cade) |
| `KAZAMI_HUB_CONNECT` | Unde se conectează agentul în locul adresei hubului, de exemplu `127.0.0.1:443` pentru un agent aflat lângă hub |

### Un server fără Docker

Agentul este un singur program, așa că poate rula și ca serviciu systemd. Puneți `kazami-agent` în `/usr/local/bin` și fișierul de serviciu `kazami-agent.service`, deja pregătit, în `/etc/systemd/system`, apoi scrieți adresa hubului și cheia în `/etc/kazami-agent.env`. La final rulați `systemctl enable --now kazami-agent`.

### Podman

Agentul vede containerele Podman, începând cu versiunea 4, la fel ca pe cele Docker. Activați mai întâi pe server socketul Podman și pornirea containerelor după un reboot:

```bash
sudo systemctl enable --now podman.socket podman-restart
```

Apoi luați comanda din asistent, înlocuiți `docker run` cu `sudo podman run`, iar liniile cu `--restart` și `docker.sock` cu acestea:

```bash
  --restart always \
  --security-opt label=disable \
  -v /run/podman/podman.sock:/var/run/docker.sock:ro \
```

Linia `label=disable` este necesară acolo unde este activ SELinux: fără ea, agentul nu este lăsat să ajungă la socket. Dacă agentul rulează ca serviciu systemd, ajunge `KAZAMI_DOCKER_SOCKET=/run/podman/podman.sock` în `/etc/kazami-agent.env`.

**Containerele unui utilizator obișnuit.** Fiecare utilizator are propriul Podman, iar agentul se uită numai într-unul. Rulați ca acel utilizator `systemctl --user enable --now podman.socket`, conectați socketul `/run/user/1000/podman/podman.sock` (cu numărul utilizatorului în loc de 1000) și adăugați la comandă `--cap-add DAC_OVERRIDE`: fără acest drept, socketul altui utilizator nu poate fi deschis.

### Starea discurilor

Matricele mdraid și poolurile ZFS sunt văzute de agent din prima: dacă o matrice a pierdut un disc și dacă reconstrucția este în curs. Pentru a întreba chiar discul despre starea lui (SMART), agentul are nevoie de mai multe drepturi, de aceea opțiunea este dezactivată implicit.

- **Un host nou**: activați **Starea discurilor (SMART)** în asistent.
- **Serverul hubului**: rulați din nou instalatorul cu `--smart`.
- **Agentul rulează deja**: eliminați containerul și rulați aceeași comandă, la care adăugați liniile de mai jos. Cheia și volumul rămân aceleași.

```bash
  --cap-add SYS_RAWIO --cap-add SYS_ADMIN \
  --device-cgroup-rule 'b 8:* r' \
  --device-cgroup-rule 'b 259:* r' \
  --device-cgroup-rule 'c 10:249 r' \
  -e KAZAMI_SMART=true \
```

Pentru serviciul systemd adăugați `KAZAMI_SMART=true` în `/etc/kazami-agent.env`, rulați `systemctl edit kazami-agent`, scrieți liniile de mai jos și reporniți serviciul:

```ini
[Service]
CapabilityBoundingSet=CAP_SYS_RAWIO CAP_SYS_ADMIN
```

> **Important.** `SYS_ADMIN` este un drept larg, apropiat de cel al unui administrator de sistem. Agentul îl folosește numai pentru citire, dar dacă vi se pare prea mult, lăsați SMART dezactivat: matricele și poolurile se văd și fără el.

Agentul întreabă discurile la fiecare 10 minute și nu le trezește pe cele care dorm. Cât timp un disc doarme, vedeți ce a răspuns ultima dată. Odată cu SMART apar și spațiul și erorile poolurilor ZFS.

Discurile SAS și cele din spatele unui controler RAID hardware nu se văd. Discurile virtuale nu au o stare de raportat.

### Plăci video

- **AMD și Intel** funcționează fără nicio setare. La Intel, utilizarea este ponderea timpului în care placa nu a fost în repaus.
- **NVIDIA** are nevoie de driver și de NVIDIA Container Toolkit. Activați **Placă video NVIDIA** în asistent sau adăugați `--gpus all` la comandă. Serviciului systemd îi ajunge driverul, împreună cu programul `nvidia-smi`.

Agentul nu trezește o placă adormită: utilizarea ei este zero.

## Pagina hostului

Deschideți un host din listă și îi vedeți toate metricile: CPU, memorie, disc, rețea, Load avg și temperatură. Dacă serverul le are, apar și plăcile video, ventilatoarele și bateria. Perioada graficelor se alege în partea de sus a paginii (1h, 6h, 24h, 7z), iar datele se actualizează automat.

![Pagina hostului: grafice și evenimente](host.jpg)

Trageți cu mouse-ul peste orice grafic pentru a alege un interval de timp: se evidențiază pe toate graficele, iar butonul **Logurile din interval** deschide logurile hostului exact pentru acea perioadă.

Butonul **Mărește** afișează numai intervalul ales.

Graficele stau unul sub altul pe o axă de timp comună: treceți cu mouse-ul peste oricare și vedeți ce se întâmpla în acel moment pe celelalte. Linia punctată arată aceeași oră de ieri sau, la perioade mai lungi de o zi, de acum o săptămână. Dacă hostul nu a răspuns o vreme, intervalul este marcat cu roșu pe toate graficele.

În dreapta graficelor se află evenimentele hostului, containerele care îl încarcă cel mai mult, starea discurilor, logurile colectate și detalii despre server.

### Procese

Sub graficele de CPU și memorie vedeți ce programe au încărcat serverul. Trageți cu mouse-ul peste un vârf și lista arată cine l-a produs, chiar dacă s-a întâmplat azi-noapte. Fără selecție, lista arată ultimele cinci minute.

- **O linie înseamnă un program.** Douăzeci de procese `php-fpm` dintr-un container sunt o singură linie, cu numărul 20.
- **Lângă nume** este containerul, cu link, sau unitatea systemd.
- **CPU** este media pe intervalul ales, iar 100% înseamnă un nucleu. **Memorie** este valoarea maximă din interval; ce au în comun procesele aceluiași program se numără o singură dată.
- **Numai ce contează.** Agentul trimite primele zece programe după CPU și primele zece după memorie, începând de la 1% dintr-un nucleu sau 50 MB. Dacă un program nu este în listă, poate totuși să ruleze pe server.
- **Procesele scurte**, de exemplu pașii unui build, apar ca încărcare a programului care le-a pornit.

Aceeași listă există și pe pagina unui container, dacă în el rulează mai multe programe. Pentru dashboarduri există metricile predefinite **CPU procese** și **Memorie procese**, iar pe Kazami AI îl puteți întreba: „ce a încărcat db-01 la trei noaptea?”.

Implicit, agentul trimite numai numele programelor, pentru că argumentele pot conține parole. Dacă aveți nevoie de argumente, setați `KAZAMI_PROCESSES=args` chiar pe server. Agentul ascunde ce seamănă cu o parolă înainte de trimitere, dar nimeni nu poate recunoaște toate secretele. `KAZAMI_PROCESSES=off` oprește colectarea. Niciuna dintre opțiuni nu poate fi schimbată din hub.

Cât citesc procesele de pe disc și cât scriu pe el, kernelul spune numai cu dreptul `SYS_PTRACE`: adăugați `--cap-add SYS_PTRACE` la comanda agentului. Acest drept permite citirea memoriei oricărui program de pe server, așa că nu îl acordați fără motiv.

### Loguri din fișiere

Un program scrie logurile într-un fișier, nu în stdout-ul unui container? Agentul le citește și pe acestea.

1. Pe pagina hostului, în cardul **Loguri**, apăsați **Configurează**.
2. Alegeți un fișier dintre cele găsite de agent sau apăsați **Adaugă un fișier** și introduceți calea completă. Calea poate conține `*` și `?`: `/var/log/nginx/*.log`.
3. Verificați numele: sub el găsiți liniile în **Loguri**. Dacă este numele unui serviciu fără container, liniile apar și pe pagina acelui serviciu.
4. Salvați. În jumătate de minut vedeți lângă fișier dacă agentul îl citește și, dacă nu, de ce.

Din fișierele nginx, Postgres și MySQL, Kazami extrage imediat câmpurile: puteți căuta `status:>=500` sau număra liniile după `path`. Pentru asta există comutatorul de sub fișier, care se activează o singură dată.

- **Liniile vechi** nu se trimit: numai ultima oră, apoi tot ce este nou.
- **Rotația** nu pierde linii. Cu `copytruncate`, nu comprimați copia imediat (`delaycompress`): agentul citește din ea ultimele linii. După o repornire continuă din același loc.
- **Înregistrările pe mai multe linii**, de exemplu o eroare cu stack trace, sosesc ca o singură linie.
- **Fișierele comprimate** (`.gz`) și cele binare nu se citesc.
- Un host poate avea cel mult 20 de căi și 100 de fișiere.

**Alte foldere.** Agentul citește numai `/var/log`: altfel, oricine ajunge în hub ar putea citi orice fișier de pe server. Celelalte foldere le permite proprietarul serverului, chiar pe server:

- **Un host nou**: introduceți-le în **Foldere cu loguri** în asistent.
- **Serverul hubului**: adăugați linia `KAZAMI_LOGS_ALLOW=/srv/shop/logs` în `/opt/kazami/.env` și rulați acolo `docker compose up -d`.
- **Un agent care rulează deja**: eliminați-i containerul și rulați aceeași comandă, la care adăugați `-e KAZAMI_LOGS_ALLOW=/srv/shop/logs`. Cheia și volumul rămân aceleași.

Agentul nu deschide un link care duce în afara unui folder permis.

### Discuri și matrice RAID

Secțiunea apare când agentul știe despre discuri, matrice RAID sau pooluri ZFS. Ce necesită atenție este primul.

| Stare | Ce înseamnă | Ce este de făcut |
| --- | --- | --- |
| **în regulă** | Totul este bine | – |
| **fără redundanță** | Matricea sau poolul funcționează, dar nu mai rezistă la încă o defecțiune, sau poolul are erori | Înlocuiți discul care a ieșit din matrice |
| **se va defecta curând** | Chiar discul spune că trebuie înlocuit | Verificați backupul și înlocuiți discul |
| **defect** | Matricea sau poolul s-a oprit | Restaurați datele |
| **nu raportează** | Discul nu spune nimic despre starea lui | – |

Sectoarele care așteaptă înlocuirea și cele imposibil de citit sunt un semn rău, chiar dacă discul se consideră în regulă.

### Mutarea sau eliminarea unui host

Butonul **Administrează** din partea de sus a paginii este vizibil pentru cei care pot modifica hosturile.

- **Proiectul hostului.** Datele noi ajung în proiectul ales, graficele vechi rămân în cel anterior. Alegerea de aici este mai puternică decât cheia agentului: cheia contează numai la prima conectare.
- **Elimină hostul.** Hostul dispare din liste, iar agentul lui nu mai trimite date. Metricile colectate deja rămân până la sfârșitul perioadei de retenție.

Dacă schimbați `KAZAMI_HOSTNAME`, hostul rămâne același și linkurile vechi către el funcționează în continuare. Pe grafice, datele de sub numele vechi rămân separate.

## Servicii

Un **serviciu** este un singur program, de exemplu un API sau o bază de date, oricâte containere ar avea. Nu trebuie configurat nimic, Kazami găsește singur serviciile:

- **Docker Compose și Podman**: un serviciu din fișierul compose. Mai multe containere ale lui pe același server sunt un singur serviciu.
- **Docker Swarm**: un serviciu dintr-un stack, cu containerele lui de pe toate serverele.
- **Un container fără Compose**: un serviciu cu numele containerului.
- **OTLP**: un program care își trimite singur metricile, logurile și trace-urile, recunoscut după `service.name`.

Pagina unui serviciu arată pe o singură axă de timp cererile, încărcarea tuturor containerelor lui și logurile. Cererile, erorile și timpul de răspuns apar dacă programul trimite prin OTLP trace-uri sau metrici HTTP. Sub grafice sunt erorile frecvente din loguri, iar în dreapta evenimentele, hosturile, containerele și sursele de date. **„Containere pornite: 2 din 3”** numără containerele găsite de Kazami: unul eliminat dispare din ambele numere.

### Metricile bazelor de date și ale nginx

Kazami recunoaște după imaginea containerului **PostgreSQL**, **MySQL** și MariaDB, **Redis** și Valkey, precum și **nginx**. Pentru ele există grafice și reguli predefinite: conexiuni, interogări, cache hit, memorie, mărimea bazelor.

1. Deschideți serviciul și apăsați **Conectează metricile**.
2. Rulați comanda afișată. Ea creează un utilizator care poate doar citi statistici, cu o parolă deja generată. Pentru nginx este un bloc de configurație.
3. Apăsați **Verifică**. Dacă ceva nu este în regulă, Kazami spune în cuvinte ce anume: nu există conexiune, parola este greșită, lipsește un drept.
4. Apăsați **Arată graficele**. Se activează și regulile predefinite. Fiecare acoperă toate programele de acest tip din proiect.

Nu trebuie instalat nimic: baza de date este citită de agentul de pe același host. Nici portul ei nu trebuie publicat.

- **Un program fără container.** În **Servicii** apăsați **Adaugă un serviciu**, apoi alegeți programul și hostul.
- **O imagine proprie.** Dacă Kazami nu a recunoscut programul, apăsați pe tipul de sub numele serviciului și alegeți-l pe cel potrivit. Același efect îl are eticheta containerului `kazami.type=postgres` (`mysql`, `redis`, `nginx`, `none`).
- **Există deja un exporter.** În fereastră apăsați **Metricile sunt deja colectate de un exporter?** și alegeți sursa lui.
- **Grafice proprii.** **Copiază în dashboarduri** creează o copie a paginii pe care o puteți modifica. Pagina în sine se actualizează odată cu Kazami.

#### Unde se păstrează parola

De obicei, parola se păstrează criptată pe hub. Dacă nu vă convine, alegeți **Într-un fișier pe host**: puneți parola într-un fișier din `/etc/kazami/secrets` și indicați în Kazami numai numele fișierului. Agentul o citește de acolo și nu o trimite niciodată hubului. După schimbarea parolei este suficient să corectați fișierul.

#### Ce poate face agentul

- PostgreSQL, MySQL și Redis sunt citite de exportere Prometheus. Ele se află deja în imaginea agentului și rulează numai cât timp este conectată o astfel de bază. Dacă agentul rulează ca serviciu systemd, dezarhivați `kazami-exporters` din release în `/usr/local/lib/kazami-agent`.
- Un exporter nu primește drepturile agentului: nu are acces la fișierele serverului și la Docker. Pentru asta este nevoie de Linux 5.13 sau mai nou. Pe kerneluri mai vechi de 6.7, conexiunile lui de ieșire nu sunt limitate la portul bazei de date.
- Nu există statistici pentru fiecare tabel: într-o bază mare ar însemna zeci de mii de serii. Dacă aveți nevoie de ele, rulați propriul postgres_exporter și conectați-l ca sursă.
- Un exporter compilat de dvs. se indică pe server: `KAZAMI_EXPORTER_POSTGRES=/path/to/file`, la fel `MYSQL` și `REDIS`. Trebuie să fie un binar static.

### Un serviciu pe mai multe servere

Același fișier compose pe două servere apare în Kazami ca două servicii: de cele mai multe ori sunt programe diferite. Dacă este un singur program, apăsați **Unește** pe pagina serviciului, iar încărcarea și graficele devin comune. **Separă pe hosturi** revine la situația dinainte. Linkurile vechi funcționează în ambele cazuri. Serviciile Swarm se unesc singure.

### Legarea datelor OTLP de containere

Dacă un program trimite id-ul containerului său (atributul `container.id`, adăugat de multe SDK-uri), Kazami îi arată singur datele pe pagina serviciului. Altfel, deschideți serviciul programului, apăsați **Alege containerele** și indicați-l pe cel potrivit. Pictograma de lângă o sursă anulează legătura. Alegerea dvs. este mai puternică decât cea automată.

### Servicii sau containere în meniu

Meniul din stânga conține una dintre cele două liste, cealaltă este în tabul alăturat. Alegerea se face în **Setări → General → Servicii și containere**, pentru toată organizația. Organizațiile noi încep cu **Servicii**. Dacă fiecare program are un singur container, este mai comod cu **Containere**.

## Containere

În partea de jos a paginii hostului se află containerele lui, cu metricile principale. Pentru lista de pe toate hosturile, deschideți **Containere**.

Stările containerelor:

| Stare | Ce înseamnă |
| --- | --- |
| **Pornite** | Totul este în regulă. |
| **Unhealthy** | Containerul rulează, dar healthcheckul eșuează. |
| **Repornesc în buclă** | Containerul cade și repornește mereu. |
| **Căzute** | Containerul s-a oprit cu eroare. |
| **Oprite** | Containerul s-a încheiat fără eroare sau a fost oprit manual. |
| **Offline** | Agentul de pe host nu răspunde, deci starea nu este cunoscută. |

Repornire în buclă înseamnă trei sau mai multe reporniri în 10 minute. Coloana **Reporniri** arată câte au fost în ultima oră.

Un container căzut spune de ce a căzut: codul de ieșire, lipsa de memorie și ultima linie scrisă. Dacă acea linie nu trebuie afișată, puneți-i containerului eticheta `kazami.logs=false`.

Un container eliminat dispare imediat din liste. Unul care a căzut și a fost eliminat mai rămâne o zi, ca să nu vă scape.

Apăsați pe un container pentru a-i vedea detaliile, graficele, logurile și secțiunea **Evenimente**: porniri, căderi și reporniri din ultimele 30 de zile. Dacă un container are o problemă chiar acum, timpul scurs de la începutul ei este evidențiat pe toate graficele.

### Controlul containerelor

De pe pagina lui, un container poate fi **pornit**, **oprit** și **repornit**. Implicit, controlul este dezactivat: permisiunea se dă chiar pe server și nimeni nu o poate activa din Kazami, nici măcar proprietarul.

- **Un host nou**: activați **Permite controlul** în asistent.
- **Serverul hubului**: rulați din nou instalatorul cu `--actions`.
- **Agentul rulează deja**: eliminați containerul agentului și rulați aceeași comandă, la care adăugați `-e KAZAMI_ACTIONS=true`. Cheia și volumul rămân aceleași.

Butoanele sunt văzute de proprietar, de administratori și de cei al căror rol are dreptul **Controlul containerelor**. Un inginer nu îl are implicit. Tokenurile API, Kazami AI și asistenții conectați prin MCP nu pot controla containere.

Oprirea și repornirea cer încă un clic de confirmare. Fiecare acțiune ajunge în **Jurnal de audit**: cine, ce și când a făcut, iar dacă nu a reușit, de ce. Dacă agentul nu răspunde în 10 secunde, comanda este anulată și nu se mai execută mai târziu.

Pentru a interzice controlul unui anumit container, puneți-i eticheta `kazami.actions=false`. Hubul și agentul o au deja. Kazami nu poate elimina containere, nu le poate modifica setările și nu poate deschide un terminal în ele.

> **Important.** Cu această permisiune, oricine ajunge în hub poate opri containere de pe server. Activați-o acolo unde chiar aveți nevoie și cereți-le oamenilor să activeze autentificarea cu cod.

### Docker Swarm

Puneți un agent pe fiecare server din cluster: el vede numai containerele de pe serverul lui. Nu trebuie configurat nimic.

- Un container este numit după locul lui în serviciu: `shop_api.2` este al doilea container al serviciului `api` din stackul `shop`. Când Swarm înlocuiește un container cu altul nou, istoricul și graficele continuă sub același nume.
- În **Containere**, gruparea **Stack** adună stackurile Swarm și proiectele Compose, iar **Serviciu** adună toate containerele unui serviciu.
- Swarm nu repornește un container căzut, ci creează altul. Kazami numără acest lucru ca repornire, așa că repornirea în buclă se vede și aici.
- Aceste containere nu au butoane de control: în locul celui oprit, Swarm ar pune imediat altul. Modificați serviciul, de exemplu cu `docker service update --force shop_api`.
- Pentru a vedea clusterul în ansamblu, cu serverele lui, cu numărul necesar de containere și cu ce nu pornește, activați [clusterele](clusters). Tot acolo găsiți cum se conectează Kubernetes.
