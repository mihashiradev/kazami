# Kazami

Kazami watches your servers: metrics, logs and containers of all machines in one place, with alerts, dashboards and an AI assistant that looks at the same data. It is self-hosted: one container for the hub, one small container for every machine.

- **The hub** takes data, keeps it and serves the interface. Metrics, logs and settings are stored inside it, no database is needed next to it.
- **The agent** collects metrics of the machine, its containers and their logs. It only reads and opens no ports.
- **Other sources** can send OTLP, Prometheus remote write and syslog, and the hub can read Prometheus targets itself.

The interface is in English, Ukrainian and Russian.

## Install

You need a Linux machine with Docker and a domain that points to it. [docker-compose.yml](deploy/docker-compose.yml) starts the hub with Caddy, which gets a certificate. The steps are at the top of that file.

Installing without a proxy, updating, backups and moving to another machine are described in the help: [English](src/docs/en/10-install.md), [Українська](src/docs/uk/10-install.md), [Русский](src/docs/ru/10-install.md). The same pages are in the hub under **Help**.

There are no published images before the first release. Build them with `make image agent-image`.

## Develop

Go 1.27+ and Node 22+ are needed.

| Command | What it does |
| --- | --- |
| `make` | Builds the interface, the hub and the agent into `bin/` |
| `node tools/dev-hub.mjs http://localhost:5174` | A hub on this machine with its data in `data/dev` |
| `npm run dev:hub -- --port 5174` | The interface with live reload for that hub |
| `npm run dev` | The interface on made-up data, without a hub |
| `make check` | Linter, tests, dictionaries, types and help |
| `make integration` | Tests with containers, needs Docker |
| `make e2e` | A real hub and agent in a real browser |
| `make loadgen` | Twice the load that the hub must hold, see `deploy/load.sh` |

The API is described in [api/openapi.json](api/openapi.json), changes in [CHANGELOG.md](CHANGELOG.md).

## Release

1. Rename "Unreleased" in `CHANGELOG.md` to `## 1.0.0` and push it.
2. Push the tag: `git tag v1.0.0 && git push origin v1.0.0`. It builds the archives and the images, signs them and makes a draft of the release.
3. Read the draft on GitHub and publish it. Hubs learn about the version within a day.

The images are pushed to the registry at step 2 and are private until the packages are made public.
