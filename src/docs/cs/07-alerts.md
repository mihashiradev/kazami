---
title: Alerty a oznámení
description: Jak fungují pravidla, co dělat se spuštěným alertem a kam chodí oznámení.
---

## Jak alerty fungují

**Pravidlo alertu** je podmínka nad metrikou nebo logy, například „disk je déle než 5 minut zaplněný z více než 90 %“ nebo „v lozích je `database connection failed`“. Hub pravidla vyhodnocuje průběžně.

| Stav | Co znamená |
| --- | --- |
| **Čeká** | Podmínka je splněná, ale zatím netrvá dost dlouho. Oznámení se neposílá. |
| **Spuštěn** | Podmínka platí, oznámení odešlo. |
| **Převzat** | Někdo si alert vzal na starost. Ostatní vidí kdo. |
| **Ztlumen** | Oznámení k tomuto alertu jsou dočasně vypnutá. |

Když podmínka přestane platit, alert se uzavře sám a dostanete oznámení „Vyřešen“.

![Alerty](alerts.jpg)

## Co dělat, když se alert spustí

1. Otevřete alert a uvidíte graf metriky nebo řádek logu, hostitele a historii spuštění.
2. Stiskněte **Převzít**, ať kolegové vědí, že se tím už někdo zabývá.
3. Opravte problém. Pokud to potrvá, použijte **Ztlumit** na hodinu nebo do rána, ať vás oznámení neruší.

> **Důležité.** Ztlumení vypíná jen oznámení. V rozhraní zůstane alert spuštěný, dokud problém nezmizí.

## Hotová pravidla

Každá organizace začíná s devíti pravidly: hostitel neodpovídá, disk je zaplněný z více než 90 %, selhal disk nebo pole, kontejneru dochází paměť, kontejner se pořád restartuje, healthcheck selhává, program neposkytuje metriky, [adresa](checks) neodpovídá, certifikát brzy vyprší. Kterékoli můžete změnit, vypnout nebo smazat. Dokud nemáte žádné kanály, jsou alerty vidět jen v Kazami.

Organizace vytvořená ve starší verzi nemusí mít pravidlo pro disky. Přidejte si ho: zvolte v novém pravidle šablonu **Stav disků**.

Na konci seznamu jsou kontroly samotného hubu: místo na disku, úložiště dat, kanály, které nedoručují, a pravidla s chybami. Vypnout je nejde, ztlumit ano.

## Pravidla

**Alerty → Pravidla → Nové pravidlo**. Vyberte metriku a práh, nebo napište výraz v PromQL. Pak nastavte:

- **Čí data kontrolovat** – celé organizace, nebo jednoho projektu. Pravidla projektu mohou měnit i jeho správci;
- **Závažnost** – Kritické, Varování nebo Info;
- **Po dobu alespoň** – jak dlouho musí podmínka platit, než se alert spustí;
- **Text oznámení** – můžete použít `{{host}}`, `{{value}}` a kterýkoli jiný label.

Editor hned ukáže, jestli by se pravidlo spustilo na datech z posledních hodin.

## Alerty z logů

V novém pravidle zvolte **Co kontrolovat → Slova v lozích** a přidejte slova nebo fráze. Alert se spustí, když do logů přijde řádek, ve kterém je aspoň jedna z nich. Na velikosti písmen nezáleží.

| Napíšete | Najde se |
| --- | --- |
| `connection reset` | Řádky s touto frází |
| `5**` | 500, 502, 503 a další trojciferná čísla začínající pětkou, ale ne 5432 ani 512ms |
| `user * not found` | Libovolné slovo na místě samostatné hvězdičky |

- **Kromě řádků, kde je** – slova, kvůli kterým se řádek nepočítá.
- **Kolik řádků a za jakou dobu** – například 10 řádků za 5 minut, pokud jedna chyba ještě není problém.
- **Úroveň, kontejnery, služby, hostitelé** – kde hledat. Prázdné znamená všude.

