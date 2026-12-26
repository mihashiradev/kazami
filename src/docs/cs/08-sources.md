---
title: Zdroje dat
description: Jak připojit OpenTelemetry, Prometheus a syslog bez agenta.
---

Agent není jediný způsob, jak posílat data do Kazami. Všechno, co posílá telemetrii samo, je **zdroj**. Zdroje najdete v **Nastavení → Zdroje dat**.

![Zdroje dat v nastavení](sources.jpg)

## Způsoby připojení

| Způsob | Kdy ho použít |
| --- | --- |
| **OTLP** | OpenTelemetry Collector nebo SDK ve vaší službě posílá do hubu metriky, logy a trasování. |
| **Dotazování /metrics** | Hub nebo agent na hostiteli se dotazuje na `/metrics` programu nebo exportéru Prometheus. |
| **remote_write** | Prometheus, VictoriaMetrics nebo Grafana Alloy přeposílají metriky do Kazami. |
| **Syslog** | Síťové prvky a starší systémy posílají logy přes UDP nebo TCP. |

Stiskněte **Připojit zdroj** – průvodce ukáže adresu hubu a hotový úryvek konfigurace.

## Dotazování /metrics přes agenta

Pokud program běží na serveru s agentem, zvolte v průvodci **Dotazuje se → Agent na hostiteli**. Agent vidí kontejnery a adresy svého serveru, takže nemusíte otevírat žádný port. Když je hub nedostupný, metriky počkají na disku agenta a dorazí později.

- **Kontejner** – vyberte ho v seznamu. Port známých exportérů se vyplní sám.
- **Adresa** – pro program bez kontejneru, například `http://127.0.0.1:9100/metrics`.

Po připojení průvodce čeká na první dotaz, obvykle méně než minutu. Pokud selže, uvidíte proč a můžete to na místě opravit. Adresu a interval později změníte na stránce zdroje, na záložce **Připojení**.

Když Kazami pozná v kontejneru exportér, nabídne v sekci **Zdroje dat** jeho připojení. Bez vašeho souhlasu se Kazami na nic nedotazuje.

### Labely kontejneru

O dotazování můžete požádat přímo v Compose. Zdroj se pak sám objeví v projektu hostitele:

```yaml
services:
  worker:
    image: shop/worker
    labels:
      kazami.scrape.port: "9100"
      kazami.scrape.path: /metrics # můžete vynechat
```

V Docker Swarmu použijte `labels` samotné služby, ne `deploy.labels`. Když label odeberete, dotazování skončí.

### Labely metrik

Kazami nastavuje `host`, `job` a `instance`, u kontejnerů navíc `container` a `service`. Label `service` je název služby. Má ho i zátěž kontejnerů, logy a data OTLP, proto se hodí do grafů a pravidel. Pokud program posílá vlastní label se stejným názvem, změní se na `exported_host`, `exported_service` a podobně.

Metrika `up` je 1, když se dotaz povedl, a 0, když ne. Hlídá ji hotové pravidlo **Program neposkytuje metriky**. V dříve vytvořených organizacích ho přidáte ze šablony při vytváření pravidla.

### Co agent nesmí

- Agent se dotazuje jen na vlastní server a jeho kontejnery. Jiné adresy povoluje proměnná `KAZAMI_SCRAPE_ALLOW` přímo na serveru, z Kazami ji změnit nejde.
- Adresy s metadaty cloudů (`169.254.169.254`) jsou zakázané vždy a přesměrování agent nenásleduje.
- Odpověď může mít nejvýše 5 MB a 20 000 řad, hostitel nejvýše 200 zdrojů.
- Hub dostane jen metriky. Pokud odpověď jako metriky nevypadá, její text se nikam neposílá.

## Trasování

Trasování se posílá přes OTLP na stejné místo jako metriky a logy, zvláštní adresu nemá. Program, který už je připojený přes SDK, ho nejspíš posílá: zkontrolujte, že v jeho prostředí není `OTEL_TRACES_EXPORTER=none`. V Collectoru přidejte do `pipelines` řádek `traces`, v průvodci už je.

