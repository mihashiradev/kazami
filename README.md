<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="public/brand/kazami-logo-horizontal-white.svg">
  <img src="public/brand/kazami-logo-horizontal.svg" alt="Kazami" width="320">
</picture>

**Metrics, logs and containers of all your servers in one place.**<br>
Self-hosted: one container for the hub, one small container for every machine.

[![CI](https://github.com/mihashiradev/kazami/actions/workflows/ci.yml/badge.svg)](https://github.com/mihashiradev/kazami/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/license-AGPL--3.0-0a0a0a)](LICENSE)
![Go](https://img.shields.io/badge/Go-1.27+-2b5da3)
![Vue](https://img.shields.io/badge/Vue-3-3d9a5f)

[Install](#install) · [Features](#what-it-does) · [Languages](#languages) · [Screenshots](#screenshots) · [Help](src/docs/en/01-start.md) · [API](api/openapi.json) · [Changelog](CHANGELOG.md) · [Contributing](CONTRIBUTING.md)

</div>

![Overview: the state of hosts, containers and alerts](docs/images/overview.webp)

## What it does

Metrics, logs and settings are stored inside the hub, no database is needed next to it.

✅ ready · 🗓️ planned

| Feature | What you get | Status |
| --- | --- | :---: |
| **Hosts and containers** | The agent collects metrics of the machine, its containers and their logs. It only reads and opens no ports | ✅ |
| **Metrics** | PromQL over all your projects, a catalog of metrics and ready-made examples | ✅ |
| **Logs** | Containers, system journals and services in one search, with filters and a live stream | ✅ |
| **Alerts** | Rules in PromQL, silences and routes to Telegram, Slack, Discord, email, webhooks, PagerDuty and incident.io | ✅ |
| **Dashboards** | Graphs, gauges, tables, logs and text, built with a wizard | ✅ |
| **Kazami AI** | An assistant that looks at the same data, shows what it has looked at and changes nothing. Works with your key from Anthropic, OpenAI or Google, or with your own model server | ✅ |
| **Other sources** | OTLP, Prometheus remote write and syslog. The hub can also read Prometheus targets itself | ✅ |
| **Teams** | Organizations, projects, roles, two-factor sign-in, OpenID Connect and SAML | ✅ |
| **Backups** | The whole hub to any S3-compatible storage, every day | ✅ |
| **Traces** | The path of a request through services, with its logs next to it | 🗓️ 1.1 |
| **Logs from files** | The agent reads files by a mask, not only containers and the journal | 🗓️ 1.1 |
| **Top processes** | What takes the processor and memory of a host | 🗓️ 1.1 |
| **Import and export of dashboards** | Dashboards as JSON files | 🗓️ 1.1 |
| **Kubernetes** | The agent on every node and a Helm chart for the hub | 🗓️ later |
| **SCIM** | People are added and turned off by your identity provider | 🗓️ later |

## Languages

| Language | Interface | Help |
| --- | :---: | :---: |
| English | ✅ | ✅ |
| Ukrainian · Українська | ✅ | ✅ |
| Russian · Русский | ✅ | ✅ |
| German · Deutsch | 🗓️ | 🗓️ |
| French · Français | 🗓️ | 🗓️ |
| Spanish · Español | 🗓️ | 🗓️ |
| Italian · Italiano | 🗓️ | 🗓️ |
| Portuguese · Português | 🗓️ | 🗓️ |
| Polish · Polski | 🗓️ | 🗓️ |
| Dutch · Nederlands | 🗓️ | 🗓️ |

Want to help with a translation? See [CONTRIBUTING.md](CONTRIBUTING.md).

## Screenshots

The data in the pictures is made up.

| Host | Dashboard |
| --- | --- |
| ![Page of a host](docs/images/host.webp) | ![Dashboard of a database](docs/images/dashboard.webp) |
| **Metrics** | **Logs** |
| ![PromQL query and its graph](docs/images/metrics.webp) | ![Search in logs](docs/images/logs.webp) |
| **Alerts** | **Kazami AI** |
| ![Active alerts](docs/images/alerts.webp) | ![Answer of the assistant](docs/images/ai.webp) |

## Install

> [!NOTE]
> There are no published images before the first release. Until then build them with `make image agent-image` and put `kazami-hub:dev` into `docker-compose.yml`.

You need a Linux machine with Docker, a domain that points to it, and open ports 80 and 443.

1. Put [docker-compose.yml](deploy/docker-compose.yml) and [Caddyfile](deploy/Caddyfile) in one directory. Caddy gets a certificate for the domain by itself.
2. Create `.env` next to them:

   ```bash
   KAZAMI_SECRET_KEY=   # paste the output of openssl rand -base64 32
   KAZAMI_PUBLIC_URL=https://hub.example.com
   ```

3. Start it with `docker compose up -d` and open your address. The setup code is in `docker compose logs hub`.
4. Add the first machine in **Hosts → Add host**: the wizard gives you one command for it.

> [!IMPORTANT]
> Keep a copy of `KAZAMI_SECRET_KEY` somewhere else. Passwords, tokens and backups cannot be read without it.

Installing without a proxy, updating, backups and moving to another machine are described in the help: [English](src/docs/en/10-install.md), [Українська](src/docs/uk/10-install.md), [Русский](src/docs/ru/10-install.md). The same pages are in the hub under **Help**.

## Develop

To see the interface on made-up data you need only Node 22+:

```bash
npm ci
npm run dev
```

Building the hub and the agent, tests and the rules for changes are in [CONTRIBUTING.md](CONTRIBUTING.md).

## License

[GNU Affero General Public License 3.0](LICENSE), an open source license. In short:

- You may use Kazami for free, at work too, and change, share and sell it.
- If you share a changed Kazami, or let people use it over a network, offer them its source code under the same license.
- Keep the [LICENSE](LICENSE) and [NOTICE](NOTICE) files, and mark what you have changed.

If you only run Kazami as it is, you do not have to publish anything. The text of the license takes precedence over this summary.
