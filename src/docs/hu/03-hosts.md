---
title: Gazdagépek, szolgáltatások és konténerek
description: Hogyan vehet fel egy szervert, és hol találja a grafikonjait, a programjait, a konténereit és a naplóit.
---

## A gazdagépek listája

A **Gazdagépek** oldalon minden olyan gép szerepel, amelyen fut az ügynök. Felül látható, hány gazdagép online, és hány offline.

![A gazdagépek listája kártyákkal](hosts.jpg)

- **Kártyák**, **Táblázat** vagy **Térkép** — ugyanannak a listának három nézete. A térképen minden gazdagép egy csempe, amelynek színét a kiválasztott metrika adja.
- Szűrők: projekt szerint, **Figyelmet igényel**, **Offline**. A keresés a névben, az operációs rendszerben, az IP-címben és a címkékben keres.
- Egy gazdagép akkor igényel figyelmet, ha nem jelentkezik, vagy ha valamelyik konténere nincs rendben.

A lista magától frissül: a hibás konténer néhány másodpercen belül megjelenik. Egy gazdagép akkor **offline**, ha az ügynöke 90 másodperce nem küldött semmit.

## Gazdagép hozzáadása

Az **Új gazdagép** gomb egy négylépéses varázslót nyit meg.

1. **Mód.** `docker run`: egyetlen parancs a szerveren. **Docker Compose**: egy szolgáltatás a compose-fájlba. **Saját OTLP-forrás**: ha már fut OpenTelemetry Collector vagy SDK.
2. **Adatok.** A gazdagép neve (általában megegyezik a gép hostname értékével) és a projekt.
3. **Telepítés.** Másolja ki a parancsot, és futtassa a szerveren. Az adatküldési kulcs már benne van.
4. **Ellenőrzés.** A Kazami megvárja az ügynök első adatait, és szól, amikor a gazdagép megjelent.

![A gazdagép hozzáadásának varázslója](add-host.jpg)

> **Fontos.** Az ügynöknek hozzá kell férnie a Docker socketjéhez, hogy lássa a konténereket. Ha a gazdagépen nincsenek konténerek, ezt a hozzáférést nem kell megadni: a rendszer metrikái így is megérkeznek.

### Mit csinál az ügynök

