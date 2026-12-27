# Changelog

## 0.8.0 — 2026-12-27

### Images on Docker Hub

- The images are public: `docker.io/mihashiradev/kazami-hub` and `docker.io/mihashiradev/kazami-agent`. The commands of the UI, the install script, the charts and the manifest for Kubernetes take them from there. A hub built from the sources offers the agent `latest`; for an agent of your own there is `--agent-image`.
- **Hosts → Add host** can copy the `docker run` command as one line.

### The hub is down

- An agent on another server tells people when the hub itself stops answering, and when it is back. Set `KAZAMI_WATCH_TELEGRAM_TOKEN` and `KAZAMI_WATCH_TELEGRAM_CHAT`, or `KAZAMI_WATCH_WEBHOOK`, for one or two agents. It is off until you do.
- **Hosts → Add host** makes the command: tick channels of notifications that you have already, or enter another address. All types but mail work. Giving a channel to an agent needs the right to change channels and is recorded in the audit log.
- The API: `POST /orgs/{org}/channels/give`, only for people, not for tokens.
- `kazami-agent watch-test` sends a test message.

### Languages

- The interface, letters, alerts and the help are also in Czech, Dutch, French, German, Hungarian, Italian, Polish, Portuguese, Romanian, Slovak, Spanish and Swedish, 15 languages in all. Choose yours in the profile, in "Settings → General" or in the setup wizard; a new browser starts with its own language.
- A channel of notifications can write in any of them.
- A page loads only the texts and the help of its own language.

## 0.7.0 — 2026-12-26

### Dashboards from Grafana

- **Dashboards → Import** takes files of Grafana, both the older format and the new one (V2). Before anything is saved, you see what happened to every panel: it is imported in full, in part, or left out, and why.
- A dashboard with more than 60 widgets is divided into several by its own sections.
- Metrics from a file that Kazami does not have yet are listed with the exporter that writes them.
- A variable of a dashboard can offer the values of any label, and depend on the variables before it.
- The widget **Heading** names a section of a dashboard. Titles of widgets may have variables in them.
- `$range` in a query is the whole period on the screen. A name before a letter is written as `${name}`.
- Whole numbers are shown without a fraction: 12, not 12.0.
- The API: `POST /dashboards/values`, and the import tells about panels in the field `grafana`.

### Clusters: Kubernetes

- Kubernetes in the section **Clusters**: the plain one, k3s, RKE2 and those of clouds. Nodes, programs with the needed and the running number of pods, what does not start and why, volumes and how full they are, scheduled jobs and their last run.
- One Helm command from **Clusters → Connect a cluster** installs an agent on every node and one for the cluster. There is also a ready file for `kubectl`. The agent only reads, and has no access to Secrets and ConfigMaps. GKE Autopilot, EKS Fargate and OpenShift have settings of their own.
- A Helm chart of the hub: one pod with a volume.
- New ready rules: an image cannot be downloaded, an update is stuck, a volume is filling up, a job has failed.
- Alerts about containers and services tell why: the reason, the exit code and the last line of the program. Webhooks have it in the field `cause`.
- Kazami AI and MCP have the tool `get_clusters`.
- A container is called by the number of its place, like `shop_api.1`, and not by its random pod. Charts go on after every update, and the storage does not grow.
- If a new version does not start while the old one works, the page says that the update is stuck and why.
- Warnings of Kubernetes are kept among the logs. Lines of a pod have its name and namespace.

### Fixed

- The commands of a released hub named the image `kazami-agent:dev`.

### Clusters: Docker Swarm

- The section **Clusters** shows Docker Swarm as a whole: servers with their roles, services with the needed and the running number of containers, what does not start and why, events and volumes. A service without a single container is seen too.
- It is off by default. Turn it on in the setup wizard or in "Settings → Data", in the block **Features**. While it is off, agents ask nothing about clusters.
- If agents are on the servers already, the cluster appears by itself: one agent on a manager is enough. Otherwise one command installs the agent on every server of the cluster.
- Four rules are ready: no server for a service, a container keeps crashing, a service is not at full strength, a server does not respond. A usual update raises no alert.
- A server that was taken out of the cluster and turned off leaves the list of hosts without an alert, and comes back by itself.
- The agent never sends environment variables of services.

