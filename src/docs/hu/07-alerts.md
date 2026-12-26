---
title: Riasztások és értesítések
description: Hogyan működnek a szabályok, mi a teendő egy aktív riasztással, és hová mennek az értesítések.
---

## Hogyan működnek a riasztások

A **riasztási szabály** egy metrikára vagy a naplókra vonatkozó feltétel, például „a lemez több mint 5 perce 90% felett telített” vagy „a naplóban szerepel, hogy `database connection failed`”. A hub folyamatosan kiértékeli a szabályokat.

| Állapot | Mit jelent |
| --- | --- |
| **Várakozik** | A feltétel teljesül, de még nem elég régóta. Értesítés nem megy ki. |
| **Aktív** | A feltétel fennáll, az értesítés elment. |
| **Nyugtázva** | Valaki már foglalkozik a riasztással. Mindenki látja, hogy ki. |
| **Némítva** | A riasztás értesítései egy időre ki vannak kapcsolva. |

Amikor a feltétel már nem teljesül, a riasztás magától megszűnik, és „Megszűnt” értesítés érkezik.

![Riasztások](alerts.jpg)

## Mi a teendő, ha riasztás jön

1. Nyissa meg a riasztást: látható benne a metrika grafikonja vagy a naplósor, a gazdagép és a korábbi riasztások.
2. Kattintson a **Nyugtázás** gombra, hogy a többiek tudják: valaki már foglalkozik vele.
3. Hárítsa el a hibát. Ha ez hosszabb időt vesz igénybe, kapcsolja be a **Némítás** funkciót egy órára vagy reggelig, hogy az értesítések ne zavarjanak.

> **Fontos.** A némítás csak az értesítéseket kapcsolja ki. A riasztás a felületen aktív marad, amíg a hiba meg nem szűnik.

## Kész szabályok

Minden szervezet kilenc szabállyal indul: egy gazdagép nem jelentkezik, egy lemez 90% felett telített, egy lemez vagy tömb meghibásodott, fogy egy konténer memóriája, egy konténer folyton újraindul, egy állapotellenőrzés sikertelen, egy program nem ad metrikákat, egy [cím](checks) nem válaszol, hamarosan lejár egy tanúsítvány. Bármelyik módosítható, kikapcsolható vagy törölhető. Amíg nincs csatorna, a riasztások csak a Kazamiban láthatók.

Egy korábbi verzióval létrehozott szervezetben hiányozhat a lemezek szabálya. Vegye fel kézzel: új szabálynál válassza a **Lemez állapota** sablont.

A lista végén magának a hubnak az ellenőrzései állnak: a szabad hely a lemezén, az adattárolók, a nem kézbesítő csatornák és a hibás szabályok. Kikapcsolni nem lehet őket, némítani igen.

## Szabályok

**Riasztások → Szabályok → Új szabály**. Válasszon metrikát és küszöböt, vagy írjon PromQL-kifejezést. Ezután adja meg a következőket:

- **Kinek az adatait figyelje** — a teljes szervezetét vagy egy projektét. A projekt szabályait a projekt adminisztrátorai is módosíthatják;
- **Súlyosság** — kritikus, figyelmeztetés vagy infó;
- **Legalább ennyi ideig** — mennyi ideig kell fennállnia a feltételnek, mielőtt a riasztás aktiválódik;
- **Az értesítés szövege** — használható benne a `{{host}}`, a `{{value}}` és bármely más címke.

A szerkesztő azonnal megmutatja, riasztott volna-e a szabály az utolsó néhány óra adataira.

## Riasztás naplókra

Új szabálynál válassza a **Mit figyeljen → Szavak a naplóban** lehetőséget, és adjon meg szavakat vagy kifejezéseket. A riasztás akkor aktiválódik, ha a naplókba olyan sor érkezik, amelyben legalább az egyik szerepel. A kis- és nagybetű nem számít.

| Mit ír be | Mit talál meg |
| --- | --- |
| `connection reset` | Azokat a sorokat, amelyekben ez a kifejezés szerepel |
| `5**` | Az 500-at, az 502-t, az 503-at és más 5-tel kezdődő háromjegyű számokat, de az 5432-t és az 512ms-ot nem |
| `user * not found` | A különálló csillag helyén bármilyen szót |

- **Kivéve az ezt tartalmazó sorokat** — ha egy sorban ezek a szavak szerepelnek, a sor nem számít.
- **Hány sor után és mennyi idő alatt riasszon** — például 10 sor 5 perc alatt, ha egyetlen hiba még nem gond.
- **Szint, konténerek, szolgáltatások, gazdagépek** — hol keressen. Üresen mindenhol.

