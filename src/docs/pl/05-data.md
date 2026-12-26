---
title: Metryki, logi, ślady i dashboardy
description: Gdzie szukać danych, jak filtrować logi, przyjrzeć się wolnemu żądaniu i zbudować dashboard.
---

## Metryki

Karta **Metryki** w sekcji **Dashboardy** to eksplorator wszystkich metryk, które odbiera hub. Zapytania piszesz w PromQL, języku zapytań Prometheusa. Edytor podpowiada nazwy metryk i etykiet podczas pisania.

Nie znasz PromQL? Zacznij od katalogu metryk po lewej: wybierz metrykę, a Kazami samo ułoży zapytanie. Zmienisz je też bez PromQL: przycisk **Kreator** w wierszu zapytania otwiera pola Metryka, Warunki, Funkcja i Agregacja. Pola i tekst są powiązane: zmiana w jednym miejscu od razu pojawia się w drugim. Zapytanie zbyt złożone dla kreatora pozostaje tekstem.

## Logi

**Logi** zbierają wiersze z hostów, kontenerów i źródeł OTLP.

![Wyszukiwanie w logach](logs.jpg)

- **Poziomy** — Błędy, Ostrzeżenia, Info, Debug. Zwykle najlepiej zacząć od błędów.
- **Filtry** po lewej — hosty, kontenery i źródła. Liczba obok każdego pokazuje, ile wierszy pasuje.
- **Histogram** u góry pokazuje, kiedy logów było najwięcej. Zaznacz fragment, aby zawęzić wyszukiwanie do tego czasu.
- Kliknij wiersz, a po prawej otworzą się jego pola i sąsiednie wiersze.

### Jak szukać

Wyszukiwarka szuka całych słów. Wiersz musi zawierać wszystkie słowa z zapytania.

| Zapytanie | Co znajdzie |
| --- | --- |
| `timeout db` | Wiersze z oboma słowami |
| `"connection reset"` | Dokładną frazę |
| `time*` | Słowa zaczynające się od time |
| `*eout` | Fragment słowa w dowolnym miejscu. Trwa to dłużej, więc wybierz krótszy okres |
| `-healthcheck` | Wiersze bez tego słowa |
| `host:db-01,db-02 level:error` | Filtry: `host`, `level`, `project`, `type`, `name`. Minus na początku wyklucza |
| `trace_id:4bf92f…` | Wszystkie wiersze jednego żądania |
| `status:>=500 took:>1.5s` | Wiersze, w których pole jest większe lub mniejsze: `>`, `>=`, `<`, `<=`. Rozumie `ms`, `s`, `KB`, `MB` |
| `path:=/cart` | Pole ma dokładnie tę wartość. `path:*` oznacza, że pole istnieje |
| `/time.?out/` | Wyrażenie regularne, też działa wolno |

W słowach o zwykłej pisowni wielkość liter nie ma znaczenia: `timeout`, `Timeout` i `TIMEOUT` to to samo. Słowo takie jak `PaymentError` wpisz dokładnie tak, jak jest w logu.

### Jak zliczać wiersze

Przełącznik **Zliczanie** obok wyszukiwarki pokazuje zamiast wierszy liczby: ile ich jest, kto ma ich najwięcej i jak się to zmieniało. Wybierz, co pokazać (**Pokaż**), według jakiego pola podzielić (**Podziel według**) i jaki ma być **Krok**. Możesz też wpisać to w polu wyszukiwania po znaku `|` i nacisnąć Enter:

```text
level:error | count by name
status:>=500 | top 10 path
name:api | p95(duration_ms) by path every 5m
```

| Krok zapytania | Co robi |
| --- | --- |
| `count` | Liczba wierszy. `count(field)` bierze tylko wiersze, które mają to pole |
| `uniq(field)` | Liczba różnych wartości |
| `sum`, `avg`, `min`, `max` | Suma, średnia, minimum i maksimum liczb z pola |
| `p50` … `p99` | Percentyle: `p95(duration)` to wartość, której nie przekracza 95% wierszy |
| `by field, field` | Dzieli według pól, najwyżej czterech naraz |
| `every 5m` | Pokazuje zmiany w czasie: `30s`, `5m`, `1h`, `1d` lub `auto` |
| `top 10 field` | Dziesięć najczęstszych wartości |
| `sort by count asc`, `limit 20` | Kolejność i liczba wierszy wyniku |

Wynikiem jest liczba, słupki, tabela lub linie w czasie. Kliknij wiersz tabeli lub słupek, aby otworzyć same logi z tym warunkiem.