## 0.6.0 — 2026-12-26

### Top processes

**Read before updating**

- After an update the agent sends the names of the programs that load the machine, with their CPU, memory and number. Arguments are not sent. `KAZAMI_PROCESSES=off` on the machine turns this off. It adds up to about 90 series to a host.

**New**

- The page of a host tells which programs loaded it, right under the charts of CPU and memory. Drag over a spike to see who made it, also days later. The page of a container has the same list if more than one program works in it.
- `host_process_cpu_percent`, `host_process_memory_bytes` and `host_process_count` have the labels `process`, `container` and `service`. Dashboards have ready metrics for them.
- Kazami AI and the MCP server have the tool `top_processes`.
- `KAZAMI_PROCESSES=args` on the machine allows arguments too, the agent hides what looks like a password. With the right `SYS_PTRACE` disk reads and writes are collected as well.

### Export and import of dashboards

- A dashboard is saved as a file from its menu, all visible ones at once from the list. The file has no authors, ids of the organization or data.
- **Import** takes a file, a file dropped on the page or pasted text. Before saving you see the dashboard on your own data and the names from the file that you do not have. For a project, host, container, service or log source choose your own or show all.
- A dashboard with the same name can be replaced. The audit log shows what has changed.
- A file from a newer Kazami is refused with the reason.
- The API has export and import with a dry run, so dashboards can be kept in Git: see "Metrics, logs, traces and dashboards" in the help.

### Features of the hub

- The setup wizard has a step **Features**: keep traces and uptime checks or turn them off. Everything is chosen already, so one button passes the step.
- Later the owner of the hub changes this in "Settings → Data and backups", in the block **Features**.
- With checks off the hub and the agents ask nobody. The section, the ready rules, the search results and the tool of Kazami AI are gone, open alerts of checks close without a message about recovery, and status pages say that they are off. The settings and the history stay.
- After an update checks stay on.

### Traces

**Read before updating**

- The hub now takes traces over OTLP and keeps them for 7 days. Programs that were sending them all along start to take disk space. The owners of the hub can turn traces off in "Settings → Data and backups", then programs get a refusal as before.
- Spans of requests give the metrics `traces_spanmetrics_calls_total` and `traces_spanmetrics_duration_seconds`, which add series to a project. At most 200 names of operations are counted, the rest become `other`. If a Collector sends such metrics itself, the hub does not count them.

**New**

- The section **Traces** has a map of requests by time and duration, a list and a summary of operations. Drag over the map to see only the slow or the failed ones. Search knows words, attributes, comparisons such as `duration:>500ms` and exclusions.
- The page of a trace has all steps on one time axis, how long every service worked itself, the error and attributes of a step, and the log lines of the request.
- A log line with `trace_id` opens its trace, and a part of a chart of a service opens the requests of that time.
- A service has charts of requests, errors and response time as soon as it sends traces, without HTTP metrics of its own.
- A request that went through a project you have no access to shows its open part and marks the gap.
- Kazami AI and the MCP server search traces and read them. Secrets in attributes are masked, and the switch for log lines now covers traces too.
- Traces are kept for 1, 3, 7 or 14 days. They are not in backups until you turn it on.
- The hub can send traces of its own work, to itself too: set `OTEL_EXPORTER_OTLP_ENDPOINT`. It is off by default.

**Fixed**

- Commands such as `kazami-hub backup` and `restore` did not find the hub by a relative `--data-dir`.

### Uptime checks and the status page

- Checks ask a site, a port, an address or a DNS record every half a minute. The list shows the state, the last 30 days, the response time and how long the certificate has left. The page of a check has the parts of the response time, 90 days and every failure with its reason.
- The hub or any agent asks, so private addresses can be checked too. An agent asks the internet, its own machine and the networks it is connected to. `KAZAMI_CHECKS_ALLOW` on the machine allows other private networks, `off` forbids checks.
- Two rules are on from the start, also in organizations that exist: an address does not answer, a certificate ends soon. An outage reaches people within a minute.
- A status page is open to everybody who has the link and shows only names, states, days and times of failures.
- Checks are in search, in Kazami AI and the MCP server, in the audit log and in metrics as `probe_*`.
- Agents have to be updated before they can check addresses.

