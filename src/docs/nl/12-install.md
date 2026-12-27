---
title: De hub installeren en bijwerken
description: Hoe je de hub installeert, HTTPS regelt, bijwerkt, naar een andere machine verhuist en weer toegang krijgt.
---

De hub is één container. Hij heeft geen database of andere services naast zich nodig.

## Wat je nodig hebt

- Een Linux-machine met Docker: amd64, arm64 of armv7.
- Vrije poorten 80 en 443. Wil je de hub vanaf het internet bereiken, dan moeten ze ook van buiten open zijn.
- Een domein dat naar deze machine verwijst. Zonder domein kan het ook, zie [HTTPS zonder proxy](#https-zonder-proxy).

Hoeveel resources er nodig zijn, hangt af van het aantal hosts en van hoeveel metrics je programma’s sturen:

| Belasting | Processor | Geheugen | Schijf voor een dag aan gegevens |
| --- | --- | --- | --- |
| Tot 50 hosts, 50 duizend reeksen, 5 GB aan logs per dag | 1 core | 1 GB | ongeveer 3 GB |
| Tot 500 hosts, 1 miljoen reeksen, 50 GB aan logs per dag | 8 cores | 16 GB | ongeveer 30 GB |

Vermenigvuldig de laatste kolom met de bewaartermijn. Een SSD heeft de voorkeur. Oude metrics nemen minder ruimte in als je ze [uitdunt](settings#gegevens).

## Installeren met één commando

```bash
curl -fsSL https://github.com/mihashiradev/kazami/releases/latest/download/install.sh | sh
```

Het script controleert Docker en de poorten, vraagt om het adres, maakt de sleutel aan en start de hub en een agent voor deze server. Aan het eind toont het een link met de configuratiecode. Open die, geef de organisatie een naam, houd de functies die je nodig hebt en maak de eigenaar aan. De grafieken van deze server verschijnen meteen.

Ontbreekt er iets, dan zegt het script wat je moet doen en wijzigt het niets. De instellingen staan in `/opt/kazami`, de gegevens in Docker-volumes. Heeft de machine alleen een intern adres, dan vraagt het script het externe op bij `api.ipify.org`; met `--address` gebeurt dat niet.

> **Belangrijk.** Het script toont `KAZAMI_SECRET_KEY` één keer. Bewaar een kopie buiten deze machine: wachtwoorden, tokens en back-ups zijn ermee versleuteld en zonder de sleutel niet te lezen.

| Optie | Wat die doet |
| --- | --- |
| `--address hub.example.com` | Stelt het adres in zonder erom te vragen. |
| `--self-signed` | De hub ondertekent zijn certificaat zelf. Voor een netwerk zonder internet. |
| `--no-agent` | Deze server niet bewaken. |
| `--actions` | Containers van deze server mogen vanuit Kazami worden gestart en gestopt, zie “Hosts, services en containers”. |
| `--smart` | De schijven naar hun gezondheid vragen. De agent krijgt meer rechten, zie “Hosts, services en containers”. |
| `--dir /srv/kazami` | Een andere map voor de instellingen. |
| `--yes` | Niets vragen. |

Opties zet je achter `sh -s --`: `curl … | sh -s -- --address hub.example.com`.

De poorten voor OTLP via gRPC en syslog zet het script niet open: ze werken zonder versleuteling. Heb je ze nodig, maak dan in `/opt/kazami` het bestand `docker-compose.override.yml` aan en voer daar `docker compose up -d` uit:

```yaml
services:
  hub:
    command: serve ${KAZAMI_TLS} --https-addr=:8443
    ports:
      - "4317:4317"
      - "514:514/udp"
      - "514:514/tcp"
```

## Handmatig installeren met Docker Compose

Samen met de hub start Caddy: die vraagt het certificaat zelf aan en verlengt het.

1. Download `docker-compose.yml` en `Caddyfile` uit de map `deploy` van de repository en zet ze in één map.
2. Maak daarnaast een bestand `.env` aan:

   ```bash
   KAZAMI_SECRET_KEY=   # plak hier de uitvoer van openssl rand -base64 32
   KAZAMI_PUBLIC_URL=https://hub.example.com
   ```

3. Start alles: `docker compose up -d`.
4. Voer `docker compose logs hub` uit en open de link uit het log: de configuratiecode zit er al in.

De code is 24 uur geldig. `docker compose exec hub kazami-hub setup-code` geeft een nieuwe.

> **Belangrijk.** Bewaar een kopie van `KAZAMI_SECRET_KEY` buiten deze machine. Wachtwoorden, tokens en back-ups zijn ermee versleuteld. Zonder de sleutel zijn ze niet te lezen.

## Installeren in Kubernetes

```sh
helm upgrade --install kazami oci://ghcr.io/mihashiradev/charts/kazami-hub \
  --namespace kazami --create-namespace \
  --set publicUrl=https://kazami.example.com \
  --set ingress.enabled=true --set ingress.tlsSecret=kazami-tls
```

De hub draait als één pod met een volume. De link voor de eerste configuratie staat in zijn log, Helm toont het commando.

> De chart maakt `KAZAMI_SECRET_KEY` zelf aan en bewaart die in een Secret. Bewaar ook elders een kopie: zonder de sleutel zijn de gegevens en de back-ups niet te lezen. Helm laat zien hoe je hem ophaalt. Als je de chart bijwerkt of verwijdert, blijven de sleutel en het volume bestaan.

Heb je geen Ingress, laat het adres dan naar de service `kazami` wijzen, poort 80. Andere instellingen staan in [values.yaml](https://github.com/mihashiradev/kazami/blob/main/deploy/helm/kazami-hub/values.yaml). Wil je dat Kazami ook het cluster zelf bewaakt, [sluit het dan aan](clusters).

## HTTPS zonder proxy

De hub kan zelf een certificaat van Let's Encrypt aanvragen, zonder Caddy of nginx:

```bash
docker run -d --name kazami-hub --restart unless-stopped \
  -p 80:8080 -p 443:443 -v kazami-data:/var/lib/kazami \
  -e KAZAMI_SECRET_KEY=… -e KAZAMI_PUBLIC_URL=https://hub.example.com \
  docker.io/mihashiradev/kazami-hub:0 serve --tls-autocert
```

Met deze optie ga je akkoord met de voorwaarden van Let's Encrypt. Poort 80 is nodig om het adres te controleren en naar HTTPS door te verwijzen.

### Zonder domein

In `KAZAMI_PUBLIC_URL` mag het openbare IP-adres van de server staan: `https://203.0.113.7`. Voor adressen geeft Let's Encrypt korte certificaten uit, van 160 uur. De hub verlengt ze zelf, ongeveer twee dagen voordat ze verlopen. Poort 80 moet daarom altijd open zijn. Mislukt het verlengen, dan gaat er een ingebouwde alert af.

### In een thuisnetwerk

Voor een adres als `192.168.1.5` of `nas.local` geeft geen enkele openbare certificaatautoriteit een certificaat uit. Vervang `--tls-autocert` door `--tls-self-signed`, dan ondertekent de hub het certificaat zelf.

- **De browser** waarschuwt één keer dat hij dit certificaat niet kent.
- **Agents** herkennen de hub aan de vingerafdruk van zijn sleutel. De wizard voor hosts zet die in het commando en de agent geeft geen gegevens aan een andere server. Bij het verlengen verandert de vingerafdruk niet. Zo bekijk je hem: `docker exec kazami-hub kazami-hub tls-pin`.
- **Programma’s** met OTLP en Prometheus hebben het bestand van het certificaat nodig. `docker cp kazami-hub:/var/lib/kazami/certs/hub.crt .` kopieert het. Het bestand wordt elke acht maanden vernieuwd.

## Je eigen proxy

Laat de proxy naar poort 8080 van de hub wijzen en geef de header `X-Forwarded-For` door. Schakel het bufferen van antwoorden uit, anders komen live logs en antwoorden van Kazami AI met horten en stoten binnen. In nginx is dat `proxy_buffering off`.

De hub vertrouwt `X-Forwarded-For` uit elk privénetwerk. Staan er in hetzelfde netwerk machines die je niet vertrouwt, sta dan alleen het adres van de proxy toe: `--trusted-proxies 10.0.0.5/32`. De toegang op IP-adres en de bescherming tegen het raden van wachtwoorden hangen ervan af.

## Poorten

| Poort | Waarvoor | Heb je die nodig |
| --- | --- | --- |
| 443 of 8080 | De interface, agents, OTLP via HTTP en Prometheus | Ja |
| 4317 | OTLP via gRPC | Als je programma’s zo sturen |
| 4318 | OTLP via HTTP zonder het pad `/otlp` | Als je programma’s zo sturen |
| 514 | Syslog via UDP en TCP | Als je apparaten met syslog hebt |

> **Belangrijk.** De poorten 4317, 4318 en 514 werken zonder versleuteling. Zet ze niet open voor het internet. Programma’s van buiten kunnen `https://hub.example.com/otlp` gebruiken.

## Startopties

Zet ze achter `serve`. `kazami-hub serve --help` toont de volledige lijst.

| Optie | Wat die doet |
| --- | --- |
| `--memory-limit` | Hoeveel geheugen de hub mag gebruiken: `80%` of `4GiB`. Standaard 80%. |
| `--trusted-proxies` | Netwerken van proxy’s die de hub vertrouwt. |
| `--deny-networks` | Waarheen de hub geen verbinding mag maken: webhooks, mail, S3, Prometheus-targets. Handig als de instellingen worden beheerd door mensen die niet bij je netwerk mogen. |
| `--no-update-check` | Niet bij GitHub naar nieuwe versies vragen. |
| `--metrics-addr` | Een adres met metrics van de hub zelf, voor Prometheus. Het heeft geen wachtwoord en moet van buiten afgesloten zijn. |
| `--syslog-addr ""` | Schakelt syslog uit. Op dezelfde manier schakel je `--otlp-grpc-addr` en `--otlp-http-addr` uit. |

### Traces van de hub zelf

Is de interface traag, dan kan de hub laten zien waar de tijd aan opgaat: hij kan traces van zijn eigen werk naar elke OTLP-ontvanger sturen, ook naar zichzelf. Maak een [ontvangstsleutel](sources#ontvangstsleutels) aan en geef de hub twee variabelen:

```env
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
OTEL_EXPORTER_OTLP_HEADERS=Authorization=Bearer%20<KEY>
```

Na een herstart verschijnt de service `kazami-hub` bij **Traces**. Hoe hij gegevens van agents en programma’s ontvangt, legt de hub niet vast, zo ontstaat er geen kringloop.

## Bijwerken

Eén keer per dag vraagt de hub bij GitHub of er een nieuwe versie is. De eigenaren van de hub zien die bij **Instellingen → Algemeen → Hub**. De hub vertelt daarbij niets over zichzelf en werkt zichzelf niet bij.

1. Lees de lijst met wijzigingen.
2. Controleer of er een recente back-up is: **Instellingen → Gegevens en back-ups**.
3. Voer het installatiescript opnieuw uit: de sleutel, het adres en de gegevens blijven. Heb je handmatig geïnstalleerd, voer dan `docker compose pull && docker compose up -d` uit.

De onderbreking duurt meestal korter dan een minuut. De agents bewaren hun gegevens zolang en sturen ze daarna.

De agent en de hub mogen verschillende versies hebben. Het script werkt de agent op de server van de hub bij, de andere werk je apart bij: haal het nieuwe image op en maak de container opnieuw aan met het commando waarmee je de host hebt toegevoegd.

> **Belangrijk.** Een nieuwe versie kan de database wijzigen, waarna de oude versie die niet meer kan openen. Terug kan alleen met een back-up van voor de update.

### De handtekening controleren

Images en archieven zijn ondertekend. Controleer de handtekening als je zeker wilt weten dat ze uit de repository van Kazami komen:

```bash
cosign verify docker.io/mihashiradev/kazami-hub:0 \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-identity-regexp '^https://github.com/mihashiradev/kazami/\.github/workflows/release\.yml@refs/tags/v'
```

## Verhuizen en herstellen

Om de hub te verhuizen, zet je op de nieuwe machine een back-up terug. Je hebt dezelfde `.env` en een leeg volume nodig:

```bash
docker compose run --rm -e AWS_ACCESS_KEY_ID=… -e AWS_SECRET_ACCESS_KEY=… \
  hub restore --from s3://kazami-backups/hub --endpoint https://s3.example.com
docker compose up -d
```

Laat daarna het domein naar de nieuwe machine wijzen. De andere opties staan in [Instellingen en toegang](settings#de-hub-herstellen).

## Als er iets misgaat

| Wat er is gebeurd | Wat te doen |
| --- | --- |
| De eigenaar is het wachtwoord vergeten of de tweede factor kwijt | `docker compose exec hub kazami-hub reset-owner --disable-mfa` geeft een link die één keer werkt. |
| De hub zegt dat de sleutel niet bij de gegevens past | In `.env` staat een andere `KAZAMI_SECRET_KEY`. Zet de vorige terug. |
| Iemand anders heeft misschien de sleutel | Stop de hub en vervang de sleutel met `kazami-hub rotate-key --old-key-file`. Oude back-ups open je alleen met de oude sleutel. |
| Er is geen certificaat | Controleer of het adres naar deze machine verwijst en of de poorten 80 en 443 van buiten open zijn, ook in de firewall van je provider. De oorzaak staat in `docker logs kazami-hub`. |
| De link met de code is kwijt | `docker exec kazami-hub kazami-hub setup-code` geeft een nieuwe. |
| De agent noemt `KAZAMI_HUB_PIN` | De hub heeft een andere sleutel: zijn gegevens zijn opnieuw aangemaakt. Voeg de host opnieuw toe of vul de nieuwe vingerafdruk in. |
| Je hebt meer details nodig | **Instellingen → Algemeen → Detailniveau van het log van de hub** geldt tot de hub wordt herstart. |