Řádky každého kontejneru a služby se počítají zvlášť a každý má vlastní alert. Uzavře se sám, když je za zvolenou dobu řádků méně, než je práh. Pravidlo vidí jen nové řádky a vedle něj je vidět, co by se našlo za poslední hodiny.

V oznámení je samotný řádek a odkaz: otevře logy na tomto místě i s okolními řádky.

> **Důležité.** Řádek logu se do kanálu posílá tak, jak je. Pokud ve vašich lozích mohou být hesla nebo osobní údaje, vybírejte slova i kanály s rozmyslem.

### Alert z výpočtu

Když nejde o slova, ale o číslo, zvolte **Co kontrolovat → Výpočet** a napište dotaz s jednou funkcí jako v sekci **Logy**:

```text
level:error | count by name
name:api | p95(duration_ms) by path
```

Hub výpočet opakuje každých 30 sekund za zvolenou dobu, třeba za posledních 5 minut, a výsledek porovnává s prahem. S `by` má každá skupina vlastní alert. Hodnoty s jednotkami jako `1.5s` a `2KB` se porovnávají v sekundách a bajtech: pro „déle než 200 ms“ je práh 0.2. Čísla bez jednotek jako `duration_ms=200` se porovnávají tak, jak jsou: práh je 200. Odkaz v oznámení otevře tento výpočet za stejnou dobu.

## Oznámení

Na záložce **Oznámení** v sekci **Alerty** určujete, kam alerty chodí a kdo je dostane.

- **Kanály** – Telegram, Slack, Discord, Microsoft Teams, Mattermost, Matrix, ntfy, Gotify, Pushover, e-mail, webhook, PagerDuty a incident.io. Každý má vlastní jazyk zpráv. Tlačítko **Test** pošle zkušební zprávu.
- **Trasy** rozhodují, který alert půjde do kterého kanálu: například kritické z produkce do Telegramu lidem v pohotovosti, ostatní do společného Slacku. Alert prochází trasy shora dolů a použije první, která vyhovuje. Pokud nevyhovuje žádná, půjde trasou **Výchozí**.
- **Log** – co se kam a kdy poslalo za posledních 30 dní.

> **Důležité.** Do nového kanálu nic nechodí, dokud ho nepřidáte aspoň do jedné trasy.

Podobné alerty přijdou v jedné zprávě. Dokud je alert spuštěný a nikdo ho nepřevzal, trasa posílá připomínky.

Když kanál neodpovídá, hub to zkouší dál 40 minut. Kanál, který selhává, je vidět v **Oznámeních** a sám se stane alertem.

### Telegram

1. Vytvořte bota přes @BotFather a zkopírujte jeho token.
2. Přidejte bota do skupiny, nebo z něj udělejte správce kanálu.
3. V kanálu oznámení zadejte token a chat: `@channel_name` nebo číslo jako `-1001234567890`.

### Další služby

| Kanál | Co potřebujete |
| --- | --- |
| Slack, Discord, Mattermost | Adresu příchozího webhooku z nastavení kanálu |
| Microsoft Teams | Adresu z Workflows: šablona „Send webhook alerts to a channel“ |
| Matrix | Adresu serveru, ID místnosti jako `!abc:example.com` a token bota. Bota nejdřív pozvěte do místnosti |
| ntfy | Adresu serveru a téma. Na veřejném ntfy.sh si téma přečte každý, kdo zná jeho název, zvolte proto dlouhý |
| Gotify | Adresu serveru a token aplikace |
| Pushover | Klíč uživatele nebo skupiny a token aplikace |

V ntfy, Gotify a Pushoveru mají kritické alerty vysokou prioritu.

### Webhook

Pro každý alert pošle hub `POST` s JSON. Pokud je nastavený podpisový klíč, je v hlavičce `X-Kazami-Signature` hodnota `t=<time>,v1=<signature>`: HMAC-SHA256 řetězce `<time>.<body>`. U alertů z logů obsahuje `alert.line` samotný řádek, jeho čas a zdroj.

