---
title: Alerty a notifikácie
description: Ako fungujú pravidlá, čo robiť s aktívnym alertom a kam chodia notifikácie.
---

## Ako alerty fungujú

**Pravidlo alertu** je podmienka nad metrikou alebo logmi, napríklad „disk je zaplnený na viac ako 90 % dlhšie ako 5 minút“ alebo „v logoch je `database connection failed`“. Hub vyhodnocuje pravidlá nepretržite.

| Stav | Čo znamená |
| --- | --- |
| **Čaká** | Podmienka je splnená, ale ešte netrvá dosť dlho. Notifikácia sa neposiela. |
| **Aktívny** | Podmienka platí, notifikácia je odoslaná. |
| **Potvrdený** | Niekto si alert vzal na starosť. Ostatní vidia kto. |
| **Stlmený** | Notifikácie k tomuto alertu sú dočasne stlmené. |

Keď podmienka prestane platiť, alert sa uzavrie sám a príde notifikácia „Vyriešený“.

![Alerty](alerts.jpg)

## Čo robiť, keď sa alert spustí

1. Otvorte alert a uvidíte graf metriky alebo riadok logu, host a históriu alertu.
2. Kliknite na **Potvrdiť**, aby kolegovia vedeli, že sa mu už niekto venuje.
3. Odstráňte problém. Ak to potrvá dlhšie, použite **Stlmiť** na hodinu alebo do rána, aby vás notifikácie nerušili.

> **Dôležité.** Stlmenie sa týka iba notifikácií. V rozhraní zostane alert aktívny, kým problém nezmizne.

## Hotové pravidlá

Každá organizácia začína s deviatimi pravidlami: host mlčí, disk je zaplnený na viac ako 90 %, disk alebo pole má poruchu, kontajneru dochádza pamäť, kontajner sa stále reštartuje, healthcheck zlyháva, program neposkytuje metriky, [adresa](checks) neodpovedá, certifikát čoskoro vyprší. Každé môžete zmeniť, vypnúť alebo vymazať. Kým nemáte žiadny kanál, alerty vidíte iba v Kazami.

Organizácia vytvorená v staršej verzii nemusí mať pravidlo o diskoch. Pridajte ho sami: v novom pravidle vyberte šablónu **Stav diskov**.

Na konci zoznamu sú kontroly samotného hubu: miesto na jeho disku, úložiská dát, kanály, ktoré nedoručujú, a pravidlá s chybami. Vypnúť sa nedajú, dajú sa však stlmiť.

## Pravidlá

**Alerty → Pravidlá → Nové pravidlo**. Vyberte metriku a prah alebo napíšte výraz PromQL. Potom nastavte:

- **Ktoré dáta kontrolovať** – celej organizácie alebo jedného projektu. Pravidlá projektu môžu meniť aj jeho správcovia;
- **Závažnosť** – Kritické, Varovanie alebo Info;
- **A trvá to aspoň** – ako dlho musí podmienka platiť, aby sa alert spustil;
- **Text notifikácie** – môžete v ňom použiť `{{host}}`, `{{value}}` a ktorýkoľvek ďalší štítok.

Editor hneď ukáže, či by sa pravidlo na dátach z posledných hodín spustilo.

## Alerty z logov

V novom pravidle zvoľte **Čo kontrolovať → Slová v logoch** a pridajte slová alebo frázy. Alert sa spustí, keď do logov príde riadok aspoň s jednou z nich. Na veľkosti písmen nezáleží.

| Napíšete | Nájde |
| --- | --- |
| `connection reset` | Riadky s touto frázou |
| `5**` | 500, 502, 503 a ďalšie trojciferné čísla, ktoré sa začínajú na 5, ale nie 5432 ani 512ms |
| `user * not found` | Ľubovoľné slovo na mieste samostatnej hviezdičky |

- **Okrem riadkov, ktoré obsahujú** – slová, pre ktoré sa riadok nepočíta.
- **Koľko riadkov je už alert** a **Za aký čas** – napríklad 10 riadkov za 5 minút, ak jedna chyba ešte nie je problém.
- **Úroveň**, **Kontajnery a služby**, **Hosty** – kde hľadať. Bez výberu sa hľadá všade.

