---
title: Hosts, services and containers
description: How to add a server and where to find its charts, programs, containers and logs.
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

- **It only reads.** The disks of the server are connected to it without the right to write, and it only asks Docker questions. The agent starts and stops containers only if you [allow it](#control-of-containers) on the server yourself.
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
| `KAZAMI_ACTIONS` | `true` lets people start, stop and restart containers of this server, see below |
| `KAZAMI_DOCKER_SOCKET` | Where to find Docker or Podman, `/var/run/docker.sock` by default |
| `KAZAMI_SCRAPE_ALLOW` | What else the agent may scrape, for example `10.0.5.0/24,10.0.7.3`. By default only its own server. `off` forbids scraping at all |
| `KAZAMI_LOGS_ALLOW` | Other folders where the agent may read files with logs, for example `/srv/shop/logs,/opt/app/logs`. By default only `/var/log`. `off` forbids reading files at all |
| `KAZAMI_CHECKS_ALLOW` | In which other private networks the agent may [check addresses](checks#who-checks), for example `10.0.5.0/24`. `off` forbids checks at all |
| `KAZAMI_PROCESSES` | What to collect about [processes](#processes): `on` is the names of programs, by default; `args` is the arguments too; `off` is nothing |
| `KAZAMI_SMART` | `true` asks the disks about their health. It needs more rights, see below |
| `KAZAMI_WATCH_…` | Whom this agent tells [that the hub itself is down](alerts#if-the-hub-itself-goes-down) |
| `KAZAMI_HUB_CONNECT` | Where to connect instead of the address of the hub, for example `127.0.0.1:443` for an agent next to the hub |

### A server without Docker

The agent is a single program, so it can also run as a systemd service. Put `kazami-agent` into `/usr/local/bin` and the ready service file `kazami-agent.service` into `/etc/systemd/system`, and write the address of the hub and the key into `/etc/kazami-agent.env`. Then run `systemctl enable --now kazami-agent`.

### Podman

The agent sees containers of Podman 4 and newer the same way as containers of Docker. First turn on the Podman socket on the server, and the start of containers after a reboot:

```bash
sudo systemctl enable --now podman.socket podman-restart
```

Then take the command from the wizard, replace `docker run` with `sudo podman run`, and the lines `--restart` and `docker.sock` with these:

```bash
  --restart always \
  --security-opt label=disable \
  -v /run/podman/podman.sock:/var/run/docker.sock:ro \
```

The line `label=disable` is needed where SELinux works: without it the agent isn’t let to the socket. If the agent runs as a systemd service, `KAZAMI_DOCKER_SOCKET=/run/podman/podman.sock` in `/etc/kazami-agent.env` is enough.

**Containers of an ordinary user.** Every user has their own Podman, and the agent looks into one only. Run `systemctl --user enable --now podman.socket` as that user, connect the socket `/run/user/1000/podman/podman.sock` (with the number of the user instead of 1000) and add `--cap-add DAC_OVERRIDE` to the command: without this right the socket of another user can’t be opened.

### Health of disks

The agent sees mdraid arrays and ZFS pools right away: whether an array has lost a disk and whether a rebuild is running. To ask a disk itself about its health (SMART) it needs more rights, so this is off by default.

- **A new host** — turn on **Disk health (SMART)** in the wizard.
- **The server with the hub** — run the installer again with `--smart`.
- **The agent already runs** — remove the container and run the same command with the lines below added. The key and the volume stay the same.

```bash
  --cap-add SYS_RAWIO --cap-add SYS_ADMIN \
  --device-cgroup-rule 'b 8:* r' \
  --device-cgroup-rule 'b 259:* r' \
  --device-cgroup-rule 'c 10:249 r' \
  -e KAZAMI_SMART=true \
```

For the systemd service add `KAZAMI_SMART=true` to `/etc/kazami-agent.env`, run `systemctl edit kazami-agent`, write the lines below and restart the service:

```ini
[Service]
CapabilityBoundingSet=CAP_SYS_RAWIO CAP_SYS_ADMIN
```

> **Important.** `SYS_ADMIN` is a wide right, close to that of a system administrator. The agent only reads with it, but if that is too much for you, leave SMART off: arrays and pools are visible without it.

The agent asks the disks every 10 minutes and doesn't wake those that sleep. While a disk sleeps, you see what it answered last time. With SMART you also get the space and the errors of ZFS pools.

SAS disks and disks behind a hardware RAID controller are not visible. Virtual disks have no health.

### Graphics cards

- **AMD and Intel** work without any settings. For Intel, usage is the share of time when the card was not asleep.
- **NVIDIA** needs the driver and NVIDIA Container Toolkit. Turn on **NVIDIA graphics card** in the wizard or add `--gpus all` to the command. The systemd service needs only the driver with its `nvidia-smi` program.

The agent doesn't wake a card that has fallen asleep: its usage is zero.

## Host page

Open a host from the list to see all of its metrics: CPU, memory, disk, network, Load avg and temperature. If the server has them, also graphics cards, fans and the battery. Pick the chart period at the top of the page (1h, 6h, 24h, 7d); data refreshes automatically.

![Host page: charts and events](host.jpg)

Drag across any chart to select a time range — it's highlighted on every chart, and the **Logs for this window** button opens the host's logs for exactly that period.

The **Zoom in** button shows only that range.

The charts sit one under another on a shared time axis: hover over any of them to see what the rest were doing at that moment. The dotted line is the same time yesterday, or a week ago for ranges longer than a day. If the host went silent, that time is highlighted in red on every chart.

To the right of the charts are the host's events, the containers that load it the most, the state of its disks, the logs that are collected and details about the server.

### Processes

Under the charts of CPU and memory you see which programs loaded the server. Drag across a spike and the list shows who made it, even if it was last night. Without a selection it shows the last five minutes.

- **One line is one program.** Twenty `php-fpm` processes in one container are one line with the number 20.
- **Next to the name** is the container with a link, or the systemd unit.
- **CPU** is the average over the chosen time, 100% is one core. **Memory** is the highest over that time; what the processes of one program share is counted once.
- **Only noticeable ones.** The agent sends the top ten by CPU and the top ten by memory, starting from 1% of a core or 50 MB. If a program is not in the list, it may still be on the server.
- **Short processes**, such as the steps of a build, are seen as the load of the program that started them.

The page of a container has the same list if more than one program works in it. For a dashboard there are the ready metrics **Process CPU** and **Process memory**, and you can ask Kazami AI: "what loaded db-01 at three in the morning?".

By default the agent sends only the names of programs, because arguments may contain passwords. If you need the arguments, set `KAZAMI_PROCESSES=args` on the server itself. The agent hides what looks like a password before it sends anything, but nobody can recognize every secret. `KAZAMI_PROCESSES=off` turns this off. Neither can be changed from the hub.

How much processes read from disks and write to them the kernel tells only with the `SYS_PTRACE` right: add `--cap-add SYS_PTRACE` to the command of the agent. This right allows reading the memory of any program on the server, so don't give it without need.

### Logs from files

Does a program write its logs to a file and not to the stdout of a container? The agent reads those too.

1. Press **Set up** in the **Logs** card on the page of the host.
2. Choose a file among those the agent has found, or press **Add a file** and enter the full path. It may contain `*` and `?`: `/var/log/nginx/*.log`.
3. Check the name: the lines are in **Logs** under it. If it is the name of a service without a container, the lines are on the page of that service too.
4. Save. In half a minute you see next to the file whether the agent reads it and, if not, why.

Kazami reads fields from files of nginx, Postgres and MySQL at once: you can search for `status:>=500` or count lines by `path`. That is the switch under the file, it is needed once.

- **Old lines** aren't sent: only the last hour and then everything new.
- **Rotation** loses no lines. With `copytruncate` don't compress the copy at once (`delaycompress`): the agent reads the last lines from it. After a restart it goes on from the same place.
- **Records of several lines**, such as an error with its stack, come as one line.
- **Compressed files** (`.gz`) and binary files aren't read.
- A host can have up to 20 paths and 100 files.

**Other folders.** The agent reads only `/var/log`: otherwise whoever gets into the hub could read any file of the server. The owner of the server allows other folders, on the server itself:

- **A new host** — enter them in **Folders with logs** in the wizard.
- **The server with the hub** — add the line `KAZAMI_LOGS_ALLOW=/srv/shop/logs` to `/opt/kazami/.env` and run `docker compose up -d` there.
- **An agent that runs already** — remove its container and run the same command with `-e KAZAMI_LOGS_ALLOW=/srv/shop/logs` added. The key and the volume stay the same.

The agent doesn't open a link that leads out of an allowed folder.

### Disks and arrays

The section appears when the agent knows about disks, RAID arrays or ZFS pools. What needs attention comes first.

| State | What it means | What to do |
| --- | --- | --- |
| **healthy** | All good | — |
| **no redundancy** | The array or pool works but won't survive another failure, or the pool has errors | Replace the disk that dropped out |
| **about to fail** | The disk itself says that it's time to replace it | Check the backup and replace the disk |
| **failed** | The array or pool has stopped | Restore the data |
| **not reported** | The disk doesn't tell about its health | — |

Sectors waiting for replacement and unreadable sectors are a bad sign, even if the disk considers itself healthy.

### Moving or removing a host

The **Manage** button at the top of the page is there for people who may change hosts.

- **Project of the host.** New data goes to the chosen project, the old charts stay in the previous one. A choice made here wins over the agent's key: the key only decides at the first connection.
- **Remove host.** The host leaves the lists and its agent stops sending data. Metrics already collected stay until their retention ends.

If you change `KAZAMI_HOSTNAME`, it is still the same host, and old links to it keep working. On charts, data under the old name stays separate.

## Services

A **service** is one program, such as an API or a database, however many containers it has. There is nothing to set up, Kazami finds services by itself:

- **Docker Compose and Podman** — a service of the compose file. Several of its containers on one server are one service.
- **Docker Swarm** — a service of a stack with its containers on all servers.
- **A container without Compose** — a service named after the container.
- **OTLP** — a program that sends its own metrics, logs and traces, by its `service.name`.

The page of a service has requests, the load of all its containers and logs on one time axis. Requests, errors and response time are there if the program sends traces or HTTP metrics over OTLP. Below the charts are frequent errors from the logs, on the right are events, hosts, containers and sources of data. **“2 of 3 containers running”** counts the containers that Kazami has found: a removed one leaves both numbers.

### Metrics of databases and nginx

Kazami recognizes **PostgreSQL**, **MySQL** and MariaDB, **Redis** and Valkey, and **nginx** by the image of a container. They have ready-made charts and rules: connections, queries, cache hits, memory, size of databases.

1. Open the service and press **Connect metrics**.
2. Run the command that is shown. It creates a user who can only read statistics, with a password that is ready. For nginx it is a block of configuration.
3. Press **Check**. If something is wrong, Kazami says it in words: no connection, wrong password, missing right.
4. Press **Show the charts**. The ready-made rules are turned on as well. Each of them covers all programs of this type in the project.

There is nothing to install: the agent on the same host reads the database. Its port does not have to be published either.

- **A program without a container.** In **Services** press **Add a service**, then choose the program and the host.
- **Your own image.** If Kazami has not recognized the program, press its type under the name of the service and choose the right one. The container label `kazami.type=postgres` (`mysql`, `redis`, `nginx`, `none`) does the same.
- **There is an exporter already.** In the window press **Does an exporter collect the metrics already?** and choose its source.
- **Your own charts.** **Copy to dashboards** makes a copy of the page that you can change. The page itself is updated together with Kazami.

#### Where the password is kept

Usually the hub keeps the password encrypted. If that does not suit you, choose **In a file on the host**: put the password in a file in `/etc/kazami/secrets` and give Kazami only the name of the file. The agent reads it and never sends it to the hub. After a change of the password it is enough to correct the file.

#### What the agent can do

- PostgreSQL, MySQL and Redis are read by Prometheus exporters. They are in the image of the agent already and run only while such a database is connected. If the agent runs as a systemd service, unpack the archive `kazami-exporters` of the release into `/usr/local/lib/kazami-agent`.
- An exporter does not get the rights of the agent: files of the server and Docker are closed to it. This needs Linux 5.13 or newer. On kernels before 6.7 its outgoing connections are not limited to the port of the database.
- There are no statistics of single tables: in a big database they are tens of thousands of series. If you need them, run your own postgres_exporter and connect it as a source.
- Your own build of an exporter is set on the server: `KAZAMI_EXPORTER_POSTGRES=/path/to/file`, also `MYSQL` and `REDIS`. It has to be a static binary.

### One service on several servers

Kazami shows the same compose file on two servers as two services: most often these are different programs. If it is one program, click **Join** on the page of the service, and load and charts are shared. **Split by host** takes it back. Old links work in both cases. Swarm services are joined by themselves.

### Linking OTLP data with containers

If a program sends the id of its container (the attribute `container.id`, many SDKs add it), Kazami shows its data on the page of the service by itself. Otherwise open the service of the program, click **Choose its containers** and pick the right one. The icon next to a source removes the link. Your choice wins over the automatic one.

### Services or containers in the menu

The left menu has one of the two lists, the other is on the next tab. Choose it in **Settings → General → Services and containers**, for the whole organization. New organizations start with **Services**. If every program has one container, **Containers** is handier.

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

Click a container to see its details, charts, logs and **Events**: starts, failures and restarts over 30 days. If a container is failing right now, the time since the failure began is highlighted on every chart.

### Control of containers

On its page a container can be **started**, **stopped** and **restarted**. This is off by default: you give the permission on the server itself, and nobody can turn it on from Kazami, not even the owner.

- **A new host**: turn on **Allow control** in the wizard.
- **The server with the hub**: run the installer again with `--actions`.
- **The agent already runs**: remove the container of the agent and run the same command with `-e KAZAMI_ACTIONS=true` added. The key and the volume stay the same.

The buttons are seen by the owner, admins and people whose role has the right **Control of containers**. An engineer doesn’t have it by default. API tokens, Kazami AI and assistants over MCP can’t control containers.

A stop and a restart ask for a second click. Every action gets into the **Audit log**: who did what and when, and if it failed, why. If the agent doesn’t answer within 10 seconds, the order is cancelled and won’t be carried out later.

To forbid this for one container, give it the label `kazami.actions=false`. The hub and the agent already have it. Kazami can’t remove containers, change their settings or open a terminal in them.

> **Important.** With this permission, whoever gets into the hub can stop containers on the server. Turn it on where you really need it, and ask people to turn on sign-in with a code.

### Docker Swarm

Put an agent on every server of the cluster: it sees only the containers of its own server. There is nothing to set up.

- A container is called by its place in the service: `shop_api.2` is the second container of the service `api` from the stack `shop`. When Swarm replaces a container with a new one, its history and charts go on under the same name.
- In **Containers** the grouping **Stack** gathers Swarm stacks and Compose projects, and **Service** gathers all containers of a service.
- Swarm doesn’t restart a failed container but makes a new one. Kazami counts this as a restart, so a restart loop is seen here too.
- Such containers have no control buttons: Swarm would put a new one in place of a stopped one at once. Change the service itself, for example with `docker service update --force shop_api`.
- To see the cluster as a whole, with its servers, the needed number of containers and what does not start, turn on [clusters](clusters). It also tells how to connect Kubernetes.
