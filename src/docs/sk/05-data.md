---
title: Metriky, logy, trasovanie a dashboardy
description: Kde nájdete svoje dáta, ako filtrovať logy, rozobrať pomalú požiadavku a zostaviť dashboard.
---

## Metriky

Karta **Metriky** v sekcii **Dashboardy** je prieskumník všetkých metrík, ktoré hub prijíma. Dopyty sa píšu v PromQL, dopytovacom jazyku systému Prometheus. Editor pri písaní navrhuje názvy metrík a štítkov.

Nepoznáte PromQL? Začnite katalógom metrík vľavo: vyberte metriku a Kazami zostaví dopyt za vás. Upraviť ho môžete aj bez PromQL: tlačidlo **Vizuálny editor** v riadku dopytu otvorí polia Metrika, Podmienky, Funkcia a Zlúčiť. Polia a text sú prepojené: keď zmeníte jedno, zmení sa aj druhé. Dopyt, ktorý je na vizuálnu úpravu príliš zložitý, zostane textom.

## Logy

Sekcia **Logy** zhromažďuje riadky z hostov, kontajnerov a zdrojov OTLP.

![Hľadanie v logoch](logs.jpg)

- **Úrovne** – Chyby, Varovania, Info, Debug. Zvyčajne sa oplatí začať chybami.
- **Filtre** vľavo – hosty, kontajnery a zdroje. Číslo pri každom ukazuje, koľko riadkov vyhovuje.
- **Histogram** hore ukazuje, kedy bolo logov najviac. Vyberte v ňom úsek a hľadanie sa zúži na tento čas.
- Kliknite na riadok a vpravo sa otvoria jeho polia a okolité riadky.

### Ako hľadať

Hľadajú sa celé slová. Riadok musí obsahovať všetky slová z dopytu.

| Dopyt | Čo nájde |
| --- | --- |
| `timeout db` | Riadky s oboma slovami |
| `"connection reset"` | Presnú frázu |
| `time*` | Slová, ktoré sa začínajú na time |
| `*eout` | Časť slova na ľubovoľnom mieste. Je to pomalšie, preto zvoľte kratšie obdobie |
| `-healthcheck` | Riadky bez tohto slova |
| `host:db-01,db-02 level:error` | Filtre: `host`, `level`, `project`, `type`, `name`. Mínus na začiatku vylučuje |
| `trace_id:4bf92f…` | Všetky riadky jednej požiadavky |
| `status:>=500 took:>1.5s` | Riadky, kde je pole väčšie alebo menšie: `>`, `>=`, `<`, `<=`. Pozná `ms`, `s`, `KB`, `MB` |
| `path:=/cart` | Pole má presne túto hodnotu. `path:*` znamená, že pole v riadku je |
| `/time.?out/` | Regulárny výraz, tiež pomalý |

Pri slovách v bežnom tvare na veľkosti písmen nezáleží: `timeout`, `Timeout` a `TIMEOUT` je to isté. Slovo ako `PaymentError` napíšte presne tak, ako je v logu.

### Ako počítať riadky

Prepínač **Výpočet** vedľa hľadania zobrazí namiesto riadkov čísla: koľko ich je, kto ich má najviac a ako sa ich počet menil. Vyberte, čo **zobraziť**, podľa ktorého poľa **rozdeliť** a aký má byť **krok**. Výpočet môžete napísať aj do poľa hľadania za znak `|` a stlačiť Enter:

```text
level:error | count by name
status:>=500 | top 10 path
name:api | p95(duration_ms) by path every 5m
```

| Krok | Čo robí |
| --- | --- |
| `count` | Počet riadkov. `count(pole)` berie iba riadky, ktoré toto pole majú |
| `uniq(pole)` | Počet rôznych hodnôt |
| `sum`, `avg`, `min`, `max` | Súčet, priemer, minimum a maximum čísel v poli |
| `p50` … `p99` | Percentily: `p95(duration)` je hodnota, ktorú 95 % riadkov neprekročí |
| `by pole, pole` | Rozdelí podľa polí, najviac štyroch naraz |
| `every 5m` | Ukáže, ako sa číslo menilo: `30s`, `5m`, `1h`, `1d` alebo `auto` |
| `top 10 pole` | Desať najčastejších hodnôt |
| `sort by count asc`, `limit 20` | Poradie a počet riadkov vo výsledku |

Výsledkom je číslo, stĺpce, tabuľka alebo krivky v čase. Kliknutím na riadok alebo stĺpec otvoríte samotné logy s touto podmienkou.