Riadky každého kontajnera a každej služby sa počítajú zvlášť a každý má vlastný alert. Uzavrie sa sám, keď je za zvolený čas riadkov menej, než určuje prah. Pravidlo vidí iba nové riadky a vedľa neho uvidíte, čo by našlo za posledné hodiny.

V notifikácii je samotný riadok a odkaz: otvorí logy na tomto mieste aj s okolitými riadkami.

> **Dôležité.** Riadok logu sa do kanála posiela tak, ako je. Ak vo vašich logoch môžu byť heslá alebo osobné údaje, vyberajte slová aj kanály opatrne.

### Alert z výpočtu

Keď nejde o slová, ale o číslo, zvoľte **Čo kontrolovať → Výpočet** a napíšte dopyt s jednou funkciou, rovnako ako v sekcii **Logy**:

```text
level:error | count by name
name:api | p95(duration_ms) by path
```

Hub výpočet opakuje každých 30 sekúnd za zvolený čas, napríklad za posledných 5 minút, a porovnáva ho s prahom. S `by` má každá skupina vlastný alert. Hodnoty s jednotkami ako `1.5s` a `2KB` sa porovnávajú v sekundách a bajtoch: pre „dlhšie ako 200 ms“ je prah 0.2. Čísla bez jednotiek, napríklad `duration_ms=200`, sa porovnávajú tak, ako sú: prah je 200. Odkaz v notifikácii otvorí tento výpočet za ten istý čas.

## Notifikácie

Na karte **Notifikácie** v sekcii **Alerty** určíte, kam alerty idú a kto ich dostane.

- **Kanály** – Telegram, Slack, Discord, Microsoft Teams, Mattermost, Matrix, ntfy, Gotify, Pushover, e-mail, webhook, PagerDuty a incident.io. Každý má vlastný jazyk správ. Tlačidlo **Test** pošle skúšobnú správu.
- **Smerovania** určujú, ktorý alert pôjde do ktorého kanála: napríklad kritické z Production na Telegram tým, ktorí majú pohotovosť, ostatné do spoločného Slacku. Alert prechádza zoznamom zhora nadol a použije sa prvé smerovanie, ktorému vyhovuje. Ak nevyhovuje žiadnemu, použije sa **Predvolené**.
- **Log** – čo sa kam a kedy odoslalo za posledných 30 dní.

> **Dôležité.** Do nového kanála nič nepríde, kým ho nepridáte aspoň do jedného smerovania.

Podobné alerty prídu v jednej správe. Kým je alert aktívny a nikto ho nepotvrdil, smerovanie posiela pripomienky.

Ak kanál neodpovedá, hub to skúša ešte 40 minút. Kanál, ktorý zlyháva, vidíte v časti **Notifikácie** a vznikne z neho aj samostatný alert.

### Telegram

1. Vytvorte bota cez @BotFather a skopírujte jeho token.
2. Pridajte bota do skupiny alebo ho urobte správcom kanála.
3. V notifikačnom kanáli zadajte token a chat: `@channel_name` alebo číslo ako `-1001234567890`.

### Ďalšie služby na správy

| Kanál | Čo potrebujete |
| --- | --- |
| Slack, Discord, Mattermost | Adresu prichádzajúceho webhooku z nastavení kanála |
| Microsoft Teams | Adresu z Workflows: šablóna „Send webhook alerts to a channel“ |
| Matrix | Adresu servera, ID miestnosti ako `!abc:example.com` a token bota. Bota najprv pozvite do miestnosti |
| ntfy | Adresu servera a tému. Na verejnom ntfy.sh si tému prečíta každý, kto pozná jej názov, preto zvoľte dlhý |
| Gotify | Adresu servera a token aplikácie |
| Pushover | Kľúč používateľa alebo skupiny a token aplikácie |

V ntfy, Gotify a Pushoveri majú kritické alerty vysokú prioritu.

### Webhook

Pre každý alert pošle hub `POST` s JSON. Ak je nastavený podpisový kľúč, v hlavičke `X-Kazami-Signature` je `t=<time>,v1=<signature>`: HMAC-SHA256 reťazca `<time>.<body>`. Pri alertoch z logov je v `alert.line` samotný riadok, jeho čas a zdroj.