### Když přestane fungovat samotný hub

Všechny alerty posílá hub, takže o vlastním výpadku dát vědět nemůže. Udělá to agent na jiném serveru, stačí jeden nebo dva.

Nastavíte to v průvodci **Hostitelé → Přidat hostitele**: zapněte **Když hub přestane fungovat** a zaškrtněte hotové kanály, nebo zadejte jinou adresu. Klíče kanálů se dostanou do příkazu, proto je může předat jen ten, kdo smí kanály měnit, a v protokolu změn zůstane záznam. E-mail tu nefunguje: agent nemá poštovní server. Pokud kanál později změníte, vytvořte příkaz znovu.

Pokud agent už běží, přidejte do příkazu, kterým se spouští, tyto proměnné.

```bash
-e KAZAMI_WATCH_TELEGRAM_TOKEN=123456:AA... \
-e KAZAMI_WATCH_TELEGRAM_CHAT=-1001234567890 \
-e KAZAMI_WATCH_LANG=cs \
```

| Proměnná | Význam |
| --- | --- |
| `KAZAMI_WATCH_TELEGRAM_TOKEN`, `KAZAMI_WATCH_TELEGRAM_CHAT` | Token bota a chat, stejné jako v kanálu Telegram |
| `KAZAMI_WATCH_WEBHOOK` | Adresa pro `POST` s JSON, ve stejné podobě, jakou posílá hub. Lze ji použít místo Telegramu nebo spolu s ním |
| `KAZAMI_WATCH_CHANNELS` | Kanály hubu v jednom slově, připraví je průvodce |
| `KAZAMI_WATCH_AFTER` | Jak dlouho musí hub mlčet, výchozí je `3m` |
| `KAZAMI_WATCH_LANG` | Jazyk zpráv, například `cs`; výchozí je `en` |

Ověřte, že zprávy docházejí:

```bash
docker exec kazami-agent kazami-agent watch-test
```

Agent se hubu ptá každých 20 sekund. Napíše jednou, když hub zmlkne, a jednou, když se vrátí. Dva agenti pošlou dvě zprávy, ale když jeden z nich ztratí vlastní připojení, druhý hub stále vidí. Co na serveru nastavíte ručně, tam také zůstane a hub o tom neví.

> **Důležité.** Agent na stejném serveru jako hub přestane fungovat spolu s ním. V Kubernetes to nefunguje, použijte agenta na serveru mimo cluster.

## Zprávy přímo vám

**Profil → Moje oznámení** – e-mail, zprávy v Telegramu a oznámení na obrazovce, které dostáváte jen vy. Ve výchozím stavu jsou vypnuté.

- U Telegramu stiskněte **Propojit**, otevřete bota a stiskněte Start. Organizace musí mít zapnutý kanál Telegram.
- **V tomto prohlížeči** – oznámení na obrazovce, i když je Kazami zavřené. Zapínají se na každém zařízení zvlášť.
- **Jen moje projekty** vynechá alerty projektů, v jejichž týmu nejste.
- **Noční klid** – do jeho konce chodí jen kritické alerty, ostatní počkají.

### V telefonu

Otevřete Kazami v telefonu a zapněte **Profil → Moje oznámení → V tomto prohlížeči**. Tlačítko **Test** pošle zkušební zprávu. Na iPhonu nebo iPadu nejdřív zvolte **Sdílet → Přidat na plochu** a otevřete Kazami odtud: jinak iOS oznámení nepovolí. Je potřeba iOS 16.4 nebo novější.

Klepnutím na oznámení otevřete alert. Když se na zařízení z Kazami odhlásíte, vypnou se na něm i oznámení.

> **Důležité.** Hub potřebuje HTTPS s běžným certifikátem: s `--tls-self-signed` prohlížeče oznámení nezapnou. Doručují je služby Googlu, Applu a Mozilly, hub proto potřebuje přístup k internetu. Text je zašifrovaný, přečte ho jen vaše zařízení.