A szabály konténerenként és szolgáltatásonként külön számolja a sorokat, és mindegyiknek saját riasztása van. A riasztás magától megszűnik, ha a megadott idő alatt a küszöbnél kevesebb sor érkezik. A szabály csak az új sorokat látja, mellette pedig az látható, mi lett volna az utolsó néhány órában.

Az értesítésben maga a sor és egy hivatkozás is szerepel: ez a naplókat ezen a helyen nyitja meg, a környező sorokkal együtt.

> **Fontos.** A naplósor változtatás nélkül megy el a csatornára. Ha a naplókban jelszavak vagy személyes adatok lehetnek, körültekintően válassza meg a szavakat és a csatornákat.

### Riasztás számlálásra

Ha nem a szavak, hanem egy szám a fontos, válassza a **Mit figyeljen → Számlálás** lehetőséget, és írjon egy függvényt tartalmazó lekérdezést, ugyanúgy, mint a **Naplók** oldalon:

```text
level:error | count by name
name:api | p95(duration_ms) by path
```

A hub 30 másodpercenként megismétli a számlálást a megadott időre, például az utolsó 5 percre, és összeveti a küszöbbel. A `by` használatakor minden csoportnak saját riasztása van. A mértékegységgel írt értékeket, mint az `1.5s` és a `2KB`, másodpercben és bájtban hasonlítja össze: a „200 ms-nál hosszabb” küszöbe 0.2. A mértékegység nélküli számokat, mint a `duration_ms=200`, változtatás nélkül veti össze: ott a küszöb 200. Az értesítés hivatkozása ezt a számlálást nyitja meg ugyanarra az időre.

## Értesítések

A **Riasztások** szakasz **Értesítések** lapján dől el, hová mennek a riasztások, és ki kapja meg őket.

- **Csatornák** — Telegram, Slack, Discord, Microsoft Teams, Mattermost, Matrix, ntfy, Gotify, Pushover, e-mail, webhook, PagerDuty és incident.io. Mindegyiknél megadható az üzenetek nyelve. A **Teszt** gomb próbaüzenetet küld.
- **Útvonalak** — ezek döntik el, melyik riasztás melyik csatornára kerül: például a Production kritikus riasztásai az ügyeletesek Telegramjára, a többi egy közös Slackre. A riasztás fentről lefelé halad, és az első ráillő útvonalon megy tovább. Ha egyik sem illik rá, az **Alapértelmezett** útvonalra kerül.
- **Napló** — mi, hová és mikor ment ki az utolsó 30 napban.

> **Fontos.** Az új csatornára semmi sem érkezik, amíg nem adja hozzá legalább egy útvonalhoz.

A hasonló riasztások egy üzenetben jönnek. Amíg egy riasztás aktív, és senki sem nyugtázta, az útvonal emlékeztetőket küld.

Ha egy csatorna nem válaszol, a hub 40 percig próbálkozik. A hibás csatorna az **Értesítések** lapon látszik, és maga is riasztást vált ki.

### Telegram

1. Hozzon létre egy botot a @BotFather segítségével, és másolja ki a tokenjét.
2. Vegye fel a botot egy csoportba, vagy tegye egy csatorna adminisztrátorává.
3. Az értesítési csatornánál adja meg a tokent és a csevegést: `@channel_name` vagy egy szám, például `-1001234567890`.

### Más üzenetküldők

| Csatorna | Mi kell hozzá |
| --- | --- |
| Slack, Discord, Mattermost | Egy bejövő webhook címe a csatorna beállításaiból |
| Microsoft Teams | Egy cím a Workflowsból: a „Send webhook alerts to a channel” sablon |
| Matrix | A szerver címe, egy szoba azonosítója, például `!abc:example.com`, és egy bot tokenje. Előbb hívja meg a botot a szobába |
| ntfy | A szerver címe és egy téma. A nyilvános ntfy.sh szerveren bárki olvashatja a témát, aki ismeri a nevét, ezért válasszon hosszút |
| Gotify | A szerver címe és egy alkalmazástoken |
| Pushover | Egy felhasználó vagy csoport kulcsa és egy alkalmazástoken |

Az ntfy, a Gotify és a Pushover a kritikus riasztásokat magas prioritással kapja meg.

### Webhook

A hub minden riasztásról `POST` kérést küld JSON-nal. Ha meg van adva titok, az `X-Kazami-Signature` fejléc értéke `t=<time>,v1=<signature>`: a `<time>.<body>` karakterlánc HMAC-SHA256 aláírása. A naplókra vonatkozó riasztásoknál az `alert.line` tartalmazza magát a sort, az idejét és a forrását.

