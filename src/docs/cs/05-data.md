---
title: Metriky, logy, trasování a dashboardy
description: Kde najít svá data, jak filtrovat logy, prozkoumat pomalý požadavek a sestavit dashboard.
---

## Metriky

Záložka **Metriky** v sekci **Dashboardy** je průzkumník všech metrik, které hub přijímá. Dotazy se píšou v PromQL, dotazovacím jazyce Promethea. Názvy metrik a labelů se při psaní samy napovídají.

PromQL neznáte? Začněte katalogem metrik vlevo: vyberte metriku a Kazami za vás dotaz sestaví. Upravit ho můžete i bez PromQL: tlačítko **Editor** v řádku dotazu otevře pole Metrika, Podmínky, Funkce a Agregovat. Pole a text jsou propojené: změníte jedno a druhé se přizpůsobí. Dotaz, který je na editor příliš složitý, zůstane textem.

## Logy

Sekce **Logy** sbírá řádky logů z hostitelů, kontejnerů a zdrojů OTLP.

![Hledání v lozích](logs.jpg)

- **Úrovně** – Chyby, Varování, Info, Debug. Obvykle se vyplatí začít chybami.
- **Filtry** vlevo – hostitelé, kontejnery a zdroje. Číslo u každého říká, kolik řádků odpovídá.
- **Histogram** nahoře ukazuje, kdy bylo logů nejvíc. Výběrem úseku zúžíte hledání na tuto dobu.
- Kliknutím na řádek otevřete vpravo jeho pole a okolní řádky.

### Jak hledat

Hledají se celá slova. Řádek musí obsahovat všechna slova z dotazu.

| Dotaz | Co najde |
| --- | --- |
| `timeout db` | Řádky, kde jsou obě slova |
| `"connection reset"` | Přesnou frázi |
| `time*` | Slova, která začínají na time |
| `*eout` | Část slova kdekoli. Je to pomalejší, zvolte proto kratší období |
| `-healthcheck` | Řádky bez tohoto slova |
| `host:db-01,db-02 level:error` | Filtry: `host`, `level`, `project`, `type`, `name`. Minus na začátku vylučuje |
| `trace_id:4bf92f…` | Všechny řádky jednoho požadavku |
| `status:>=500 took:>1.5s` | Řádky, kde je pole větší nebo menší: `>`, `>=`, `<`, `<=`. Rozumí jednotkám `ms`, `s`, `KB`, `MB` |
| `path:=/cart` | Pole má přesně tuto hodnotu. `path:*` znamená, že pole existuje |
| `/time.?out/` | Regulární výraz, také pomalý |

U slov v běžném tvaru na velikosti písmen nezáleží: `timeout`, `Timeout` a `TIMEOUT` je totéž. Slovo jako `PaymentError` napište přesně tak, jak je v logu.

### Jak počítat řádky

Přepínač **Výpočet** vedle hledání ukáže místo řádků čísla: kolik jich je, kdo jich má nejvíc a jak se jejich počet měnil. V poli **Zobrazit** zvolte, co spočítat, a doplňte **Rozdělit podle** a **Krok**. Totéž můžete napsat do vyhledávacího pole za `|` a stisknout Enter:

```text
level:error | count by name
status:>=500 | top 10 path
name:api | p95(duration_ms) by path every 5m
```

| Zápis | Co dělá |
| --- | --- |
| `count` | Počet řádků. `count(field)` bere jen řádky, které toto pole mají |
| `uniq(field)` | Počet různých hodnot |
| `sum`, `avg`, `min`, `max` | Součet, průměr, minimum a maximum čísel v poli |
| `p50` … `p99` | Percentily: `p95(duration)` je hodnota, kterou 95 % řádků nepřekročí |
| `by field, field` | Rozdělí podle polí, nejvýše čtyř najednou |
| `every 5m` | Ukáže vývoj v čase: `30s`, `5m`, `1h`, `1d` nebo `auto` |
| `top 10 field` | Deset nejčastějších hodnot |
| `sort by count asc`, `limit 20` | Pořadí a počet řádků ve výsledku |

Výsledkem je číslo, sloupce, tabulka nebo čáry v čase. Kliknutím na řádek nebo sloupec otevřete samotné logy s touto podmínkou.