Z trasování hub počítá požadavky, chyby a dobu odezvy každé služby. Grafy na její stránce se proto objeví, i když program žádné metriky HTTP neposílá.

### Když je požadavků hodně

Hub ukládá všechno, co dostane. Aby disk nezaplnily úspěšné požadavky, které jsou jeden jako druhý, nechte v Collectoru jen ty užitečné. Tento příklad ponechá všechny chyby, všechny požadavky delší než sekundu a každý desátý ze zbytku:

```yaml
processors:
  tail_sampling:
    decision_wait: 10s
    policies:
      - name: errors # všechno s chybou
        type: status_code
        status_code: { status_codes: [ERROR] }
      - name: slow # delší než sekunda
        type: latency
        latency: { threshold_ms: 1000 }
      - name: rest # každý desátý ze zbytku
        type: probabilistic
        probabilistic: { sampling_percentage: 10 }

service:
  pipelines:
    traces: { receivers: [otlp], processors: [tail_sampling], exporters: [otlphttp/kazami] }
```

Potřebujete k tomu `otelcol-contrib`. Grafy požadavků se pak počítají z toho, co dorazilo. Pokud chcete počítat všechno, přidejte do Collectoru `spanmetrics`: hub použije jeho čísla místo vlastních.

Limit je 20 000 spanů za sekundu na projekt. Co je nad ním, hub zahodí a programu to oznámí.

## Co se počítá jako zdroj

- **OTLP** – každá služba (`service.name`). Když deset služeb posílá data přes jeden kolektor, uvidíte deset zdrojů a můžete je přiřadit k různým projektům.
- **remote_write** – jeden Prometheus nebo Alloy. Pokud jich jeden klíč používá víc, rozlišíte je labelem `cluster` v `external_labels`.
- **Dotazování /metrics** – jedna adresa `/metrics` nebo jeden kontejner. Několik kontejnerů jedné služby na hostiteli je jeden zdroj.
- **Syslog** – adresa nebo síť odesílatele.

## Nepřiřazené zdroje

Pokud data přicházejí ze zdroje, který nepatří do žádného projektu, najdete ho pod filtrem **Nepřiřazené**. Data se ukládají, ale alerty projektů se na nich nespustí.

Přiřaďte zdroj k projektu ze seznamu nebo z jeho stránky. Počet takových zdrojů vidíte v levém menu u položky **Nastavení**.

> **Důležité.** Do projektu půjdou jen nová data. Co přišlo dřív, zůstane na úrovni organizace.

## Pozastavení, zahazování a filtry

- **Pozastavit** – hub data zdroje dočasně neukládá.
- **Zahazovat** – zdroj zmizí ze seznamu a jeho data se zahazují. Vrátit ho můžete dole pod seznamem zdrojů.
- **Filtry** na stránce zdroje zahodí nepotřebná data ještě před uložením: metriky podle názvu (`go_*`) nebo label ze všech metrik. Pomůže to u labelu, kvůli kterému má metrika tisíce řad.

## Syslog

Syslog neumí předat klíč, hub proto pozná odesílatele podle IP adresy. Zadejte v průvodci adresy nebo sítě, například `10.0.4.12` nebo `10.0.5.0/24`.

Z řádků z jiných adres vzniknou neznámé zdroje první organizace hubu. Vypnout to můžete dole ve **Zdrojích**.

Hub naslouchá na portu 514 přes UDP a TCP. Pokud běží v Dockeru, port publikujte: `-p 514:514/udp -p 514:514/tcp`.

## Klíče pro příjem dat

Každý agent a zdroj posílá data s klíčem. Klíče vytváříte ve **Zdrojích** na záložce **Klíče** nebo v průvodci přidáním hostitele.

- Klíč může patřit projektu – všechno, co s ním přijde, jde pak rovnou do tohoto projektu.
- Tlačítkem **Zneplatnit** klíč zrušíte a zdroje, které ho používají, přestanou posílat data. Udělejte to, pokud mohl uniknout.

> **Tip.** Celý klíč se zobrazí jen jednou, při vytvoření. Uložte si ho mezi tajné údaje CI nebo do správce hesel.
