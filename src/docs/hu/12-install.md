---
title: A hub telepítése és frissítése
description: Hogyan telepítheti a hubot, hogyan lesz HTTPS, hogyan frissítheti, költöztetheti másik gépre, és hogyan szerezheti vissza a hozzáférést.
---

A hub egyetlen konténer. Nem kell mellé adatbázis vagy más szolgáltatás.

## Mire van szükség

- Egy Linuxot futtató gép Dockerrel: amd64, arm64 vagy armv7.
- Szabad 80-as és 443-as port. Ha a hubot az internetről is el szeretné érni, kívülről is nyitva kell lenniük.
- Egy domain, amely erre a gépre mutat. Enélkül is működik, lásd [HTTPS proxy nélkül](#https-proxy-nélkül).

Az erőforrásigény a gazdagépek számától függ, és attól, mennyi metrikát küldenek a programok:

| Terhelés | Processzor | Memória | Lemez egynapi adathoz |
| --- | --- | --- | --- |
| Legfeljebb 50 gazdagép, 50 ezer idősor, napi 5 GB napló | 1 mag | 1 GB | körülbelül 3 GB |
| Legfeljebb 500 gazdagép, 1 millió idősor, napi 50 GB napló | 8 mag | 16 GB | körülbelül 30 GB |

Az utolsó oszlopot szorozza meg a megőrzési idővel. Az SSD jobb választás. A régi metrikák kevesebb helyet foglalnak, ha be van kapcsolva a [ritkításuk](settings#adatok).

## Telepítés egyetlen paranccsal

```bash
curl -fsSL https://github.com/mihashiradev/kazami/releases/latest/download/install.sh | sh
```

A szkript ellenőrzi a Dockert és a portokat, megkérdezi a címet, létrehozza a kulcsot, elindítja a hubot, és ugyanerre a szerverre egy ügynököt is. A végén kiír egy hivatkozást a beállítási kóddal: nyissa meg, nevezze el a szervezetet, hagyja bekapcsolva a szükséges funkciókat, és hozza létre a tulajdonost. A szerver grafikonjai azonnal megjelennek.

Ha valami hiányzik, a szkript megírja, mi a teendő, és semmit sem módosít. A beállítások az `/opt/kazami` könyvtárban, az adatok Docker-kötetekben vannak. Ha a gépnek csak belső címe van, a szkript az `api.ipify.org` szolgáltatástól kérdezi meg a külsőt; az `--address` kapcsolóval ez a kérés elmarad.

> **Fontos.** A szkript egyszer írja ki a `KAZAMI_SECRET_KEY` értékét. Őrizze a másolatát ettől a géptől távol: ez titkosítja a jelszavakat, a tokeneket és a mentéseket, és enélkül nem olvashatók.

| Kapcsoló | Mit csinál |
| --- | --- |
| `--address hub.example.com` | Kérdés nélkül megadja a címet. |
| `--self-signed` | A hub saját maga írja alá a tanúsítványát. Internet nélküli hálózathoz. |
| `--no-agent` | Ezt a szervert ne figyelje. |
| `--actions` | A szerver konténerei a Kazamiból indíthatók és leállíthatók, lásd „Gazdagépek, szolgáltatások és konténerek”. |
| `--smart` | Lekérdezi a lemezek állapotát. Az ügynök több jogot kap, lásd „Gazdagépek, szolgáltatások és konténerek”. |
| `--dir /srv/kazami` | Másik könyvtár a beállításoknak. |
| `--yes` | Semmit sem kérdez. |

A kapcsolók az `sh -s --` után állnak: `curl … | sh -s -- --address hub.example.com`.

A gRPC-n fogadott OTLP és a syslog portját a szkript nem nyitja meg: ezek titkosítás nélkül működnek. Ha szüksége van rájuk, hozzon létre egy `docker-compose.override.yml` fájlt az `/opt/kazami` könyvtárban, és futtassa ott a `docker compose up -d` parancsot:

```yaml
services:
  hub:
    command: serve ${KAZAMI_TLS} --https-addr=:8443
    ports:
      - "4317:4317"
      - "514:514/udp"
      - "514:514/tcp"
```

## Kézi telepítés Docker Compose-zal

A hubbal együtt a Caddy is elindul: magától beszerzi és megújítja a tanúsítványt.

1. Töltse le a `docker-compose.yml` és a `Caddyfile` fájlt a repó `deploy` mappájából, és tegye őket egy könyvtárba.
2. Hozzon létre melléjük egy `.env` fájlt:

   ```bash
   KAZAMI_SECRET_KEY=   # illessze be az openssl rand -base64 32 kimenetét
   KAZAMI_PUBLIC_URL=https://hub.example.com
   ```

3. Indítsa el: `docker compose up -d`.
4. Futtassa a `docker compose logs hub` parancsot, és nyissa meg a naplóban lévő hivatkozást: a beállítási kód már benne van.

A kód 24 óráig érvényes. Újat a `docker compose exec hub kazami-hub setup-code` parancs ad ki.

> **Fontos.** Őrizze a `KAZAMI_SECRET_KEY` másolatát ettől a géptől távol. Ez titkosítja a jelszavakat, a tokeneket és a mentéseket. A kulcs nélkül nem olvashatók.

## Telepítés Kubernetesben

```sh
helm upgrade --install kazami oci://ghcr.io/mihashiradev/charts/kazami-hub \
  --namespace kazami --create-namespace \
  --set publicUrl=https://kazami.example.com \
  --set ingress.enabled=true --set ingress.tlsSecret=kazami-tls
```

A hub egyetlen podként fut, egy kötettel. Az első beállítás hivatkozása a naplójában van, a parancsot a Helm kiírja.

> A `KAZAMI_SECRET_KEY` értékét a chart maga hozza létre, és egy Secretben tárolja. Mentse el máshová is: a kulcs nélkül sem az adatok, sem a mentések nem olvashatók. A Helm kiírja, hogyan kérhető le. A chart frissítése vagy eltávolítása után a kulcs és a kötet megmarad.

Ingress nélkül irányítsa a címet a `kazami` szolgáltatás 80-as portjára. A többi beállítás a [values.yaml](https://github.com/mihashiradev/kazami/blob/main/deploy/helm/kazami-hub/values.yaml) fájlban van. Ha a Kazamival magát a klasztert is figyelni szeretné, [csatlakoztassa](clusters).

## HTTPS proxy nélkül

A hub maga is tud tanúsítványt kérni a Let's Encrypttől, Caddy és nginx nélkül:

```bash
docker run -d --name kazami-hub --restart unless-stopped \
  -p 80:8080 -p 443:443 -v kazami-data:/var/lib/kazami \
  -e KAZAMI_SECRET_KEY=… -e KAZAMI_PUBLIC_URL=https://hub.example.com \
  docker.io/mihashiradev/kazami-hub:0 serve --tls-autocert
```

Ezzel a kapcsolóval elfogadja a Let's Encrypt feltételeit. A 80-as port a cím ellenőrzéséhez és a HTTPS-re való átirányításhoz kell.

### Domain nélkül

A `KAZAMI_PUBLIC_URL` a szerver nyilvános IP-címe is lehet: `https://203.0.113.7`. A Let's Encrypt a címekhez rövid, 160 órás tanúsítványokat ad. A hub körülbelül két nappal a lejárat előtt magától megújítja őket, ezért a 80-as portnak mindig nyitva kell lennie. Ha a megújítás nem sikerül, egy beépített riasztás szól.

### Otthoni hálózatban

Az olyan címekhez, mint a `192.168.1.5` vagy a `nas.local`, egyetlen nyilvános kiadó sem ad tanúsítványt. Cserélje le a `--tls-autocert` kapcsolót erre: `--tls-self-signed`, és a hub maga írja alá a tanúsítványt.

- **A böngésző** egyszer figyelmeztet, hogy nem ismeri ezt a tanúsítványt.
- **Az ügynökök** a kulcsának ujjlenyomatáról ismerik fel a hubot. A gazdagép varázslója beleteszi a parancsba, és az ügynök más szervernek nem ad adatot. A megújítás nem változtatja meg az ujjlenyomatot. Így nézheti meg: `docker exec kazami-hub kazami-hub tls-pin`.
- **Az OTLP-t és Prometheust használó programoknak** a tanúsítvány fájljára van szükségük. Kimásolása: `docker cp kazami-hub:/var/lib/kazami/certs/hub.crt .`. A fájl nyolchavonta megújul.

## Saját proxy

Irányítsa a proxyt a hub 8080-as portjára, és adja át az `X-Forwarded-For` fejlécet. Kapcsolja ki a válaszok pufferelését, különben az élő naplók és a Kazami AI válaszai szakaszosan érkeznek. Az nginxben ez a `proxy_buffering off`.

A hub bármelyik belső hálózatból elfogadja az `X-Forwarded-For` fejlécet. Ha ugyanabban a hálózatban olyan gépek is vannak, amelyekben nem bízik, csak a proxy címét hagyja meg: `--trusted-proxies 10.0.0.5/32`. Ettől függ az IP-cím szerinti hozzáférés és a jelszótalálgatás elleni védelem.

## Portok

| Port | Mire való | Szükség van rá? |
| --- | --- | --- |
| 443 vagy 8080 | A felület, az ügynökök, az OTLP HTTP-n és a Prometheus | Igen |
| 4317 | OTLP gRPC-n | Ha a programjai így küldenek |
| 4318 | OTLP HTTP-n, az `/otlp` útvonal nélkül | Ha a programjai így küldenek |
| 514 | Syslog UDP-n és TCP-n | Ha vannak syslogot küldő eszközei |

> **Fontos.** A 4317-es, a 4318-as és az 514-es port titkosítás nélkül működik. Ne nyissa meg őket az internet felé. A külső programok ezt a címet használhatják: `https://hub.example.com/otlp`.

## Indítási kapcsolók

A `serve` után adja meg őket. A teljes listát a `kazami-hub serve --help` mutatja.

| Kapcsoló | Mit csinál |
| --- | --- |
| `--memory-limit` | Mennyi memóriát használhat a hub: `80%` vagy `4GiB`. Alapértelmezés szerint 80%. |
| `--trusted-proxies` | Azoknak a proxyknak a hálózatai, amelyekben a hub megbízik. |
| `--deny-networks` | Hová nem csatlakozhat a hub: webhookok, levelezés, S3, Prometheus-célpontok. Akkor hasznos, ha a beállításokat olyanok kezelik, akik nem érhetik el a hálózatát. |
| `--no-update-check` | Ne kérdezze le a GitHubról az új verziókat. |
| `--metrics-addr` | Egy cím, ahol a Prometheus magának a hubnak a metrikáit olvashatja. Nincs jelszava, ezért kívülről zárva kell lennie. |
| `--syslog-addr ""` | Kikapcsolja a syslogot. Az `--otlp-grpc-addr` és az `--otlp-http-addr` ugyanígy kapcsolható ki. |

### Magának a hubnak a nyomkövetései

Ha a felület lassú, a hub meg tudja mutatni, mire megy el az idő: a saját működésének nyomkövetéseit bármelyik OTLP-fogadónak elküldheti, akár önmagának is. Hozzon létre egy [adatküldési kulcsot](sources#adatküldési-kulcsok), és adjon meg a hubnak két változót:

```env
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
OTEL_EXPORTER_OTLP_HEADERS=Authorization=Bearer%20<KEY>
```

Újraindítás után a **Nyomkövetések** oldalon megjelenik a `kazami-hub` szolgáltatás. Azt, ahogyan az ügynökök és a programok adatait fogadja, a hub nem rögzíti, így semmi sem jár körbe.

## Frissítés

A hub naponta egyszer megkérdezi a GitHubot, van-e új verzió, és a hub tulajdonosainak a **Beállítások → Általános → Hub** részben mutatja meg. Közben semmit sem árul el a hubról, és nem frissíti magát.

1. Olvassa el a változások listáját.
2. Ellenőrizze, hogy van-e friss mentés: **Beállítások → Adatok és mentések**.
3. Futtassa újra a telepítőszkriptet: a kulcs, a cím és az adatok megmaradnak. Kézi telepítésnél futtassa ezt: `docker compose pull && docker compose up -d`.

A kiesés általában egy percnél rövidebb. Az ügynökök közben megőrzik az adataikat, és utólag elküldik őket.

Az ügynök és a hub verziója eltérhet. A hub szerverén futó ügynököt a szkript frissíti, a többit külön frissítse: töltse le az új image-et, és hozza létre újra a konténert azzal a paranccsal, amellyel a gazdagépet felvette.

> **Fontos.** Az új verzió módosíthatja az adatbázist, és ezután a régi már nem tudja megnyitni. Visszatérni csak a frissítés előtt készült mentésből lehet.

### Az aláírás ellenőrzése

Az image-ek és az archívumok alá vannak írva. Ellenőrizze az aláírást, ha biztos akar lenni abban, hogy a Kazami repójában készültek:

```bash
cosign verify docker.io/mihashiradev/kazami-hub:0 \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-identity-regexp '^https://github.com/mihashiradev/kazami/\.github/workflows/release\.yml@refs/tags/v'
```

## Költöztetés és visszaállítás

A hub költöztetéséhez állítsa vissza egy mentésből az új gépen. Ugyanaz az `.env` fájl és egy üres kötet kell hozzá:

```bash
docker compose run --rm -e AWS_ACCESS_KEY_ID=… -e AWS_SECRET_ACCESS_KEY=… \
  hub restore --from s3://kazami-backups/hub --endpoint https://s3.example.com
docker compose up -d
```

Ezután irányítsa a domaint az új gépre. A többi kapcsoló a [Beállítások és hozzáférés](settings#a-hub-visszaállítása) cikkben van.

## Ha valami nem sikerül

| Mi történt | Mi a teendő |
| --- | --- |
| A tulajdonos elfelejtette a jelszavát, vagy elvesztette a második faktort | A `docker compose exec hub kazami-hub reset-owner --disable-mfa` egyszer használható hivatkozást ír ki. |
| A hub azt írja, hogy a kulcs nem illik az adatokhoz | Az `.env` fájlban másik `KAZAMI_SECRET_KEY` van. Tegye vissza az előzőt. |
| A kulcs másnál is meglehet | Állítsa le a hubot, és cserélje le a kulcsot a `kazami-hub rotate-key --old-key-file` paranccsal. A régi mentések csak a régi kulccsal nyithatók meg. |
| Nincs tanúsítvány | Ellenőrizze, hogy a cím erre a gépre mutat-e, és hogy a 80-as és a 443-as port kívülről nyitva van-e, a szolgáltató tűzfalán is. Az ok a `docker logs kazami-hub` kimenetében van. |
| Elveszett a kódot tartalmazó hivatkozás | A `docker exec kazami-hub kazami-hub setup-code` újat ír ki. |
| Az ügynök a `KAZAMI_HUB_PIN` változót említi | A hubnak más a kulcsa: újra létrehozták az adatait. Vegye fel újra a gazdagépet, vagy írja be az új ujjlenyomatot. |
| Több részlet kell | **Beállítások → Általános → A hub naplójának részletessége**: a hub újraindításáig érvényes. |
