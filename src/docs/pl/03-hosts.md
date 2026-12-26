---
title: Hosty, usługi i kontenery
description: Jak dodać serwer i gdzie znaleźć jego wykresy, programy, kontenery i logi.
---

## Lista hostów

Sekcja **Hosty** pokazuje wszystkie maszyny, na których działa agent. U góry widać, ile hostów jest online, a ile offline.

![Lista hostów w widoku kart](hosts.jpg)

- **Karty**, **Tabela** lub **Mapa** — trzy widoki tej samej listy. Na mapie każdy host to kafelek w kolorze zależnym od wybranej metryki.
- Filtry: według projektu, **Wymagają uwagi**, **Offline**. Wyszukiwarka sprawdza nazwę, system, IP i tagi.
- Host wymaga uwagi, jeśli milczy albo któryś z jego kontenerów ma problem.

Lista odświeża się sama: awarię kontenera widać po paru sekundach. Host jest **offline**, gdy jego agent od 90 sekund niczego nie przysłał.

## Dodawanie hosta

Kliknij **Dodaj host** — otworzy się kreator z czterema krokami.

1. **Sposób.** `docker run` — jedno polecenie na serwerze. **Docker Compose** — usługa do Twojego pliku compose. **Własne źródło OTLP** — jeśli masz już OpenTelemetry Collector lub SDK.
2. **Parametry.** Nazwa hosta (zwykle taka sama jak hostname) i projekt.
3. **Instalacja.** Skopiuj polecenie i wykonaj je na serwerze. Klucz ingest jest już wpisany.
4. **Weryfikacja.** Kazami czeka na pierwsze dane od agenta i daje znać, gdy host się pojawi.

![Kreator dodawania hosta](add-host.jpg)

> **Ważne.** Aby widzieć kontenery, agent potrzebuje dostępu do gniazda Dockera. Jeśli na hoście nie ma kontenerów, nie musisz dawać tego dostępu: metryki systemu i tak będą przychodzić.

### Co robi agent