Zliczanie wszystkich logów z długiego okresu trwa do pół minuty. Filtr według kontenera, hosta lub poziomu przyspiesza je wielokrotnie.

### Co zrobić z wynikiem zliczania

Przycisk **Zapisz** obok wyszukiwarki zamienia zapytanie w coś, co działa bez Ciebie:

- **Zapytanie** otworzysz z listy **Zapisane** razem z jego filtrami. Widzisz je tylko Ty, osoby z projektu albo cała organizacja.
- **Widget na dashboard** to samo zliczanie obok Twoich wykresów. Obejmuje okres wybrany na dashboardzie.
- **Alert** powie, że liczba przekroczyła próg: „p95 powyżej 2 sekund”, „ponad 100 błędów w ciągu 5 minut”.
- **Metryka** sprawia, że hub zlicza nowe wiersze na bieżąco i zapisuje liczby jako zwykłą metrykę projektu.

Metryka żyje dłużej niż same logi, a jej wykres otwiera się od razu nawet dla miesiąca. Liczba wierszy i suma stają się licznikiem: przyrost pokazuje `increase(log_errors_total[5m])`. Pozostałe funkcje dają jedną wartość na minutę. Metryka zaczyna się w chwili utworzenia, stare wiersze do niej nie trafiają. Projekt może mieć najwyżej 20 takich metryk, każda do 1000 serii: nie dziel według pól w rodzaju `request_id`. Tworzenie metryk wymaga uprawnienia do zmiany metryk i logów.

Ikona pobierania nad wynikiem zapisuje go jako CSV lub JSON.

### Pola w wierszach

Pola z JSON-a i par `key=value` Kazami odczytuje samo. Możesz od razu według nich szukać i zliczać, także w starych wierszach. W szczegółach wiersza są wszystkie pola: lejek zostawia wiersze z tą samą wartością, znak sumy zlicza wiersze według tego pola.

Jeśli wiersz to zwykły tekst, wystarczy raz wskazać, co gdzie jest:

1. Otwórz wiersz i kliknij **Pola z wiersza**.
2. Kliknij słowo lub zaznacz myszą fragment wiersza i nadaj mu nazwę: `ip`, `path`, `status`.
3. Sprawdź tabelę niżej: pokazuje, co znajdzie się w sąsiednich wierszach. Zapisz.

Powstanie wzorzec w rodzaju `<ip> - "<method> <path>" <status>`. Działa dla wszystkich wierszy tego kontenera, pliku lub usługi w projekcie. Dla zwykłych wierszy nginx, Postgresa i MySQL jest gotowy wzorzec: Kazami zaproponuje go w tym samym oknie. Tworzenie wzorców wymaga uprawnienia do zmiany metryk i logów.

### Jakie logi są zbierane

