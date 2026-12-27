<div align="center">

<a href="https://kazami.mihashira.dev/">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="public/brand/kazami-logo-horizontal-white.svg">
  <img src="public/brand/kazami-logo-horizontal.svg" alt="Kazami" width="320">
</picture>
</a>

**Metrics, logs and containers of all your servers in one place.**<br>
Self-hosted: one container for the hub, one small container for every machine.

[![CI](https://github.com/mihashiradev/kazami/actions/workflows/ci.yml/badge.svg)](https://github.com/mihashiradev/kazami/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/mihashiradev/kazami?label=release&color=0a0a0a)](https://github.com/mihashiradev/kazami/releases/latest)
[![License](https://img.shields.io/badge/license-AGPL--3.0-0a0a0a)](LICENSE)
![Go](https://img.shields.io/badge/Go-1.27+-2b5da3)
![Vue](https://img.shields.io/badge/Vue-3-3d9a5f)

[Website](https://kazami.mihashira.dev/) · [Install](#install) · [Features](#what-it-does) · [Languages](#languages) · [Screenshots](#screenshots) · [Help](src/docs/en/01-start.md) · [API](api/openapi.json) · [Changelog](CHANGELOG.md) · [Contributing](CONTRIBUTING.md)

</div>

![Overview: the state of hosts, containers and alerts](docs/images/overview.webp)

## What it does

Metrics, logs and settings are stored inside the hub, no database is needed next to it.

✅ ready · 🗓️ planned

| Feature | What you get | Status |
| --- | --- | :---: |
| **Hosts and containers** | The agent collects metrics of the machine, its containers and their logs. It only reads and opens no ports. Docker, Docker Swarm and Podman | ✅ |
| **Services** | One program with all its containers: Compose, Swarm, a single container or OTLP. Requests, load and logs on one time axis, without setup. Ready-made charts and rules for PostgreSQL, MySQL, Redis and nginx | ✅ |
| **Control of containers** | Start, stop and restart from the page of a container. Off until you allow it on the server itself, with a right of its own and a record in the audit log | ✅ |
| **Top processes** | Which programs load the machine or a container, now and at any past moment. Arguments of programs stay on the machine unless you allow them | ✅ |
| **Clusters** | Docker Swarm and Kubernetes, also k3s, RKE2 and the managed ones: machines, programs with the needed and the running number of containers, volumes, and why something does not start. One command connects a cluster. Off until you turn it on | ✅ |
| **Hardware** | Health of disks (SMART), RAID arrays and ZFS pools, temperatures, fans, battery and graphics cards of NVIDIA, AMD and Intel | ✅ |
| **Metrics** | PromQL over all your projects, a catalog of metrics and ready-made examples | ✅ |
| **Logs** | Containers, system journals, files and services in one search, with filters and a live stream. Counts, percentiles and top lists over fields of the lines, as widgets, alerts and metrics too | ✅ |
| **Traces** | The path of a request through services with OpenTelemetry: which step was slow or failed, with its logs next to it. A map of durations, search by any attribute, charts of requests and errors without metrics of your own | ✅ |
| **Alerts** | Rules in PromQL and ready-made ones. An alert about a container tells why it fell, with its last line. Silences and routes to Telegram, Slack, Discord, Teams, Mattermost, Matrix, ntfy, Gotify, Pushover, email, webhooks, PagerDuty and incident.io | ✅ |
| **Uptime checks** | Sites, ports, ping, DNS and the end of certificates, asked by the hub or by an agent inside your network. Ready-made alerts and an open status page | ✅ |
| **Phone** | The site is installed on the home screen and shows alerts as notifications, no app store is needed | ✅ |
| **Dashboards** | Graphs, gauges, tables, logs and text, built with a wizard. Saved as files, also for Git | ✅ |
| **Dashboards from Grafana** | The import reads files of Grafana and tells about every panel whether it is carried over in full, in part or not at all, and why. Panels with Prometheus metrics are supported | ✅ |
| **Kazami AI** | An assistant that looks at the same data, shows what it has looked at and changes nothing. Works with your key from Anthropic, OpenAI or Google, or with your own model server | ✅ |
| **MCP server** | Claude, Cursor and other assistants look at metrics, logs, traces, clusters and alerts with a token. They only read | ✅ |
| **Other sources** | OTLP with metrics, logs and traces, Prometheus remote write and syslog. The hub can also read Prometheus targets itself | ✅ |
| **Teams** | Organizations, projects, roles, two-factor sign-in, OpenID Connect and SAML | ✅ |
| **Backups** | The whole hub to any S3-compatible storage, every day | ✅ |
| **SCIM** | People are added and turned off by your identity provider | 🗓️ later |

## Languages

The interface, the messages of the hub and the help are in 15 languages:

English · Čeština · Deutsch · Español · Français · Italiano · Magyar · Nederlands · Polski · Português · Română · Slovenčina · Svenska · Русский · Українська

Everybody chooses their own language, and every channel of notifications has one too. Pictures in the help are in English, Ukrainian and Russian.

Have you found a clumsy word? A correction is welcome, see [CONTRIBUTING.md](CONTRIBUTING.md).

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

**Kazami 0.8.0 is out.** The images are on Docker Hub: [kazami-hub](https://hub.docker.com/r/mihashiradev/kazami-hub) and [kazami-agent](https://hub.docker.com/r/mihashiradev/kazami-agent). What is new is in the [release notes](https://github.com/mihashiradev/kazami/releases/latest).

You need a Linux server with Docker and free ports 80 and 443. A domain is welcome but not required.

```bash
curl -fsSL https://github.com/mihashiradev/kazami/releases/latest/download/install.sh | sh
```

The command always takes the newest release, run it again to update. The script asks for the address, makes the encryption key, starts the hub with an agent for this same server and prints a link. Open it, name your organization and create the owner: the charts of the server are already there. Without a domain the hub gets a certificate for the IP address, in a home network it signs one itself.

Add other machines in **Hosts → Add host**: the wizard gives you one command for each. A whole cluster is connected in **Clusters → Connect a cluster**, once clusters are turned on in the setup wizard or in the settings.

The hub can work in Kubernetes too, there is a [Helm chart](deploy/helm/kazami-hub) for it.

> [!IMPORTANT]
> The script shows `KAZAMI_SECRET_KEY` once. Keep a copy somewhere else: passwords, tokens and backups cannot be read without it.

Do you prefer to do it by hand or behind your own proxy? Take [docker-compose.yml](deploy/docker-compose.yml) with Caddy. All ways to install, updating, backups and moving to another machine are described in the help: [English](src/docs/en/12-install.md), [Українська](src/docs/uk/12-install.md), [Русский](src/docs/ru/12-install.md). The same pages are in the hub under **Help**.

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