### Logs from files

- The agent reads files with logs, by a path or a mask such as `/var/log/nginx/*.log`. Choose them in the card **Logs** on the page of the host: the agent offers the files it has found and tells about every path whether it is read and why not.
- Rotation by renaming and by copying loses no lines, and after a restart the agent goes on from the same place. Records of several lines come as one, the time is taken from the line.
- Lines of nginx, PostgreSQL and MySQL are split into fields with ready patterns, which are also offered in the window "Fields from the line".
- The agent reads only `/var/log`. `KAZAMI_LOGS_ALLOW` on the machine allows other folders, `off` forbids reading files. Links that lead out of an allowed folder are not followed.
- A restart of the agent no longer repeats the last second of logs, of containers too.
- Files are a type of source of their own in search, counts, alerts, widgets and metrics from logs.
- Agents have to be updated before they can read files.

## 0.5.0 — 2026-12-26

### Databases and nginx

- Kazami recognizes PostgreSQL, MySQL and MariaDB, Redis and Valkey, and nginx, and offers to connect their metrics on the page of the service. It shows a command that creates a user who can only read statistics, checks the access in words and draws ready-made charts.
- The exporters are in the image of the agent and run only while a database is connected. They do not get the rights of the agent. For the systemd service there is an archive `kazami-exporters`.
- The password is kept encrypted on the hub or in a file on the server, which the hub never sees.
- Ready-made rules for every type are turned on with one switch: one rule covers all programs of a type in a project.
- A program that runs without a container can be added by hand, and the type of a service can be chosen by hand or with the label `kazami.type`.
- The page of a type can be copied to dashboards. The charts also work with an exporter that you run yourself.
- Agents have to be updated before they can read databases.

### Services

**Read before updating**

- Metrics of containers, counts of logs and OTLP data get the label `service`. An alert that is firing during the update may be sent once more, because its labels are different now. A label `service` that a program sends itself over OTLP becomes `exported_service`.
- The menu of organizations that exist keeps **Containers**, services are on the next tab. Change it in "Settings → General".

**New**

- A service is one program with all its containers: a service of Compose, Swarm or Podman, a single container or a program that sends OTLP. Nothing has to be set up.
- The page of a service has requests by status code, errors, response time, the load of its containers and logs on one time axis, with events, frequent errors and where the data comes from.
- A Swarm service on several servers is one service. The same Compose service on several servers can be joined by hand and split again, old links go on working.
- OTLP data finds its containers by the container id. Without it the containers are chosen on the page of the service.
- Search and Kazami AI know services, joining and linking are in the audit log.

### The agent reads /metrics

- The agent scrapes `/metrics` of programs on its server: a container by its inner address or an address such as `127.0.0.1:9100`. No port has to be opened, and metrics are not lost while the hub is away. Choose it in the wizard of sources or in the settings of a source.
- The labels `kazami.scrape.port` and `kazami.scrape.path` of a container make a source by themselves. Kazami recognizes known exporters and offers to connect them.
- The agent reads only its own server. `KAZAMI_SCRAPE_ALLOW` on the machine allows other networks, `off` forbids scraping. Metadata addresses of clouds are always closed.
- A new ready rule and a template tell when a program gives no metrics. Organizations that exist already add it from the template.
- The settings of a scraped source can be changed after it is made, with a password or a token.

## 0.4.0 — 2026-12-23

### Installation, security, hardware and counts in logs

**Read before updating**

- Everybody who signs in through SSO has to do it once more.
- An organization that allows only SSO accepts only its own identity provider: being signed in through the provider of another organization is not enough.
- After a password change the link with SSO has to be confirmed again.
- The mail server of the organization that was created first is changed only by its owners: the hub sends its own letters through it.
- In other organizations the address of a syslog device is set by the owners of the hub. A network that is too wide needs rights in the whole organization.
- People who manage only a project can no longer invite people from outside the organization.
- A key of one project cannot take over a host that works in another project.
- Requests with more than a million points, labels or lines and histograms with more than 500 buckets are refused. The step of a query is at least a second.
- Syslog devices that the hub does not know are disconnected when unknown sources are turned off.
- `POST /setup/apply` takes only the organization and the owner, `/setup/check/*` is gone: mail, SSO, backups and Kazami AI are set up in the settings.

