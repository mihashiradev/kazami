---
title: Pierwsze kroki
description: Czym jest Kazami, z czego się składa i co zrobić pierwszego dnia.
---

Kazami zbiera z Twoich serwerów metryki, logi i stan kontenerów i pokazuje wszystko w jednym miejscu. Gdy coś się zepsuje, wyśle alert tam, gdzie na pewno go zobaczysz.

![Przegląd: stan całego systemu na jednym ekranie](overview.jpg)

## Z czego składa się Kazami

| Element | Co to jest |
| --- | --- |
| **Hub** | Serwer Kazami: odbiera dane, przechowuje je i udostępnia ten interfejs. |
| **Agent** | Mały kontener na każdym hoście. Zbiera metryki systemu i kontenerów oraz logi kontenerów. |
| **Host** | Maszyna, na której działa agent: serwer, maszyna wirtualna, Raspberry Pi. |
| **Źródło** | Wszystko, co wysyła dane bez agenta: OpenTelemetry, Prometheus, syslog. |
| **Projekt** | Grupa hostów i źródeł, na przykład Production, Staging lub Edge. Każdy projekt ma własnych członków i alerty. |

## Od czego zacząć

1. **Dodaj host.** Serwer, na którym skrypt zainstalował hub, jest już na liście. Pozostałe dodasz w sekcji [Hosty](hosts) → **Dodaj host**. Kreator poda jedno polecenie `docker run` — wykonaj je na serwerze, a w ciągu minuty host pojawi się na liście.
2. **Podziel hosty na projekty.** Dzięki temu alerty i powiadomienia trafią do właściwych osób.
3. **Skonfiguruj powiadomienia.** W **Alerty → Powiadomienia** dodaj kanał: Telegram, Slack, Discord, e-mail lub webhook. Szczegóły znajdziesz w artykule [Alerty i powiadomienia](alerts).
4. **Zaproś zespół.** **Ustawienia → Użytkownicy → Zaproś**. Role opisuje artykuł [Ustawienia i dostęp](settings).

> **Wskazówka.** Najszybciej poruszasz się po Kazami przez wyszukiwarkę: naciśnij <kbd>Ctrl</kbd> <kbd>K</kbd> (na Macu <kbd>⌘</kbd> <kbd>K</kbd>) lub <kbd>/</kbd> i zacznij wpisywać nazwę hosta, kontenera lub sekcji.

## Co oznaczają kolory

- **Zielony** — wszystko w porządku.
- **Pomarańczowy** — ostrzeżenie: wartość przekroczyła próg albo alert czeka, aż ktoś go przejmie.
- **Czerwony** — awaria: host nie odpowiada, kontener przestał działać albo wyzwolił się krytyczny alert.
- **Szary** — brak danych albo obiekt jest wyłączony.

Kolory znaczą to samo wszędzie: w Przeglądzie, na liście hostów, na wykresach i w alertach.
