---
title: Alerty i powiadomienia
description: Jak działają reguły, co zrobić z wyzwolonym alertem i dokąd trafiają powiadomienia.
---

## Jak działają alerty

**Reguła alertu** to warunek dotyczący metryki lub logów — na przykład „dysk zajęty w ponad 90% dłużej niż 5 minut” albo „w logach pojawiło się `database connection failed`”. Hub sprawdza reguły bez przerwy.

| Stan | Co oznacza |
| --- | --- |
| **Oczekuje** | Warunek jest spełniony, ale jeszcze nie dość długo. Powiadomienie nie jest wysyłane. |
| **Wyzwolony** | Warunek się utrzymuje — powiadomienie zostało wysłane. |
| **Przejęty** | Ktoś zajął się alertem. Pozostali widzą kto. |
| **Wyciszony** | Powiadomienia o alercie są tymczasowo wyciszone. |

Gdy warunek przestaje być spełniony, alert zamyka się sam, a Ty dostajesz powiadomienie „Rozwiązany”.

![Alerty](alerts.jpg)

## Co zrobić, gdy wyzwoli się alert

1. Otwórz alert, aby zobaczyć wykres metryki lub wiersz logu, host i historię.
2. Kliknij **Przejmij**, żeby zespół wiedział, że ktoś już się tym zajmuje.
3. Usuń problem. Jeśli to potrwa, kliknij **Wycisz** i wybierz godzinę albo czas do rana, żeby powiadomienia nie przeszkadzały.

> **Ważne.** Wyciszenie dotyczy tylko powiadomień. W interfejsie alert pozostaje wyzwolony, dopóki problem nie zniknie.

## Gotowe reguły

Każda organizacja zaczyna z dziewięcioma regułami: host milczy, dysk jest zajęty w ponad 90%, awaria dysku lub macierzy, w kontenerze kończy się pamięć, kontener ciągle się restartuje, healthcheck nie przechodzi, program nie udostępnia metryk, [adres](checks) nie odpowiada, certyfikat wkrótce wygaśnie. Każdą można zmienić, wyłączyć lub usunąć. Dopóki nie ma kanałów, alerty widać tylko w Kazami.

Organizacja utworzona we wcześniejszej wersji może nie mieć reguły o dyskach. Dodaj ją: w nowej regule wybierz szablon **Kondycja dysków**.

Na końcu listy są kontrole samego huba: miejsce na jego dysku, magazyny danych, kanały, które nie dostarczają powiadomień, i reguły z błędami. Nie da się ich wyłączyć, ale można je wyciszyć.

## Reguły

**Alerty → Reguły → Nowa reguła**. Wybierz metrykę i próg albo napisz wyrażenie PromQL. Potem ustaw:

- **Czyje dane sprawdzać** — całej organizacji czy jednego projektu. Reguły projektu mogą zmieniać także jego administratorzy;
- **Ważność** — krytyczny, ostrzeżenie lub info;
- **Co najmniej przez** — jak długo warunek musi być spełniony, zanim alert się wyzwoli;
- **Treść powiadomienia** — możesz użyć `{{host}}`, `{{value}}` i każdej innej etykiety.

Edytor od razu pokazuje, czy reguła wyzwoliłaby się na danych z ostatnich godzin.

## Alerty na podstawie logów

W nowej regule wybierz **Co sprawdzać → Słowa w logach** i dodaj słowa lub frazy. Alert wyzwoli się, gdy w logach pojawi się wiersz z co najmniej jedną z nich. Wielkość liter nie ma znaczenia.

| Wpisujesz | Znajdzie |
| --- | --- |
| `connection reset` | Wiersze z tą frazą |
| `5**` | 500, 502, 503 i inne trzycyfrowe liczby zaczynające się od 5, ale nie 5432 ani 512ms |
| `user * not found` | Dowolne słowo w miejscu osobnej gwiazdki |

- **Oprócz wierszy z** — słowa, przez które wiersz się nie liczy.
- **Ile wierszy i w jakim czasie** — na przykład 10 wierszy w ciągu 5 minut, jeśli pojedynczy błąd to jeszcze nie problem.
- **Poziom, kontenery, usługi, hosty** — gdzie szukać. Puste oznacza wszędzie.

