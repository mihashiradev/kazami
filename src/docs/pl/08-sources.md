---
title: Źródła danych
description: Jak podłączyć OpenTelemetry, Prometheusa i syslog bez agenta.
---

Agent to nie jedyny sposób na wysyłanie danych do Kazami. Wszystko, co samo wysyła telemetrię, to **źródło**. Źródła znajdziesz w **Ustawienia → Źródła danych**.

![Źródła danych w ustawieniach](sources.jpg)

## Sposoby podłączenia

| Sposób | Kiedy go użyć |
| --- | --- |
| **OTLP** | OpenTelemetry Collector lub SDK w Twojej usłudze wysyła do huba metryki, logi i ślady. |
| **Prometheus scrape** | Hub lub agent na hoście odpytuje `/metrics` programu lub eksportera. |
| **remote_write** | Prometheus, VictoriaMetrics lub Grafana Alloy przekazują metryki do Kazami. |
| **Syslog** | Sprzęt sieciowy i starsze systemy wysyłają logi przez UDP lub TCP. |

Kliknij **Podłącz** — kreator pokaże adres huba i gotowy fragment konfiguracji.

## Odpytywanie /metrics przez agenta

Jeśli program działa na serwerze z agentem, wybierz w kreatorze **Kto odpytuje → Agent na hoście**. Agent widzi kontenery i adresy swojego serwera, więc nie trzeba otwierać żadnego portu. Gdy hub jest niedostępny, metryki czekają na dysku agenta i docierają później.

- **Kontener** — wybierz go z listy. Port znanych eksporterów wpisze się sam.
- **Adres** — dla programu bez kontenera, na przykład `http://127.0.0.1:9100/metrics`.

Po podłączeniu kreator czeka na pierwsze odpytanie, zwykle niecałą minutę. Jeśli się nie uda, zobaczysz przyczynę i poprawisz ją na miejscu. Adres i interwał zmienisz później na stronie źródła, na karcie **Połączenie**.

Jeśli Kazami rozpozna w kontenerze eksporter, zaproponuje jego podłączenie w **Źródłach danych**. Bez Twojej zgody nic nie jest odpytywane.

### Etykiety kontenera

Możesz to włączyć od razu w Compose. Źródło samo pojawi się wtedy w projekcie hosta:

```yaml
services:
  worker:
    image: shop/worker
    labels:
      kazami.scrape.port: "9100"
      kazami.scrape.path: /metrics # można pominąć
```

W Docker Swarm użyj `labels` samej usługi, nie `deploy.labels`. Usuń etykietę, a odpytywanie się zatrzyma.

### Etykiety metryk

Kazami dodaje `host`, `job` i `instance`, a dla kontenerów także `container` i `service`. Etykieta `service` to nazwa usługi. Mają ją też obciążenie kontenerów, logi i dane OTLP, więc przydaje się w wykresach i regułach. Jeśli program wysyła własną etykietę o takiej nazwie, zmieni się ona na `exported_host`, `exported_service` i tak dalej.

Metryka `up` ma wartość 1, jeśli odpytanie się udało, i 0, jeśli nie. Pilnuje jej gotowa reguła **Program nie udostępnia metryk**. W organizacjach utworzonych wcześniej dodaj ją z szablonu podczas tworzenia reguły.

### Czego agent nie może

- Agent odpytuje tylko własny serwer i jego kontenery. Na inne adresy pozwala zmienna `KAZAMI_SCRAPE_ALLOW` na samym serwerze, z Kazami nie da się jej zmienić.
- Adresy metadanych w chmurach (`169.254.169.254`) są zawsze zamknięte, a za przekierowaniami agent nie podąża.
- Odpowiedź może mieć najwyżej 5 MB i 20 000 serii, a host najwyżej 200 źródeł.
- Do huba trafiają tylko metryki. Jeśli odpowiedź nie wygląda jak metryki, jej treść nigdzie nie jest wysyłana.

## Ślady

Ślady trafiają w to samo miejsce co metryki i logi z OTLP, nie ma dla nich osobnego adresu. Program już podłączony przez SDK najpewniej je wysyła: sprawdź, czy w jego środowisku nie ma `OTEL_TRACES_EXPORTER=none`. W Collectorze dodaj linię `traces` do `pipelines`, kreator już ją ma.

