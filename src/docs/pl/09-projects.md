---
title: Projekty
description: Jak grupować hosty i dawać dostęp zespołowi.
---

**Projekt** łączy hosty, kontenery, źródła i alerty jednego systemu lub środowiska. Zwykle jest to Production, Staging, osobny produkt albo lokalizacja.

## Co jest w projekcie

Każdy projekt ma własne karty:

- **Przegląd** — stan projektu i to, co wymaga uwagi;
- **Hosty**, **Usługi** i **Kontenery** — tylko maszyny i programy tego projektu;
- **Alerty** — reguły projektu i wyzwolone alerty;
- **Ustawienia** — nazwa, opis, retencja danych, członkowie, źródła i klucze ingest.

## Członkowie i role

Do projektu możesz zaprosić osoby z rolą, która działa tylko w nim:

| Rola | Co może |
| --- | --- |
| **Właściciel** | Wszystko, łącznie z usunięciem projektu. |
| **Administrator** | Członkowie, klucze, reguły alertów. |
| **Inżynier** | Hosty, dashboardy, wyciszanie i przejmowanie alertów. |
| **Obserwator** | Tylko odczyt. |

> **Wskazówka.** Rola w projekcie uzupełnia rolę w organizacji. Programista może być na przykład obserwatorem w całej organizacji i inżynierem w swoim projekcie.

## Przełączanie projektów

Projekt wybierasz nad menu po lewej. Wybór obejmuje Przegląd, hosty, kontenery, dashboardy, logi i alerty; na zapytania w **Metrykach** nie wpływa. **Zarządzaj projektami** na tej samej liście otwiera wszystkie projekty wraz z ich stanem.
