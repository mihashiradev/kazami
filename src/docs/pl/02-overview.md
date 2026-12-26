---
title: Przegląd
description: Strona główna: trzy układy i własny zestaw widgetów.
---

**Przegląd** to pierwsza strona po zalogowaniu. Odpowiada na jedno pytanie — „czy teraz wszystko działa?” — i prowadzi prosto tam, gdzie jest problem.

## Trzy układy Przeglądu

Układ wybierasz w **Ustawienia → Ogólne → Przegląd**. To ustawienie osobiste: każdy ma własne. Jeśli nie widzisz ustawień organizacji, ten sam wybór znajdziesz w swoim profilu.

| Układ | Dla kogo |
| --- | --- |
| **Klasyczny** | Wykresy hostów za wybrany okres, alerty, kontenery, kanały powiadomień i źródła. |
| **Prosty** | Stan systemu na jednym ekranie: co nie działa, gdzie kończą się zasoby, które hosty mają problemy. Sprawdza się i u programistów, i na dyżurze. |
| **Własny** | Twój zestaw widgetów: potrzebne metryki, hosty, projekty, logi, linki i notatki. |

![Prosty Przegląd: stan, problemy, zasoby i hosty](overview.jpg)

## Układ prosty

U góry jest wiersz stanu: **Wszystko działa**, **Działa z ostrzeżeniami** lub **Wykryto problemy**. Obok widać liczbę hostów, kontenerów, alertów i błędów w logach z ostatniej godziny — każda prowadzi do swojej sekcji.

- **Wymaga uwagi** — wyzwolone alerty, kontenery po awarii, kanały, które nie dostarczają powiadomień, i źródła bez projektu. Najpilniejsze na górze.
- **Zasoby** — dla CPU, pamięci, dysku i Load avg widać najbardziej obciążony host oraz to, ile jeszcze hostów przekroczyło próg. Load avg jest liczony względem liczby rdzeni, więc można porównywać maszyny różnej wielkości.
- **Hosty** — tabela, w której na górze są hosty z problemami i najbardziej obciążone maszyny.

> **Wskazówka.** Kazami nigdy nie uśrednia wartości z wielu hostów: średnia ukrywa problem. Zawsze widzisz konkretną maszynę.

## Układ własny

1. Wybierz układ **Własny** i kliknij **Dostosuj** u góry strony.
2. **Dodaj widget** otwiera katalog: metryka jako liczba lub wykres, najbardziej obciążone hosty, mapa hostów, pojedynczy host lub projekt, błędy w logach, linki, notatka.
3. W trybie edycji każdy widget ma rozmiar (S, M, L, XL), strzałki do zmiany kolejności, ustawienia i przycisk usuwania. Widgety można też przeciągać za uchwyt.
4. Każda zmiana zapisuje się od razu, a na innym komputerze zobaczysz ten sam układ. **Gotowe** zamyka tryb edycji.

Coś zniknęło przez pomyłkę? Na dole pojawi się przycisk, który to cofnie. **Resetuj** przywraca zestaw domyślny.
