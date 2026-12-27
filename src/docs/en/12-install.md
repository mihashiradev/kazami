---
title: Installing and updating the hub
description: How to install the hub, get HTTPS, update, move the hub to another machine and get access back.
---

The hub is one container. It needs no database or other services next to it.

## What you need

- A Linux machine with Docker: amd64, arm64 or armv7.
- Free ports 80 and 443. To reach the hub from the internet they must be open from outside too.
- A domain that points to this machine. It also works without one, see [HTTPS without a proxy](#https-without-a-proxy).

The resources depend on the number of hosts and on how many metrics your programs send:

| Load | Processor | Memory | Disk for a day of data |
| --- | --- | --- | --- |
| Up to 50 hosts, 50 thousand series, 5 GB of logs a day | 1 core | 1 GB | about 3 GB |
| Up to 500 hosts, 1 million series, 50 GB of logs a day | 8 cores | 16 GB | about 30 GB |

Multiply the last column by the retention period. An SSD is better. Old metrics take less space when they are [downsampled](settings#data).

## Installing with one command

```bash
curl -fsSL https://github.com/mihashiradev/kazami/releases/latest/download/install.sh | sh
```

The script checks Docker and the ports, asks for the address, makes the key and starts the hub and an agent for this same server. At the end it prints a link with the setup code: open it, name the organization, keep the features you need and create the owner. The charts of this server appear at once.

If something is missing, the script says what to do and changes nothing. The settings are in `/opt/kazami`, the data is in Docker volumes. If the machine has only an internal address, the script asks `api.ipify.org` for the outer one; with `--address` there is no such request.

> **Important.** The script shows `KAZAMI_SECRET_KEY` once. Keep a copy away from this machine: it encrypts passwords, tokens and backups, and they cannot be read without it.

| Option | What it does |
| --- | --- |
| `--address hub.example.com` | Sets the address without a question. |
| `--self-signed` | The hub signs its certificate itself. For a network without the internet. |
| `--no-agent` | Do not watch this server. |
| `--actions` | Let people start and stop containers of this server from Kazami, see “Hosts, services and containers”. |
| `--smart` | Ask the disks about their health. The agent gets more rights, see “Hosts, services and containers”. |
| `--dir /srv/kazami` | Another directory for the settings. |
| `--yes` | Ask nothing. |

Options go after `sh -s --`: `curl … | sh -s -- --address hub.example.com`.

The script does not open the ports of OTLP over gRPC and syslog: they work without encryption. If you need them, create `docker-compose.override.yml` in `/opt/kazami` and run `docker compose up -d` there:

```yaml
services:
  hub:
    command: serve ${KAZAMI_TLS} --https-addr=:8443
    ports:
      - "4317:4317"
      - "514:514/udp"
      - "514:514/tcp"
```

## Installing with Docker Compose by hand

Caddy starts together with the hub: it gets and renews the certificate by itself.

1. Download `docker-compose.yml` and `Caddyfile` from the `deploy` folder of the repository and put them in one directory.
2. Create a `.env` file next to them:

   ```bash
   KAZAMI_SECRET_KEY=   # paste the output of openssl rand -base64 32
   KAZAMI_PUBLIC_URL=https://hub.example.com
   ```

3. Start it: `docker compose up -d`.
4. Run `docker compose logs hub` and open the link from the log: it already has the setup code.

The code is valid for 24 hours. `docker compose exec hub kazami-hub setup-code` issues a new one.

> **Important.** Keep a copy of `KAZAMI_SECRET_KEY` away from this machine. It encrypts passwords, tokens and backups. They cannot be read without the key.

## Installing in Kubernetes

```sh
helm upgrade --install kazami oci://ghcr.io/mihashiradev/charts/kazami-hub \
  --namespace kazami --create-namespace \
  --set publicUrl=https://kazami.example.com \
  --set ingress.enabled=true --set ingress.tlsSecret=kazami-tls
```

The hub works as one pod with a volume. The link for the first setup is in its log, Helm shows the command.

> The chart makes `KAZAMI_SECRET_KEY` itself and keeps it in a Secret. Save a copy somewhere else: without the key neither the data nor backups can be read. Helm prints how to get it. An update or removal of the chart leaves the key and the volume.

Without an Ingress, lead the address to the service `kazami`, port 80. Other settings are in [values.yaml](https://github.com/mihashiradev/kazami/blob/main/deploy/helm/kazami-hub/values.yaml). To let Kazami watch the cluster itself, [connect it](clusters).

## HTTPS without a proxy

The hub can get a certificate from Let's Encrypt itself, without Caddy or nginx:

```bash
docker run -d --name kazami-hub --restart unless-stopped \
  -p 80:8080 -p 443:443 -v kazami-data:/var/lib/kazami \
  -e KAZAMI_SECRET_KEY=… -e KAZAMI_PUBLIC_URL=https://hub.example.com \
  docker.io/mihashiradev/kazami-hub:0 serve --tls-autocert
```

With this option you accept the terms of Let's Encrypt. Port 80 is needed to check the address and to redirect to HTTPS.

### Without a domain

`KAZAMI_PUBLIC_URL` may have the public IP address of the server: `https://203.0.113.7`. Let's Encrypt gives short certificates for addresses, for 160 hours. The hub renews them itself about two days before the end, so port 80 must always be open. If a renewal fails, a built-in alert fires.

### In a home network

A public authority gives no certificate for an address like `192.168.1.5` or `nas.local`. Replace `--tls-autocert` with `--tls-self-signed`, and the hub signs the certificate itself.

- **The browser** warns once that it does not know this certificate.
- **Agents** recognize the hub by the fingerprint of its key. The host wizard adds it to the command, and the agent gives no data to any other server. A renewal does not change the fingerprint. To see it: `docker exec kazami-hub kazami-hub tls-pin`.
- **Programs** with OTLP and Prometheus need the file of the certificate. `docker cp kazami-hub:/var/lib/kazami/certs/hub.crt .` copies it. The file is renewed every eight months.

## Your own proxy

Point the proxy to port 8080 of the hub and pass the `X-Forwarded-For` header. Turn off response buffering, otherwise live logs and answers of Kazami AI will arrive in bursts. In nginx it is `proxy_buffering off`.

The hub believes `X-Forwarded-For` from any private network. If there are machines you do not trust in the same network, leave only the address of the proxy: `--trusted-proxies 10.0.0.5/32`. Access by IP and the protection against password guessing depend on it.

## Ports

| Port | What it is for | Do you need it |
| --- | --- | --- |
| 443 or 8080 | The interface, agents, OTLP over HTTP and Prometheus | Yes |
| 4317 | OTLP over gRPC | If your programs send this way |
| 4318 | OTLP over HTTP without the `/otlp` path | If your programs send this way |
| 514 | Syslog over UDP and TCP | If you have devices with syslog |

> **Important.** Ports 4317, 4318 and 514 work without encryption. Do not open them to the internet. Programs outside can use `https://hub.example.com/otlp`.

## Startup options

Add them after `serve`. `kazami-hub serve --help` shows the full list.

| Option | What it does |
| --- | --- |
| `--memory-limit` | How much memory the hub may take: `80%` or `4GiB`. 80% by default. |
| `--trusted-proxies` | Networks of proxies that the hub believes. |
| `--deny-networks` | Where the hub must not connect: webhooks, mail, S3, Prometheus targets. Useful when the settings are managed by people who should not reach your network. |
| `--no-update-check` | Do not ask GitHub about new versions. |
| `--metrics-addr` | An address with metrics of the hub itself for Prometheus. It has no password and must be closed from outside. |
| `--syslog-addr ""` | Turns syslog off. `--otlp-grpc-addr` and `--otlp-http-addr` are turned off the same way. |

### Traces of the hub itself

If the interface is slow, the hub can show where the time goes: it can send traces of its own work to any OTLP receiver, itself included. Create an [ingest key](sources#ingest-keys) and give the hub two variables:

```env
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
OTEL_EXPORTER_OTLP_HEADERS=Authorization=Bearer%20<KEY>
```

After a restart the service `kazami-hub` appears in **Traces**. The hub does not record how it takes data from agents and programs, so nothing goes in circles.

## Updating

Once a day the hub asks GitHub about a new version and shows it to the hub owners in **Settings → General → Hub**. It says nothing about your hub and does not update itself.

1. Read the list of changes.
2. Check that there is a fresh backup: **Settings → Data & backups**.
3. Run the install script again: the key, the address and the data stay. If you installed by hand, run `docker compose pull && docker compose up -d`.

The break is usually shorter than a minute. Agents keep their data meanwhile and send it afterwards.

The agent and the hub may have different versions. The script updates the agent on the server of the hub, update the others separately: pull the new image and create the container again with the command you used to add the host.

> **Important.** A new version may change the database, and then the old one will not open it. The only way back is a backup made before the update.

### Checking the signature

Images and archives are signed. Check the signature if you want to be sure that the Kazami repository has built them:

```bash
cosign verify docker.io/mihashiradev/kazami-hub:0 \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-identity-regexp '^https://github.com/mihashiradev/kazami/\.github/workflows/release\.yml@refs/tags/v'
```

## Moving and restoring

To move the hub, restore it from a backup on the new machine. You need the same `.env` and an empty volume:

```bash
docker compose run --rm -e AWS_ACCESS_KEY_ID=… -e AWS_SECRET_ACCESS_KEY=… \
  hub restore --from s3://kazami-backups/hub --endpoint https://s3.example.com
docker compose up -d
```

Then point the domain to the new machine. The other options are in [Settings and access](settings#restore-the-hub).

## When something goes wrong

| What happened | What to do |
| --- | --- |
| The owner forgot the password or lost the second factor | `docker compose exec hub kazami-hub reset-owner --disable-mfa` prints a one-time link. |
| The hub says that the key does not fit the data | `.env` has another `KAZAMI_SECRET_KEY`. Bring the previous one back. |
| Somebody else may have the key | Stop the hub and replace the key with `kazami-hub rotate-key --old-key-file`. Old backups open only with the old key. |
| There is no certificate | Check that the address leads to this machine and that ports 80 and 443 are open from outside, also in the firewall of your provider. `docker logs kazami-hub` has the reason. |
| The link with the code is lost | `docker exec kazami-hub kazami-hub setup-code` prints a new one. |
| The agent mentions `KAZAMI_HUB_PIN` | The hub has another key: its data was created anew. Add the host again or write the new fingerprint. |
| You need more details | **Settings → General → Detail of the hub log** works until the hub is restarted. |