Agent wysyła logi kontenerów i dziennik systemowy serwera od chwili podłączenia. Jedno i drugie można wyłączyć na stronie hosta: **Logi → Skonfiguruj**. Tam też wybiera się [pliki z logami](hosts#logi-z-plików). Etykieta `kazami.logs=false` pomija pojedynczy kontener.

Programy bez agenta wysyłają logi przez OTLP z kluczem z sekcji **Źródła**.

Gdy hub ma mniej niż 1 GB wolnego miejsca na dysku, przestaje przyjmować logi i ślady, ale nadal zapisuje metryki. Agenci zachowują swoje wiersze i wyślą je, gdy znajdzie się miejsce.

> **Wskazówka.** Błędy w logach z ostatniej godziny widać od razu w Przeglądzie. Kliknij licznik, a ta sekcja otworzy się z odpowiednim filtrem.

## Ślady

**Ślad** to droga jednego żądania przez Twoje programy. Składa się z kroków zwanych **spanami**: przyjąć żądanie, zapytać bazę, wywołać inną usługę. Ślad pokazuje, który krok był wolny lub zakończył się błędem.

Ślady przychodzą z programów z OpenTelemetry; jak je podłączyć, opisuje artykuł [Źródła danych](sources#ślady). Jeśli ślady są na hubie wyłączone, tej sekcji nie ma w menu.

### Jak znaleźć żądanie

Mapa u góry pokazuje żądania w czasie: im wyżej kratka, tym dłużej trwały, im ciemniejsza, tym jest ich więcej, a czerwone są z błędami. Zaznacz fragment mapy, a na liście zostaną tylko żądania z tego czasu i o tym czasie trwania.

- **Żądania** to tylko początek pracy w każdym programie. **Wszystkie spany** dodają kroki wewnątrz: zapytania do bazy, wywołania innych usług.
- **Najwolniejsze** ustawia najdłuższe na początku.
- **Operacje** to podsumowanie: ile razy każda się wykonała, udział błędów i czas odpowiedzi.

| Wyszukiwanie | Co znajdzie |
| --- | --- |
| `orders` | Operacje z tym słowem w nazwie |
| `http.route:/cart` | Wartość atrybutu. `*` na końcu to dowolny dalszy ciąg, `db.query.text:*` oznacza, że atrybut istnieje |
| `duration:>500ms` | Spany dłuższe niż pół sekundy |
| `http.response.status_code:>=500` | Odpowiedzi z kodem 500 i wyższym |
| `status:error -service:auth` | Z błędem, ale nie w usłudze auth |

### Jak czytać ślad

Każdy wiersz to krok, a pasek pokazuje, kiedy się zaczął i ile trwał. Kroki wewnątrz innego kroku są przesunięte w prawo, kolor oznacza usługę. Pasek **Praca własna** mówi, na co zszedł czas: oczekiwanie na inne usługi się do niego nie wlicza.

Kliknij krok, aby zobaczyć błąd, treść zapytania do bazy i wszystkie atrybuty. Przycisk **Przejdź do błędu** prowadzi do pierwszego kroku, który zawiódł. Zaznacz fragment skali u góry, aby przybliżyć część żądania.

Jeśli żądanie przeszło przez projekt, do którego nie masz dostępu, jego kroki nie są widoczne, a w tym miejscu jest znacznik.

### Ze śladu do logów i z powrotem

Pod krokami są wiersze logów tego żądania, jeśli program zapisuje w nich `trace_id`. OpenTelemetry robi to automatycznie, gdy logi też przez nie przechodzą. W sekcji **Logi** taki wiersz ma przycisk **Ślad**.

Na stronie usługi zaznacz fragment wykresu i kliknij **Ślady**, aby otworzyć żądania z tego czasu.

## Dashboardy

Dashboard to Twoja własna strona z wykresami do konkretnego zadania: „Postgres na db-01”, „Sprzedaż na produkcji”.

1. **Dashboardy → Nowy dashboard**, potem podaj nazwę i tagi.
2. **Dodaj widget**: wykres, liczba, wskaźnik, paski, tabela, logi lub tekst.
3. Wybierz dla widgetu gotową metrykę, napisz zapytanie PromQL albo zliczaj wiersze logów. Podpisy i jednostki ustawią się same.

Gwiazdka dodaje dashboard do **Ulubionych** — pojawi się wtedy w menu po lewej.

### Gotowe dashboardy

Każda organizacja ma od początku trzy dashboardy oparte na danych agentów: **Wszystkie hosty**, **Host** i **Kontenery**. Możesz je zmieniać i usuwać, usunięte nie wracają. W kreatorze pierwszej konfiguracji i w formularzu nowej organizacji można z nich zrezygnować.

### Sekcje

Widget **Nagłówek** to nazwa sekcji na całą szerokość, a pod nią są pozostałe widgety. Przydaje się, gdy widgetów jest dużo.

### Wybór hosta nad dashboardem

W oknie **Właściwości i zmienne** dodaj zmienną, na przykład **Host**. Nad dashboardem pojawi się lista, a zapytania widgetów używają jej jako `host=~"$host"`, zliczanie w logach jako `host:$host`. Wybrana wartość trafia do adresu strony, więc link możesz wysłać komuś z zespołu.

Wybierać można też według dowolnej innej etykiety. Wybierz **Wartości etykiety**, wpisz etykietę, na przykład `instance`, i metrykę, w której jej szukać: `node_uname_info`. W warunkach metryki można używać zmiennych położonych wyżej: `node_uname_info{job="$job"}` zaproponuje tylko maszyny z wybranego `job`.

Zawsze są też dwie dodatkowe zmienne: `$window` to odpowiednie okno dla `rate`, a `$range` to cały okres na ekranie.

### Kto widzi dashboard

Dashboard bez projektu widzi każdy, kto ma w organizacji dostęp do dashboardów. Jeśli ma ustawiony **Projekt**, widzą go tylko osoby z dostępem do tego projektu. Dane w widgetach są zawsze ograniczone uprawnieniami osoby, która patrzy, więc na tym samym dashboardzie dwie osoby mogą widzieć różne hosty.

### Przenoszenie dashboardu na inny hub

**Pobierz plik** w menu dashboardu zapisuje go jako JSON, a **Pobierz wszystkie** na liście zapisuje wszystkie dashboardy, które widzisz. W pliku nie ma autorów ani danych, tylko budowa dashboardu.

**Importuj** na liście dashboardów przyjmuje taki plik. Możesz go też upuścić na stronę albo wkleić jego treść. Zanim cokolwiek się zapisze, zobaczysz, jak dashboard wygląda na Twoich danych i czego tutaj brakuje:

- **Projekt, host, kontener, usługa lub źródło logów.** Wybierz własne, pokaż wszystkie albo zostaw nazwę z pliku: widget zacznie działać, gdy taki host się pojawi.
- **Metryka bez danych.** Widget zostanie i pokaże ją, gdy tylko dotrą dane.
- **Typ widgetu lub pole, którego ta wersja nie zna.** Plik zostanie odrzucony, a Ty zobaczysz dlaczego. Zwykle pomaga aktualizacja huba.

Jeśli dashboard o tej nazwie już istnieje, możesz go zastąpić. Jego projekt i obecność w ulubionych się nie zmienią, a dziennik audytu pokaże, co się zmieniło.

### Przenoszenie dashboardu z Grafany

**Importuj** rozpoznaje też pliki z Grafany, w starszym i w nowym formacie. Wyeksportuj dashboard z Grafany jako JSON albo weź plik z grafana.com. Sam hub nigdy nie łączy się z grafana.com.

Zanim cokolwiek się zapisze, zobaczysz, co stało się z każdym panelem: został przeniesiony w całości, częściowo albo pominięty, i dlaczego.

| W Grafanie | W Kazami |
| --- | --- |
| Time series, Graph | Wykres |
| Stat, Gauge, Bar gauge, Pie chart, Table | Liczba, wskaźnik, paski, pierścień, tabela |
| State timeline, Status history | Siatka statusów |
| Text | Tekst bez HTML |
| Wiersze i karty | Nagłówki |
| Zmienne z `label_values` i `query_result` | Zmienne **Wartości etykiety** |
| `$__rate_interval`, `$__interval`, `$__range` | `$window` i `$range` |

- **Nie są przenoszone:** panele z Loki, SQL i innych źródeł, mapy ciepła, wtyczki, transformacje, powtarzane panele, adnotacje i alerty.
- **Na liście nad dashboardem** wybierasz jedną wartość albo wszystkie, nie kilka.
- **Więcej niż 60 widgetów** nie mieści się na jednym dashboardzie, dlatego duży zostanie podzielony na kilka według własnych sekcji.
- **Metryki.** Dashboard pokazuje to, co jest w Kazami. Na przykład dashboard dla `node_exporter` potrzebuje metryk `node_*`, a agent Kazami zapisuje `host_*`. Jeszcze przed zapisaniem zobaczysz, których metryk brakuje i co je wysyła. Podłączysz je w **Ustawienia → Źródła danych**.

### Dashboardy w Git

To samo potrafi API. Utwórz w **Ustawienia → Tokeny API** token z uprawnieniem do zmiany dashboardów.

```bash
API=https://kazami.example.com/api/v1/orgs/acme/dashboards
AUTH='Authorization: Bearer kz_api_…'

# Pobierz
curl -s -H "$AUTH" $API/export > dashboards.json

# Zobacz, co by się stało: nic się nie zapisuje
jq '{file: ., dryRun: true}' dashboards.json |
  curl -s -H "$AUTH" -H 'Content-Type: application/json' -d @- $API/import > plan.json

# Zastąp istniejące i dodaj pozostałe
jq --slurpfile plan plan.json '{file: ., to: [$plan[0].dashboards[].same | if . then {replace: .id, version} else {} end]}' dashboards.json |
  curl -s -H "$AUTH" -H 'Content-Type: application/json' -d @- $API/import
```

W odpowiedzi na uruchomienie próbne `missing` to nazwy, których tutaj brakuje, a `known` — te, z których można wybierać. Zamiany wpisz do `names`: `{"host": {"db-01": "pg-1"}}` albo `"all"`, aby pokazywać wszystko.

### Gdy dashboard edytują dwie osoby

Zmiany zapisują się od razu. Jeśli ktoś zmienił dashboard przed Tobą, Twoja ostatnia zmiana się nie zapisze: Kazami pokaże najnowszą wersję i o tym powie. Wprowadź zmianę jeszcze raz.

## Wyszukiwanie w całym Kazami

<kbd>Ctrl</kbd> <kbd>K</kbd> (na Macu <kbd>⌘</kbd> <kbd>K</kbd>) znajduje hosty, usługi, kontenery, alerty, dashboardy, źródła, projekty, osoby, sekcje ustawień i artykuły pomocy. Szukaj po fragmencie nazwy, adresie IP, obrazie kontenera lub tagu. W wynikach jest tylko to, do czego masz dostęp.
