---
title: Instalarea și actualizarea hubului
description: Cum instalați hubul, obțineți HTTPS, actualizați, mutați hubul pe altă mașină și recăpătați accesul.
---

Hubul este un singur container. Nu are nevoie alături de o bază de date sau de alte servicii.

## De ce aveți nevoie

- O mașină Linux cu Docker: amd64, arm64 sau armv7.
- Porturile 80 și 443 libere. Pentru ca hubul să fie accesibil din internet, ele trebuie deschise și din exterior.
- Un domeniu care duce la această mașină. Se poate și fără, vedeți [HTTPS fără proxy](#https-fără-proxy).

Resursele depind de numărul de hosturi și de câte metrici trimit programele:

| Încărcare | Procesor | Memorie | Disc pentru o zi de date |
| --- | --- | --- | --- |
| Până la 50 de hosturi, 50 de mii de serii, 5 GB de loguri pe zi | 1 nucleu | 1 GB | circa 3 GB |
| Până la 500 de hosturi, 1 milion de serii, 50 GB de loguri pe zi | 8 nuclee | 16 GB | circa 30 GB |

Înmulțiți ultima coloană cu perioada de retenție. Un SSD este mai potrivit. Metricile vechi ocupă mai puțin spațiu dacă sunt [agregate](settings#date).

## Instalare cu o singură comandă

```bash
curl -fsSL https://github.com/mihashiradev/kazami/releases/latest/download/install.sh | sh
```

Scriptul verifică Docker și porturile, întreabă adresa, creează cheia și pornește hubul și un agent pentru același server. La final afișează un link cu codul de instalare: deschideți-l, dați un nume organizației, păstrați funcțiile de care aveți nevoie și creați proprietarul. Graficele acestui server apar imediat.

Dacă lipsește ceva, scriptul spune ce este de făcut și nu schimbă nimic. Setările sunt în `/opt/kazami`, datele sunt în volume Docker. Dacă mașina are numai o adresă internă, scriptul o află pe cea externă de la `api.ipify.org`; cu `--address`, această cerere nu se face.

> **Important.** Scriptul afișează `KAZAMI_SECRET_KEY` o singură dată. Păstrați o copie în afara acestei mașini: cu ea sunt criptate parolele, tokenurile și backupurile, iar fără ea nu pot fi citite.

| Opțiune | Ce face |
| --- | --- |
| `--address hub.example.com` | Setează adresa fără să mai întrebe. |
| `--self-signed` | Hubul își semnează singur certificatul. Pentru o rețea fără internet. |
| `--no-agent` | Nu monitorizează acest server. |
| `--actions` | Permite pornirea și oprirea din Kazami a containerelor de pe acest server, vedeți „Hosturi, servicii și containere”. |
| `--smart` | Întreabă discurile despre starea lor. Agentul primește mai multe drepturi, vedeți „Hosturi, servicii și containere”. |
| `--dir /srv/kazami` | Alt director pentru setări. |
| `--yes` | Nu întreabă nimic. |

Opțiunile se scriu după `sh -s --`: `curl … | sh -s -- --address hub.example.com`.

Scriptul nu deschide porturile pentru OTLP prin gRPC și pentru syslog: ele funcționează fără criptare. Dacă aveți nevoie de ele, creați `docker-compose.override.yml` în `/opt/kazami` și rulați acolo `docker compose up -d`:

```yaml
services:
  hub:
    command: serve ${KAZAMI_TLS} --https-addr=:8443
    ports:
      - "4317:4317"
      - "514:514/udp"
      - "514:514/tcp"
```

## Instalare manuală cu Docker Compose

Odată cu hubul pornește și Caddy: el obține și reînnoiește singur certificatul.

1. Descărcați `docker-compose.yml` și `Caddyfile` din folderul `deploy` al repository-ului și puneți-le în același director.
2. Creați lângă ele un fișier `.env`:

   ```bash
   KAZAMI_SECRET_KEY=   # lipiți rezultatul comenzii openssl rand -base64 32
   KAZAMI_PUBLIC_URL=https://hub.example.com
   ```

3. Porniți: `docker compose up -d`.
4. Rulați `docker compose logs hub` și deschideți linkul din log: conține deja codul de instalare.

Codul este valabil 24 de ore. Unul nou se obține cu `docker compose exec hub kazami-hub setup-code`.

> **Important.** Păstrați o copie a `KAZAMI_SECRET_KEY` în afara acestei mașini. Cu ea sunt criptate parolele, tokenurile și backupurile. Fără cheie nu pot fi citite.

## Instalare în Kubernetes

```sh
helm upgrade --install kazami oci://ghcr.io/mihashiradev/charts/kazami-hub \
  --namespace kazami --create-namespace \
  --set publicUrl=https://kazami.example.com \
  --set ingress.enabled=true --set ingress.tlsSecret=kazami-tls
```

Hubul rulează ca un singur pod cu un volum. Linkul pentru prima configurare este în logul lui, iar comanda o arată Helm.

> Chartul creează singur `KAZAMI_SECRET_KEY` și o păstrează într-un Secret. Salvați o copie în alt loc: fără cheie nu pot fi citite nici datele, nici backupurile. Helm afișează cum o obțineți. La actualizarea sau eliminarea chartului, cheia și volumul rămân.

Fără Ingress, direcționați adresa către serviciul `kazami`, portul 80. Celelalte setări sunt în [values.yaml](https://github.com/mihashiradev/kazami/blob/main/deploy/helm/kazami-hub/values.yaml). Pentru ca hubul Kazami să urmărească și clusterul, [conectați-l](clusters).

## HTTPS fără proxy

Hubul poate obține singur un certificat de la Let's Encrypt, fără Caddy sau nginx:

```bash
docker run -d --name kazami-hub --restart unless-stopped \
  -p 80:8080 -p 443:443 -v kazami-data:/var/lib/kazami \
  -e KAZAMI_SECRET_KEY=… -e KAZAMI_PUBLIC_URL=https://hub.example.com \
  docker.io/mihashiradev/kazami-hub:0 serve --tls-autocert
```

Cu această opțiune acceptați condițiile Let's Encrypt. Portul 80 este necesar pentru verificarea adresei și pentru redirecționarea către HTTPS.

### Fără domeniu

`KAZAMI_PUBLIC_URL` poate conține adresa IP publică a serverului: `https://203.0.113.7`. Pentru adrese, Let's Encrypt dă certificate scurte, de 160 de ore. Hubul le reînnoiește singur cu aproximativ două zile înainte de expirare, așa că portul 80 trebuie să fie mereu deschis. Dacă reînnoirea eșuează, se declanșează o alertă predefinită.

### Într-o rețea de acasă

Pentru o adresă ca `192.168.1.5` sau `nas.local`, o autoritate publică nu dă certificate. Înlocuiți `--tls-autocert` cu `--tls-self-signed`, iar hubul își semnează singur certificatul.

- **Browserul** avertizează o dată că nu cunoaște acest certificat.
- **Agenții** recunosc hubul după amprenta cheii lui. Asistentul de adăugare a unui host o pune în comandă, iar agentul nu trimite date niciunui alt server. Reînnoirea nu schimbă amprenta. O puteți vedea cu `docker exec kazami-hub kazami-hub tls-pin`.
- **Programele** cu OTLP și Prometheus au nevoie de fișierul certificatului. Îl copiați cu `docker cp kazami-hub:/var/lib/kazami/certs/hub.crt .`. Fișierul se reînnoiește o dată la opt luni.

## Propriul proxy

Direcționați proxy-ul către portul 8080 al hubului și transmiteți antetul `X-Forwarded-For`. Dezactivați bufferizarea răspunsurilor, altfel logurile live și răspunsurile Kazami AI vor sosi cu întreruperi. În nginx este `proxy_buffering off`.

Hubul are încredere în `X-Forwarded-For` din orice rețea privată. Dacă în aceeași rețea există mașini în care nu aveți încredere, lăsați numai adresa proxy-ului: `--trusted-proxies 10.0.0.5/32`. De asta depind accesul după IP și protecția împotriva ghicirii parolelor.

## Porturi

| Port | La ce folosește | Este necesar? |
| --- | --- | --- |
| 443 sau 8080 | Interfața, agenții, OTLP prin HTTP și Prometheus | Da |
| 4317 | OTLP prin gRPC | Dacă programele trimit așa |
| 4318 | OTLP prin HTTP, fără calea `/otlp` | Dacă programele trimit așa |
| 514 | Syslog prin UDP și TCP | Dacă aveți dispozitive cu syslog |

> **Important.** Porturile 4317, 4318 și 514 funcționează fără criptare. Nu le deschideți spre internet. Programele din exterior pot folosi `https://hub.example.com/otlp`.

## Opțiuni de pornire

Se adaugă după `serve`. Lista completă o arată `kazami-hub serve --help`.

| Opțiune | Ce face |
| --- | --- |
| `--memory-limit` | Câtă memorie poate ocupa hubul: `80%` sau `4GiB`. Implicit 80%. |
| `--trusted-proxies` | Rețelele de proxy-uri în care hubul are încredere. |
| `--deny-networks` | Unde nu are voie hubul să se conecteze: webhookuri, email, S3, ținte Prometheus. Util când setările sunt administrate de oameni care nu trebuie să ajungă în rețeaua dvs. |
| `--no-update-check` | Nu întreabă GitHub despre versiuni noi. |
| `--metrics-addr` | O adresă cu metricile hubului însuși, pentru Prometheus. Nu are parolă și trebuie să fie închisă din exterior. |
| `--syslog-addr ""` | Dezactivează syslog. La fel se dezactivează `--otlp-grpc-addr` și `--otlp-http-addr`. |

### Trace-urile hubului însuși

Dacă interfața merge greu, hubul poate arăta pe ce se duce timpul: trimite trace-uri despre propria activitate către orice receptor OTLP, inclusiv către el însuși. Creați o [cheie de ingestie](sources#chei-de-ingestie) și dați-i hubului două variabile:

```env
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
OTEL_EXPORTER_OTLP_HEADERS=Authorization=Bearer%20<KEY>
```

După repornire, serviciul `kazami-hub` apare în **Trace-uri**. Hubul nu înregistrează felul în care primește date de la agenți și programe, așa că nimic nu se învârte în cerc.

## Actualizare

O dată pe zi, hubul întreabă GitHub despre o versiune nouă și o arată proprietarilor hubului în **Setări → General → Hub**. Nu transmite nimic despre hubul dvs. și nu se actualizează singur.

1. Citiți lista modificărilor.
2. Verificați dacă există un backup recent: **Setări → Date și backupuri**.
3. Rulați din nou scriptul de instalare: cheia, adresa și datele rămân. Dacă ați instalat manual, rulați `docker compose pull && docker compose up -d`.

Întreruperea durează de obicei mai puțin de un minut. Agenții păstrează între timp datele și le trimit după aceea.

Agentul și hubul pot avea versiuni diferite. Scriptul actualizează agentul de pe serverul hubului, pe ceilalți îi actualizați separat: descărcați imaginea nouă și creați din nou containerul cu comanda cu care ați adăugat hostul.

> **Important.** O versiune nouă poate modifica baza de date, iar cea veche nu o mai poate deschide. Singura cale înapoi este un backup făcut înainte de actualizare.

### Verificarea semnăturii

Imaginile și arhivele sunt semnate. Verificați semnătura dacă vreți să fiți siguri că au fost create de repository-ul Kazami:

```bash
cosign verify docker.io/mihashiradev/kazami-hub:0 \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-identity-regexp '^https://github.com/mihashiradev/kazami/\.github/workflows/release\.yml@refs/tags/v'
```

## Mutare și restaurare

Pentru a muta hubul, restaurați-l dintr-un backup pe mașina nouă. Aveți nevoie de același `.env` și de un volum gol:

```bash
docker compose run --rm -e AWS_ACCESS_KEY_ID=… -e AWS_SECRET_ACCESS_KEY=… \
  hub restore --from s3://kazami-backups/hub --endpoint https://s3.example.com
docker compose up -d
```

Apoi direcționați domeniul către mașina nouă. Celelalte opțiuni sunt în [Setări și acces](settings#restaurarea-hubului).

## Dacă ceva nu merge

| Ce s-a întâmplat | Ce este de făcut |
| --- | --- |
| Proprietarul a uitat parola sau a pierdut al doilea factor | `docker compose exec hub kazami-hub reset-owner --disable-mfa` afișează un link de unică folosință. |
| Hubul spune că cheia nu se potrivește cu datele | În `.env` este altă `KAZAMI_SECRET_KEY`. Puneți-o la loc pe cea dinainte. |
| Cheia ar fi putut ajunge la altcineva | Opriți hubul și înlocuiți cheia cu `kazami-hub rotate-key --old-key-file`. Backupurile vechi se deschid numai cu cheia veche. |
| Nu există certificat | Verificați dacă adresa duce la această mașină și dacă porturile 80 și 443 sunt deschise din exterior, inclusiv în firewallul furnizorului. Cauza este în `docker logs kazami-hub`. |
| S-a pierdut linkul cu codul | `docker exec kazami-hub kazami-hub setup-code` afișează altul. |
| Agentul pomenește `KAZAMI_HUB_PIN` | Hubul are altă cheie: datele lui au fost create din nou. Adăugați hostul încă o dată sau scrieți noua amprentă. |
| Aveți nevoie de mai multe detalii | **Setări → General → Nivelul de detaliu al logului hubului** se aplică până la repornirea hubului. |