### Keď prestane fungovať samotný hub

Všetky alerty posiela hub, preto o vlastnom výpadku dať vedieť nemôže. Urobí to agent na inom serveri, stačí jeden alebo dvaja.

Nastavíte to v sprievodcovi pridaním hosta v sekcii **Hosty**: zapnite **Keď hub prestane fungovať** a označte hotové kanály, alebo zadajte inú adresu. Kľúče kanálov sa dostanú do príkazu, preto ich môže odovzdať len ten, kto smie kanály meniť, a v protokole zmien zostane záznam. E-mail tu nefunguje: agent nemá poštový server. Ak kanál neskôr zmeníte, vytvorte príkaz znova.

Ak agent už beží, pridajte do príkazu, ktorým sa spúšťa, tieto premenné.

```bash
-e KAZAMI_WATCH_TELEGRAM_TOKEN=123456:AA... \
-e KAZAMI_WATCH_TELEGRAM_CHAT=-1001234567890 \
-e KAZAMI_WATCH_LANG=sk \
```

| Premenná | Význam |
| --- | --- |
| `KAZAMI_WATCH_TELEGRAM_TOKEN`, `KAZAMI_WATCH_TELEGRAM_CHAT` | Token bota a chat, rovnaké ako v kanáli Telegram |
| `KAZAMI_WATCH_WEBHOOK` | Adresa pre `POST` s JSON, v rovnakej podobe, akú posiela hub. Namiesto Telegramu alebo spolu s ním |
| `KAZAMI_WATCH_CHANNELS` | Kanály hubu v jednom slove, pripraví ich sprievodca |
| `KAZAMI_WATCH_AFTER` | Ako dlho musí hub mlčať, predvolene `3m` |
| `KAZAMI_WATCH_LANG` | Jazyk správ, napríklad `sk`; predvolene `en` |

Overte, že správy prichádzajú:

```bash
docker exec kazami-agent kazami-agent watch-test
```

Agent sa hubu pýta každých 20 sekúnd. Napíše raz, keď hub stíchne, a raz, keď sa vráti. Dvaja agenti pošlú dve správy, ale ak jeden stratí vlastné pripojenie, druhý hub stále vidí. Čo na serveri nastavíte ručne, tam aj zostane a hub o tom nevie.

> **Dôležité.** Agent na tom istom serveri ako hub prestane fungovať spolu s ním. V Kubernetes to nefunguje, použite agenta na serveri mimo klastra.

## Správy priamo vám

**Profil → Moje notifikácie** – e-maily, správy v Telegrame a notifikácie na obrazovke, ktoré dostávate iba vy. Predvolene sú vypnuté.

- Pri Telegrame stlačte **Prepojiť**, otvorte bota a stlačte Start. Organizácia musí mať zapnutý kanál Telegram.
- **V tomto prehliadači** – notifikácie na obrazovke, aj keď je Kazami zavreté. Zapínajú sa na každom zariadení zvlášť.
- **Iba moje projekty** vynechá alerty projektov, do ktorých tímu nepatríte.
- **Tiché hodiny** – kým trvajú, chodia iba kritické alerty, ostatné počkajú.

### V telefóne

Otvorte Kazami v telefóne a zapnite **Profil → Moje notifikácie → V tomto prehliadači**. Tlačidlo **Test** pošle skúšobnú správu. Na iPhone alebo iPade najprv stlačte **Zdieľať → Pridať na plochu** a Kazami otvorte odtiaľ: inak iOS notifikácie nedovolí. Treba iOS 16.4 alebo novší.

Ťuknutie na notifikáciu otvorí alert. Keď sa na zariadení z Kazami odhlásite, notifikácie sa na ňom vypnú.

> **Dôležité.** Hub potrebuje HTTPS s bežným certifikátom: s `--tls-self-signed` prehliadače notifikácie nezapnú. Doručujú ich služby Googlu, Applu a Mozilly, preto hub potrebuje prístup na internet. Text je zašifrovaný, prečíta ho iba vaše zariadenie.