- **Tylko odczytuje.** Dyski serwera są mu podłączone bez prawa zapisu, a Dockera jedynie odpytuje. Uruchamia i zatrzymuje kontenery tylko wtedy, gdy [na to zezwolisz](#sterowanie-kontenerami) na samym serwerze.
- **Nie przyjmuje połączeń z zewnątrz.** Agent sam wysyła dane do huba, więc na serwerze nie trzeba otwierać żadnych portów.
- **Zachowuje dane, gdy nie ma łączności.** Dopóki hub jest niedostępny, agent zapisuje dane na dysku (do 256 MB), a po powrocie łączności je wysyła. Do tego służy wolumen `kazami-agent` w poleceniu, więc go nie usuwaj.

Dysk podłączony już po starcie agenta pojawi się na wykresach po `docker restart kazami-agent`.

### Ustawienia agenta

To zmienne środowiskowe w poleceniu. Wymagane są tylko dwie pierwsze.

| Zmienna | Znaczenie |
| --- | --- |
| `KAZAMI_HUB` | Adres huba |
| `KAZAMI_TOKEN` | Klucz z kreatora |
| `KAZAMI_HOSTNAME` | Nazwa hosta w Kazami; bez niej — hostname serwera |
| `KAZAMI_TAGS` | Tagi rozdzielone przecinkami, najwyżej osiem |
| `KAZAMI_PROJECT` | Krótka nazwa projektu, jeśli klucz go nie wskazuje |
| `KAZAMI_BUFFER_MB` | Ile miejsca na dysku można zająć, gdy hub jest niedostępny, domyślnie 256 |
| `KAZAMI_CA_FILE` | Plik z certyfikatem własnego urzędu, jeśli hub z niego korzysta |
| `KAZAMI_HUB_PIN` | Odcisk klucza huba, który sam podpisał swój certyfikat |
| `KAZAMI_ACTIONS` | `true` pozwala uruchamiać, zatrzymywać i restartować kontenery na tym serwerze, patrz niżej |
| `KAZAMI_DOCKER_SOCKET` | Gdzie szukać Dockera lub Podmana, domyślnie `/var/run/docker.sock` |
| `KAZAMI_SCRAPE_ALLOW` | Co jeszcze agent może odpytywać, na przykład `10.0.5.0/24,10.0.7.3`. Domyślnie tylko własny serwer. `off` całkiem zabrania odpytywania |
| `KAZAMI_LOGS_ALLOW` | Inne katalogi, w których agent może czytać pliki z logami, na przykład `/srv/shop/logs,/opt/app/logs`. Domyślnie tylko `/var/log`. `off` całkiem zabrania czytania plików |
| `KAZAMI_CHECKS_ALLOW` | W jakich innych sieciach prywatnych agent może [sprawdzać adresy](checks#kto-sprawdza), na przykład `10.0.5.0/24`. `off` całkiem zabrania kontroli |
| `KAZAMI_PROCESSES` | Co zbierać o [procesach](#procesy): `on` — nazwy programów, tak jest domyślnie; `args` — także argumenty; `off` — nic |
| `KAZAMI_SMART` | `true` włącza sprawdzanie kondycji dysków. Wymaga szerszych uprawnień, patrz niżej |
| `KAZAMI_WATCH_…` | Kogo ten agent powiadomi, [że przestał działać sam hub](alerts#gdy-przestanie-działać-sam-hub) |
| `KAZAMI_HUB_CONNECT` | Dokąd się łączyć zamiast pod adres huba, na przykład `127.0.0.1:443` dla agenta działającego obok huba |

### Serwer bez Dockera

Agent to jeden program, więc może działać także jako usługa systemd. Umieść `kazami-agent` w `/usr/local/bin`, gotowy plik usługi `kazami-agent.service` w `/etc/systemd/system`, a adres huba i klucz wpisz do `/etc/kazami-agent.env`. Potem wykonaj `systemctl enable --now kazami-agent`.

### Podman

Kontenery Podmana 4 i nowszych agent widzi tak samo jak kontenery Dockera. Najpierw włącz na serwerze gniazdo Podmana i uruchamianie kontenerów po restarcie maszyny:

```bash
sudo systemctl enable --now podman.socket podman-restart
```

Potem weź polecenie z kreatora, zamień `docker run` na `sudo podman run`, a linie z `--restart` i `docker.sock` na te:

```bash
  --restart always \
  --security-opt label=disable \
  -v /run/podman/podman.sock:/var/run/docker.sock:ro \
```

Linia `label=disable` jest potrzebna tam, gdzie działa SELinux: bez niej agent nie dostanie się do gniazda. Jeśli agent działa jako usługa systemd, wystarczy `KAZAMI_DOCKER_SOCKET=/run/podman/podman.sock` w `/etc/kazami-agent.env`.

**Kontenery zwykłego użytkownika.** Każdy użytkownik ma własnego Podmana, a agent zagląda tylko do jednego. Wykonaj jako ten użytkownik `systemctl --user enable --now podman.socket`, podłącz gniazdo `/run/user/1000/podman/podman.sock` (zamiast 1000 wpisz numer użytkownika) i dodaj do polecenia `--cap-add DAC_OVERRIDE`: bez tego uprawnienia nie da się otworzyć gniazda innego użytkownika.

### Kondycja dysków

Macierze mdraid i pule ZFS agent widzi od razu: czy macierz straciła dysk i czy trwa odbudowa. Aby zapytać o kondycję sam dysk (SMART), potrzebuje szerszych uprawnień, dlatego domyślnie jest to wyłączone.

- **Nowy host** — włącz w kreatorze **Kondycja dysków (SMART)**.
- **Serwer z hubem** — uruchom instalator jeszcze raz z opcją `--smart`.
- **Agent już działa** — usuń kontener i wykonaj to samo polecenie z dodanymi liniami podanymi niżej. Klucz i wolumen zostają te same.

```bash
  --cap-add SYS_RAWIO --cap-add SYS_ADMIN \
  --device-cgroup-rule 'b 8:* r' \
  --device-cgroup-rule 'b 259:* r' \
  --device-cgroup-rule 'c 10:249 r' \
  -e KAZAMI_SMART=true \
```

W przypadku usługi systemd dodaj `KAZAMI_SMART=true` do `/etc/kazami-agent.env`, wykonaj `systemctl edit kazami-agent`, wpisz poniższe linie i zrestartuj usługę:

```ini
[Service]
CapabilityBoundingSet=CAP_SYS_RAWIO CAP_SYS_ADMIN
```

> **Ważne.** `SYS_ADMIN` to szerokie uprawnienie, bliskie uprawnieniom administratora systemu. Agent używa go tylko do odczytu, ale jeśli to dla Ciebie za dużo, zostaw SMART wyłączony: macierze i pule widać i bez niego.

Agent odpytuje dyski co 10 minut i nie budzi tych, które są uśpione. Dopóki dysk śpi, widzisz jego ostatnią odpowiedź. Razem ze SMART dostajesz też zajętość i błędy pul ZFS.

Dysków SAS i dysków za sprzętowym kontrolerem RAID nie widać. Dyski wirtualne nie podają informacji o kondycji.

### Karty graficzne

- **AMD i Intel** działają bez żadnych ustawień. W przypadku kart Intel użycie to część czasu, w której karta nie była uśpiona.
- **NVIDIA** wymaga sterownika i NVIDIA Container Toolkit. Włącz w kreatorze **Karta graficzna NVIDIA** albo dodaj do polecenia `--gpus all`. Usłudze systemd wystarczy sterownik z programem `nvidia-smi`.

Agent nie budzi uśpionej karty: jej użycie wynosi zero.

## Strona hosta

Otwórz host z listy, a zobaczysz wszystkie jego metryki: CPU, pamięć, dysk, sieć, Load avg i temperaturę. Jeśli serwer je ma, także karty graficzne, wentylatory i baterię. Okres wykresów wybierasz u góry strony (1 h, 6 h, 24 h, 7 d), dane odświeżają się same.

![Strona hosta: wykresy i zdarzenia](host.jpg)

Zaznacz fragment dowolnego wykresu — ten zakres czasu podświetli się na wszystkich, a przycisk **Logi z tego czasu** otworzy logi hosta dokładnie z tego okresu.

Przycisk **Przybliż** pokaże tylko ten fragment.

Wykresy są ułożone jeden pod drugim na wspólnej osi czasu: najedź na dowolny, aby zobaczyć, co w tej samej chwili działo się na pozostałych. Linia kropkowana to ta sama pora wczoraj, a dla okresów dłuższych niż doba — tydzień temu. Jeśli host milczał, ten czas jest zaznaczony na czerwono na wszystkich wykresach.

Po prawej stronie wykresów są zdarzenia hosta, kontenery, które najbardziej go obciążają, stan dysków, zbierane logi i informacje o serwerze.

### Procesy

Pod wykresami CPU i pamięci widać, które programy obciążały serwer. Zaznacz skok na wykresie, a lista pokaże, co go spowodowało, nawet jeśli było to w nocy. Bez zaznaczenia widać ostatnie pięć minut.

- **Jeden wiersz to jeden program.** Dwadzieścia procesów `php-fpm` w jednym kontenerze to jeden wiersz z liczbą 20.
- **Obok nazwy** jest link do kontenera albo jednostka systemd.
- **CPU** to średnia z wybranego czasu, 100% to jeden rdzeń. **Pamięć** to najwyższa wartość z tego czasu; to, co procesy jednego programu współdzielą, liczy się raz.
- **Tylko zauważalne procesy.** Agent wysyła dziesięć programów z największym użyciem CPU i dziesięć zajmujących najwięcej pamięci, od 1% rdzenia lub 50 MB. Jeśli programu nie ma na liście, nadal może działać na serwerze.
- **Krótkie procesy**, na przykład kroki budowania, widać jako obciążenie programu, który je uruchomił.

Taka sama lista jest na stronie kontenera, jeśli działa w nim więcej niż jeden program. Na dashboard możesz dodać gotowe metryki **CPU procesów** i **Pamięć procesów**, a Kazami AI możesz zapytać: „co obciążało db-01 o trzeciej w nocy?”.

Domyślnie agent wysyła tylko nazwy programów, bo w argumentach mogą być hasła. Jeśli argumenty są potrzebne, ustaw na samym serwerze `KAZAMI_PROCESSES=args`. Zanim agent cokolwiek wyśle, ukrywa to, co wygląda na hasło, ale wszystkich sekretów rozpoznać się nie da. `KAZAMI_PROCESSES=off` wyłącza zbieranie całkowicie. Żadnego z tych ustawień nie da się zmienić z huba.

Ile procesy czytają z dysków i ile na nich zapisują, jądro podaje tylko z uprawnieniem `SYS_PTRACE`: dodaj do polecenia agenta `--cap-add SYS_PTRACE`. To uprawnienie pozwala czytać pamięć każdego programu na serwerze, więc nie dawaj go bez potrzeby.

### Logi z plików

Program pisze logi do pliku, a nie do stdout kontenera? Agent odczyta również je.

1. Na stronie hosta kliknij **Skonfiguruj** na karcie **Logi**.
2. Wybierz plik spośród tych, które znalazł agent, albo kliknij **Dodaj plik** i wpisz pełną ścieżkę. Może zawierać `*` i `?`: `/var/log/nginx/*.log`.
3. Sprawdź nazwę: pod nią wiersze będą widoczne w **Logach**. Jeśli to nazwa usługi bez kontenera, wiersze pojawią się też na stronie tej usługi.
4. Zapisz. Po pół minuty zobaczysz przy pliku, czy agent go czyta, a jeśli nie, to dlaczego.

Z plików nginx, Postgresa i MySQL Kazami od razu odczytuje pola: możesz szukać `status:>=500` albo zliczać wiersze według `path`. Odpowiada za to przełącznik pod plikiem, włącza się go raz.

- **Starych wierszy** agent nie wysyła: tylko ostatnią godzinę, a potem wszystko, co nowe.
- **Rotacja** nie gubi wierszy. Przy `copytruncate` nie kompresuj kopii od razu (`delaycompress`): agent doczytuje z niej ostatnie wiersze. Po restarcie czyta dalej od tego samego miejsca.
- **Wpisy z kilku linii**, na przykład błąd ze stosem wywołań, przychodzą jako jeden wiersz.
- **Plików skompresowanych** (`.gz`) i binarnych agent nie czyta.
- Na jednym hoście może być najwyżej 20 ścieżek i 100 plików.

**Inne katalogi.** Agent czyta tylko `/var/log`: inaczej ktoś, kto dostał się do huba, mógłby przeczytać dowolny plik na serwerze. Na inne katalogi zezwala właściciel serwera, na samym serwerze:

- **Nowy host** — wpisz je w kreatorze w polu **Katalogi z logami**.
- **Serwer z hubem** — dodaj linię `KAZAMI_LOGS_ALLOW=/srv/shop/logs` do `/opt/kazami/.env` i wykonaj tam `docker compose up -d`.
- **Agent, który już działa** — usuń jego kontener i wykonaj to samo polecenie z dodanym `-e KAZAMI_LOGS_ALLOW=/srv/shop/logs`. Klucz i wolumen zostają te same.

Dowiązania, które prowadzi poza dozwolony katalog, agent nie otworzy.

### Dyski i macierze

Ta sekcja pojawia się, gdy agent wie o dyskach, macierzach RAID lub pulach ZFS. Na górze jest to, co wymaga uwagi.

| Stan | Co oznacza | Co zrobić |
| --- | --- | --- |
| **sprawny** | Wszystko w porządku | — |
| **brak redundancji** | Macierz lub pula działa, ale nie przetrwa kolejnej awarii, albo w puli są błędy | Wymień dysk, który wypadł |
| **bliski awarii** | Dysk sam zgłasza, że pora go wymienić | Sprawdź backup i wymień dysk |
| **awaria** | Macierz lub pula przestała działać | Odtwórz dane |
| **brak informacji** | Dysk nie podaje swojej kondycji | — |

Sektory czekające na realokację i nieczytelne sektory to zły znak, nawet jeśli dysk uważa się za sprawny.

### Przenoszenie i usuwanie hosta

Przycisk **Zarządzaj** u góry strony widzą osoby, które mogą zmieniać hosty.

- **Projekt hosta.** Nowe dane trafią do wybranego projektu, stare wykresy zostaną w poprzednim. Ten wybór jest ważniejszy niż klucz agenta: klucz decyduje tylko przy pierwszym połączeniu.
- **Usuń host.** Host zniknie z list, a jego agent przestanie wysyłać dane. Zebrane metryki zostaną do końca okresu retencji.

Po zmianie `KAZAMI_HOSTNAME` to nadal ten sam host i stare linki do niego działają. Na wykresach dane pod starą nazwą pozostaną osobno.

## Usługi

**Usługa** to jeden program, na przykład API lub baza danych, niezależnie od liczby jego kontenerów. Niczego nie trzeba konfigurować, Kazami samo znajduje usługi:

- **Docker Compose i Podman** — usługa z pliku compose. Kilka jej kontenerów na jednym serwerze to jedna usługa.
- **Docker Swarm** — usługa stacka z kontenerami na wszystkich serwerach.
- **Kontener bez Compose** — usługa o nazwie kontenera.
- **OTLP** — program, który sam wysyła metryki, logi i ślady, rozpoznawany po `service.name`.

Na stronie usługi żądania, obciążenie wszystkich jej kontenerów i logi są na jednej osi czasu. Żądania, błędy i czas odpowiedzi widać, jeśli program wysyła przez OTLP ślady lub metryki HTTP. Pod wykresami są częste błędy z logów, a po prawej zdarzenia, hosty, kontenery i źródła danych. **„Działa 2 z 3 kontenerów”** uwzględnia kontenery, które Kazami znalazło: usunięty znika z obu liczb.

### Metryki baz danych i nginx

Kazami rozpoznaje **PostgreSQL**, **MySQL** i MariaDB, **Redis** i Valkey oraz **nginx** po obrazie kontenera. Są dla nich gotowe wykresy i reguły: połączenia, zapytania, trafienia w cache, pamięć, rozmiar baz.

1. Otwórz usługę i kliknij **Podłącz metryki**.
2. Wykonaj podane polecenie. Tworzy użytkownika, który może tylko odczytywać statystyki, z gotowym hasłem. W przypadku nginx jest to blok konfiguracji.
3. Kliknij **Sprawdź**. Jeśli coś jest nie tak, Kazami powie to wprost: brak połączenia, złe hasło, brakujące uprawnienie.
4. Kliknij **Pokaż wykresy**. Razem z nimi włączą się gotowe reguły. Każda obejmuje wszystkie programy tego typu w projekcie.

Niczego nie trzeba instalować: bazę odpytuje agent na tym samym hoście. Portu bazy też nie trzeba publikować.

- **Program bez kontenera.** W sekcji **Usługi** kliknij **Dodaj usługę**, a potem wybierz program i host.
- **Własny obraz.** Jeśli Kazami nie rozpoznało programu, kliknij jego typ pod nazwą usługi i wybierz właściwy. To samo robi etykieta kontenera `kazami.type=postgres` (`mysql`, `redis`, `nginx`, `none`).
- **Masz już eksporter.** Kliknij w oknie **Metryki zbiera już eksporter?** i wskaż jego źródło.
- **Własne wykresy.** **Kopiuj do dashboardów** tworzy kopię strony, którą możesz zmieniać. Sama strona aktualizuje się razem z Kazami.

#### Gdzie jest przechowywane hasło

Zwykle hasło przechowuje hub, w postaci zaszyfrowanej. Jeśli to Ci nie odpowiada, wybierz **W pliku na hoście**: zapisz hasło w pliku w `/etc/kazami/secrets`, a w Kazami podaj tylko nazwę pliku. Agent odczyta je sam i nigdy nie wyśle do huba. Po zmianie hasła wystarczy poprawić plik.

#### Co może agent

- PostgreSQL, MySQL i Redis odczytują eksportery Prometheusa. Są już w obrazie agenta i działają tylko wtedy, gdy taka baza jest podłączona. Jeśli agent działa jako usługa systemd, rozpakuj archiwum `kazami-exporters` z wydania do `/usr/local/lib/kazami-agent`.
- Eksporter nie dostaje uprawnień agenta: nie ma dostępu do plików serwera ani do Dockera. Wymaga to Linuksa 5.13 lub nowszego. Na jądrach starszych niż 6.7 jego połączenia wychodzące nie są ograniczone do portu bazy.
- Nie ma statystyk pojedynczych tabel: w dużej bazie to dziesiątki tysięcy serii. Jeśli ich potrzebujesz, uruchom własny postgres_exporter i podłącz go jako źródło.
- Własną wersję eksportera ustawia się na serwerze: `KAZAMI_EXPORTER_POSTGRES=/path/to/file`, podobnie `MYSQL` i `REDIS`. Musi to być statyczny plik binarny.

### Jedna usługa na kilku serwerach

Ten sam plik compose na dwóch serwerach Kazami pokazuje jako dwie usługi: najczęściej są to różne programy. Jeśli to jeden program, kliknij na stronie usługi **Połącz**, a obciążenie i wykresy będą wspólne. **Rozdziel na hosty** cofa połączenie. Stare linki działają w obu przypadkach. Usługi Swarma łączą się same.

### Powiązanie danych OTLP z kontenerami

Jeśli program wysyła identyfikator swojego kontenera (atrybut `container.id`, wiele SDK dodaje go samo), Kazami od razu pokaże jego dane na stronie usługi. Jeśli nie, otwórz usługę programu, kliknij **Wskaż kontenery** i wybierz właściwą usługę. Ikona obok źródła usuwa powiązanie. Twój wybór jest ważniejszy niż automatyczny.

### Usługi czy kontenery w menu

W menu po lewej jest jedna z tych dwóch list, druga jest na sąsiedniej karcie. Wybierasz ją w **Ustawienia → Ogólne → Usługi i kontenery**, dla całej organizacji. Nowe organizacje zaczynają od **Usług**. Jeśli każdy program ma jeden kontener, wygodniejsze są **Kontenery**.

## Kontenery

Na dole strony hosta są jego kontenery z najważniejszymi metrykami. Lista ze wszystkich hostów jest w sekcji **Kontenery**.

Stany kontenerów:

| Stan | Co oznacza |
| --- | --- |
| **Działające** | Wszystko w porządku. |
| **Unhealthy** | Kontener działa, ale jego healthcheck nie przechodzi. |
| **Pętla restartów** | Kontener raz po raz ulega awarii i uruchamia się od nowa. |
| **Po awarii** | Kontener zakończył pracę z błędem. |
| **Zatrzymane** | Kontener zakończył pracę bez błędu albo ktoś go zatrzymał. |
| **Offline** | Agent na hoście nie odpowiada, więc stan jest nieznany. |

Pętla restartów to co najmniej trzy restarty w ciągu 10 minut. Kolumna **Restarty** pokazuje, ile ich było w ostatniej godzinie.

Przy kontenerze po awarii widać jej przyczynę: kod wyjścia, brak pamięci i ostatni wiersz, który wypisał. Jeśli tego wiersza nie wolno pokazywać, nadaj kontenerowi etykietę `kazami.logs=false`.

Usunięty kontener od razu znika z list. Ten, który uległ awarii i został usunięty, jest widoczny jeszcze przez dobę, żeby nie umknął Twojej uwadze.

Kliknij kontener, aby zobaczyć szczegóły, wykresy, logi i **Zdarzenia**: uruchomienia, awarie i restarty z 30 dni. Jeśli kontener ma teraz problem, czas od jego początku jest zaznaczony na wszystkich wykresach.

### Sterowanie kontenerami

Kontener można na jego stronie **uruchomić**, **zatrzymać** i **zrestartować**. Domyślnie jest to wyłączone: zezwalasz na to na samym serwerze, a z Kazami nie włączy tego nikt, nawet właściciel.

- **Nowy host**: włącz w kreatorze **Zezwól na sterowanie**.
- **Serwer z hubem**: uruchom instalator jeszcze raz z opcją `--actions`.
- **Agent już działa**: usuń kontener agenta i wykonaj to samo polecenie z dodanym `-e KAZAMI_ACTIONS=true`. Klucz i wolumen zostają te same.

Przyciski widzą właściciel, administratorzy i osoby, których rola ma uprawnienie **Sterowanie kontenerami**. Inżynier domyślnie go nie ma. Tokeny API, Kazami AI i asystenci łączący się przez MCP nie mogą sterować kontenerami.

Zatrzymanie i restart wymagają drugiego kliknięcia. Każde działanie trafia do **Dziennika audytu**: kto, co i kiedy zrobił, a jeśli się nie udało, to dlaczego. Jeśli agent nie odpowie w ciągu 10 sekund, polecenie zostaje anulowane i nie wykona się później.

Aby zabronić tego dla jednego kontenera, nadaj mu etykietę `kazami.actions=false`. Hub i agent już ją mają. Kazami nie potrafi usuwać kontenerów, zmieniać ich ustawień ani otwierać w nich terminala.

> **Ważne.** Po włączeniu tej opcji każdy, kto dostanie się do huba, może zatrzymywać kontenery na serwerze. Włączaj ją tam, gdzie jest naprawdę potrzebna, i poproś zespół o włączenie logowania z kodem.

### Docker Swarm

Zainstaluj agenta na każdym serwerze klastra: widzi on tylko kontenery własnego serwera. Niczego nie trzeba konfigurować.

- Kontener nazywa się tak jak jego miejsce w usłudze: `shop_api.2` to drugi kontener usługi `api` ze stacka `shop`. Gdy Swarm zastąpi go nowym, historia i wykresy będą kontynuowane pod tą samą nazwą.
- W sekcji **Kontenery** grupowanie **Stack** łączy stacki Swarma i projekty Compose, a **Usługa** — wszystkie kontenery usługi.
- Swarm nie restartuje kontenera po awarii, tylko tworzy nowy. Kazami liczy to jako restart, więc pętlę restartów widać i tutaj.
- Takie kontenery nie mają przycisków sterowania: w miejsce zatrzymanego Swarm od razu uruchomiłby nowy. Zmień samą usługę, na przykład poleceniem `docker service update --force shop_api`.
- Aby widzieć klaster jako całość — jego serwery, potrzebną liczbę kontenerów i to, co się nie uruchamia — włącz [klastry](clusters). Tam też opisano, jak podłączyć Kubernetes.