Výpočet přes všechny logy za dlouhé období trvá až půl minuty. Filtr podle kontejneru, hostitele nebo úrovně ho mnohonásobně zrychlí.

### Co s výpočtem

Tlačítko **Uložit** vedle hledání udělá z dotazu něco, co pracuje bez vás:

- **Dotaz** se otevírá ze seznamu **Uložené** i se svými filtry. Vidíte ho jen vy, lidé z projektu, nebo celá organizace.
- **Widget na dashboard** je stejný výpočet vedle vašich grafů. Počítá se za období dashboardu.
- **Alert** vás upozorní, když číslo překročí práh: „p95 je přes 2 sekundy“, „víc než 100 chyb za 5 minut“.
- **Metrika**: hub počítá nové řádky, jakmile přijdou, a čísla ukládá jako běžnou metriku projektu.

Metrika vydrží déle než samotné logy a její graf se otevře hned i za celý měsíc. Počet řádků a součet se ukládají jako čítač: přírůstek ukáže `increase(log_errors_total[5m])`. Ostatní funkce dávají jednu hodnotu za minutu. Metrika začíná ve chvíli, kdy ji vytvoříte, starší řádky se do ní nedostanou. Projekt může mít nejvýše 20 takových metrik a každá nejvýše 1000 řad: nedělte proto podle polí, jako je `request_id`. K vytvoření metriky potřebujete oprávnění měnit metriky a logy.

Ikona pro stažení nad výsledkem ho uloží jako CSV nebo JSON.

### Pole v řádcích

Pole z JSON a dvojic `key=value` čte Kazami samo. Hledat a počítat podle nich můžete hned, i ve starých řádcích. V podrobnostech řádku jsou všechna pole: trychtýř nechá jen řádky se stejnou hodnotou, znak součtu spočítá řádky podle tohoto pole.

Pokud je řádek prostý text, vysvětlete jednou, co kde je:

1. Otevřete řádek a stiskněte **Pole z řádku**.
2. Klikněte na slovo nebo označte myší část řádku a pojmenujte ji: `ip`, `path`, `status`.
3. Zkontrolujte tabulku pod tím: ukazuje, co se najde v okolních řádcích. Uložte.

Vznikne vzor jako `<ip> - "<method> <path>" <status>`. Platí pro všechny řádky tohoto kontejneru, souboru nebo služby v projektu. Pro běžné řádky nginx, Postgresu a MySQL existuje hotový vzor: Kazami ho nabídne ve stejném okně. K vytváření vzorů potřebujete oprávnění měnit metriky a logy.

### Které logy se sbírají