Ze śladów każdej usługi hub liczy żądania, błędy i czas odpowiedzi. Dlatego wykresy na jej stronie pojawią się, nawet jeśli program nie wysyła metryk HTTP.

### Jeśli żądań jest bardzo dużo

Hub zapisuje wszystko, co dostanie. Aby nie zapełniać dysku udanymi żądaniami, które niczym się nie różnią, zostaw w Collectorze tylko te przydatne. Ten przykład zachowuje wszystkie błędy, wszystkie żądania dłuższe niż sekunda i co dziesiąte z pozostałych:

```yaml
processors:
  tail_sampling:
    decision_wait: 10s
    policies:
      - name: errors # wszystko z błędem
        type: status_code
        status_code: { status_codes: [ERROR] }
      - name: slow # dłuższe niż sekunda
        type: latency
        latency: { threshold_ms: 1000 }
      - name: rest # co dziesiąte z pozostałych
        type: probabilistic
        probabilistic: { sampling_percentage: 10 }

service:
  pipelines:
    traces: { receivers: [otlp], processors: [tail_sampling], exporters: [otlphttp/kazami] }
```

Potrzebny jest `otelcol-contrib`. Wykresy żądań są wtedy liczone z tego, co dotarło. Aby liczyć wszystko, dodaj do Collectora `spanmetrics`: hub weźmie jego liczby zamiast własnych.

Limit to 20 000 spanów na sekundę na projekt. Nadmiar hub odrzuca i informuje o tym program.

## Co jest jednym źródłem

- **OTLP** — każda usługa (`service.name`). Jeśli dziesięć usług wysyła dane przez jeden kolektor, zobaczysz dziesięć źródeł i przypiszesz je do różnych projektów.
- **remote_write** — jeden Prometheus lub Alloy. Jeśli kilka używa wspólnego klucza, dodaj do `external_labels` etykietę `cluster`, aby je rozróżnić.
- **Prometheus scrape** — jeden adres `/metrics` lub jeden kontener. Kilka kontenerów jednej usługi na hoście to jedno źródło.
- **Syslog** — adres lub sieć nadawcy.

## Nieznane źródła

Jeśli dane przychodzą ze źródła, które nie jest przypisane do projektu, trafia ono do **Nieprzypisanych**. Dane są zapisywane, ale nie wyzwolą się na nich alerty projektów.

Przypisz źródło do projektu z listy albo na jego stronie. Liczbę nieprzypisanych źródeł widać w menu po lewej obok **Ustawień**.

> **Ważne.** Do projektu trafią tylko nowe dane. To, co przyszło wcześniej, zostaje na poziomie organizacji.

## Wstrzymywanie, odrzucanie i filtry

- **Wstrzymaj** — hub przez pewien czas nie zapisuje danych źródła.
- **Nie przyjmuj** — źródło znika z listy, a jego dane są odrzucane. Możesz je przywrócić na dole listy źródeł.
- **Filtry** na stronie źródła odrzucają jeszcze przed zapisem to, co zbędne: metryki według nazwy (`go_*`) lub jedną etykietę ze wszystkich metryk. Pomaga to, gdy przez jedną etykietę metryka ma tysiące serii.

## Syslog

Syslog nie może przekazać klucza, więc hub rozpoznaje nadawcę po adresie IP. Podaj w kreatorze adresy lub sieci, na przykład `10.0.4.12` lub `10.0.5.0/24`.

Wiersze z innych adresów stają się nieznanymi źródłami pierwszej organizacji huba. Możesz to wyłączyć na dole sekcji **Źródła**.

Hub nasłuchuje na porcie 514 przez UDP i TCP. Jeśli działa w Dockerze, opublikuj port: `-p 514:514/udp -p 514:514/tcp`.

## Klucze ingest

Każdy agent i każde źródło wysyła dane z kluczem. Klucze tworzysz na karcie **Klucze ingest** w sekcji **Źródła** albo w kreatorze dodawania hosta.

- Klucz może należeć do projektu — wtedy wszystko, co wysłano z tym kluczem, trafia od razu do tego projektu.
- **Unieważnij** klucz, a źródła, które go używają, przestaną wysyłać dane. Zrób to, jeśli klucz mógł wyciec.

> **Wskazówka.** Cały klucz widać tylko raz, podczas tworzenia. Zapisz go w sekretach CI lub w menedżerze haseł.
