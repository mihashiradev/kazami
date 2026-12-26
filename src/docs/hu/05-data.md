---
title: Metrikák, naplók, nyomkövetések és irányítópultok
description: Hol találja az adatait, hogyan szűrje a naplókat, hogyan vizsgáljon meg egy lassú kérést, és hogyan állítson össze irányítópultot.
---

## Metrikák

Az **Irányítópultok** szakasz **Metrikák** lapján a hub által fogadott összes metrika lekérdezhető. A lekérdezések nyelve a PromQL, a Prometheus lekérdezőnyelve. A szerkesztő gépelés közben felajánlja a metrikák és a címkék nevét.

Nem ismeri a PromQL-t? Kezdje a bal oldali metrikakatalógussal: válasszon egy metrikát, és a Kazami összeállítja a lekérdezést. PromQL nélkül is módosíthatja: a lekérdezés sorában az **Összeállító** gomb megnyitja a Metrika, a Feltételek, a Függvény és az Összevonás mezőt. A mezők és a szöveg össze vannak kapcsolva: ha az egyiket módosítja, a másik is változik. Ha egy lekérdezés túl összetett az összeállítónak, szöveg marad.

## Naplók

A **Naplók** oldal a gazdagépek, a konténerek és az OTLP-források naplósorait gyűjti össze.

![Keresés a naplókban](logs.jpg)

- **Szintek** — Hibák, Figyelmeztetések, Infó, Debug. Általában a hibákkal érdemes kezdeni.
- **Szűrők** a bal oldalon — gazdagépek, konténerek és források. A mellettük álló szám azt mutatja, hány sor felel meg.
- Felül a **hisztogram** megmutatja, mikor volt a legtöbb naplósor. Jelöljön ki rajta egy szakaszt, és a keresés erre az időre szűkül.
- Kattintson egy sorra, és jobb oldalt megnyílnak a mezői és a környező sorok.

### Hogyan keressen

A keresés egész szavakat keres. A sorban a lekérdezés minden szavának szerepelnie kell.

| Lekérdezés | Mit talál meg |
| --- | --- |
| `timeout db` | Azokat a sorokat, amelyekben mindkét szó szerepel |
| `"connection reset"` | A pontos kifejezést |
| `time*` | A time kezdetű szavakat |
| `*eout` | Egy szó bármely részét. Lassabb, ezért válasszon rövidebb időszakot |
| `-healthcheck` | Azokat a sorokat, amelyekben ez a szó nincs benne |
| `host:db-01,db-02 level:error` | Szűrők: `host`, `level`, `project`, `type`, `name`. Az elöl álló mínuszjel kizár |
| `trace_id:4bf92f…` | Egy kérés összes sorát |
| `status:>=500 took:>1.5s` | Azokat a sorokat, amelyekben a mező nagyobb vagy kisebb: `>`, `>=`, `<`, `<=`. Ismeri ezeket: `ms`, `s`, `KB`, `MB` |
| `path:=/cart` | A mező pontosan ez az érték. A `path:*` azt jelenti, hogy a mező létezik |
| `/time.?out/` | Reguláris kifejezés, ez is lassú |

A szokásos írásmódú szavaknál a kis- és nagybetű nem számít: a `timeout`, a `Timeout` és a `TIMEOUT` ugyanaz. Az olyan szavakat, mint a `PaymentError`, pontosan úgy írja be, ahogyan a naplóban állnak.

### Hogyan számoljon sorokat

A kereső melletti **Számlálás** kapcsoló sorok helyett számokat mutat: hány sor van, hol a legtöbb, és hogyan változott. Válassza ki, mit számoljon (**Mutatás**), melyik mező szerint bontsa fel (**Bontás**), és mekkora legyen a **Lépésköz**. A keresőmezőbe is beírhatja egy `|` után, majd nyomjon Entert:

```text
level:error | count by name
status:>=500 | top 10 path
name:api | p95(duration_ms) by path every 5m
```