**New**

- Start, stop and restart of containers from their page. It is off by default and is allowed only on the machine: in the wizard, with `install.sh --actions` or with `KAZAMI_ACTIONS=true` of the agent. Owners and admins have the right, other roles get it separately, API tokens and AI never do. Everything is in the audit log. The label `kazami.actions=false` protects a container.
- Docker Swarm: a container is called by its place in the service, so its history goes on when Swarm replaces it. Containers are grouped by stack and by service. A new container instead of a failed one counts as a restart.
- Podman is checked and described in the help. A container that somebody has stopped is not shown as failed any more.
- Hardware of hosts: health of disks (SMART), mdraid arrays, ZFS pools, fans, battery and graphics cards of NVIDIA, AMD and Intel. The host page has a list of disks and arrays, new organizations get an alert on a broken one. SMART is off by default, because it needs more rights: turn it on in the wizard, with `install.sh --smart` or as the help tells.
- Results of counts: a query is saved for yourself, a project or everybody, put on a dashboard, watched by an alert (`p95(took)` over 2 seconds) or turned into a metric that is counted as lines arrive and outlives them. A result is saved as CSV or JSON. Kazami AI and MCP assistants count lines with `logs_count`.
- Counts in logs: `level:error | count by name`, `status:>=500 | top 10 path`, `name:api | p95(duration_ms) by path every 5m`. The steps are written after `|` or picked in a builder. The result is a number, bars, a table or lines over time, and a row opens the logs behind it.
- Fields from lines: JSON and `key=value` pairs are read by themselves, for plain text the parts of a line are marked with the mouse. Fields work in filters (`status:>=500`, `path:=/cart`) and counts, in old lines too.
- A query builder for metrics: metric, conditions, function and grouping instead of PromQL.
- An MCP server at `/mcp`: Claude, Cursor and other assistants look at hosts, metrics, logs and alerts with an API token. They cannot change anything, and see logs, secrets and addresses only as the settings of Kazami AI allow.
- New channels: Microsoft Teams, Mattermost, Matrix, ntfy, Gotify and Pushover.
- Notifications on a phone or a computer, even when Kazami is closed. Everybody turns them on in the profile for each device. Kazami can be installed on the home screen. The hub needs HTTPS with a certificate that browsers trust.
- One command installs the hub with an agent for the same server: `install.sh` in the release. It makes the key, asks for the address and prints a link with the setup code. Run it again to update.
- The hub works without a domain. `--tls-autocert` also gets certificates for IP addresses and renews them every few days, `--tls-self-signed` is for a private network: agents know the hub by the fingerprint of its key (`KAZAMI_HUB_PIN`).
- A built-in alert tells when the certificate of the hub is not renewed.
- The setup wizard asks only for an organization and an owner. The Overview has a list of what else to set up.
- Alerts on logs: words and phrases such as `connection reset` or `5**`, how many lines and within what time. The notification has the line and a link to the logs around it.
- A dark theme. It is turned on in the menu with your name, and may follow the theme of the computer.
- The hub gets a certificate from Let's Encrypt itself with `--tls-autocert`, no reverse proxy is needed.
- Once a day the hub asks GitHub whether there is a new version and shows it to its owners. It says nothing about itself. `--no-update-check` turns this off.
- The owners of the hub change how detailed its log is without a restart.
- A built-in alert tells when the hub refuses data of a key.
- `--deny-networks` lists the networks that the hub must not connect to.
- Metrics of the hub itself: time of requests, notifications, tokens of Kazami AI and the last good backup. On `--metrics-addr` there are also profiles for the same machine.
- The help has a page about installing, updating and moving the hub. `deploy/docker-compose.yml` starts the hub with Caddy.
- An error on the page has the number of the request, which is in the log of the hub too.
- Kazami is open source under the GNU AGPL 3.0. Who changes it and shares it or offers it over a network must publish the changes.

**Better**

