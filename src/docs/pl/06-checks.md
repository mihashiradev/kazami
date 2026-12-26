---
title: Kontrole i strona statusu
description: Jak pilnować, czy strony i porty odpowiadają, i jak pokazać to klientom.
---

## Do czego służą kontrole

Kontrola co pół minuty odpytuje adres i zauważa, gdy przestaje on odpowiadać. Sekcja **Kontrole** pokazuje wszystkie adresy naraz: stan, ostatnie 30 dni, czas odpowiedzi i to, ile zostało do wygaśnięcia certyfikatu.

| Rodzaj | Co sprawdza | Przykład adresu |
| --- | --- | --- |
| **Strona** | Strona odpowiada dobrym kodem i zawiera potrzebny tekst | `https://shop.example.com` |
| **Port** | Z portem da się połączyć | `mail.example.com:993` |
| **Ping** | Adres odpowiada na ping | `10.0.0.1` |
| **DNS** | Istnieje rekord z potrzebną wartością | `shop.example.com` |

![Sekcja „Kontrole”](checks.jpg)

## Dodawanie kontroli

1. Kliknij **Kontrole → Dodaj kontrolę**, wybierz rodzaj i wpisz adres.
2. Kliknij **Testuj**: hub od razu odpyta adres i pokaże wynik.
3. Kliknij **Dodaj**. Resztę możesz zostawić bez zmian.

W przypadku strony dobre są kody od 200 do 399. Inne kody i tekst, który musi być na stronie, ustawisz w sekcji **Więcej**. Połączenie z portem może być szyfrowane, wtedy Kazami pilnuje też jego certyfikatu.

Jedno niepowodzenie jeszcze nic nie znaczy: po dwóch sekundach adres jest odpytywany ponownie i dopiero drugie z rzędu liczy się jako awaria.

> **Wskazówka.** Kontrole dodają administratorzy projektu i organizacji. Widzi je każdy, kto widzi hosty projektu.

## Kto sprawdza

- **Hub** widzi to samo co odwiedzający, jeśli działa na innym serwerze.
- **Host** to agent na Twoim serwerze. Widzi adresy swojej sieci: panel administracyjny, bazę danych, router. Nie trzeba ich otwierać na zewnątrz.

Agent sprawdza adresy w internecie, na własnym serwerze i w sieciach, do których serwer jest podłączony. Na inne sieci prywatne zezwala właściciel serwera zmienną `KAZAMI_CHECKS_ALLOW`, na przykład `10.0.5.0/24,10.0.7.3`. Wartość `off` całkiem zabrania kontroli z tego serwera. Na serwerze z hubem dodaj tę linię do `/opt/kazami/.env` i wykonaj tam `docker compose up -d`.

Gdy agent zamilknie, kontrola pokazuje **brak danych**, a nie awarię: ze stroną może być wszystko w porządku. O milczącym hoście powie osobny alert.

## Strona kontroli

- **Dostępność i czas odpowiedzi** w wybranym okresie. Linia przerywana to ta sama pora wczoraj.
- **Z czego się składa** odpowiedź strony: DNS, połączenie, TLS, oczekiwanie i pobieranie. Widać, co jest wolne: sieć czy sam program.
- **Dostępność w kolejnych dniach** z 90 dni. Udział liczy się z wykonanych kontroli. Dni wstrzymania i dni bez danych się nie wliczają.
- **Kiedy nie działało**: przyczyna, początek i czas trwania każdej awarii.

Na czas prac serwisowych kliknij **Wstrzymaj**: kontrola nie zepsuje statystyk i nie będzie wysyłać alertów.

## Alerty

Każda organizacja ma od początku dwie reguły: **Adres nie odpowiada** i **Certyfikat wkrótce wygaśnie**. Pierwsza powiadamia o awarii w ciągu minuty. Druga ostrzega z dwutygodniowym wyprzedzeniem, a przy certyfikacie o krótkiej ważności — gdy zostanie jej jedna czwarta. Możesz je zmieniać tak samo jak [pozostałe reguły](alerts).

Wyniki kontroli to zwykłe metryki, więc możesz je dodać do dashboardu:

| Metryka | Co oznacza |
| --- | --- |
| `probe_success` | 1 — adres odpowiada, 0 — nie odpowiada |
| `probe_duration_seconds` | Ile trwała odpowiedź |
| `probe_http_duration_seconds` | To samo w podziale na etapy, etykieta `phase` |
| `probe_http_status_code` | Kod odpowiedzi |
| `probe_ssl_earliest_cert_expiry` | Kiedy wygasa certyfikat |

Każda ma etykiety `check` (nazwa), `target` (adres), `kind`, `from` (kto sprawdza) i `project`.

## Strona statusu

To publiczna strona dla klientów i współpracowników: nie muszą logować się do Kazami. Utwórz ją w **Kontrole → Strony statusu**, wybierz kontrole i nadaj im zrozumiałe nazwy.

Strona pokazuje, co teraz działa, dostępność w kolejnych dniach i awarie z 30 dni. **Nie** pokazuje adresów, przyczyn awarii, projektów ani hostów. Odświeża się sama raz na minutę.

Adres strony to `/status/` i nazwa, którą ustawisz. Ukryta strona nie otworzy się nawet z linku. Takie strony tworzą administratorzy organizacji.

> **Ważne.** Stronę udostępnia sam hub. Gdy hub nie działa, ona też się nie otworzy, więc trzymaj hub osobno od tego, czego pilnuje.

## Całkowite wyłączenie kontroli

Jeśli kontrole nie są potrzebne, właściciel huba wyłącza je w **Ustawienia → Dane i backupy → Funkcje**, od razu dla wszystkich organizacji. Wtedy:

- hub i agenci przestają odpytywać adresy;
- znikają sekcja **Kontrole**, gotowe reguły i wyniki wyszukiwania;
- otwarte alerty kontroli zamykają się bez wiadomości o rozwiązaniu: nie wiadomo, czy adres odpowiada;
- strona statusu informuje, że jest wyłączona.

Ustawienia kontroli i stron oraz historia zostają. Po ponownym włączeniu na wykresach będzie przerwa z tego czasu.

## Jeśli kontrola nie działa

| Komunikat | Co zrobić |
| --- | --- |
| **Tego adresu nie wolno sprawdzać** | Adres jest w sieci prywatnej, do której serwer nie jest podłączony. Zezwól na niego w `KAZAMI_CHECKS_ALLOW` |
| **System nie pozwala na ping** | Wykonaj na serwerze `sysctl -w net.ipv4.ping_group_range="0 2147483647"` |
| **Agent wymaga aktualizacji** | Kontrole wymagają agenta w nowej wersji, patrz [aktualizacja](install) |
| **Certyfikat podpisał nieznany urząd** | W przypadku własnego certyfikatu włącz **Nie sprawdzaj, kto podpisał certyfikat** |
