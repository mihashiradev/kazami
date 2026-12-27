---
title: Inštalácia a aktualizácia hubu
description: Ako hub nainštalovať, získať HTTPS, aktualizovať ho, presunúť na iný stroj a obnoviť si prístup.
---

Hub je jeden kontajner. Databázu ani iné služby vedľa seba nepotrebuje.

## Čo potrebujete

- Stroj s Linuxom a Dockerom: amd64, arm64 alebo armv7.
- Voľné porty 80 a 443. Ak má byť hub dostupný z internetu, musia byť otvorené aj zvonka.
- Doménu, ktorá smeruje na tento stroj. Dá sa to aj bez nej, pozri [HTTPS bez proxy](#https-bez-proxy).

Nároky závisia od počtu hostov a od toho, koľko metrík posielajú vaše programy:

| Záťaž | Procesor | Pamäť | Disk na deň dát |
| --- | --- | --- | --- |
| Do 50 hostov, 50 tisíc sérií, 5 GB logov denne | 1 jadro | 1 GB | asi 3 GB |
| Do 500 hostov, 1 milión sérií, 50 GB logov denne | 8 jadier | 16 GB | asi 30 GB |

Posledný stĺpec vynásobte dobou uchovávania. Lepší je disk SSD. Staré metriky zaberú menej miesta, keď ich [zriedite](settings#dáta).

## Inštalácia jedným príkazom

```bash
curl -fsSL https://github.com/mihashiradev/kazami/releases/latest/download/install.sh | sh
```

Skript skontroluje Docker a porty, opýta sa na adresu, vytvorí kľúč a spustí hub aj agenta pre tento server. Na konci vypíše odkaz s inštalačným kódom: otvorte ho, pomenujte organizáciu, nechajte zapnuté funkcie, ktoré potrebujete, a vytvorte vlastníka. Grafy tohto servera sa zobrazia hneď.

Ak niečo chýba, skript povie, čo treba urobiť, a nič nezmení. Nastavenia sú v `/opt/kazami`, dáta vo zväzkoch Dockera. Ak má stroj iba internú adresu, skript zistí vonkajšiu cez `api.ipify.org`; s `--address` sa takáto požiadavka neposiela.

> **Dôležité.** Skript zobrazí `KAZAMI_SECRET_KEY` iba raz. Jeho kópiu si uložte mimo tohto stroja: sú ním zašifrované heslá, tokeny a zálohy a bez neho sa nedajú prečítať.

| Voľba | Čo robí |
| --- | --- |
| `--address hub.example.com` | Nastaví adresu bez pýtania. |
| `--self-signed` | Hub si certifikát podpíše sám. Pre sieť bez internetu. |
| `--no-agent` | Tento server sa nebude sledovať. |
| `--actions` | Povolí ľuďom spúšťať a zastavovať kontajnery tohto servera z Kazami, pozri „Hosty, služby a kontajnery“. |
| `--smart` | Zisťuje od diskov ich stav. Agent dostane viac práv, pozri „Hosty, služby a kontajnery“. |
| `--dir /srv/kazami` | Iný adresár pre nastavenia. |
| `--yes` | Na nič sa nepýta. |

Voľby sa píšu za `sh -s --`: `curl … | sh -s -- --address hub.example.com`.

Porty pre OTLP cez gRPC a syslog skript neotvára, lebo fungujú bez šifrovania. Ak ich potrebujete, vytvorte v `/opt/kazami` súbor `docker-compose.override.yml` a spustite tam `docker compose up -d`:

```yaml
services:
  hub:
    command: serve ${KAZAMI_TLS} --https-addr=:8443
    ports:
      - "4317:4317"
      - "514:514/udp"
      - "514:514/tcp"
```

## Ručná inštalácia cez Docker Compose

Spolu s hubom sa spustí Caddy: certifikát získa aj obnovuje sám.

1. Stiahnite `docker-compose.yml` a `Caddyfile` z priečinka `deploy` v repozitári a uložte ich do jedného adresára.
2. Vytvorte vedľa nich súbor `.env`:

   ```bash
   KAZAMI_SECRET_KEY=   # vložte výstup príkazu openssl rand -base64 32
   KAZAMI_PUBLIC_URL=https://hub.example.com
   ```

3. Spustite: `docker compose up -d`.
4. Spustite `docker compose logs hub` a otvorte odkaz z logu, inštalačný kód v ňom už je.

Kód platí 24 hodín. Nový vydá `docker compose exec hub kazami-hub setup-code`.

> **Dôležité.** Kópiu `KAZAMI_SECRET_KEY` si uložte mimo tohto stroja. Sú ním zašifrované heslá, tokeny a zálohy. Bez kľúča sa nedajú prečítať.

## Inštalácia v Kubernetes

```sh
helm upgrade --install kazami oci://ghcr.io/mihashiradev/charts/kazami-hub \
  --namespace kazami --create-namespace \
  --set publicUrl=https://kazami.example.com \
  --set ingress.enabled=true --set ingress.tlsSecret=kazami-tls
```

Hub beží ako jeden pod so zväzkom. Odkaz na prvé nastavenie je v jeho logu, príkaz ukáže Helm.

> Chart vytvorí `KAZAMI_SECRET_KEY` sám a uloží ho do Secretu. Kópiu si uložte aj inam: bez kľúča sa nedajú prečítať dáta ani zálohy. Ako ho získať, vypíše Helm. Pri aktualizácii alebo odstránení chartu kľúč aj zväzok zostanú.

Bez Ingressu nasmerujte adresu na službu `kazami`, port 80. Ďalšie nastavenia sú vo [values.yaml](https://github.com/mihashiradev/kazami/blob/main/deploy/helm/kazami-hub/values.yaml). Ak má Kazami sledovať aj samotný klaster, [pripojte ho](clusters).

## HTTPS bez proxy

Hub vie získať certifikát od Let’s Encrypt sám, bez Caddy alebo nginx:

```bash
docker run -d --name kazami-hub --restart unless-stopped \
  -p 80:8080 -p 443:443 -v kazami-data:/var/lib/kazami \
  -e KAZAMI_SECRET_KEY=… -e KAZAMI_PUBLIC_URL=https://hub.example.com \
  docker.io/mihashiradev/kazami-hub:0 serve --tls-autocert
```

Touto voľbou súhlasíte s podmienkami Let’s Encrypt. Port 80 treba na overenie adresy a na presmerovanie na HTTPS.

### Bez domény

V `KAZAMI_PUBLIC_URL` môže byť verejná IP adresa servera: `https://203.0.113.7`. Pre adresy vydáva Let’s Encrypt krátke certifikáty, na 160 hodín. Hub ich obnovuje sám asi dva dni pred koncom, preto musí byť port 80 stále otvorený. Ak sa obnovenie nepodarí, spustí sa vstavaný alert.

### V domácej sieti

Pre adresu ako `192.168.1.5` alebo `nas.local` verejná autorita certifikát nevydá. Použite namiesto `--tls-autocert` voľbu `--tls-self-signed` a hub si certifikát podpíše sám.

- **Prehliadač** raz upozorní, že tento certifikát nepozná.
- **Agenty** rozpoznajú hub podľa odtlačku jeho kľúča. Sprievodca pridaním hosta ho doplní do príkazu a agent nepošle dáta žiadnemu inému serveru. Obnovením certifikátu sa odtlačok nezmení. Zobrazíte ho príkazom `docker exec kazami-hub kazami-hub tls-pin`.
- **Programy** s OTLP a Prometheus potrebujú súbor s certifikátom. Skopíruje ho `docker cp kazami-hub:/var/lib/kazami/certs/hub.crt .`. Súbor sa obnovuje každých osem mesiacov.

## Vlastná proxy

Nasmerujte proxy na port 8080 hubu a odovzdávajte hlavičku `X-Forwarded-For`. Vypnite ukladanie odpovedí do vyrovnávacej pamäte, inak budú živé logy a odpovede Kazami AI chodiť po dávkach. V nginx je to `proxy_buffering off`.

Hlavičke `X-Forwarded-For` hub dôveruje z každej privátnej siete. Ak sú v tej istej sieti stroje, ktorým nedôverujete, nechajte iba adresu proxy: `--trusted-proxies 10.0.0.5/32`. Závisí od toho prístup podľa IP aj ochrana pred hádaním hesiel.

## Porty

| Port | Na čo slúži | Či ho potrebujete |
| --- | --- | --- |
| 443 alebo 8080 | Rozhranie, agenty, OTLP cez HTTP a Prometheus | Áno |
| 4317 | OTLP cez gRPC | Ak vaše programy posielajú dáta takto |
| 4318 | OTLP cez HTTP bez cesty `/otlp` | Ak vaše programy posielajú dáta takto |
| 514 | Syslog cez UDP a TCP | Ak máte zariadenia so syslogom |

> **Dôležité.** Porty 4317, 4318 a 514 fungujú bez šifrovania. Neotvárajte ich do internetu. Programy zvonka môžu použiť `https://hub.example.com/otlp`.

## Voľby pri spustení

Píšu sa za `serve`. Celý zoznam ukáže `kazami-hub serve --help`.

| Voľba | Čo robí |
| --- | --- |
| `--memory-limit` | Koľko pamäte môže hub využiť: `80%` alebo `4GiB`. Predvolene 80 %. |
| `--trusted-proxies` | Siete proxy serverov, ktorým hub dôveruje. |
| `--deny-networks` | Kam sa hub nesmie pripájať: webhooky, pošta, S3, ciele Prometheus. Hodí sa, ak nastavenia spravujú ľudia, ktorí sa do vašej siete dostať nemajú. |
| `--no-update-check` | Hub sa nebude pýtať GitHubu na nové verzie. |
| `--metrics-addr` | Adresa s metrikami samotného hubu pre Prometheus. Nemá heslo a zvonka nesmie byť dostupná. |
| `--syslog-addr ""` | Vypne syslog. Rovnako sa vypínajú `--otlp-grpc-addr` a `--otlp-http-addr`. |

### Trasy samotného hubu

Ak je rozhranie pomalé, hub vie ukázať, kde sa čas míňa: trasy vlastnej práce môže posielať ľubovoľnému prijímaču OTLP, aj sebe. Vytvorte [kľúč na príjem dát](sources#kľúče-na-príjem-dát) a nastavte hubu dve premenné:

```env
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
OTEL_EXPORTER_OTLP_HEADERS=Authorization=Bearer%20<KEY>
```

Po reštarte sa v sekcii **Trasovanie** zobrazí služba `kazami-hub`. To, ako prijíma dáta od agentov a programov, hub nezaznamenáva, takže sa nič netočí v kruhu.

## Aktualizácia

Raz denne sa hub opýta GitHubu na novú verziu a ukáže ju vlastníkom hubu v časti **Nastavenia → Všeobecné → Hub**. O vašom hube pritom nič neprezradí a sám sa neaktualizuje.

1. Prečítajte si zoznam zmien.
2. Skontrolujte, či máte čerstvú zálohu: **Nastavenia → Dáta a zálohy**.
3. Spustite znova inštalačný skript: kľúč, adresa a dáta zostanú. Ak ste inštalovali ručne, spustite `docker compose pull && docker compose up -d`.

Prerušenie trvá zvyčajne menej ako minútu. Agenty si dáta zatiaľ odložia a pošlú ich potom.

Agent a hub môžu mať rôzne verzie. Skript aktualizuje agenta na serveri s hubom, ostatné aktualizujte zvlášť: stiahnite nový image a vytvorte kontajner znova príkazom, ktorým ste host pridali.

> **Dôležité.** Nová verzia môže zmeniť databázu a stará ju potom neotvorí. Vrátiť sa dá jedine zo zálohy vytvorenej pred aktualizáciou.

### Overenie podpisu

Image a archívy sú podpísané. Ak chcete mať istotu, že vznikli v repozitári Kazami, podpis overte:

```bash
cosign verify docker.io/mihashiradev/kazami-hub:0 \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-identity-regexp '^https://github.com/mihashiradev/kazami/\.github/workflows/release\.yml@refs/tags/v'
```

## Presun a obnovenie

Hub presuniete tak, že ho na novom stroji obnovíte zo zálohy. Potrebujete ten istý `.env` a prázdny zväzok:

```bash
docker compose run --rm -e AWS_ACCESS_KEY_ID=… -e AWS_SECRET_ACCESS_KEY=… \
  hub restore --from s3://kazami-backups/hub --endpoint https://s3.example.com
docker compose up -d
```

Potom nasmerujte doménu na nový stroj. Ďalšie voľby sú v článku [Nastavenia a prístup](settings#obnovenie-hubu).

## Keď sa niečo pokazí

| Čo sa stalo | Čo robiť |
| --- | --- |
| Vlastník zabudol heslo alebo prišiel o druhý faktor | `docker compose exec hub kazami-hub reset-owner --disable-mfa` vypíše jednorazový odkaz. |
| Hub hlási, že kľúč nepatrí k dátam | V `.env` je iný `KAZAMI_SECRET_KEY`. Vráťte predošlý. |
| Kľúč môže mať niekto cudzí | Zastavte hub a vymeňte kľúč príkazom `kazami-hub rotate-key --old-key-file`. Staré zálohy sa otvoria iba starým kľúčom. |
| Chýba certifikát | Skontrolujte, či adresa vedie na tento stroj a či sú porty 80 a 443 otvorené zvonka, aj vo firewalle poskytovateľa. Príčina je v `docker logs kazami-hub`. |
| Odkaz s kódom sa stratil | `docker exec kazami-hub kazami-hub setup-code` vypíše nový. |
| Agent spomína `KAZAMI_HUB_PIN` | Hub má iný kľúč: jeho dáta vznikli nanovo. Pridajte host znova alebo zapíšte nový odtlačok. |
| Potrebujete viac podrobností | **Nastavenia → Všeobecné → Podrobnosť logu hubu** platí do reštartu hubu. |