- The cache of ZFS is counted as cache, not as used memory. A ZFS pool is one disk on the charts, not a disk for every dataset.
- An instant query of a range such as `log_lines_total[1h]` returns all its points, not only the first.
- Checked with twice the load of the goals: 1000 hosts, 20 000 containers, 2 million series and 104 GB of logs a day.
- The preview of a rule shows the data of this moment, not of the last full minute.
- The interface loads only the language that is used, and has no demo data in it.
- Pages tell the browser to use HTTPS only and not to open inside of other sites.

## 0.3.0 — 2026-12-22

### Kazami AI

- Kazami AI answers questions about hosts, containers, metrics, logs and alerts. It looks at the data itself, shows what it has looked at and draws graphs that can be put on a dashboard. It only reads and sees only what the person asking may see.
- An answer is written on the hub: the page can be closed and opened again. An answer can be stopped, a failed one repeated.
- Models of Anthropic, OpenAI and Google, or a server of your own with an OpenAI-compatible API (Ollama, vLLM, LM Studio). The key is checked before it is saved. A second, fast model may answer simple questions. **Models chosen in the setup of an earlier version were replaced by their successors.**
- Passwords, tokens and keys in logs are hidden before anything is sent to a provider, and IP addresses are replaced by names. Logs can be left out completely.
- Limits: $50 a month for an organization and 50 questions a day for a person, both can be changed. **When the budget of the month is used up, owners and admins can still ask, everybody else has to wait for the next month.**
- With Anthropic, another model of the same provider answers when the chosen one refuses.
- Chats are personal and are deleted 90 days after the last message.
- "Ask AI" on the card of an alert opens a chat with a question about it.
- The right to view Kazami AI is enough to ask questions, so viewers can do it too.

### Data settings, backups, change log

- Backups of the whole hub to Amazon S3, Cloudflare R2 or any S3-compatible storage, every day or on Sundays: settings, metrics and logs, without logs, or settings only. Only new files are sent, still every backup is complete. Everything is encrypted with a key made from `KAZAMI_SECRET_KEY`. **Keep a copy of the key away from the hub: a backup cannot be opened without it.**
- `kazami-hub restore` brings the hub back on a clean machine from a bucket or a directory, or only one project. `--verify-only` checks a backup without changing anything. `kazami-hub backup --to` makes one in a directory.
- A failed backup is tried again in 15 minutes. Then the owners get an email and the built-in alert "There is no fresh backup of the hub" fires.
- Backups and the state of the hub are managed by the owners of the organization that was created first.
- Downsampling: metrics older than 7 days are kept as averages over 5 minutes or an hour, maximums separately. **It is on in new organizations and off in those that exist already.** The original points cannot be brought back, so the hub asks for a confirmation.
- The mail server of an organization can be changed in the settings and tested. A new server address needs the password again.
- The change log has a page of its own with filters by person, topic and period, old and new values of settings and a CSV export.
- The settings show the addresses of the hub, how much space the data takes and how much is free.

### Dashboards, overview, search

- Dashboards live on the hub: graphs, numbers, gauges, tables, top lists, logs, alerts and text, with a wizard that shows the data before a widget is saved. Every change is saved at once. When somebody else has changed the dashboard meanwhile, their version stays and the page says so.
- A dashboard belongs to the whole organization or to one project. The data in widgets is always limited by the rights of the person looking.
- Variables such as the host above a dashboard are checked and escaped by the hub.
- Every organization gets three ready-made dashboards, also those that exist already: all hosts, one host, containers. The setup wizard and the form of a new organization let you go without them and the ready-made rules. **The field `rules` of `POST /orgs` and of the setup is now called `starters`.**
- Favorite dashboards, the layout of the overview and the ways to view lists are personal and kept on the hub, so they are the same on every computer. Choices made earlier in the browser start from the defaults.
- All three kinds of the overview and the overview of a project work with data of the hub.
- Search with Ctrl K finds hosts, containers, alerts, dashboards, sources, projects and people by a part of the name, an IP, an image or a tag, and only what the person may see.
- A host or a source that was moved to another project or deleted is counted once right away; before, its old data was counted for 5 more minutes.
- People without the right to add hosts no longer see the button on the page of a project.

## 0.2.0 — 2026-12-22

### Sources

