---
title: Hosts and containers
description: How to add a server and where to find its charts, containers and logs.
---

## Host list

**Hosts** shows every machine running the agent. At the top you see how many hosts are online and how many are offline.

![Host list as cards](hosts.jpg)

- **Cards**, **Table** or **Map** — three views of the same list. On the map, each host is a tile colored by the selected metric.
- Filters: by project, **Need attention**, **Offline**. Search matches name, OS, IP and tags.
- A host needs attention if it is silent or if some of its containers are not fine.

The list updates by itself: a failed container shows up in a couple of seconds. A host is **offline** when its agent has sent nothing for 90 seconds.

## Adding a host

Click **Add host** to open a four-step wizard.

1. **Method.** `docker run` — a single command on the server. **Docker Compose** — a service for your compose file. **Your own OTLP source** — if you already run an OpenTelemetry Collector or SDK.
2. **Details.** The host name (usually the same as its hostname) and the project.
3. **Install.** Copy the command and run it on the server. The ingest key is already filled in.
4. **Verify.** Kazami waits for the first data from the agent and tells you when the host appears.

![Add host wizard](add-host.jpg)

> **Important.** The agent needs access to the Docker socket to see containers. If a host has none, you don’t have to give this access: system metrics will come anyway.

### What the agent does

- **It only reads.** The disks of the server are connected to it without the right to write, and it only asks Docker questions: the agent can’t start, stop or change containers.
- **It waits for nothing from outside.** The agent sends data to the hub by itself, so you don’t have to open any ports on the server.
- **It keeps data while the connection is down.** While the hub is away, the agent writes data to the disk (up to 256 MB) and sends it when the connection is back. That is what the `kazami-agent` volume in the command is for, so don’t remove it.

A disk that was connected after the agent had started appears on the graphs after `docker restart kazami-agent`.

### Agent settings

They are environment variables in the command. Only the first two are required.

| Variable | Meaning |
| --- | --- |
| `KAZAMI_HUB` | Address of the hub |
| `KAZAMI_TOKEN` | The key from the wizard |
| `KAZAMI_HOSTNAME` | Name of the host in Kazami; without it, the hostname of the server |
| `KAZAMI_TAGS` | Tags separated by commas, up to eight |
| `KAZAMI_PROJECT` | Short name of the project if the key has none |
| `KAZAMI_BUFFER_MB` | How much disk space to use while the hub is away, 256 by default |
| `KAZAMI_CA_FILE` | A file with the certificate of your own authority if the hub uses one |
| `KAZAMI_HUB_PIN` | Fingerprint of the key of a hub that has signed its certificate itself |
| `KAZAMI_HUB_CONNECT` | Where to connect instead of the address of the hub, for example `127.0.0.1:443` for an agent next to the hub |

### A server without Docker

The agent is a single program, so it can also run as a systemd service. Put `kazami-agent` into `/usr/local/bin` and the ready service file `kazami-agent.service` into `/etc/systemd/system`, and write the address of the hub and the key into `/etc/kazami-agent.env`. Then run `systemctl enable --now kazami-agent`.

## Host page

Open a host from the list to see all of its metrics: CPU, memory, disk, network, Load avg and temperature. Pick the chart period at the top of the page (1h, 6h, 24h, 7d); data refreshes automatically.

![Host page: charts and containers](host.jpg)

Drag across any chart to select a time range — it's highlighted on every chart, and the **Logs for this window** button opens the host's logs for exactly that period.

The **Zoom in** button shows only that range.

### Moving or removing a host

The **Manage** button at the top of the page is there for people who may change hosts.

- **Project of the host.** New data goes to the chosen project, the old charts stay in the previous one. A choice made here wins over the agent's key: the key only decides at the first connection.
- **Remove host.** The host leaves the lists and its agent stops sending data. Metrics already collected stay until their retention ends.

If you change `KAZAMI_HOSTNAME`, it is still the same host, and old links to it keep working. On charts, data under the old name stays separate.

## Containers

At the bottom of the host page are its containers with key metrics. For a list across all hosts, go to **Containers**.

Container states:

| State | What it means |
| --- | --- |
| **Running** | All good. |
| **Unhealthy** | The container is running, but its healthcheck is failing. |
| **Restart loop** | The container keeps crashing and restarting. |
| **Exited** | The container stopped with an error. |
| **Stopped** | The container finished without an error or was stopped by hand. |
| **Offline** | The agent on the host isn't responding, so the state is unknown. |

A restart loop means three or more restarts in 10 minutes. The **Restarts** column shows how many there were in the last hour.

A failed container tells why it failed: the exit code, a lack of memory and the last line of its output. If that line must not be shown, give the container the label `kazami.logs=false`.

A removed container leaves the lists at once. One that failed and was removed stays for another day, so that you don't miss it.

Click a container to see its details, charts, logs and **Events**: starts, failures and restarts over 30 days.
