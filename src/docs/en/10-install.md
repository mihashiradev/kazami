---
title: Installing and updating the hub
description: How to install the hub, get HTTPS, update, move the hub to another machine and get access back.
---

The hub is one container. It needs no database or other services next to it.

## What you need

- A Linux machine with Docker: amd64, arm64 or armv7.
- A domain that points to this machine, and open ports 80 and 443.

The resources depend on the number of hosts and on how many metrics your programs send:

| Load | Processor | Memory | Disk for a day of data |
| --- | --- | --- | --- |
| Up to 50 hosts, 50 thousand series, 5 GB of logs a day | 1 core | 1 GB | about 3 GB |
| Up to 500 hosts, 1 million series, 50 GB of logs a day | 8 cores | 16 GB | about 30 GB |

Multiply the last column by the retention period. An SSD is better. Old metrics take less space when they are [downsampled](settings#data).

## Installing with Docker Compose

Caddy starts together with the hub: it gets and renews the certificate by itself.

1. Download `docker-compose.yml` and `Caddyfile` from the `deploy` folder of the repository and put them in one directory.
2. Create a `.env` file next to them:

   ```bash
   KAZAMI_SECRET_KEY=   # paste the output of openssl rand -base64 32
   KAZAMI_PUBLIC_URL=https://hub.example.com
   ```

3. Start it: `docker compose up -d`.
4. Open your address. The wizard asks for the setup code, which is in the log: `docker compose logs hub`.

The code is valid for 24 hours. `docker compose exec hub kazami-hub setup-code` issues a new one.

> **Important.** Keep a copy of `KAZAMI_SECRET_KEY` away from this machine. It encrypts passwords, tokens and backups. They cannot be read without the key.

## HTTPS without a proxy

The hub can get a certificate from Let's Encrypt itself, without Caddy or nginx:

```bash
docker run -d --name kazami-hub --restart unless-stopped \
  -p 80:8080 -p 443:443 -v kazami-data:/var/lib/kazami \
  -e KAZAMI_SECRET_KEY=… -e KAZAMI_PUBLIC_URL=https://hub.example.com \
  ghcr.io/mihashiradev/kazami-hub:1 serve --tls-autocert
```

With this option you accept the terms of Let's Encrypt. Port 80 is needed to check the domain and to redirect to HTTPS.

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

## Updating

Once a day the hub asks GitHub about a new version and shows it to the hub owners in **Settings → General → Hub**. It says nothing about your hub and does not update itself.

1. Read the list of changes.
2. Check that there is a fresh backup: **Settings → Data and backups**.
3. Run `docker compose pull && docker compose up -d`.

The break is usually shorter than a minute. Agents keep their data meanwhile and send it afterwards.

The agent and the hub may have different versions. Update the agent separately: pull the new image and create the container again with the command you used to add the host.

> **Important.** A new version may change the database, and then the old one will not open it. The only way back is a backup made before the update.

### Checking the signature

Images and archives are signed. Check the signature if you want to be sure that the Kazami repository has built them:

```bash
cosign verify ghcr.io/mihashiradev/kazami-hub:1 \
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
| There is no certificate | Check that the domain points to this machine and that ports 80 and 443 are open from outside. |
| You need more details | **Settings → General → Detail of the hub log** works until the hub is restarted. |