- The hub recognizes programs that send data: a service for OTLP, a Prometheus or an Alloy for remote write, an address for syslog. With a key of a project they belong to it at once, otherwise they wait as unknown sources.
- An unknown source can be bound to a project, renamed and tagged. New data goes to the project, older data stays visible to the organization. Services of one collector may belong to different projects.
- A source can be paused, rejected or deleted. Senders are answered that all is well and do not repeat the data.
- Filters of a source drop metrics by name (`go_*`) or a label from all metrics before they are stored. The page of a source lists its metrics with the number of series and warns about labels that multiply them.
- Prometheus scrape: the hub reads `/metrics` every 15, 30 or 60 seconds, with basic or bearer authentication, and writes `up`, `scrape_duration_seconds` and `scrape_samples_scraped`. The wizard checks an address before it is saved.
- Syslog over UDP and TCP on port 514, RFC 5424 and RFC 3164. The flag `--syslog-addr` changes the port or turns syslog off. **When the hub runs in Docker, publish the port: `-p 514:514/udp -p 514:514/tcp`.**
- Metrics `source_points_total` and `source_lines_total` count what every source has sent.

### Alerts and notifications

- Rules of alerts: a PromQL query with a condition, how long it has to hold, severity, text and labels; for the whole organization or for one project. The editor shows what a rule sees now and how often it would have fired in the last 6 hours.
- Every organization gets five ready-made rules, also those that exist already: a silent host, a disk over 90 %, a container near its memory limit, frequent restarts, a failing health check. The setup wizard and the form of a new organization let you go without them.
- Alerts can be acknowledged, which stops the reminders, and silenced for a while by labels. History for 90 days. Alerts are shown on hosts, projects and in the menu.
- The hub watches itself: its disk, stores that do not open, channels that do not deliver, rules that fail.
- Channels: Telegram, Slack, Discord, email, webhooks with a signature, PagerDuty and incident.io, each with a language of its own and a test message. Tokens are encrypted and never shown again.
- Routes choose channels by labels, group alerts into one message, wait and remind. A simulator shows which way an alert would take.
- Messages are tried again after 10 s, 30 s, 2, 10 and 30 minutes; the log keeps them for 30 days. A restart or a crash of the hub does not repeat messages and does not lose them.
- Personal messages by email and Telegram with quiet hours, off by default. A chat with the bot is linked in the profile.
- A copy of an organization gets its rules, channels and routes. Channels with secrets are off in the copy.
- Metrics of the hub `kazami_rule_eval_duration_seconds` and `kazami_rule_eval_failures_total`.

### Logs

- Agents send logs of containers and of the system. Both are on by default, also for hosts that are already connected; Host → Manage turns them off. The label `kazami.logs=false` leaves out a container.
- Programs send logs over OTLP: gRPC `:4317`, HTTP `:4318/v1/logs` and `/otlp/v1/logs`.
- The Logs section: words, phrases, `prefix*`, `*part`, `-without`, `host:a,b`, `trace_id:…` and `/regexp/`; a histogram, filters with counts, fields and neighbours of a line. A rare word is found among 100 million lines in 0.14 s.
- Live log on the page of a container; graphs link to the logs of the selected time.
- Every project has its own store of logs on the engine of VictoriaLogs, with its own retention. Logs of agents survive `kill -9` of the hub without holes and duplicates.
- The hub counts lines in the metric `log_lines_total` by host, source and level.
- With less than 1 GB of free disk space the hub takes no logs, metrics go on.
- A machine without a system log is no longer shown as one with a problem.

## 0.1.0 — 2026-12-21

### Hosts and containers

- Hosts as cards, a table and a map; pages of a host and of a container with graphs; the Containers section; hosts and containers of a project.
- A host is offline after 90 seconds of silence. The hub writes the metric `host_up`: 1 or 0 for every host.
- States of containers: running, unhealthy, restart loop (three restarts in 10 minutes), failed, stopped, no connection. A failed container shows its exit code, a lack of memory and the last line of its output; `kazami.logs=false` keeps that line on the machine.
- History of every container for 30 days. A container that failed and was removed stays in the lists for a day.
- A host can be moved to another project; the choice wins over the key of its agent. Old links to a renamed host keep working.
- Open pages update themselves over `GET /orgs/{org}/events`.
- `GET /orgs/{org}/presets`: the PromQL expressions behind the graphs.
- Agent: reports how a container was stopped and the last line of a failed one.