Wiersze każdego kontenera i każdej usługi liczą się osobno i każdy ma własny alert. Zamyka się sam, gdy w wybranym czasie wierszy jest mniej niż próg. Reguła widzi tylko nowe wiersze, a obok niej widać, co znalazłaby w ostatnich godzinach.

W powiadomieniu jest sam wiersz i link: otwiera on logi w tym miejscu, razem z sąsiednimi wierszami.

> **Ważne.** Wiersz logu trafia do kanału bez zmian. Jeśli w Twoich logach mogą być hasła lub dane osobowe, starannie dobieraj słowa i kanały.

### Alert na podstawie zliczania

Gdy ważna jest liczba, a nie słowa, wybierz **Co sprawdzać → Zliczanie** i napisz zapytanie z jedną funkcją, tak jak w sekcji **Logi**:

```text
level:error | count by name
name:api | p95(duration_ms) by path
```

Hub powtarza zliczanie co 30 sekund dla wybranego czasu, na przykład ostatnich 5 minut, i porównuje wynik z progiem. Z `by` każda grupa ma własny alert. Wartości z jednostkami, takie jak `1.5s` i `2KB`, są porównywane w sekundach i bajtach: dla „dłużej niż 200 ms” próg to 0.2. Liczby bez jednostek, takie jak `duration_ms=200`, są porównywane bez przeliczania: próg to 200. Link w powiadomieniu otwiera to zliczanie dla tego samego czasu.

## Powiadomienia

Na karcie **Powiadomienia** w sekcji **Alerty** decydujesz, dokąd trafiają alerty i kto je dostaje.

- **Kanały** — Telegram, Slack, Discord, Microsoft Teams, Mattermost, Matrix, ntfy, Gotify, Pushover, e-mail, webhook, PagerDuty i incident.io. Każdy ma własny język wiadomości. Przycisk **Testuj** wysyła wiadomość próbną.
- **Trasy** decydują, który alert trafia do którego kanału: na przykład krytyczne z Production — na Telegram dyżurnych, a reszta — na wspólnego Slacka. Alert jest porównywany z trasami od góry do dołu i idzie pierwszą, do której pasuje. Jeśli żadna nie pasuje, działa **Trasa domyślna**.
- **Dziennik** — co, dokąd i kiedy wysłano w ciągu ostatnich 30 dni.

> **Ważne.** Nowy kanał nic nie dostanie, dopóki nie dodasz go do co najmniej jednej trasy.

Podobne alerty przychodzą w jednej wiadomości. Dopóki alert jest wyzwolony i nikt go nie przejął, trasa wysyła przypomnienia.

Jeśli kanał nie odpowiada, hub ponawia próby przez 40 minut. Kanał z błędami widać w **Powiadomieniach**, a do tego wyzwala się osobny alert.

### Telegram

1. Utwórz bota przez @BotFather i skopiuj jego token.
2. Dodaj bota do grupy albo zrób go administratorem kanału.
3. W kanale powiadomień podaj token i czat: `@channel_name` albo numer w rodzaju `-1001234567890`.

### Inne komunikatory

| Kanał | Co jest potrzebne |
| --- | --- |
| Slack, Discord, Mattermost | Adres przychodzącego webhooka z ustawień kanału |
| Microsoft Teams | Adres z aplikacji Workflows: szablon „Send webhook alerts to a channel” |
| Matrix | Adres serwera, ID pokoju w rodzaju `!abc:example.com` i token bota. Najpierw zaproś bota do pokoju |
| ntfy | Adres serwera i temat. Na publicznym ntfy.sh temat może czytać każdy, kto zna jego nazwę, więc wybierz długą |
| Gotify | Adres serwera i token aplikacji |
| Pushover | Klucz użytkownika lub grupy i token aplikacji |

W ntfy, Gotify i Pushover krytyczne alerty mają wysoki priorytet.

### Webhook

Dla każdego alertu hub wysyła `POST` z JSON-em. Jeśli ustawiono sekret, nagłówek `X-Kazami-Signature` zawiera `t=<time>,v1=<signature>`: HMAC-SHA256 ciągu `<time>.<body>`. W alertach na podstawie logów `alert.line` zawiera sam wiersz, jego czas i źródło.