Výpočet zo všetkých logov za dlhé obdobie trvá najviac pol minúty. S filtrom podľa kontajnera, hosta alebo úrovne je mnohonásobne rýchlejší.

### Čo robiť s výpočtom

Tlačidlo **Uložiť** vedľa hľadania zmení dopyt na niečo, čo funguje aj bez vás:

- **Dopyt** sa otvára zo zoznamu **Uložené** aj so svojimi filtrami. Vidíte ho iba vy, ľudia z projektu alebo celá organizácia.
- **Widget na dashboard** je rovnaký výpočet vedľa vašich grafov. Počíta za obdobie dashboardu.
- **Alert** upozorní, keď číslo prekročí prah: „p95 je nad 2 sekundy“, „viac ako 100 chýb za 5 minút“.
- **Metrika** znamená, že hub počíta nové riadky priebežne a čísla ukladá ako bežnú metriku projektu.

Metrika vydrží dlhšie než samotné logy a jej graf sa otvorí hneď, aj za celý mesiac. Z počtu riadkov a zo súčtu vznikne počítadlo: jeho prírastok ukáže `increase(log_errors_total[5m])`. Ostatné funkcie dávajú jednu hodnotu za minútu. Metrika sa začína vo chvíli, keď ju vytvoríte, staré riadky sa do nej nedostanú. Projekt môže mať najviac 20 takých metrík a každá najviac 1 000 sérií: nerozdeľujte podľa polí ako `request_id`. Na vytváranie metrík treba právo meniť metriky a logy.

Ikona sťahovania nad výsledkom ho uloží ako CSV alebo JSON.

### Polia v riadkoch

Polia z JSON a z dvojíc `key=value` číta Kazami samo. Hľadať a počítať podľa nich môžete hneď, aj v starých riadkoch. V podrobnostiach riadka sú všetky polia: lievik ponechá riadky s rovnakou hodnotou, znak súčtu spočíta riadky podľa tohto poľa.

Ak je riadok obyčajný text, vysvetlite raz, čo kde je:

1. Otvorte riadok a stlačte **Polia z riadka**.
2. Kliknite na slovo alebo označte časť riadka myšou a pomenujte ju: `ip`, `path`, `status`.
3. Skontrolujte tabuľku nižšie: ukazuje, čo sa nájde v okolitých riadkoch. Uložte.

Vznikne vzor ako `<ip> - "<method> <path>" <status>`. Platí pre všetky riadky tohto kontajnera, súboru alebo služby v projekte. Pre bežné riadky nginx, Postgres a MySQL existuje hotový vzor: Kazami ho ponúkne v tom istom okne. Na vytváranie vzorov treba právo meniť metriky a logy.

### Ktoré logy sa zbierajú