### Agent

- `kazami-agent`: metrics of a machine and of its containers, a report about its state every 30 seconds and after every change of a container. It only reads and opens no ports.
- While the hub is away, data waits on the disk (256 MB by default). After a crash of the hub the agent repeats the last 30 seconds.
- Logs of containers and of the system are collected with levels and joined stack traces. The hub keeps them turned off until it can store logs.
- Container image for amd64, arm64 and armv7, and a systemd service for machines without Docker.
- The hub keeps a registry of hosts, sets the `host` label itself, and has separate keys for agents.
- Hosts → Add host gives a ready command and waits for the first data. The Hosts section shows a list with the state of every agent; a host can be removed.
- Flag `--agent-image`: the image in the commands of the UI.
- New metrics are synced to the disk every 5 seconds: a power cut destroys no more than that.
- Ids no longer depend on the clock: two programs started at the same moment could make equal ones.

### Ingestion and metrics

- Metrics are accepted over Prometheus remote_write 1.0 (`/api/v1/write`) and OTLP (gRPC `:4317`, HTTP `:4318` and `/otlp/v1/metrics`). Tested with Prometheus, promtool, Grafana Alloy and the OpenTelemetry Collector.
- Every project has its own Prometheus TSDB; data of keys without a project goes to a separate storage of the organization. Idle storages are closed and opened again on demand.
- Ingest keys: issue, revoke, delete, last use. The `project` and `host` labels are set by the hub and can't be faked by a sender.
- Limits of active series for a project and an organization; retention per organization and per project, a shorter term has to be confirmed.
- PromQL over all projects a person may see: queries, labels, series, metadata and a catalog of metrics; `/api/v1/query` and `/api/v1/query_range` for API tokens.
- Metrics confirmed by the hub survive `kill -9`.
- Flags `--otlp-grpc-addr`, `--otlp-http-addr`, `--memory-limit`, `--metrics-addr`.
- The Metrics section, Sources → Ingest keys and Settings → Data work with the hub API; metrics have a 30-day period and a custom one.

### Organizations, projects, roles, SSO

- Several organizations on one hub: create (also with a copy of the settings), rename, switch, leave, delete. Owners and administrators may create them.
- Members and invitations: roles, access to projects, disabling, removal, reset of the second factor. The last owner can't be lost.
- Custom roles and one table of rights in Go; the UI gets the same table from a generated file.
- Projects with their own members, roles and retention; deleting asks for the exact name.
- Sign-in through OpenID Connect and SAML 2.0: a role by groups, accounts created at the first sign-in, "SSO only" mode, a connection check and a test sign-in. Tested with Keycloak.
- An existing account of an owner or of a member of several organizations is connected to SSO only after its password is entered.
- Settings → General, Organizations, Users, Roles, SSO and the Projects section work with the hub API.

### Key, setup wizard, sign-in

- Secrets are sealed with keys derived from `KAZAMI_SECRET_KEY`; the hub refuses to start with a wrong key, `rotate-key` re-seals everything.
- First-run wizard: setup code from the log, checks of mail, storage, SSO and AI providers, one atomic apply.
- Sign-in with a password and TOTP or recovery codes, sessions with a lifetime and an idle timeout, attempt limits.
- Invitations and password reset by link, with letters in three languages.
- Profile, preferences, notification settings, sessions; organization security rules, API tokens, audit log.
- API described in `api/openapi.json`, generated from the routes; UI types are generated from it.
- The UI works with the hub API; sections without an API yet show a placeholder. Mock data stays only in the demo build (`npm run build:demo`).
- Commands `setup-code`, `reset-owner`, `rotate-key`.

### The hub

- `kazami-hub` binary with the `serve` and `version` commands; the UI is embedded into it.
- `KAZAMI_SECRET_KEY` and `KAZAMI_PUBLIC_URL` are checked at start; flags `--data-dir`, `--http-addr`, `--log-level`.
- Metadata database (SQLite, WAL) with migrations; a database from a newer version is refused.
- Data directory lock, supervisor for background services, clean stop on SIGTERM.
- `/healthz`, `/readyz`, JSON log, request ids, security headers.
- Container image, Makefile and CI.