Agent posílá logy kontejnerů a systémový log serveru od chvíle, kdy se připojil. Obojí jde vypnout na stránce hostitele: **Logy → Nastavit**. Tam se vybírají i [soubory s logy](hosts#logy-ze-souborů). Jeden kontejner vynecháte labelem `kazami.logs=false`.

Programy bez agenta posílají logy přes OTLP s klíčem ze **Zdrojů**.

Když na disku hubu zbývá méně než 1 GB, hub přestane přijímat logy a trasování a dál zapisuje metriky. Agenti si řádky ponechají a pošlou je, až bude místo.

> **Tip.** Chyby v lozích za poslední hodinu vidíte přímo v přehledu. Klikněte na jejich počet a tato sekce se otevře se správným filtrem.

## Trasování

**Trasování** je cesta jednoho požadavku vašimi programy. Skládá se z kroků, kterým se říká **spany**: přijmout požadavek, zeptat se databáze, zavolat jinou službu. Ukáže, který krok byl pomalý nebo skončil chybou.

Trasování posílají programy s OpenTelemetry. Jak je připojit, popisuje článek [Zdroje dat](sources#trasování). Pokud je trasování na hubu vypnuté, sekce v menu není.

### Jak najít požadavek

Mapa nahoře ukazuje požadavky v čase: čím výš je políčko, tím déle trvaly, čím je tmavší, tím víc jich je, červená mají chyby. Tažením přes mapu zúžíte seznam na danou dobu a trvání.

- **Požadavky** jsou jen začátky práce v každém programu. **Všechny spany** přidají i kroky uvnitř: dotazy do databáze, volání jiných služeb.
- **Nejpomalejší** dá na začátek ty, které trvaly nejdéle.
- **Operace** je souhrn: kolikrát každá proběhla, podíl chyb a doba odezvy.

| Hledání | Co najde |
| --- | --- |
| `orders` | Operace s tímto slovem v názvu |
| `http.route:/cart` | Hodnotu atributu. `*` na konci je libovolné pokračování, `db.query.text:*` znamená, že atribut existuje |
| `duration:>500ms` | Spany delší než půl sekundy |
| `http.response.status_code:>=500` | Odpovědi s kódem 500 a vyšším |
| `status:error -service:auth` | S chybou, ale ne ve službě auth |

### Jak číst trasování

Každý řádek je krok, jeho pruh ukazuje, kdy začal a jak dlouho trval. Vnořené kroky jsou odsazené doprava, barva označuje službu. Pruh **Vlastní práce** říká, kam se poděl čas: čekání na jiné služby v něm není.

Kliknutím na krok uvidíte jeho chybu, text dotazu do databáze a všechny atributy. Tlačítko **Přejít na chybu** vede k prvnímu rozbitému kroku. Tažením přes osu nahoře přiblížíte část požadavku.

Pokud požadavek prošel projektem, ke kterému nemáte přístup, jeho kroky neuvidíte a na tom místě bude značka.

### Z trasování do logů a zpět

Pod kroky jsou řádky logů tohoto požadavku, pokud do nich program zapisuje `trace_id`. OpenTelemetry to dělá samo, když přes něj jdou i logy. V sekci **Logy** má takový řádek tlačítko **Trasování**.

Na stránce služby přetáhněte myší přes část grafu a stiskněte **Trasování**: otevřou se požadavky z této doby.

## Dashboardy

Dashboard je vaše vlastní stránka s grafy pro konkrétní úkol: „Postgres na db-01“, „Prodeje v produkci“.

1. **Dashboardy → Nový dashboard**, pak zadejte název a štítky.
2. **Přidat widget**: graf, číslo, ukazatel, tabulka, pruhy, logy nebo text.
3. Vyberte pro widget hotovou metriku, napište PromQL nebo spočítejte řádky logů. Popisky a jednotky se nastaví samy.

Hvězdičkou přidáte dashboard do **Oblíbených** – pak se objeví v levém menu.

### Hotové dashboardy

Každá organizace už má tři dashboardy nad daty agenta: **Všichni hostitelé**, **Hostitel** a **Kontejnery**. Můžete je změnit nebo smazat, smazané se nevrátí. V průvodci úvodním nastavením a ve formuláři nové organizace je můžete vynechat.

### Sekce

Widget **Nadpis** je název sekce přes celou šířku, ostatní widgety jsou pod ním. Hodí se, když je widgetů hodně.

### Výběr hostitele nad dashboardem

V dialogu **Vlastnosti a proměnné** přidejte proměnnou, třeba **Hostitel**. Nad dashboardem se objeví seznam a dotazy widgetů ho používají jako `host=~"$host"`, výpočty v lozích jako `host:$host`. Zvolená hodnota je v adrese stránky, takže odkaz můžete poslat kolegovi.

Vybírat můžete i podle kteréhokoli jiného labelu. Zvolte **Hodnoty labelu**, zadejte label, třeba `instance`, a metriku, ze které se mají hodnoty brát: `node_uname_info`. Podmínky metriky mohou používat proměnné nad ní: `node_uname_info{job="$job"}` nabídne jen stroje zvoleného `job`.

Další dvě proměnné jsou k dispozici vždy: `$window` je vhodné okno pro `rate` a `$range` je celé období na obrazovce.

### Kdo dashboard vidí

Dashboard bez projektu vidí všichni, kdo smějí v organizaci vidět dashboardy. Pokud má vyplněný **Projekt**, vidí ho jen lidé s přístupem k tomuto projektu. Data ve widgetech jsou vždy omezená oprávněním toho, kdo se dívá, takže dva lidé mohou na stejném dashboardu vidět různé hostitele.

### Přenos dashboardu na jiný hub

**Stáhnout soubor** v menu dashboardu ho uloží jako JSON, **Stáhnout vše** v seznamu uloží všechny dashboardy, které vidíte. V souboru nejsou autoři ani data, jen to, jak je dashboard sestavený.

Takový soubor načtete tlačítkem **Importovat** v seznamu dashboardů. Můžete ho také přetáhnout na stránku nebo vložit jeho text. Než se cokoli uloží, uvidíte, jak dashboard vypadá s vašimi daty a co tu chybí:

- **Projekt, hostitel, kontejner, služba nebo zdroj logů.** Vyberte vlastní, zobrazte všechny, nebo nechte název ze souboru: widget začne fungovat, jakmile se takový hostitel objeví.
- **Metrika bez dat.** Widget zůstane a zobrazí ji, jakmile data dorazí.
- **Typ widgetu nebo pole, které tato verze nezná.** Soubor se odmítne a uvidíte proč. Obvykle pomůže aktualizovat hub.

Pokud dashboard s tímto názvem už existuje, můžete ho nahradit. Projekt a oblíbené zůstanou stejné a auditní log ukáže, co se změnilo.

### Přenos dashboardu z Grafany

Tlačítko **Importovat** samo pozná soubor z Grafany, ve starším i novém formátu. Exportujte dashboard z Grafany jako JSON, nebo vezměte soubor z grafana.com. Samotný hub se ke grafana.com nikdy nepřipojuje.

Než se cokoli uloží, uvidíte, co se s každým panelem stalo: importuje se celý, zčásti, nebo se vynechá, a proč.

| V Grafaně | V Kazami |
| --- | --- |
| Time series, Graph | Graf |
| Stat, Gauge, Bar gauge, Pie chart, Table | Číslo, ukazatel, pruhy, prstenec, tabulka |
| State timeline, Status history | Mřížka stavů |
| Text | Text bez HTML |
| Rows a tabs | Nadpisy |
| Proměnné z `label_values` a `query_result` | Proměnné **Hodnoty labelu** |
| `$__rate_interval`, `$__interval`, `$__range` | `$window` a `$range` |

- **Neimportují se:** panely s Loki, SQL a dalšími zdroji, heatmapy, pluginy, transformace, opakované panely, anotace a alerty.
- **V seznamu nad dashboardem** vyberete jednu hodnotu, nebo všechny, ne několik.
- **Víc než 60 widgetů** se na dashboard nevejde, velký se proto rozdělí na několik podle vlastních sekcí.
- **Metriky.** Dashboard ukazuje to, co Kazami má. Například dashboard pro `node_exporter` potřebuje metriky `node_*`, agent Kazami ale zapisuje `host_*`. Ještě před uložením vidíte, které metriky chybí a co je zapisuje. Připojte je v **Nastavení → Zdroje dat**.

### Dashboardy v Gitu

Totéž umí API. Vytvořte v **Nastavení → API tokeny** token s oprávněním měnit dashboardy.

```bash
API=https://kazami.example.com/api/v1/orgs/acme/dashboards
AUTH='Authorization: Bearer kz_api_…'

# Stáhnout
curl -s -H "$AUTH" $API/export > dashboards.json

# Podívat se, co by se stalo: nic se neuloží
jq '{file: ., dryRun: true}' dashboards.json |
  curl -s -H "$AUTH" -H 'Content-Type: application/json' -d @- $API/import > plan.json

# Nahradit ty, které existují, a přidat ostatní
jq --slurpfile plan plan.json '{file: ., to: [$plan[0].dashboards[].same | if . then {replace: .id, version} else {} end]}' dashboards.json |
  curl -s -H "$AUTH" -H 'Content-Type: application/json' -d @- $API/import
```

V odpovědi na zkušební běh je `missing` to, co tu chybí, a `known` to, z čeho jde vybírat. Náhrady zapište do `names`: `{"host": {"db-01": "pg-1"}}`, nebo `"all"`, pokud chcete zobrazit všechno.

### Když dashboard upravují dva lidé

Změny se ukládají hned. Pokud kolega změnil dashboard dřív než vy, vaše poslední změna se nezapíše: Kazami ukáže aktuální verzi a řekne vám o tom. Proveďte změnu znovu.

## Hledání v celém Kazami

<kbd>Ctrl</kbd> <kbd>K</kbd> (na Macu <kbd>⌘</kbd> <kbd>K</kbd>) najde hostitele, služby, kontejnery, alerty, dashboardy, zdroje, projekty, lidi, sekce nastavení a články dokumentace. Hledejte podle části názvu, IP adresy, image kontejneru nebo štítku. Ve výsledcích je jen to, k čemu máte přístup.