| Lépés | Mit csinál |
| --- | --- |
| `count` | A sorok száma. A `count(field)` csak azokat a sorokat számolja, amelyekben megvan a mező |
| `uniq(field)` | A különböző értékek száma |
| `sum`, `avg`, `min`, `max` | Egy mező számainak összege, átlaga, minimuma és maximuma |
| `p50` … `p99` | Percentilisek: a `p95(duration)` az az érték, amelyet a sorok 95%-a nem halad meg |
| `by field, field` | Bontás mezők szerint, egyszerre legfeljebb négy |
| `every 5m` | Megmutatja a változást: `30s`, `5m`, `1h`, `1d` vagy `auto` |
| `top 10 field` | A tíz leggyakoribb érték |
| `sort by count asc`, `limit 20` | Az eredmény sorrendje és sorainak száma |

Az eredmény egy szám, oszlopok, táblázat vagy időbeli vonalak. Kattintson egy sorra vagy oszlopra, és megnyílnak maguk a naplók ezzel a feltétellel.

Ha hosszú időszak összes naplóját számolja, az akár fél percig is tarthat. Konténer, gazdagép vagy szint szerint szűrve sokszorosan gyorsabb.

### Mit kezdhet egy számlálással

A kereső melletti **Mentés** gombbal a lekérdezésből olyasmi lesz, ami Ön nélkül is dolgozik:

- **Lekérdezés** — a **Mentett** listából nyitható meg, a szűrőivel együtt. Láthatja csak Ön, egy projekt tagjai vagy a teljes szervezet.
- **Widget** — ugyanez a számlálás a grafikonjai mellett. Az irányítópult időszakára számol.
- **Riasztás** — szól, ha a szám átlép egy küszöböt: „a p95 több mint 2 másodperc”, „több mint 100 hiba 5 perc alatt”.
- **Metrika** — a hub érkezéskor számolja az új sorokat, és a számokat a projekt szokásos metrikájaként őrzi meg.

A metrika tovább él, mint maguk a naplók, és a grafikonja egy hónapra is azonnal megnyílik. A sorok számából és az összegből számláló lesz: a növekedését az `increase(log_errors_total[5m])` mutatja. A többi függvény percenként egy értéket ad. A metrika a létrehozásakor indul, a régi sorok nem kerülnek bele. Egy projektnek legfeljebb 20 ilyen metrikája lehet, egyenként legfeljebb 1000 idősorral: ne bontsa olyan mezők szerint, mint a `request_id`. Metrika létrehozásához szerkesztési jog kell a metrikákhoz és a naplókhoz.

Az eredmény feletti letöltés ikon CSV- vagy JSON-fájlba menti az eredményt.

### Mezők a sorokban

A JSON és a `key=value` párok mezőit a Kazami magától kiolvassa. Azonnal kereshet és számolhat velük, a régi sorokban is. A sor részletei között minden mező szerepel: a tölcsér csak az azonos értékű sorokat hagyja meg, az összegjel e mező szerint számolja a sorokat.

Ha a sor sima szöveg, egyszer kell megmutatni, mi hol van benne:

1. Nyissa meg a sort, és kattintson a **Mezők a sorból** gombra.
2. Kattintson egy szóra, vagy jelölje ki az egérrel a sor egy részét, és nevezze el: `ip`, `path`, `status`.
3. Nézze meg az alsó táblázatot: ez mutatja, mit talál meg a közeli sorokban. Mentse el.

Ilyen mintát kap: `<ip> - "<method> <path>" <status>`. A projektben e konténer, fájl vagy szolgáltatás minden sorára érvényes. Az nginx, a Postgres és a MySQL szokásos soraihoz van kész minta: a Kazami ugyanebben az ablakban ajánlja fel. Minta létrehozásához szerkesztési jog kell a metrikákhoz és a naplókhoz.

### Mely naplók gyűlnek