### Ha maga a hub áll le

Minden riasztást a hub küld, ezért a saját leállását nem tudja jelezni. Ezt egy másik kiszolgálón futó ügynök teszi meg, egy vagy kettő elég.

A **Gazdagépek → Gazdagép hozzáadása** varázslóban állítható be: kapcsolja be a **Ha a hub leáll** lehetőséget, és jelölje be a már beállított csatornákat, vagy adjon meg másik címet. A csatornák kulcsai bekerülnek a parancsba, ezért csak az adhatja át őket, aki módosíthatja a csatornákat, és a változásnaplóban bejegyzés marad róla. Az e-mail itt nem működik: az ügynöknek nincs levelezőkiszolgálója. Ha később módosít egy csatornát, készítse el újra a parancsot.

Ha az ügynök már fut, adja hozzá ezeket a változókat az indító parancsához.

```bash
-e KAZAMI_WATCH_TELEGRAM_TOKEN=123456:AA... \
-e KAZAMI_WATCH_TELEGRAM_CHAT=-1001234567890 \
-e KAZAMI_WATCH_LANG=hu \
```

| Változó | Jelentése |
| --- | --- |
| `KAZAMI_WATCH_TELEGRAM_TOKEN`, `KAZAMI_WATCH_TELEGRAM_CHAT` | Egy bot tokenje és a csevegés, ugyanaz, mint egy Telegram-csatornában |
| `KAZAMI_WATCH_WEBHOOK` | Cím a JSON-t tartalmazó `POST` kéréshez, ugyanabban a formában, ahogyan a hub küldi. A Telegram helyett vagy mellett használható |
| `KAZAMI_WATCH_CHANNELS` | A hub csatornái egyetlen szóban, a varázsló készíti el |
| `KAZAMI_WATCH_AFTER` | Mennyi ideig kell hallgatnia a hubnak, alapértelmezés szerint `3m` |
| `KAZAMI_WATCH_LANG` | Az üzenetek nyelve, például `hu`; alapértelmezés szerint `en` |

Ellenőrizze, hogy megérkeznek-e az üzenetek:

```bash
docker exec kazami-agent kazami-agent watch-test
```

Az ügynök 20 másodpercenként kérdezi meg a hubot, és egyszer ír, amikor elhallgat, egyszer pedig, amikor visszatér. Két ügynök két üzenetet küld, de ha az egyik elveszíti a saját kapcsolatát, a másik továbbra is látja a hubot. Amit a kiszolgálón kézzel állít be, az ott marad, a hub nem tud róla.

> **Fontos.** A hubbal azonos kiszolgálón futó ügynök vele együtt áll le. Kubernetesben ez nem működik, használjon a fürtön kívüli kiszolgálón futó ügynököt.

## Üzenetek Önnek

**Profil → Saját értesítések** — e-mailek, Telegram-üzenetek és a képernyőn megjelenő értesítések, amelyeket csak Ön kap meg. Alapértelmezés szerint ki vannak kapcsolva.

- A Telegramhoz kattintson az **Összekapcsolás** gombra, nyissa meg a botot, és nyomja meg a Start gombot. A szervezetnek ehhez bekapcsolt Telegram-csatornára van szüksége.
- **Ebben a böngészőben** — értesítések a képernyőn akkor is, ha a Kazami be van zárva. Minden eszközön külön kell bekapcsolni.
- **Csak a saját projektjeim** — kihagyja azoknak a projekteknek a riasztásait, amelyeknek nem tagja.
- **Csendes órák** — a végükig csak a kritikus riasztások jönnek meg, a többi vár.

### Telefonon

Nyissa meg a Kazamit a telefonon, és kapcsolja be a **Profil → Saját értesítések → Ebben a böngészőben** beállítást. A **Teszt** gomb próbaüzenetet küld. iPhone-on és iPaden előbb válassza a **Megosztás → Főképernyőhöz adás** lehetőséget, és onnan nyissa meg a Kazamit: az iOS másképp nem engedi az értesítéseket. iOS 16.4 vagy újabb szükséges.

Az értesítésre koppintva megnyílik a riasztás. Ha egy eszközön kijelentkezik a Kazamiból, az értesítések is kikapcsolnak rajta.

> **Fontos.** A hubnak HTTPS kell szokványos tanúsítvánnyal: a `--tls-self-signed` kapcsolóval a böngészők nem kapcsolják be az értesítéseket. Az értesítéseket a Google, az Apple és a Mozilla szolgáltatásai kézbesítik, ezért a hubnak el kell érnie az internetet. A szöveg titkosított, csak az Ön eszköze tudja elolvasni.