Agent posiela logy kontajnerov a systémový denník servera od chvíle, keď sa pripojil. Jedno aj druhé môžete vypnúť na stránke hosta: **Logy → Nastaviť**. Vyberajú sa tam aj [súbory s logmi](hosts#logy-zo-súborov). Jednotlivý kontajner vynecháte štítkom `kazami.logs=false`.

Programy bez agenta posielajú logy cez OTLP s kľúčom zo sekcie **Zdroje**.

Keď má hub na disku menej ako 1 GB voľného miesta, prestane prijímať logy a trasy a metriky zapisuje ďalej. Agenty si riadky nechajú a pošlú ich, keď sa miesto uvoľní.

> **Tip.** Chyby v logoch za poslednú hodinu vidíte priamo v prehľade. Kliknite na ich počet a táto sekcia sa otvorí so správnym filtrom.

## Trasovanie

**Trasa** je cesta jednej požiadavky cez vaše programy. Skladá sa z krokov, ktoré sa volajú **spany**: prijať požiadavku, opýtať sa databázy, zavolať inú službu. Na trase vidno, ktorý krok bol pomalý alebo skončil chybou.

Trasy posielajú programy s OpenTelemetry. Ako ich pripojiť, nájdete v článku [Zdroje dát](sources#trasovanie). Ak je trasovanie na hube vypnuté, sekcia v menu nie je.

### Ako nájsť požiadavku

Mapa hore ukazuje požiadavky v čase: čím vyššie je políčko, tým dlhšie trvali, čím je tmavšie, tým ich je viac, v červených sú chyby. Potiahnite po mape a zoznam sa zúži na tento čas a trvanie.

- **Požiadavky** sú iba začiatky práce v každom programe. **Všetky spany** pridajú aj vnútorné kroky: dopyty do databázy, volania iných služieb.
- **Najpomalšie** zoradí najdlhšie na začiatok.
- **Operácie** sú súhrn: koľkokrát sa ktorá spustila, podiel chýb a čas odozvy.

| Hľadanie | Čo nájde |
| --- | --- |
| `orders` | Operácie s týmto slovom v názve |
| `http.route:/cart` | Hodnotu atribútu. `*` na konci je ľubovoľné pokračovanie, `db.query.text:*` znamená, že atribút existuje |
| `duration:>500ms` | Spany dlhšie ako pol sekundy |
| `http.response.status_code:>=500` | Odpovede s kódom 500 a vyšším |
| `status:error -service:auth` | S chybou, ale nie v službe auth |

### Ako čítať trasu

Každý riadok je krok, jeho pruh ukazuje, kedy sa začal a ako dlho trval. Vnorené kroky sú posunuté doprava, farba označuje službu. Pruh **Vlastná práca** ukazuje, kde sa čas naozaj minul: čakanie na iné služby sa doň neráta.

Kliknite na krok a uvidíte jeho chybu, text dopytu do databázy a všetky atribúty. Tlačidlo **Prejsť na chybu** vedie k prvému kroku, ktorý zlyhal. Potiahnutím po mierke hore priblížite časť požiadavky.

Ak požiadavka prešla projektom, ku ktorému nemáte prístup, jeho kroky sa nezobrazia a na tom mieste bude značka.

### Od trasy k logom a späť

Pod krokmi sú riadky logov tejto požiadavky, ak do nich program zapisuje `trace_id`. OpenTelemetry to robí samo, keď cezeň idú aj logy. V sekcii **Logy** má taký riadok tlačidlo **Trasa**.

Na stránke služby potiahnite po časti grafu a kliknite na **Trasy**: otvoria sa požiadavky z tohto času.

## Dashboardy

Dashboard je vaša vlastná stránka s grafmi na konkrétnu úlohu: „Postgres na db-01“, „Predaj v produkcii“.

1. **Dashboardy → Nový dashboard**, zadajte názov a tagy.
2. **Pridať widget**: graf, číslo, ukazovateľ, tabuľka, rebríček, logy alebo text.
3. Vyberte pre widget hotovú metriku, napíšte PromQL alebo spočítajte riadky logov. Popisy a jednotky sa nastavia samy.

Hviezdička pridá dashboard medzi **Obľúbené** a zobrazí sa v ľavom menu.

### Hotové dashboardy

Každá organizácia má od začiatku tri dashboardy z dát agenta: **Všetky hosty**, **Host** a **Kontajnery**. Môžete ich meniť aj vymazať, vymazané sa samy nevrátia. V sprievodcovi prvotným nastavením a pri vytváraní novej organizácie sa ich môžete vzdať.

### Sekcie

Widget **Nadpis** je názov sekcie na celú šírku, pod ním sú ostatné widgety. Hodí sa, keď je widgetov veľa.

### Výber hosta nad dashboardom

V časti **Vlastnosti a premenné** pridajte premennú, napríklad **Host**. Nad dashboardom sa zobrazí zoznam a widgety ju použijú v dopytoch ako `host=~"$host"`, vo výpočtoch z logov ako `host:$host`. Vybraná hodnota je aj v adrese stránky, takže môžete kolegovi poslať odkaz.

Vyberať sa dá podľa ktoréhokoľvek štítka. Zvoľte **Hodnoty štítka**, zadajte štítok, napríklad `instance`, a metriku, z ktorej sa majú vziať: `node_uname_info`. V podmienkach metriky môžete použiť premenné uvedené vyššie: `node_uname_info{job="$job"}` ponúkne iba stroje vybraného `job`.

Dve premenné sú k dispozícii vždy: `$window` je vhodné okno pre `rate` a `$range` je celé obdobie na obrazovke.

### Kto dashboard vidí

Dashboard bez projektu vidí každý, kto má v organizácii prístup k dashboardom. Ak má nastavený **Projekt**, vidia ho len ľudia s prístupom k tomuto projektu. Dáta vo widgetoch vždy obmedzujú práva toho, kto sa pozerá, preto môžu dvaja ľudia na tom istom dashboarde vidieť rôzne hosty.

### Prenos dashboardu na iný hub

**Stiahnuť súbor** v menu dashboardu ho uloží ako JSON a **Stiahnuť všetky** v zozname uloží každý dashboard, ktorý vidíte. V súbore nie sú autori ani dáta, iba to, ako je dashboard zostavený.

Taký súbor prijme tlačidlo **Importovať** v zozname dashboardov. Súbor môžete aj presunúť na stránku alebo vložiť jeho text. Skôr než sa čokoľvek uloží, vidíte, ako dashboard vyzerá na vašich dátach a čo sa tu nenašlo:

- **Projekt, host, kontajner, služba alebo zdroj logov.** Vyberte vlastný, zobrazte všetky alebo nechajte názov zo súboru: widget začne fungovať, keď sa taký host objaví.
- **Metrika bez dát.** Widget zostane a zobrazí ju, len čo dáta prídu.
- **Typ widgetu alebo pole, ktoré táto verzia nepozná.** Súbor sa odmietne a uvidíte prečo. Zvyčajne pomôže aktualizácia hubu.

Ak už dashboard s týmto názvom existuje, môžete ho nahradiť. Projekt aj miesto medzi obľúbenými mu zostanú a auditný log ukáže, čo sa zmenilo.

### Prenos dashboardu z Grafany

**Importovať** rozpozná súbor z Grafany samo, starší aj nový formát. Exportujte dashboard z Grafany ako JSON alebo si vezmite súbor z grafana.com. Samotný hub sa ku grafana.com nikdy nepripája.

Skôr než sa čokoľvek uloží, vidíte, čo sa stalo s každým panelom: či sa importoval celý, čiastočne alebo vôbec, a prečo.

| V Grafane | V Kazami |
| --- | --- |
| Time series, Graph | Graf |
| Stat, Gauge, Bar gauge, Pie chart, Table | Číslo, ukazovateľ, pruhy, prstenec, tabuľka |
| State timeline, Status history | Mriežka stavov |
| Text | Text bez HTML |
| Riadky a karty | Nadpisy |
| Premenné z `label_values` a `query_result` | Premenné **Hodnoty štítka** |
| `$__rate_interval`, `$__interval`, `$__range` | `$window` a `$range` |

- **Neimportujú sa:** panely nad Loki, SQL a inými zdrojmi, heatmapy, pluginy, transformácie, opakované panely, anotácie a alerty.
- **V zozname nad dashboardom** sa vyberá jedna hodnota alebo všetky, nie niekoľko.
- **Viac ako 60 widgetov** sa na dashboard nezmestí, preto sa veľký rozdelí na niekoľko podľa vlastných sekcií.
- **Metriky.** Dashboard ukazuje to, čo v Kazami je. Napríklad dashboard pre `node_exporter` potrebuje metriky `node_*`, no agent Kazami zapisuje `host_*`. Ktoré metriky chýbajú a čo ich zapisuje, vidíte ešte pred uložením. Pripojte ich v časti **Nastavenia → Zdroje dát**.

### Dashboardy v Gite

To isté sa dá aj cez API. Vytvorte token v časti **Nastavenia → API tokeny** s právom meniť dashboardy.

```bash
API=https://kazami.example.com/api/v1/orgs/acme/dashboards
AUTH='Authorization: Bearer kz_api_…'

# Stiahnuť
curl -s -H "$AUTH" $API/export > dashboards.json

# Pozrieť, čo by sa stalo: nič sa neuloží
jq '{file: ., dryRun: true}' dashboards.json |
  curl -s -H "$AUTH" -H 'Content-Type: application/json' -d @- $API/import > plan.json

# Nahradiť existujúce a pridať ostatné
jq --slurpfile plan plan.json '{file: ., to: [$plan[0].dashboards[].same | if . then {replace: .id, version} else {} end]}' dashboards.json |
  curl -s -H "$AUTH" -H 'Content-Type: application/json' -d @- $API/import
```

V odpovedi na skúšobný import je `missing` to, čo sa tu nenašlo, a `known` to, z čoho sa dá vybrať. Náhrady zapíšte do `names`: `{"host": {"db-01": "pg-1"}}`, alebo `"all"`, ak chcete zobraziť všetko.

### Keď dashboard upravujú dvaja

Zmeny sa ukladajú hneď. Ak kolega zmenil dashboard skôr než vy, vaša posledná zmena sa nezapíše: Kazami zobrazí aktuálnu verziu a upozorní vás na to. Urobte zmenu znova už na nej.

## Hľadanie v celom Kazami

<kbd>Ctrl</kbd> <kbd>K</kbd> (na Macu <kbd>⌘</kbd> <kbd>K</kbd>) nájde hosty, služby, kontajnery, alerty, dashboardy, zdroje, projekty, ľudí, sekcie nastavení aj články dokumentácie. Hľadajte podľa časti názvu, IP adresy, image kontajnera alebo tagu. Vo výsledkoch je iba to, k čomu máte prístup.
