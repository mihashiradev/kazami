---
title: Ustawienia i dostęp
description: Użytkownicy, role, logowanie SSO, poczta, retencja danych, backupy i dziennik audytu.
---

Ustawienia organizacji są dostępne dla administratorów i właściciela: **Ustawienia** na dole menu po lewej.

![Ustawienia → Ogólne](settings.jpg)

## Ogólne

- **Organizacja** — nazwa, publiczny adres huba, e-mail kontaktowy.
- **Język** — polski, angielski lub inny język z listy. To ustawienie osobiste i działa w tej przeglądarce.
- **Czas** — strefa czasowa, pierwszy dzień tygodnia, format czasu.
- **Przegląd** — jaki układ strony głównej widzisz.
- **Usługi i kontenery** — która z dwóch list jest w menu całej organizacji, patrz [Hosty, usługi i kontenery](hosts).
- **Serwer poczty** — wysyła zaproszenia, linki do zmiany hasła i powiadomienia. Zapisz ustawienia i kliknij **Wyślij e-mail testowy**. Po zmianie adresu serwera hasło trzeba wpisać ponownie.
- **Hub** — wersja oraz adresy dla agentów i programów. Właściciele huba widzą też, ile miejsca zajmują dane i ile jest wolne na dysku, dowiadują się o nowych wersjach i zmieniają szczegółowość logu. Jak zaktualizować hub, opisuje artykuł [Instalacja i aktualizacja huba](install).

## Użytkownicy i role

**Użytkownicy → Zaproś** — podaj adresy e-mail i rolę. Zaproszenie przyjdzie e-mailem.

Role w organizacji:

| Rola | Co może |
| --- | --- |
| **Właściciel** | Pełny dostęp, łącznie z usunięciem organizacji. |
| **Administrator** | Wszystko oprócz własności organizacji. |
| **Inżynier** | Hosty, dashboardy, reguły, reagowanie na alerty. Nie może sterować kontenerami. |
| **Obserwator** | Może tylko oglądać wykresy, logi i alerty. |

W **Role i uprawnienia** możesz utworzyć własną rolę i dla każdego obszaru wybrać **Brak dostępu**, **Odczyt** lub **Edycja**.

## Logowanie SSO

**Logowanie SSO** łączy Kazami z Keycloak, Okta, Google Workspace, Azure AD i innymi dostawcami przez OIDC lub SAML. Po skonfigurowaniu kliknij **Testuj** — Kazami spróbuje zalogować się jako użytkownik testowy.

> **Ważne.** Logowanie hasłem można wyłączyć w sekcji **Bezpieczeństwo**, ale dopiero po udanym teście SSO — inaczej nikt nie mógłby się zalogować.

## Bezpieczeństwo

Długość hasła, obowiązkowy drugi składnik, długość sesji i dostęp według IP. Tutaj też ustawiasz, jak długo przechowywać dziennik audytu.

## Dziennik audytu

Strona **Dziennik audytu** pokazuje, kto i co zmienił w organizacji, a także logowania i odrzucone próby logowania. Wpisy można filtrować według osoby, tematu i okresu. Przy zmianach ustawień widać starą i nową wartość. **Pobierz CSV** eksportuje to, co zostało po filtrowaniu.

## Dane

