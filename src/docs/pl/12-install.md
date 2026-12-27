---
title: Instalacja i aktualizacja huba
description: Jak zainstalować hub, uzyskać HTTPS, zaktualizować go, przenieść na inną maszynę i odzyskać dostęp.
---

Hub to jeden kontener. Nie potrzebuje obok siebie bazy danych ani innych usług.

## Co jest potrzebne

- Maszyna z Linuksem i Dockerem: amd64, arm64 lub armv7.
- Wolne porty 80 i 443. Aby hub był dostępny z internetu, muszą być otwarte także z zewnątrz.
- Domena, która wskazuje na tę maszynę. Można się też bez niej obejść, patrz [HTTPS bez proxy](#https-bez-proxy).

Zasoby zależą od liczby hostów i od tego, ile metryk wysyłają Twoje programy:

| Obciążenie | Procesor | Pamięć | Dysk na dobę danych |
| --- | --- | --- | --- |
| Do 50 hostów, 50 tysięcy serii, 5 GB logów na dobę | 1 rdzeń | 1 GB | około 3 GB |
| Do 500 hostów, 1 milion serii, 50 GB logów na dobę | 8 rdzeni | 16 GB | około 30 GB |

Ostatnią kolumnę pomnóż przez okres retencji. Lepszy będzie SSD. Stare metryki zajmują mniej miejsca po [downsamplingu](settings#dane).

## Instalacja jednym poleceniem

```bash
curl -fsSL https://github.com/mihashiradev/kazami/releases/latest/download/install.sh | sh
```

Skrypt sprawdza Dockera i porty, pyta o adres, tworzy klucz i uruchamia hub oraz agenta dla tego samego serwera. Na końcu wypisuje link z kodem instalacyjnym: otwórz go, nazwij organizację, zostaw potrzebne funkcje i utwórz właściciela. Wykresy tego serwera pojawią się od razu.

Jeśli czegoś brakuje, skrypt mówi, co zrobić, i niczego nie zmienia. Ustawienia są w `/opt/kazami`, dane w wolumenach Dockera. Jeśli maszyna ma tylko adres wewnętrzny, skrypt pyta `api.ipify.org` o zewnętrzny; z opcją `--address` tego żądania nie ma.

> **Ważne.** Skrypt pokazuje `KAZAMI_SECRET_KEY` tylko raz. Przechowuj kopię poza tą maszyną: klucz szyfruje hasła, tokeny i backupy, a bez niego nie da się ich odczytać.

| Opcja | Co robi |
| --- | --- |
| `--address hub.example.com` | Ustawia adres bez pytania. |
| `--self-signed` | Hub sam podpisuje swój certyfikat. Dla sieci bez internetu. |
| `--no-agent` | Nie monitoruje tego serwera. |
| `--actions` | Pozwala uruchamiać i zatrzymywać kontenery tego serwera z Kazami, patrz „Hosty, usługi i kontenery”. |
| `--smart` | Sprawdza kondycję dysków. Agent dostaje szersze uprawnienia, patrz „Hosty, usługi i kontenery”. |
| `--dir /srv/kazami` | Inny katalog na ustawienia. |
| `--yes` | O nic nie pyta. |

Opcje podaje się po `sh -s --`: `curl … | sh -s -- --address hub.example.com`.

Skrypt nie otwiera portów OTLP przez gRPC i sysloga: działają bez szyfrowania. Jeśli są potrzebne, utwórz w `/opt/kazami` plik `docker-compose.override.yml` i wykonaj tam `docker compose up -d`:

```yaml
services:
  hub:
    command: serve ${KAZAMI_TLS} --https-addr=:8443
    ports:
      - "4317:4317"
      - "514:514/udp"
      - "514:514/tcp"
```

## Ręczna instalacja z Docker Compose

Razem z hubem uruchamia się Caddy: sam uzyskuje i odnawia certyfikat.

1. Pobierz `docker-compose.yml` i `Caddyfile` z katalogu `deploy` w repozytorium i umieść je w jednym katalogu.
2. Utwórz obok nich plik `.env`:

   ```bash
   KAZAMI_SECRET_KEY=   # wklej wynik openssl rand -base64 32
   KAZAMI_PUBLIC_URL=https://hub.example.com
   ```

3. Uruchom: `docker compose up -d`.
4. Wykonaj `docker compose logs hub` i otwórz link z logu: jest w nim już kod instalacyjny.

Kod jest ważny przez 24 godziny. Nowy wyda `docker compose exec hub kazami-hub setup-code`.

> **Ważne.** Przechowuj kopię `KAZAMI_SECRET_KEY` poza tą maszyną. Klucz szyfruje hasła, tokeny i backupy. Bez niego nie da się ich odczytać.

## Instalacja w Kubernetesie

```sh
helm upgrade --install kazami oci://ghcr.io/mihashiradev/charts/kazami-hub \
  --namespace kazami --create-namespace \
  --set publicUrl=https://kazami.example.com \
  --set ingress.enabled=true --set ingress.tlsSecret=kazami-tls
```

Hub działa jako jeden pod z wolumenem. Link do pierwszej konfiguracji jest w jego logu, polecenie pokaże Helm.

> Chart sam tworzy `KAZAMI_SECRET_KEY` i przechowuje go w Secret. Zapisz kopię w innym miejscu: bez klucza nie da się odczytać ani danych, ani backupów. Helm wypisze, jak go pobrać. Aktualizacja i usunięcie chartu nie ruszają klucza ani wolumenu.

Bez Ingressu skieruj adres na usługę `kazami`, port 80. Pozostałe ustawienia są w [values.yaml](https://github.com/mihashiradev/kazami/blob/main/deploy/helm/kazami-hub/values.yaml). Aby Kazami monitorowało sam klaster, [podłącz go](clusters).

## HTTPS bez proxy

Hub potrafi sam uzyskać certyfikat Let's Encrypt, bez Caddy i nginx:

```bash
docker run -d --name kazami-hub --restart unless-stopped \
  -p 80:8080 -p 443:443 -v kazami-data:/var/lib/kazami \
  -e KAZAMI_SECRET_KEY=… -e KAZAMI_PUBLIC_URL=https://hub.example.com \
  docker.io/mihashiradev/kazami-hub:0 serve --tls-autocert
```

Używając tej opcji, akceptujesz warunki Let's Encrypt. Port 80 jest potrzebny do sprawdzenia adresu i przekierowania na HTTPS.

### Bez domeny

W `KAZAMI_PUBLIC_URL` można podać publiczny adres IP serwera: `https://203.0.113.7`. Dla adresów Let's Encrypt wydaje krótkie certyfikaty, na 160 godzin. Hub odnawia je sam około dwóch dni przed końcem, więc port 80 musi być stale otwarty. Jeśli odnowienie się nie uda, wyzwoli się wbudowany alert.

### W sieci domowej

Publiczny urząd nie wyda certyfikatu dla adresu w rodzaju `192.168.1.5` lub `nas.local`. Zamiast `--tls-autocert` użyj `--tls-self-signed`, a hub sam podpisze certyfikat.

- **Przeglądarka** raz ostrzeże, że nie zna tego certyfikatu.
- **Agenci** rozpoznają hub po odcisku jego klucza. Kreator hosta dodaje go do polecenia, a agent nie odda danych żadnemu innemu serwerowi. Odnowienie nie zmienia odcisku. Zobaczysz go tak: `docker exec kazami-hub kazami-hub tls-pin`.
- **Programy** z OTLP i Prometheus potrzebują pliku certyfikatu. Skopiuje go `docker cp kazami-hub:/var/lib/kazami/certs/hub.crt .`. Plik odnawia się co osiem miesięcy.

## Własne proxy

Skieruj proxy na port 8080 huba i przekazuj nagłówek `X-Forwarded-For`. Wyłącz buforowanie odpowiedzi, inaczej logi na żywo i odpowiedzi Kazami AI będą przychodzić porcjami. W nginx to `proxy_buffering off`.

Hub ufa nagłówkowi `X-Forwarded-For` z każdej sieci prywatnej. Jeśli w tej samej sieci są maszyny, którym nie ufasz, zostaw tylko adres proxy: `--trusted-proxies 10.0.0.5/32`. Zależy od tego dostęp według IP i ochrona przed zgadywaniem haseł.

## Porty

| Port | Do czego służy | Czy jest potrzebny |
| --- | --- | --- |
| 443 lub 8080 | Interfejs, agenci, OTLP przez HTTP i Prometheus | Tak |
| 4317 | OTLP przez gRPC | Jeśli Twoje programy tak wysyłają |
| 4318 | OTLP przez HTTP bez ścieżki `/otlp` | Jeśli Twoje programy tak wysyłają |
| 514 | Syslog przez UDP i TCP | Jeśli masz urządzenia z syslogiem |

> **Ważne.** Porty 4317, 4318 i 514 działają bez szyfrowania. Nie otwieraj ich na internet. Programy z zewnątrz mogą używać `https://hub.example.com/otlp`.

## Opcje uruchomienia

Dodaje się je po `serve`. Pełną listę pokazuje `kazami-hub serve --help`.

| Opcja | Co robi |
| --- | --- |
| `--memory-limit` | Ile pamięci może zająć hub: `80%` lub `4GiB`. Domyślnie 80%. |
| `--trusted-proxies` | Sieci serwerów proxy, którym hub ufa. |
| `--deny-networks` | Dokąd hub nie może się łączyć: webhooki, poczta, S3, cele Prometheusa. Przydaje się, gdy ustawieniami zarządzają osoby, które nie powinny mieć dostępu do Twojej sieci. |
| `--no-update-check` | Nie pyta GitHuba o nowe wersje. |
| `--metrics-addr` | Adres z metrykami samego huba dla Prometheusa. Nie ma hasła i musi być zamknięty z zewnątrz. |
| `--syslog-addr ""` | Wyłącza syslog. Tak samo wyłącza się `--otlp-grpc-addr` i `--otlp-http-addr`. |

### Ślady samego huba

Jeśli interfejs działa wolno, hub może pokazać, na co schodzi czas: potrafi wysyłać ślady własnej pracy do dowolnego odbiornika OTLP, także do samego siebie. Utwórz [klucz ingest](sources#klucze-ingest) i ustaw hubowi dwie zmienne:

```env
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
OTEL_EXPORTER_OTLP_HEADERS=Authorization=Bearer%20<KEY>
```

Po restarcie w sekcji **Ślady** pojawi się usługa `kazami-hub`. Hub nie zapisuje w śladach przyjmowania danych od agentów i programów, więc nic się nie zapętli.

## Aktualizacja

Raz dziennie hub pyta GitHuba o nową wersję i pokazuje ją właścicielom huba w **Ustawienia → Ogólne → Hub**. Nie przekazuje przy tym żadnych informacji o Twoim hubie i nie aktualizuje się sam.

1. Przeczytaj listę zmian.
2. Sprawdź, czy jest świeży backup: **Ustawienia → Dane i backupy**.
3. Uruchom skrypt instalacyjny jeszcze raz: klucz, adres i dane zostaną. Po ręcznej instalacji wykonaj `docker compose pull && docker compose up -d`.

Przerwa trwa zwykle krócej niż minutę. Agenci w tym czasie zachowują dane i wysyłają je później.

Agent i hub mogą mieć różne wersje. Skrypt aktualizuje agenta na serwerze huba, pozostałych zaktualizuj osobno: pobierz nowy obraz i utwórz kontener ponownie tym samym poleceniem, którym dodano host.

> **Ważne.** Nowa wersja może zmienić bazę danych i wtedy stara już jej nie otworzy. Wrócić można tylko z backupu zrobionego przed aktualizacją.

### Sprawdzanie podpisu

Obrazy i archiwa są podpisane. Sprawdź podpis, jeśli chcesz mieć pewność, że zbudowało je repozytorium Kazami:

```bash
cosign verify docker.io/mihashiradev/kazami-hub:0 \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-identity-regexp '^https://github.com/mihashiradev/kazami/\.github/workflows/release\.yml@refs/tags/v'
```

## Przenoszenie i odtwarzanie

Aby przenieść hub, odtwórz go z backupu na nowej maszynie. Potrzebny jest ten sam `.env` i pusty wolumen:

```bash
docker compose run --rm -e AWS_ACCESS_KEY_ID=… -e AWS_SECRET_ACCESS_KEY=… \
  hub restore --from s3://kazami-backups/hub --endpoint https://s3.example.com
docker compose up -d
```

Potem skieruj domenę na nową maszynę. Pozostałe opcje opisuje artykuł [Ustawienia i dostęp](settings#odtwarzanie-huba).

## Gdy coś pójdzie nie tak

| Co się stało | Co zrobić |
| --- | --- |
| Właściciel nie pamięta hasła lub stracił drugi składnik | `docker compose exec hub kazami-hub reset-owner --disable-mfa` wypisze jednorazowy link. |
| Hub pisze, że klucz nie pasuje do danych | W `.env` jest inny `KAZAMI_SECRET_KEY`. Przywróć poprzedni. |
| Klucz mógł trafić w obce ręce | Zatrzymaj hub i zmień klucz poleceniem `kazami-hub rotate-key --old-key-file`. Stare backupy otworzy tylko stary klucz. |
| Nie ma certyfikatu | Sprawdź, czy adres prowadzi do tej maszyny i czy porty 80 i 443 są otwarte z zewnątrz, także w firewallu dostawcy. Przyczynę podaje `docker logs kazami-hub`. |
| Link z kodem przepadł | `docker exec kazami-hub kazami-hub setup-code` wypisze nowy. |
| Agent wspomina o `KAZAMI_HUB_PIN` | Hub ma inny klucz: jego dane utworzono od nowa. Dodaj host ponownie albo wpisz nowy odcisk. |
| Potrzeba więcej szczegółów | **Ustawienia → Ogólne → Szczegółowość logu huba** działa do restartu huba. |
