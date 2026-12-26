---
title: Data sources
description: How to connect OpenTelemetry, Prometheus and syslog without an agent.
---

The agent isn't the only way to send data to Kazami. Anything that sends telemetry on its own is a **source**. You find them in **Settings → Data sources**.

![Data sources in the settings](sources.jpg)

## Connection methods

| Method | When to use it |
| --- | --- |
| **OTLP** | An OpenTelemetry Collector or SDK in your service sends metrics, logs and traces to the hub. |
| **Prometheus scrape** | The hub or the agent on a host scrapes `/metrics` of a program or an exporter. |
| **remote_write** | Prometheus, VictoriaMetrics or Grafana Alloy forward metrics to Kazami. |
| **Syslog** | Network gear and legacy systems send logs over UDP or TCP. |

Click **Connect** — the wizard shows the hub address and a ready-to-use config snippet.

## Scraping /metrics with the agent

If a program runs on a server with the agent, choose **Scraped by → Agent on a host** in the wizard. The agent sees the containers and addresses of its server, so no port has to be opened. While the hub is away, metrics wait on the disk of the agent and arrive later.

- **Container** — choose it in the list. The port of known exporters is filled in.
- **Address** — for a program without a container, for example `http://127.0.0.1:9100/metrics`.

After you connect it, the wizard waits for the first scrape, usually less than a minute. If it fails, you see why and can fix it right there. Later you change the address and the interval on the page of the source, on the **Connection** tab.

If Kazami recognizes an exporter in a container, **Data sources** offers to connect it. Nothing is scraped without your consent.

### Container labels

You can ask for it right in Compose. The source then appears by itself in the project of the host:

```yaml
services:
  worker:
    image: shop/worker
    labels:
      kazami.scrape.port: "9100"
      kazami.scrape.path: /metrics # may be left out
```

In Docker Swarm use `labels` of the service itself, not `deploy.labels`. Remove the label and scraping stops.

### Labels of the metrics

Kazami sets `host`, `job` and `instance`, and for containers also `container` and `service`. The label `service` is the name of the service. The load of containers, logs and OTLP data have it too, so it is handy for charts and rules. If the program sends its own label with such a name, it becomes `exported_host`, `exported_service` and so on.

The metric `up` is 1 if the scrape worked and 0 if it did not. The ready rule **Program gives no metrics** watches it. In organizations created earlier, add it from the template when you create a rule.

### What the agent may not do

- The agent scrapes only its own server and its containers. The variable `KAZAMI_SCRAPE_ALLOW` on the server itself allows other addresses, it cannot be changed from Kazami.
- Metadata addresses of clouds (`169.254.169.254`) are always closed, and the agent does not follow redirects.
- An answer is at most 5 MB and 20,000 series, a host has at most 200 sources.
- The hub gets only metrics. If the answer does not look like metrics, its text goes nowhere.

## Traces

Traces go to the same place as metrics and logs over OTLP, there is no separate address. A program that is already connected with an SDK most likely sends them: check that its environment does not have `OTEL_TRACES_EXPORTER=none`. In a Collector add the line `traces` to `pipelines`, the wizard already has it.

The hub counts requests, errors and the response time of every service from its traces. So the charts on its page appear even if the program sends no HTTP metrics.

### If there are very many requests

The hub keeps everything it gets. To save the disk from successful requests that are all alike, keep only the useful ones in the Collector. This example keeps all errors, all requests longer than a second and every tenth of the rest:

```yaml
processors:
  tail_sampling:
    decision_wait: 10s
    policies:
      - name: errors # everything with an error
        type: status_code
        status_code: { status_codes: [ERROR] }
      - name: slow # longer than a second
        type: latency
        latency: { threshold_ms: 1000 }
      - name: rest # every tenth of the rest
        type: probabilistic
        probabilistic: { sampling_percentage: 10 }

service:
  pipelines:
    traces: { receivers: [otlp], processors: [tail_sampling], exporters: [otlphttp/kazami] }
```

It needs `otelcol-contrib`. The charts of requests are then counted from what has arrived. To count everything, add `spanmetrics` to the Collector: the hub takes its numbers instead of its own.

The limit is 20,000 spans per second for a project. The hub drops what is over it and tells the program about it.

## What counts as a source

- **OTLP** — every service (`service.name`). If ten services send data through one collector, you see ten sources and can assign them to different projects.
- **remote_write** — one Prometheus or Alloy. If several share a key, add a `cluster` label to `external_labels` to tell them apart.
- **Prometheus scrape** — one `/metrics` address or one container. Several containers of a service on a host are one source.
- **Syslog** — the address or network of the sender.

## Unknown sources

If data arrives from a source that isn't assigned to a project, it is marked **Unassigned**. The data is stored, but project alerts won't fire on it.

Assign the source to a project from the list or from its page. The left menu shows the number of unknown sources next to **Settings**.

> **Important.** Only new data goes to the project. What came before stays at the level of the organization.

## Pausing, dropping and filtering

- **Pause** — the hub doesn't store the data of the source for a while.
- **Drop** — the source leaves the list and its data is dropped. You can bring it back at the bottom of the list of sources.
- **Filters** on the page of a source drop what you don't need before it is stored: metrics by name (`go_*`) or a label from all metrics. That helps with a label that gives a metric thousands of series.

## Syslog

Syslog can't carry a key, so the hub knows a sender by its IP address. Enter addresses or networks in the wizard, for example `10.0.4.12` or `10.0.5.0/24`.

Lines from other addresses become unknown sources of the first organization of the hub. You can turn this off at the bottom of **Sources**.

The hub listens on port 514 over UDP and TCP. If it runs in Docker, publish the port: `-p 514:514/udp -p 514:514/tcp`.

## Ingest keys

Every agent and source sends data with a key. You create keys on the **Ingest keys** tab in **Sources** or in the Add host wizard.

- A key can belong to a project — then everything sent with that key goes straight into that project.
- **Revoke** a key and sources using it stop sending data. Revoke a key if it may have leaked.

> **Tip.** A key is shown in full only once, when it's created. Save it in your CI secrets or a password manager.
