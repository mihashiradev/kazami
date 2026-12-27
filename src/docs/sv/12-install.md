---
title: Installera och uppdatera hubben
description: Hur du installerar hubben, skaffar HTTPS, uppdaterar, flyttar hubben till en annan maskin och återfår åtkomsten.
---

Hubben är en enda container. Den behöver ingen databas och inga andra tjänster bredvid sig.

## Vad du behöver

- En Linuxmaskin med Docker: amd64, arm64 eller armv7.
- Lediga portar 80 och 443. Ska hubben gå att nå från internet måste de vara öppna utifrån också.
- En domän som pekar på maskinen. Det går även utan domän, se [HTTPS utan proxy](#https-utan-proxy).

Hur stora resurser som krävs beror på antalet värdar och på hur många mätvärden dina program skickar:

| Belastning | Processor | Minne | Disk för ett dygns data |
| --- | --- | --- | --- |
| Upp till 50 värdar, 50 000 serier, 5 GB loggar per dygn | 1 kärna | 1 GB | cirka 3 GB |
| Upp till 500 värdar, 1 miljon serier, 50 GB loggar per dygn | 8 kärnor | 16 GB | cirka 30 GB |

Multiplicera den sista kolumnen med lagringstiden. En SSD är att föredra. Gamla mätvärden tar mindre plats när de är [utglesade](settings#data).

## Installera med ett kommando

```bash
curl -fsSL https://github.com/mihashiradev/kazami/releases/latest/download/install.sh | sh
```

Skriptet kontrollerar Docker och portarna, frågar efter adressen, skapar nyckeln och startar hubben och en agent för samma server. Till sist skriver det ut en länk med installationskoden: öppna den, ge organisationen ett namn, behåll de funktioner du behöver och skapa ägaren. Serverns diagram visas direkt.

Om något saknas säger skriptet vad du ska göra och ändrar ingenting. Inställningarna ligger i `/opt/kazami`, data i Docker-volymer. Om maskinen bara har en intern adress frågar skriptet `api.ipify.org` efter den yttre. Med `--address` görs inte det anropet.

> **Viktigt.** Skriptet visar `KAZAMI_SECRET_KEY` en enda gång. Förvara en kopia någon annanstans än på den här maskinen: nyckeln krypterar lösenord, tokens och backuper, och utan den går de inte att läsa.

| Parameter | Vad den gör |
| --- | --- |
| `--address hub.example.com` | Anger adressen, så slipper du frågan. |
| `--self-signed` | Hubben signerar själv sitt certifikat. För ett nätverk utan internet. |
| `--no-agent` | Övervaka inte den här servern. |
| `--actions` | Tillåt att serverns containrar startas och stoppas från Kazami, se ”Värdar, tjänster och containrar”. |
| `--smart` | Fråga diskarna om deras hälsa. Agenten får fler rättigheter, se ”Värdar, tjänster och containrar”. |
| `--dir /srv/kazami` | En annan katalog för inställningarna. |
| `--yes` | Ställ inga frågor. |

Parametrarna skrivs efter `sh -s --`: `curl … | sh -s -- --address hub.example.com`.

Skriptet öppnar inte portarna för OTLP via gRPC och syslog: de fungerar utan kryptering. Behöver du dem skapar du `docker-compose.override.yml` i `/opt/kazami` och kör `docker compose up -d` där:

```yaml
services:
  hub:
    command: serve ${KAZAMI_TLS} --https-addr=:8443
    ports:
      - "4317:4317"
      - "514:514/udp"
      - "514:514/tcp"
```

## Installera med Docker Compose för hand

Caddy startar tillsammans med hubben: den hämtar och förnyar certifikatet på egen hand.

1. Ladda ner `docker-compose.yml` och `Caddyfile` från mappen `deploy` i repot och lägg dem i samma katalog.
2. Skapa filen `.env` bredvid dem:

   ```bash
   KAZAMI_SECRET_KEY=   # klistra in resultatet av openssl rand -base64 32
   KAZAMI_PUBLIC_URL=https://hub.example.com
   ```

3. Starta: `docker compose up -d`.
4. Kör `docker compose logs hub` och öppna länken från loggen: installationskoden finns redan i den.

Koden gäller i 24 timmar. `docker compose exec hub kazami-hub setup-code` ger en ny.

> **Viktigt.** Förvara en kopia av `KAZAMI_SECRET_KEY` någon annanstans än på den här maskinen. Den krypterar lösenord, tokens och backuper. Utan nyckeln går de inte att läsa.

## Installera i Kubernetes

```sh
helm upgrade --install kazami oci://ghcr.io/mihashiradev/charts/kazami-hub \
  --namespace kazami --create-namespace \
  --set publicUrl=https://kazami.example.com \
  --set ingress.enabled=true --set ingress.tlsSecret=kazami-tls
```

Hubben körs som en enda podd med en volym. Länken för grundinställningen finns i dess logg, och Helm visar kommandot.

> Chartet skapar själv `KAZAMI_SECRET_KEY` och sparar den i en Secret. Förvara en kopia på en annan plats: utan nyckeln går varken data eller backuper att läsa. Helm skriver ut hur du hämtar den. Nyckeln och volymen finns kvar när chartet uppdateras eller tas bort.

Utan Ingress leder du adressen till tjänsten `kazami`, port 80. Övriga inställningar finns i [values.yaml](https://github.com/mihashiradev/kazami/blob/main/deploy/helm/kazami-hub/values.yaml). Vill du att Kazami ska övervaka själva klustret [ansluter du det](clusters).

## HTTPS utan proxy

Hubben kan själv hämta ett certifikat från Let's Encrypt, utan Caddy eller nginx:

```bash
docker run -d --name kazami-hub --restart unless-stopped \
  -p 80:8080 -p 443:443 -v kazami-data:/var/lib/kazami \
  -e KAZAMI_SECRET_KEY=… -e KAZAMI_PUBLIC_URL=https://hub.example.com \
  docker.io/mihashiradev/kazami-hub:0 serve --tls-autocert
```

Med den här parametern godkänner du villkoren för Let's Encrypt. Port 80 behövs för att kontrollera adressen och för att omdirigera till HTTPS.

### Utan domän

`KAZAMI_PUBLIC_URL` får innehålla serverns publika IP-adress: `https://203.0.113.7`. För IP-adresser utfärdar Let's Encrypt korta certifikat som gäller i 160 timmar. Hubben förnyar dem själv ungefär två dygn innan de går ut, så port 80 måste alltid vara öppen. Om en förnyelse misslyckas utlöses ett inbyggt larm.

### I ett hemnätverk

En publik utfärdare ger inget certifikat för en adress som `192.168.1.5` eller `nas.local`. Byt `--tls-autocert` mot `--tls-self-signed`, så signerar hubben certifikatet själv.

- **Webbläsaren** varnar en gång för att den inte känner till certifikatet.
- **Agenterna** känner igen hubben på nyckelns fingeravtryck. Guiden för att lägga till en värd sätter in det i kommandot, och agenten lämnar inga data till någon annan server. Fingeravtrycket ändras inte när certifikatet förnyas. Så här ser du det: `docker exec kazami-hub kazami-hub tls-pin`.
- **Program** med OTLP och Prometheus behöver certifikatfilen. `docker cp kazami-hub:/var/lib/kazami/certs/hub.crt .` kopierar den. Filen förnyas var åttonde månad.

## Egen proxy

Peka proxyn mot hubbens port 8080 och skicka med headern `X-Forwarded-For`. Stäng av buffring av svar, annars kommer live-loggar och svaren från Kazami AI ryckvis. I nginx heter det `proxy_buffering off`.

Hubben litar på `X-Forwarded-For` från alla privata nätverk. Om det finns maskiner du inte litar på i samma nätverk anger du bara proxyns adress: `--trusted-proxies 10.0.0.5/32`. Åtkomsten per IP-adress och skyddet mot lösenordsgissning bygger på det.

## Portar

| Port | Vad den är till för | Behövs den |
| --- | --- | --- |
| 443 eller 8080 | Gränssnittet, agenterna, OTLP via HTTP och Prometheus | Ja |
| 4317 | OTLP via gRPC | Om dina program skickar så |
| 4318 | OTLP via HTTP utan sökvägen `/otlp` | Om dina program skickar så |
| 514 | Syslog via UDP och TCP | Om du har enheter med syslog |

> **Viktigt.** Portarna 4317, 4318 och 514 fungerar utan kryptering. Öppna dem inte mot internet. Program utanför nätverket kan använda `https://hub.example.com/otlp`.

## Startparametrar

Lägg till dem efter `serve`. `kazami-hub serve --help` visar hela listan.

| Parameter | Vad den gör |
| --- | --- |
| `--memory-limit` | Hur mycket minne hubben får ta: `80%` eller `4GiB`. 80 % som standard. |
| `--trusted-proxies` | Nätverk med proxyer som hubben litar på. |
| `--deny-networks` | Vart hubben inte får ansluta: webhooks, e-post, S3, Prometheus-mål. Praktiskt när inställningarna sköts av personer som inte ska nå ditt nätverk. |
| `--no-update-check` | Fråga inte GitHub om nya versioner. |
| `--metrics-addr` | En adress med mätvärden om hubben själv, för Prometheus. Den har inget lösenord och måste vara stängd utifrån. |
| `--syslog-addr ""` | Stänger av syslog. `--otlp-grpc-addr` och `--otlp-http-addr` stängs av på samma sätt. |

### Spårningar av hubben själv

Om gränssnittet är långsamt kan hubben visa vart tiden tar vägen: den kan skicka spårningar av sitt eget arbete till valfri OTLP-mottagare, även till sig själv. Skapa en [mottagningsnyckel](sources#mottagningsnycklar) och ge hubben två variabler:

```env
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
OTEL_EXPORTER_OTLP_HEADERS=Authorization=Bearer%20<KEY>
```

Efter en omstart dyker tjänsten `kazami-hub` upp under **Spårningar**. Hubben spårar inte hur den tar emot data från agenter och program, så det blir ingen rundgång.

## Uppdatering

En gång om dygnet frågar hubben GitHub om det finns en ny version och visar den för hubbens ägare under **Inställningar → Allmänt → Hubb**. Den berättar ingenting om din hubb och uppdaterar inte sig själv.

1. Läs listan över ändringar.
2. Kontrollera att det finns en färsk backup: **Inställningar → Data och backuper**.
3. Kör installationsskriptet igen: nyckeln, adressen och data finns kvar. Om du installerade för hand kör du `docker compose pull && docker compose up -d`.

Avbrottet är oftast kortare än en minut. Under tiden behåller agenterna sina data och skickar dem efteråt.

Agenten och hubben får ha olika versioner. Skriptet uppdaterar agenten på hubbens server, de andra uppdaterar du var för sig: hämta den nya imagen och skapa containern på nytt med samma kommando som när du lade till värden.

> **Viktigt.** En ny version kan ändra databasen, och då kan den gamla inte öppna den. Enda vägen tillbaka är en backup som gjordes före uppdateringen.

### Kontrollera signaturen

Images och arkiv är signerade. Kontrollera signaturen om du vill vara säker på att det är Kazamis repo som har byggt dem:

```bash
cosign verify docker.io/mihashiradev/kazami-hub:0 \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-identity-regexp '^https://github.com/mihashiradev/kazami/\.github/workflows/release\.yml@refs/tags/v'
```

## Flytta och återställa

Du flyttar hubben genom att återställa den från en backup på den nya maskinen. Du behöver samma `.env` och en tom volym:

```bash
docker compose run --rm -e AWS_ACCESS_KEY_ID=… -e AWS_SECRET_ACCESS_KEY=… \
  hub restore --from s3://kazami-backups/hub --endpoint https://s3.example.com
docker compose up -d
```

Peka sedan om domänen till den nya maskinen. De andra parametrarna finns i [Inställningar och åtkomst](settings#återställ-hubben).

## Om något går fel

| Vad som har hänt | Vad du gör |
| --- | --- |
| Ägaren har glömt lösenordet eller tappat bort sin tvåfaktorsautentisering | `docker compose exec hub kazami-hub reset-owner --disable-mfa` skriver ut en engångslänk. |
| Hubben säger att nyckeln inte passar till data | I `.env` står en annan `KAZAMI_SECRET_KEY`. Sätt tillbaka den tidigare. |
| Någon annan kan ha nyckeln | Stoppa hubben och byt nyckeln med `kazami-hub rotate-key --old-key-file`. Gamla backuper går bara att öppna med den gamla nyckeln. |
| Certifikatet saknas | Kontrollera att adressen leder till den här maskinen och att portarna 80 och 443 är öppna utifrån, även i leverantörens brandvägg. Orsaken står i `docker logs kazami-hub`. |
| Länken med koden är borta | `docker exec kazami-hub kazami-hub setup-code` skriver ut en ny. |
| Agenten nämner `KAZAMI_HUB_PIN` | Hubben har en annan nyckel: dess data har skapats på nytt. Lägg till värden igen eller skriv in det nya fingeravtrycket. |
| Du behöver fler detaljer | **Inställningar → Allmänt → Detaljnivå i hubbens logg** gäller tills hubben startas om. |
