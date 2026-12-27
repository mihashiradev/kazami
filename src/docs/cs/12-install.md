---
title: Instalace a aktualizace hubu
description: Jak hub nainstalovat, získat HTTPS, aktualizovat, přesunout na jiný stroj a obnovit přístup.
---

Hub je jeden kontejner. Databázi ani jiné služby vedle sebe nepotřebuje.

## Co potřebujete

- Stroj s Linuxem a Dockerem: amd64, arm64 nebo armv7.
- Volné porty 80 a 443. Pokud má být hub dostupný z internetu, musí být otevřené i zvenku.
- Doménu, která vede na tento stroj. Jde to i bez ní, viz [HTTPS bez proxy](#https-bez-proxy).

Prostředky závisí na počtu hostitelů a na tom, kolik metrik posílají vaše programy:

| Zátěž | Procesor | Paměť | Disk na den dat |
| --- | --- | --- | --- |
| Do 50 hostitelů, 50 tisíc řad, 5 GB logů denně | 1 jádro | 1 GB | asi 3 GB |
| Do 500 hostitelů, 1 milion řad, 50 GB logů denně | 8 jader | 16 GB | asi 30 GB |

Poslední sloupec vynásobte dobou uchovávání. Lepší je SSD. Staré metriky zaberou méně místa, když se [zhušťují](settings#data).

## Instalace jedním příkazem

```bash
curl -fsSL https://github.com/mihashiradev/kazami/releases/latest/download/install.sh | sh
```

Skript zkontroluje Docker a porty, zeptá se na adresu, vytvoří klíč a spustí hub i agenta pro tento server. Na konci vypíše odkaz s kódem pro nastavení: otevřete ho, pojmenujte organizaci, nechte zapnuté funkce, které potřebujete, a vytvořte vlastníka. Grafy tohoto serveru uvidíte hned.

Pokud něco chybí, skript řekne, co udělat, a nic nezmění. Nastavení je v `/opt/kazami`, data ve svazcích Dockeru. Pokud má stroj jen interní adresu, zeptá se skript na vnější u `api.ipify.org`; s volbou `--address` se tento dotaz neposílá.

> **Důležité.** `KAZAMI_SECRET_KEY` skript ukáže jen jednou. Uložte si kopii mimo tento stroj: šifrují se jím hesla, tokeny a zálohy a bez něj je přečíst nejde.

| Volba | Co dělá |
| --- | --- |
| `--address hub.example.com` | Nastaví adresu bez ptaní. |
| `--self-signed` | Hub si certifikát podepíše sám. Pro síť bez internetu. |
| `--no-agent` | Tento server se nebude sledovat. |
| `--actions` | Dovolí lidem spouštět a zastavovat z Kazami kontejnery tohoto serveru, viz „Hostitelé, služby a kontejnery“. |
| `--smart` | Zapne dotazy na stav disků. Agent dostane víc práv, viz „Hostitelé, služby a kontejnery“. |
| `--dir /srv/kazami` | Jiný adresář pro nastavení. |
| `--yes` | Na nic se neptá. |

Volby patří za `sh -s --`: `curl … | sh -s -- --address hub.example.com`.

Porty pro OTLP přes gRPC a pro syslog skript neotevírá: fungují bez šifrování. Pokud je potřebujete, vytvořte v `/opt/kazami` soubor `docker-compose.override.yml` a spusťte tam `docker compose up -d`:

```yaml
services:
  hub:
    command: serve ${KAZAMI_TLS} --https-addr=:8443
    ports:
      - "4317:4317"
      - "514:514/udp"
      - "514:514/tcp"
```

## Ruční instalace přes Docker Compose

Spolu s hubem se spustí Caddy: certifikát získá a obnovuje sám.

1. Stáhněte `docker-compose.yml` a `Caddyfile` ze složky `deploy` v repozitáři a dejte je do jednoho adresáře.
2. Vedle nich vytvořte soubor `.env`:

   ```bash
   KAZAMI_SECRET_KEY=   # vložte výstup openssl rand -base64 32
   KAZAMI_PUBLIC_URL=https://hub.example.com
   ```

3. Spusťte hub: `docker compose up -d`.
4. Spusťte `docker compose logs hub` a otevřete odkaz z logu: kód pro nastavení už v něm je.

Kód platí 24 hodin. Nový vydá `docker compose exec hub kazami-hub setup-code`.

> **Důležité.** Kopii `KAZAMI_SECRET_KEY` mějte mimo tento stroj. Šifrují se jím hesla, tokeny a zálohy. Bez klíče je přečíst nejde.

## Instalace v Kubernetes

```sh
helm upgrade --install kazami oci://ghcr.io/mihashiradev/charts/kazami-hub \
  --namespace kazami --create-namespace \
  --set publicUrl=https://kazami.example.com \
  --set ingress.enabled=true --set ingress.tlsSecret=kazami-tls
```

Hub běží jako jeden pod se svazkem. Odkaz pro úvodní nastavení je v jeho logu, příkaz ukáže Helm.

> `KAZAMI_SECRET_KEY` vytvoří chart sám a uloží ho do Secretu. Kopii si uložte jinam: bez klíče nejde přečíst data ani zálohy. Jak ho získat, vypíše Helm. Při aktualizaci i odebrání chartu klíč a svazek zůstanou.

Bez Ingressu nasměrujte adresu na službu `kazami`, port 80. Další nastavení jsou ve [values.yaml](https://github.com/mihashiradev/kazami/blob/main/deploy/helm/kazami-hub/values.yaml). Pokud má Kazami sledovat i samotný cluster, [připojte ho](clusters).

## HTTPS bez proxy

Certifikát od Let's Encrypt umí hub získat sám, bez Caddy i nginx:

```bash
docker run -d --name kazami-hub --restart unless-stopped \
  -p 80:8080 -p 443:443 -v kazami-data:/var/lib/kazami \
  -e KAZAMI_SECRET_KEY=… -e KAZAMI_PUBLIC_URL=https://hub.example.com \
  docker.io/mihashiradev/kazami-hub:0 serve --tls-autocert
```

Touto volbou souhlasíte s podmínkami Let's Encrypt. Port 80 je potřeba k ověření adresy a k přesměrování na HTTPS.

### Bez domény

V `KAZAMI_PUBLIC_URL` může být veřejná IP adresa serveru: `https://203.0.113.7`. Pro adresy vydává Let's Encrypt krátké certifikáty na 160 hodin. Hub je obnovuje sám asi dva dny před koncem, port 80 proto musí být otevřený pořád. Když se obnovení nepovede, spustí se vestavěný alert.

### V domácí síti

Pro adresu jako `192.168.1.5` nebo `nas.local` žádná veřejná autorita certifikát nevydá. Místo `--tls-autocert` použijte `--tls-self-signed` a hub si certifikát podepíše sám.

- **Prohlížeč** jednou upozorní, že tento certifikát nezná.
- **Agenti** poznají hub podle otisku jeho klíče. Průvodce přidáním hostitele ho vloží do příkazu a agent žádnému jinému serveru data nedá. Obnovením certifikátu se otisk nemění. Zobrazíte ho takto: `docker exec kazami-hub kazami-hub tls-pin`.
- **Programy** s OTLP a Prometheus potřebují soubor s certifikátem. Zkopíruje ho `docker cp kazami-hub:/var/lib/kazami/certs/hub.crt .`. Soubor se obnovuje každých osm měsíců.

## Vlastní proxy

Nasměrujte proxy na port 8080 hubu a předávejte hlavičku `X-Forwarded-For`. Vypněte ukládání odpovědí do bufferu, jinak budou živé logy a odpovědi Kazami AI chodit po dávkách. V nginx je to `proxy_buffering off`.

Hub věří hlavičce `X-Forwarded-For` z kterékoli privátní sítě. Pokud jsou ve stejné síti stroje, kterým nedůvěřujete, nechte jen adresu proxy: `--trusted-proxies 10.0.0.5/32`. Závisí na tom přístup podle IP a ochrana proti hádání hesel.

## Porty

| Port | K čemu je | Potřebujete ho? |
| --- | --- | --- |
| 443 nebo 8080 | Rozhraní, agenti, OTLP přes HTTP a Prometheus | Ano |
| 4317 | OTLP přes gRPC | Pokud tak vaše programy posílají data |
| 4318 | OTLP přes HTTP bez cesty `/otlp` | Pokud tak vaše programy posílají data |
| 514 | Syslog přes UDP a TCP | Pokud máte zařízení se syslogem |

> **Důležité.** Porty 4317, 4318 a 514 fungují bez šifrování. Neotevírejte je do internetu. Programy zvenku mohou používat `https://hub.example.com/otlp`.

## Volby při spuštění

Pište je za `serve`. Úplný seznam ukáže `kazami-hub serve --help`.

| Volba | Co dělá |
| --- | --- |
| `--memory-limit` | Kolik paměti si hub smí vzít: `80%` nebo `4GiB`. Výchozí je 80 %. |
| `--trusted-proxies` | Sítě s proxy, kterým hub věří. |
| `--deny-networks` | Kam se hub nesmí připojovat: webhooky, pošta, S3, cíle Prometheus. Hodí se, když nastavení spravují lidé, kteří se do vaší sítě dostat nemají. |
| `--no-update-check` | Neptat se GitHubu na nové verze. |
| `--metrics-addr` | Adresa s metrikami samotného hubu pro Prometheus. Nemá heslo a zvenku musí být uzavřená. |
| `--syslog-addr ""` | Vypne syslog. Stejně se vypínají `--otlp-grpc-addr` a `--otlp-http-addr`. |

### Trasování samotného hubu

Pokud je rozhraní pomalé, může hub ukázat, kde se tráví čas: trasování vlastní práce umí posílat do kteréhokoli přijímače OTLP, i sám sobě. Vytvořte [klíč pro příjem dat](sources#klíče-pro-příjem-dat) a dejte hubu dvě proměnné:

```env
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
OTEL_EXPORTER_OTLP_HEADERS=Authorization=Bearer%20<KEY>
```

Po restartu se v sekci **Trasování** objeví služba `kazami-hub`. Příjem dat od agentů a programů hub nezaznamenává, takže se nic nezacyklí.

## Aktualizace

Jednou denně se hub zeptá GitHubu na novou verzi a ukáže ji vlastníkům hubu v **Nastavení → Obecné → Hub**. O vašem hubu nic nesděluje a sám se neaktualizuje.

1. Přečtěte si seznam změn.
2. Zkontrolujte, že máte čerstvou zálohu: **Nastavení → Data a zálohy**.
3. Spusťte znovu instalační skript: klíč, adresa a data zůstanou. Pokud jste instalovali ručně, spusťte `docker compose pull && docker compose up -d`.

Přerušení obvykle trvá méně než minutu. Agenti si mezitím data ponechají a odešlou je potom.

Agent a hub mohou mít různé verze. Skript aktualizuje agenta na serveru hubu, ostatní aktualizujte zvlášť: stáhněte nový image a vytvořte kontejner znovu příkazem, kterým jste hostitele přidávali.

> **Důležité.** Nová verze může změnit databázi a stará ji pak neotevře. Vrátit se jde jen ze zálohy vytvořené před aktualizací.

### Ověření podpisu

Image a archivy jsou podepsané. Pokud chcete mít jistotu, že vznikly v repozitáři Kazami, podpis ověřte:

```bash
cosign verify docker.io/mihashiradev/kazami-hub:0 \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-identity-regexp '^https://github.com/mihashiradev/kazami/\.github/workflows/release\.yml@refs/tags/v'
```

## Přesun a obnovení

Hub přesunete tak, že ho na novém stroji obnovíte ze zálohy. Potřebujete stejný `.env` a prázdný svazek:

```bash
docker compose run --rm -e AWS_ACCESS_KEY_ID=… -e AWS_SECRET_ACCESS_KEY=… \
  hub restore --from s3://kazami-backups/hub --endpoint https://s3.example.com
docker compose up -d
```

Pak nasměrujte doménu na nový stroj. Další volby jsou v článku [Nastavení a přístup](settings#obnovení-hubu).

## Když se něco pokazí

| Co se stalo | Co dělat |
| --- | --- |
| Vlastník zapomněl heslo nebo přišel o druhý faktor | `docker compose exec hub kazami-hub reset-owner --disable-mfa` vypíše jednorázový odkaz. |
| Hub hlásí, že klíč nepatří k datům | V `.env` je jiný `KAZAMI_SECRET_KEY`. Vraťte předchozí. |
| Klíč může mít někdo cizí | Zastavte hub a vyměňte klíč příkazem `kazami-hub rotate-key --old-key-file`. Staré zálohy otevřete jen starým klíčem. |
| Chybí certifikát | Zkontrolujte, že adresa vede na tento stroj a že jsou porty 80 a 443 otevřené zvenku, i ve firewallu poskytovatele. Důvod najdete v `docker logs kazami-hub`. |
| Ztratil se odkaz s kódem | `docker exec kazami-hub kazami-hub setup-code` vypíše nový. |
| Agent zmiňuje `KAZAMI_HUB_PIN` | Hub má jiný klíč: jeho data vznikla znovu. Přidejte hostitele znovu, nebo zapište nový otisk. |
| Potřebujete víc podrobností | **Nastavení → Obecné → Podrobnost logu hubu** platí do restartu hubu. |