Az ügynök a csatlakozásától kezdve küldi a konténerek naplóit és a szerver rendszernaplóját. Bármelyik kikapcsolható a gazdagép oldalán: **Naplók → Beállítás**. Ugyanitt választhatók ki a [naplófájlok](hosts#naplók-fájlokból) is. A `kazami.logs=false` címke egy-egy konténert hagy ki.

Az ügynök nélküli programok OTLP-n küldik a naplókat, a **Források** oldalon létrehozott kulccsal.

Ha a hubon 1 GB-nál kevesebb a szabad lemezterület, nem fogad több naplót és nyomkövetést, a metrikákat viszont tovább írja. Az ügynökök megőrzik a soraikat, és elküldik, amint van hely.

> **Tipp.** Az utolsó óra naplóhibái már az áttekintésen láthatók. Kattintson a számlálóra, és ez az oldal a megfelelő szűrővel nyílik meg.

## Nyomkövetések

A **nyomkövetés** egy kérés útja a programokon át. Lépésekből, úgynevezett **spanekből** áll: a kérés fogadása, az adatbázis lekérdezése, egy másik szolgáltatás hívása. A nyomkövetésen látszik, melyik lépés volt lassú vagy hibás.

A nyomkövetések OpenTelemetryt használó programoktól jönnek, a csatlakoztatásukról az [Adatforrások](sources#nyomkövetések) cikk szól. Ha a nyomkövetések a hubon ki vannak kapcsolva, a menüben sem szerepelnek.

### Kérés keresése

A felső térkép időben mutatja a kéréseket: minél magasabban van egy cella, annál tovább tartottak, minél sötétebb, annál több van belőlük, a pirosakban hiba is volt. Jelöljön ki egy területet a térképen, és a lista erre az időre és időtartamra szűkül.

- **Kérések** — minden programban csak a munka kezdete. A **Minden span** hozzáteszi a belső lépéseket: az adatbázis-lekérdezéseket, más szolgáltatások hívásait.
- **Leglassabbak** — elöl a leghosszabbak állnak.
- **Műveletek** — összesítés: melyik hányszor futott le, mekkora a hibák aránya és a válaszidő.

| Keresés | Mit talál meg |
| --- | --- |
| `orders` | Azokat a műveleteket, amelyek nevében szerepel ez a szó |
| `http.route:/cart` | Egy attribútum értékét. A végén álló `*` bármilyen folytatást jelent, a `db.query.text:*` pedig azt, hogy az attribútum létezik |
| `duration:>500ms` | A fél másodpercnél hosszabb spaneket |
| `http.response.status_code:>=500` | Az 500-as és annál nagyobb kódú válaszokat |
| `status:error -service:auth` | A hibásakat, kivéve az auth szolgáltatásban |

### Hogyan olvassa a nyomkövetést

Minden sor egy lépés, a sávja azt mutatja, mikor kezdődött és meddig tartott. A lépésen belüli lépések jobbra tolva állnak, a szín a szolgáltatást jelöli. A **Saját munka** sáv megmutatja, mire ment el az idő: a más szolgáltatásokra való várakozás nincs benne.

Kattintson egy lépésre, és látja a hibáját, az adatbázis-lekérdezés szövegét és az összes attribútumot. Az **Ugrás a hibára** gomb az első hibás lépéshez visz. A felső skálán húzással nagyíthatja a kérés egy részét.

Ha a kérés olyan projekten is áthaladt, amelyhez nincs hozzáférése, annak a lépései nem láthatók, a helyüket jelölés mutatja.

### Nyomkövetésből a naplókba és vissza

A lépések alatt a kérés naplósorai láthatók, ha a program beleírja a `trace_id` értéket. Az OpenTelemetry ezt magától megteszi, ha a naplók is rajta keresztül mennek. A **Naplók** oldalon az ilyen sornál ott van a **Nyomkövetés** gomb.

A szolgáltatás oldalán jelölje ki egy grafikon szakaszát, és kattintson a **Nyomkövetések** gombra: megnyílnak az akkori kérések.

## Irányítópultok

Az irányítópult egy saját oldal grafikonokkal egy adott feladathoz: „Postgres a db-01-en”, „Eladások a prodban”.

1. **Irányítópultok → Új irányítópult**, majd adjon meg nevet és címkéket.
2. **Widget hozzáadása**: grafikon, szám, mérőóra, táblázat, toplista, naplók vagy szöveg.
3. Válasszon a widgethez kész metrikát, írjon PromQL-t, vagy számoljon naplósorokat. A feliratok és a mértékegységek maguktól beállnak.

A csillag az irányítópultot a **Kedvencek** közé teszi, és ekkor a bal oldali menüben is megjelenik.

### Kész irányítópultok

Minden szervezetben eleve van három, az ügynökök adataira épülő irányítópult: **Összes gazdagép**, **Gazdagép** és **Konténerek**. Módosíthatók és törölhetők, a törölt nem jön vissza. A kezdeti beállítás varázslójában és az új szervezet űrlapján kihagyhatók.

### Szakaszok

A **Címsor** widget egy szakasz neve teljes szélességben, alatta a többi widgettel. Akkor hasznos, ha sok a widget.

### Gazdagép kiválasztása az irányítópult felett

A **Tulajdonságok és változók** ablakban vegyen fel egy változót, például ezt: **Gazdagép**. Az irányítópult felett megjelenik egy lista, amelyet a widgetek lekérdezései így használnak: `host=~"$host"`, a naplók számlálásai pedig így: `host:$host`. A kiválasztott érték bekerül az oldal címébe, ezért a hivatkozást elküldheti egy kollégának.

Bármely más címke szerint is választhat. Válassza az **Egy címke értékei** lehetőséget, adja meg a címkét, például `instance`, és a metrikát, amelyben keresni kell: `node_uname_info`. A metrika feltételeiben a feljebb álló változók is használhatók: a `node_uname_info{job="$job"}` csak a kiválasztott `job` gépeit kínálja fel.

Két további változó mindig elérhető: a `$window` a `rate` függvényhez megfelelő ablak, a `$range` a képernyőn látható teljes időszak.

### Ki látja az irányítópultot

A projekt nélküli irányítópultot mindenki látja, aki a szervezetben irányítópultokat láthat. Ha van megadva **Projekt**, csak azok látják, akik hozzáférnek ehhez a projekthez. A widgetekben mindig csak annyi adat látszik, amennyihez az adott embernek joga van, ezért ugyanazon az irányítópulton két ember különböző gazdagépeket láthat.

### Irányítópult átvitele másik hubra

Az irányítópult menüjében a **Fájl letöltése** JSON-ként menti az irányítópultot, a listában az **Összes letöltése** pedig mindet, amelyet láthat. A fájlban nincsenek szerzők és adatok, csak az, hogyan épül fel az irányítópult.

Az ilyen fájlt az irányítópultok listájában az **Importálás** fogadja. Az oldalra is ráhúzhatja, vagy beillesztheti a szövegét. Mentés előtt látja, hogyan fest az irányítópult a saját adataival, és mi nem található meg itt:

- **Projekt, gazdagép, konténer, szolgáltatás vagy naplóforrás.** Válassza ki a sajátját, mutassa az összeset, vagy hagyja meg a fájlban szereplő nevet: a widget akkor kezd működni, amikor megjelenik egy ilyen gazdagép.
- **Metrika adat nélkül.** A widget megmarad, és amint megérkeznek az adatok, megmutatja őket.
- **Olyan widgettípus vagy mező, amelyet ez a verzió nem ismer.** A Kazami elutasítja a fájlt, és megírja, miért. Általában a hub frissítése segít.

Ha már van ilyen nevű irányítópult, lecserélheti. A projektje és a kedvencek közötti helye megmarad, az auditnaplóban pedig látszik, mi változott.

### Irányítópult átvitele a Grafanából

Az **Importálás** magától felismeri a Grafana fájljait, a régi és az új formátumot is. Exportálja az irányítópultot a Grafanából JSON-ként, vagy töltsön le egy fájlt a grafana.com oldalról. Maga a hub soha nem csatlakozik a grafana.com oldalhoz.

Mentés előtt látja, mi lett az egyes panelekkel: teljesen vagy részben importálhatók, vagy kimaradnak, és miért.

| A Grafanában | A Kazamiban |
| --- | --- |
| Time series, Graph | Grafikon |
| Stat, Gauge, Bar gauge, Pie chart, Table | Szám, mérőóra, sávok, gyűrűdiagram, táblázat |
| State timeline, Status history | Állapotrács |
| Text | Szöveg HTML nélkül |
| Sorok és lapok | Címsorok |
| `label_values` és `query_result` változók | **Egy címke értékei** típusú változók |
| `$__rate_interval`, `$__interval`, `$__range` | `$window` és `$range` |

- **Nem importálható:** a Loki, az SQL és más források paneljei, a hőtérképek, a bővítmények, a transzformációk, az ismétlődő panelek, a megjegyzések és a riasztások.
- **Az irányítópult feletti listában** egy érték vagy az összes választható, több nem.
- **60-nál több widget** nem fér el egy irányítópulton, ezért a nagyokat a Kazami a saját szakaszaik szerint több részre osztja.
- **Metrikák.** Az irányítópult azt mutatja, ami a Kazamiban megvan. Egy `node_exporter`-irányítópulthoz például a `node_*` metrikák kellenek, a Kazami-ügynök viszont `host_*` metrikákat ír. Mentés előtt látja, mely metrikák hiányoznak, és mi írja őket. Csatlakoztatásuk helye: **Beállítások → Adatforrások**.

### Irányítópultok a Gitben

Ugyanez az API-val is megoldható. Hozzon létre egy tokent a **Beállítások → API-tokenek** oldalon, az irányítópultok módosításának jogával.

```bash
API=https://kazami.example.com/api/v1/orgs/acme/dashboards
AUTH='Authorization: Bearer kz_api_…'

# Letöltés
curl -s -H "$AUTH" $API/export > dashboards.json

# Mi történne: semmi sem mentődik
jq '{file: ., dryRun: true}' dashboards.json |
  curl -s -H "$AUTH" -H 'Content-Type: application/json' -d @- $API/import > plan.json

# A meglévők cseréje és a többi hozzáadása
jq --slurpfile plan plan.json '{file: ., to: [$plan[0].dashboards[].same | if . then {replace: .id, version} else {} end]}' dashboards.json |
  curl -s -H "$AUTH" -H 'Content-Type: application/json' -d @- $API/import
```

A próbafutás válaszában a `missing` azt sorolja fel, ami itt nem található, a `known` pedig azt, amiből választhat. A cseréket a `names` mezőbe írja: `{"host": {"db-01": "pg-1"}}`, vagy `"all"`, ha mindent mutatni szeretne.

### Ha ketten szerkesztenek egy irányítópultot

A módosítások azonnal mentődnek. Ha egy kolléga Ön előtt módosította az irányítópultot, az Ön utolsó módosítása nem mentődik: a Kazami a friss változatot mutatja, és szól erről. Végezze el rajta újra a módosítást.

## Keresés a teljes Kazamiban

A <kbd>Ctrl</kbd> <kbd>K</kbd> (Macen <kbd>⌘</kbd> <kbd>K</kbd>) gazdagépeket, szolgáltatásokat, konténereket, riasztásokat, irányítópultokat, forrásokat, projekteket, embereket, beállításokat és súgócikkeket keres. Kereshet a név egy részére, IP-címre, a konténer image-ére vagy címkére. A találatok között csak az szerepel, amihez hozzáférése van.
