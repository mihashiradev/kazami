---
title: Hosts and containers
description: How to add a server and where to find its charts, containers and logs.
---

## Host list

**Hosts** shows every machine running the agent. At the top you see how many hosts are online and how many are offline.

![Host list as cards](hosts.jpg)

- **Cards**, **Table** or **Map** — three views of the same list. On the map, each host is a tile colored by the selected metric.
- Filters: by project, **Need attention**, **Offline**. Search matches name, OS, IP and tags.

## Adding a host

Click **Add host** to open a four-step wizard.

1. **Method.** `docker run` — a single command on the server. **Docker Compose** — a service for your compose file. **Your own OTLP source** — if you already run an OpenTelemetry Collector or SDK.
2. **Details.** The host name (usually the same as its hostname) and the project.
3. **Install.** Copy the command and run it on the server. The ingest key is already filled in.
4. **Verify.** Kazami waits for the first data from the agent and tells you when the host appears.

![Add host wizard](add-host.jpg)

> **Important.** The agent needs access to the Docker socket to see containers. If the host runs no containers, you can skip this — system metrics will still come in.

## Host page

Open a host from the list to see all of its metrics: CPU, memory, disk, network, Load avg and temperature. Pick the chart period at the top of the page (1h, 6h, 24h, 7d); data refreshes automatically.

![Host page: charts and containers](host.jpg)

Drag across any chart to select a time range — it's highlighted on every chart, and the **Logs for this window** button opens the host's logs for exactly that period.

## Containers

At the bottom of the host page are its containers with key metrics. For a list across all hosts, go to **Containers**.

Container states:

| State | What it means |
| --- | --- |
| **Running** | All good. |
| **Unhealthy** | The container is running, but its healthcheck is failing. |
| **Restart loop** | The container keeps crashing and restarting. |
| **Exited** | The container stopped with an error. |
| **Offline** | The agent on the host isn't responding, so the state is unknown. |

Click a container to see its details, stats and logs.