### Gdy przestanie działać sam hub

Wszystkie alerty wysyła hub, więc o własnej awarii powiadomić nie może. Zrobi to agent na innym serwerze, wystarczy jeden lub dwa.

Służy do tego kreator dodawania hosta w sekcji **Hosty**: włącz **Gdy hub przestanie działać** i zaznacz gotowe kanały albo podaj inny adres. Klucze kanałów trafią do polecenia, dlatego może je przekazać tylko osoba, która ma prawo zmieniać kanały, a w dzienniku zmian zostaje wpis. Poczta tu nie działa: agent nie ma serwera pocztowego. Jeśli później zmienisz kanał, utwórz polecenie ponownie.

Jeśli agent już działa, dodaj te zmienne do polecenia, które go uruchamia.

```bash
-e KAZAMI_WATCH_TELEGRAM_TOKEN=123456:AA... \
-e KAZAMI_WATCH_TELEGRAM_CHAT=-1001234567890 \
-e KAZAMI_WATCH_LANG=pl \
```

| Zmienna | Znaczenie |
| --- | --- |
| `KAZAMI_WATCH_TELEGRAM_TOKEN`, `KAZAMI_WATCH_TELEGRAM_CHAT` | Token bota i czat, takie same jak w kanale Telegram |
| `KAZAMI_WATCH_WEBHOOK` | Adres dla `POST` z JSON-em, w tej samej postaci, jaką wysyła hub. Zamiast Telegrama albo razem z nim |
| `KAZAMI_WATCH_CHANNELS` | Kanały huba w jednym słowie, przygotowuje je kreator |
| `KAZAMI_WATCH_AFTER` | Jak długo hub musi milczeć, domyślnie `3m` |
| `KAZAMI_WATCH_LANG` | Język wiadomości, na przykład `pl`; domyślnie `en` |

Sprawdź, czy wiadomości dochodzą:

```bash
docker exec kazami-agent kazami-agent watch-test
```

Agent odpytuje hub co 20 sekund i pisze raz, gdy hub zamilknie, i raz, gdy wróci. Dwa agenty wyślą dwie wiadomości, ale jeśli jeden straci własne połączenie, drugi nadal widzi hub. To, co ustawisz na serwerze ręcznie, zostaje tam, hub o tym nie wie.

> **Ważne.** Agent na tym samym serwerze co hub przestanie działać razem z nim. W Kubernetes to nie działa: użyj agenta na serwerze poza klastrem.

## Wiadomości osobiste

**Profil → Moje powiadomienia** — e-maile, wiadomości na Telegramie i powiadomienia na ekranie, które dostajesz tylko Ty. Domyślnie są wyłączone.

- W przypadku Telegrama kliknij **Połącz**, otwórz bota i naciśnij Start. Organizacja musi mieć włączony kanał Telegram.
- **W tej przeglądarce** — powiadomienia na ekranie, nawet gdy Kazami jest zamknięte. Włącza się je osobno na każdym urządzeniu.
- **Tylko moje projekty** pomija alerty z projektów, do których nie należysz.
- **Godziny ciszy** — do ich końca przychodzą tylko krytyczne alerty, pozostałe czekają.

### Na telefonie

Otwórz Kazami na telefonie i włącz **Profil → Moje powiadomienia → W tej przeglądarce**. Przycisk **Testuj** wysyła wiadomość próbną. Na iPhonie lub iPadzie najpierw wybierz **Udostępnij → Do ekranu początkowego** i otwórz Kazami stamtąd: inaczej iOS nie pozwoli na powiadomienia. Wymagany jest iOS 16.4 lub nowszy.

Dotknięcie powiadomienia otwiera alert. Wylogowanie z Kazami na urządzeniu wyłącza też jego powiadomienia.

> **Ważne.** Hub potrzebuje HTTPS ze zwykłym certyfikatem: przy `--tls-self-signed` przeglądarki nie włączą powiadomień. Dostarczają je usługi Google, Apple i Mozilli, więc hub musi mieć dostęp do internetu. Treść jest zaszyfrowana, odczyta ją tylko Twoje urządzenie.