- **Retencja** — przez ile dni przechowywać metryki, logi i ślady. Projekt może mieć własny okres retencji metryk i logów.
- **Funkcje** — co jest włączone na całym hubie, dla wszystkich jego organizacji. Pierwszy raz wybierasz to w kreatorze pierwszej konfiguracji, a zmieniasz tutaj. Ten blok widzą właściciele organizacji utworzonej jako pierwsza.
  - **[Ślady](data#ślady)**. Po wyłączeniu sekcja znika z menu, a hub odrzuca ślady z programów. Zapisane ślady zostają do końca okresu retencji, **Usuń teraz** kasuje je od razu.
  - **[Kontrole dostępności](checks)**. Po wyłączeniu nikt nie odpytuje adresów, wyłączone są też sekcja, gotowe reguły i strony statusu. Ustawienia i historia zostają.
  - **[Klastry](clusters)**. Pokazują Docker Swarm i Kubernetes jako całość. Po wyłączeniu znikają sekcja i gotowe reguły, a hosty i usługi widać jak zwykłe.
- **Downsampling starych metryk** — punkty starsze niż wybrany okres są zastępowane średnimi z 5 minut lub z godziny. Wykresy z wielu miesięcy otwierają się szybciej i zajmują kilka razy mniej miejsca. Maksima są przechowywane osobno, więc `max_over_time` nadal pokazuje krótkie skoki.

W nowych organizacjach downsampling jest włączony: po 7 dniach, z krokiem 5 minut. W organizacjach, które istniały przed aktualizacją, trzeba go włączyć ręcznie.

> **Ważne.** Po downsamplingu nie da się odzyskać pierwotnych punktów. Dlatego hub prosi o potwierdzenie, gdy go włączasz i gdy wybierasz krótszy okres.

## Backupy

Backup to kopia całego huba: ustawień, metryk i logów wszystkich organizacji. Zarządzają nim właściciele organizacji utworzonej jako pierwsza.

1. Wypełnij **Magazyn backupów**: Amazon S3, Cloudflare R2 lub dowolny magazyn zgodny z S3 (MinIO, Backblaze B2, Wasabi i inne).
2. Kliknij **Testuj połączenie**. Hub sprawdzi krok po kroku adres, klucze, bucket, zapis, odczyt i usuwanie. Potem kliknij **Zapisz**.
3. Włącz **Rób backupy**, wybierz godzinę i liczbę przechowywanych kopii.

Hub wysyła tylko to, czego jeszcze nie ma w magazynie, więc drugi i kolejne backupy trwają krótko. Mimo to każda kopia jest kompletna: do odtworzenia nie potrzeba pozostałych. Jeśli brakuje miejsca, wybierz kopię bez logów albo z samymi ustawieniami. Śladów nie ma w backupie, dopóki nie włączysz **Kopiuj ślady**: są duże i szybko się dezaktualizują.

Jeśli backup się nie uda, hub spróbuje ponownie po 15 minutach. Jeśli i to zawiedzie, właściciele huba dostaną e-mail, a w **Alertach** pojawi się **Brak świeżego backupu huba**.

> **Ważne.** Backupy są szyfrowane kluczem `KAZAMI_SECRET_KEY` ze środowiska huba. Trzymaj kopię klucza z dala od huba i od backupów. Bez niego nie da się ich otworzyć.

### Odtwarzanie huba

Nowa maszyna potrzebuje tego samego klucza, dostępu do magazynu i pustego katalogu na dane:

```bash
export KAZAMI_SECRET_KEY=… KAZAMI_PUBLIC_URL=https://hub.example.com
export AWS_ACCESS_KEY_ID=… AWS_SECRET_ACCESS_KEY=…
kazami-hub restore --from s3://kazami-backups/hub --endpoint https://s3.example.com
```

Dla Amazon S3 użyj `--region` zamiast `--endpoint`. Potem uruchom hub jak zwykle. Wszyscy będą musieli zalogować się ponownie. Jeśli stary hub jeszcze działa, zatrzymaj go, inaczej powiadomienia będą wysyłać oba.

Przydatne opcje:

| Opcja | Co robi |
| --- | --- |
| `--list` | Pokazuje, jakie są backupy. |
| `--verify-only` | Pobiera i sprawdza backup, niczego nie zmieniając. |
| `--backup` | Bierze wskazany backup zamiast najnowszego. |
| `--project acme/shop` | Przywraca dane jednego projektu na zatrzymanym hubie. |

Co najmniej raz w miesiącu sprawdź backup z opcją `--verify-only`.

### Backup bez S3

`kazami-hub backup --to /mnt/backup` kopiuje hub do katalogu, na przykład na innym dysku. Hub musi być wtedy zatrzymany. Odtworzysz go podobnym poleceniem: `kazami-hub restore --from /mnt/backup`.