- **Csak olvas.** A szerver lemezeit írási jog nélkül kapja meg, a Dockertől pedig csak lekérdez. Konténereket csak akkor indít és állít le, ha ezt magán a szerveren [engedélyezi](#konténerek-vezérlése).
- **Kívülről semmire sem vár.** Az ügynök maga küldi az adatokat a hubnak, ezért a szerveren egyetlen portot sem kell megnyitni.
- **Megőrzi az adatokat, amíg nincs kapcsolat.** Amíg a hub nem érhető el, az ügynök a lemezre írja az adatokat (legfeljebb 256 MB-ot), és elküldi őket, amint helyreállt a kapcsolat. Erre való a parancsban a `kazami-agent` kötet, ezért ne vegye ki belőle.

Az a lemez, amelyet az ügynök indulása után csatlakoztattak, a `docker restart kazami-agent` parancs után jelenik meg a grafikonokon.

### Az ügynök beállításai

Ezek környezeti változók a parancsban. Csak az első kettő kötelező.

| Változó | Jelentése |
| --- | --- |
| `KAZAMI_HUB` | A hub címe |
| `KAZAMI_TOKEN` | A varázslóból kapott kulcs |
| `KAZAMI_HOSTNAME` | A gazdagép neve a Kazamiban; enélkül a szerver hostname értéke |
| `KAZAMI_TAGS` | Címkék vesszővel elválasztva, legfeljebb nyolc |
| `KAZAMI_PROJECT` | A projekt rövid neve, ha a kulcs nem tartozik projekthez |
| `KAZAMI_BUFFER_MB` | Mennyi lemezterületet használjon, amíg a hub nem érhető el; alapértelmezés szerint 256 |
| `KAZAMI_CA_FILE` | A saját tanúsítványkiadó tanúsítványának fájlja, ha a hub ilyet használ |
| `KAZAMI_HUB_PIN` | A hub kulcsának ujjlenyomata, ha a hub saját maga írta alá a tanúsítványát |
| `KAZAMI_ACTIONS` | A `true` engedélyezi a szerver konténereinek indítását, leállítását és újraindítását, lásd lejjebb |
| `KAZAMI_DOCKER_SOCKET` | Hol keresse a Dockert vagy a Podmant; alapértelmezés szerint `/var/run/docker.sock` |
| `KAZAMI_SCRAPE_ALLOW` | Honnan gyűjthet még metrikákat az ügynök, például `10.0.5.0/24,10.0.7.3`. Alapértelmezés szerint csak a saját szerveréről. Az `off` teljesen megtiltja a begyűjtést |
| `KAZAMI_LOGS_ALLOW` | További mappák, amelyekből az ügynök naplófájlokat olvashat, például `/srv/shop/logs,/opt/app/logs`. Alapértelmezés szerint csak a `/var/log`. Az `off` teljesen megtiltja a fájlok olvasását |
| `KAZAMI_CHECKS_ALLOW` | Mely további belső hálózatokban [ellenőrizhet címeket](checks#ki-ellenőriz) az ügynök, például `10.0.5.0/24`. Az `off` teljesen megtiltja az ellenőrzéseket |
| `KAZAMI_PROCESSES` | Mit gyűjtsön a [folyamatokról](#folyamatok): `on`: a programok neve, ez az alapértelmezés; `args`: az argumentumok is; `off`: semmi |
| `KAZAMI_SMART` | A `true` lekérdezi a lemezek állapotát. Több jog kell hozzá, lásd lejjebb |
| `KAZAMI_WATCH_…` | Kinek jelzi ez az ügynök, [ha maga a hub áll le](alerts#ha-maga-a-hub-áll-le) |
| `KAZAMI_HUB_CONNECT` | Hová csatlakozzon a hub címe helyett, például `127.0.0.1:443`, ha az ügynök a hub mellett fut |

### Szerver Docker nélkül

Az ügynök egyetlen program, ezért systemd-szolgáltatásként is futhat. Tegye a `kazami-agent` fájlt a `/usr/local/bin`, a kész `kazami-agent.service` szolgáltatásfájlt pedig az `/etc/systemd/system` mappába, a hub címét és a kulcsot írja az `/etc/kazami-agent.env` fájlba. Ezután futtassa a `systemctl enable --now kazami-agent` parancsot.

### Podman

A Podman 4-es és újabb verzióinak konténereit az ügynök ugyanúgy látja, mint a Dockeréit. Először kapcsolja be a szerveren a Podman socketjét és a konténerek indítását a gép újraindulása után:

```bash
sudo systemctl enable --now podman.socket podman-restart
```

Ezután vegye elő a varázsló parancsát, cserélje le benne a `docker run` részt erre: `sudo podman run`, a `--restart` és a `docker.sock` sort pedig ezekre:

```bash
  --restart always \
  --security-opt label=disable \
  -v /run/podman/podman.sock:/var/run/docker.sock:ro \
```

A `label=disable` sor ott kell, ahol az SELinux működik: enélkül az ügynök nem fér hozzá a sockethez. Ha az ügynök systemd-szolgáltatásként fut, elég a `KAZAMI_DOCKER_SOCKET=/run/podman/podman.sock` sor az `/etc/kazami-agent.env` fájlban.

**Nem root felhasználó konténerei.** Minden felhasználónak saját Podmanje van, az ügynök pedig csak egyet figyel. Az adott felhasználó nevében futtassa a `systemctl --user enable --now podman.socket` parancsot, csatolja a `/run/user/1000/podman/podman.sock` socketet (az 1000 helyére a felhasználó azonosítója kerül), és egészítse ki a parancsot a `--cap-add DAC_OVERRIDE` kapcsolóval: e jog nélkül más felhasználó socketje nem nyitható meg.

### Lemezek állapota

Az mdraid-tömböket és a ZFS-poolokat az ügynök azonnal látja: kiesett-e lemez a tömbből, és folyik-e újraépítés. Ahhoz, hogy magát a lemezt kérdezze le az állapotáról (SMART), több jog kell neki, ezért ez alapértelmezés szerint ki van kapcsolva.

- **Új gazdagép** — kapcsolja be a varázslóban a **Lemezek állapota (SMART)** beállítást.
- **A hub szervere** — futtassa újra a telepítőt a `--smart` kapcsolóval.
- **Az ügynök már fut** — távolítsa el a konténert, és futtassa ugyanazt a parancsot az alábbi sorokkal kiegészítve. A kulcs és a kötet ugyanaz marad.

```bash
  --cap-add SYS_RAWIO --cap-add SYS_ADMIN \
  --device-cgroup-rule 'b 8:* r' \
  --device-cgroup-rule 'b 259:* r' \
  --device-cgroup-rule 'c 10:249 r' \
  -e KAZAMI_SMART=true \
```

A systemd-szolgáltatásnál vegye fel a `KAZAMI_SMART=true` sort az `/etc/kazami-agent.env` fájlba, futtassa a `systemctl edit kazami-agent` parancsot, írja be az alábbi sorokat, majd indítsa újra a szolgáltatást:

```ini
[Service]
CapabilityBoundingSet=CAP_SYS_RAWIO CAP_SYS_ADMIN
```

> **Fontos.** A `SYS_ADMIN` széles körű jog, közel áll a rendszergazdáéhoz. Az ügynök csak olvas vele, de ha ez soknak tűnik, hagyja kikapcsolva a SMART-ot: a tömbök és a poolok enélkül is láthatók.

Az ügynök 10 percenként kérdezi le a lemezeket, és az alvókat nem ébreszti fel. Amíg egy lemez alszik, a legutóbbi válasza látható. A SMART-tal együtt a ZFS-poolok helyfoglalása és hibái is megjelennek.

A SAS-lemezek és a hardveres RAID-vezérlő mögötti lemezek nem láthatók. A virtuális lemezeknek nincs ilyen állapotuk.

### Videokártyák

- **AMD és Intel** — beállítás nélkül működik. Az Intelnél a kihasználtság azt az időarányt jelenti, amikor a kártya nem aludt.
- **NVIDIA** — kell hozzá az illesztőprogram és az NVIDIA Container Toolkit. Kapcsolja be a varázslóban az **NVIDIA videokártya** beállítást, vagy egészítse ki a parancsot a `--gpus all` kapcsolóval. A systemd-szolgáltatáshoz elég az illesztőprogram az `nvidia-smi` programmal.

Az elaludt kártyát az ügynök nem ébreszti fel: a kihasználtsága ilyenkor nulla.

## A gazdagép oldala

Nyisson meg egy gazdagépet a listából, és minden metrikáját látja: a CPU-t, a memóriát, a lemezt, a hálózatot, az átlagos terhelést (Load avg) és a hőmérsékletet. Ha a szerverben vannak, a videokártyákat, a ventilátorokat és az akkumulátort is. A grafikonok időszaka az oldal tetején választható ki (1 h, 6 h, 24 h, 7 nap), az adatok maguktól frissülnek.

![A gazdagép oldala: grafikonok és események](host.jpg)

Húzza végig az egeret bármelyik grafikonon egy szakasz kijelöléséhez: a kijelölés minden grafikonon megjelenik, a **Naplók ebből az időből** gomb pedig a gazdagép naplóit pontosan erre az időszakra nyitja meg.

A **Nagyítás** gomb csak ezt a szakaszt mutatja.

A grafikonok egymás alatt, közös időtengelyen állnak: vigye az egeret bármelyik fölé, és látja, mit mutatott ugyanakkor a többi. A pontozott vonal a tegnapi, egy napnál hosszabb időszaknál az egy héttel korábbi azonos időszakot jelöli. Ha a gazdagép nem jelentkezett, ez az idő minden grafikonon pirossal van kiemelve.

A grafikonoktól jobbra a gazdagép eseményei, az őt leginkább terhelő konténerek, a lemezek állapota, a gyűjtött naplók és a szerver adatai láthatók.

### Folyamatok

A CPU és a memória grafikonja alatt látszik, mely programok terhelték a szervert. Jelöljön ki egy csúcsot a grafikonon, és a lista megmutatja, ki okozta, akkor is, ha tegnap éjjel történt. Kijelölés nélkül az utolsó öt perc látható.

- **Egy sor egy program.** Ha egy konténerben húsz `php-fpm` folyamat fut, az egyetlen sor, mellette a 20-as számmal.
- **A név mellett** a konténer áll hivatkozással, vagy a systemd-egység.
- **CPU:** a kiválasztott idő átlaga, a 100% egy mag. **Memória:** az ez idő alatti legnagyobb érték; amin egy program folyamatai osztoznak, azt csak egyszer számítjuk.
- **Csak a jelentősek.** Az ügynök a CPU és a memória szerinti első tízet küldi el, egy mag 1%-ától vagy 50 MB-tól. Ha egy program nincs a listában, attól még futhat a szerveren.
- **A rövid folyamatok**, például egy build lépései, az őket elindító program terheléseként jelennek meg.

A konténer oldalán ugyanez a lista látható, ha egynél több program fut benne. Az irányítópultokhoz két kész metrika van: **Folyamatok CPU-ja** és **Folyamatok memóriája**. A Kazami AI-t is megkérdezheti: „mi terhelte a db-01-et hajnali háromkor?”.

Alapértelmezés szerint az ügynök csak a programok nevét küldi el, mert az argumentumokban jelszavak is lehetnek. Ha az argumentumokra is szüksége van, magán a szerveren állítsa be a `KAZAMI_PROCESSES=args` értéket. Az ügynök küldés előtt elrejti azt, ami jelszónak látszik, de minden titkot senki sem tud felismerni. A `KAZAMI_PROCESSES=off` kikapcsolja a folyamatok gyűjtését. A hubról egyik sem módosítható.

Azt, hogy a folyamatok mennyit olvasnak a lemezről és mennyit írnak rá, a kernel csak a `SYS_PTRACE` joggal árulja el: egészítse ki az ügynök parancsát a `--cap-add SYS_PTRACE` kapcsolóval. Ezzel a joggal a szerver bármelyik programjának memóriája olvasható, ezért szükség nélkül ne adja meg.

### Naplók fájlokból

Egy program fájlba naplóz, és nem a konténer stdoutjára? Az ügynök ezt is olvassa.

1. A gazdagép oldalán a **Naplók** kártyán kattintson a **Beállítás** gombra.
2. Válasszon az ügynök által talált fájlok közül, vagy kattintson a **Fájl hozzáadása** gombra, és írja be a teljes útvonalat. Lehet benne `*` és `?`: `/var/log/nginx/*.log`.
3. Ellenőrizze a nevet: a **Naplók** oldalon ezen a néven szerepelnek a sorok. Ha ez egy konténer nélküli szolgáltatás neve, a sorok a szolgáltatás oldalán is megjelennek.
4. Mentse el. Fél perc múlva a fájl mellett látható, hogy olvassa-e az ügynök, és ha nem, miért nem.

Az nginx, a Postgres és a MySQL fájljaiból a Kazami azonnal kiolvassa a mezőket: kereshet a `status:>=500` feltételre, vagy megszámolhatja a sorokat `path` szerint. Ezt a fájl alatti kapcsoló végzi, egyszer kell bekapcsolni.

- **A régi sorok** nem mennek el: csak az utolsó óra, utána minden új.
- **A rotáció** közben nem vész el sor. `copytruncate` esetén ne tömörítse azonnal a másolatot (`delaycompress`): az ügynök ebből olvassa ki az utolsó sorokat. Újraindítás után ugyanonnan folytatja.
- **A többsoros bejegyzések**, például egy hiba a stackjével, egyetlen sorként érkeznek.
- **A tömörített** (`.gz`) és a bináris fájlokat nem olvassa.
- Egy gazdagéphez legfeljebb 20 útvonal és 100 fájl tartozhat.

**Más mappák.** Az ügynök csak a `/var/log` mappát olvassa: különben az, aki bejut a hubba, a szerver bármelyik fájlját elolvashatná. A többi mappát a szerver tulajdonosa engedélyezi, magán a szerveren:

- **Új gazdagép** — sorolja fel őket a varázsló **Mappák naplókkal** mezőjében.
- **A hub szervere** — vegye fel a `KAZAMI_LOGS_ALLOW=/srv/shop/logs` sort az `/opt/kazami/.env` fájlba, és futtassa ott a `docker compose up -d` parancsot.
- **Már futó ügynök** — távolítsa el a konténerét, és futtassa ugyanazt a parancsot a `-e KAZAMI_LOGS_ALLOW=/srv/shop/logs` kapcsolóval kiegészítve. A kulcs és a kötet ugyanaz marad.

Az olyan linket, amely az engedélyezett mappából kifelé mutat, az ügynök nem nyitja meg.

### Lemezek és tömbök

Ez a szakasz akkor jelenik meg, ha az ügynök lemezekről, RAID-tömbökről vagy ZFS-poolokról tud. Elöl az áll, ami figyelmet igényel.

| Állapot | Mit jelent | Mi a teendő |
| --- | --- | --- |
| **rendben** | Minden jó | — |
| **nincs redundancia** | A tömb vagy a pool működik, de egy újabb hibát nem élne túl, vagy hibák vannak a poolban | Cserélje ki a kiesett lemezt |
| **meghibásodás előtt** | Maga a lemez jelzi, hogy ideje lecserélni | Ellenőrizze a mentést, és cserélje ki a lemezt |
| **meghibásodott** | A tömb vagy a pool leállt | Állítsa vissza az adatokat |
| **nem jelenti** | A lemez nem közli az állapotát | — |

A cserére váró és az olvashatatlan szektorok rossz jelek, akkor is, ha a lemez egészségesnek tartja magát.

### Gazdagép áthelyezése vagy eltávolítása

Az oldal tetején a **Kezelés** gombot azok látják, akik módosíthatják a gazdagépeket.

- **A gazdagép projektje.** Az új adatok a kiválasztott projektbe kerülnek, a régi grafikonok az előzőben maradnak. Az itteni választás erősebb az ügynök kulcsánál: a kulcs csak az első csatlakozáskor dönt.
- **Gazdagép eltávolítása.** A gazdagép lekerül a listákról, az ügynöke pedig nem küld több adatot. A már összegyűjtött metrikák a megőrzési idejük végéig megmaradnak.

Ha módosítja a `KAZAMI_HOSTNAME` értékét, az továbbra is ugyanaz a gazdagép, és a régi hivatkozások is működnek. A grafikonokon a régi név alatti adatok külön maradnak.

## Szolgáltatások

A **szolgáltatás** egy program, például egy API vagy egy adatbázis, akárhány konténere van. Semmit sem kell beállítani, a Kazami magától megtalálja a szolgáltatásokat:

- **Docker Compose és Podman** — a compose-fájl egy szolgáltatása. Ha egy szerveren több konténere van, az is egy szolgáltatás.
- **Docker Swarm** — egy stack szolgáltatása, az összes szerveren lévő konténereivel.
- **Konténer Compose nélkül** — a konténerről elnevezett szolgáltatás.
- **OTLP** — olyan program, amely maga küldi a metrikáit, a naplóit és a nyomkövetéseit; a `service.name` azonosítja.

A szolgáltatás oldalán a kérések, az összes konténer terhelése és a naplók egy időtengelyen láthatók. Kérések, hibák és válaszidő akkor vannak, ha a program OTLP-n nyomkövetéseket vagy HTTP-metrikákat küld. A grafikonok alatt a naplók gyakori hibái, jobbra az események, a gazdagépek, a konténerek és az adatok forrásai állnak. A **„2 / 3 konténer fut”** azokat a konténereket számolja, amelyeket a Kazami megtalált: az eltávolított konténer mindkét számból kiesik.

### Az adatbázisok és az nginx metrikái

A Kazami a konténer image-éről felismeri a **PostgreSQL**-t, a **MySQL**-t és a MariaDB-t, a **Redis**-t és a Valkeyt, valamint az **nginx**-et. Ezekhez kész grafikonok és szabályok tartoznak: kapcsolatok, lekérdezések, gyorsítótár-találatok, memória, az adatbázisok mérete.

1. Nyissa meg a szolgáltatást, és kattintson a **Metrikák csatlakoztatása** gombra.
2. Futtassa a megjelenő parancsot. Olyan felhasználót hoz létre, amely csak a statisztikákat olvashatja, kész jelszóval. Az nginxnél ez egy konfigurációs blokk.
3. Kattintson az **Ellenőrzés** gombra. Ha valami nem jó, a Kazami szavakkal is leírja: nincs kapcsolat, rossz a jelszó, hiányzik egy jog.
4. Kattintson a **Grafikonok mutatása** gombra. Ezzel a kész szabályok is bekapcsolódnak. Mindegyik a projekt összes ilyen típusú programjára érvényes.

Semmit sem kell telepíteni: az adatbázist az ugyanazon a gazdagépen futó ügynök olvassa. A portját sem kell közzétenni.

- **Konténer nélküli program.** A **Szolgáltatások** oldalon kattintson az **Új szolgáltatás** gombra, majd válassza ki a programot és a gazdagépet.
- **Saját image.** Ha a Kazami nem ismerte fel a programot, kattintson a szolgáltatás neve alatt a típusára, és válassza ki a megfelelőt. Ugyanezt teszi a konténer `kazami.type=postgres` címkéje (`mysql`, `redis`, `nginx`, `none`).
- **Már van exporter.** Az ablakban kattintson a **Már gyűjti a metrikákat egy exporter?** kérdésre, és válassza ki a forrását.
- **Saját grafikonok.** A **Másolás irányítópultra** olyan másolatot készít az oldalról, amelyet módosíthat. Maga az oldal a Kazamival együtt frissül.

#### Hol van a jelszó

Általában a hub őrzi a jelszót, titkosítva. Ha ez nem felel meg, válassza a **Fájlban a gazdagépen** lehetőséget: írja a jelszót egy fájlba az `/etc/kazami/secrets` mappában, és a Kazaminak csak a fájl nevét adja meg. Az ügynök beolvassa, de soha nem küldi el a hubnak. Ha a jelszó megváltozik, elég a fájlt javítani.

#### Mit tehet az ügynök

- A PostgreSQL-t, a MySQL-t és a Redist Prometheus-exporterek olvassák. Ezek már benne vannak az ügynök image-ében, és csak addig futnak, amíg ilyen adatbázis van csatlakoztatva. Ha az ügynök systemd-szolgáltatásként fut, csomagolja ki a kiadás `kazami-exporters` archívumát a `/usr/local/lib/kazami-agent` mappába.
- Az exporter nem kapja meg az ügynök jogait: a szerver fájljaihoz és a Dockerhez nem fér hozzá. Ehhez Linux 5.13 vagy újabb kell. A 6.7 előtti kerneleken a kimenő kapcsolatai nem korlátozódnak az adatbázis portjára.
- Egy-egy tábla statisztikái nincsenek meg: egy nagy adatbázisban ez több tízezer idősor. Ha szüksége van rájuk, futtasson saját postgres_exportert, és csatlakoztassa forrásként.
- Az exporter saját buildje a szerveren adható meg: `KAZAMI_EXPORTER_POSTGRES=/path/to/file`, ugyanígy `MYSQL` és `REDIS`. Statikus binárisnak kell lennie.

### Egy szolgáltatás több szerveren

Ha ugyanaz a compose-fájl két szerveren fut, a Kazami két szolgáltatást mutat: ezek legtöbbször különböző programok. Ha mégis egy programról van szó, kattintson a szolgáltatás oldalán az **Összevonás** gombra, és a terhelés meg a grafikonok közösek lesznek. A **Szétválasztás** ezt visszavonja. A régi hivatkozások mindkét esetben működnek. A Swarm szolgáltatásai maguktól össze vannak vonva.

### OTLP-adatok összekapcsolása a konténerekkel

Ha egy program elküldi a konténere azonosítóját (a `container.id` attribútumot sok SDK magától hozzáadja), a Kazami az adatait magától a szolgáltatás oldalán mutatja. Egyébként nyissa meg a program szolgáltatását, kattintson a **Konténerek kiválasztása** gombra, és válassza ki a megfelelőt. A forrás melletti ikon megszünteti a kapcsolatot. Az Ön választása erősebb az automatikusnál.

### Szolgáltatások vagy konténerek a menüben

A bal oldali menüben a két lista közül az egyik látható, a másik a szomszédos lapon van. A választás a teljes szervezetre érvényes, helye: **Beállítások → Általános → Szolgáltatások és konténerek**. Az új szervezetek a **Szolgáltatások** listával indulnak. Ha minden programnak egy konténere van, a **Konténerek** kényelmesebb.

## Konténerek

A gazdagép oldalának alján a konténerei láthatók a fő metrikáikkal. Az összes gazdagép közös listája a **Konténerek** oldalon van.

A konténerek állapotai:

| Állapot | Mit jelent |
| --- | --- |
| **Fut** | Minden rendben. |
| **Hibás állapotú** | A konténer fut, de az állapotellenőrzése sikertelen. |
| **Folyton újraindul** | A konténer újra és újra összeomlik, majd újraindul. |
| **Kilépett** | A konténer hibával állt le. |
| **Leállítva** | A konténer hiba nélkül befejeződött, vagy kézzel állították le. |
| **Offline** | A gazdagép ügynöke nem válaszol, ezért az állapot nem ismert. |

A folyton újrainduló konténer 10 percen belül legalább háromszor indult újra. Az **Újraindulás** oszlop az utolsó óra újraindulásait mutatja.

A hibás konténer azt is megmutatja, miért állt le: a kilépési kódot, a memóriahiányt és a kimenetének utolsó sorát. Ha ez a sor nem jelenhet meg, adja a konténernek a `kazami.logs=false` címkét.

Az eltávolított konténer azonnal lekerül a listákról. Az, amelyik hibázott, majd eltávolították, még egy napig látható, hogy ne kerülje el a figyelmét.

Kattintson egy konténerre, és megnyílnak a részletei, a grafikonjai, a naplói és az **Események**: az indulások, a hibák és az újraindulások az utolsó 30 napból. Ha egy konténer éppen hibás, a hiba kezdete óta eltelt idő minden grafikonon ki van emelve.

### Konténerek vezérlése

A konténer a saját oldalán **indítható**, **leállítható** és **újraindítható**. Ez alapértelmezés szerint ki van kapcsolva: az engedélyt magán a szerveren kell megadni, a Kazamiból senki sem tudja bekapcsolni, még a tulajdonos sem.

- **Új gazdagép**: kapcsolja be a varázslóban a **Vezérlés engedélyezése** beállítást.
- **A hub szervere**: futtassa újra a telepítőt az `--actions` kapcsolóval.
- **Az ügynök már fut**: távolítsa el az ügynök konténerét, és futtassa ugyanazt a parancsot a `-e KAZAMI_ACTIONS=true` kapcsolóval kiegészítve. A kulcs és a kötet ugyanaz marad.

A gombokat a tulajdonos, az adminisztrátorok és azok látják, akiknek a szerepkörében megvan a **Konténerek vezérlése** jog. A mérnöknek ez alapértelmezés szerint nincs meg. Az API-tokenek, a Kazami AI és az MCP-n csatlakozó asszisztensek nem vezérelhetnek konténereket.

A leállítás és az újraindítás második kattintást is kér. Minden művelet látható az **Auditnapló** oldalon: ki, mit és mikor csinált, és ha nem sikerült, miért nem. Ha az ügynök 10 másodpercen belül nem válaszol, az utasítás érvényét veszti, és később sem hajtódik végre.

Ha egy konténernél meg akarja tiltani a vezérlést, adja neki a `kazami.actions=false` címkét. A hubon és az ügynökön ez már rajta van. A Kazami nem tud konténert eltávolítani, a beállításait módosítani vagy terminált nyitni benne.

> **Fontos.** Ezzel az engedéllyel az, aki bejut a hubba, leállíthatja a szerver konténereit. Csak ott kapcsolja be, ahol valóban kell, és kérje meg az embereket, hogy kapcsolják be a kóddal történő bejelentkezést.

### Docker Swarm

Telepítsen ügynököt a klaszter minden szerverére: mindegyik csak a saját szerverének konténereit látja. Semmit sem kell beállítani.

- A konténer neve a szolgáltatásban elfoglalt helyét jelzi: a `shop_api.2` a `shop` stack `api` szolgáltatásának második konténere. Ha a Swarm egy konténert újra cserél, az előzményei és a grafikonjai ugyanezen a néven folytatódnak.
- A **Konténerek** oldalon a **Stack** csoportosítás a Swarm stackjeit és a Compose-projekteket, a **Szolgáltatás** pedig egy szolgáltatás összes konténerét gyűjti össze.
- A Swarm nem indítja újra a hibás konténert, hanem újat hoz létre. A Kazami ezt újraindulásnak számolja, így a folytonos újraindulás itt is látszik.
- Az ilyen konténereknek nincsenek vezérlőgombjaik: a leállított helyére a Swarm azonnal újat tenne. Magát a szolgáltatást módosítsa, például így: `docker service update --force shop_api`.
- Ha a klasztert egészében szeretné látni, a szervereivel, a szükséges konténerek számával és azzal, hogy mi nem indul el, kapcsolja be a [klasztereket](clusters). A cikkből az is kiderül, hogyan csatlakoztatható a Kubernetes.
